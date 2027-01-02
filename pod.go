package main

type TabLabel struct {
	id    int
	title string
}

type Pod interface {
	NewTab() int
	SwitchTab(tab int)
	CloseTab(tab int)
	UpdateTabs(labels []TabLabel, active int)
	LoadURL(url string)
	Back()
	Forward()
	Reload()
	Find(text string)
	FocusURLBar(start string)
	Later(f func())
	SetBlockList(list BlockList, done func(ok bool))
	DownloadProgress(id int) (received, total int64)
	StopDownload(id int)
	OpenFile(path string)
	ShowFile(path string)
	SetURLBar(text string)
	SetStatus(mode, side string, zoom int)
	SetZoom(tab, percent int)
	ShowMessage(text string, isError bool)
	SetTitle(title string)
	Run()
}

type PodOptions struct {
	DataDir       string
	WindowState   string
	SaveHistory   bool
	Cookies       string
	FiltersDir    string
	BlockList     BlockList
	RequiresHTTPS func(url string) bool
	ShouldBlock   func(url, pageURL string) bool
	KeyScript     func(send string) string
	PageScript    string
	Pages         string // secret start of the addresses of dolphin's own pages
	Page          func(url string) string
}

func (o PodOptions) isBlank(url string) bool {
	return isBlank(url) || url == o.Pages+blankPath
}

type Whistles struct {
	OnReady         func()
	OnSubmitURL     func(input string)
	OnOpenURL       func(address string)
	OnURLChange     func(tab int, url string)
	OnTitleChange   func(tab int, title string)
	OnTabOpened     func(tab int, inBackground bool)
	OnTabPicked     func(tab int)
	OnTabClosed     func(tab int)
	OnModeChange    func(tab int, mode string)
	OnLoadingChange func(tab int, loading bool)
	OnZoomChange    func(tab, percent int)
	OnAction        func(name string)
	OnCommand       func(command string)
	OnProblem       func(address string)
	OnDownload      func(address, name, folder string) (id int, path string)
	OnDownloadEnd   func(id int, size int64, problem string)
	OnQuit          func(windowState string)
}
