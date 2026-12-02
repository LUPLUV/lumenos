package app

import (
	"lumenos/internal/engine"
	"lumenos/internal/output"
)

// OutputService configures DMX outputs (Art-Net, USB interfaces).
type OutputService struct {
	c *Console
}

// NewOutputService creates the service.
func NewOutputService(c *Console) *OutputService { return &OutputService{c: c} }

// GetOutputs returns all configured outputs with their live status.
func (s *OutputService) GetOutputs() []output.OutputStatus {
	return s.c.Outputs.Statuses()
}

// SetOutputs replaces the output configuration. Outputs that fail to start are
// kept in the configuration and report the error in their status; the error
// is also returned so the UI can show it.
func (s *OutputService) SetOutputs(configs []output.OutputConfig) ([]output.OutputStatus, error) {
	err := s.c.Outputs.Apply(configs)
	s.c.mu.Lock()
	s.c.show.Outputs = s.c.Outputs.Configs()
	s.c.markDirtyLocked()
	s.c.mu.Unlock()
	s.c.notifyShowChanged()
	return s.c.Outputs.Statuses(), err
}

// ListSerialPorts lists serial ports for USB DMX interfaces.
func (s *OutputService) ListSerialPorts() ([]output.SerialPortInfo, error) {
	return output.DiscoverSerialPorts()
}

// ListNetworkInterfaces lists IPv4 interfaces and their broadcast addresses.
func (s *OutputService) ListNetworkInterfaces() []output.NetworkInterface {
	return output.ListNetworkInterfaces()
}

// GetEngineStats returns engine statistics (FPS etc.).
func (s *OutputService) GetEngineStats() engine.Stats {
	return s.c.Engine.Stats()
}

// DefaultArtNetMapping returns the conventional Art-Net mapping for a universe.
func (s *OutputService) DefaultArtNetMapping(universe int) output.ArtNetUniverseMap {
	return output.DefaultArtNetMapping(universe)
}
