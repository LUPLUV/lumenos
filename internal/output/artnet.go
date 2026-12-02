package output

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
)

// Art-Net protocol constants (Art-Net 4 specification).
const (
	ArtNetPort               = 6454
	ArtNetProtocolVer        = 14
	OpDmx             uint16 = 0x5000
	artDmxHeaderLen          = 18
)

var artNetID = [8]byte{'A', 'r', 't', '-', 'N', 'e', 't', 0}

// PortAddress is the 15-bit Art-Net universe address: Net (7 bit) | SubNet (4
// bit) | Universe (4 bit).
type PortAddress uint16

// NewPortAddress composes a port address. Values are masked to their bit widths.
func NewPortAddress(netNum, subNet, universe int) PortAddress {
	return PortAddress(uint16(netNum&0x7F)<<8 | uint16(subNet&0x0F)<<4 | uint16(universe&0x0F))
}

// Net returns the 7-bit Net part.
func (p PortAddress) Net() int { return int(p>>8) & 0x7F }

// SubNet returns the 4-bit SubNet part.
func (p PortAddress) SubNet() int { return int(p>>4) & 0x0F }

// Universe returns the 4-bit Universe part.
func (p PortAddress) Universe() int { return int(p) & 0x0F }

// SubUni returns the low byte transmitted in ArtDmx (SubNet << 4 | Universe).
func (p PortAddress) SubUni() byte { return byte(p & 0xFF) }

func (p PortAddress) String() string {
	return fmt.Sprintf("%d:%d:%d", p.Net(), p.SubNet(), p.Universe())
}

// BuildArtDmx encodes an ArtDmx packet. len(data) is rounded up to an even
// number in the range 2..512 as required by the specification.
func BuildArtDmx(sequence, physical byte, addr PortAddress, data []byte) []byte {
	n := len(data)
	if n > UniverseSize {
		n = UniverseSize
	}
	length := n
	if length < 2 {
		length = 2
	}
	if length%2 == 1 {
		length++
	}
	pkt := make([]byte, artDmxHeaderLen+length)
	copy(pkt[0:8], artNetID[:])
	binary.LittleEndian.PutUint16(pkt[8:10], OpDmx)
	binary.BigEndian.PutUint16(pkt[10:12], ArtNetProtocolVer)
	pkt[12] = sequence
	pkt[13] = physical
	pkt[14] = addr.SubUni()
	pkt[15] = byte(addr.Net())
	binary.BigEndian.PutUint16(pkt[16:18], uint16(length))
	copy(pkt[18:], data[:n])
	return pkt
}

// ArtDmxPacket is a decoded ArtDmx packet.
type ArtDmxPacket struct {
	Sequence byte
	Physical byte
	Address  PortAddress
	Data     []byte
}

// ParseArtDmx decodes an ArtDmx packet (used by tests and future input support).
func ParseArtDmx(pkt []byte) (ArtDmxPacket, error) {
	if len(pkt) < artDmxHeaderLen {
		return ArtDmxPacket{}, errors.New("artnet: packet too short")
	}
	if [8]byte(pkt[0:8]) != artNetID {
		return ArtDmxPacket{}, errors.New("artnet: invalid ID")
	}
	if op := binary.LittleEndian.Uint16(pkt[8:10]); op != OpDmx {
		return ArtDmxPacket{}, fmt.Errorf("artnet: not an ArtDmx packet (opcode 0x%04x)", op)
	}
	length := int(binary.BigEndian.Uint16(pkt[16:18]))
	if length > UniverseSize || artDmxHeaderLen+length > len(pkt) {
		return ArtDmxPacket{}, errors.New("artnet: invalid length")
	}
	return ArtDmxPacket{
		Sequence: pkt[12],
		Physical: pkt[13],
		Address:  PortAddress(uint16(pkt[15]&0x7F)<<8 | uint16(pkt[14])),
		Data:     pkt[18 : 18+length],
	}, nil
}

// ArtNetUniverseMap maps an internal (1-based) universe to an Art-Net port address.
type ArtNetUniverseMap struct {
	Universe int `json:"universe"`
	Net      int `json:"net"`
	SubNet   int `json:"subNet"`
	Uni      int `json:"uni"`
}

// PortAddress returns the mapped Art-Net port address.
func (m ArtNetUniverseMap) PortAddress() PortAddress {
	return NewPortAddress(m.Net, m.SubNet, m.Uni)
}

