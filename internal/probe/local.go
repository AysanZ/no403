package probe

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Default local ports of common clients.
var knownPorts = map[int]string{
	12334: "Hiddify", 2334: "Hiddify",
	10808: "v2rayN", 10809: "v2rayN",
	2080: "NekoRay / sing-box", 2081: "NekoRay / sing-box",
	7890: "Clash", 7891: "Clash", 7897: "Clash Verge",
	1080: "SOCKS", 8118: "Privoxy", 9050: "Tor", 9150: "Tor Browser",
	20170: "v2rayA", 20171: "v2rayA", 20172: "v2rayA",
	12335: "rahyab warp",
}

// LocalProxy is a proxy listening on this machine that actually forwards traffic.
type LocalProxy struct {
	Port   int
	App    string
	HTTP   bool // accepts HTTP CONNECT (needed by npm, pip, git, docker)
	SOCKS  bool
	Exit   Identity
	Scheme string // preferred: "http" when supported
	// Broken: the client is listening but no request gets through it (servers down, blocked, expired...).
	Broken  bool
	Failure ErrKind
}

func (p LocalProxy) URL() *url.URL {
	return &url.URL{Scheme: p.Scheme, Host: fmt.Sprintf("127.0.0.1:%d", p.Port)}
}

func (p LocalProxy) Route() Route { return Route{Name: p.URL().String(), Proxy: p.URL()} }

// FindProxies scans known ports (plus `extra`) and verifies each open one by sending real traffic through it.
func FindProxies(extra []int) []LocalProxy {
	ports := map[int]bool{}
	for p := range knownPorts {
		ports[p] = true
	}
	for _, p := range extra {
		ports[p] = true
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var found []LocalProxy
	for port := range ports {
		wg.Add(1)
		go func(port int) {
			defer wg.Done()
			conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 300*time.Millisecond)
			if err != nil {
				return
			}
			conn.Close()
			lp := LocalProxy{Port: port, App: knownPorts[port]}
			if lp.App == "" {
				lp.App = "custom"
			}
			for _, scheme := range []string{"http", "socks5"} {
				u := &url.URL{Scheme: scheme, Host: fmt.Sprintf("127.0.0.1:%d", port)}
				res := Get(Route{Proxy: u}.Client(8*time.Second), "GET", "https://www.cloudflare.com/cdn-cgi/trace", nil, nil)
				if res.Err == nil && res.Code == 200 {
					if scheme == "http" {
						lp.HTTP = true
					} else {
						lp.SOCKS = true
					}
				} else if lp.Failure == "" && res.Err != nil {
					lp.Failure = res.ErrKind
				}
			}
			if !lp.HTTP && !lp.SOCKS {
				// Something listens on a VPN client's port but nothing gets through:
				// report it, because "client on, nothing works" is exactly when people need help.
				lp.Broken = true
				mu.Lock()
				found = append(found, lp)
				mu.Unlock()
				return
			}
			lp.Scheme = "socks5"
			if lp.HTTP {
				lp.Scheme = "http"
			}
			lp.Exit = Whoami(lp.Route())
			mu.Lock()
			found = append(found, lp)
			mu.Unlock()
		}(port)
	}
	wg.Wait()
	sort.Slice(found, func(i, j int) bool { return found[i].Port < found[j].Port })
	return found
}

// ToolConfig reports whether each terminal tool is set to use a proxy.
type ToolConfig struct {
	Tool      string
	Installed bool
	Proxy     string // empty when not configured
	Note      string
}

func InspectTools() []ToolConfig {
	env := firstEnv("HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy")
	var out []ToolConfig
	out = append(out, ToolConfig{Tool: "shell (env)", Installed: true, Proxy: env, Note: "curl, npm, pip, go, yarn, pnpm, cargo, claude"})

	if has("git") {
		p := run("git", "config", "--global", "--get", "http.proxy")
		if p == "" {
			p = env
		}
		out = append(out, ToolConfig{Tool: "git", Installed: true, Proxy: p, Note: "GUI clients and IDEs ignore your shell"})
	}
	if has("docker") {
		out = append(out, ToolConfig{Tool: "docker daemon", Installed: true, Proxy: dockerDaemonProxy(),
			Note: "pulls go through the daemon, which ignores your shell"})
	}
	if has("gradle") || exists(filepath.Join(home(), ".gradle")) {
		out = append(out, ToolConfig{Tool: "gradle", Installed: true, Proxy: gradleProxy(), Note: "Android builds ignore shell variables"})
	}
	return out
}

func dockerDaemonProxy() string {
	if runtime.GOOS != "linux" {
		return "(set in Docker Desktop → Settings → Resources → Proxies)"
	}
	files, _ := filepath.Glob("/etc/systemd/system/docker.service.d/*.conf")
	if b, err := os.ReadFile("/etc/docker/daemon.json"); err == nil && strings.Contains(string(b), "proxies") {
		return "daemon.json"
	}
	for _, f := range files {
		b, _ := os.ReadFile(f)
		for _, line := range strings.Split(string(b), "\n") {
			if strings.Contains(line, "HTTPS_PROXY=") || strings.Contains(line, "HTTP_PROXY=") {
				_, v, _ := strings.Cut(line, "_PROXY=")
				return strings.Trim(v, `" `)
			}
		}
	}
	return ""
}

func gradleProxy() string {
	b, err := os.ReadFile(filepath.Join(home(), ".gradle", "gradle.properties"))
	if err != nil {
		return ""
	}
	var host, port string
	for _, line := range strings.Split(string(b), "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch strings.TrimSpace(k) {
		case "systemProp.https.proxyHost":
			host = strings.TrimSpace(v)
		case "systemProp.https.proxyPort":
			port = strings.TrimSpace(v)
		}
	}
	if host == "" {
		return ""
	}
	return host + ":" + port
}

// DNSFiltered resolves a domain blocked in Iran with the system resolver.
// Iran's filtering DNS answers with addresses in 10.10.34.0/24.
func DNSFiltered() (bool, string) {
	addrs, err := net.LookupHost("www.facebook.com")
	if err != nil {
		return false, ""
	}
	for _, a := range addrs {
		if strings.HasPrefix(a, "10.10.34.") {
			return true, a
		}
	}
	return false, ""
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

func has(bin string) bool { _, err := exec.LookPath(bin); return err == nil }

func run(name string, args ...string) string {
	b, _ := exec.Command(name, args...).Output()
	return strings.TrimSpace(string(b))
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func home() string { h, _ := os.UserHomeDir(); return h }
