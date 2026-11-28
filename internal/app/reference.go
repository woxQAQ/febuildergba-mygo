package app

import (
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
		if err == nil && len(paths) > 0 {
			err = session.SetReference(paths[0])
			err = fault.Wrap(
				err,
				"app.choose_reference",
				fault.Context{Path: filepath.Base(paths[0])},
			)
		}
		win.Update(func() {
			workspace.Editor.SetBusy(false)
			done(err)
		})
	}()
}
