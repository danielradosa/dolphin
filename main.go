package main

import (
	"fmt"
	"os"
	"runtime"
)

func init() {
	runtime.LockOSThread()
}

func main() {
	startURL := ""
	if len(os.Args) > 1 {
		startURL = os.Args[1]
	}

	app, err := NewDolphin(startURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dolphin:", err)
		os.Exit(1)
	}

	app.Run()
}
