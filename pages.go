package main

import (
	"embed"
	"fmt"
	"html/template"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

const (
	blankPage = "about:blank"

	ownPrefix     = "dolphin:"
	blankPath     = "blank"
	settingsPath  = "settings"
	historyPath   = "history"
	downloadsPath = "downloads"
	noSearchPath  = "no-search"
	noPagePath    = "no-page"
	badPath       = "bad-address"
	settingPath   = "set"

	blankName     = ownPrefix + blankPath
	settingsName  = ownPrefix + settingsPath
	historyName   = ownPrefix + historyPath
	downloadsName = ownPrefix + downloadsPath
)

var (
	ownPaths  = []string{blankPath, settingsPath, historyPath, downloadsPath, noSearchPath, noPagePath, badPath}
	openPages = []string{blankName, settingsName, historyName, downloadsName}
)

//go:embed look.html start.html settings.html history.html downloads.html problem.html
var pageFiles embed.FS

var pageTemplates = template.Must(template.ParseFS(pageFiles, "*.html"))

type bookmark struct{ Name, Address, Link string }

type startPage struct {
	Bookmarks           []bookmark
	NoSearch, NoFilters bool
}

type problem struct {
	Title, Text, Detail, Fix string
	InSettings, CanRetry     bool
}

type trouble struct {
	kind      string
	address   string
	detail    string
	status    int
	needsHTTP bool
}

var noSearchProblem = problem{
	Title:      "No search engine set",
	Text:       "Dolphin only searches with an engine you picked, and there is none yet.",
	Fix:        "Fill in \"Search with\" in the settings, for example with https://duckduckgo.com/?q=",
	InSettings: true,
}

var noPageProblem = problem{
	Title:      "Dolphin has no such page",
	Text:       "Its own pages are dolphin:blank, dolphin:settings, dolphin:history and dolphin:downloads.",
	InSettings: true,
}

var badAddressProblem = problem{
	Title: "Not a valid address",
	Text:  "Dolphin cannot read this address. Check it for a typo.",
}

var problems = map[string]problem{
	"offline":   {Title: "You are offline", Text: "This computer has no internet connection. Connect it, then try again."},
	"no_site":   {Title: "Site not found", Text: "There is no site at HOST. Check the address for a typo."},
	"no_answer": {Title: "The site does not answer", Text: "HOST did not accept the connection. It may be down, so try again later."},
	"timeout":   {Title: "The site took too long", Text: "HOST did not answer in time. It may be busy, so try again later."},
	"lost":      {Title: "The connection was lost", Text: "HOST stopped answering while the page was loading."},
	"redirects": {Title: "The site goes in circles", Text: "HOST keeps sending you from one address to another, so the page never opens."},
	"unsafe":    {Title: "The connection is not safe", Text: "HOST could not prove that it is the real site, so Dolphin did not open it."},
	"http_only": {Title: "This site has no https", Text: "HOST only answered over http, where others on the network can read along, so Dolphin did not open it."},
	"blocked": {Title: "Blocked by the ad blocker", Text: "HOST is on your block list.",
		Fix: "To open it anyway, type dolphin:settings in the address bar, add HOST to \"Sites that may show ads\" and restart Dolphin."},
	"no_file": {Title: "File not found", Text: "There is no file at this address. It may have been moved or deleted."},
	"crashed": {Title: "This page crashed", Text: "The web engine stopped while showing it."},
	"other":   {Title: "This page did not open", Text: "HOST could not be shown."},
}

func (d *Dolphin) page(address string) string {
	path, ok := strings.CutPrefix(address, d.pages)
	if !ok {
		return ""
	}
	switch path {
	case blankPath:
		return render("start.html", d.startPage())
	case settingsPath:
		return render("settings.html", d.settingsPage())
	case historyPath:
		return render("history.html", d.historyPage(time.Now()))
	case downloadsPath:
		return render("downloads.html", d.downloadsPage(time.Now()))
	case noSearchPath:
		return render("problem.html", noSearchProblem)
	case badPath:
		return render("problem.html", badAddressProblem)
	}
	return render("problem.html", noPageProblem)
}

func (d *Dolphin) startPage() startPage {
	page := startPage{
		NoSearch:  d.tide.DefaultSearch == "",
		NoFilters: d.tide.Adblock && d.blocks == "" && !d.updating,
	}
	for _, name := range slices.Sorted(maps.Keys(d.buoys)) {
		address := d.buoys[name]
		link := ""
		if slices.Contains(openPages, address) {
			link = strings.TrimPrefix(address, ownPrefix)
		} else if isWeb(address) {
			link = address
		}
		page.Bookmarks = append(page.Bookmarks, bookmark{Name: name, Address: address, Link: link})
	}
	return page
}

func (d *Dolphin) addressOf(name string) string {
	if !isOwn(name) {
		return name
	}
	path := name[len(ownPrefix):]
	if !slices.Contains(ownPaths, path) {
		path = noPagePath
	}
	return d.pages + path
}

func (d *Dolphin) nameOf(address string) string {
	if !isOwn(address) && !strings.HasPrefix(address, d.pages) {
		return address
	}
	path, ok := strings.CutPrefix(address, d.pages)
	if !ok || !slices.Contains(ownPaths, path) {
		path = noPagePath
	}
	return ownPrefix + path
}

func commandIn(address, pages string) (string, bool) {
	command, ok := strings.CutPrefix(address, pages)
	return command, ok && strings.Contains(command, "?")
}

func isOwn(address string) bool {
	return strings.HasPrefix(strings.ToLower(address), ownPrefix)
}

func problemPage(t trouble) string {
	p, ok := problems[t.kind]
	if !ok {
		p = problems["other"]
	}
	if t.kind == "status" {
		p = statusProblem(t.status)
	}
	if t.kind == "unsafe" || t.kind == "other" {
		p.Detail = t.detail
	}
	if t.needsHTTP {
		p.Fix = "If HOST has no https, type dolphin:settings in the address bar and add it to \"Sites that may use http\"."
	}

	host := withoutPort(hostOf(t.address))
	if host == "" {
		host = "This address"
	}
	p.Text, p.Fix = strings.ReplaceAll(p.Text, "HOST", host), strings.ReplaceAll(p.Fix, "HOST", host)
	p.CanRetry = true
	return render("problem.html", p)
}

func statusProblem(status int) problem {
	p := problem{Title: "The site refused this page"}
	advice := "."
	switch {
	case status == http.StatusUnauthorized:
		p.Title = "You need to sign in"
	case status == http.StatusForbidden:
		p.Title = "You may not see this page"
	case status == http.StatusNotFound:
		p.Title, advice = "Page not found", ". Check the address for a typo."
	case status == http.StatusGone:
		p.Title = "This page was removed"
	case status == http.StatusTooManyRequests:
		p.Title, advice = "Too many requests", ". Wait a moment, then try again."
	case status == http.StatusBadGateway, status == http.StatusServiceUnavailable, status == http.StatusGatewayTimeout:
		p.Title, advice = "The site is not available", ". Try again later."
	case status >= http.StatusInternalServerError:
		p.Title, advice = "The site has a problem", ". Try again later."
	}
	code := fmt.Sprintf("error %d", status)
	if meaning := http.StatusText(status); meaning != "" {
		code += " (" + meaning + ")"
	}
	p.Text = "HOST answered with " + code + " and sent no page" + advice
	return p
}

func render(name string, data any) string {
	var page strings.Builder
	if err := pageTemplates.ExecuteTemplate(&page, name, data); err != nil {
		fmt.Fprintln(os.Stderr, "dolphin: page error:", err)
		return ""
	}
	return page.String()
}
