package browser

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"dolphin/internal/addr"
	"dolphin/internal/config"
	"dolphin/internal/engine"
)

//go:embed pages/*.html
var pageFiles embed.FS

var pageTemplates = template.Must(template.New("").
	Funcs(template.FuncMap{"look": func() template.CSS { return "" }}).
	ParseFS(pageFiles, "pages/*.html"))

type bookmark struct{ Name, Address, Link string }

type startPage struct {
	Bookmarks           []bookmark
	NoSearch, NoFilters bool
}

type problem struct {
	Title, Text, Detail, Fix string
	InSettings, CanRetry     bool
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
		Fix: "To open it anyway, type dolphin:settings in the address bar, add HOST to \"Sites that may show ads\" and try again when the ad blocker is ready."},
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
	case addr.BlankPath:
		return d.render("start.html", d.startPage())
	case addr.SettingsPath:
		return d.render("settings.html", d.settingsPage())
	case addr.HistoryPath:
		return d.render("history.html", d.historyPage(time.Now()))
	case addr.DownloadsPath:
		return d.render("downloads.html", d.downloadsPage(time.Now()))
	case addr.NoSearchPath:
		return d.render("problem.html", noSearchProblem)
	case addr.BadPath:
		return d.render("problem.html", badAddressProblem)
	}
	return d.render("problem.html", noPageProblem)
}

func (d *Dolphin) startPage() startPage {
	page := startPage{
		NoSearch:  d.tide.DefaultSearch == "",
		NoFilters: d.tide.Adblock && d.blocks.ID == "" && !d.updating,
	}
	for _, name := range slices.Sorted(maps.Keys(d.buoys)) {
		address := d.buoys[name]
		link := ""
		if slices.Contains(addr.OpenPages, address) {
			link = strings.TrimPrefix(address, addr.OwnPrefix)
		} else if addr.IsWeb(address) {
			link = address
		}
		page.Bookmarks = append(page.Bookmarks, bookmark{Name: name, Address: address, Link: link})
	}
	return page
}

func (d *Dolphin) addressOf(name string) string {
	if !addr.IsOwn(name) {
		return name
	}
	path := name[len(addr.OwnPrefix):]
	if !slices.Contains(addr.OwnPaths, path) {
		path = addr.NoPagePath
	}
	return d.pages + path
}

func (d *Dolphin) nameOf(address string) string {
	if !addr.IsOwn(address) && !strings.HasPrefix(address, d.pages) {
		return address
	}
	path, ok := strings.CutPrefix(address, d.pages)
	if !ok || !slices.Contains(addr.OwnPaths, path) {
		path = addr.NoPagePath
	}
	return addr.OwnPrefix + path
}

func (d *Dolphin) problemPage(t engine.Problem) string {
	p, ok := problems[t.Kind]
	if !ok {
		p = problems["other"]
	}
	if t.Kind == "status" {
		p = statusProblem(t.Status)
	}
	if t.Kind == "unsafe" || t.Kind == "other" {
		p.Detail = t.Detail
	}
	if t.NeedsHTTP {
		p.Fix = "If HOST has no https, type dolphin:settings in the address bar and add it to \"Sites that may use http\"."
	}

	host := addr.WithoutPort(addr.HostOf(t.Address))
	if host == "" {
		host = "This address"
	}
	p.Text, p.Fix = strings.ReplaceAll(p.Text, "HOST", host), strings.ReplaceAll(p.Fix, "HOST", host)
	p.CanRetry = true
	return d.render("problem.html", p)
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

func colorScheme(look config.Look) string {
	if look.Theme == "system" {
		return "light dark"
	}
	return look.Theme
}

func lookOf(look config.Look) string {
	font := `"Segoe UI", system-ui, sans-serif`
	if look.Font != "" {
		font = `"` + look.Font + `", ` + font
	}
	scale := float64(look.Size) / config.NormalSize
	css := fmt.Sprintf("color-scheme: %s; --font: %s; --small: %.4gpx; --big: %.4gpx;", colorScheme(look), font, 12*scale, 13*scale)
	for _, part := range config.ColorNames {
		css += fmt.Sprintf(" --%s: light-dark(%s, %s);", part, look.Colors[part].Light, look.Colors[part].Dark)
	}
	return css
}

func lookChange(look config.Look) string {
	css, _ := json.Marshal(lookOf(look))
	return "document.documentElement.style.cssText = " + string(css)
}

func (d *Dolphin) render(name string, data any) string {
	var page strings.Builder
	pages := template.Must(pageTemplates.Clone()).Funcs(template.FuncMap{"look": func() template.CSS { return template.CSS(lookOf(d.tide.Look)) }})
	if err := pages.ExecuteTemplate(&page, name, data); err != nil {
		fmt.Fprintln(os.Stderr, "dolphin: page error:", err)
		return ""
	}
	return page.String()
}
