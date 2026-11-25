package app

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages"
)

// The catalog directory is a user preference; legacy installations keep it at
// config/patch2 with one subdirectory per game version.
func (m *application) choosePatchDirectory(
	win *mygo.Window,
	a *pages.Workspace,
) {
	if a.Editor.Busy {
		return
	}
	a.Editor.SetBusy(true)
	go func() {
		paths, err := mygo.Dialog.Open(
			mygo.OpenDialogOptions{
				Parent:    win,
				Title:     locales.PatchesChooseDirectory(),
				Directory: true,
			},
		)
		if err == nil && len(paths) > 0 {
			err = m.settings.SetPatchDirectory(paths[0])
			err = fault.Wrap(
				err,
				"app.choose_patch_directory",
				fault.Context{Path: paths[0]},
			)
		}
		win.Update(func() {
			a.Editor.SetBusy(false)
			a.Editor.Report("app.choose_patch_directory", err)
			a.Editor.SetErr(err)
			for window := range m.windows {
				window.Invalidate()
			}
		})
	}()
}

// patchCatalogDir resolves the user-selected directory: a game-version
// subdirectory wins; a directory already holding definitions works as-is.
func patchCatalogDir(root, version string) string {
	sub := filepath.Join(root, version)
	if info, err := os.Stat(sub); err == nil && info.IsDir() {
		return sub
	}
	entries, err := os.ReadDir(root)
	if err == nil {
		for _, entry := range entries {
			if !entry.IsDir() && filepath.Ext(entry.Name()) == ".txt" {
				return root
			}
		}
	}
	return sub
}

// loadPatches scans the version's catalog and evaluates every definition
// against a document snapshot off the UI thread; the document stays editable
// while loading, and the page discards stale results itself.
func (m *application) loadPatches(
	win *mygo.Window,
	a *pages.Workspace,
	done func(patch.Catalog, []patch.Evaluation, error),
) {
	if a.Editor.Session == nil || done == nil {
		return
	}
	data := a.Editor.Session.Document.Snapshot().Data
	version := a.Editor.Session.Version()
	dir := m.settings.PatchDirectory()
	go func() {
		var catalog patch.Catalog
		var evals []patch.Evaluation
		var err error
		if dir == "" {
			err = fault.New(
				patch.ErrCatalog,
				"app.load_patches",
				fault.Context{},
				nil,
			)
		} else {
			catalog, err = patch.Scan(patchCatalogDir(dir, version))
			if err == nil {
				evals = make([]patch.Evaluation, len(catalog.Definitions))
				for i, definition := range catalog.Definitions {
					evals[i] = patch.Evaluate(data, definition)
				}
			}
		}
		win.Update(func() { done(catalog, evals, err) })
	}()
}
