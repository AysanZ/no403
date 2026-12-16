package main

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Editors whose built-in AI tools (Claude Code, Copilot, Gemini Code Assist...)
// read proxy settings only from the environment they were started with.
var editorNames = map[string]string{
	"code": "VS Code", "code-insiders": "VS Code", "codium": "VSCodium",
	"cursor": "Cursor", "windsurf": "Windsurf", "zed": "Zed", "zeditor": "Zed",
	"studio": "Android Studio", "studio.sh": "Android Studio",
	"idea": "IntelliJ IDEA", "pycharm": "PyCharm", "goland": "GoLand", "webstorm": "WebStorm",
}

// staleEditors lists running editors none of whose processes carry a proxy pointing at port.
// The whole process tree counts: VS Code's own processes have no proxy variables, but it
// hands the system proxy it resolved to the tools it starts (Claude Code's binary gets
// HTTPS_PROXY that way). Linux only: elsewhere /proc is missing and it returns nil.
func staleEditors(port int) []string {
	want := "127.0.0.1:" + strconv.Itoa(port)
	type proc struct {
		parent int
		editor string
		ok     bool
	}
	procs := map[int]*proc{}
	dirs, _ := os.ReadDir("/proc")
	for _, d := range dirs {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(filepath.Join("/proc", d.Name(), "stat"))
		if err != nil {
			continue
		}
		pr := &proc{parent: statParent(string(stat))}
		if exe, err := os.Readlink(filepath.Join("/proc", d.Name(), "exe")); err == nil {
			pr.editor = editorNames[filepath.Base(exe)]
		}
		if env, err := os.ReadFile(filepath.Join("/proc", d.Name(), "environ")); err == nil {
			pr.ok = proxiedEnv(string(env), want)
		}
		procs[pid] = pr
	}
	running, proxied := map[string]bool{}, map[string]bool{}
	for _, pr := range procs {
		if pr.editor != "" {
			running[pr.editor] = true
		}
		if !pr.ok {
			continue
		}
		// credit the nearest editor this process belongs to
		for cur, hops := pr, 0; cur != nil && hops < 64; cur, hops = procs[cur.parent], hops+1 {
			if cur.editor != "" {
				proxied[cur.editor] = true
				break
			}
		}
	}
	var out []string
	for n := range running {
		if !proxied[n] {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// statParent reads the parent pid from /proc/PID/stat ("pid (comm) state ppid ...";
// comm may contain spaces and parentheses, so parse after the last ')').
func statParent(stat string) int {
	i := strings.LastIndexByte(stat, ')')
	if i < 0 {
		return 0
	}
	f := strings.Fields(stat[i+1:])
	if len(f) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(f[1])
	return n
}

func proxiedEnv(environ, want string) bool {
	for _, kv := range strings.Split(environ, "\x00") {
		k, v, _ := strings.Cut(kv, "=")
		if strings.EqualFold(k, "https_proxy") && strings.Contains(v, want) {
			return true
		}
	}
	return false
}
