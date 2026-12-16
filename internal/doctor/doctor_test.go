package doctor

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AysanZ/rahyab/internal/probe"
)

func results(status func(probe.Service) probe.Status) []probe.Result {
	out := make([]probe.Result, len(probe.Services))
	for i, s := range probe.Services {
		out[i] = probe.Result{Status: status(s)}
		if out[i].Status == probe.Blocked {
			out[i].Code = 403
		}
	}
	return out
}

func all(st probe.Status) func(probe.Service) probe.Status {
	return func(probe.Service) probe.Status { return st }
}

var (
	iran    = probe.Identity{IP: "5.200.1.1", Country: "IR", CountryNm: "Iran", ASN: "AS58224 Iran Telecommunication Company PJS"}
	iran6   = probe.Identity{IP: "2a01:5ec0::1", Country: "IR", CountryNm: "Iran", ASN: "AS58224 Iran Telecommunication Company PJS"}
	hetzner = probe.Identity{IP: "95.217.1.1", Country: "DE", CountryNm: "Germany", ASN: "AS24940 Hetzner Online GmbH", Datacenter: true}
	warp    = probe.Identity{IP: "104.28.1.1", Country: "DE", CountryNm: "Germany", ASN: "AS13335 Cloudflare, Inc.", WARP: true}
)

func titles(r *Report) string {
	var t []string
	for _, p := range r.Problems {
		t = append(t, p.Title)
	}
	return strings.Join(t, " | ")
}

// The user's case: Hiddify on a Hetzner server, system-proxy mode. Gemini answers 403.
func TestHiddifyOnHetznerGeminiBlocked(t *testing.T) {
	hiddify := probe.LocalProxy{Port: 12334, App: "Hiddify", HTTP: true, SOCKS: true, Scheme: "http", Exit: hetzner}
	r := &Report{
		V4: iran, V6: probe.Identity{Err: errString("no v6")},
		Proxies: []probe.LocalProxy{hiddify},
		Tools:   []probe.ToolConfig{{Tool: "shell (env)", Installed: true}, {Tool: "git", Installed: true}},
		Direct: results(func(s probe.Service) probe.Status {
			return map[bool]probe.Status{true: probe.Blocked, false: probe.OK}[s.Name == "Docker Hub" || s.Name == "Gemini API"]
		}),
		ViaProxy: results(func(s probe.Service) probe.Status {
			if s.Name == "Gemini API" {
				return probe.Blocked
			}
			return probe.OK
		}),
	}
	r.Best = pickProxy(r.Proxies)
	r.diagnose()

	got := titles(r)
	for _, want := range []string{"only for apps that use the system proxy", "datacenter IP (Hetzner Online GmbH)"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in: %s", want, got)
		}
	}
	for _, p := range r.Problems {
		if strings.Contains(p.Title, "datacenter") {
			if p.Severity != 2 || !strings.Contains(p.Why, "Gemini API") {
				t.Errorf("datacenter problem should be severe and name Gemini: %+v", p)
			}
			if !strings.Contains(strings.Join(p.Fix, " "), "WARP") {
				t.Errorf("datacenter fix should suggest WARP: %v", p.Fix)
			}
		}
	}
}

// TUN mode on IPv4 only: IPv6 still leaves from Iran.
func TestIPv6Leak(t *testing.T) {
	r := &Report{V4: hetzner, V6: iran6, Direct: results(all(probe.OK))}
	r.diagnose()
	if !strings.Contains(titles(r), "IPv6 leak") {
		t.Fatalf("expected IPv6 leak, got: %s", titles(r))
	}
	if r.Problems[0].Severity != 2 {
		t.Errorf("leak should be severe")
	}
}

// WARP-chained exit is not flagged as datacenter even if AI services work.
func TestWARPExitIsClean(t *testing.T) {
	r := &Report{V4: warp, V6: probe.Identity{Err: errString("x")}, Direct: results(all(probe.OK))}
	r.diagnose()
	if len(r.Problems) != 0 {
		t.Fatalf("expected no problems, got: %s", titles(r))
	}
}

func TestNoVPN(t *testing.T) {
	r := &Report{V4: iran, V6: iran6, Direct: results(all(probe.Blocked))}
	r.diagnose()
	if !strings.Contains(titles(r), "No VPN or proxy detected") {
		t.Fatalf("got: %s", titles(r))
	}
}

