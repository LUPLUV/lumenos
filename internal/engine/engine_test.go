package engine

import (
	"sync"
	"testing"
	"time"
)

func TestSplit16(t *testing.T) {
	cases := []struct {
		v            float64
		coarse, fine byte
	}{
		{0, 0x00, 0x00},
		{1, 0xFF, 0xFF},
		{0.5, 0x80, 0x00},   // round(0.5*65535)=32768 → 0x8000
		{0.25, 0x40, 0x00},  // 16383.75 → 16384 = 0x4000
		{-1, 0x00, 0x00},    // clamped
		{2, 0xFF, 0xFF},     // clamped
		{1.0 / 65535, 0, 1}, // smallest step lands on the fine byte
		{256.0 / 65535, 1, 0},
	}
	for _, c := range cases {
		co, fi := Split16(c.v)
		if co != c.coarse || fi != c.fine {
			t.Errorf("Split16(%v) = %02x %02x, want %02x %02x", c.v, co, fi, c.coarse, c.fine)
		}
	}
	for _, raw := range []uint16{0, 1, 255, 256, 12345, 32768, 65534, 65535} {
		co, fi := Split16(float64(raw) / 65535)
		if got := uint16(co)<<8 | uint16(fi); got != raw {
			t.Errorf("round trip %d → %d", raw, got)
		}
		if j := Join16(co, fi); j != float64(raw)/65535 {
			t.Errorf("Join16 mismatch for %d", raw)
		}
	}
}

func TestTo8Bit(t *testing.T) {
	if To8Bit(0) != 0 || To8Bit(1) != 255 || To8Bit(0.5) != 128 || To8Bit(-3) != 0 {
		t.Error("To8Bit conversion wrong")
	}
}

func newTestEngine(t *testing.T) *Engine {
	t.Helper()
	return New(Options{Universes: 2})
}

func out(t *testing.T, e *Engine, u, ch int) byte {
	t.Helper()
	data, ok := e.Universe(u)
	if !ok {
		t.Fatalf("universe %d missing", u)
	}
	return data[ch-1]
}

func TestSixteenBitChannelOutput(t *testing.T) {
	e := newTestEngine(t)
	infos := make([]ChannelInfo, ChannelsPerUniverse)
	for i := range infos {
		infos[i] = DefaultChannelInfo()
	}
	infos[9] = ChannelInfo{Merge: MergeLTP, FineOffset: 1} // ch 10 coarse, ch 11 fine
	infos[10] = ChannelInfo{IsFine: true}
	infos[19] = ChannelInfo{Merge: MergeLTP, FineOffset: -5} // ch 20 coarse, fine before it at ch 15
	infos[14] = ChannelInfo{IsFine: true}
	e.Dispatch(SetChannelLayout{Universe: 1, Infos: infos})
	e.Dispatch(SetFaderValue{Source: "p", Address: Address{1, 10}, Value: 0.25})
	e.Dispatch(SetFaderValue{Source: "p", Address: Address{1, 20}, Value: 1.0 / 65535 * 0x1234})
	e.RenderOnce()

	if c, f := out(t, e, 1, 10), out(t, e, 1, 11); c != 0x40 || f != 0x00 {
		t.Errorf("16-bit (adjacent) = %02x %02x, want 40 00", c, f)
	}
	if c, f := out(t, e, 1, 20), out(t, e, 1, 15); c != 0x12 || f != 0x34 {
		t.Errorf("16-bit (fine before coarse) = %02x %02x, want 12 34", c, f)
	}
	// Grand master must not touch non-intensity 16-bit channels.
	e.Dispatch(SetGrandMaster{Level: 0})
	e.RenderOnce()
	if out(t, e, 1, 10) != 0x40 {
		t.Error("grand master affected an LTP non-intensity channel")
	}
}

