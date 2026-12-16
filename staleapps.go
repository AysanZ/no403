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

// staleEditors lists running editors that were started without a proxy pointing at port.
// Linux only: elsewhere /proc is missing and it returns nil.
func staleEditors(port int) []string {
	want := "127.0.0.1:" + strconv.Itoa(port)
	dirs, _ := os.ReadDir("/proc")
	seen := map[string]bool{}
	for _, d := range dirs {
		if _, err := strconv.Atoi(d.Name()); err != nil {
			continue
		}
		exe, err := os.Readlink(filepath.Join("/proc", d.Name(), "exe"))
		if err != nil {
			continue
		}
		name, ok := editorNames[filepath.Base(exe)]
		if !ok || seen[name] {
			continue
		}
		env, err := os.ReadFile(filepath.Join("/proc", d.Name(), "environ"))
		if err != nil {
			continue
		}
		if !proxiedEnv(string(env), want) {
			seen[name] = true
		}
	}
	var out []string
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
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
