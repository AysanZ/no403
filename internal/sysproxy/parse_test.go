package sysproxy

import "testing"

func TestParseProxyServer(t *testing.T) {
	for in, want := range map[string]int{
		"127.0.0.1:12334": 12334,
		"http=127.0.0.1:10809;https=127.0.0.1:10809": 10809,
		"https=127.0.0.1:7890;socks=127.0.0.1:7891":  7890,
		"socks=127.0.0.1:1080":                       0,
		"http://127.0.0.1:2080":                      2080,
		"":                                           0,
	} {
		if got := parseProxyServer(in); got != want {
			t.Errorf("%q: got %d, want %d", in, got, want)
		}
	}
}
