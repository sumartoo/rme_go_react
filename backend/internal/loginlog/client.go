package loginlog

import (
	"net/http"
	"net/netip"
	"regexp"
	"strings"
)

// maxUserAgent caps the stored header (bytes); real ones are 100-250.
const maxUserAgent = 512

// clientIP returns the address the request came from, "" when unknown.
//
// Every proxy appends the address of its own caller to X-Forwarded-For, so only
// the last proxyHops entries were written by our proxies; anything before them
// is whatever the client sent and must not be trusted.
func clientIP(r *http.Request, proxyHops int) string {
	if proxyHops > 0 {
		if fwd := strings.Join(r.Header.Values("X-Forwarded-For"), ","); fwd != "" {
			parts := strings.Split(fwd, ",")
			return parseIP(parts[max(len(parts)-proxyHops, 0)])
		}
	}
	return parseIP(r.RemoteAddr)
}

// parseIP accepts an address with or without a port.
func parseIP(s string) string {
	s = strings.TrimSpace(s)
	addr, err := netip.ParseAddr(s)
	if err != nil {
		ap, err := netip.ParseAddrPort(s)
		if err != nil {
			return ""
		}
		addr = ap.Addr()
	}
	return addr.Unmap().WithZone("").String()
}

// cleanUserAgent makes the header storable: PostgreSQL rejects invalid UTF-8.
func cleanUserAgent(ua string) string {
	if len(ua) > maxUserAgent {
		ua = ua[:maxUserAgent]
	}
	return strings.TrimSpace(strings.ToValidUTF8(ua, ""))
}

// browsers in order of precedence: Edge, Opera and Samsung Internet also call
// themselves Chrome, and Chrome also calls itself Safari.
var browsers = []struct {
	name string
	re   *regexp.Regexp
}{
	{"Edge", regexp.MustCompile(`Edg(?:e|A|iOS)?/(\d+)`)},
	{"Opera", regexp.MustCompile(`(?:OPR|OPiOS)/(\d+)`)},
	{"Samsung Internet", regexp.MustCompile(`SamsungBrowser/(\d+)`)},
	{"Firefox", regexp.MustCompile(`(?:Firefox|FxiOS)/(\d+)`)},
	{"Chrome", regexp.MustCompile(`(?:Chrome|CriOS)/(\d+)`)},
	{"Safari", regexp.MustCompile(`Version/(\d+)\S* (?:Mobile/\S+ )?Safari/`)},
}

// systems in order of precedence: Android also says Linux, iPhone says Mac OS X.
var systems = []struct{ token, name string }{
	{"Windows", "Windows"},
	{"Android", "Android"},
	{"iPhone", "iPhone"},
	{"iPad", "iPad"},
	{"CrOS", "ChromeOS"},
	{"Macintosh", "macOS"},
	{"Linux", "Linux"},
}

// browserName summarises a User-Agent, e.g. "Chrome 142 (Windows)". Anything
// that is not a known browser is "Lainnya"; a missing header is "".
func browserName(ua string) string {
	if ua == "" {
		return ""
	}
	name := "Lainnya"
	for _, b := range browsers {
		if m := b.re.FindStringSubmatch(ua); m != nil {
			name = b.name + " " + m[1]
			break
		}
	}
	for _, s := range systems {
		if strings.Contains(ua, s.token) {
			return name + " (" + s.name + ")"
		}
	}
	return name
}
