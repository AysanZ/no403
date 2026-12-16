// no403 (no403): finds out why your dev tools can't reach the internet from Iran, and fixes it.
package main

import (
	"flag"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/AysanZ/no403/internal/doctor"
	"github.com/AysanZ/no403/internal/fix"
	"github.com/AysanZ/no403/internal/probe"
	"github.com/AysanZ/no403/internal/ui"
)

var version = "0.1.0-dev"

const usage = `no403: why can't my tools reach the internet, and how do I fix it?

Usage:
  no403                           same as: no403 up
  no403 up                        one command: browser, terminal, git and gradle go through your
                                   VPN client, Google through WARP. Ctrl+C puts everything back.
  no403 down                      put everything back (after a crash or power cut)

  no403 doctor [--port N]...      diagnose: exit IP, leaks, DNS, local VPN clients, 12 services
  no403 fix [--proxy URL]         point git, npm, pip, go, gradle and your shell at your VPN client
             [--dry-run] [--force]
  no403 restore                   undo everything fix changed
  no403 warp [--all] [--domain D]  local proxy on :12335 that sends Gemini (or --all) through
             [--via URL] [--direct]  Cloudflare WARP, chained inside your VPN client
  no403 run CMD [ARGS...]         start a program with the proxy set, e.g. no403 run code
  no403 env [--unset]             print exports for this shell: eval "$(no403 env)"
  no403 version

Optional: set GEMINI_API_KEY to test the Gemini API for real.
`

func main() {
	migrateLegacy()
	if len(os.Args) < 2 {
		upCmd(nil)
		return
	}
	cmd, args := os.Args[1], os.Args[2:]
	switch cmd {
	case "doctor", "d":
		doctorCmd(args)
	case "fix":
		fixCmd(args)
	case "restore", "undo":
		must(fix.Restore(true))
	case "env":
		envCmd(args)
	case "run":
		runCmd(args)
	case "warp":
		warpCmd(args)
	case "up":
		upCmd(args)
	case "down":
		downCmd(args)
	case "version", "--version", "-v":
		fmt.Println("no403", version)
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
}

type ports []int

func (p *ports) String() string { return fmt.Sprint(*p) }
func (p *ports) Set(s string) error {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("invalid port %q", s)
	}
	*p = append(*p, n)
	return nil
}

func doctorCmd(args []string) {
	fs := flag.NewFlagSet("doctor", flag.ExitOnError)
	var extra ports
	fs.Var(&extra, "port", "also check a local proxy on this port (repeatable)")
	fs.Parse(args)
	fmt.Fprintln(os.Stderr, ui.Dim("Checking your connection, local VPN clients and 12 services..."))
	r := doctor.Run(extra)
	r.Print()
	for _, p := range r.Problems {
		if p.Severity == 2 {
			os.Exit(1)
		}
	}
}

func fixCmd(args []string) {
	fs := flag.NewFlagSet("fix", flag.ExitOnError)
	proxyFlag := fs.String("proxy", "", "proxy URL, e.g. http://127.0.0.1:12334 (default: auto-detect)")
	dry := fs.Bool("dry-run", false, "show what would change")
	force := fs.Bool("force", false, "configure even if your connection already looks fine")
	var extra ports
	fs.Var(&extra, "port", "also look for a proxy on this port")
	fs.Parse(args)

	var p *url.URL
	if *proxyFlag != "" {
		u, err := url.Parse(*proxyFlag)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "socks5" && u.Scheme != "socks5h") {
			fail("--proxy must look like http://127.0.0.1:12334 or socks5://127.0.0.1:12334")
		}
		p = u
	} else {
		fmt.Fprintln(os.Stderr, ui.Dim("Looking for your VPN client..."))
		direct := probe.Whoami(probe.Route{Family: "tcp4"})
		found := probe.FindProxies(extra)
		var best *probe.LocalProxy
		for i := range found {
			lp := &found[i]
			if lp.Broken || lp.Exit.Err != nil || lp.Exit.Iran() {
				continue
			}
			if best == nil || (lp.HTTP && !best.HTTP) {
				best = lp
			}
		}
		if best == nil {
			// Say what we did find and why it can't be used. "Nothing found" while Hiddify is open is misleading.
			for _, lp := range found {
				switch {
				case lp.Broken:
					fmt.Fprintf(os.Stderr, "%s %s is running on port %d, but nothing gets through it (%s).\n  Its servers aren't answering. In the client, run a server test, switch server or update the subscription.\n",
						ui.Red(ui.IconFail), lp.App, lp.Port, lp.Failure)
				case lp.Exit.Err != nil:
					fmt.Fprintf(os.Stderr, "%s %s on port %d: couldn't identify its exit (%v).\n", ui.Red(ui.IconFail), lp.App, lp.Port, lp.Exit.Err)
				case lp.Exit.Iran():
					fmt.Fprintf(os.Stderr, "%s %s on port %d exits from Iran (%s), so it won't help.\n", ui.Red(ui.IconFail), lp.App, lp.Port, lp.Exit.Provider())
				}
			}
			if len(found) == 0 {
				fail("No VPN/proxy client is listening on known ports.\nConnect Hiddify / v2rayN / NekoRay / Clash, or pass --proxy http://127.0.0.1:PORT")
			}
			fail("No usable proxy, so nothing was changed.")
		}
		if direct.Err == nil && !direct.Iran() && !*force {
			fmt.Printf("Your connection already exits from %s (%s), so tools don't need a proxy.\n", direct.Country, direct.Provider())
			fmt.Printf("Found %s on :%d anyway. Run with --force to use it.\n", best.App, best.Port)
			return
		}
		fmt.Printf("Found %s on port %d → exits from %s (%s)\n", ui.Bold(best.App), best.Port, best.Exit.Country, best.Exit.Provider())
		p = best.URL()
	}
	must(fix.Apply(p, *dry))
}

func envCmd(args []string) {
	if len(args) > 0 && strings.TrimLeft(args[0], "-") == "unset" {
		fmt.Print(fix.UnsetScript())
		return
	}
	p, ok := fix.CurrentProxy()
	if !ok {
		fmt.Fprintln(os.Stderr, "no403: not configured, run `no403 fix` first")
		os.Exit(1)
	}
	fmt.Print(fix.EnvScript(p))
}

func must(err error) {
	if err != nil {
		fail(err.Error())
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, ui.Red("no403: ")+msg)
	os.Exit(1)
}
