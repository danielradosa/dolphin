package main

import (
	"net/url"
	"strings"
)

func Locate(input string, tide Tide, buoys map[string]string) string {
	input = strings.TrimSpace(input)
	lower := strings.ToLower(input)
	if input == "" {
		return blankName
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
		if strings.HasPrefix(lower, ownPrefix) {
			if lower == blankName || lower == settingsName {
				return lower
			}
			return ownPrefix + noPagePath
		}
		if tide.AllowsHTTP(hostOf("http://" + input)) {
			return "http://" + input
		}
		if strings.Contains(input, ".") &&
			!strings.HasPrefix(input, ".") &&
			!strings.HasSuffix(input, ".") {
			return "https://" + input
		}
	}

	if tide.DefaultSearch == "" {
		return ownPrefix + noSearchPath
	}
	return tide.DefaultSearch + url.QueryEscape(input)
}

func isLocalhost(s string) bool {
	for _, host := range []string{"localhost", "127.0.0.1"} {
		if s == host || strings.HasPrefix(s, host+":") || strings.HasPrefix(s, host+"/") {
			return true
		}
	}
	return false
}
