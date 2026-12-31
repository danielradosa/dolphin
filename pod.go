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

type Whistles struct {
	OnReady					func()
	OnSubmitURL			func(input string)
	OnURLChange			func(url string)
	OnTitleChange		func(title string)
}
