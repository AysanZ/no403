package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/AysanZ/no403/internal/fix"
	"github.com/AysanZ/no403/internal/ui"
)

// runCmd starts a program with the proxy in its environment. GUI editors launched
// from a menu never see the proxy, so `no403 run code` is the easy way in.
func runCmd(args []string) {
	if len(args) == 0 {
		fail("usage: no403 run CMD [ARGS...], e.g. no403 run code")
	}
	p, ok := fix.CurrentProxy()
	if !ok {
		fail("nothing to point it at yet: start `no403 up` in another terminal first")
	}
	if name, ok := editorNames[filepath.Base(args[0])]; ok {
		port, _ := strconv.Atoi(p.Port())
		for _, e := range staleEditors(port) {
			if e == name {
				fmt.Printf("%s %s is already open without the proxy. A new window would join that process\n  and still get 403. Quit %s completely (all windows), then run this again.\n",
					ui.Yellow("!"), name, name)
				os.Exit(1)
			}
		}
	}
	c := exec.Command(args[0], args[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	c.Env = withProxy(os.Environ(), p.String())
	if err := c.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			os.Exit(ee.ExitCode())
		}
		fail(err.Error())
	}
}

func withProxy(env []string, proxy string) []string {
	set := map[string]string{
		"HTTP_PROXY": proxy, "HTTPS_PROXY": proxy, "http_proxy": proxy, "https_proxy": proxy,
		"NO_PROXY": "localhost,127.0.0.1,::1", "no_proxy": "localhost,127.0.0.1,::1",
	}
	out := env[:0:0]
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if _, ok := set[k]; ok || strings.EqualFold(k, "all_proxy") {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range set {
		out = append(out, k+"="+v)
	}
	return out
}

// migrateLegacy keeps the WARP registration from when the project was called rahyab,
// so users don't register a second device.
func migrateLegacy() {
	d, err := os.UserConfigDir()
	if err != nil {
		return
	}
	newF := filepath.Join(d, "no403", "warp.json")
	if _, err := os.Stat(newF); err == nil {
		return
	}
	b, err := os.ReadFile(filepath.Join(d, "rahyab", "warp.json"))
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(newF), 0o700) == nil {
		_ = os.WriteFile(newF, b, 0o600)
	}
}
