// Package output contains DMX output protocol drivers (Art-Net, Enttec DMX USB
// Pro) and the OutputManager that routes engine universes to them.
package output

// UniverseSize is the number of slots in a DMX512 universe.
const UniverseSize = 512

// OutputDriver is implemented by every DMX output (network or hardware).
//
// SendUniverse is called from the engine's render loop at the DMX refresh rate
// and therefore must not block for significant time. Drivers that talk to slow
// devices should buffer the latest frame and write asynchronously.
type OutputDriver interface {
	Start() error
	Stop() error
	SendUniverse(universe int, data [UniverseSize]byte) error
}

// State is the connection state of a driver.
type State string

const (
	StateStopped    State = "stopped"
	StateRunning    State = "running"
	StateError      State = "error"
	StateConnecting State = "connecting"
)

// Status is reported by drivers that implement StatusReporter.
type Status struct {
	State       State   `json:"state"`
	Message     string  `json:"message"`
	PacketsSent uint64  `json:"packetsSent"`
	Errors      uint64  `json:"errors"`
	FPS         float64 `json:"fps"`
}

// StatusReporter is an optional interface for drivers that expose their status.
type StatusReporter interface {
	Status() Status
}
