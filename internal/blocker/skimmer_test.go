package blocker

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"dolphin/internal/config"
)

func TestYouTubeScriptFollowsTheConfig(t *testing.T) {
	for site, want := range map[string]bool{"": true, "example.com": true, "youtube.com": false} {
		tide := config.DefaultTide()
		tide.AllowAds[site] = struct{}{}
		if (PageScript(tide) != "") != want {
			t.Errorf("ads allowed on %q: script on = %v, want %v", site, !want, want)
		}
	}
	tide := config.DefaultTide()
	tide.Adblock = false
	if PageScript(tide) != "" {
		t.Error("the script runs with adblock off")
	}
}

func TestListsAreOnlyDownloadedWhenAskedFor(t *testing.T) {
	dir, tide := t.TempDir(), config.DefaultTide()
	if WantsDownload(dir, tide) {
		t.Error("the built-in list is downloaded without being asked")
	}
	path := listFile(dir, DefaultList)
	save := func(age time.Duration) {
		t.Helper()
		if err := os.WriteFile(path, []byte("||a.com^\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, time.Now().Add(-age), time.Now().Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	tide.UpdateFilters = true
	save(0)
	if WantsDownload(dir, tide) {
		t.Error("a new list is downloaded again")
	}
	save(50 * 365 * 24 * time.Hour)
	if old := time.Since(builtInDate()) > maxListAge; WantsDownload(dir, tide) != old {
		t.Errorf("download = %v, but the newest list here is old = %v", !old, old)
	}

	tide = config.DefaultTide()
	tide.Blocklists = []string{"https://l.com/1"}
	if !WantsDownload(dir, tide) {
		t.Error("a list added in the config is never downloaded")
	}
	tide.Adblock = false
	if WantsDownload(dir, tide) {
		t.Error("lists are used with adblock off")
	}
}

func TestBuiltInListWorksWithoutDownload(t *testing.T) {
	dir, tide := t.TempDir(), config.DefaultTide()
	if date := builtInDate(); date.Year() < 2026 {
		t.Fatalf("the built-in list has the date %v", date)
	}
	s := NewSkimmer(dir, tide)
	if count := len(s.Blocked()); count < 100000 {
		t.Errorf("only %d domains", count)
	}
	if !s.ShouldBlock("https://www.googletagmanager.com/gtm.js", "https://a.com/") || s.ShouldBlock("https://github.com/", "") {
		t.Error("the built-in list blocks the wrong sites")
	}
}

func TestBlockListIDChangesWithWhatItBlocks(t *testing.T) {
	dir, tide := t.TempDir(), config.DefaultTide()
	first := NewBlockList(dir, tide).ID
	if first == "" || first != NewBlockList(dir, tide).ID {
		t.Fatalf("the ID %q does not stay the same", first)
	}
	tide.AllowAds["a.com"] = struct{}{}
	second := NewBlockList(dir, tide).ID
	if err := os.WriteFile(listFile(dir, DefaultList), []byte("||b.com^\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	third := NewBlockList(dir, tide).ID
	if first == second || second == third {
		t.Errorf("IDs %q, %q, %q", first, second, third)
	}
	tide.Adblock = false
	if id := NewBlockList(dir, tide).ID; id != "" {
		t.Errorf("there is an ID %q with adblock off", id)
	}
	tide = config.DefaultTide()
	tide.Blocklists = []string{"https://l.com/not-here"}
	if id := NewBlockList(dir, tide).ID; id != "" {
		t.Errorf("there is an ID %q without a list", id)
	}
}

func TestRulesForTheWebEngine(t *testing.T) {
	dir, tide := t.TempDir(), config.DefaultTide()
	tide.AllowAds = map[string]struct{}{"ok.com": {}, "b.org": {}}
	list := "! x\n||ads.a-b.com^\n||a.ads.a-b.com^\n||x.ok.com^\n0.0.0.0 t.net\n"
	if err := os.WriteFile(listFile(dir, DefaultList), []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
	parts := NewBlockList(dir, tide).Rules()
	if len(parts) != 1 {
		t.Fatalf("%d parts", len(parts))
	}
	var rules []struct {
		Trigger struct {
			Filter string   `json:"url-filter"`
			Sites  []string `json:"if-domain"`
		}
		Action struct{ Type string }
	}
	if err := json.Unmarshal([]byte(parts[0]), &rules); err != nil {
		t.Fatal(err)
	}
	if len(rules) != 3 || rules[2].Action.Type != "ignore-previous-rules" || !slices.Equal(rules[2].Trigger.Sites, []string{"*b.org", "*ok.com"}) {
		t.Fatalf("rules %+v", rules)
	}
	filter := regexp.MustCompile(rules[0].Trigger.Filter)
	for url, want := range map[string]bool{
		"https://ads.a-b.com/x": true, "https://c.ads.a-b.com:80/": true, "https://adsxa-b.com/": false, "https://bads.a-b.com/": false,
	} {
		if filter.MatchString(url) != want {
			t.Errorf("%s: blocked = %v", url, !want)
		}
	}

	tide = config.DefaultTide()
	many := make([]string, 2*maxRulesPerPart+1)
	for i := range many {
		many[i] = "a.com"
	}
	if parts := rulesFor(tide, many); len(parts) != 3 || !strings.HasPrefix(parts[2], "[{") || !strings.HasSuffix(parts[2], "}]") {
		t.Errorf("%d parts", len(parts))
	}
}
