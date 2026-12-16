// Package sysproxy points the desktop's system proxy (what browsers use) at no403, and puts it back.
// The previous settings are saved to disk before any change, so a crash or power cut can't leave
// the system pointing at a dead port: the next `no403 up` or `no403 down` restores them.
package sysproxy

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// ErrUnsupported means this desktop isn't handled yet; the caller should print manual steps.
var ErrUnsupported = errors.New("system proxy: unsupported desktop")

// backend is one desktop's proxy settings: GNOME/Cinnamon gsettings, or the Windows registry.
type backend interface {
	supported() bool
	snapshot() (map[string]string, error) // every setting we may touch; absent keys are left out
	restore(map[string]string) error      // put a snapshot back, deleting keys that were absent
	point(host string, port int) error    // HTTP and HTTPS at host:port, enabled
	current() (port int, on bool)         // the HTTP proxy port, and whether the proxy is enabled
	disable() error
}

// Saved is the desktop's proxy configuration before no403 touched it.
type Saved struct {
	Values map[string]string `json:"values"`
}

func statePath() string {
	d, _ := os.UserConfigDir()
	return filepath.Join(d, "no403", "sysproxy.json")
}

func Supported() bool { return native.supported() }

// Port returns the current HTTP proxy port and whether the proxy is enabled.
func Port() (int, bool) { return native.current() }

// Apply saves the current settings (unless a save already exists from an unfinished session)
// and points HTTP and HTTPS at host:port. SOCKS is cleared: browsers may prefer it, and no403
// serves HTTP only.
func Apply(host string, port int) error {
	if !native.supported() {
		return ErrUnsupported
	}
	if _, err := os.Stat(statePath()); os.IsNotExist(err) {
		v, err := native.snapshot()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(statePath()), 0o755); err != nil {
			return err
		}
		b, _ := json.MarshalIndent(Saved{Values: v}, "", "  ")
		if err := os.WriteFile(statePath(), b, 0o644); err != nil {
			return err
		}
	}
	return native.point(host, port)
}

// Restore puts back what Apply saved. It's a no-op without a save, so it's safe to call any time.
func Restore() (bool, error) {
	b, err := os.ReadFile(statePath())
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var s Saved
	if err := json.Unmarshal(b, &s); err != nil {
		return false, err
	}
	if err := native.restore(s.Values); err != nil {
		return false, err
	}
	// If the restored proxy (usually the VPN client) is no longer running, an enabled proxy would cut
	// the whole system off. Switch it off instead; the VPN client sets it again when it reconnects.
	if port, on := native.current(); on && !listening(port) {
		if err := native.disable(); err != nil {
			return false, err
		}
	}
	return true, os.Remove(statePath())
}

func listening(port int) bool {
	if port <= 0 {
		return false
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 500*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// Pending reports whether an earlier session left settings to restore.
func Pending() bool { _, err := os.Stat(statePath()); return err == nil }
