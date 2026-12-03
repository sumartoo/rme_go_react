package loginlog

import (
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestClientIP(t *testing.T) {
	for _, c := range []struct {
		name, remote string
		fwd          []string
		hops         int
		want         string
	}{
		{"no proxy", "192.168.0.7:5123", nil, 1, "192.168.0.7"},
		{"behind nginx", "172.23.0.4:5123", []string{"192.168.0.7"}, 1, "192.168.0.7"},
		{"client sent its own header", "172.23.0.4:5123", []string{"1.2.3.4, 192.168.0.7"}, 1, "192.168.0.7"},
		{"header sent twice", "172.23.0.4:5123", []string{"1.2.3.4", "192.168.0.7"}, 1, "192.168.0.7"},
		{"extra proxy in front", "172.23.0.4:5123", []string{"1.2.3.4, 203.0.113.9, 172.23.0.1"}, 2, "203.0.113.9"},
		{"fewer entries than proxies", "172.23.0.4:5123", []string{"192.168.0.7"}, 2, "192.168.0.7"},
		{"header ignored without proxies", "192.168.0.7:5123", []string{"1.2.3.4"}, 0, "192.168.0.7"},
		{"ipv6", "[2001:db8::1]:5123", nil, 1, "2001:db8::1"},
		{"ipv4 in ipv6, with port", "172.23.0.4:1", []string{"[::ffff:10.0.0.1]:99"}, 1, "10.0.0.1"},
		{"garbage", "172.23.0.4:1", []string{"'; DROP TABLE"}, 1, ""},
	} {
		r := httptest.NewRequest("POST", "/api/auth/login", nil)
		r.RemoteAddr = c.remote
		for _, f := range c.fwd {
			r.Header.Add("X-Forwarded-For", f)
		}
		if got := clientIP(r, c.hops); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestBrowserName(t *testing.T) {
	const win = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) "
	const kit = "AppleWebKit/537.36 (KHTML, like Gecko) "
	for ua, want := range map[string]string{
		win + kit + "Chrome/142.0.0.0 Safari/537.36":                                                                                                    "Chrome 142 (Windows)",
		win + kit + "Chrome/142.0.0.0 Safari/537.36 Edg/142.0.0.0":                                                                                      "Edge 142 (Windows)",
		win + kit + "Chrome/142.0.0.0 Safari/537.36 OPR/120.0.0.0":                                                                                      "Opera 120 (Windows)",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0":                                                              "Firefox 140 (Windows)",
		"Mozilla/5.0 (Linux; Android 10; K) " + kit + "Chrome/142.0.0.0 Mobile Safari/537.36":                                                           "Chrome 142 (Android)",
		"Mozilla/5.0 (Linux; Android 10; K) " + kit + "SamsungBrowser/28.0 Chrome/130.0 Safari/537":                                                     "Samsung Internet 28 (Android)",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Safari/605.1.15":                         "Safari 18 (macOS)",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Mobile/15E148 Safari/604.1":       "Safari 18 (iPhone)",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/142.0.7444.1 Mobile/15E148 Safari/604.1": "Chrome 142 (iPhone)",
		"curl/8.9.1": "Lainnya",
		"":           "",
	} {
		if got := browserName(ua); got != want {
			t.Errorf("%q: got %q, want %q", ua, got, want)
		}
	}
}

func TestCleanUserAgent(t *testing.T) {
	got := cleanUserAgent("a\xff" + strings.Repeat("é", 600))
	if !utf8.ValidString(got) || len(got) > maxUserAgent || !strings.HasPrefix(got, "aé") {
		t.Errorf("not storable: %d bytes, %q", len(got), got)
	}
}
