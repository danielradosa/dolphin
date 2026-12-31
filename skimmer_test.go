package main

import "testing"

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
