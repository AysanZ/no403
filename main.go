// rahyab (رهیاب): finds out why your dev tools can't reach the internet from Iran, and fixes it.
package main

import (
	"flag"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/AysanZ/rahyab/internal/doctor"
	"github.com/AysanZ/rahyab/internal/fix"
	"github.com/AysanZ/rahyab/internal/probe"
	"github.com/AysanZ/rahyab/internal/ui"
)

var version = "0.1.0-dev"

const usage = `rahyab: why can't my tools reach the internet, and how do I fix it?

Usage:
  rahyab doctor [--port N]...      diagnose: exit IP, leaks, DNS, local VPN clients, 12 services
  rahyab fix [--proxy URL]         point git, npm, pip, go, gradle and your shell at your VPN client
             [--dry-run] [--force]
  rahyab restore                   undo everything fix changed
  rahyab env [--unset]             print exports for this shell: eval "$(rahyab env)"
  rahyab version

Optional: set GEMINI_API_KEY to test the Gemini API for real.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		os.Exit(2)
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
	case "version", "--version", "-v":
		fmt.Println("rahyab", version)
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
			fail("No working VPN/proxy client found on known ports.\nStart Hiddify / v2rayN / NekoRay / Clash, or pass --proxy http://127.0.0.1:PORT")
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
		fmt.Fprintln(os.Stderr, "rahyab: not configured, run `rahyab fix` first")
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
	fmt.Fprintln(os.Stderr, ui.Red("rahyab: ")+msg)
	os.Exit(1)
}
