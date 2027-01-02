package browser

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"dolphin/internal/addr"
)

const maxNameLength = 200

type downloadState int

const (
	downloadRunning downloadState = iota
	downloadDone
	downloadStopped
	downloadFailed
)

type download struct {
	id      int
	path    string
	address string
	time    time.Time
	size    int64
	state   downloadState
	problem string
}

type downloadRow struct {
	ID            int
	Name, Status  string
	Retry         string
	Running, Here bool
}

type downloadsPage struct {
	Downloads []downloadRow
	Running   bool
	CanClear  bool
}

func (d *Dolphin) handleDownload(address, name, folder string) (int, string) {
	d.loadDownloads()
	if err := os.MkdirAll(folder, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "dolphin: download error:", err)
	}
	file := d.addDownload(download{path: d.freePath(folder, safeName(name)), address: address, time: time.Now()})
	d.pod.ShowMessage("Downloading "+filepath.Base(file.path), false)
	return file.id, file.path
}

func (d *Dolphin) handleDownloadEnd(id int, size int64, problem string) {
	file := d.download(id)
	if file == nil || file.state != downloadRunning {
		return
	}
	name := filepath.Base(file.path)
	if problem != "" {
		file.state, file.problem = downloadFailed, problem
		removeFile(file.path)
		d.pod.ShowMessage("Could not download "+name+". "+problem, true)
		return
	}
	file.state, file.size = downloadDone, size
	if info, err := os.Stat(file.path); err == nil {
		file.size = info.Size()
	}
	d.keepDownload(*file)
	d.pod.ShowMessage("Saved "+name+" in "+filepath.Base(filepath.Dir(file.path)), false)
}

func (d *Dolphin) addDownload(file download) *download {
	d.lastDownload++
	file.id = d.lastDownload
	d.downloads = append(d.downloads, &file)
	return &file
}

func (d *Dolphin) download(id int) *download {
	i := slices.IndexFunc(d.downloads, func(file *download) bool { return file.id == id })
	if i < 0 {
		return nil
	}
	return d.downloads[i]
}

func (d *Dolphin) loadDownloads() {
	if d.downloadsLoaded {
		return
	}
	d.downloadsLoaded = true
	if !d.tide.SaveHistory {
		return
	}
	for _, fields := range readLines(d.cove.DownloadsFile(), 4) {
		at, err := time.ParseInLocation(logTimeFormat, fields[0], time.Local)
		size, sizeErr := strconv.ParseInt(fields[1], 10, 64)
		if errorOr(err, sizeErr) == nil && filepath.IsAbs(fields[2]) {
			d.addDownload(download{path: fields[2], address: fields[3], time: at, size: size, state: downloadDone})
		}
	}
}

func (d *Dolphin) keepDownload(file download) {
	if !d.tide.SaveHistory {
		return
	}
	address := ""
	if addr.IsWeb(file.address) {
		address = file.address
	}
	err := addLine(d.cove.DownloadsFile(), file.time.Format(logTimeFormat), strconv.FormatInt(file.size, 10), file.path, address)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dolphin: download list error:", err)
	}
}

func (d *Dolphin) stopDownload(file *download) {
	if file.state != downloadRunning {
		return
	}
	file.state = downloadStopped
	d.pod.StopDownload(file.id)
	removeFile(file.path)
}

func (d *Dolphin) stopDownloads() {
	for _, file := range d.downloads {
		d.stopDownload(file)
	}
}

func (d *Dolphin) forgetDownloads() {
	d.downloadsLoaded = true
	d.downloads = slices.DeleteFunc(d.downloads, func(file *download) bool { return file.state != downloadRunning })
	removeFile(d.cove.DownloadsFile())
}

func (d *Dolphin) handleDownloadCommand(query string) {
	action, number, _ := strings.Cut(query, "=")
	if action == "clear" {
		d.forgetDownloads()
		d.pod.Reload()
		return
	}
	id, err := strconv.Atoi(number)
	if err != nil {
		return
	}
	file := d.download(id)
	if file == nil {
		return
	}
	switch action {
	case "stop":
		d.stopDownload(file)
		d.pod.Reload()
	case "open":
		d.pod.OpenFile(file.path)
	case "show":
		d.pod.ShowFile(file.path)
	}
}

func (d *Dolphin) downloadsPage(now time.Time) downloadsPage {
	d.loadDownloads()
	page := downloadsPage{}
	for _, file := range slices.Backward(d.downloads) {
		row := downloadRow{ID: file.id, Name: filepath.Base(file.path), Running: file.state == downloadRunning}
		from := ""
		if host := addr.WithoutPort(addr.HostOf(file.address)); host != "" {
			from = " from " + host
		}
		switch file.state {
		case downloadRunning:
			row.Status = progress(d.pod.DownloadProgress(file.id)) + from
			page.Running = true
		case downloadDone:
			row.Status = sizeText(file.size) + from + ", " + dayName(file.time, now) + " " + file.time.Format(clockFormat)
			_, err := os.Stat(file.path)
			if row.Here = err == nil; !row.Here {
				row.Status += ". Moved or deleted"
			}
		case downloadStopped:
			row.Status = "Stopped"
		case downloadFailed:
			row.Status = file.problem
		}
		if !row.Running && !row.Here && addr.IsWeb(file.address) {
			row.Retry = file.address
		}
		page.CanClear = page.CanClear || !row.Running
		page.Downloads = append(page.Downloads, row)
	}
	return page
}

func progress(received, total int64) string {
	if total <= 0 {
		return sizeText(received)
	}
	return sizeText(received) + " of " + sizeText(total)
}

func sizeText(bytes int64) string {
	if bytes < 1000 {
		return fmt.Sprintf("%d bytes", max(bytes, 0))
	}
	size, units := float64(bytes), []string{"KB", "MB", "GB", "TB"}
	unit := -1
	for size >= 999.5 && unit < len(units)-1 {
		size /= 1000
		unit++
	}
	if size < 9.95 {
		return fmt.Sprintf("%.1f %s", size, units[unit])
	}
	return fmt.Sprintf("%.0f %s", size, units[unit])
}

func safeName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, strings.ToValidUTF8(name, "_"))
	name = strings.TrimRight(strings.TrimLeft(name, ". "), ". ")
	if name == "" {
		return "download"
	}
	if len(name) <= maxNameLength {
		return name
	}
	end := filepath.Ext(name)
	if len(end) > 20 {
		end = ""
	}
	cut := maxNameLength - len(end)
	for !utf8.RuneStart(name[cut]) {
		cut--
	}
	return name[:cut] + end
}

func (d *Dolphin) freePath(folder, name string) string {
	end := filepath.Ext(name)
	start := strings.TrimSuffix(name, end)
	path := filepath.Join(folder, name)
	for n := 2; d.isTaken(path); n++ {
		path = filepath.Join(folder, fmt.Sprintf("%s (%d)%s", start, n, end))
	}
	return path
}

func (d *Dolphin) isTaken(path string) bool {
	if _, err := os.Lstat(path); err == nil {
		return true
	}
	return slices.ContainsFunc(d.downloads, func(file *download) bool {
		return file.state == downloadRunning && file.path == path
	})
}
