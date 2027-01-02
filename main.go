package main

import (
	"fmt"
	"os"
	"runtime"

	"dolphin/internal/blocker"
	"dolphin/internal/browser"
	"dolphin/internal/config"
)

func init() {
	runtime.LockOSThread()
}

func main() {
	address := ""
	if len(os.Args) > 1 {
		address = os.Args[1]
	}
	if err := run(address); err != nil {
		fmt.Fprintln(os.Stderr, "dolphin:", err)
		os.Exit(1)
	}
}

func run(address string) error {
	if address == "--update-filters" {
		cove, tide, err := config.Open()
		if err != nil {
			return err
		}
		return blocker.Update(cove.FiltersDir(), tide)
	}
	app, err := browser.New(address)
	if err != nil {
		return err
	}
	app.Run()
	return nil
}
