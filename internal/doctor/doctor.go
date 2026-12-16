// Package doctor runs every probe and explains, in plain language, why things fail.
package doctor

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/AysanZ/rahyab/internal/probe"
	"github.com/AysanZ/rahyab/internal/ui"
)

type Report struct {
	V4, V6      probe.Identity
	DNSFiltered bool
	DNSAnswer   string
	Proxies     []probe.LocalProxy
	Best        *probe.LocalProxy // proxy used for the "via proxy" column
	Tools       []probe.ToolConfig
	Direct      []probe.Result
	ViaProxy    []probe.Result // empty when no proxy
	Problems    []Problem
}

type Problem struct {
	Severity int // 2 = breaks things, 1 = warning
	Title    string
	Why      string
	Fix      []string
}

func Run(extraPorts []int) *Report {
	r := &Report{}
	var wg sync.WaitGroup
	wg.Add(4)
	go func() { defer wg.Done(); r.V4 = probe.Whoami(probe.Route{Name: "direct-v4", Family: "tcp4"}) }()
	go func() { defer wg.Done(); r.V6 = probe.Whoami(probe.Route{Name: "direct-v6", Family: "tcp6"}) }()
	go func() { defer wg.Done(); r.DNSFiltered, r.DNSAnswer = probe.DNSFiltered() }()
	go func() { defer wg.Done(); r.Proxies = probe.FindProxies(extraPorts) }()
	wg.Wait()
	r.Tools = probe.InspectTools()
	r.Best = pickProxy(r.Proxies)

	r.Direct = make([]probe.Result, len(probe.Services))
	if r.Best != nil {
		r.ViaProxy = make([]probe.Result, len(probe.Services))
	}
	for i, s := range probe.Services {
		wg.Add(1)
		go func() { defer wg.Done(); r.Direct[i] = s.Check(probe.Direct()) }()
		if r.Best != nil {
			wg.Add(1)
			go func() { defer wg.Done(); r.ViaProxy[i] = s.Check(r.Best.Route()) }()
		}
	}
	wg.Wait()
	r.diagnose()
	return r
}

// pickProxy prefers a running rahyab warp, then a proxy that exits outside Iran, then one that speaks
// HTTP (works with every tool).
func pickProxy(ps []probe.LocalProxy) *probe.LocalProxy {
	var best *probe.LocalProxy
	score := func(p probe.LocalProxy) int {
		s := 0
		if p.Exit.Err == nil && !p.Exit.Iran() {
			s += 4
		}
		if p.HTTP {
			s += 2
		}
		if p.App != "custom" {
			s++
		}
		// rahyab warp is layered on top of the user's client: when it's running, it's the setup they chose.
		if p.App == "rahyab warp" && p.Exit.Err == nil {
			s += 8
		}
		return s
	}
	for i := range ps {
		if ps[i].Broken {
			continue
		}
		if best == nil || score(ps[i]) > score(*best) {
			best = &ps[i]
		}
	}
	return best
}

func (r *Report) add(sev int, title, why string, fix ...string) {
	r.Problems = append(r.Problems, Problem{sev, title, why, fix})
}

