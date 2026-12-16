package main

import "testing"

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
