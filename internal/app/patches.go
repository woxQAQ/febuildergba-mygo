package app

import (
	"github.com/egoist/mygo"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages"
)

// loadPatches scans the session version's bundled catalog and evaluates every
// definition against a document snapshot off the UI thread; the document stays
// editable while loading, and the page discards stale results itself.
func (m *application) loadPatches(
	win *mygo.Window,
	a *pages.Workspace,
	done func(patch.Catalog, []patch.Evaluation, map[patch.DetectionKey][]int, error),
) {
	if a.Editor.Session == nil || done == nil {
		return
	}
	data := a.Editor.Session.Document.Snapshot().Data
	version := a.Editor.Session.Version()
	go func() {
		catalog, err := patch.Scan(patch.Bundled(), version)
		var evals []patch.Evaluation
		var index map[patch.DetectionKey][]int
		if err == nil {
			evals = make([]patch.Evaluation, len(catalog.Definitions))
			for i, definition := range catalog.Definitions {
				evals[i] = catalog.Evaluate(data, definition)
			}
			index = catalog.DetectionIndex(data)
		}
		win.Update(func() {
			done(catalog, evals, index, err)
			a.Refresh()
		})
	}()
}
