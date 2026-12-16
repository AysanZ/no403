//go:build windows

package fix

import (
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// setUserEnv writes vals to the user's environment (HKCU\Environment), which every terminal,
// editor and app started afterwards inherits, and returns the previous values (nil: absent).
func setUserEnv(vals map[string]string) (map[string]*string, bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return nil, false, err
	}
	defer k.Close()
	prev := map[string]*string{}
	for n, v := range vals {
		if old, _, err := k.GetStringValue(n); err == nil {
			o := old
			prev[n] = &o
		} else {
			prev[n] = nil
		}
		if err := k.SetStringValue(n, v); err != nil {
			return prev, true, err
		}
	}
	broadcastEnv()
	return prev, true, nil
}

func restoreUserEnv(prev map[string]*string) error {
	if len(prev) == 0 {
		return nil
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for n, v := range prev {
		if v != nil {
			err = k.SetStringValue(n, *v)
		} else if err = k.DeleteValue(n); err == registry.ErrNotExist {
			err = nil
		}
		if err != nil {
			return err
		}
	}
	broadcastEnv()
	return nil
}

// broadcastEnv tells Explorer to reload the environment, so apps started from the
// Start menu (not just from a new terminal) see the change.
func broadcastEnv() {
	const hwndBroadcast, wmSettingChange, smtoAbortIfHung = 0xffff, 0x1A, 0x2
	env, _ := windows.UTF16PtrFromString("Environment")
	var result uintptr
	windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(
		hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)), smtoAbortIfHung, 5000,
		uintptr(unsafe.Pointer(&result)))
}
