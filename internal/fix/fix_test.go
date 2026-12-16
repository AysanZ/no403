package fix

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Runs fix and restore against a throwaway HOME and checks that every file returns to its original state.
func TestApplyRestoreRoundTrip(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("USERPROFILE", home)                       // Windows: os.UserHomeDir
	t.Setenv("APPDATA", filepath.Join(home, ".config")) // Windows: os.UserConfigDir
	var userEnv map[string]*string
	userEnvSet = func(v map[string]string) (map[string]*string, bool, error) {
		userEnv = map[string]*string{}
		for k := range v {
			userEnv[k] = nil
		}
		return userEnv, true, nil
	}
	userEnvRestore = func(map[string]*string) error { userEnv = nil; return nil }
	t.Cleanup(func() { userEnvSet, userEnvRestore = setUserEnv, restoreUserEnv })

	bashrc := filepath.Join(home, ".bashrc")
	origBash := "alias ll='ls -l'\nexport EDITOR=vim" // no trailing newline on purpose
	must(t, os.WriteFile(bashrc, []byte(origBash), 0o644))
	must(t, os.MkdirAll(filepath.Join(home, ".gradle"), 0o755))
	props := filepath.Join(home, ".gradle", "gradle.properties")
	origProps := "org.gradle.jvmargs=-Xmx2g\n"
	must(t, os.WriteFile(props, []byte(origProps), 0o644))
	hasGit := exec.Command("git", "--version").Run() == nil
	if hasGit {
		must(t, exec.Command("git", "config", "--global", "http.proxy", "http://old:1").Run())
	}

	p, _ := url.Parse("http://127.0.0.1:12334")
	must(t, Apply(p, false))
	// Applying twice must not stack blocks.
	must(t, Apply(p, false))

	b, _ := os.ReadFile(bashrc)
	if strings.Count(string(b), beginMark) != 1 {
		t.Fatalf("bashrc should have exactly one block:\n%s", b)
	}
	env, _ := os.ReadFile(filepath.Join(home, ".config", "no403", "env.sh"))
	if !strings.Contains(string(env), `export HTTPS_PROXY="http://127.0.0.1:12334"`) {
		t.Fatalf("env.sh missing proxy:\n%s", env)
	}
	g, _ := os.ReadFile(props)
	if !strings.Contains(string(g), "systemProp.https.proxyPort=12334") || !strings.Contains(string(g), "org.gradle.jvmargs") {
		t.Fatalf("gradle.properties wrong:\n%s", g)
	}
	if hasGit {
		out, _ := exec.Command("git", "config", "--global", "--get", "http.proxy").Output()
		if strings.TrimSpace(string(out)) != p.String() {
			t.Fatalf("git proxy = %q", out)
		}
	}
	if got, ok := CurrentProxy(); !ok || got.String() != p.String() {
		t.Fatalf("CurrentProxy = %v", got)
	}

	must(t, Restore(false))

	b, _ = os.ReadFile(bashrc)
	if strings.TrimRight(string(b), "\n") != origBash {
		t.Fatalf("bashrc not restored:\n%q", b)
	}
	g, _ = os.ReadFile(props)
	if string(g) != origProps {
		t.Fatalf("gradle.properties not restored:\n%q", g)
	}
	if hasGit {
		out, _ := exec.Command("git", "config", "--global", "--get", "http.proxy").Output()
		if strings.TrimSpace(string(out)) != "http://old:1" {
			t.Fatalf("git proxy not restored: %q", out)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "no403", "env.sh")); !os.IsNotExist(err) {
		t.Fatalf("env.sh should be removed")
	}
	if _, ok := CurrentProxy(); ok {
		t.Fatalf("state should be gone")
	}
	if userEnv != nil {
		t.Fatalf("Windows user environment not restored")
	}
}

func TestStripBlockKeepsSurroundings(t *testing.T) {
	in := "a\n" + beginMark + "\nx\n" + endMark + "\nb\n"
	if got := stripBlock(in); got != "a\nb\n" {
		t.Fatalf("got %q", got)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestStripLegacyBlock(t *testing.T) {
	in := "a\n# >>> rahyab >>>\nexport X=1\n# <<< rahyab <<<\nb\n" + beginMark + "\ny\n" + endMark + "\n"
	if got := stripBlock(in); got != "a\nb\n" {
		t.Fatalf("got %q", got)
	}
}
