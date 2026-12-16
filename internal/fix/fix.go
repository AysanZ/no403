// Package fix points terminal tools at a local proxy, and undoes it.
// Every change is recorded in ~/.config/no403/state.json so `restore` is exact.
package fix

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/AysanZ/no403/internal/ui"
)

const (
	beginMark = "# >>> no403 >>>"
	endMark   = "# <<< no403 <<<"
	noProxy   = "localhost,127.0.0.1,::1,.local,.ir"
)

type State struct {
	Proxy      string   `json:"proxy"`
	GitPrev    *string  `json:"git_prev,omitempty"` // nil: was unset
	GitSet     bool     `json:"git_set"`
	BlockFiles []string `json:"block_files"` // files that received a marked block
	OwnFiles   []string `json:"own_files"`   // files no403 created
	// Windows: user environment variables no403 set, with their previous values (null: absent).
	WinEnv map[string]*string `json:"win_env,omitempty"`
}

func configDir() string {
	d, _ := os.UserConfigDir()
	return filepath.Join(d, "no403")
}
func statePath() string { return filepath.Join(configDir(), "state.json") }
func home() string      { h, _ := os.UserHomeDir(); return h }

func (s *State) save() error {
	if err := os.MkdirAll(configDir(), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	return os.WriteFile(statePath(), b, 0o644)
}

func loadState() (*State, error) {
	b, err := os.ReadFile(statePath())
	if err != nil {
		return nil, err
	}
	var s State
	return &s, json.Unmarshal(b, &s)
}

var quiet bool

// Swapped out by tests, so they never touch the real Windows user environment.
var (
	userEnvSet     = setUserEnv
	userEnvRestore = restoreUserEnv
)

func say(f string, a ...any) {
	if !quiet {
		fmt.Printf(f, a...)
	}
}
func sayln(a ...any) {
	if !quiet {
		fmt.Println(a...)
	}
}

// ApplyQuiet is Apply without output, for `no403 up`.
func ApplyQuiet(p *url.URL) error {
	quiet = true
	defer func() { quiet = false }()
	return Apply(p, false)
}

// Apply configures everything for proxy `p`. With dryRun it only prints.
func Apply(p *url.URL, dryRun bool) error {
	if prev, err := loadState(); err == nil && prev.Proxy != "" {
		if !dryRun {
			sayln(ui.Dim("Undoing the previous setup (" + prev.Proxy + ") first..."))
			if err := Restore(false); err != nil {
				return err
			}
		}
	}
	s := &State{Proxy: p.String()}
	step := func(done bool, what string) {
		icon := ui.Green(ui.IconOK)
		if dryRun {
			icon = ui.Cyan("→")
		}
		if done || dryRun {
			say("  %s %s\n", icon, what)
		}
	}
	say("\nPointing your tools at %s\n\n", ui.Bold(p.String()))

	// 1. Shell environment: curl, npm, pnpm, yarn, pip, go, cargo, wget all read these.
	envFile := filepath.Join(configDir(), "env.sh")
	if !dryRun {
		if err := os.MkdirAll(configDir(), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(envFile, []byte(EnvScript(p)), 0o644); err != nil {
			return err
		}
		s.OwnFiles = append(s.OwnFiles, envFile)
	}
	hook := fmt.Sprintf("[ -f %q ] && . %q", envFile, envFile)
	for _, rc := range []string{".bashrc", ".zshrc", ".profile"} {
		path := filepath.Join(home(), rc)
		if _, err := os.Stat(path); err != nil {
			continue
		}
		if !dryRun {
			if err := addBlock(path, hook); err != nil {
				return err
			}
			s.BlockFiles = append(s.BlockFiles, path)
		}
		step(true, "shell: ~/"+rc+"  (curl, npm, pnpm, yarn, pip, go, cargo, claude)")
	}
	if fishDir := filepath.Join(home(), ".config", "fish", "conf.d"); dirExists(fishDir) {
		f := filepath.Join(fishDir, "no403.fish")
		if !dryRun {
			if err := os.WriteFile(f, []byte(fishScript(p)), 0o644); err != nil {
				return err
			}
			s.OwnFiles = append(s.OwnFiles, f)
		}
		step(true, "shell: fish")
	}

	// Windows: the user environment, read by every terminal and app started afterwards.
	if runtime.GOOS == "windows" {
		if !dryRun {
			vals := map[string]string{"NO_PROXY": noProxy}
			for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY"} {
				vals[k] = p.String()
			}
			prev, ok, err := userEnvSet(vals)
			s.WinEnv = prev
			if err != nil {
				s.save()
				return fmt.Errorf("user environment: %w", err)
			}
			if ok {
				step(true, "Windows: user environment  (new terminals, VS Code, npm, pip, claude)")
			}
		} else {
			step(true, "Windows: user environment  (new terminals, VS Code, npm, pip, claude)")
		}
	}

	// 2. git: reads env too, but GUI clients and IDEs launched from the desktop don't.
	if _, err := exec.LookPath("git"); err == nil {
		if !dryRun {
			out, err := exec.Command("git", "config", "--global", "--get", "http.proxy").Output()
			if err == nil {
				v := strings.TrimSpace(string(out))
				s.GitPrev = &v
			}
			if err := exec.Command("git", "config", "--global", "http.proxy", p.String()).Run(); err != nil {
				return fmt.Errorf("git config: %w", err)
			}
			s.GitSet = true
		}
		step(true, "git: global http.proxy")
	}

	// 3. Gradle / Android Studio builds: JVM system properties only.
	gradleDir := filepath.Join(home(), ".gradle")
	_, gradleErr := exec.LookPath("gradle")
	if dirExists(gradleDir) || gradleErr == nil {
		props := filepath.Join(gradleDir, "gradle.properties")
		host, port := p.Hostname(), p.Port()
		block := fmt.Sprintf("systemProp.http.proxyHost=%s\nsystemProp.http.proxyPort=%s\nsystemProp.https.proxyHost=%s\nsystemProp.https.proxyPort=%s\nsystemProp.http.nonProxyHosts=localhost|127.0.0.1|*.ir",
			host, port, host, port)
		if p.Scheme == "socks5" {
			block = fmt.Sprintf("systemProp.socksProxyHost=%s\nsystemProp.socksProxyPort=%s", host, port)
		}
		if !dryRun {
			if err := os.MkdirAll(gradleDir, 0o755); err != nil {
				return err
			}
			if err := addBlock(props, block); err != nil {
				return err
			}
			s.BlockFiles = append(s.BlockFiles, props)
		}
		step(true, "gradle: ~/.gradle/gradle.properties  (Android builds)")
	}

	if !dryRun {
		if err := s.save(); err != nil {
			return err
		}
	}

	// 4. Docker daemon: needs root, so print the exact commands rather than running sudo behind your back.
	if _, err := exec.LookPath("docker"); err == nil {
		say("\n  %s %s\n", ui.Yellow(ui.IconWarn), "docker: image pulls go through the daemon, which needs root to configure:")
		for _, l := range dockerCommands(p) {
			sayln("      " + ui.Cyan(l))
		}
	}

	if runtime.GOOS == "windows" {
		say("\nNew terminals and apps are set. Close this terminal and open a new one.\n")
	} else {
		say("\nNew terminals are set. For this one, run:\n  %s\n", ui.Cyan(`eval "$(no403 env)"`))
	}
	say("Undo everything with: %s\n\n", ui.Cyan("no403 restore"))
	return nil
}

// Restore undoes Apply.
func Restore(verbose bool) error {
	s, err := loadState()
	if err != nil {
		if verbose {
			fmt.Println("Nothing to restore.")
		}
		return nil
	}
	for _, f := range s.BlockFiles {
		if err := removeBlock(f); err != nil {
			return err
		}
		if verbose {
			fmt.Printf("  %s cleaned %s\n", ui.Green(ui.IconOK), tilde(f))
		}
	}
	for _, f := range s.OwnFiles {
		os.Remove(f)
	}
	if len(s.WinEnv) > 0 {
		if err := userEnvRestore(s.WinEnv); err != nil {
			return err
		}
		if verbose {
			fmt.Printf("  %s Windows user environment restored\n", ui.Green(ui.IconOK))
		}
	}
	if s.GitSet {
		if s.GitPrev != nil && *s.GitPrev != "" {
			exec.Command("git", "config", "--global", "http.proxy", *s.GitPrev).Run()
		} else {
			exec.Command("git", "config", "--global", "--unset", "http.proxy").Run()
		}
		if verbose {
			fmt.Printf("  %s git http.proxy restored\n", ui.Green(ui.IconOK))
		}
	}
	os.Remove(statePath())
	if verbose {
		if _, err := exec.LookPath("docker"); err == nil && runtime.GOOS == "linux" {
			fmt.Printf("  %s if you configured docker, remove it with:\n      %s\n", ui.Yellow(ui.IconWarn),
				ui.Cyan("sudo rm /etc/systemd/system/docker.service.d/no403-proxy.conf && sudo systemctl daemon-reload && sudo systemctl restart docker"))
		}
		if runtime.GOOS == "windows" {
			fmt.Println("\nDone. Open a new terminal to drop the proxy variables.")
		} else {
			fmt.Printf("\nDone. In this terminal also run: %s\n\n", ui.Cyan(`eval "$(no403 env --unset)"`))
		}
	}
	return nil
}

// EnvScript returns POSIX shell exports for the proxy.
func EnvScript(p *url.URL) string {
	u := p.String()
	var b strings.Builder
	b.WriteString("# written by no403 — remove with `no403 restore`\n")
	for _, k := range []string{"http_proxy", "https_proxy", "HTTP_PROXY", "HTTPS_PROXY", "all_proxy", "ALL_PROXY"} {
		fmt.Fprintf(&b, "export %s=%q\n", k, u)
	}
	fmt.Fprintf(&b, "export no_proxy=%q\nexport NO_PROXY=%q\n", noProxy, noProxy)
	return b.String()
}

func UnsetScript() string {
	return "unset http_proxy https_proxy HTTP_PROXY HTTPS_PROXY all_proxy ALL_PROXY no_proxy NO_PROXY\n"
}

// CurrentProxy is the proxy from the last `fix`, if any.
func CurrentProxy() (*url.URL, bool) {
	s, err := loadState()
	if err != nil || s.Proxy == "" {
		return nil, false
	}
	u, err := url.Parse(s.Proxy)
	return u, err == nil
}

func fishScript(p *url.URL) string {
	var b strings.Builder
	for _, k := range []string{"http_proxy", "https_proxy", "HTTP_PROXY", "HTTPS_PROXY", "all_proxy", "ALL_PROXY"} {
		fmt.Fprintf(&b, "set -gx %s %q\n", k, p.String())
	}
	fmt.Fprintf(&b, "set -gx no_proxy %q\nset -gx NO_PROXY %q\n", noProxy, noProxy)
	return b.String()
}

func dockerCommands(p *url.URL) []string {
	if runtime.GOOS != "linux" {
		return []string{"Docker Desktop → Settings → Resources → Proxies → Manual: " + p.String()}
	}
	conf := fmt.Sprintf(`[Service]\nEnvironment="HTTP_PROXY=%s" "HTTPS_PROXY=%s" "NO_PROXY=localhost,127.0.0.1"\n`, p, p)
	return []string{
		"sudo mkdir -p /etc/systemd/system/docker.service.d",
		fmt.Sprintf("printf '%s' | sudo tee /etc/systemd/system/docker.service.d/no403-proxy.conf", conf),
		"sudo systemctl daemon-reload && sudo systemctl restart docker",
	}
}

// addBlock writes `content` between no403 markers, replacing any existing block.
func addBlock(path, content string) error {
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	text := stripBlock(string(old))
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	text += beginMark + "\n" + content + "\n" + endMark + "\n"
	return os.WriteFile(path, []byte(text), 0o644)
}

func removeBlock(path string) error {
	old, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(stripBlock(string(old))), 0o644)
}

// legacyMarks are block markers from the project's earlier name, cleaned up too.
var legacyMarks = [][2]string{{"# >>> rahyab >>>", "# <<< rahyab <<<"}}

func stripBlock(s string) string {
	for _, m := range append([][2]string{{beginMark, endMark}}, legacyMarks...) {
		s = stripMarked(s, m[0], m[1])
	}
	return s
}

func stripMarked(s, begin, end string) string {
	for {
		i := strings.Index(s, begin)
		if i < 0 {
			return s
		}
		j := strings.Index(s[i:], end)
		if j < 0 {
			return s
		}
		e := i + j + len(end)
		if e < len(s) && s[e] == '\n' {
			e++
		}
		s = s[:i] + s[e:]
	}
}

func dirExists(p string) bool { fi, err := os.Stat(p); return err == nil && fi.IsDir() }

func tilde(p string) string {
	if h := home(); strings.HasPrefix(p, h) {
		return "~" + p[len(h):]
	}
	return p
}
