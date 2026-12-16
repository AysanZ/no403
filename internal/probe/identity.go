package probe

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Identity is what a remote service sees when you connect over a route.
type Identity struct {
	IP         string
	Country    string // ISO code, e.g. "DE"
	CountryNm  string
	ASN        string // "AS24940 Hetzner Online GmbH"
	Datacenter bool   // hosting/VPS provider: consumer services often refuse these
	WARP       bool   // Cloudflare WARP exit
	Err        error
}

func (id Identity) Iran() bool { return id.Country == "IR" }

// Provider returns a short provider name from the ASN string.
func (id Identity) Provider() string {
	s := id.ASN
	if i := strings.IndexByte(s, ' '); i > 0 {
		s = s[i+1:]
	}
	return s
}

// Whoami asks Cloudflare which IP and country it sees, then enriches it with ASN data.
func Whoami(r Route) Identity {
	c := r.Client(8 * time.Second)
	res := Get(c, "GET", "https://www.cloudflare.com/cdn-cgi/trace", nil, nil)
	if res.Err != nil {
		return Identity{Err: res.Err}
	}
	if res.Code != 200 {
		return Identity{Err: fmt.Errorf("trace: HTTP %d", res.Code)}
	}
	id := Identity{}
	for _, line := range strings.Split(res.Body, "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch k {
		case "ip":
			id.IP = v
		case "loc":
			id.Country = v
		case "warp":
			id.WARP = v == "on" || v == "plus"
		}
	}
	enrich(&id)
	return id
}

// enrich looks up the ASN directly (not through the route: we already know the IP).
func enrich(id *Identity) {
	c := Direct().Client(6 * time.Second)
	res := Get(c, "GET", "http://ip-api.com/json/"+id.IP+"?fields=status,country,countryCode,as,hosting", nil, nil)
	if res.Err == nil && res.Code == 200 {
		var v struct {
			Status      string `json:"status"`
			Country     string `json:"country"`
			CountryCode string `json:"countryCode"`
			AS          string `json:"as"`
			Hosting     bool   `json:"hosting"`
		}
		if json.Unmarshal([]byte(res.Body), &v) == nil && v.Status == "success" {
			id.ASN = v.AS
			id.CountryNm = v.Country
			id.Datacenter = v.Hosting
			if id.Country == "" {
				id.Country = v.CountryCode
			}
		}
	}
	if isCloudflare(id.ASN) {
		id.WARP = true
		id.Datacenter = false
	}
	if knownDatacenter(id.ASN) {
		id.Datacenter = true
	}
}

func isCloudflare(asn string) bool { return strings.HasPrefix(asn, "AS13335 ") }

// Providers whose IP ranges are widely listed as hosting/VPN by anti-abuse databases.
var datacenterHints = []string{
	"hetzner", "ovh", "digitalocean", "linode", "akamai", "vultr", "choopa", "amazon", "google llc", "google cloud",
	"microsoft", "oracle", "contabo", "leaseweb", "m247", "scaleway", "online s.a.s", "ionos", "hostinger", "alibaba",
	"tencent", "datacamp", "cdn77", "g-core", "gcore", "hostwinds", "frantech", "buyvm", "racknerd", "colocrossing",
	"aeza", "pq hosting", "stark industries", "worldstream", "servers.com", "netcup", "timeweb", "selectel", "hetzner",
	"limestone", "psychz", "quadranet", "tzulo", "the constant company", "melbikomas", "kamatera", "upcloud", "fly.io",
}

func knownDatacenter(asn string) bool {
	a := strings.ToLower(asn)
	for _, h := range datacenterHints {
		if strings.Contains(a, h) {
			return true
		}
	}
	return false
}
