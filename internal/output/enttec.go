package output

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

// Enttec DMX USB Pro widget protocol constants.
const (
	EnttecStartDelimiter byte = 0x7E
	EnttecEndDelimiter   byte = 0xE7
	EnttecLabelSendDMX   byte = 6
	enttecDMXStartCode   byte = 0x00
	enttecBaudRate            = 57600 // ignored by the FTDI virtual COM port, but required
	enttecReconnectDelay      = 2 * time.Second
)

// BuildEnttecPacket encodes an "Output Only Send DMX Packet Request" (label 6):
//
//	0x7E | label | len LSB | len MSB | start code 0x00 | 512 slots | 0xE7
//
// The length field covers the start code plus the slots (513 bytes).
func BuildEnttecPacket(data [UniverseSize]byte) []byte {
	payloadLen := 1 + UniverseSize
	pkt := make([]byte, 0, 4+payloadLen+1)
	pkt = append(pkt,
		EnttecStartDelimiter,
		EnttecLabelSendDMX,
		byte(payloadLen&0xFF),
		byte(payloadLen>>8),
		enttecDMXStartCode,
	)
	pkt = append(pkt, data[:]...)
	pkt = append(pkt, EnttecEndDelimiter)
	return pkt
}

// SerialPortInfo describes a serial port found by DiscoverSerialPorts.
type SerialPortInfo struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	VID          string `json:"vid"`
	PID          string `json:"pid"`
	SerialNumber string `json:"serialNumber"`
	IsUSB        bool   `json:"isUsb"`
	// LikelyEnttec is true for FTDI FT245/FT232 devices (VID 0403, PID 6001),
	// which is what the DMX USB Pro and most compatible widgets enumerate as.
	LikelyEnttec bool `json:"likelyEnttec"`
}

// DiscoverSerialPorts lists serial ports with USB details where available.
func DiscoverSerialPorts() ([]SerialPortInfo, error) {
	detailed, err := enumerator.GetDetailedPortsList()
	if err == nil {
		out := make([]SerialPortInfo, 0, len(detailed))
		for _, p := range detailed {
			info := SerialPortInfo{
				Name:         p.Name,
				Description:  p.Product,
				VID:          strings.ToUpper(p.VID),
				PID:          strings.ToUpper(p.PID),
				SerialNumber: p.SerialNumber,
				IsUSB:        p.IsUSB,
			}
			info.LikelyEnttec = info.VID == "0403" && info.PID == "6001"
			out = append(out, info)
		}
		return out, nil
	}
	// Fall back to the plain port list.
	names, err2 := serial.GetPortsList()
	if err2 != nil {
		return nil, errors.Join(err, err2)
	}
	out := make([]SerialPortInfo, 0, len(names))
	for _, n := range names {
		out = append(out, SerialPortInfo{Name: n})
	}
	return out, nil
}

// EnttecConfig configures an Enttec DMX USB Pro output.
type EnttecConfig struct {
	Port     string `json:"port"`
	Universe int    `json:"universe"`
}

// EnttecDriver writes DMX frames to an Enttec DMX USB Pro. Frames are handed
// over through a single-slot mailbox to a writer goroutine so the render loop
// never blocks on USB I/O. The driver reconnects automatically after errors.
type EnttecDriver struct {
	cfg EnttecConfig

	mu      sync.Mutex
	pending [UniverseSize]byte
	hasNew  bool
	state   State
	lastErr error

	wake    chan struct{}
	stop    chan struct{}
	done    chan struct{}
	running bool

	open    func(port string) (serial.Port, error)
	fps     fpsCounter
	packets atomic.Uint64
	errors  atomic.Uint64
}

// NewEnttecDriver returns a stopped driver.
func NewEnttecDriver(cfg EnttecConfig) (*EnttecDriver, error) {
	if cfg.Port == "" {
		return nil, errors.New("enttec: no serial port selected")
	}
	if cfg.Universe < 1 {
		return nil, fmt.Errorf("enttec: invalid universe %d", cfg.Universe)
	}
	return &EnttecDriver{cfg: cfg, state: StateStopped, open: openSerial}, nil
}

func openSerial(port string) (serial.Port, error) {
	return serial.Open(port, &serial.Mode{
		BaudRate: enttecBaudRate,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.TwoStopBits,
	})
}

// Start launches the writer goroutine.
func (d *EnttecDriver) Start() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.running {
		return nil
	}
	d.running = true
	d.state = StateConnecting
	d.wake = make(chan struct{}, 1)
	d.stop = make(chan struct{})
	d.done = make(chan struct{})
	go d.writer(d.wake, d.stop, d.done)
	return nil
}

// Stop terminates the writer and closes the port.
func (d *EnttecDriver) Stop() error {
	d.mu.Lock()
	if !d.running {
		d.mu.Unlock()
		return nil
	}
	d.running = false
	close(d.stop)
	done := d.done
	d.mu.Unlock()
	<-done
	d.mu.Lock()
	d.state = StateStopped
	d.mu.Unlock()
	return nil
}

// SendUniverse stores the frame for the writer if the universe matches.
func (d *EnttecDriver) SendUniverse(universe int, data [UniverseSize]byte) error {
	if universe != d.cfg.Universe {
		return nil
	}
	d.mu.Lock()
	d.pending = data
	d.hasNew = true
	wake := d.wake
	running := d.running
	d.mu.Unlock()
	if !running {
		return errors.New("enttec: driver not started")
	}
	select {
	case wake <- struct{}{}:
	default:
	}
	return nil
}

func (d *EnttecDriver) setState(s State, err error) {
	d.mu.Lock()
	d.state, d.lastErr = s, err
	d.mu.Unlock()
}

func (d *EnttecDriver) writer(wake <-chan struct{}, stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	var port serial.Port
	defer func() {
		if port != nil {
			port.Close()
		}
	}()
	var nextAttempt time.Time

	for {
		select {
		case <-stop:
			return
		case <-wake:
		}

		if port == nil {
			if time.Now().Before(nextAttempt) {
				continue
			}
			p, err := d.open(d.cfg.Port)
			if err != nil {
				d.errors.Add(1)
				d.setState(StateError, fmt.Errorf("open %s: %w", d.cfg.Port, err))
				nextAttempt = time.Now().Add(enttecReconnectDelay)
				continue
			}
			port = p
			d.setState(StateRunning, nil)
		}

		d.mu.Lock()
		frame := d.pending
		d.hasNew = false
		d.mu.Unlock()

		if _, err := port.Write(BuildEnttecPacket(frame)); err != nil {
			d.errors.Add(1)
			d.setState(StateError, fmt.Errorf("write %s: %w", d.cfg.Port, err))
			port.Close()
			port = nil
			nextAttempt = time.Now().Add(enttecReconnectDelay)
			continue
		}
		d.packets.Add(1)
		d.fps.tick(d.cfg.Universe)
	}
}

// Status implements StatusReporter.
func (d *EnttecDriver) Status() Status {
	d.mu.Lock()
	defer d.mu.Unlock()
	st := Status{State: d.state, PacketsSent: d.packets.Load(), Errors: d.errors.Load(), FPS: d.fps.rate()}
	if d.lastErr != nil {
		st.Message = d.lastErr.Error()
	} else if d.state == StateRunning {
		st.Message = "connected to " + d.cfg.Port
	}
	return st
}
