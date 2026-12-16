//go:build windows

package sysproxy

import (
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Windows keeps the proxy browsers, WinHTTP-aware apps and most VPN clients use in the
// user's Internet Settings. Hiddify and v2rayN write the same keys in system-proxy mode.
const inetKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

var native backend = winInet{}

type winInet struct{}

var (
	dwordKeys  = []string{"ProxyEnable"}
	stringKeys = []string{"ProxyServer", "ProxyOverride", "AutoConfigURL"}
)

func (winInet) supported() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

func (winInet) snapshot() (map[string]string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	v := map[string]string{}
	for _, n := range dwordKeys {
		if d, _, err := k.GetIntegerValue(n); err == nil {
			v[n] = strconv.FormatUint(d, 10)
		}
	}
	for _, n := range stringKeys {
		if s, _, err := k.GetStringValue(n); err == nil {
			v[n] = s
		}
	}
	return v, nil
}

func (winInet) restore(v map[string]string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for _, n := range stringKeys {
		if s, ok := v[n]; ok {
			err = k.SetStringValue(n, s)
		} else {
			err = deleteValue(k, n)
		}
		if err != nil {
			return err
		}
	}
	// ProxyEnable last, so we never briefly enable a half-written config
	for _, n := range dwordKeys {
		if s, ok := v[n]; ok {
			d, _ := strconv.ParseUint(s, 10, 32)
			err = k.SetDWordValue(n, uint32(d))
		} else {
			err = deleteValue(k, n)
		}
		if err != nil {
			return err
		}
	}
	notify()
	return nil
}

func (winInet) point(host string, port int) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.SetStringValue("ProxyServer", host+":"+strconv.Itoa(port)); err != nil {
		return err
	}
	if err := k.SetStringValue("ProxyOverride", "localhost;127.*;10.*;172.16.*;192.168.*;*.ir;<local>"); err != nil {
		return err
	}
	// A PAC script would win over ProxyServer; it is saved and put back by restore.
	if err := deleteValue(k, "AutoConfigURL"); err != nil {
		return err
	}
	if err := k.SetDWordValue("ProxyEnable", 1); err != nil {
		return err
	}
	notify()
	return nil
}

func (winInet) current() (int, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer k.Close()
	on, _, _ := k.GetIntegerValue("ProxyEnable")
	s, _, _ := k.GetStringValue("ProxyServer")
	return parseProxyServer(s), on == 1
}

func (winInet) disable() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.SetDWordValue("ProxyEnable", 0); err != nil {
		return err
	}
	notify()
	return nil
}

func deleteValue(k registry.Key, n string) error {
	if err := k.DeleteValue(n); err != nil && err != registry.ErrNotExist && !strings.Contains(err.Error(), "cannot find") {
		return err
	}
	return nil
}

var (
	wininet           = windows.NewLazySystemDLL("wininet.dll")
	internetSetOption = wininet.NewProc("InternetSetOptionW")
)

// notify tells running apps (browsers included) to re-read the settings without a restart.
func notify() {
	const settingsChanged, refresh = 39, 37
	internetSetOption.Call(0, settingsChanged, 0, 0)
	internetSetOption.Call(0, refresh, 0, 0)
}
