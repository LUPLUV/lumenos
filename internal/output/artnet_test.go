package output

import (
	"bytes"
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func TestBuildArtDmxHeader(t *testing.T) {
	var data [UniverseSize]byte
	for i := range data {
		data[i] = byte(i)
	}
	pa := NewPortAddress(3, 2, 1)
	pkt := BuildArtDmx(42, 0, pa, data[:])

	if len(pkt) != 18+512 {
		t.Fatalf("packet length = %d, want %d", len(pkt), 18+512)
	}
	if !bytes.Equal(pkt[0:8], []byte("Art-Net\x00")) {
		t.Errorf("ID = %q", pkt[0:8])
	}
	// OpCode is little-endian: 0x00 0x50
	if pkt[8] != 0x00 || pkt[9] != 0x50 {
		t.Errorf("opcode bytes = % x, want 00 50", pkt[8:10])
	}
	// Protocol version is big-endian 14: 0x00 0x0e
	if pkt[10] != 0x00 || pkt[11] != 0x0e {
		t.Errorf("protver bytes = % x, want 00 0e", pkt[10:12])
	}
	if pkt[12] != 42 {
		t.Errorf("sequence = %d", pkt[12])
	}
	if pkt[13] != 0 {
		t.Errorf("physical = %d", pkt[13])
	}
	if pkt[14] != 0x21 { // SubNet 2, Universe 1
		t.Errorf("SubUni = 0x%02x, want 0x21", pkt[14])
	}
	if pkt[15] != 3 {
		t.Errorf("Net = %d, want 3", pkt[15])
	}
	if l := binary.BigEndian.Uint16(pkt[16:18]); l != 512 {
		t.Errorf("length = %d, want 512", l)
	}
	if !bytes.Equal(pkt[18:], data[:]) {
		t.Error("payload mismatch")
	}
}

func TestBuildArtDmxEvenLength(t *testing.T) {
	pkt := BuildArtDmx(1, 0, 0, []byte{1, 2, 3})
	if l := binary.BigEndian.Uint16(pkt[16:18]); l != 4 {
		t.Errorf("length = %d, want 4 (rounded up to even)", l)
	}
	if len(pkt) != 18+4 || pkt[21] != 0 {
		t.Errorf("packet not padded: % x", pkt[18:])
	}
	pkt = BuildArtDmx(1, 0, 0, nil)
	if l := binary.BigEndian.Uint16(pkt[16:18]); l != 2 {
		t.Errorf("min length = %d, want 2", l)
	}
}

func TestPortAddress(t *testing.T) {
	pa := NewPortAddress(0x7F, 0xF, 0xF)
	if pa != 0x7FFF {
		t.Errorf("max port address = 0x%x", uint16(pa))
	}
	if pa.Net() != 127 || pa.SubNet() != 15 || pa.Universe() != 15 {
		t.Errorf("decompose = %s", pa)
	}
	// Masking out-of-range parts.
	if NewPortAddress(0, 0x1F, 0x1F) != 0xFF {
		t.Error("subnet/universe not masked to 4 bits")
	}
	// Default mapping: universe 1 → 0:0:0, universe 17 → 0:1:0, universe 257 → 1:0:0
	cases := map[int]string{1: "0:0:0", 16: "0:0:15", 17: "0:1:0", 257: "1:0:0"}
	for u, want := range cases {
		if got := DefaultArtNetMapping(u).PortAddress().String(); got != want {
			t.Errorf("DefaultArtNetMapping(%d) = %s, want %s", u, got, want)
		}
	}
}

func TestParseArtDmxRoundTrip(t *testing.T) {
	var data [UniverseSize]byte
	data[0], data[511] = 255, 128
	pa := NewPortAddress(1, 4, 9)
	got, err := ParseArtDmx(BuildArtDmx(7, 0, pa, data[:]))
	if err != nil {
		t.Fatal(err)
	}
	if got.Sequence != 7 || got.Address != pa || len(got.Data) != 512 || got.Data[0] != 255 || got.Data[511] != 128 {
		t.Errorf("round trip mismatch: %+v", got)
	}
	if _, err := ParseArtDmx([]byte("nope")); err == nil {
		t.Error("expected error for short packet")
	}
}

func TestArtNetSequenceSkipsZero(t *testing.T) {
	d, err := NewArtNetDriver(ArtNetConfig{TargetIP: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	pa := PortAddress(0)
	for i := 1; i <= 255; i++ {
		if s := d.nextSequence(pa); int(s) != i {
			t.Fatalf("seq %d = %d", i, s)
		}
	}
	if s := d.nextSequence(pa); s != 1 {
		t.Errorf("sequence after 255 = %d, want 1 (0 disables sequencing)", s)
	}
	// Independent counters per port address.
	if s := d.nextSequence(PortAddress(1)); s != 1 {
		t.Errorf("second port starts at %d", s)
	}
}

func TestArtNetDriverSendsUDP(t *testing.T) {
	ln, err := net.ListenPacket("udp4", "127.0.0.1:6454")
	if err != nil {
		t.Skipf("cannot bind Art-Net port: %v", err)
	}
	defer ln.Close()

	d, err := NewArtNetDriver(ArtNetConfig{
		TargetIP:  "127.0.0.1",
		Universes: []ArtNetUniverseMap{{Universe: 2, Net: 0, SubNet: 0, Uni: 5}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Start(); err != nil {
		t.Fatal(err)
	}
	defer d.Stop()

	var data [UniverseSize]byte
	data[9] = 99
	if err := d.SendUniverse(1, data); err != nil { // not routed: ignored
		t.Fatal(err)
	}
	if err := d.SendUniverse(2, data); err != nil {
		t.Fatal(err)
	}

	buf := make([]byte, 1024)
	_ = ln.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, _, err := ln.ReadFrom(buf)
	if err != nil {
		t.Fatal(err)
	}
	pkt, err := ParseArtDmx(buf[:n])
	if err != nil {
		t.Fatal(err)
	}
	if pkt.Address.Universe() != 5 || pkt.Sequence != 1 || pkt.Data[9] != 99 {
		t.Errorf("unexpected packet: addr=%s seq=%d data[9]=%d", pkt.Address, pkt.Sequence, pkt.Data[9])
	}
}
