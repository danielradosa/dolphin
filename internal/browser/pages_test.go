package browser

import (
	"strings"
	"testing"

	"dolphin/internal/blocker"
	"dolphin/internal/config"
	"dolphin/internal/engine"
)

func testDolphin() *Dolphin {
	tide := config.DefaultTide()
	return &Dolphin{pages: engine.PagePrefix + "secret/", tide: tide, blocks: blocker.BlockList{ID: "some"}, buoys: map[string]string{}}
}

func TestAddressesAreLocated(t *testing.T) {
	tide := config.DefaultTide()
	tide.Searches["w"] = "https://w.org/?q="
	buoys := map[string]string{"gh": "https://github.com"}
	for input, want := range map[string]string{
		"":                      "dolphin:blank",
		"dolphin:blank":         "dolphin:blank",
		"Dolphin:Settings":      "dolphin:settings",
		"dolphin:history":       "dolphin:history",
		"dolphin:Downloads":     "dolphin:downloads",
		"dolphin:history?clear": "dolphin:no-page",
		"dolphin:nope":          "dolphin:no-page",
		"dolphin://x/set?a":     "dolphin:no-page",
		"dolphin: the movie":    "dolphin:no-search",
		"two words":             "dolphin:no-search",
		"gh":                    "https://github.com",
		"w two words":           "https://w.org/?q=two+words",
		"example.com":           "https://example.com",
		"localhost:80":          "http://localhost:80",
		"about:blank":           "about:blank",
	} {
		if got := Locate(input, tide, buoys); got != want {
			t.Errorf("%q: got %q, want %q", input, got, want)
		}
	}
	tide.DefaultSearch = "https://s.com/?q="
	if got := Locate("two words", tide, buoys); got != "https://s.com/?q=two+words" {
		t.Errorf("search went to %q", got)
	}
}

func TestOwnPagesKeepTheirAddressSecret(t *testing.T) {
	d := testDolphin()
	for _, name := range []string{"dolphin:blank", "dolphin:settings", "dolphin:history", "dolphin:downloads", "dolphin:no-search"} {
		if address := d.addressOf(name); address != d.pages+name[len("dolphin:"):] || d.nameOf(address) != name {
			t.Errorf("%s became %s and then %s", name, address, d.nameOf(address))
		}
	}
	if d.nameOf("https://a.com/") != "https://a.com/" || d.addressOf("https://a.com/") != "https://a.com/" {
		t.Error("a web address was changed")
	}
	if d.page("dolphin://guess/blank") != "" || d.page("https://a.com/") != "" {
		t.Error("a page was served at a guessed address")
	}
	for _, path := range []string{"blank", "no-search", "no-page", "bad-address", "anything"} {
		if page := d.page(d.pages + path); page == "" || strings.Contains(page, "secret") {
			t.Errorf("%s is empty or shows the secret address", path)
		}
	}
}

func TestWebsitesCannotReachOwnPages(t *testing.T) {
	d := testDolphin()
	for _, address := range []string{
		"dolphin:set?name=adblock&value=no", "dolphin:settings", "dolphin:history", "dolphin:downloads?open=1", "dolphin:blank", "dolphin://guess/settings", "DOLPHIN:set?name=adblock&value=no",
	} {
		name := d.nameOf(address)
		if name != "dolphin:no-page" || d.addressOf(name) != d.pages+"no-page" {
			t.Errorf("%s became %s and opens %s", address, name, d.addressOf(name))
		}
	}
	for _, name := range []string{"dolphin:set?name=adblock&value=no", "dolphin:settings?x", "dolphin://settings", "Dolphin:set?name=adblock&value=no"} {
		if got := d.addressOf(name); got != d.pages+"no-page" {
			t.Errorf("%s opens %s", name, got)
		}
	}
	d.buoys["trap"] = "dolphin:set?name=adblock&value=no"
	if strings.Contains(d.page(d.pages+"blank"), `href="set?`) {
		t.Error("a bookmark on the start page can change a setting")
	}
}

