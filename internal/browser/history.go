package browser

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"dolphin/internal/addr"
	"dolphin/internal/engine"
)

const (
	logTimeFormat   = "2006-01-02 15:04:05"
	maxHistorySize  = 1 << 20
	maxVisitsShown  = 1000
	passingThrough  = 5 * time.Second
	clockFormat     = "15:04"
	dayFormat       = "Monday, 2 January 2006"
	clearHistory    = "clear"
	historyFilePerm = 0o600
)

type visit struct {
	Time           time.Time
	Address, Title string
}

type historyDay struct {
	Name   string
	Visits []visit
}

type historyPage struct {
	Off, HasMore bool
	Days         []historyDay
	File         string
}

func (v visit) Name() string {
	if v.Title == "" {
		return v.Address
	}
	return v.Title
}

func (v visit) Clock() string { return v.Time.Format(clockFormat) }

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func addLine(path string, fields ...string) error {
	for i, field := range fields {
		fields[i] = oneLine(field)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, historyFilePerm)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f, strings.Join(fields, "\t"))
	return errorOr(err, f.Close())
}

func errorOr(first, second error) error {
	if first != nil {
		return first
	}
	return second
}

func readLines(path string, count int) [][]string {
	text, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Fprintln(os.Stderr, "dolphin:", err)
		}
		return nil
	}
	var lines [][]string
	for line := range strings.Lines(string(text)) {
		if fields := strings.Split(strings.TrimRight(line, "\r\n"), "\t"); len(fields) == count {
			lines = append(lines, fields)
		}
	}
	return lines
}

func readVisits(path string) []visit {
	var visits []visit
	for _, fields := range readLines(path, 3) {
		at, err := time.ParseInLocation(logTimeFormat, fields[0], time.Local)
		if err == nil && addr.IsWeb(fields[1]) {
			visits = append(visits, visit{Time: at, Address: fields[1], Title: fields[2]})
		}
	}
	slices.Reverse(visits)
	return visits
}

func trimHistory(path string) error {
	info, err := os.Stat(path)
	if err != nil || info.Size() <= maxHistorySize {
		return nil
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	_, newest, _ := strings.Cut(string(text[len(text)-maxHistorySize/2:]), "\n")
	if err := os.WriteFile(path+".tmp", []byte(newest), historyFilePerm); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func (d *Dolphin) handleProblem(problem engine.Problem) string {
	d.failedAddress = addr.WithoutFragment(problem.Address)
	for _, tab := range d.tabs {
		if tab.visit != nil && addr.WithoutFragment(tab.visit.Address) == d.failedAddress {
			tab.visit = nil
		}
	}
	return d.problemPage(problem)
}

func (d *Dolphin) startVisit(tab *Tab, address string) {
	if addr.WithoutFragment(address) == addr.WithoutFragment(tab.url) {
		return
	}
	if old := tab.visit; old != nil && old.Title == "" && time.Since(old.Time) < passingThrough {
		tab.visit = nil
	}
	d.saveVisit(tab)
	failed := addr.WithoutFragment(address) == d.failedAddress
	if failed {
		d.failedAddress = ""
	}
	if d.tide.SaveHistory && addr.IsWeb(address) && !failed {
		tab.visit = &visit{Time: time.Now(), Address: address}
	}
}

func (d *Dolphin) nameVisit(tab *Tab, title string) {
	if tab.visit != nil && title != "" {
		tab.visit.Title = title
		d.saveVisit(tab)
	}
}

func (d *Dolphin) saveVisit(tab *Tab) {
	v := tab.visit
	if v == nil {
		return
	}
	tab.visit, d.places = nil, nil
	if err := addLine(d.cove.HistoryFile(), v.Time.Format(logTimeFormat), v.Address, v.Title); err != nil {
		fmt.Fprintln(os.Stderr, "dolphin: history error:", err)
	}
}

func (d *Dolphin) saveVisits() {
	for _, tab := range d.tabs {
		d.saveVisit(tab)
	}
}

func (d *Dolphin) forgetVisits() {
	for _, tab := range d.tabs {
		tab.visit = nil
	}
	d.places = nil
	removeFile(d.cove.HistoryFile())
}

func removeFile(path string) {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		fmt.Fprintln(os.Stderr, "dolphin:", err)
	}
}

func (d *Dolphin) historyPage(now time.Time) historyPage {
	page := historyPage{Off: !d.tide.SaveHistory, File: d.cove.HistoryFile()}
	if page.Off {
		return page
	}
	d.saveVisits()
	visits := readVisits(d.cove.HistoryFile())
	if page.HasMore = len(visits) > maxVisitsShown; page.HasMore {
		visits = visits[:maxVisitsShown]
	}
	for _, v := range visits {
		name := dayName(v.Time, now)
		if last := len(page.Days) - 1; last < 0 || page.Days[last].Name != name {
			page.Days = append(page.Days, historyDay{Name: name})
		}
		day := &page.Days[len(page.Days)-1]
		day.Visits = append(day.Visits, v)
	}
	return page
}

func dayName(day, now time.Time) string {
	switch day.Format(time.DateOnly) {
	case now.Format(time.DateOnly):
		return "Today"
	case now.AddDate(0, 0, -1).Format(time.DateOnly):
		return "Yesterday"
	}
	return day.Format(dayFormat)
}
