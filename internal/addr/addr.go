package addr

import (
	"net"
	"strings"
)

func SiteOf(rawURL string) string {
	return strings.TrimSuffix(WithoutPort(HostOf(rawURL)), ".")
}

func IsWeb(rawURL string) bool {
	return strings.HasPrefix(strings.ToLower(rawURL), "http")
}

func WithoutPort(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		return name
	}
	return strings.Trim(host, "[]")
}

func WithoutFragment(url string) string {
	url, _, _ = strings.Cut(url, "#")
	return url
}

func HostOf(rawURL string) string {
	_, rest, _ := strings.Cut(rawURL, "://")
	if end := strings.IndexAny(rest, `/\?#`); end >= 0 {
		rest = rest[:end]
	}
	return strings.ToLower(rest[strings.LastIndex(rest, "@")+1:])
}

func IsDomain(host string) bool {
	if net.ParseIP(host) != nil || !strings.Contains(host, ".") {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if label == "" || strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
			return false
		}
	}
	return true
}

func IsLocalhost(s string) bool {
	for _, host := range []string{"localhost", "127.0.0.1"} {
		if s == host || strings.HasPrefix(s, host+":") || strings.HasPrefix(s, host+"/") {
			return true
		}
	}
	return false
}

func IsBlank(url string) bool {
	return url == "" || url == EmptyPage || url == BlankName
}

func CommandIn(address, pages string) (string, bool) {
	command, ok := strings.CutPrefix(address, pages)
	return command, ok && strings.Contains(command, "?")
}

func IsOwn(address string) bool {
	return strings.HasPrefix(strings.ToLower(address), OwnPrefix)
}
