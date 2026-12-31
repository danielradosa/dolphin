package main

import (
	"errors"
	"net/url"
	"strings"
)

var ErrNoSearchEngine = errors.New("not a URL and no search engine configured")

func Locate(input string, searchURL string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "about:blank", nil
	}

	lower := strings.ToLower(input)
	if strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "about:") ||
		strings.HasPrefix(lower, "file://") {
		return input, nil
	}

	if !strings.ContainsAny(input, " \t") {
		if isLocalhost(lower) {
			return "http://" + input, nil
		}
		if strings.Contains(input, ".") &&
			!strings.HasPrefix(input, ".") &&
			!strings.HasSuffix(input, ".") {
			return "https://" + input, nil
		}
	}

	if searchURL == "" {
		return "", ErrNoSearchEngine
	}
	return searchURL + url.QueryEscape(input), nil
}

func isLocalhost(s string) bool {
	for _, host := range []string{"localhost", "127.0.0.1"} {
		if s == host || strings.HasPrefix(s, host+":") || strings.HasPrefix(s, host+"/") {
			return true
		}
	}
	return false
}
