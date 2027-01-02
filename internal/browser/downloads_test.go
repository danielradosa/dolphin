package browser

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadsAreListed(t *testing.T) {
	folder, files := t.TempDir(), filepath.Join(t.TempDir(), "Downloads")
	d, pod := startDolphin(t, folder, "save_history = yes\n")
	if page := d.page(d.pages + "downloads"); !strings.Contains(page, "No downloads yet") || strings.Contains(page, "<script>") {
		t.Errorf("empty page: %s", page)
	}

	done, path := d.handleDownload("https://a.com/r", "report.pdf", files)
	running, second := d.handleDownload("https://a.com/r", "report.pdf", files)
	if path != filepath.Join(files, "report.pdf") || second != filepath.Join(files, "report (2).pdf") {
		t.Errorf("paths %q and %q", path, second)
	}
	writeFile(t, path, "1234567")
	writeFile(t, second, "123")
	d.handleDownloadEnd(done, 1, "")
	page := d.page(d.pages + "downloads")
	for _, want := range []string{"7 bytes from a.com, Today", "12 MB of 80 MB from a.com", "<script>",
		fmt.Sprintf("downloads?open=%d", done), fmt.Sprintf("downloads?stop=%d", running)} {
		if !strings.Contains(page, want) {
			t.Errorf("%s is missing in %s", want, page)
		}
	}

	d.handleCommand(fmt.Sprintf("downloads?open=%d", done))
	d.handleCommand(fmt.Sprintf("downloads?stop=%d", running))
	d.handleCommand("downloads?open=99")
	d.handleCommand("downloads?open=x")
	if !slices.Equal(pod.opened, []string{path}) || !slices.Equal(pod.stopped, []int{running}) {
		t.Errorf("opened %v, stopped %v", pod.opened, pod.stopped)
	}
	if _, err := os.Stat(second); !os.IsNotExist(err) {
		t.Error("half a file is left behind")
	}
	d.handleDownloadEnd(running, 0, "cancelled")
	if page := d.page(d.pages + "downloads"); !strings.Contains(page, "Stopped") || !strings.Contains(page, "Download again") {
		t.Errorf("page after stopping: %s", page)
	}

	d, _ = startDolphin(t, folder, "save_history = yes\n")
	if page := d.page(d.pages + "downloads"); !strings.Contains(page, "7 bytes") || strings.Contains(page, "report (2)") {
		t.Errorf("page after a restart: %s", page)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if page := d.page(d.pages + "downloads"); !strings.Contains(page, "Moved or deleted") || strings.Contains(page, "?open=") {
		t.Errorf("page without the file: %s", page)
	}
	d.handleCommand("downloads?clear")
	if _, err := os.Stat(d.cove.DownloadsFile()); !os.IsNotExist(err) || len(d.downloads) != 0 {
		t.Error("the list is still there after clearing it")
	}
}

func TestDownloadsAreForgottenWithoutHistory(t *testing.T) {
	folder, files := t.TempDir(), t.TempDir()
	d, _ := startDolphin(t, folder, "")
	id, path := d.handleDownload("https://a.com/r", "a.zip", files)
	writeFile(t, path, "1")
	d.handleDownloadEnd(id, 1, "")
	if !strings.Contains(d.page(d.pages+"downloads"), "a.zip") {
		t.Error("the file is not listed while Dolphin runs")
	}
	d.handleQuit("")
	if _, err := os.Stat(d.cove.DownloadsFile()); !os.IsNotExist(err) {
		t.Error("the list was kept")
	}
	if _, err := os.Stat(path); err != nil {
		t.Error("the downloaded file is gone")
	}
}

func TestBrokenAndUnfinishedDownloads(t *testing.T) {
	d, pod := startDolphin(t, t.TempDir(), "")
	files := t.TempDir()
	failed, path := d.handleDownload("https://a.com/r", "a.zip", files)
	writeFile(t, path, "1")
	d.handleDownloadEnd(failed, 0, "The disk is full.")
	if _, err := os.Stat(path); !os.IsNotExist(err) || pod.messages[len(pod.messages)-1] != "Could not download a.zip. The disk is full." {
		t.Errorf("messages %q", pod.messages)
	}
	running, path := d.handleDownload("data:text/plain,x", "b.zip", files)
	writeFile(t, path, "1")
	d.handleQuit("")
	if _, err := os.Stat(path); !os.IsNotExist(err) || !slices.Equal(pod.stopped, []int{running}) {
		t.Error("quitting leaves half a file")
	}
}

func TestRefreshingDownloadsKeepsTheTitle(t *testing.T) {
	d, _ := startDolphin(t, t.TempDir(), "")
	openPage(d, 1, d.pages+"downloads", "Downloads")
	d.handleTitleChange(1, "")
	if d.tabs[0].title != "Downloads" {
		t.Error("the title goes away while the page refreshes")
	}
	d.handleURLChange(1, "https://a.com/")
	if d.tabs[0].title != "" {
		t.Error("the next page keeps the title")
	}
}

func TestFileNamesAreSafe(t *testing.T) {
	for name, want := range map[string]string{
		"report.pdf":         "report.pdf",
		"../../.ssh/config":  "_.._.ssh_config",
		`..\evil.exe`:        "_evil.exe",
		".bashrc":            "bashrc",
		"photo\u202egpj.exe": "photo_gpj.exe",
		"a\x00b\n.txt":       "a_b_.txt",
		"čaj a káva.txt":     "čaj a káva.txt",
		"dots. . ":           "dots",
		"":                   "download",
		"...":                "download",
		"a\xffb":             "a_b",
	} {
		if got := safeName(name); got != want {
			t.Errorf("%q became %q, want %q", name, got, want)
		}
	}
	if long := safeName(strings.Repeat("č", 300) + ".pdf"); len(long) > maxNameLength || !strings.HasSuffix(long, "č.pdf") || !utf8.ValidString(long) {
		t.Errorf("long name %q", long)
	}
}

func TestSizes(t *testing.T) {
	for size, want := range map[int64]string{
		-1: "0 bytes", 999: "999 bytes", 1000: "1.0 KB", 12_345: "12 KB", 999_999: "1.0 MB", 9_960_000: "10 MB", 3_400_000_000: "3.4 GB",
	} {
		if got := sizeText(size); got != want {
			t.Errorf("%d became %q, want %q", size, got, want)
		}
	}
}
