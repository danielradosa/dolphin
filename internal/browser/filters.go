package browser

import (
	"fmt"
	"os"

	"dolphin/internal/blocker"
	"dolphin/internal/engine"
)

func (d *Dolphin) updateFilters() {
	d.showURL()
	if !d.tide.Adblock {
		d.pod.ShowMessage("The ad blocker is off in your config", true)
		return
	}
	if d.updating {
		return
	}
	d.updating = true
	d.pod.ShowMessage("Downloading the block list", false)

	tide := d.tide
	go func() {
		err := blocker.Update(d.cove.FiltersDir(), tide)
		d.pod.Later(func() {
			d.updating = false
			if err != nil {
				fmt.Fprintln(os.Stderr, "dolphin:", err)
				d.pod.ShowMessage(err.Error(), true)
			} else {
				d.pod.ShowMessage("The block list is up to date", false)
			}
			d.useNewFilters()
		})
	}()
}

func (d *Dolphin) followFilters() {
	if blocker.WantsDownload(d.cove.FiltersDir(), d.tide) {
		d.updateFilters()
	} else {
		d.useNewFilters()
	}
}

func (d *Dolphin) useNewFilters() {
	blocks := blocker.NewBlockList(d.cove.FiltersDir(), d.tide)
	if d.updating || blocks.ID == d.blocks.ID {
		return
	}
	d.updating = true
	d.skimmer = blocker.NewSkimmer(d.cove.FiltersDir(), d.tide)
	if engine.ChecksRequests {
		go d.skimmer.Blocked()
	}
	d.pod.SetBlockList(blocks, func(ok bool) {
		d.updating = false
		if !ok {
			d.pod.ShowMessage("The ad blocker could not use the new list", true)
			return
		}
		d.blocks = blocks
		if blocks.ID == "" {
			d.pod.ShowMessage("Ads are no longer blocked. Reload to see them on this page", false)
		} else {
			d.pod.ShowMessage("The ad blocker is ready. Reload to use it on this page", false)
		}
		d.useNewFilters()
	})
}