func TestDNSFiltered(t *testing.T) {
	r := &Report{V4: hetzner, V6: probe.Identity{Err: errString("x")}, DNSFiltered: true, DNSAnswer: "10.10.34.35", Direct: results(all(probe.OK))}
	r.diagnose()
	if !strings.Contains(titles(r), "DNS is filtered") {
		t.Fatalf("got: %s", titles(r))
	}
}

func TestPickProxyPrefersForeignHTTP(t *testing.T) {
	ps := []probe.LocalProxy{
		{Port: 1080, App: "SOCKS", SOCKS: true, Scheme: "socks5", Exit: hetzner},
		{Port: 9999, App: "custom", HTTP: true, Scheme: "http", Exit: iran},
		{Port: 10809, App: "v2rayN", HTTP: true, Scheme: "http", Exit: hetzner},
	}
	if p := pickProxy(ps); p.Port != 10809 {
		t.Fatalf("picked %d", p.Port)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

// RAHYAB_PRINT=1 go test ./internal/doctor -run TestPrintExample -v  renders the README example.
func TestPrintExample(t *testing.T) {
	if os.Getenv("RAHYAB_PRINT") == "" {
		t.Skip()
	}
	hiddify := probe.LocalProxy{Port: 12334, App: "Hiddify", HTTP: true, SOCKS: true, Scheme: "http", Exit: hetzner}
	ms := func(st probe.Status, d int) probe.Result {
		r := probe.Result{Status: st, Latency: time.Duration(d) * time.Millisecond}
		if st == probe.Blocked {
			r.Code = 403
		}
		return r
	}
	direct := []probe.Result{ms(probe.OK, 180), ms(probe.OK, 240), ms(probe.OK, 210), ms(probe.Blocked, 190), ms(probe.Blocked, 95), ms(probe.Blocked, 120), ms(probe.OK, 260), ms(probe.Blocked, 140), ms(probe.Blocked, 150), ms(probe.Blocked, 110), ms(probe.Blocked, 130), ms(probe.Blocked, 125)}
	via := []probe.Result{ms(probe.OK, 310), ms(probe.OK, 350), ms(probe.OK, 330), ms(probe.OK, 720), ms(probe.OK, 300), ms(probe.OK, 280), ms(probe.OK, 340), ms(probe.OK, 320), ms(probe.OK, 410), ms(probe.Blocked, 290), ms(probe.OK, 380), ms(probe.OK, 360)}
	r := &Report{
		V4: iran, V6: iran6, Proxies: []probe.LocalProxy{hiddify},
		Tools:  []probe.ToolConfig{{Tool: "shell (env)", Installed: true, Note: "curl, npm, pip, go, yarn, pnpm, cargo"}, {Tool: "git", Installed: true, Note: "GUI clients and IDEs ignore your shell"}, {Tool: "docker daemon", Installed: true, Note: "pulls go through the daemon, which ignores your shell"}},
		Direct: direct, ViaProxy: via,
	}
	r.Best = pickProxy(r.Proxies)
	r.diagnose()
	r.Print()
}

// Found in a real test: client listening, every server failing. Must be reported, not ignored.
func TestBrokenClientIsReported(t *testing.T) {
	r := &Report{
		V4: iran, V6: probe.Identity{Err: errString("x")},
		Proxies: []probe.LocalProxy{{Port: 12334, App: "Hiddify", Broken: true, Failure: probe.ErrReset}},
		Direct:  results(all(probe.Blocked)),
	}
	r.Best = pickProxy(r.Proxies)
	if r.Best != nil {
		t.Fatal("broken proxy must not be picked")
	}
	r.diagnose()
	got := titles(r)
	if !strings.Contains(got, "no traffic gets through") {
		t.Fatalf("got: %s", got)
	}
	if strings.Contains(got, "No VPN or proxy detected") {
		t.Fatalf("should not claim no VPN when one is running: %s", got)
	}
}

// Real test, Iranian mobile + Hiddify in system-proxy mode exiting from a small NL datacenter.
func TestRealIranSystemProxy(t *testing.T) {
	mci := probe.Identity{IP: "5.52.0.1", Country: "IR", CountryNm: "Iran", ASN: "AS197207 Mobile Communication Company of Iran PLC"}
	alpen := probe.Identity{IP: "198.51.100.33", Country: "NL", CountryNm: "The Netherlands", ASN: "AS64500 Example Hosting B.V.", Datacenter: true}
	r := &Report{
		V4: mci, V6: probe.Identity{Err: errString("x")}, DNSFiltered: true, DNSAnswer: "10.10.34.36",
		Proxies: []probe.LocalProxy{{Port: 12334, App: "Hiddify", HTTP: true, SOCKS: true, Scheme: "http", Exit: alpen}},
		Direct: results(func(s probe.Service) probe.Status {
			return map[bool]probe.Status{true: probe.Blocked, false: probe.OK}[s.Category == probe.AI]
		}),
		ViaProxy: results(all(probe.OK)),
	}
	r.Best = pickProxy(r.Proxies)
	r.diagnose()
	got := titles(r)
	for _, want := range []string{"only for apps that use the system proxy", "DNS is filtered", "datacenter IP"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	for _, p := range r.Problems {
		if strings.Contains(p.Title, "DNS") && !strings.Contains(p.Why, "aren't affected") {
			t.Errorf("DNS message should say proxied apps are fine: %s", p.Why)
		}
		if strings.Contains(strings.Join(p.Fix, " "), "see above") {
			t.Errorf("dangling reference: %v", p.Fix)
		}
	}
}

// Real test: the shell already had HTTPS_PROXY=http://127.0.0.1:12334/ set, but doctor still said
// "terminal tools don't read the system proxy". It must only list the tools that are still missing.
func TestShellAlreadyConfigured(t *testing.T) {
	mci := probe.Identity{IP: "5.52.0.1", Country: "IR", CountryNm: "Iran"}
	r := &Report{
		V4: mci, V6: probe.Identity{Err: errString("x")},
		Proxies: []probe.LocalProxy{{Port: 12334, App: "Hiddify", HTTP: true, Scheme: "http", Exit: hetzner}},
		Tools: []probe.ToolConfig{
			{Tool: "shell (env)", Installed: true, Proxy: "http://127.0.0.1:12334/"},
			{Tool: "git", Installed: true, Proxy: "http://127.0.0.1:12334/"},
			{Tool: "docker daemon", Installed: true},
			{Tool: "gradle", Installed: true},
		},
		Direct: results(all(probe.Blocked)), ViaProxy: results(all(probe.OK)),
	}
	r.Best = pickProxy(r.Proxies)
	r.diagnose()
	got := titles(r)
	if strings.Contains(got, "only for apps that use the system proxy") {
		t.Fatalf("shell is configured; should not claim otherwise: %s", got)
	}
	if !strings.Contains(got, "Some tools ignore your proxy: docker daemon, gradle") {
		t.Fatalf("should list remaining tools: %s", got)
	}
}

// Real test: Hiddify (Hetzner) and rahyab warp both running. doctor tested through Hiddify and
// recommended starting warp. It must test through warp and drop the datacenter warning.
func TestPrefersRunningWarp(t *testing.T) {
	hiddify := probe.LocalProxy{Port: 12334, App: "Hiddify", HTTP: true, SOCKS: true, Scheme: "http", Exit: hetzner}
	w := probe.LocalProxy{Port: 12335, App: "rahyab warp", HTTP: true, Scheme: "http", Exit: warp}
	r := &Report{
		V4: iran, V6: probe.Identity{Err: errString("x")},
		Proxies: []probe.LocalProxy{hiddify, w},
		Tools:   []probe.ToolConfig{{Tool: "shell (env)", Installed: true, Proxy: "http://127.0.0.1:12335"}},
		Direct:  results(all(probe.Blocked)), ViaProxy: results(all(probe.OK)),
	}
	r.Best = pickProxy(r.Proxies)
	if r.Best.Port != 12335 {
		t.Fatalf("picked %d, want rahyab warp", r.Best.Port)
	}
	r.diagnose()
	if strings.Contains(titles(r), "datacenter") {
		t.Fatalf("warp exit is not a datacenter problem: %s", titles(r))
	}
}
