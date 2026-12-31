package main

type Pod interface {
	NewTab() int
	SwitchTab(tab int)
	CloseTab(tab int)
	UpdateTabs(titles []string, active int)
	LoadURL(url string)
	Back()
	Forward()
	Reload()
	Find(text string)
	FocusURLBar(start string)
	SetURLBar(text string)
	SetTitle(title string)
	Run()
}

type PodOptions struct {
	DataDir				string
	SaveHistory		bool
	Cookies				string
	FiltersDir		string
	BlockedDomains	[]string
	RequiresHTTPS	func(url string) bool
	ShouldBlock		func(url string) bool
	KeyScript			func(send string) string
}

type Whistles struct {
	OnReady					func()
	OnSubmitURL			func(input string)
	OnURLChange			func(tab int, url string)
	OnTitleChange		func(tab int, title string)
	OnTabOpened			func(tab int, inBackground bool)
	OnTabPicked			func(index int)
	OnTabClosed			func(tab int)
	OnAction				func(name string)
}
