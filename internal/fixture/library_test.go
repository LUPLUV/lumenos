package fixture

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLibraryStorePersistsImports(t *testing.T) {
	src := filepath.Join(t.TempDir(), "chauvet-dj")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(src, "spot-300.json")
	if err := os.WriteFile(path, []byte(oflMovingHead), 0o644); err != nil {
		t.Fatal(err)
	}
	store := t.TempDir()

	lib := NewLibrary()
	if err := lib.UseStore(store); err != nil {
		t.Fatal(err)
	}
	def, err := lib.ImportFile(path)
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(store, "*.json"))
	if len(files) != 1 {
		t.Fatalf("store files = %v", files)
	}

	// A fresh library (next app start) picks the import up again, unchanged.
	lib2 := NewLibrary()
	if err := lib2.UseStore(store); err != nil {
		t.Fatal(err)
	}
	got, ok := lib2.Get(def.ID)
	if !ok {
		t.Fatal("imported fixture not reloaded from store")
	}
	if !reflect.DeepEqual(got, def) {
		t.Errorf("reloaded definition differs:\n got %+v\nwant %+v", got, def)
	}
}

func TestLibraryStoreSkipsBadFiles(t *testing.T) {
	store := t.TempDir()
	if err := os.WriteFile(filepath.Join(store, "broken.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store, "notes.txt"), []byte("ignored"), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := NewLibrary()
	before := len(lib.List())
	if err := lib.UseStore(store); err == nil {
		t.Error("expected an error for the broken file")
	}
	if len(lib.List()) != before {
		t.Error("bad files must not change the library")
	}
}

func TestLibrarySaveDuplicateDeleteAndCapabilities(t *testing.T) {
	store := t.TempDir()
	lib := NewLibrary()
	if err := lib.UseStore(store); err != nil {
		t.Fatal(err)
	}

	// Built-in fixtures cannot be overwritten or deleted directly.
	builtin, ok := lib.Get("generic/moving-head")
	if !ok {
		t.Fatal("missing built-in moving-head")
	}
	if _, err := lib.Save(builtin); err == nil {
		t.Error("expected error overwriting built-in fixture")
	}
	if err := lib.Delete(builtin.ID); err == nil {
		t.Error("expected error deleting built-in fixture")
	}

	// Duplicating a built-in creates an editable user copy persisted on disk.
	dup, err := lib.Duplicate(builtin.ID, "My Spot 200")
	if err != nil {
		t.Fatalf("Duplicate built-in: %v", err)
	}
	if dup.Source != SourceUser || dup.ID == builtin.ID {
		t.Fatalf("dup = %+v", dup)
	}

	// Add explicit ColorWheel RGB, Gobo image, and ShutterKind capabilities and save.
	custom := &FixtureDefinition{
		Manufacturer: "Acme",
		Name:         "Beam X",
		Category:     "Moving Head",
		PanRange:     540,
		TiltRange:    270,
		Modes: []Mode{{
			Name:      "6ch",
			Footprint: 6,
			Channels: []Channel{
				{Name: "Dimmer", Type: TypeDimmer, Resolution: Bit8, Offset: 0, Highlight: 1},
				{
					Name: "Color Wheel", Type: TypeColorWheel, Resolution: Bit8, Offset: 1,
					Capabilities: []Capability{
						{From: 0, To: 63, Description: "Slot A", WheelMode: "solid", Color: "#ff2000"},
						{From: 64, To: 127, Description: "Split", WheelMode: "split", Color: "#ff2000", Color2: "#0040ff"},
						{From: 128, To: 191, Description: "Slot B", WheelMode: "solid", Color: "#0040ff"},
						{From: 192, To: 255, Description: "Scroll CW", WheelMode: "scroll_cw"},
					},
				},
				{
					Name: "Gobo", Type: TypeGobo, Resolution: Bit8, Offset: 2,
					Capabilities: []Capability{
						{From: 0, To: 127, Description: "Open"},
						{From: 128, To: 255, Description: "Star", RotationMode: "shake", Image: "data:image/png;base64,iVBORw0KGgo="},
					},
				},
				{
					Name: "Shutter", Type: TypeShutter, Resolution: Bit8, Offset: 3, Default: 1,
					Capabilities: []Capability{
						{From: 0, To: 9, Description: "Shut", ShutterKind: "closed"},
						{From: 10, To: 19, Description: "Lit", ShutterKind: "open"},
						{From: 20, To: 255, Description: "Blink", ShutterKind: "strobe"},
					},
				},
				{
					Name: "Gobo Rot", Type: TypeGoboRotation, Resolution: Bit8, Offset: 4,
					Capabilities: []Capability{
						{From: 0, To: 127, Description: "Index", RotationMode: "index"},
						{From: 128, To: 255, Description: "CW", RotationMode: "cw"},
					},
				},
				{
					Name: "Prism", Type: TypePrism, Resolution: Bit8, Offset: 5,
					Capabilities: []Capability{
						{From: 0, To: 15, Description: "None", PrismKind: "none"},
						{From: 16, To: 127, Description: "3-Facet", PrismKind: "circular", PrismFacets: 3},
						{From: 128, To: 255, Description: "5-Line", PrismKind: "linear", PrismFacets: 5},
					},
				},
			},
		}},
	}
	saved, err := lib.Save(custom)
	if err != nil {
		t.Fatalf("Save custom: %v", err)
	}

	// Reload from disk and verify new capability fields survived round-trip.
	lib2 := NewLibrary()
	if err := lib2.UseStore(store); err != nil {
		t.Fatal(err)
	}
	reloaded, ok := lib2.Get(saved.ID)
	if !ok {
		t.Fatal("custom fixture not reloaded")
	}
	if !reflect.DeepEqual(reloaded, saved) {
		t.Fatalf("reloaded differs:\n got %+v\nwant %+v", reloaded, saved)
	}

	// Invalid capability hex color or shutter kind is rejected.
	bad := *custom
	bad.ID = "acme/bad"
	bad.Modes = []Mode{{
		Name: "1ch", Footprint: 1,
		Channels: []Channel{{
			Name: "CW", Type: TypeColorWheel, Resolution: Bit8, Offset: 0,
			Capabilities: []Capability{{From: 0, To: 10, Description: "X", Color: "not-hex"}},
		}},
	}}
	if _, err := lib.Save(&bad); err == nil {
		t.Error("expected validation error for bad capability color")
	}

	// Delete removes from memory and disk.
	if err := lib.Delete(saved.ID); err != nil {
		t.Fatalf("Delete custom: %v", err)
	}
	if _, ok := lib.Get(saved.ID); ok {
		t.Error("deleted fixture still in memory")
	}
}
