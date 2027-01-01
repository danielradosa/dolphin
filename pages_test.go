package main

import (
	"strings"
	"testing"
)

func testDolphin() *Dolphin {
	tide := DefaultTide()
	return &Dolphin{pages: pagePrefix + "secret/", tide: tide, blocks: "some", buoys: map[string]string{}}
}

func TestAddressesAreLocated(t *testing.T) {
	tide := DefaultTide()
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

	d.blocks = ""
	if !strings.Contains(d.page(d.pages+"blank"), "not blocked yet") {
		t.Error("nothing says that ads are not blocked")
	}
}

func TestProblemPages(t *testing.T) {
	for kind := range problems {
		page := problemPage(trouble{kind: kind, address: "https://a.com:8080/<b>", detail: "why <i>"})
		if !strings.Contains(page, "Try again") || strings.Contains(page, "HOST") || strings.Contains(page, "<i>") {
			t.Errorf("%s: %s", kind, page[strings.Index(page, "<main>"):])
		}
	}
	for _, c := range []struct {
		trouble trouble
		want    string
	}{
		{trouble{kind: "status", status: 404, address: "https://a.com/x"}, "a.com answered with error 404 (Not Found)"},
		{trouble{kind: "status", status: 503, address: "https://a.com/x"}, "The site is not available"},
		{trouble{kind: "status", status: 599, address: "https://a.com/x"}, "error 599 and sent no page"},
		{trouble{kind: "no_site", status: 200, address: "https://a.com/x"}, "There is no site at a.com."},
		{trouble{kind: "no_answer", address: "https://a.com/x", needsHTTP: true}, "If a.com has no https"},
		{trouble{kind: "unheard of", address: "file:///x", detail: "why"}, "This address could not be shown."},
		{trouble{kind: "unsafe", address: "https://a.com", detail: "expired"}, "expired"},
	} {
		if page := problemPage(c.trouble); !strings.Contains(page, c.want) {
			t.Errorf("%+v does not say %q", c.trouble, c.want)
		}
	}
}
