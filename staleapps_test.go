package main

import (
	"strings"
	"testing"
)

func TestProxiedEnv(t *testing.T) {
	if !proxiedEnv("PATH=/bin\x00HTTPS_PROXY=http://127.0.0.1:12335\x00", "127.0.0.1:12335") {
		t.Fatal("upper-case var not seen")
	}
	if !proxiedEnv("https_proxy=http://127.0.0.1:12335/\x00", "127.0.0.1:12335") {
		t.Fatal("lower-case var not seen")
	}
	if proxiedEnv("https_proxy=http://127.0.0.1:12334/\x00", "127.0.0.1:12335") {
		t.Fatal("other port counted as ours")
	}
	if proxiedEnv("PATH=/bin\x00", "127.0.0.1:12335") {
		t.Fatal("no proxy counted as ours")
	}
}

func TestWithProxy(t *testing.T) {
	env := withProxy([]string{"PATH=/bin", "https_proxy=http://old:1", "ALL_PROXY=socks5://x:2"}, "http://127.0.0.1:12335")
	got := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		got[k] = v
	}
	if got["https_proxy"] != "http://127.0.0.1:12335" || got["HTTPS_PROXY"] != "http://127.0.0.1:12335" {
		t.Fatalf("proxy not set: %v", got)
	}
	if _, ok := got["ALL_PROXY"]; ok {
		t.Fatal("stale ALL_PROXY kept")
	}
	if got["PATH"] != "/bin" {
		t.Fatal("PATH lost")
	}
}

func TestStatParent(t *testing.T) {
	if got := statParent("4711 (code (helper) x) S 4700 4711 0"); got != 4700 {
		t.Fatalf("got %d", got)
	}
}
