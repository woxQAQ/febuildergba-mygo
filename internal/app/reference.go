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
				{
					Name: "GBA",
					Extensions: []string{
						"gba",
					},
				},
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
					fault.Context{
						Path: filepath.Base(name),
					},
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

// exportPatchData writes a definition's record data to a file the operator names, which
// is the patch maker's export step.
func exportPatchData(
	win *mygo.Window,
	workspace *pages.Workspace,
	name string,
	content []byte,
) {
	if workspace.Editor.Busy || len(content) == 0 {
		return
	}
	workspace.Editor.SetBusy(true)
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			Title:       locales.PatchesExportRecords(),
			DefaultPath: name,
			Filters: []mygo.FileFilter{
				{
					Name: "Text",
					Extensions: []string{
						"txt",
					},
				},
			},
		})
		if err == nil && path != "" {
			err = os.WriteFile(path, content, 0o600)
			err = fault.Wrap(
				err,
				"app.export_patch_data",
				fault.Context{
					Path: filepath.Base(path),
				},
			)
		}
		win.Update(func() {
			workspace.Editor.SetBusy(false)
			workspace.Editor.Report("app.export_patch_data", err)
		})
	}()
}

// importPatchData asks for a record data file and reads it.
func importPatchData(
	win *mygo.Window,
	workspace *pages.Workspace,
	done func([]byte, error),
) {
	if workspace.Editor.Busy || done == nil {
		return
	}
	workspace.Editor.SetBusy(true)
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win,
			Title:  locales.PatchesImportRecords(),
			Filters: []mygo.FileFilter{
				{
					Name: "Text",
					Extensions: []string{
						"txt",
					},
				},
			},
		})
		var content []byte
		if err == nil && len(paths) > 0 {
			content, err = os.ReadFile(paths[0])
			err = fault.Wrap(
				err,
				"app.import_patch_data",
				fault.Context{
					Path: filepath.Base(paths[0]),
				},
			)
		}
		win.Update(func() {
			workspace.Editor.SetBusy(false)
			done(content, err)
		})
	}()
}
