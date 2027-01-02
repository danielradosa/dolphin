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
		skimmer, blocks := blocker.NewSkimmer(d.cove.FiltersDir(), tide), blocker.NewBlockList(d.cove.FiltersDir(), tide)
		if engine.ChecksRequests {
			skimmer.Blocked()
		}
		d.pod.Later(func() { d.useFilters(skimmer, blocks, err) })
	}()
}

func (d *Dolphin) useFilters(skimmer *blocker.Skimmer, blocks blocker.BlockList, problem error) {
	if problem != nil {
		fmt.Fprintln(os.Stderr, "dolphin:", problem)
	}
	d.skimmer = skimmer
	d.pod.SetBlockList(blocks, func(ok bool) {
		d.updating = false
		if ok {
			d.blocks = blocks.ID
		}
		switch {
		case problem != nil:
			d.pod.ShowMessage(problem.Error(), true)
		case !ok:
			d.pod.ShowMessage("The ad blocker could not use the new list", true)
		default:
			d.pod.ShowMessage("The block list is up to date. Reload to use it on this page", false)
		}
	})
}
