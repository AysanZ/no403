// Package probe makes the network measurements: exit IP identity, service reachability, local proxies.
package probe

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// Route describes how a request leaves this machine.
type Route struct {
	Name  string   // "direct", or e.g. "socks5://127.0.0.1:12334"
	Proxy *url.URL // nil for direct
	// Family forces "tcp4" or "tcp6"; empty lets the OS choose.
	Family string
}

func Direct() Route { return Route{Name: "direct"} }

// Client returns an HTTP client for the route that does not follow redirects,
// so a 302 to a "not available in your country" page is visible.
func (r Route) Client(timeout time.Duration) *http.Client {
	d := &net.Dialer{Timeout: timeout}
	tr := &http.Transport{
		Proxy:               nil,
		TLSHandshakeTimeout: timeout,
		DisableKeepAlives:   true,
		ForceAttemptHTTP2:   true,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
	}
	if r.Proxy != nil {
		tr.Proxy = http.ProxyURL(r.Proxy)
	}
	if r.Family != "" {
		fam := r.Family
		tr.DialContext = func(ctx context.Context, _, addr string) (net.Conn, error) {
			return d.DialContext(ctx, fam, addr)
		}
	} else {
		tr.DialContext = d.DialContext
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// Response is a compact result of one request.
type Response struct {
	Code    int
	Body    string // first 4 KiB
	Latency time.Duration
	Err     error
	ErrKind ErrKind
}

type ErrKind string

const (
	ErrNone    ErrKind = ""
	ErrTimeout ErrKind = "timeout"
	ErrDNS     ErrKind = "dns"
	ErrReset   ErrKind = "reset" // connection reset / TLS cut: typical of filtering
	ErrRefused ErrKind = "refused"
	ErrProxy   ErrKind = "proxy"
	ErrOther   ErrKind = "error"
)

func Get(c *http.Client, method, rawURL string, body io.Reader, header map[string]string) Response {
	start := time.Now()
	req, err := http.NewRequest(method, rawURL, body)
	if err != nil {
		return Response{Err: err, ErrKind: ErrOther}
	}
	req.Header.Set("User-Agent", "rahyab/0.1 (+https://github.com/AysanZ/rahyab)")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := c.Do(req)
	if err != nil {
		return Response{Err: err, ErrKind: classify(err), Latency: time.Since(start)}
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	return Response{Code: res.StatusCode, Body: string(b), Latency: time.Since(start)}
}

func classify(err error) ErrKind {
	var dnsErr *net.DNSError
	var netErr net.Error
	s := err.Error()
	switch {
	case errors.As(err, &dnsErr):
		return ErrDNS
	case strings.Contains(s, "proxyconnect") || strings.Contains(s, "socks connect"):
		return ErrProxy
	case errors.Is(err, syscall.ECONNREFUSED):
		return ErrRefused
	case errors.Is(err, syscall.ECONNRESET) || errors.Is(err, io.EOF) || strings.Contains(s, "connection reset") || strings.Contains(s, "handshake"):
		return ErrReset
	case errors.As(err, &netErr) && netErr.Timeout():
		return ErrTimeout
	}
	return ErrOther
}
