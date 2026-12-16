package warp

import (
	"net/netip"
	"testing"
)

func TestSocksUDPHeaderRoundTrip(t *testing.T) {
	for _, s := range []string{"162.159.192.1:2408", "[2606:4700:d0::a29f:c001]:2408"} {
		ap := netip.MustParseAddrPort(s)
		pkt := append(socksUDPHeader(ap), []byte("payload")...)
		got, off, ok := parseSocksUDP(pkt)
		if !ok || got != ap || string(pkt[off:]) != "payload" {
			t.Fatalf("%s: got %v off=%d ok=%v", s, got, off, ok)
		}
	}
	// fragmented packets (FRAG != 0) must be dropped
	pkt := socksUDPHeader(netip.MustParseAddrPort("1.2.3.4:5"))
	pkt[2] = 1
	if _, _, ok := parseSocksUDP(append(pkt, 'x')); ok {
		t.Fatal("fragment accepted")
	}
}

func TestRouterDomainMatch(t *testing.T) {
	r := &Router{Domains: DefaultDomains}
	for host, want := range map[string]bool{
		"generativelanguage.googleapis.com": true,
		"GEMINI.google.com.":                true,
		"www.cloudflare.com":                true,
		"googleapis.com":                    false,
		"evilgemini.google.com":             false,
		"registry.npmjs.org":                false,
		"storage.googleapis.com":            false,
	} {
		if got := r.viaWARP(host); got != want {
			t.Errorf("%s: got %v want %v", host, got, want)
		}
	}
	if !(&Router{All: true}).viaWARP("anything.example") {
		t.Error("--all should route everything")
	}
}

func TestKeyConversion(t *testing.T) {
	h, err := b64ToHex(defaultPeer)
	if err != nil || len(h) != 64 {
		t.Fatalf("peer key: %v %q", err, h)
	}
	if _, err := b64ToHex("short"); err == nil {
		t.Fatal("bad key accepted")
	}
}
