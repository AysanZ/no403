package sysproxy

import (
	"strconv"
	"strings"
)

// parseProxyServer reads the HTTP port from a Windows ProxyServer value: either "host:port"
// for every protocol, or "http=host:port;https=host:port;socks=host:port".
func parseProxyServer(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	addr := s
	if strings.Contains(s, "=") {
		addr = ""
		for _, part := range strings.Split(s, ";") {
			k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
			if strings.EqualFold(k, "http") {
				addr = v
				break
			}
			if strings.EqualFold(k, "https") && addr == "" {
				addr = v
			}
		}
	}
	addr = strings.TrimPrefix(strings.TrimPrefix(addr, "http://"), "https://")
	i := strings.LastIndexByte(addr, ':')
	if i < 0 {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimRight(addr[i+1:], "/"))
	return n
}
