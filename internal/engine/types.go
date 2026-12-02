// Package engine implements the real-time DMX render engine.
//
// All mutable engine state is owned by a single render goroutine. Inputs (UI,
// MIDI, OSC, hardware desks, ...) never touch that state directly; they submit
// Commands through Dispatch, which are applied at the start of the next frame.
// This keeps the output timing deterministic and the engine free of locks on
// the hot path.
package engine

import "math"

// ChannelsPerUniverse is the number of slots in a DMX512 universe.
const ChannelsPerUniverse = 512

// MaxUniverses is a sanity limit for the number of universes the engine renders.
const MaxUniverses = 256

// Address identifies a single DMX slot. Both fields are 1-based, matching how
// lighting operators talk about addresses ("universe 1, channel 1").
type Address struct {
	Universe int `json:"universe"`
	Channel  int `json:"channel"`
}

// Valid reports whether the address lies inside the given universe count.
func (a Address) Valid(universes int) bool {
	return a.Universe >= 1 && a.Universe <= universes && a.Channel >= 1 && a.Channel <= ChannelsPerUniverse
}

// MergeMode selects how values from multiple sources are combined on a slot.
type MergeMode uint8

const (
	// MergeHTP — "highest takes precedence". Typical for intensity channels.
	MergeHTP MergeMode = iota
	// MergeLTP — "latest takes precedence". Typical for position, colour, beam.
	MergeLTP
)

func (m MergeMode) String() string {
	if m == MergeLTP {
		return "LTP"
	}
	return "HTP"
}

// ChannelInfo describes how the engine treats one DMX slot. It is derived from
// the patch: unpatched slots behave like generic dimmers (HTP + intensity).
type ChannelInfo struct {
	Merge MergeMode
	// Intensity slots are scaled by the grand master and zeroed by blackout.
	Intensity bool
	// FineOffset, when non-zero, makes this a 16-bit coarse slot whose fine
	// byte is located FineOffset slots away from the coarse slot (same
	// universe; usually +1, but fixture formats allow arbitrary placement).
	FineOffset int
	// IsFine marks the fine half of a 16-bit pair. Its value is written by the
	// coarse slot; direct values on it are ignored.
	IsFine bool
	// Default is the value output when no source contributes (0..1).
	Default float64
}

// DefaultChannelInfo is the behaviour of an unpatched slot.
func DefaultChannelInfo() ChannelInfo {
	return ChannelInfo{Merge: MergeHTP, Intensity: true}
}

// Clamp01 restricts v to [0, 1] and maps NaN to 0.
func Clamp01(v float64) float64 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

// To8Bit converts a normalised value to a DMX byte.
func To8Bit(v float64) byte {
	return byte(math.Round(Clamp01(v) * 255))
}

// Split16 converts a normalised value to a coarse/fine DMX byte pair.
func Split16(v float64) (coarse, fine byte) {
	v16 := uint16(math.Round(Clamp01(v) * 65535))
	return byte(v16 >> 8), byte(v16 & 0xFF)
}

// Join16 is the inverse of Split16.
func Join16(coarse, fine byte) float64 {
	return float64(uint16(coarse)<<8|uint16(fine)) / 65535
}

// Sink receives rendered universes. Implementations must not block for long:
// they are called from the render goroutine every frame.
type Sink interface {
	SendUniverse(universe int, data [ChannelsPerUniverse]byte) error
}

// SinkFunc adapts a function to the Sink interface.
type SinkFunc func(universe int, data [ChannelsPerUniverse]byte) error

// SendUniverse implements Sink.
func (f SinkFunc) SendUniverse(universe int, data [ChannelsPerUniverse]byte) error {
	return f(universe, data)
}

// UniverseFrame carries the DMX values of one universe to the UI.
type UniverseFrame struct {
	Universe int   `json:"universe"`
	Values   []int `json:"values"`
}

// Frame is the throttled state broadcast sent to observers (e.g. the UI).
// Only universes whose output changed since the last broadcast are included.
type Frame struct {
	Seq         uint64          `json:"seq"`
	FPS         float64         `json:"fps"`
	GrandMaster float64         `json:"grandMaster"`
	Blackout    bool            `json:"blackout"`
	Universes   []UniverseFrame `json:"universes"`
}

// Stats is a point-in-time view of engine health.
type Stats struct {
	FPS         float64 `json:"fps"`
	TargetFPS   float64 `json:"targetFps"`
	Frames      uint64  `json:"frames"`
	Universes   int     `json:"universes"`
	GrandMaster float64 `json:"grandMaster"`
	Blackout    bool    `json:"blackout"`
	SinkErrors  uint64  `json:"sinkErrors"`
	Dropped     uint64  `json:"droppedCommands"`
}
