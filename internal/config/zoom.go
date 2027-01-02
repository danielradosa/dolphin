package config

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"dolphin/internal/addr"
)

const (
	NormalZoom = 100
	MinZoom    = 25
	MaxZoom    = 500
)

func parseZoom(text string) (int, error) {
	percent, err := strconv.Atoi(strings.TrimSuffix(text, "%"))
	if err != nil || percent < MinZoom || percent > MaxZoom {
		return 0, fmt.Errorf("zoom needs a number from %d to %d, not %q", MinZoom, MaxZoom, text)
	}
	return percent, nil
}

func (t Tide) readZoom(fields []string) error {
	if len(fields) != 2 {
		return fmt.Errorf("expected 'zoom <site> <percent>'")
	}
	percent, err := parseZoom(fields[1])
	if err != nil {
		return err
	}
	if percent != NormalZoom {
		t.Zoom[strings.ToLower(fields[0])] = percent
	}
	return nil
}

func (t Tide) ZoomFor(address string) int {
	if percent, ok := t.Zoom[addr.SiteOf(address)]; ok {
		return percent
	}
	return NormalZoom
}

func (t Tide) ZoomLines() []string {
	var lines []string
	for _, site := range slices.Sorted(maps.Keys(t.Zoom)) {
		if site != "" {
			lines = append(lines, fmt.Sprintf("%s %d", site, t.Zoom[site]))
		}
	}
	return lines
}
