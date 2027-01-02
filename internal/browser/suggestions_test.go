package browser

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"dolphin/internal/engine"
)

func addressesOf(suggestions []engine.Suggestion) []string {
	var addresses []string
	for _, s := range suggestions {
		addresses = append(addresses, s.Address)
	}
	return addresses
}

func TestSuggestions(t *testing.T) {
	d, _ := startDolphin(t, t.TempDir(), "save_history = yes\nsearch w https://w.org/?q=\n")
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.Local)
	var file strings.Builder
	visit := func(daysAgo int, address, title string, times int) {
		for range times {
			fmt.Fprintf(&file, "%s\t%s\t%s\n", now.AddDate(0, 0, -daysAgo).Format(logTimeFormat), address, title)
		}
	}
	visit(90, "https://github.com/old/project", "An old project on GitHub", 1)
	visit(3, "https://github.com/", "GitHub", 3)
	visit(1, "https://www.github.com/#top", "GitHub again", 2)
	visit(0, "https://news.example.com/git-tips", "Ten tips for git", 1)
	visit(0, "https://legit.com/", "Legit", 1)
	visit(2, "https://cs.wikipedia.org/wiki/Delf%C3%ADn", "Delfín – Wikipedie", 1)
	writeFile(t, d.cove.HistoryFile(), file.String())
	d.buoys = map[string]string{"mail": "https://mail.proton.me/inbox", "gh": "https://github.com"}

	for typed, want := range map[string][]string{
		"git":                {"https://github.com", "https://github.com/old/project", "https://news.example.com/git-tips", "https://legit.com/"},
		"GITHUB old":         {"https://github.com/old/project"},
		"https://github.com": {"https://github.com", "https://github.com/old/project"},
		"www.github.com/old": {"https://github.com/old/project"},
		"tips git":           {"https://news.example.com/git-tips"},
		"delfín":             {"https://cs.wikipedia.org/wiki/Delf%C3%ADn"},
		"proton":             {"https://mail.proton.me/inbox"},
		"mail":               {"https://mail.proton.me/inbox"},
		"sett":               {"dolphin:settings"},
		"etting":             nil,
		"dolphin:d":          {"dolphin:downloads"},
		"w github":           nil,
		":filters":           nil,
		"/git":               nil,
		"  ":                 nil,
		"nothing like it":    nil,
	} {
		if got := addressesOf(d.suggest(typed, now)); !slices.Equal(got, want) {
			t.Errorf("%q suggests %q, want %q", typed, got, want)
		}
	}
	if first := d.suggest("proton", now)[0]; first.Title != "mail" {
		t.Errorf("a bookmark without a page title is called %q", first.Title)
	}
}

func TestSuggestionsFollowTheSettings(t *testing.T) {
	d, pod := startDolphin(t, t.TempDir(), "save_history = yes\n")
	openPage(d, 1, "https://a-site.com/", "A site")
	d.handleTyping("a-si")
	if want := []string{"https://a-site.com/"}; !slices.Equal(addressesOf(pod.suggestions), want) {
		t.Errorf("suggests %v", pod.suggestions)
	}
	openPage(d, 1, "https://a-side.com/", "A side")
	if d.handleTyping("a-si"); len(pod.suggestions) != 2 {
		t.Errorf("a new page is missing in %v", pod.suggestions)
	}
	d.handleSetting("name=save_history&value=no")
	if d.handleTyping("a-si"); len(pod.suggestions) != 0 {
		t.Errorf("suggests %v without history", pod.suggestions)
	}
	d.handleSetting("name=suggestions&value=no")
	if d.handleTyping("sett"); len(pod.suggestions) != 0 {
		t.Errorf("suggests %v while they are off", pod.suggestions)
	}
}

func TestSuggestionTitlesAreShortAndClean(t *testing.T) {
	if got := shortTitle("a\u202eb\tc\n"); got != "ab c" {
		t.Errorf("got %q", got)
	}
	if got := []rune(shortTitle(strings.Repeat("č", 100))); len(got) != maxTitleLength || got[len(got)-1] != '…' {
		t.Errorf("got %d letters", len(got))
	}
}

func BenchmarkSuggestions(b *testing.B) {
	d := &Dolphin{tide: testDolphin().tide}
	d.tide.Suggestions = true
	for i := range 9000 {
		d.places = append(d.places, place{address: "https://a.com", short: fmt.Sprintf("site%d.com/some/longer/path", i), text: fmt.Sprintf("site%d.com/some/longer/path a title of this page", i), visits: 1})
	}
	for b.Loop() {
		d.suggest("title pa", time.Now())
	}
}
