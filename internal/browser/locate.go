package browser

import (
	"net/url"
	"slices"
	"strings"

	"dolphin/internal/addr"
	"dolphin/internal/config"
)

func Locate(input string, tide config.Tide, buoys map[string]string) string {
	input = strings.TrimSpace(input)
	lower := strings.ToLower(input)
	if input == "" {
		return addr.BlankName
	}

	if !strings.ContainsAny(input, " \t") {
		if target, ok := buoys[lower]; ok {
			return target
		}
	}

	if prefix, query, hasQuery := strings.Cut(input, " "); hasQuery {
		if base, ok := tide.Searches[strings.ToLower(prefix)]; ok {
			return base + url.QueryEscape(strings.TrimSpace(query))
		}
	}

	if strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "about:") ||
		strings.HasPrefix(lower, "file://") {
		return input
	}

	if !strings.ContainsAny(input, " \t") {
		if strings.HasPrefix(lower, addr.OwnPrefix) {
			if slices.Contains(addr.OpenPages, lower) {
				return lower
			}
			return addr.OwnPrefix + addr.NoPagePath
		}
		if tide.AllowsHTTP(addr.HostOf("http://" + input)) {
			return "http://" + input
		}
		if strings.Contains(input, ".") &&
			!strings.HasPrefix(input, ".") &&
			!strings.HasSuffix(input, ".") {
			return "https://" + input
		}
	}

	if tide.DefaultSearch == "" {
		return addr.OwnPrefix + addr.NoSearchPath
	}
	return tide.DefaultSearch + url.QueryEscape(input)
}
