package main

import (
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/AysanZ/rahyab/internal/probe"
	"github.com/AysanZ/rahyab/internal/ui"
	"github.com/AysanZ/rahyab/internal/warp"
)

type strs []string

func (s *strs) String() string     { return strings.Join(*s, ",") }
func (s *strs) Set(v string) error { *s = append(*s, v); return nil }

func warpCmd(args []string) {
	fs := flag.NewFlagSet("warp", flag.ExitOnError)
	listen := fs.String("listen", "127.0.0.1:12335", "address of the local proxy")
	via := fs.String("via", "", "your VPN client's proxy, e.g. http://127.0.0.1:12334 (default: auto-detect)")
	direct := fs.Bool("direct", false, "connect to WARP directly instead of through a VPN client")
	all := fs.Bool("all", false, "send all traffic through WARP, not just the default domains")
	var domains strs
	fs.Var(&domains, "domain", "also send this domain (and its subdomains) through WARP (repeatable)")
	fs.Parse(args)

	// 1. Find the VPN client to ride inside. WARP's UDP goes through its SOCKS5 port,
	//    everything not sent to WARP goes through its HTTP port.
	var httpUp *url.URL
	socksUp := ""
	switch {
	case *direct:
	case *via != "":
		u, err := url.Parse(*via)
		if err != nil || u.Host == "" {
			fail("--via must look like http://127.0.0.1:12334")
		}
		if u.Scheme == "http" {
			httpUp = u
		}
		socksUp = u.Host // mixed ports (Hiddify, sing-box, Clash) speak both
	default:
		fmt.Fprintln(os.Stderr, ui.Dim("Looking for your VPN client..."))
		for _, lp := range probe.FindProxies(nil) {
			if lp.Broken || lp.Exit.Err != nil || lp.Exit.Iran() || lp.App == "rahyab warp" {
				continue
			}
			if lp.HTTP && httpUp == nil {
				httpUp = &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", lp.Port)}
			}
			if lp.SOCKS && socksUp == "" {
				socksUp = fmt.Sprintf("127.0.0.1:%d", lp.Port)
			}
		}
		if socksUp == "" {
			d := probe.Whoami(probe.Route{Family: "tcp4"})
			if d.Err == nil && d.Iran() {
				fail("No VPN client with a SOCKS5 port found. WARP can't be reached directly from Iran.\nConnect Hiddify (or another client), or pass --via http://127.0.0.1:PORT")
			}
			fmt.Println(ui.Dim("No VPN client found; your connection isn't Iranian, so connecting to WARP directly."))
		}
	}
	if socksUp != "" {
		fmt.Printf("Chaining WARP inside %s\n", ui.Bold("127.0.0.1"+socksUp[strings.LastIndex(socksUp, ":"):]))
	}

	// 2. WARP account: registration goes through the VPN too, the API may be filtered.
	regClient := &http.Client{Timeout: 20 * time.Second}
	if httpUp != nil {
		regClient.Transport = &http.Transport{Proxy: http.ProxyURL(httpUp)}
	}
	acct, fresh, err := warp.LoadOrRegister(regClient)
	if err != nil {
		fail(err.Error())
	}
	if fresh {
		fmt.Println(ui.Green(ui.IconOK) + " registered a free WARP device (saved in your config dir)")
	}

	// 3. Bring the tunnel up and prove it works.
	tun, err := warp.Start(acct, socksUp)
	if err != nil {
		fail("starting WARP: " + err.Error())
	}
	defer tun.Close()
	var trace map[string]string
	for i := 0; i < 3 && trace == nil; i++ {
		trace, err = tun.Trace(10 * time.Second)
	}
	if err != nil {
		hint := ""
		if socksUp != "" {
			hint = "\nYour VPN client may not forward UDP. In Hiddify make sure the server supports UDP, or try another server."
		}
		fail("WARP tunnel didn't come up: " + err.Error() + hint)
	}
	fmt.Printf("%s WARP is up: services now see %s (%s, warp=%s)\n", ui.Green(ui.IconOK), ui.Bold(trace["ip"]), trace["loc"], trace["warp"])

	// 4. Show the point of it all: Gemini through WARP.
	r := &warp.Router{Tunnel: tun, Upstream: httpUp, Domains: append(append([]string{}, warp.DefaultDomains...), domains...), All: *all}
	gem := probe.Get(&http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{DialContext: tun.DialContext}},
		"GET", "https://generativelanguage.googleapis.com/v1beta/models?key=rahyab-probe", nil, nil)
	switch {
	case gem.Err != nil:
		fmt.Printf("%s Gemini through WARP: %v\n", ui.Yellow(ui.IconWarn), gem.Err)
	case gem.Code == 400:
		fmt.Printf("%s Gemini through WARP: reachable (no longer refused)\n", ui.Green(ui.IconOK))
	default:
		fmt.Printf("%s Gemini through WARP: HTTP %d\n", ui.Red(ui.IconFail), gem.Code)
	}

	// 5. Serve.
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		fail(err.Error())
	}
	seen := map[string]bool{}
	r.Log = func(host string, w bool) {
		if w && !seen[host] {
			seen[host] = true
			fmt.Printf("  %s %s\n", ui.Cyan("→ WARP"), host)
		}
	}
	scope := "Gemini / Google AI"
	if *all {
		scope = "everything"
	} else if len(domains) > 0 {
		scope += ", " + strings.Join(domains, ", ")
	}
	fmt.Printf("\nProxy ready on %s: %s via WARP, the rest via %s.\n", ui.Bold("http://"+*listen), scope, upstreamName(httpUp))
	fmt.Printf("Point your tools at it:  %s\n", ui.Cyan("rahyab fix --proxy http://"+*listen))
	fmt.Printf("or just this terminal:   %s\n", ui.Cyan("export HTTPS_PROXY=http://"+*listen+" HTTP_PROXY=http://"+*listen))
	fmt.Println(ui.Dim("Ctrl+C to stop."))

	srv := &http.Server{Handler: r}
	go srv.Serve(ln)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	fmt.Println("\nStopping WARP.")
	srv.Close()
}

func upstreamName(u *url.URL) string {
	if u == nil {
		return "your direct connection"
	}
	return u.Host
}
