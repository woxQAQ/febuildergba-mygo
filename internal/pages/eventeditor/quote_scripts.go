package eventeditor

import (
	"github.com/egoist/mygo/style"

	"github.com/woxQAQ/febuildergba-mygo/game/event"
)

// OpenQuote selects the committed table role as well as its physical pointer.
// Existing chapter, text and quote drafts remain owned by their original views.
func (page *Page) OpenQuote(source string, record, site int) {
	page.Open(event.QuoteScripts, site)
	for index, entry := range page.rows {
		if entry.Pointer == site && entry.Source == source &&
			entry.Record == record {
			page.selected = index
			page.list.ScrollTo(index, style.Center)
			return
		}
	}
	page.state.SetErr(event.ErrScript)
}