// DefaultArtNetMapping maps internal universe u to Art-Net port address u-1,
// the common convention ("universe 1" = 0:0:0).
func DefaultArtNetMapping(u int) ArtNetUniverseMap {
	pa := PortAddress(max(u-1, 0) & 0x7FFF)
	return ArtNetUniverseMap{Universe: u, Net: pa.Net(), SubNet: pa.SubNet(), Uni: pa.Universe()}
}

// ArtNetConfig configures an Art-Net output.
type ArtNetConfig struct {
	// TargetIP is a unicast or (directed) broadcast address, e.g. 2.255.255.255.
	TargetIP string `json:"targetIp"`
	// BindIP optionally selects the local interface address to send from.
	BindIP string `json:"bindIp"`
	// Universes routes engine universes to Art-Net port addresses.
	Universes []ArtNetUniverseMap `json:"universes"`
}

// ArtNetDriver sends ArtDmx packets via UDP.
type ArtNetDriver struct {
	cfg    ArtNetConfig
	routes map[int]PortAddress

	mu   sync.Mutex
	conn net.PacketConn
	dst  *net.UDPAddr
	seq  map[PortAddress]byte
	err  error

	fps     fpsCounter
	packets atomic.Uint64
	errors  atomic.Uint64
}

// NewArtNetDriver validates cfg and returns a stopped driver.
func NewArtNetDriver(cfg ArtNetConfig) (*ArtNetDriver, error) {
	if net.ParseIP(cfg.TargetIP) == nil {
		return nil, fmt.Errorf("artnet: invalid target IP %q", cfg.TargetIP)
	}
	if cfg.BindIP != "" && net.ParseIP(cfg.BindIP) == nil {
		return nil, fmt.Errorf("artnet: invalid bind IP %q", cfg.BindIP)
	}
	d := &ArtNetDriver{cfg: cfg, routes: map[int]PortAddress{}, seq: map[PortAddress]byte{}}
	for _, m := range cfg.Universes {
		if m.Universe < 1 {
			return nil, fmt.Errorf("artnet: invalid universe %d", m.Universe)
		}
		d.routes[m.Universe] = m.PortAddress()
	}
	return d, nil
}

// Start opens the UDP socket. Go enables SO_BROADCAST on UDP sockets by default,
// so broadcast targets work without extra socket options.
func (d *ArtNetDriver) Start() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn != nil {
		return nil
	}
	local := ":0"
	if d.cfg.BindIP != "" {
		local = net.JoinHostPort(d.cfg.BindIP, "0")
	}
	conn, err := net.ListenPacket("udp4", local)
	if err != nil {
		d.err = err
		return fmt.Errorf("artnet: listen: %w", err)
	}
	dst, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(d.cfg.TargetIP, strconv.Itoa(ArtNetPort)))
	if err != nil {
		conn.Close()
		d.err = err
		return fmt.Errorf("artnet: resolve: %w", err)
	}
	d.conn, d.dst, d.err = conn, dst, nil
	return nil
}

// Stop closes the socket.
func (d *ArtNetDriver) Stop() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn == nil {
		return nil
	}
	err := d.conn.Close()
	d.conn = nil
	return err
}

// nextSequence returns the next sequence number for a port address. 0 means
// "sequencing disabled" in Art-Net, so the counter cycles 1..255.
func (d *ArtNetDriver) nextSequence(pa PortAddress) byte {
	s := d.seq[pa] + 1
	if s == 0 {
		s = 1
	}
	d.seq[pa] = s
	return s
}

// SendUniverse transmits a universe if it is routed by this driver.
func (d *ArtNetDriver) SendUniverse(universe int, data [UniverseSize]byte) error {
	pa, ok := d.routes[universe]
	if !ok {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn == nil {
		return errors.New("artnet: driver not started")
	}
	pkt := BuildArtDmx(d.nextSequence(pa), 0, pa, data[:])
	if _, err := d.conn.WriteTo(pkt, d.dst); err != nil {
		d.errors.Add(1)
		d.err = err
		return err
	}
	d.err = nil
	d.packets.Add(1)
	d.fps.tick(universe)
	return nil
}

// Status implements StatusReporter.
func (d *ArtNetDriver) Status() Status {
	d.mu.Lock()
	defer d.mu.Unlock()
	st := Status{State: StateStopped, PacketsSent: d.packets.Load(), Errors: d.errors.Load(), FPS: d.fps.rate()}
	switch {
	case d.err != nil:
		st.State, st.Message = StateError, d.err.Error()
	case d.conn != nil:
		st.State = StateRunning
		st.Message = fmt.Sprintf("→ %s:%d", d.cfg.TargetIP, ArtNetPort)
	}
	return st
}
