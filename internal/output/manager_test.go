package output

import (
	"sync"
	"testing"
)

type recordingDriver struct {
	mu      sync.Mutex
	started bool
	stopped bool
	got     map[int][UniverseSize]byte
	accept  map[int]bool
}

func (d *recordingDriver) Start() error { d.started = true; return nil }
func (d *recordingDriver) Stop() error  { d.stopped = true; return nil }
func (d *recordingDriver) SendUniverse(u int, data [UniverseSize]byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.got[u] = data
	return nil
}

func TestManagerRoutesUniverses(t *testing.T) {
	drivers := map[string]*recordingDriver{}
	m := NewManager(func(cfg OutputConfig) (OutputDriver, error) {
		d := &recordingDriver{got: map[int][UniverseSize]byte{}}
		drivers[cfg.ID] = d
		return d, nil
	})
	cfgA := OutputConfig{ID: "a", Type: DriverArtNet, Enabled: true, ArtNet: &ArtNetConfig{
		TargetIP:  "10.0.0.1",
		Universes: []ArtNetUniverseMap{{Universe: 1}, {Universe: 2}},
	}}
	cfgB := OutputConfig{ID: "b", Type: DriverEnttec, Enabled: true, Enttec: &EnttecConfig{Port: "x", Universe: 2}}
	cfgC := OutputConfig{ID: "c", Type: DriverEnttec, Enabled: false, Enttec: &EnttecConfig{Port: "y", Universe: 1}}
	if err := m.Apply([]OutputConfig{cfgA, cfgB, cfgC}); err != nil {
		t.Fatal(err)
	}
	if _, ok := drivers["c"]; ok {
		t.Error("disabled output must not be created")
	}

	var u1, u2 [UniverseSize]byte
	u1[0], u2[0] = 1, 2
	_ = m.SendUniverse(1, u1)
	_ = m.SendUniverse(2, u2)
	_ = m.SendUniverse(3, u2)

	if len(drivers["a"].got) != 2 || drivers["a"].got[1][0] != 1 || drivers["a"].got[2][0] != 2 {
		t.Errorf("output a received %v", keys(drivers["a"].got))
	}
	if len(drivers["b"].got) != 1 || drivers["b"].got[2][0] != 2 {
		t.Errorf("output b received %v", keys(drivers["b"].got))
	}

	// Re-applying an unchanged config keeps the driver; removing stops it.
	a := drivers["a"]
	if err := m.Apply([]OutputConfig{cfgA}); err != nil {
		t.Fatal(err)
	}
	if drivers["a"] != a || a.stopped {
		t.Error("unchanged output was restarted")
	}
	if !drivers["b"].stopped {
		t.Error("removed output was not stopped")
	}
	if len(m.Statuses()) != 1 {
		t.Errorf("statuses = %d, want 1", len(m.Statuses()))
	}
}

func TestManagerRejectsDuplicateIDs(t *testing.T) {
	m := NewManager(func(cfg OutputConfig) (OutputDriver, error) {
		return &recordingDriver{got: map[int][UniverseSize]byte{}}, nil
	})
	cfg := OutputConfig{ID: "x", Type: DriverEnttec, Enabled: true, Enttec: &EnttecConfig{Port: "p", Universe: 1}}
	if err := m.Apply([]OutputConfig{cfg, cfg}); err == nil {
		t.Error("expected duplicate ID error")
	}
}

func keys(m map[int][UniverseSize]byte) []int {
	var out []int
	for k := range m {
		out = append(out, k)
	}
	return out
}