func (r *Report) diagnose() {
	v4ok, v6ok := r.V4.Err == nil, r.V6.Err == nil

	// 0. A VPN client is running, but nothing gets through it.
	for _, p := range r.Proxies {
		if !p.Broken {
			continue
		}
		r.add(2, fmt.Sprintf("%s is running on port %d, but no traffic gets through it", p.App, p.Port),
			fmt.Sprintf("The client accepts connections, but every request through it fails (%s). The problem is between the client and its servers, not in your tools.", p.Failure),
			"Run the client's server test (Hiddify: ping/URL test) and switch to a server that responds",
			"Update the subscription. Servers and certificates change often",
			"Check that the subscription hasn't expired or run out of data",
			"Some relay servers only accept connections from Iranian IPs. On another network (Starlink, roaming), they refuse you")
	}

	// 1. IPv6 leak: the two families leave through different countries.
	if v4ok && v6ok && r.V4.Country != r.V6.Country && (r.V4.Iran() || r.V6.Iran()) {
		leaky := "IPv6"
		if r.V4.Iran() {
			leaky = "IPv4"
		}
		r.add(2, leaky+" leak: part of your traffic bypasses the VPN",
			fmt.Sprintf("Services see you from two places: %s over IPv4 and %s over IPv6. Many will pick the Iranian one and refuse you.", place(r.V4), place(r.V6)),
			"Use TUN/VPN mode with IPv6 enabled in your client, if your server supports IPv6, or",
			"turn IPv6 off on this machine while connected: sudo sysctl -w net.ipv6.conf.all.disable_ipv6=1")
	}

	// 2. Direct traffic is Iranian: no system-wide tunnel.
	direct := r.V4
	if !v4ok {
		direct = r.V6
	}
	// Seen in a real test: the shell already exported Hiddify's address. Then only some tools are missing.
	shellOK := r.Best != nil && strings.Contains(r.toolProxy("shell (env)"), fmt.Sprintf(":%d", r.Best.Port))
	iranDirect := direct.Err == nil && direct.Iran()
	if iranDirect && !shellOK {
		msg := "Without a proxy, everything leaves from an Iranian IP and sanctioned services return 403."
		if r.Best != nil && !r.Best.Exit.Iran() {
			r.add(2, "Your VPN works, but only for apps that use the system proxy",
				fmt.Sprintf("%s is running on port %d, but terminal tools don't read the system proxy setting. %s", r.Best.App, r.Best.Port, msg),
				"rahyab up           # browser, terminal, git, gradle; Ctrl+C undoes it",
				"rahyab fix          # terminal tools only, stays after you close it",
				"or switch your client to TUN / VPN mode so every app is tunneled")
		} else if !r.anyBroken() {
			r.add(2, "No VPN or proxy detected", msg,
				"Start your VPN client, then run rahyab doctor again",
				"Using a non-standard port? rahyab doctor --port 1234")
		}
	}

	// 3. Proxy is running but tools aren't using it.
	if r.Best != nil && (!iranDirect || shellOK) {
		var missing []string
		for _, t := range r.Tools {
			if t.Installed && t.Proxy == "" && t.Tool != "shell (env)" {
				missing = append(missing, t.Tool)
			}
		}
		if len(missing) > 0 && (shellOK || r.anyBetterViaProxy()) {
			r.add(1, "Some tools ignore your proxy: "+strings.Join(missing, ", "),
				"These tools don't read environment variables, so they go out directly and get blocked.",
				"rahyab fix")
		}
	}

	// 4. DNS filtering.
	if r.DNSFiltered {
		why := fmt.Sprintf("The system resolver answered www.facebook.com with %s, Iran's block page. Lookups can also leak your location.", r.DNSAnswer)
		if r.Best != nil {
			why = fmt.Sprintf("The system resolver answered www.facebook.com with %s, Iran's block page. Apps that go through %s resolve names through it and aren't affected. Every other app uses this filtered resolver and reveals where you are.", r.DNSAnswer, r.Best.App)
		}
		r.add(1, "Your DNS is filtered", why,
			"Use the VPN client's DNS (Hiddify: enable 'Remote DNS'), or set 1.1.1.1 / 8.8.8.8 while connected")
	}

	// 5. Datacenter exit + AI services refusing us.
	exit, via := direct, "your connection"
	ai := r.Direct
	if r.Best != nil {
		exit, via, ai = r.Best.Exit, r.Best.App, r.ViaProxy
	}
	blockedAI := r.blocked(ai, probe.AI)
	if exit.Err == nil && exit.Datacenter && !exit.WARP {
		sev, why := 1, "Your exit IP belongs to a hosting company. Anti-abuse lists flag these ranges, and many AI and consumer services refuse them."
		if len(blockedAI) > 0 {
			sev = 2
			why = fmt.Sprintf("%s refused you. Your exit IP belongs to %s, a hosting company whose ranges are on anti-abuse lists. The VPN works, but the IP is flagged.", strings.Join(blockedAI, ", "), exit.Provider())
		}
		r.add(sev, fmt.Sprintf("Exit IP %s is a datacenter IP (%s)", exit.IP, exit.Provider()), why,
			"Chain Cloudflare WARP after your server, so services see a Cloudflare IP instead:",
			"  rahyab up         # browser + terminal, Google via WARP; Ctrl+C undoes it",
			"  or in Hiddify: Settings → WARP → enable, detour \"WARP over proxy\" (labels vary by version)",
			"Or move to a server from a smaller, less-known hosting provider")
	} else if len(blockedAI) > 0 {
		r.add(2, strings.Join(blockedAI, ", ")+" refused you",
			fmt.Sprintf("Through %s you appear as %s, and these services don't serve that location.", via, place(exit)),
			"Switch to a server in a supported country (EU or US)",
			"or chain Cloudflare WARP after your server: rahyab up")
	}

	// 6. Dev services blocked even through the proxy.
	if r.Best != nil {
		if bad := r.blocked(r.ViaProxy, probe.Dev); len(bad) > 0 {
			r.add(1, "Blocked even through your proxy: "+strings.Join(bad, ", "),
				fmt.Sprintf("These refused %s (%s).", place(r.Best.Exit), r.Best.Exit.Provider()),
				"Try another server or country")
		}
	}
}

