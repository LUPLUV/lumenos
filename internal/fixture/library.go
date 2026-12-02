package fixture

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Library is a thread-safe collection of fixture definitions.
type Library struct {
	mu   sync.RWMutex
	defs map[string]*FixtureDefinition
	// rawOFL caches the original OFL JSON per fixture ID so AI mapping can
	// inspect the full source document later.
	rawOFL map[string][]byte
	// store is the folder imported definitions are saved to (one JSON file
	// each) and loaded from at startup; empty keeps them in memory only.
	store string
}

// NewLibrary returns a library pre-populated with the built-in fixtures.
func NewLibrary() *Library {
	l := &Library{
		defs:   map[string]*FixtureDefinition{},
		rawOFL: map[string][]byte{},
	}
	for _, d := range Builtin() {
		d := d
		l.defs[d.ID] = &d
	}
	return l
}

// Add validates and stores a definition, replacing one with the same ID.
func (l *Library) Add(def *FixtureDefinition) error {
	if def == nil {
		return fmt.Errorf("nil fixture definition")
	}
	def.EnsureID()
	if err := def.Validate(); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.defs[def.ID] = def
	return nil
}

func cloneDefinition(src *FixtureDefinition) (*FixtureDefinition, error) {
	data, err := json.Marshal(src)
	if err != nil {
		return nil, err
	}
	var out FixtureDefinition
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Save validates, stores, and persists a user or imported fixture definition.
// Built-in definitions are read-only and must be duplicated first.
func (l *Library) Save(def *FixtureDefinition) (*FixtureDefinition, error) {
	if def == nil {
		return nil, errors.New("nil fixture definition")
	}
	cp, err := cloneDefinition(def)
	if err != nil {
		return nil, err
	}
	cp.Manufacturer = strings.TrimSpace(cp.Manufacturer)
	cp.Name = strings.TrimSpace(cp.Name)
	cp.Category = strings.TrimSpace(cp.Category)
	if cp.Manufacturer == "" {
		cp.Manufacturer = "Custom"
	}
	if cp.Source == "" {
		cp.Source = SourceUser
	}
	if cp.Source == SourceBuiltin {
		return nil, errors.New("built-in fixture definitions are read-only; duplicate to edit")
	}
	cp.EnsureID()
	if err := cp.Validate(); err != nil {
		return nil, err
	}

	l.mu.Lock()
	if existing, ok := l.defs[cp.ID]; ok && existing.Source == SourceBuiltin {
		l.mu.Unlock()
		return nil, fmt.Errorf("fixture %q is built-in and read-only; duplicate it to customize", cp.ID)
	}
	l.defs[cp.ID] = cp
	l.mu.Unlock()

	if err := l.persist(cp); err != nil {
		return cp, fmt.Errorf("saved %q in memory, but failed to persist: %w", cp.Name, err)
	}
	return cp, nil
}

// Duplicate deep-clones an existing definition (including built-ins) as a new
// editable user fixture with a unique ID and persists it.
func (l *Library) Duplicate(id, newName string) (*FixtureDefinition, error) {
	orig, ok := l.Get(id)
	if !ok {
		return nil, fmt.Errorf("unknown fixture type %q", id)
	}
	cp, err := cloneDefinition(orig)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(newName)
	if name == "" {
		name = orig.Name + " Copy"
	}
	cp.Name = name
	cp.Source = SourceUser
	if cp.Manufacturer == "" {
		cp.Manufacturer = "Custom"
	}

	baseID := MakeID(cp.Manufacturer, cp.Name)
	l.mu.RLock()
	cand := baseID
	for suffix := 2; ; suffix++ {
		if _, exists := l.defs[cand]; !exists {
			break
		}
		cand = fmt.Sprintf("%s-%d", baseID, suffix)
	}
	l.mu.RUnlock()
	cp.ID = cand

	return l.Save(cp)
}

// Delete removes a non-builtin fixture definition from memory and from the
// persistent fixture store.
func (l *Library) Delete(id string) error {
	l.mu.Lock()
	existing, ok := l.defs[id]
	if !ok {
		l.mu.Unlock()
		return fmt.Errorf("unknown fixture type %q", id)
	}
	if existing.Source == SourceBuiltin {
		l.mu.Unlock()
		return fmt.Errorf("built-in fixture %q cannot be deleted", id)
	}
	delete(l.defs, id)
	delete(l.rawOFL, id)
	dir := l.store
	l.mu.Unlock()

	if dir != "" {
		path := l.storePath(dir, id)
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("delete fixture file: %w", err)
		}
		_ = os.Remove(l.rawOFLPath(dir, id))
	}
	return nil
}