func TestStartPageListsBookmarks(t *testing.T) {
	d := testDolphin()
	if page := d.page(d.pages + "blank"); !strings.Contains(page, "No bookmarks yet") || !strings.Contains(page, "pick a search engine") {
		t.Error("the empty start page does not say what to do")
	}

	d.tide.DefaultSearch = "https://s.com/?q="
	d.buoys = map[string]string{
		"wiki": "https://en.wikipedia.org/a?b=1&c=<x>",
		"gh":   "https://github.com",
		"set":  "dolphin:settings",
		"bad":  "javascript:alert(1)",
	}
	page := d.page(d.pages + "blank")
	for _, want := range []string{`href="https://github.com"`, `href="settings"`, "b=1&amp;c=&lt;x&gt;"} {
		if !strings.Contains(page, want) {
			t.Errorf("%s is missing", want)
		}
	}
	for _, unwanted := range []string{"No bookmarks yet", "pick a search engine", "not blocked yet", `href="javascript`, "ZgotmplZ", "<x>"} {
		if strings.Contains(page, unwanted) {
			t.Errorf("%s is on the page", unwanted)
		}
	}
	if strings.Index(page, ">gh<") > strings.Index(page, ">wiki<") {
		t.Error("bookmarks are not in order")
	}

	d.blocks = blocker.BlockList{}
	if !strings.Contains(d.page(d.pages+"blank"), "not blocked yet") {
		t.Error("nothing says that ads are not blocked")
	}
}

func TestOwnPagesFollowTheLook(t *testing.T) {
	d := testDolphin()
	page := d.page(d.pages + "blank")
	for _, want := range []string{"color-scheme: light dark;", `--font: "Segoe UI", system-ui`, "--small: 12px;", "--big: 13px;", "--page: light-dark(#ffffff, #1c1c1c);"} {
		if !strings.Contains(page, want) {
			t.Errorf("%q is missing in the default look", want)
		}
	}

	d.tide.Look = config.Look{Theme: "dark", Font: "Helvetica Neue", Size: 18, Colors: map[string]config.Shade{
		"bar": {Light: "#111111", Dark: "#222222"}, "page": {Light: "#333333", Dark: "#444444"}, "text": {Light: "#555555", Dark: "#666666"},
		"quiet": {Light: "#777777", Dark: "#888888"}, "error": {Light: "#999999", Dark: "#aaaaaa"},
	}}
	page = d.problemPage(engine.Problem{Kind: "no_site", Address: "https://a.com"})
	for _, want := range []string{"color-scheme: dark;", `--font: "Helvetica Neue", "Segoe UI"`, "--small: 18px;", "--big: 19.5px;",
		"--page: light-dark(#333333, #444444);", "--text: light-dark(#555555, #666666);", "--error: light-dark(#999999, #aaaaaa);"} {
		if !strings.Contains(page, want) {
			t.Errorf("%q is missing in %s", want, page[:900])
		}
	}
	if script := blankPageScript(d.tide.Look); !strings.Contains(script, "color-scheme:dark;background:light-dark(#333333,#444444)") {
		t.Errorf("empty pages get %s", script)
	}
}

func TestProblemPages(t *testing.T) {
	d := testDolphin()
	for kind := range problems {
		page := d.problemPage(engine.Problem{Kind: kind, Address: "https://a.com:8080/<b>", Detail: "why <i>"})
		if !strings.Contains(page, "Try again") || strings.Contains(page, "HOST") || strings.Contains(page, "<i>") {
			t.Errorf("%s: %s", kind, page[strings.Index(page, "<main>"):])
		}
	}
	for _, c := range []struct {
		trouble engine.Problem
		want    string
	}{
		{engine.Problem{Kind: "status", Status: 404, Address: "https://a.com/x"}, "a.com answered with error 404 (Not Found)"},
		{engine.Problem{Kind: "status", Status: 503, Address: "https://a.com/x"}, "The site is not available"},
		{engine.Problem{Kind: "status", Status: 599, Address: "https://a.com/x"}, "error 599 and sent no page"},
		{engine.Problem{Kind: "no_site", Status: 200, Address: "https://a.com/x"}, "There is no site at a.com."},
		{engine.Problem{Kind: "no_answer", Address: "https://a.com/x", NeedsHTTP: true}, "If a.com has no https"},
		{engine.Problem{Kind: "unheard of", Address: "file:///x", Detail: "why"}, "This address could not be shown."},
		{engine.Problem{Kind: "unsafe", Address: "https://a.com", Detail: "expired"}, "expired"},
	} {
		if page := d.problemPage(c.trouble); !strings.Contains(page, c.want) {
			t.Errorf("%+v does not say %q", c.trouble, c.want)
		}
	}
}
