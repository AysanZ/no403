package warp

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

// Default domains sent through WARP: all of Google. A real test showed gemini.google.com saying
// "not supported in your country" through a Hetzner exit, and the web app loads from many Google
// domains, so routing only the API host isn't enough. This also covers Play Console, Firebase, etc.
var DefaultDomains = []string{
	"google.com", "googleapis.com", "gstatic.com", "googleusercontent.com", "ggpht.com",
	"googlevideo.com", "google.dev", "withgoogle.com", "googlesyndication.com", "gvt1.com", "gvt2.com",
	"cloudflare.com", // lets `rahyab doctor` see the WARP exit through this proxy
}

type Tunnel struct {
	dev  *device.Device
	tnet *netstack.Net
}

// Start brings up WARP in userspace. upstreamSocks is "host:port" of a SOCKS5 proxy with UDP support,
// or "" to connect to WARP directly.
func Start(a *Account, upstreamSocks string) (*Tunnel, error) {
	addrs := []netip.Addr{}
	for _, s := range []string{a.AddrV4, a.AddrV6} {
		if p, err := netip.ParsePrefix(s); err == nil {
			addrs = append(addrs, p.Addr())
		} else if ip, err := netip.ParseAddr(s); err == nil {
			addrs = append(addrs, ip)
		}
	}
	dns := []netip.Addr{netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("1.0.0.1")}
	tdev, tnet, err := netstack.CreateNetTUN(addrs, dns, 1280)
	if err != nil {
		return nil, err
	}
	var bind conn.Bind = conn.NewDefaultBind()
	if upstreamSocks != "" {
		bind = newSocksBind(upstreamSocks)
	}
	dev := device.NewDevice(tdev, bind, device.NewLogger(device.LogLevelSilent, ""))
	priv, err := b64ToHex(a.PrivateKey)
	if err != nil {
		return nil, err
	}
	peer, err := b64ToHex(a.PeerKey)
	if err != nil {
		return nil, err
	}
	cfg := fmt.Sprintf("private_key=%s\npublic_key=%s\nendpoint=%s\nallowed_ip=0.0.0.0/0\nallowed_ip=::/0\npersistent_keepalive_interval=25\n", priv, peer, a.Endpoint)
	if err := dev.IpcSet(cfg); err != nil {
		dev.Close()
		return nil, err
	}
	if err := dev.Up(); err != nil {
		dev.Close()
		return nil, err
	}
	return &Tunnel{dev: dev, tnet: tnet}, nil
}

func (t *Tunnel) Close() { t.dev.Close() }

func (t *Tunnel) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return t.tnet.DialContext(ctx, network, addr)
}

// Trace returns Cloudflare's view of the tunnel ("ip", "loc", "warp").
func (t *Tunnel) Trace(timeout time.Duration) (map[string]string, error) {
	c := &http.Client{Timeout: timeout, Transport: &http.Transport{DialContext: t.DialContext}}
	res, err := c.Get("https://www.cloudflare.com/cdn-cgi/trace")
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(res.Body)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok {
			out[k] = v
		}
	}
	return out, nil
}

// Router is a local HTTP proxy: matching hosts go through WARP, everything else through `upstream`
// (an http:// proxy URL) or directly when upstream is nil.
type Router struct {
	Tunnel   *Tunnel
	Upstream *url.URL
	Domains  []string
	All      bool
	Log      func(host string, viaWARP bool)
}

func (r *Router) viaWARP(host string) bool {
	if r.All {
		return true
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, d := range r.Domains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func (r *Router) dial(ctx context.Context, hostport string) (net.Conn, error) {
	host, _, _ := net.SplitHostPort(hostport)
	w := r.viaWARP(host)
	if r.Log != nil {
		r.Log(host, w)
	}
	if w {
		return r.Tunnel.DialContext(ctx, "tcp", hostport)
	}
	if r.Upstream == nil {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", hostport)
	}
	return connectVia(ctx, r.Upstream, hostport)
}

// connectVia opens a tunnel through an HTTP proxy with CONNECT.
func connectVia(ctx context.Context, proxy *url.URL, hostport string) (net.Conn, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "tcp", proxy.Host)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", hostport, hostport)
	br := bufio.NewReader(c)
	res, err := http.ReadResponse(br, &http.Request{Method: "CONNECT"})
	if err != nil {
		c.Close()
		return nil, err
	}
	if res.StatusCode != 200 {
		c.Close()
		return nil, fmt.Errorf("upstream CONNECT %s: %s", hostport, res.Status)
	}
	if br.Buffered() > 0 {
		return &bufferedConn{Conn: c, r: br}, nil
	}
	return c, nil
}

type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (b *bufferedConn) Read(p []byte) (int, error) { return b.r.Read(p) }

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if req.Method == http.MethodConnect {
		ctx, cancel := context.WithTimeout(req.Context(), 15*time.Second)
		up, err := r.dial(ctx, req.Host)
		cancel()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		hj, ok := w.(http.Hijacker)
		if !ok {
			up.Close()
			return
		}
		client, rw, err := hj.Hijack()
		if err != nil {
			up.Close()
			return
		}
		client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
		if rw.Reader.Buffered() > 0 {
			b, _ := rw.Reader.Peek(rw.Reader.Buffered())
			up.Write(b)
		}
		pipe(client, up)
		return
	}
	// Plain HTTP (absolute-form request).
	if req.URL.Host == "" {
		http.Error(w, "rahyab warp is a proxy", http.StatusBadRequest)
		return
	}
	tr := &http.Transport{DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) { return r.dial(ctx, addr) }}
	req.RequestURI = ""
	req.Header.Del("Proxy-Connection")
	res, err := tr.RoundTrip(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	for k, vs := range res.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	io.Copy(w, res.Body)
}

func pipe(a, b net.Conn) {
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn) {
		io.Copy(dst, src)
		if c, ok := dst.(interface{ CloseWrite() error }); ok {
			c.CloseWrite()
		}
		done <- struct{}{}
	}
	go cp(a, b)
	go cp(b, a)
	<-done
	// One side finished. Give the other a while to drain, then tear down.
	select {
	case <-done:
	case <-time.After(60 * time.Second):
	}
	a.Close()
	b.Close()
}
