package browser

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode"

	"dolphin/internal/addr"
	"dolphin/internal/engine"
)

const (
	maxSuggestions  = 6
	maxTitleLength  = 60
	countedVisits   = 20
	pointsForStart  = 400
	pointsForWord   = 100
	pointsForSaved  = 150
	pointsForHome   = 50
	pointsPerVisit  = 10
	pointsPerRecent = 20
)

type place struct {
	title, address string
	short          string
	text           string
	name           string
	isSaved, isOwn bool
	visits         int
	last           time.Time
}

func (d *Dolphin) handleTyping(text string) {
	d.pod.ShowSuggestions(d.suggest(text, time.Now()))
}

func (d *Dolphin) suggest(text string, now time.Time) []engine.Suggestion {
	typed := strings.ToLower(strings.TrimSpace(text))
	words := strings.Fields(typed)
	if !d.tide.Suggestions || len(words) == 0 || strings.ContainsAny(typed[:1], ":/") {
		return nil
	}
	if _, isSearch := d.tide.Searches[words[0]]; isSearch && strings.Contains(strings.TrimLeft(text, " "), " ") {
		return nil
	}
	if d.places == nil {
		d.places = d.knownPlaces()
	}

	type match struct {
		place  *place
		points int
	}
	var matches []match
	for i := range d.places {
		if points := d.places[i].pointsFor(typed, words, now); points > 0 {
			matches = append(matches, match{&d.places[i], points})
		}
	}
	slices.SortStableFunc(matches, func(a, b match) int {
		return cmp.Or(cmp.Compare(b.points, a.points), b.place.last.Compare(a.place.last), cmp.Compare(len(a.place.short), len(b.place.short)))
	})

	var suggestions []engine.Suggestion
	for _, m := range matches[:min(len(matches), maxSuggestions)] {
		suggestions = append(suggestions, engine.Suggestion{Title: shortTitle(m.place.title), Address: m.place.address})
	}
	return suggestions
}

func (d *Dolphin) knownPlaces() []place {
	places := []place{
		{title: "Settings", address: addr.SettingsName, isOwn: true},
		{title: "History", address: addr.HistoryName, isOwn: true},
		{title: "Downloads", address: addr.DownloadsName, isOwn: true},
	}
	seen := map[string]int{}
	add := func(p place) {
		short := shortAddress(p.address)
		i, known := seen[short]
		if !known {
			seen[short] = len(places)
			places = append(places, p)
			return
		}
		old := &places[i]
		old.visits += p.visits
		if old.title == "" {
			old.title = p.title
		}
	}
	if d.tide.SaveHistory {
		d.saveVisits()
		for _, v := range readVisits(d.cove.HistoryFile()) {
			add(place{title: v.Title, address: v.Address, visits: 1, last: v.Time})
		}
	}
	for name, address := range d.buoys {
		add(place{address: address})
		saved := &places[seen[shortAddress(address)]]
		saved.isSaved, saved.name, saved.address = true, name, address
		if saved.title == "" {
			saved.title = name
		}
	}
	for i := range places {
		p := &places[i]
		p.short = shortAddress(p.address)
		p.text = strings.ToLower(p.short + " " + p.title + " " + p.name)
	}
	return places
}

func (p *place) pointsFor(typed string, words []string, now time.Time) int {
	points := 1
	for _, word := range words {
		word = withoutScheme(word)
		i := strings.Index(p.text, word)
		if i < 0 {
			return 0
		}
		if startsWord(p.text, word) {
			points += pointsForWord
		} else if p.isOwn {
			return 0
		}
	}
	if p.isOwn {
		return points
	}
	if strings.HasPrefix(p.short, withoutScheme(typed)) || p.name == typed {
		points += pointsForStart
	}
	if p.isSaved {
		points += pointsForSaved
	}
	if !strings.Contains(p.short, "/") {
		points += pointsForHome
	}
	points += min(p.visits, countedVisits) * pointsPerVisit
	for _, days := range []int{1, 7, 30} {
		if now.Sub(p.last) < time.Duration(days)*24*time.Hour {
			points += pointsPerRecent
		}
	}
	return points
}

func startsWord(text, word string) bool {
	for from := 0; ; {
		i := strings.Index(text[from:], word)
		if i < 0 {
			return false
		}
		if at := from + i; at == 0 || !isLetter(text[:at]) {
			return true
		}
		from += i + 1
	}
}

func isLetter(before string) bool {
	runes := []rune(before[max(0, len(before)-4):])
	last := runes[len(runes)-1]
	return unicode.IsLetter(last) || unicode.IsDigit(last)
}

func withoutScheme(address string) string {
	address = strings.TrimPrefix(strings.TrimPrefix(address, "https://"), "http://")
	return strings.TrimPrefix(address, "www.")
}

func shortAddress(address string) string {
	return strings.TrimSuffix(withoutScheme(strings.ToLower(addr.WithoutFragment(address))), "/")
}

func shortTitle(title string) string {
	title = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, oneLine(title))
	if runes := []rune(title); len(runes) > maxTitleLength {
		return strings.TrimSpace(string(runes[:maxTitleLength-1])) + "…"
	}
	return title
}
