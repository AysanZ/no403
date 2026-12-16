package sysproxy

import (
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

const schema = "org.gnome.system.proxy" // GNOME, Cinnamon, Budgie, Unity, MATE-with-gsettings

var gnomeKeys = []string{
	schema + " mode",
	schema + ".http host", schema + ".http port",
	schema + ".https host", schema + ".https port",
	schema + ".socks host", schema + ".socks port",
}

type gnome struct{}

func (gnome) supported() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if _, err := exec.LookPath("gsettings"); err != nil {
		return false
	}
	return exec.Command("gsettings", "get", schema, "mode").Run() == nil
}

func gget(k string) (string, error) {
	parts := strings.SplitN(k, " ", 2)
	b, err := exec.Command("gsettings", "get", parts[0], parts[1]).Output()
	return strings.TrimSpace(string(b)), err
}

func gset(k, v string) error {
	parts := strings.SplitN(k, " ", 2)
	if out, err := exec.Command("gsettings", "set", parts[0], parts[1], v).CombinedOutput(); err != nil {
		return fmt.Errorf("gsettings set %s: %v %s", k, err, out)
	}
	return nil
}

func (gnome) snapshot() (map[string]string, error) {
	v := map[string]string{}
	for _, k := range gnomeKeys {
		s, err := gget(k)
		if err != nil {
			return nil, err
		}
		v[k] = s
	}
	return v, nil
}

func (gnome) restore(v map[string]string) error {
	// mode last, so we never briefly enable a half-written config
	for _, k := range append(gnomeKeys[1:], gnomeKeys[0]) {
		if s, ok := v[k]; ok {
			if err := gset(k, s); err != nil {
				return err
			}
		}
	}
	return nil
}

func (gnome) point(host string, port int) error {
	h := "'" + host + "'"
	p := strconv.Itoa(port)
	for _, kv := range [][2]string{
		{schema + ".http host", h}, {schema + ".http port", p},
		{schema + ".https host", h}, {schema + ".https port", p},
		{schema + ".socks host", "''"}, {schema + ".socks port", "0"},
		{schema + " mode", "'manual'"},
	} {
		if err := gset(kv[0], kv[1]); err != nil {
			return err
		}
	}
	return nil
}

func (gnome) current() (int, bool) {
	mode, _ := gget(schema + " mode")
	p, _ := gget(schema + ".http port")
	n, _ := strconv.Atoi(p)
	return n, mode == "'manual'"
}

func (gnome) disable() error { return gset(gnomeKeys[0], "'none'") }
