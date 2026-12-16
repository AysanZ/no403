//go:build windows

package sysproxy

import (
	"os"
	"reflect"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// Runs against the real registry: NO403_WINTEST=1, under Wine or on a throwaway Windows user.
func TestWindowsApplyRestore(t *testing.T) {
	if os.Getenv("NO403_WINTEST") == "" {
		t.Skip("set NO403_WINTEST=1")
	}
	os.Setenv("APPDATA", t.TempDir())
	k, _, err := registry.CreateKey(registry.CURRENT_USER, inetKey, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	// Hiddify-like starting point, with a PAC URL that must come back.
	k.SetDWordValue("ProxyEnable", 1)
	k.SetStringValue("ProxyServer", "127.0.0.1:9") // nothing listens on 9
	k.SetStringValue("AutoConfigURL", "http://pac.example/proxy.pac")
	k.DeleteValue("ProxyOverride")
	k.Close()

	before, _ := native.snapshot()
	if err := Apply("127.0.0.1", 12335); err != nil {
		t.Fatal(err)
	}
	if port, on := Port(); port != 12335 || !on {
		t.Fatalf("after Apply: port %d on %v", port, on)
	}
	during, _ := native.snapshot()
	if _, ok := during["AutoConfigURL"]; ok {
		t.Fatal("PAC URL still set while active")
	}
	if !Pending() {
		t.Fatal("no saved state")
	}
	// Port 9 isn't listening, so Restore must put values back and then switch the proxy off.
	if ok, err := Restore(); !ok || err != nil {
		t.Fatalf("Restore: %v %v", ok, err)
	}
	after, _ := native.snapshot()
	before["ProxyEnable"] = "0"
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("restore mismatch:\n before %v\n after  %v", before, after)
	}
	if Pending() {
		t.Fatal("state file left behind")
	}
}
