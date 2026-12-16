package main

import (
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/AysanZ/no403/internal/fix"
	"github.com/AysanZ/no403/internal/probe"
	"github.com/AysanZ/no403/internal/sysproxy"
	"github.com/AysanZ/no403/internal/ui"
	"github.com/AysanZ/no403/internal/warp"
)

type strs []string

func (s *strs) String() string     { return strings.Join(*s, ",") }
func (s *strs) Set(v string) error { *s = append(*s, v); return nil }

const defaultListen = "127.0.0.1:12335"

type warpOpts struct {
	listen  string
	via     string
	direct  bool
	all     bool
	domains []string
}

func warpFlags(fs *flag.FlagSet) *warpOpts {
	o := &warpOpts{}
	fs.StringVar(&o.listen, "listen", defaultListen, "address of the local proxy")
	fs.StringVar(&o.via, "via", "", "your VPN client's proxy, e.g. http://127.0.0.1:12334 (default: auto-detect)")
	fs.BoolVar(&o.direct, "direct", false, "connect to WARP directly instead of through a VPN client")
	fs.BoolVar(&o.all, "all", false, "send all traffic through WARP, not just Google")
	fs.Var((*strs)(&o.domains), "domain", "also send this domain (and its subdomains) through WARP (repeatable)")
	return o
}

type warpSession struct {
	tun    *warp.Tunnel
	router *warp.Router
	ln     net.Listener
	srv    *http.Server
	up     *url.URL // where non-WARP traffic goes; nil = direct
	opts   *warpOpts
}

