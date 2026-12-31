package main

import (
	"os"
	"testing"
	"time"
)

func TestYouTubeScriptFollowsTheConfig(t *testing.T) {
	for config, want := range map[string]bool{
		"":                        true,
		"allow_ads example.com\n": true,
		"allow_ads youtube.com\n": false,
		"adblock = no\n":          false,
	} {
		if tide, _ := loadConfig(t, config); (tide.PageScript() != "") != want {
			t.Errorf("%q: script on = %v, want %v", config, !want, want)
		}
	}
}

func TestFiltersGetOld(t *testing.T) {
	dir, tide := t.TempDir(), DefaultTide()
	if !filtersAreOld(dir, tide) {
		t.Error("a missing list is not old")
	}
	path := listFile(dir, defaultList)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if filtersAreOld(dir, tide) {
		t.Error("a new list is old")
	}
	lastMonth := time.Now().AddDate(0, -1, 0)
	if err := os.Chtimes(path, lastMonth, lastMonth); err != nil {
		t.Fatal(err)
	}
	if !filtersAreOld(dir, tide) {
		t.Error("last month's list is not old")
	}
	tide.Adblock = false
	if filtersAreOld(dir, tide) {
		t.Error("lists are used with adblock off")
	}
}
