package main

import (
	"errors"
	"net/url"
	"strings"
)

const (
	blankPage = "about:blank"
	blankName = "dolphin:blank"
)

var ErrNoSearchEngine = errors.New("No search engine set. Add a default_search line to your config")

func Locate(input string, tide Tide, buoys map[string]string) (string, error) {
	input = strings.TrimSpace(input)
	lower := strings.ToLower(input)
	if input == "" || lower == blankName {
		return blankPage, nil
	}
	if lower == settingsName {
		return settingsName, nil
	}

	if !strings.ContainsAny(input, " \t") {
		if target, ok := buoys[lower]; ok {
			return target, nil
		}
	}

	if prefix, query, hasQuery := strings.Cut(input, " "); hasQuery {
		if base, ok := tide.Searches[strings.ToLower(prefix)]; ok {
			return base + url.QueryEscape(strings.TrimSpace(query)), nil
		}
	}

	if strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "about:") ||
		strings.HasPrefix(lower, "file://") {
		return input, nil
	}

	if !strings.ContainsAny(input, " \t") {
		if tide.AllowsHTTP(hostOf("http://" + input)) {
			return "http://" + input, nil
		}
		if strings.Contains(input, ".") &&
			!strings.HasPrefix(input, ".") &&
			!strings.HasSuffix(input, ".") {
			return "https://" + input, nil
		}
	}

	if tide.DefaultSearch == "" {
		return "", ErrNoSearchEngine
	}
	return tide.DefaultSearch + url.QueryEscape(input), nil
}

func isLocalhost(s string) bool {
	for _, host := range []string{"localhost", "127.0.0.1"} {
		if s == host || strings.HasPrefix(s, host+":") || strings.HasPrefix(s, host+"/") {
			return true
		}
	}
	return false
}
