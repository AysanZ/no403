package probe

import (
	"os"
	"testing"
)

// RAHYAB_NET=1 go test ./internal/probe -run TestRealIPs -v   (needs internet)
func TestRealIPs(t *testing.T) {
	if os.Getenv("RAHYAB_NET") == "" {
		t.Skip("network test")
	}
	cases := []struct {
		ip         string
		datacenter bool
	}{
		{"213.133.116.44", true}, // hetzner.com
		{"5.161.0.10", true},     // Hetzner Cloud, Ashburn
		{"198.27.92.14", true},   // OVH
		{"104.19.173.68", false}, // Cloudflare (CDN, treated as WARP/clean)
		{"2.176.0.1", false},     // residential ISP (Iran)
	}
	for _, c := range cases {
		id := Identity{IP: c.ip}
		enrich(&id)
		t.Logf("%-16s %-3s dc=%-5v warp=%-5v %s", c.ip, id.Country, id.Datacenter, id.WARP, id.ASN)
		if id.Datacenter != c.datacenter {
			t.Errorf("%s: datacenter=%v, want %v", c.ip, id.Datacenter, c.datacenter)
		}
	}
}
