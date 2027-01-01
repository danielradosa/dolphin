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
	SetBlockedDomains(domains []string, done func(ok bool))
	SetURLBar(text string)
	SetStatus(mode, side string)
	ShowMessage(text string, isError bool)
	SetTitle(title string)
	Run()
}

type PodOptions struct {
	DataDir        string
	WindowState    string
	SaveHistory    bool
	Cookies        string
	FiltersDir     string
	BlockedDomains []string
	RequiresHTTPS  func(url string) bool
	AllowAds       []string
	ShouldBlock    func(url, pageURL string) bool
	KeyScript      func(send string) string
	PageScript     string
	Pages          string // secret start of the addresses of dolphin's own pages
	Page           func(url string) string
}

func (o PodOptions) isBlank(url string) bool {
	return isBlank(url) || url == o.Pages+blankPath
}

type Whistles struct {
	OnReady         func()
	OnSubmitURL     func(input string)
	OnURLChange     func(tab int, url string)
	OnTitleChange   func(tab int, title string)
	OnTabOpened     func(tab int, inBackground bool)
	OnTabPicked     func(tab int)
	OnTabClosed     func(tab int)
	OnModeChange    func(tab int, mode string)
	OnLoadingChange func(tab int, loading bool)
	OnAction        func(name string)
	OnSetting       func(query string)
	OnWindowState   func(state string)
}
