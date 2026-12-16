package warp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/conn"
)

// socksBind is a WireGuard conn.Bind that sends UDP through a SOCKS5 proxy (UDP ASSOCIATE),
// so the WARP tunnel rides inside the user's existing VPN client.
type socksBind struct {
	proxy string // host:port of the SOCKS5 server

	mu    sync.Mutex
	ctrl  net.Conn // TCP control connection; the association lives as long as it does
	relay *net.UDPConn
}

func newSocksBind(proxy string) *socksBind { return &socksBind{proxy: proxy} }

type endpoint struct{ dst netip.AddrPort }

func (e *endpoint) ClearSrc()           {}
func (e *endpoint) SrcToString() string { return "" }
func (e *endpoint) DstToString() string { return e.dst.String() }
func (e *endpoint) DstToBytes() []byte  { b, _ := e.dst.MarshalBinary(); return b }
func (e *endpoint) DstIP() netip.Addr   { return e.dst.Addr() }
func (e *endpoint) SrcIP() netip.Addr   { return netip.Addr{} }

func (b *socksBind) ParseEndpoint(s string) (conn.Endpoint, error) {
	ap, err := netip.ParseAddrPort(s)
	if err != nil {
		return nil, err
	}
	return &endpoint{dst: ap}, nil
}

func (b *socksBind) BatchSize() int       { return 1 }
func (b *socksBind) SetMark(uint32) error { return nil }
func (b *socksBind) Open(uint16) ([]conn.ReceiveFunc, uint16, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.relay != nil {
		return nil, 0, conn.ErrBindAlreadyOpen
	}
	ctrl, relay, err := associate(b.proxy)
	if err != nil {
		return nil, 0, err
	}
	b.ctrl, b.relay = ctrl, relay
	return []conn.ReceiveFunc{b.receive(relay)}, uint16(relay.LocalAddr().(*net.UDPAddr).Port), nil
}

func (b *socksBind) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.relay != nil {
		b.relay.Close()
		b.ctrl.Close()
		b.relay, b.ctrl = nil, nil
	}
	return nil
}

func (b *socksBind) Send(bufs [][]byte, ep conn.Endpoint) error {
	b.mu.Lock()
	relay := b.relay
	b.mu.Unlock()
	if relay == nil {
		return net.ErrClosed
	}
	dst := ep.(*endpoint).dst
	hdr := socksUDPHeader(dst)
	for _, p := range bufs {
		pkt := make([]byte, 0, len(hdr)+len(p))
		pkt = append(append(pkt, hdr...), p...)
		if _, err := relay.Write(pkt); err != nil {
			return err
		}
	}
	return nil
}

func (b *socksBind) receive(relay *net.UDPConn) conn.ReceiveFunc {
	buf := make([]byte, 65535)
	return func(packets [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
		for {
			n, err := relay.Read(buf)
			if err != nil {
				return 0, err
			}
			src, off, ok := parseSocksUDP(buf[:n])
			if !ok {
				continue // malformed or fragmented: drop
			}
			sizes[0] = copy(packets[0], buf[off:n])
			eps[0] = &endpoint{dst: src}
			return 1, nil
		}
	}
}

// associate performs a no-auth SOCKS5 handshake and UDP ASSOCIATE.
func associate(proxy string) (net.Conn, *net.UDPConn, error) {
	c, err := net.DialTimeout("tcp", proxy, 5*time.Second)
	if err != nil {
		return nil, nil, err
	}
	c.SetDeadline(time.Now().Add(8 * time.Second))
	fail := func(e error) (net.Conn, *net.UDPConn, error) { c.Close(); return nil, nil, e }

	if _, err := c.Write([]byte{5, 1, 0}); err != nil {
		return fail(err)
	}
	var r [2]byte
	if _, err := io.ReadFull(c, r[:]); err != nil || r[0] != 5 || r[1] != 0 {
		return fail(fmt.Errorf("socks5 handshake refused by %s", proxy))
	}
	if _, err := c.Write([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return fail(err)
	}
	var h [4]byte
	if _, err := io.ReadFull(c, h[:]); err != nil {
		return fail(err)
	}
	if h[1] != 0 {
		return fail(fmt.Errorf("%s does not support UDP over SOCKS5 (reply %d)", proxy, h[1]))
	}
	var ip net.IP
	switch h[3] {
	case 1:
		ip = make(net.IP, 4)
	case 4:
		ip = make(net.IP, 16)
	default:
		return fail(errors.New("socks5: unsupported bind address type"))
	}
	if _, err := io.ReadFull(c, ip); err != nil {
		return fail(err)
	}
	var p [2]byte
	if _, err := io.ReadFull(c, p[:]); err != nil {
		return fail(err)
	}
	c.SetDeadline(time.Time{})
	host, _, _ := net.SplitHostPort(proxy)
	if ip.IsUnspecified() {
		ip = net.ParseIP(host)
	}
	relay, err := net.DialUDP("udp", nil, &net.UDPAddr{IP: ip, Port: int(binary.BigEndian.Uint16(p[:]))})
	if err != nil {
		return fail(err)
	}
	return c, relay, nil
}

func socksUDPHeader(dst netip.AddrPort) []byte {
	h := []byte{0, 0, 0}
	if dst.Addr().Is4() {
		a := dst.Addr().As4()
		h = append(append(h, 1), a[:]...)
	} else {
		a := dst.Addr().As16()
		h = append(append(h, 4), a[:]...)
	}
	return binary.BigEndian.AppendUint16(h, dst.Port())
}

func parseSocksUDP(b []byte) (netip.AddrPort, int, bool) {
	if len(b) < 10 || b[2] != 0 {
		return netip.AddrPort{}, 0, false
	}
	switch b[3] {
	case 1:
		a, _ := netip.AddrFromSlice(b[4:8])
		return netip.AddrPortFrom(a, binary.BigEndian.Uint16(b[8:10])), 10, true
	case 4:
		if len(b) < 22 {
			return netip.AddrPort{}, 0, false
		}
		a, _ := netip.AddrFromSlice(b[4:20])
		return netip.AddrPortFrom(a, binary.BigEndian.Uint16(b[20:22])), 22, true
	}
	return netip.AddrPort{}, 0, false
}