func TestHTPMerge(t *testing.T) {
	e := newTestEngine(t)
	a := Address{1, 1}
	e.Dispatch(
		SetFaderValue{Source: "a", Address: a, Value: 0.4},
		SetFaderValue{Source: "b", Address: a, Value: 0.8},
		SetFaderValue{Source: "a", Address: a, Value: 0.2}, // later, but lower
	)
	e.RenderOnce()
	if got := out(t, e, 1, 1); got != To8Bit(0.8) {
		t.Errorf("HTP = %d, want %d", got, To8Bit(0.8))
	}
	// Source level scales HTP intensity contributions.
	e.Dispatch(SetSourceLevel{Source: "b", Level: 0.5})
	e.RenderOnce()
	if got := out(t, e, 1, 1); got != To8Bit(0.4) {
		t.Errorf("HTP with level = %d, want %d", got, To8Bit(0.4))
	}
	e.Dispatch(ReleaseSource{Source: "b"})
	e.RenderOnce()
	if got := out(t, e, 1, 1); got != To8Bit(0.2) {
		t.Errorf("after release = %d, want %d", got, To8Bit(0.2))
	}
}

func TestLTPMerge(t *testing.T) {
	e := newTestEngine(t)
	infos := []ChannelInfo{{Merge: MergeLTP}}
	e.Dispatch(SetChannelLayout{Universe: 1, Infos: infos})
	a := Address{1, 1}
	e.Dispatch(
		SetFaderValue{Source: "a", Address: a, Value: 0.9},
		SetFaderValue{Source: "b", Address: a, Value: 0.1},
	)
	e.RenderOnce()
	if got := out(t, e, 1, 1); got != To8Bit(0.1) {
		t.Errorf("LTP = %d, want latest (b) %d", got, To8Bit(0.1))
	}
	e.Dispatch(SetFaderValue{Source: "a", Address: a, Value: 0.6})
	e.RenderOnce()
	if got := out(t, e, 1, 1); got != To8Bit(0.6) {
		t.Errorf("LTP = %d, want latest (a) %d", got, To8Bit(0.6))
	}
}

func TestMastersBlackoutAndOverride(t *testing.T) {
	e := newTestEngine(t)
	e.Dispatch(
		SetFaderValue{Source: "a", Address: Address{1, 1}, Value: 1},
		SetFaderValue{Source: "a", Address: Address{1, 2}, Value: 1},
		SetGrandMaster{Level: 0.5},
	)
	e.RenderOnce()
	if got := out(t, e, 1, 1); got != 128 {
		t.Errorf("grand master 50%% = %d", got)
	}
	e.Dispatch(Blackout{On: true}, SetChannelOverride{Address: Address{1, 2}, Value: 0.75})
	e.RenderOnce()
	if got := out(t, e, 1, 1); got != 0 {
		t.Errorf("blackout = %d, want 0", got)
	}
	if got := out(t, e, 1, 2); got != To8Bit(0.75) {
		t.Errorf("override during blackout = %d, want %d", got, To8Bit(0.75))
	}
	e.Dispatch(Blackout{On: false}, ClearAllOverrides{}, SetGrandMaster{Level: 1})
	e.RenderOnce()
	if got := out(t, e, 1, 2); got != 255 {
		t.Errorf("after clear = %d", got)
	}
}

func TestDefaultsAndInvalidAddresses(t *testing.T) {
	e := newTestEngine(t)
	e.Dispatch(SetChannelLayout{Universe: 2, Infos: []ChannelInfo{{Merge: MergeLTP, Default: 1}}})
	e.Dispatch(SetFaderValue{Source: "x", Address: Address{9, 1}, Value: 1}) // ignored
	e.Dispatch(SetFaderValue{Source: "x", Address: Address{1, 513}, Value: 1})
	e.RenderOnce()
	if got := out(t, e, 2, 1); got != 255 {
		t.Errorf("default value = %d, want 255", got)
	}
}

