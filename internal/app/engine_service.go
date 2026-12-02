package app

import (
	"context"
	"fmt"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"lumenos/internal/engine"
	"lumenos/internal/output"
)

// EngineService exposes live control of the DMX engine. It also owns the
// application lifecycle hooks of the console (engine start/stop, event pumps).
type EngineService struct {
	c *Console
}

// NewEngineService creates the service.
func NewEngineService(c *Console) *EngineService { return &EngineService{c: c} }

// ServiceStartup starts the engine and the event pumps.
func (s *EngineService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	app := application.Get()
	s.c.SetEmitter(func(name string, data any) {
		if app != nil {
			app.Event.Emit(name, data)
		}
	})
	s.c.Engine.SetOnFrame(func(f engine.Frame) {
		if app != nil {
			app.Event.Emit(EventFrame, f)
		}
	})
	if err := s.c.Start(); err != nil {
		return err
	}
	go s.pumpOutputStatus(ctx, app)
	return nil
}

// ServiceShutdown stops the engine and closes all outputs.
func (s *EngineService) ServiceShutdown() error {
	s.c.Stop()
	return nil
}

func (s *EngineService) pumpOutputStatus(ctx context.Context, app *application.App) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if app != nil {
				app.Event.Emit(EventOutputsStatus, s.c.Outputs.Statuses())
			}
		}
	}
}

// EngineStatus is a snapshot of engine health and output status.
type EngineStatus struct {
	Stats   engine.Stats          `json:"stats"`
	Outputs []output.OutputStatus `json:"outputs"`
}

// GetStatus returns engine statistics and output status.
func (s *EngineService) GetStatus() EngineStatus {
	return EngineStatus{Stats: s.c.Engine.Stats(), Outputs: s.c.Outputs.Statuses()}
}

// GetUniverse returns the current output values (0..255) of a universe.
func (s *EngineService) GetUniverse(universe int) ([]int, error) {
	data, ok := s.c.Engine.Universe(universe)
	if !ok {
		return nil, fmt.Errorf("universe %d does not exist", universe)
	}
	out := make([]int, len(data))
	for i, b := range data {
		out[i] = int(b)
	}
	return out, nil
}

// SetChannel sets a direct channel test fader (value 0..1).
func (s *EngineService) SetChannel(universe, channel int, value float64) {
	s.c.Engine.Dispatch(engine.SetFaderValue{
		Source:  SourceChannels,
		Address: engine.Address{Universe: universe, Channel: channel},
		Value:   value,
	})
}

// ReleaseChannel removes a channel test fader contribution.
func (s *EngineService) ReleaseChannel(universe, channel int) {
	s.c.Engine.Dispatch(engine.ReleaseFaderValue{
		Source:  SourceChannels,
		Address: engine.Address{Universe: universe, Channel: channel},
	})
}

// ReleaseAllChannels clears all channel test faders.
func (s *EngineService) ReleaseAllChannels() {
	s.c.Engine.Dispatch(engine.ReleaseSource{Source: SourceChannels})
}

// ChannelValue is one active channel test fader value.
type ChannelValue struct {
	Universe int     `json:"universe"`
	Channel  int     `json:"channel"`
	Value    float64 `json:"value"`
}

// GetChannelFaders returns all active channel test fader values.
func (s *EngineService) GetChannelFaders() []ChannelValue {
	vals := s.c.Engine.SourceValues(SourceChannels)
	out := make([]ChannelValue, 0, len(vals))
	for _, v := range vals {
		out = append(out, ChannelValue{Universe: v.Address.Universe, Channel: v.Address.Channel, Value: v.Value})
	}
	return out
}

// SetOverride parks a slot at a value, bypassing masters and blackout.
func (s *EngineService) SetOverride(universe, channel int, value float64) {
	s.c.Engine.Dispatch(engine.SetChannelOverride{Address: engine.Address{Universe: universe, Channel: channel}, Value: value})
}

// ClearOverride removes a park.
func (s *EngineService) ClearOverride(universe, channel int) {
	s.c.Engine.Dispatch(engine.ClearChannelOverride{Address: engine.Address{Universe: universe, Channel: channel}})
}

// ClearOverrides removes all parks.
func (s *EngineService) ClearOverrides() {
	s.c.Engine.Dispatch(engine.ClearAllOverrides{})
}

// SetGrandMaster sets the grand master (0..1).
func (s *EngineService) SetGrandMaster(level float64) {
	s.c.Engine.Dispatch(engine.SetGrandMaster{Level: level})
}

// SetBlackout enables or disables blackout.
func (s *EngineService) SetBlackout(on bool) {
	s.c.Engine.Dispatch(engine.Blackout{On: on})
}
