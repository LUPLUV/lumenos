package app

import (
	"path/filepath"
	"testing"

	"lumenos/internal/showfile"
)

func TestPatchDrivesSixteenBitOutput(t *testing.T) {
	c := NewConsole()
	ps, es, prog := NewPatchService(c), NewEngineService(c), NewProgrammerService(c)

	added, err := ps.AddFixtures(AddFixturesRequest{
		DefinitionID: "generic/moving-head", Mode: "11ch", Count: 2, Universe: 1, Address: 101,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 2 || added[0].Address != 101 || added[1].Address != 112 || added[1].ID != 2 {
		t.Fatalf("added = %+v", added)
	}
	// Overlapping patch is rejected.
	if _, err := ps.AddFixtures(AddFixturesRequest{DefinitionID: "generic/dimmer", Mode: "1ch", Universe: 1, Address: 105}); err == nil {
		t.Error("expected overlap error")
	}
	// Auto-address finds the first gap.
	d, err := ps.AddFixtures(AddFixturesRequest{DefinitionID: "generic/dimmer", Mode: "1ch", Universe: 1})
	if err != nil || d[0].Address != 1 {
		t.Fatalf("auto address = %+v, %v", d, err)
	}

	if err := prog.SetLook([]int{1}, showfile.Look{Pan: showfile.F(0.25), Dimmer: showfile.F(1)}); err != nil {
		t.Fatal(err)
	}
	es.SetGrandMaster(0.5)
	c.Engine.RenderOnce()

	u, _ := c.Engine.Universe(1)
	if u[100] != 0x40 || u[101] != 0x00 {
		t.Errorf("pan coarse/fine = %02x %02x, want 40 00", u[100], u[101])
	}
	if u[102] != 0x80 || u[103] != 0x00 {
		t.Errorf("tilt = %02x %02x, want 80 00 (pan-only look centres tilt)", u[102], u[103])
	}
	if u[105] != 128 {
		t.Errorf("dimmer with GM 50%% = %d, want 128", u[105])
	}
	if u[106] != 255 {
		t.Errorf("shutter default = %d, want 255 (open)", u[106])
	}

	if st := prog.GetState(); len(st.Fixtures) != 1 || *st.Fixtures[0].Look.Pan != 0.25 {
		t.Errorf("programmer = %+v", st)
	}

	ps.RemoveFixtures([]int{1})
	c.Engine.RenderOnce()
	u, _ = c.Engine.Universe(1)
	if u[100] != 0 {
		t.Errorf("removed fixture still outputs %d", u[100])
	}
}

func TestConsoleSaveAndLoad(t *testing.T) {
	c := NewConsole()
	ps := NewPatchService(c)
	if _, err := ps.AddFixtures(AddFixturesRequest{DefinitionID: "generic/rgbw", Mode: "4ch", Count: 4, Universe: 2, Address: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := ps.SaveGroup(showfile.Group{Name: "Front", FixtureIDs: []int{2, 1}, Tags: []string{" Wash "}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "test")
	if err := c.SaveShow(path); err != nil {
		t.Fatal(err)
	}
	info := c.Info()
	if info.Dirty || filepath.Ext(info.Path) != ".lshow" {
		t.Errorf("info after save = %+v", info)
	}

	c2 := NewConsole()
	if err := c2.LoadShow(info.Path); err != nil {
		t.Fatal(err)
	}
	patch := NewPatchService(c2).GetPatch()
	if len(patch) != 4 || patch[3].Address != 13 || patch[3].Footprint != 4 {
		t.Errorf("loaded patch = %+v", patch)
	}
	if g := NewPatchService(c2).ListGroups(); len(g) != 1 || g[0].FixtureIDs[0] != 2 || g[0].Tags[0] != "wash" {
		t.Errorf("groups = %+v", g)
	}
	// RGBW without dimmer: colour channels are intensity → blackout zeroes them.
	es := NewEngineService(c2)
	if err := NewProgrammerService(c2).SetChannel([]int{1}, "Red", 1); err != nil {
		t.Fatal(err)
	}
	es.SetBlackout(true)
	c2.Engine.RenderOnce()
	if u, _ := c2.Engine.Universe(2); u[0] != 0 {
		t.Errorf("blackout red = %d", u[0])
	}
	es.SetBlackout(false)
	c2.Engine.RenderOnce()
	if u, _ := c2.Engine.Universe(2); u[0] != 255 {
		t.Errorf("red = %d", u[0])
	}
}

func TestSetFixtureLayout(t *testing.T) {
	c := NewConsole()
	ps := NewPatchService(c)
	if _, err := ps.AddFixtures(AddFixturesRequest{DefinitionID: "generic/dimmer", Mode: "1ch", Count: 2, Universe: 1}); err != nil {
		t.Fatal(err)
	}
	if err := ps.SetFixtureLayout([]LayoutUpdate{
		{ID: 1, Layout: &showfile.Placement{X: 1.5, Y: -2, Rotation: -90}},
		{ID: 2, Layout: &showfile.Placement{X: 3, Y: 0, Rotation: 720}},
	}); err != nil {
		t.Fatal(err)
	}
	p := ps.GetPatch()
	if l := p[0].Layout; l == nil || l.X != 1.5 || l.Y != -2 || l.Rotation != 270 {
		t.Errorf("fixture 1 layout = %+v", l)
	}
	if l := p[1].Layout; l == nil || l.Rotation != 0 {
		t.Errorf("fixture 2 layout = %+v", l)
	}
	if !c.Info().Dirty {
		t.Error("layout change should mark the show dirty")
	}

	// Unknown fixture: nothing changes.
	if err := ps.SetFixtureLayout([]LayoutUpdate{{ID: 1, Layout: nil}, {ID: 99, Layout: &showfile.Placement{}}}); err == nil {
		t.Error("expected error for unknown fixture")
	}
	if ps.GetPatch()[0].Layout == nil {
		t.Error("failed update must not be partially applied")
	}

	// nil unplaces.
	if err := ps.SetFixtureLayout([]LayoutUpdate{{ID: 1}}); err != nil {
		t.Fatal(err)
	}
	if ps.GetPatch()[0].Layout != nil {
		t.Error("fixture 1 should be unplaced")
	}

	// Layout survives save/load.
	path := filepath.Join(t.TempDir(), "layout")
	if err := c.SaveShow(path); err != nil {
		t.Fatal(err)
	}
	c2 := NewConsole()
	if err := c2.LoadShow(c.Info().Path); err != nil {
		t.Fatal(err)
	}
	p2 := NewPatchService(c2).GetPatch()
	if p2[0].Layout != nil || p2[1].Layout == nil || p2[1].Layout.X != 3 {
		t.Errorf("reloaded layouts = %+v, %+v", p2[0].Layout, p2[1].Layout)
	}
}

func TestFixtureTransformAndStage(t *testing.T) {
	c := NewConsole()
	ps := NewPatchService(c)
	added, err := ps.AddFixtures(AddFixturesRequest{DefinitionID: "generic/rgbw", Mode: "4ch", Count: 3, Universe: 1})
	if err != nil {
		t.Fatal(err)
	}
	// New fixtures are rigged on the default truss, each at its own place.
	seen := map[showfile.Vec3]bool{}
	for _, f := range added {
		if f.RiggingType != showfile.RiggingTruss || f.Rotation.X != 180 || seen[f.Position] {
			t.Fatalf("auto rig: %+v", f)
		}
		seen[f.Position] = true
	}
	more, _ := ps.AddFixtures(AddFixturesRequest{DefinitionID: "generic/dimmer", Mode: "1ch", Universe: 1})
	if seen[more[0].Position] {
		t.Errorf("second batch reuses a taken rig position %+v", more[0].Position)
	}

	err = ps.SetFixtureTransform([]TransformUpdate{{
		ID: 1, Position: showfile.Vec3{X: 1.23456, Y: 2, Z: -3}, Rotation: showfile.Vec3{X: 270, Y: -540, Z: 30},
		RiggingType: showfile.RiggingStand,
	}})
	if err != nil {
		t.Fatal(err)
	}
	p := ps.GetPatch()[0]
	if p.Position != (showfile.Vec3{X: 1.235, Y: 2, Z: -3}) || p.Rotation != (showfile.Vec3{X: -90, Y: 180, Z: 30}) || p.RiggingType != showfile.RiggingStand {
		t.Errorf("transform stored as %+v %+v %q", p.Position, p.Rotation, p.RiggingType)
	}
	if !c.Info().Dirty {
		t.Error("show not marked dirty")
	}
	if err := ps.SetFixtureTransform([]TransformUpdate{{ID: 99}}); err == nil {
		t.Error("unknown fixture accepted")
	}
	if err := ps.SetFixtureTransform([]TransformUpdate{{ID: 1, RiggingType: "crane"}}); err == nil {
		t.Error("unknown rigging type accepted")
	}

	st, err := ps.SetStageDimensions(12, 8, 6)
	if err != nil || st.Width != 12 || st.Depth != 8 || st.Height != 6 || len(st.Trusses) != 1 {
		t.Fatalf("SetStageDimensions = %+v, %v", st, err)
	}
	if _, err := ps.SetStageDimensions(0, 8, 6); err == nil {
		t.Error("zero width accepted")
	}
	st.Trusses = append(st.Trusses, showfile.Truss{Name: "Back", Width: 6, Depth: 0.3, Center: showfile.Vec3{Y: 5, Z: -7}})
	st, err = ps.SetStage(st)
	if err != nil || st.Trusses[1].ID != 2 {
		t.Fatalf("SetStage = %+v, %v", st, err)
	}

	// Everything survives a save/load cycle.
	path := filepath.Join(t.TempDir(), "rig.lshow")
	if err := c.SaveShow(path); err != nil {
		t.Fatal(err)
	}
	c2 := NewConsole()
	if err := c2.LoadShow(path); err != nil {
		t.Fatal(err)
	}
	ps2 := NewPatchService(c2)
	if got := ps2.GetPatch()[0]; got.Position != p.Position || got.Rotation != p.Rotation {
		t.Errorf("transform after reload: %+v %+v", got.Position, got.Rotation)
	}
	if got := ps2.GetStage(); got.Width != 12 || len(got.Trusses) != 2 {
		t.Errorf("stage after reload: %+v", got)
	}
}
