//go:build windows

package fix

import (
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestUserEnvRoundTrip(t *testing.T) {
	if os.Getenv("NO403_WINTEST") == "" {
		t.Skip("set NO403_WINTEST=1")
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, "Environment", registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	k.SetStringValue("HTTPS_PROXY", "http://old:1")
	k.DeleteValue("HTTP_PROXY")
	k.Close()

	prev, ok, err := setUserEnv(map[string]string{"HTTP_PROXY": "http://127.0.0.1:12335", "HTTPS_PROXY": "http://127.0.0.1:12335"})
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	k, _ = registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE)
	v, _, _ := k.GetStringValue("HTTP_PROXY")
	k.Close()
	if v != "http://127.0.0.1:12335" {
		t.Fatalf("not set: %q", v)
	}
	if err := restoreUserEnv(prev); err != nil {
		t.Fatal(err)
	}
	k, _ = registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE)
	defer k.Close()
	if v, _, _ := k.GetStringValue("HTTPS_PROXY"); v != "http://old:1" {
		t.Fatalf("HTTPS_PROXY not restored: %q", v)
	}
	if _, _, err := k.GetStringValue("HTTP_PROXY"); err != registry.ErrNotExist {
		t.Fatalf("HTTP_PROXY should be gone: %v", err)
	}
}