// RawOFL returns the original raw OFL JSON for id if it was imported from OFL.
func (l *Library) RawOFL(id string) ([]byte, bool) {
	l.mu.RLock()
	if data, ok := l.rawOFL[id]; ok && len(data) > 0 {
		l.mu.RUnlock()
		return data, true
	}
	dir := l.store
	l.mu.RUnlock()

	if dir != "" {
		if data, err := os.ReadFile(l.rawOFLPath(dir, id)); err == nil && len(data) > 0 {
			l.mu.Lock()
			l.rawOFL[id] = data
			l.mu.Unlock()
			return data, true
		}
	}
	return nil, false
}

// HasRawOFL reports whether raw OFL source JSON is cached for id.
func (l *Library) HasRawOFL(id string) bool {
	_, ok := l.RawOFL(id)
	return ok
}

// Get returns the definition with the given ID.
func (l *Library) Get(id string) (*FixtureDefinition, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	d, ok := l.defs[id]
	return d, ok
}

// List returns all definitions sorted by manufacturer and name.
func (l *Library) List() []*FixtureDefinition {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]*FixtureDefinition, 0, len(l.defs))
	for _, d := range l.defs {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Manufacturer != out[j].Manufacturer {
			return out[i].Manufacturer < out[j].Manufacturer
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// ImportFile imports an OFL (.json) or GDTF (.gdtf) file and adds it.
func (l *Library) ImportFile(path string) (*FixtureDefinition, error) {
	var (
		def    *FixtureDefinition
		rawOFL []byte
		err    error
	)
	switch strings.ToLower(filepath.Ext(path)) {
	case ".gdtf":
		def, err = ImportGDTFFile(path)
	case ".json":
		rawOFL, err = os.ReadFile(path)
		if err == nil {
			hint := ""
			if dir := filepath.Base(filepath.Dir(path)); dir != "." && dir != string(filepath.Separator) {
				hint = prettifyKey(dir)
			}
			def, err = ParseOFL(rawOFL, hint)
		}
	default:
		return nil, fmt.Errorf("unsupported fixture file type %q (expected .json or .gdtf)", filepath.Ext(path))
	}
	if err != nil {
		return nil, err
	}
	if err := l.Add(def); err != nil {
		return nil, err
	}
	if len(rawOFL) > 0 {
		l.mu.Lock()
		l.rawOFL[def.ID] = rawOFL
		dir := l.store
		l.mu.Unlock()
		if dir != "" {
			_ = os.WriteFile(l.rawOFLPath(dir, def.ID), rawOFL, 0o644)
		}
	}
	if err := l.persist(def); err != nil {
		return def, fmt.Errorf("imported %q, but it could not be saved to the fixture library: %w", def.Name, err)
	}
	return def, nil
}

// UseStore loads every definition saved in dir and saves future imports
// there. Unreadable files are skipped; their errors are returned together.
func (l *Library) UseStore(dir string) error {
	l.mu.Lock()
	l.store = dir
	l.mu.Unlock()

	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("fixture library: %w", err)
	}
	var errs []error
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".json") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		var def FixtureDefinition
		if err := json.Unmarshal(data, &def); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		if err := l.Add(&def); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
		}
	}
	return errors.Join(errs...)
}

var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func (l *Library) storePath(dir, id string) string {
	name := strings.Trim(unsafeFileChars.ReplaceAllString(id, "_"), "._")
	if name == "" {
		name = "fixture"
	}
	return filepath.Join(dir, name+".json")
}

func (l *Library) rawOFLPath(dir, id string) string {
	name := strings.Trim(unsafeFileChars.ReplaceAllString(id, "_"), "._")
	if name == "" {
		name = "fixture"
	}
	return filepath.Join(dir, name+".ofl.raw")
}

// persist writes def to the store folder (atomically), if one is set.
func (l *Library) persist(def *FixtureDefinition) error {
	l.mu.RLock()
	dir := l.store
	l.mu.RUnlock()
	if dir == "" {
		return nil
	}
	data, err := json.MarshalIndent(def, "", "  ")
	if err != nil {
		return err
	}
	path := l.storePath(dir, def.ID)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
