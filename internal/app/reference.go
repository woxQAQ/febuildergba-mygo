package app

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages"
)

// chooseReference asks for the unmodified image an installer restores bytes from.
// The session validates the version before keeping it, and nothing is written.
func chooseReference(
	win *mygo.Window,
	workspace *pages.Workspace,
	done func(error),
) {
	if workspace.Editor.Busy || done == nil {
		return
	}
	session := workspace.Editor.Session
	if session == nil {
		return
	}
	workspace.Editor.SetBusy(true)
	title := locales.PatchesChooseReference()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win,
			Title:  title,
			Filters: []mygo.FileFilter{
				{Name: "GBA", Extensions: []string{"gba"}},
			},
		})
		var (
			content []byte
			name    string
		)
		if err == nil && len(paths) > 0 {
			name = paths[0]
			content, err = os.ReadFile(name)
			if err == nil {
				err = fault.Wrap(
					err,
					"app.choose_reference",
					fault.Context{Path: filepath.Base(name)},
				)
			}
		}
		win.Update(func() {
			workspace.Editor.SetBusy(false)
			if err == nil && len(content) > 0 {
				// The session keeps the image, so the version check and the
				// assignment both run on the UI thread.
				err = session.SetReference(content, name)
			}
			done(err)
		})
	}()
}
