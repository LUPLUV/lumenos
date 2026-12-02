package app

import (
	"testing"

	"lumenos/internal/appdir"
	"lumenos/internal/fixture"
	"lumenos/internal/showfile"
)

func TestPatchServiceSaveDefinitionRebuildsLivePatchAndProtectsDelete(t *testing.T) {
	dirs := appdir.At(t.TempDir())
	if err := dirs.Ensure(); err != nil {
		t.Fatal(err)
	}
	c := NewConsole()
	if err := c.UseDataDirs(dirs); err != nil {
		t.Fatal(err)
	}
	ps := NewPatchService(c)

	def := fixture.FixtureDefinition{
		Manufacturer: "CustomCo",
		Name:         "SpotWheel",
		Category:     "Moving Head",
		Modes: []fixture.Mode{{
			Name:      "2ch",
			Footprint: 2,
			Channels: []fixture.Channel{
				{Name: "Dimmer", Type: fixture.TypeDimmer, Resolution: fixture.Bit8, Offset: 0, Highlight: 1},
				{
					Name: "Color Wheel", Type: fixture.TypeColorWheel, Resolution: fixture.Bit8, Offset: 1,
					Capabilities: []fixture.Capability{
						{From: 0, To: 127, Description: "Slot 1", Color: "#ff0000"},
						{From: 128, To: 255, Description: "Slot 2", Color: "#0000ff"},
					},
				},
			},
		}},
	}
	saved, err := ps.SaveDefinition(def)
	if err != nil {
		t.Fatalf("SaveDefinition: %v", err)
	}

	if _, err := ps.AddFixtures(AddFixturesRequest{
		DefinitionID: saved.ID, Mode: "2ch", Count: 1, Universe: 1, Address: 1,
	}); err != nil {
		t.Fatalf("AddFixtures: %v", err)
	}

	// Cannot delete while patched.
	if err := ps.DeleteDefinition(saved.ID); err == nil {
		t.Fatal("expected DeleteDefinition to fail while fixture is patched")
	}

	// Setting blue maps to Slot 2 (midpoint ~191).
	if err := c.Programmer.SetLook([]int{1}, showfile.Look{Dimmer: showfile.F(1), Color: showfile.S("#0010ff")}); err != nil {
		t.Fatal(err)
	}
	c.Engine.RenderOnce()
	u, _ := c.Engine.Universe(1)
	if u[1] < 128 {
		t.Fatalf("expected Slot 2 (>=128) for blue, got %d", u[1])
	}

	// Swap Slot 1 & Slot 2 colours in the definition and re-save: live patch rebuilds!
	saved.Modes[0].Channels[1].Capabilities[0].Color = "#0000ff"
	saved.Modes[0].Channels[1].Capabilities[1].Color = "#ff0000"
	if _, err := ps.SaveDefinition(*saved); err != nil {
		t.Fatalf("SaveDefinition update: %v", err)
	}
	c.Engine.RenderOnce()
	u, _ = c.Engine.Universe(1)
	if u[1] > 127 {
		t.Fatalf("expected live rebuild to remap blue to Slot 1 (<=127), got %d", u[1])
	}

	// Remove from patch, then delete succeeds.
	ps.RemoveFixtures([]int{1})
	if err := ps.DeleteDefinition(saved.ID); err != nil {
		t.Fatalf("DeleteDefinition after unpatch: %v", err)
	}
}
