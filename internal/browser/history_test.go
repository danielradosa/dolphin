package browser

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"dolphin/internal/engine"
)

func openPage(d *Dolphin, tab int, url, title string) {
	d.handleURLChange(tab, url)
	d.handleTitleChange(tab, title)
}

func TestVisitedPagesAreListed(t *testing.T) {
	folder := t.TempDir()
	d, pod := startDolphin(t, folder, "save_history = yes\n")
	openPage(d, 1, "https://a.com/", "First\t<b>page</b>\n")
	openPage(d, 1, "https://a.com/#part", "First page again")
	openPage(d, 1, d.pages+"history", "History")
	openPage(d, 1, "file:///secret", "File")
	openPage(d, 1, "https://b.com/", "")
	openPage(d, 1, "https://c.com/?a=1&b=2", "Third")

	d, _ = startDolphin(t, folder, "save_history = yes\n")
	page := d.page(d.pages + "history")
	for _, want := range []string{"<h2>Today</h2>", "First &lt;b&gt;page&lt;/b&gt;", `href="https://c.com/?a=1&amp;b=2"`, "history?clear"} {
		if !strings.Contains(page, want) {
			t.Errorf("%s is missing in %s", want, page)
		}
	}
	for _, unwanted := range []string{"again", "#part", "file:", "b.com", "secret"} {
		if strings.Contains(page, unwanted) {
			t.Errorf("%s is on the page", unwanted)
		}
	}
	if strings.Index(page, "Third") > strings.Index(page, "First") {
		t.Error("the newest page is not first")
	}

	d.handleCommand("history?clear")
	if page := d.page(d.pages + "history"); !strings.Contains(page, "No pages yet") {
		t.Errorf("history is not empty after clearing it: %s", page)
	}
	if _, err := os.Stat(d.cove.HistoryFile()); !os.IsNotExist(err) || pod.reloads != 0 {
		t.Error("the history file is still there")
	}
}

func TestPagesWithoutATitleAreKeptAtTheEnd(t *testing.T) {
	d, _ := startDolphin(t, t.TempDir(), "save_history = yes\n")
	d.handleURLChange(1, "https://a.com/")
	d.handleQuit("")
	if visits := readVisits(d.cove.HistoryFile()); len(visits) != 1 || visits[0].Name() != "https://a.com/" {
		t.Errorf("visits %v", visits)
	}
}

func TestPagesThatDidNotOpenAreLeftOut(t *testing.T) {
	d, _ := startDolphin(t, t.TempDir(), "save_history = yes\n")
	d.handleProblem(engine.Problem{Address: "https://typo.com/"})
	openPage(d, 1, "https://typo.com/", "Site not found")
	d.handleURLChange(1, "https://a.com/gone")
	d.handleProblem(engine.Problem{Address: "https://a.com/gone"})
	openPage(d, 1, "https://a.com/gone", "Page not found")
	openPage(d, 1, "https://a.com/", "A")
	openPage(d, 1, "https://typo.com/", "Opens now")
	visits := readVisits(d.cove.HistoryFile())
	if len(visits) != 2 || visits[0].Title != "Opens now" || visits[1].Title != "A" {
		t.Errorf("visits %v", visits)
	}
}

func TestHistoryIsOffUntilAskedFor(t *testing.T) {
	folder := t.TempDir()
	d, _ := startDolphin(t, folder, "")
	openPage(d, 1, "https://a.com/", "A")
	d.handleQuit("")
	if _, err := os.Stat(d.cove.HistoryFile()); !os.IsNotExist(err) {
		t.Error("a page was kept")
	}
	if page := d.page(d.pages + "history"); !strings.Contains(page, "does not keep") {
		t.Error("the page does not say that history is off")
	}

	d.handleSetting("name=save_history&value=yes")
	openPage(d, 1, "https://b.com/", "B")
	if visits := readVisits(d.cove.HistoryFile()); len(visits) != 1 {
		t.Errorf("visits after turning it on: %v", visits)
	}
	openPage(d, 1, "https://c.com/", "")
	d.handleSetting("name=save_history&value=no")
	d.handleQuit("")
	if _, err := os.Stat(d.cove.HistoryFile()); !os.IsNotExist(err) {
		t.Error("turning it off leaves the file")
	}
}

func TestHistoryDoesNotGrowForever(t *testing.T) {
	d, _ := startDolphin(t, t.TempDir(), "save_history = yes\n")
	path := d.cove.HistoryFile()
	var text strings.Builder
	last := 0
	for ; text.Len() <= maxHistorySize; last++ {
		fmt.Fprintf(&text, "2026-12-31 10:00:00\thttps://a.com/%d\tPage\n", last)
	}
	if err := os.WriteFile(path, []byte(text.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := trimHistory(path); err != nil {
		t.Fatal(err)
	}
	visits := readVisits(path)
	if info, err := os.Stat(path); err != nil || info.Size() > maxHistorySize/2 || len(visits) < 1000 ||
		visits[0].Address != fmt.Sprintf("https://a.com/%d", last-1) {
		t.Errorf("%d visits left, error %v", len(visits), err)
	}
	if page := d.historyPage(time.Now()); !page.HasMore || len(page.Days[0].Visits) != maxVisitsShown {
		t.Error("the page shows too much")
	}
}

func TestDayNames(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 30, 0, 0, time.Local)
	for want, day := range map[string]time.Time{
		"Today": now, "Yesterday": now.Add(-time.Hour), "Wednesday, 30 December 2026": now.AddDate(0, 0, -2),
	} {
		if got := dayName(day, now); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