func (r *Report) toolProxy(name string) string {
	for _, t := range r.Tools {
		if t.Tool == name {
			return t.Proxy
		}
	}
	return ""
}

func (r *Report) anyBroken() bool {
	for _, p := range r.Proxies {
		if p.Broken {
			return true
		}
	}
	return false
}

func (r *Report) blocked(res []probe.Result, cat probe.Category) []string {
	var out []string
	for i, s := range probe.Services {
		if s.Category == cat && i < len(res) && (res[i].Status == probe.Blocked) {
			out = append(out, s.Name)
		}
	}
	return out
}

func (r *Report) anyBetterViaProxy() bool {
	for i := range probe.Services {
		if r.Direct[i].Status != probe.OK && r.ViaProxy[i].Status == probe.OK {
			return true
		}
	}
	return false
}

func place(id probe.Identity) string {
	if id.Err != nil {
		return "unknown"
	}
	name := id.CountryNm
	if name == "" {
		name = id.Country
	}
	if id.WARP {
		name += ", Cloudflare WARP"
	}
	return name
}

// ---------- rendering ----------

func (r *Report) Print() {
	fmt.Println(ui.Bold("rahyab doctor") + ui.Dim("  ·  "+time.Now().Format("2006-01-02 15:04")))

	ui.Header("How the internet sees you")
	idLine("IPv4", r.V4)
	idLine("IPv6", r.V6)
	if r.DNSFiltered {
		fmt.Printf("  %s DNS     %s\n", ui.Red(ui.IconFail), "filtered ("+r.DNSAnswer+")")
	} else {
		fmt.Printf("  %s DNS     %s\n", ui.Green(ui.IconOK), "not filtered")
	}

	ui.Header("Local VPN / proxy clients")
	if len(r.Proxies) == 0 {
		fmt.Println("  " + ui.Dim("none found on known ports (use --port to add yours)"))
	}
	for _, p := range r.Proxies {
		if p.Broken {
			fmt.Printf(" %s %s %s\n", ui.Red(ui.IconFail), ui.Pad(fmt.Sprintf("%-18s :%d", p.App, p.Port), 26), ui.Red("running, but nothing gets through ("+string(p.Failure)+")"))
			continue
		}
		kinds := []string{}
		if p.HTTP {
			kinds = append(kinds, "http")
		}
		if p.SOCKS {
			kinds = append(kinds, "socks5")
		}
		mark := " "
		if r.Best != nil && p.Port == r.Best.Port {
			mark = ui.Cyan("›")
		}
		fmt.Printf(" %s %s %s  →  %s\n", mark, ui.Pad(fmt.Sprintf("%-18s :%d", p.App, p.Port), 26), ui.Dim(strings.Join(kinds, "+")), describe(p.Exit))
	}

	ui.Header("Tools")
	for _, t := range r.Tools {
		if t.Proxy != "" {
			fmt.Printf("  %s %s uses %s\n", ui.Green(ui.IconOK), ui.Pad(t.Tool, 14), t.Proxy)
		} else {
			fmt.Printf("  %s %s %s\n", ui.Yellow(ui.IconInfo), ui.Pad(t.Tool, 14), ui.Dim("no proxy  ("+t.Note+")"))
		}
	}

	ui.Header("Services")
	head := "  " + ui.Pad("", 24) + ui.Pad("direct", 22)
	if r.Best != nil {
		head += fmt.Sprintf("via %s :%d", r.Best.App, r.Best.Port)
	}
	fmt.Println(ui.Dim(head))
	for i, s := range probe.Services {
		line := "  " + ui.Pad(s.Name, 24) + ui.Pad(cell(r.Direct[i]), 22)
		if r.Best != nil {
			line += cell(r.ViaProxy[i])
		}
		fmt.Println(line)
	}

	ui.Header("Diagnosis")
	if len(r.Problems) == 0 {
		fmt.Println("  " + ui.Green("Everything looks good."))
	}
	for _, p := range sortProblems(r.Problems) {
		icon := ui.Yellow(ui.IconWarn)
		if p.Severity == 2 {
			icon = ui.Red(ui.IconFail)
		}
		fmt.Printf("\n  %s %s\n", icon, ui.Bold(p.Title))
		fmt.Printf("    %s\n", p.Why)
		for _, f := range p.Fix {
			fmt.Printf("    %s %s\n", ui.Cyan("→"), f)
		}
	}
	fmt.Println()
}

