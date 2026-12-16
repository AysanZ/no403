// Package sysproxy points the desktop's system proxy (what browsers use) at rahyab, and puts it back.
// The previous settings are saved to disk before any change, so a crash or power cut can't leave
// the system pointing at a dead port: the next `rahyab up` or `rahyab down` restores them.
package sysproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ErrUnsupported means this desktop isn't handled yet; the caller should print manual steps.
var ErrUnsupported = errors.New("system proxy: unsupported desktop")

const schema = "org.gnome.system.proxy" // GNOME, Cinnamon, Budgie, Unity, MATE-with-gsettings

// Saved is the desktop's proxy configuration before rahyab touched it.
type Saved struct {
	Values map[string]string `json:"values"` // "schema key" -> gsettings value as printed
}

var keys = []string{
	schema + " mode",
	schema + ".http host", schema + ".http port",
	schema + ".https host", schema + ".https port",
	schema + ".socks host", schema + ".socks port",
}

func statePath() string {
	d, _ := os.UserConfigDir()
	return filepath.Join(d, "rahyab", "sysproxy.json")
}

func Supported() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if _, err := exec.LookPath("gsettings"); err != nil {
		return false
	}
	return exec.Command("gsettings", "get", schema, "mode").Run() == nil
}

func get(k string) (string, error) {
	parts := strings.SplitN(k, " ", 2)
	b, err := exec.Command("gsettings", "get", parts[0], parts[1]).Output()
	return strings.TrimSpace(string(b)), err
}

func set(k, v string) error {
	parts := strings.SplitN(k, " ", 2)
	if out, err := exec.Command("gsettings", "set", parts[0], parts[1], v).CombinedOutput(); err != nil {
		return fmt.Errorf("gsettings set %s: %v %s", k, err, out)
	}
	return nil
}

// Port returns the current HTTP proxy port and whether the proxy is in manual mode.
func Port() (int, bool) {
	mode, _ := get(schema + " mode")
	p, _ := get(schema + ".http port")
	n, _ := strconv.Atoi(p)
	return n, mode == "'manual'"
}

// Apply saves the current settings (unless a save already exists from an unfinished session)
// and points HTTP and HTTPS at host:port. SOCKS is cleared: browsers may prefer it, and rahyab
// serves HTTP only.
func Apply(host string, port int) error {
	if !Supported() {
		return ErrUnsupported
	}
	if _, err := os.Stat(statePath()); os.IsNotExist(err) {
		s := Saved{Values: map[string]string{}}
		for _, k := range keys {
			v, err := get(k)
			if err != nil {
				return err
			}
			s.Values[k] = v
		}
		if err := os.MkdirAll(filepath.Dir(statePath()), 0o755); err != nil {
			return err
		}
		b, _ := json.MarshalIndent(s, "", "  ")
		if err := os.WriteFile(statePath(), b, 0o644); err != nil {
			return err
		}
	}
	h := "'" + host + "'"
	p := strconv.Itoa(port)
	for _, kv := range [][2]string{
		{schema + ".http host", h}, {schema + ".http port", p},
		{schema + ".https host", h}, {schema + ".https port", p},
		{schema + ".socks host", "''"}, {schema + ".socks port", "0"},
		{schema + " mode", "'manual'"},
	} {
		if err := set(kv[0], kv[1]); err != nil {
			return err
		}
	}
	return nil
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
	// mode last, so we never briefly enable a half-written config
	for _, k := range keys[1:] {
		if v, ok := s.Values[k]; ok {
			if err := set(k, v); err != nil {
				return false, err
			}
		}
	}
	if v, ok := s.Values[keys[0]]; ok {
		if err := set(keys[0], v); err != nil {
			return false, err
		}
	}
	// If the restored proxy (usually the VPN client) is no longer running, a "manual" proxy would cut the
	// whole system off. Switch it off instead; the VPN client sets it again when it reconnects.
	if port, manual := Port(); manual && !listening(port) {
		if err := set(keys[0], "'none'"); err != nil {
			return false, err
		}
	}
	return true, os.Remove(statePath())
}

func listening(port int) bool {
	c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 500*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// Pending reports whether an earlier session left settings to restore.
func Pending() bool { _, err := os.Stat(statePath()); return err == nil }
