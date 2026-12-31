package main

type Pod interface {
	LoadURL(url string)
	Back()
	Forward()
	Reload()
	SetURLBar(text string)
	SetTitle(title string)
	Run()
}

type PodOptions struct {
	DataDir				string
	SaveHistory		bool
	Cookies				string
}

type Whistles struct {
	OnReady					func()
	OnSubmitURL			func(input string)
	OnURLChange			func(url string)
	OnTitleChange		func(title string)
}