func sortProblems(ps []Problem) []Problem {
	out := append([]Problem{}, ps...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Severity > out[j-1].Severity; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func idLine(label string, id probe.Identity) {
	if id.Err != nil {
		fmt.Printf("  %s %s  %s\n", ui.Dim(ui.IconInfo), ui.Pad(label, 5), ui.Dim("not available"))
		return
	}
	icon := ui.Green(ui.IconOK)
	if id.Iran() {
		icon = ui.Red(ui.IconFail)
	} else if id.Datacenter {
		icon = ui.Yellow(ui.IconWarn)
	}
	fmt.Printf("  %s %s  %s\n", icon, ui.Pad(label, 5), describe(id))
}

func describe(id probe.Identity) string {
	if id.Err != nil {
		return ui.Red("unreachable")
	}
	tags := []string{}
	if id.Datacenter {
		tags = append(tags, ui.Yellow("datacenter"))
	}
	if id.WARP {
		tags = append(tags, ui.Cyan("WARP"))
	}
	if id.Iran() {
		tags = append(tags, ui.Red("Iran"))
	}
	s := fmt.Sprintf("%s  %s  %s", id.IP, place(id), ui.Dim(id.Provider()))
	if len(tags) > 0 {
		s += "  [" + strings.Join(tags, ", ") + "]"
	}
	return s
}

func cell(r probe.Result) string {
	ms := fmt.Sprintf("%dms", r.Latency.Milliseconds())
	switch r.Status {
	case probe.OK:
		return ui.Green(ui.IconOK+" ok") + " " + ui.Dim(ms)
	case probe.Blocked:
		d := fmt.Sprintf("%d", r.Code)
		if r.Detail != "" {
			d += " " + r.Detail
		}
		return ui.Red(ui.IconFail + " blocked " + d)
	case probe.Filtered:
		return ui.Red(ui.IconFail + " " + r.Detail)
	case probe.Unknown:
		return ui.Yellow("? reachable")
	default:
		if r.Code != 0 {
			return ui.Yellow(fmt.Sprintf("! HTTP %d", r.Code))
		}
		return ui.Yellow("! " + r.Detail)
	}
}
