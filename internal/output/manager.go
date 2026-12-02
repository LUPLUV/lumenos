package output

import (
	"errors"
	"fmt"
	"reflect"
	"sync"
)

// DriverType identifies an output protocol.
type DriverType string

const (
	DriverArtNet DriverType = "artnet"
	DriverEnttec DriverType = "enttec"
)

// OutputConfig is the persisted configuration of one output. Exactly one of
// ArtNet / Enttec is set, depending on Type.
type OutputConfig struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Type    DriverType    `json:"type"`
	Enabled bool          `json:"enabled"`
	ArtNet  *ArtNetConfig `json:"artnet,omitempty"`
	Enttec  *EnttecConfig `json:"enttec,omitempty"`
}

// Universes returns the engine universes this output consumes.
func (c OutputConfig) Universes() []int {
	switch {
	case c.Type == DriverArtNet && c.ArtNet != nil:
		out := make([]int, 0, len(c.ArtNet.Universes))
		for _, m := range c.ArtNet.Universes {
			out = append(out, m.Universe)
		}
		return out
	case c.Type == DriverEnttec && c.Enttec != nil:
		return []int{c.Enttec.Universe}
	}
	return nil
}

// OutputStatus combines the configuration of an output with its live status.
type OutputStatus struct {
	Config OutputConfig `json:"config"`
	Status Status       `json:"status"`
}

// DriverFactory builds a driver from a configuration. Exposed for tests.
type DriverFactory func(OutputConfig) (OutputDriver, error)

// DefaultFactory constructs the built-in drivers.
func DefaultFactory(cfg OutputConfig) (OutputDriver, error) {
	switch cfg.Type {
	case DriverArtNet:
		if cfg.ArtNet == nil {
			return nil, errors.New("artnet: missing configuration")
		}
		return NewArtNetDriver(*cfg.ArtNet)
	case DriverEnttec:
		if cfg.Enttec == nil {
			return nil, errors.New("enttec: missing configuration")
		}
		return NewEnttecDriver(*cfg.Enttec)
	default:
		return nil, fmt.Errorf("unknown output type %q", cfg.Type)
	}
}

type managedOutput struct {
	cfg    OutputConfig
	driver OutputDriver
	err    error
}

// Manager routes engine universes to any number of outputs. It implements the
// engine's Sink interface.
type Manager struct {
	factory DriverFactory

	mu      sync.RWMutex
	outputs []*managedOutput
	routes  map[int][]OutputDriver
}

// NewManager creates an empty manager. A nil factory uses DefaultFactory.
func NewManager(factory DriverFactory) *Manager {
	if factory == nil {
		factory = DefaultFactory
	}
	return &Manager{factory: factory, routes: map[int][]OutputDriver{}}
}

// Apply reconciles the running outputs with the given configuration: unchanged
// outputs keep running, changed ones are restarted, removed ones are stopped.
// Errors of individual outputs are reported in their status and joined into
// the returned error; other outputs are still applied.
func (m *Manager) Apply(configs []OutputConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing := map[string]*managedOutput{}
	for _, o := range m.outputs {
		existing[o.cfg.ID] = o
	}
	seen := map[string]bool{}
	var errs []error
	next := make([]*managedOutput, 0, len(configs))

	for _, cfg := range configs {
		if cfg.ID == "" {
			errs = append(errs, errors.New("output without ID"))
			continue
		}
		if seen[cfg.ID] {
			errs = append(errs, fmt.Errorf("duplicate output ID %q", cfg.ID))
			continue
		}
		seen[cfg.ID] = true

		if old, ok := existing[cfg.ID]; ok {
			if reflect.DeepEqual(old.cfg, cfg) && old.err == nil {
				next = append(next, old)
				delete(existing, cfg.ID)
				continue
			}
			if old.driver != nil {
				_ = old.driver.Stop()
			}
			delete(existing, cfg.ID)
		}

		mo := &managedOutput{cfg: cfg}
		if cfg.Enabled {
			drv, err := m.factory(cfg)
			if err == nil {
				err = drv.Start()
			}
			if err != nil {
				mo.err = err
				errs = append(errs, fmt.Errorf("%s: %w", displayName(cfg), err))
			} else {
				mo.driver = drv
			}
		}
		next = append(next, mo)
	}

	for _, o := range existing {
		if o.driver != nil {
			_ = o.driver.Stop()
		}
	}
	m.outputs = next
	m.rebuildRoutes()
	return errors.Join(errs...)
}

func displayName(c OutputConfig) string {
	if c.Name != "" {
		return c.Name
	}
	return c.ID
}

func (m *Manager) rebuildRoutes() {
	m.routes = map[int][]OutputDriver{}
	for _, o := range m.outputs {
		if o.driver == nil {
			continue
		}
		for _, u := range o.cfg.Universes() {
			m.routes[u] = append(m.routes[u], o.driver)
		}
	}
}

// SendUniverse fans a universe out to every output that routes it.
func (m *Manager) SendUniverse(universe int, data [UniverseSize]byte) error {
	m.mu.RLock()
	drivers := m.routes[universe]
	m.mu.RUnlock()
	var errs []error
	for _, d := range drivers {
		if err := d.SendUniverse(universe, data); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Configs returns the current output configuration.
func (m *Manager) Configs() []OutputConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]OutputConfig, len(m.outputs))
	for i, o := range m.outputs {
		out[i] = o.cfg
	}
	return out
}

// Statuses returns the configuration and live status of every output.
func (m *Manager) Statuses() []OutputStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]OutputStatus, 0, len(m.outputs))
	for _, o := range m.outputs {
		st := Status{State: StateStopped, Message: "disabled"}
		switch {
		case o.err != nil:
			st = Status{State: StateError, Message: o.err.Error()}
		case o.driver != nil:
			if r, ok := o.driver.(StatusReporter); ok {
				st = r.Status()
			} else {
				st = Status{State: StateRunning}
			}
		}
		out = append(out, OutputStatus{Config: o.cfg, Status: st})
	}
	return out
}

// StopAll stops every running output.
func (m *Manager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, o := range m.outputs {
		if o.driver != nil {
			_ = o.driver.Stop()
			o.driver = nil
		}
	}
	m.routes = map[int][]OutputDriver{}
}
