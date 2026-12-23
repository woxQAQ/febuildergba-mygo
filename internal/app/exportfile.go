package app

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages"
)

// exportFile writes rendered bytes to a file the operator names. Rendering happens on the
// UI thread because it reads the session's snapshot; only the dialog and the write run off
// it, which is why the caller passes finished bytes.
func exportFile(
	win *mygo.Window,
	workspace *pages.Workspace,
	name string,
	content []byte,
	title string,
	extension string,
	label string,
) {
	if workspace.Editor.Busy || len(content) == 0 {
		return
	}
	workspace.Editor.SetBusy(true)
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			Title:       title,
			DefaultPath: name,
			Filters: []mygo.FileFilter{
				{
					Name:       label,
					Extensions: []string{extension},
				},
			},
		})
		written := ""
		if err == nil && path != "" {
			err = os.WriteFile(path, content, 0o600)
			if err == nil {
				written = filepath.Base(path)
			}
			err = fault.Wrap(err, "app.export_file", fault.Context{
				Path: filepath.Base(path),
			})
		}
		win.Update(func() {
			workspace.Editor.SetBusy(false)
			workspace.Editor.Report("app.export_file", err)
			if err == nil && written != "" {
				workspace.Notify(locales.ToastExported(written))
			}
		})
	}()
}
