package output

import (
	"bytes"
	"errors"
	"sync"
	"testing"
	"time"

	"go.bug.st/serial"
)

func TestBuildEnttecPacket(t *testing.T) {
	var data [UniverseSize]byte
	data[0], data[511] = 0x11, 0x22
	pkt := BuildEnttecPacket(data)

	if len(pkt) != 4+513+1 {
		t.Fatalf("length = %d, want 518", len(pkt))
	}
	if pkt[0] != 0x7E {
		t.Errorf("start delimiter = 0x%02x", pkt[0])
	}
	if pkt[1] != 6 {
		t.Errorf("label = %d, want 6", pkt[1])
	}
	if l := int(pkt[2]) | int(pkt[3])<<8; l != 513 {
		t.Errorf("length field = %d, want 513", l)
	}
	if pkt[4] != 0x00 {
		t.Errorf("start code = 0x%02x", pkt[4])
	}
	if pkt[5] != 0x11 || pkt[516] != 0x22 {
		t.Error("payload misplaced")
	}
	if pkt[517] != 0xE7 {
		t.Errorf("end delimiter = 0x%02x", pkt[517])
	}
}

// fakePort records writes; it implements serial.Port.
type fakePort struct {
	mu     sync.Mutex
	writes [][]byte
	serial.Port
}

func (p *fakePort) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.writes = append(p.writes, append([]byte(nil), b...))
	return len(b), nil
}
func (p *fakePort) Close() error { return nil }

func TestEnttecDriverWritesFrames(t *testing.T) {
	d, err := NewEnttecDriver(EnttecConfig{Port: "/dev/fake", Universe: 3})
	if err != nil {
		t.Fatal(err)
	}
	fp := &fakePort{}
	d.open = func(string) (serial.Port, error) { return fp, nil }
	if err := d.Start(); err != nil {
		t.Fatal(err)
	}
	var data [UniverseSize]byte
	data[0] = 200
	_ = d.SendUniverse(1, data) // other universe: ignored
	_ = d.SendUniverse(3, data)

	deadline := time.Now().Add(2 * time.Second)
	for {
		fp.mu.Lock()
		n := len(fp.writes)
		fp.mu.Unlock()
		if n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	_ = d.Stop()

	fp.mu.Lock()
	defer fp.mu.Unlock()
	if len(fp.writes) != 1 {
		t.Fatalf("writes = %d, want 1", len(fp.writes))
	}
	if !bytes.Equal(fp.writes[0], BuildEnttecPacket(data)) {
		t.Error("written packet mismatch")
	}
}

func TestEnttecDriverReportsOpenError(t *testing.T) {
	d, _ := NewEnttecDriver(EnttecConfig{Port: "/dev/missing", Universe: 1})
	d.open = func(string) (serial.Port, error) { return nil, errors.New("no such device") }
	_ = d.Start()
	defer d.Stop()
	_ = d.SendUniverse(1, [UniverseSize]byte{})
	deadline := time.Now().Add(2 * time.Second)
	for d.Status().State != StateError && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if st := d.Status(); st.State != StateError {
		t.Errorf("state = %s, want error", st.State)
	}
}