// startWarp finds the VPN client, brings WARP up inside it and starts the local proxy.
func startWarp(o *warpOpts) *warpSession {
	// WARP's UDP goes through the client's SOCKS5 port; everything not sent to WARP through its HTTP port.
	var httpUp *url.URL
	socksUp := ""
	switch {
	case o.direct:
	case o.via != "":
		u, err := url.Parse(o.via)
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
			if lp.Broken || lp.Exit.Err != nil || lp.Exit.Iran() || lp.App == "no403 warp" {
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
		fmt.Printf("%s VPN client found on %s\n", ui.Green(ui.IconOK), socksUp)
	}

	// Bind now: after scanning for clients (so we don't probe ourselves), before the slow WARP setup.
	ln := listenFree(o)

	// WARP account: registration goes through the VPN too, the API may be filtered.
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

	tun, err := warp.Start(acct, socksUp)
	if err != nil {
		ln.Close()
		fail("starting WARP: " + err.Error())
	}
	var trace map[string]string
	for i := 0; i < 3 && trace == nil; i++ {
		trace, err = tun.Trace(10 * time.Second)
	}
	if err != nil {
		tun.Close()
		ln.Close()
		hint := ""
		if socksUp != "" {
			hint = "\nYour VPN client may not forward UDP. Try another server in the client."
		}
		fail("WARP tunnel didn't come up: " + err.Error() + hint)
	}
	fmt.Printf("%s WARP is up: Google now sees %s (%s, Cloudflare)\n", ui.Green(ui.IconOK), ui.Bold(trace["ip"]), trace["loc"])

	r := &warp.Router{Tunnel: tun, Upstream: httpUp, Domains: append(append([]string{}, warp.DefaultDomains...), o.domains...), All: o.all}
	s := &warpSession{tun: tun, router: r, ln: ln, srv: &http.Server{Handler: r}, up: httpUp, opts: o}
	go s.srv.Serve(ln)
	return s
}

// listenFree binds the proxy port before anything else. If the default port is taken (often by a
// `no403 warp` left running in another terminal) it moves to the next free one.
func listenFree(o *warpOpts) net.Listener {
	ln, err := net.Listen("tcp", o.listen)
	if err == nil {
		return ln
	}
	if o.listen != defaultListen {
		fail(fmt.Sprintf("can't listen on %s: %v", o.listen, err))
	}
	for port := 12336; port < 12350; port++ {
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		if ln, err := net.Listen("tcp", addr); err == nil {
			fmt.Printf("%s port 12335 is busy (another no403 warp still running?), using %d\n", ui.Yellow(ui.IconWarn), port)
			o.listen = addr
			return ln
		}
	}
	fail("no free port between 12335 and 12349")
	return nil
}

func (s *warpSession) close() {
	s.srv.Close()
	s.tun.Close()
}

func (s *warpSession) proxyURL() *url.URL {
	return &url.URL{Scheme: "http", Host: s.ln.Addr().String()}
}

func (s *warpSession) scope() string {
	if s.opts.all {
		return "everything"
	}
	sc := "Google (Gemini, AI Studio, Play Console...)"
	if len(s.opts.domains) > 0 {
		sc += ", " + strings.Join(s.opts.domains, ", ")
	}
	return sc
}

func waitForSignal() {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	<-sig
}

// warpCmd: just the proxy. You decide what uses it.
func warpCmd(args []string) {
	fs := flag.NewFlagSet("warp", flag.ExitOnError)
	o := warpFlags(fs)
	fs.Parse(args)
	s := startWarp(o)
	defer s.close()
	p := s.proxyURL()
	fmt.Printf("\nProxy ready on %s: %s via WARP, the rest via %s.\n", ui.Bold(p.String()), s.scope(), upstreamName(s.up))
	fmt.Printf("Use it everywhere instead: %s\n", ui.Cyan("no403 up"))
	fmt.Println(ui.Dim("Ctrl+C to stop."))
	s.router.Log = logWARP()
	waitForSignal()
	fmt.Println("\nStopped.")
}

// upCmd: one command that makes everything work (browser, terminal, git, gradle), and undoes it on exit.
func upCmd(args []string) {
	fs := flag.NewFlagSet("up", flag.ExitOnError)
	o := warpFlags(fs)
	fs.Parse(args)

	// A previous session that didn't exit cleanly (crash, power cut) left settings behind: undo first.
	if sysproxy.Pending() {
		fmt.Println(ui.Dim("Restoring settings left by a previous session..."))
		downQuiet()
	}

	s := startWarp(o)
	p := s.proxyURL()
	port := s.ln.Addr().(*net.TCPAddr).Port

	cleanup := func() {
		fmt.Println("\nPutting everything back...")
		if ok, err := sysproxy.Restore(); err != nil {
			fmt.Printf("  %s system proxy: %v (run: no403 down)\n", ui.Red(ui.IconFail), err)
		} else if ok {
			fmt.Printf("  %s system proxy restored\n", ui.Green(ui.IconOK))
		}
		if err := fix.Restore(false); err == nil {
			fmt.Printf("  %s terminal, git, gradle restored\n", ui.Green(ui.IconOK))
		}
		s.close()
		fmt.Println("Done. Your VPN client works as before.")
	}

	// Browsers and desktop apps.
	switch err := sysproxy.Apply("127.0.0.1", port); {
	case err == nil:
		fmt.Printf("%s system proxy → %s (browsers, desktop apps)\n", ui.Green(ui.IconOK), p.Host)
	case err == sysproxy.ErrUnsupported:
		fmt.Printf("%s set your system/browser proxy to %s by hand (this desktop isn't automated yet)\n", ui.Yellow(ui.IconWarn), p.Host)
	default:
		cleanup()
		fail(err.Error())
	}

	// Terminal tools.
	if err := fix.ApplyQuiet(p); err != nil {
		cleanup()
		fail(err.Error())
	}
	fmt.Printf("%s new terminals, editors, git, gradle → %s\n", ui.Green(ui.IconOK), p.Host)

	fmt.Printf("\n%s  %s via WARP, everything else via %s.\n", ui.Bold(ui.Green("Ready.")), s.scope(), upstreamName(s.up))
	if runtime.GOOS == "windows" {
		fmt.Println("Reload open browser tabs. Close and reopen terminals and editors (VS Code, Cursor...) that were already open.")
	} else {
		fmt.Println("Reload open browser tabs. In terminals opened earlier, run:  " + ui.Cyan(`eval "$(no403 env)"`))
	}
	if eds := staleEditors(port); len(eds) > 0 {
		fmt.Printf("\n%s %s started before no403, so its AI tools (Claude Code, Copilot...) still go out directly and get 403.\n",
			ui.Yellow("!"), strings.Join(eds, ", "))
		fmt.Println("  Quit it completely (all windows), then start it with:  " + ui.Cyan("no403 run code"))
	}
	fmt.Println(ui.Dim("Keep this running. Ctrl+C puts everything back."))

	s.router.Log = logWARP()
	stop := make(chan struct{})
	go keepSystemProxy(port, stop)
	waitForSignal()
	close(stop)
	cleanup()
}

// keepSystemProxy re-applies our system proxy if the VPN client overwrites it (e.g. after reconnecting).
// If the client turns the proxy off (disconnected), we leave it off.
func keepSystemProxy(port int, stop chan struct{}) {
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			if cur, manual := sysproxy.Port(); manual && cur != port && cur != 0 {
				if sysproxy.Apply("127.0.0.1", port) == nil {
					fmt.Printf("  %s your VPN client reset the system proxy; pointed it back at no403\n", ui.Dim(ui.IconInfo))
				}
			}
		}
	}
}

func downCmd(args []string) {
	if !downQuiet() {
		fmt.Println("Nothing to restore.")
	}
}

func downQuiet() bool {
	did := false
	if ok, err := sysproxy.Restore(); err != nil {
		fmt.Printf("  %s system proxy: %v\n", ui.Red(ui.IconFail), err)
	} else if ok {
		fmt.Printf("  %s system proxy restored\n", ui.Green(ui.IconOK))
		did = true
	}
	if _, ok := fix.CurrentProxy(); ok {
		fix.Restore(false)
		fmt.Printf("  %s terminal, git, gradle restored\n", ui.Green(ui.IconOK))
		did = true
	}
	return did
}

func logWARP() func(string, bool) {
	seen := map[string]bool{}
	return func(host string, w bool) {
		if w && !seen[host] {
			seen[host] = true
			fmt.Printf("  %s %s\n", ui.Cyan("→ WARP"), host)
		}
	}
}

func upstreamName(u *url.URL) string {
	if u == nil {
		return "your direct connection"
	}
	return u.Host
}