func TestRealtimeLoopAndBroadcast(t *testing.T) {
	var mu sync.Mutex
	var frames []Frame
	var sent int
	e := New(Options{
		Universes: 1,
		Sink: SinkFunc(func(u int, d [ChannelsPerUniverse]byte) error {
			mu.Lock()
			sent++
			mu.Unlock()
			return nil
		}),
		OnFrame: func(f Frame) {
			mu.Lock()
			frames = append(frames, f)
			mu.Unlock()
		},
	})
	if err := e.Start(); err != nil {
		t.Fatal(err)
	}
	e.Dispatch(SetFaderValue{Source: "ui", Address: Address{1, 5}, Value: 1})
	time.Sleep(250 * time.Millisecond)
	vals := e.SourceValues("ui")
	e.Stop()

	mu.Lock()
	defer mu.Unlock()
	if sent < 5 {
		t.Errorf("sink received %d frames in 250ms, expected ~11", sent)
	}
	if len(frames) == 0 {
		t.Fatal("no broadcast frames")
	}
	if len(frames) > 12 {
		t.Errorf("broadcast not throttled: %d frames in 250ms", len(frames))
	}
	found := false
	for _, f := range frames {
		for _, u := range f.Universes {
			if u.Universe == 1 && u.Values[4] == 255 {
				found = true
			}
		}
	}
	if !found {
		t.Error("broadcast never contained the updated channel")
	}
	if len(vals) != 1 || vals[0].Address != (Address{1, 5}) {
		t.Errorf("SourceValues = %+v", vals)
	}
}

func TestGeneratorsAndPriorities(t *testing.T) {
	now := time.Unix(1000, 0)
	e := New(Options{Universes: 1, Now: func() time.Time { return now }})
	a := Address{Universe: 1, Channel: 10} // LTP slot
	b := Address{Universe: 1, Channel: 11} // HTP intensity slot
	infos := make([]ChannelInfo, ChannelsPerUniverse)
	for i := range infos {
		infos[i] = DefaultChannelInfo()
	}
	infos[9] = ChannelInfo{Merge: MergeLTP}
	e.Dispatch(SetChannelLayout{Universe: 1, Infos: infos})

	calls := 0
	e.Dispatch(
		SetSourcePriority{Source: "low", Priority: 10},
		SetSourcePriority{Source: "high", Priority: 100},
		AddGenerator{Source: "low", Generator: GeneratorFunc(func(t time.Time, w *FrameWriter) {
			calls++
			// Time-based value: seconds since the epoch fraction.
			w.Set(a, float64(t.Unix()%10)/10)
			w.Set(b, 0.2)
		})},
	)
	e.RenderOnce()
	if calls != 1 {
		t.Fatalf("generator called %d times", calls)
	}
	out, _ := e.Universe(1)
	if out[9] != To8Bit(0) || out[10] != To8Bit(0.2) {
		t.Fatalf("generator output %d/%d", out[9], out[10])
	}

	// A higher-priority source wins LTP even though the generator wrote later.
	e.Dispatch(SetFaderValue{Source: "high", Address: a, Value: 0.9})
	now = now.Add(5 * time.Second)
	e.RenderOnce()
	out, _ = e.Universe(1)
	if out[9] != To8Bit(0.9) {
		t.Errorf("high priority lost LTP: %d", out[9])
	}
	// HTP intensity ignores priority: max wins.
	e.Dispatch(SetFaderValue{Source: "high", Address: b, Value: 0.1})
	e.RenderOnce()
	out, _ = e.Universe(1)
	if out[10] != To8Bit(0.2) {
		t.Errorf("HTP = %d, want generator's 0.2", out[10])
	}
	// Releasing the high source lets the generator through again.
	e.Dispatch(ReleaseSource{Source: "high"})
	e.RenderOnce()
	out, _ = e.Universe(1)
	if out[9] != To8Bit(0.5) {
		t.Errorf("after release = %d, want generator's 0.5", out[9])
	}
	// The priority survives the release.
	e.Dispatch(SetFaderValue{Source: "high", Address: a, Value: 0.3})
	e.RenderOnce()
	out, _ = e.Universe(1)
	if out[9] != To8Bit(0.3) {
		t.Errorf("priority lost after release: %d", out[9])
	}
}
