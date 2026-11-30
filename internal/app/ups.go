package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages"
	"github.com/woxQAQ/febuildergba-mygo/ups"
)

// exportUPS writes the difference between the image on screen and the unmodified file
// the operator names. The patch is a difference from one specific image, so the file is
// asked for rather than guessed from the ROM's header.
func (m *application) exportUPS(win *mygo.Window, workspace *pages.Workspace) {
	if workspace.Editor.Busy || workspace.Editor.Session == nil {
		return
	}
	// The snapshot is taken here, on the UI thread, so the goroutine below never reads
	// the document while an edit is in flight.
	modified := workspace.Editor.Session.Document.Snapshot().Data
	name := strings.TrimSuffix(
		filepath.Base(workspace.Editor.Session.Document.State().Path),
		filepath.Ext(workspace.Editor.Session.Document.State().Path),
	) + ".ups"
	workspace.Editor.SetBusy(true)
	go func() {
		original, err := readOriginal(win, modified)
		if err == nil && original != nil {
			err = writePatch(win, workspace, name, original, modified)
		}
		win.Update(func() {
			workspace.Editor.SetBusy(false)
			workspace.Editor.Report("app.export_ups", err)
		})
	}()
}

// readOriginal asks for the unmodified image and reads it. A canceled dialog reports no
// error and no bytes.
func readOriginal(win *mygo.Window, modified []byte) ([]byte, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: win,
		Title:  locales.ExportUpsTitle(),
		Filters: []mygo.FileFilter{
			{
				Name:       "Game Boy Advance ROM",
				Extensions: []string{"gba"},
			},
		},
	})
	if err != nil || len(paths) == 0 {
		return nil, fault.Wrap(err, "app.read_original", fault.Context{})
	}
	original, err := os.ReadFile(paths[0])
	if err != nil {
		return nil, fault.Wrap(err, "app.read_original", fault.Context{
			Path: filepath.Base(paths[0]),
		})
	}
	return original, nil
}

// writePatch builds the patch and saves it where the operator says.
func writePatch(
	win *mygo.Window,
	workspace *pages.Workspace,
	name string,
	original, modified []byte,
) error {
	patch, err := ups.Create(original, modified)
	if err != nil {
		return fault.Wrap(err, "app.create_ups", fault.Context{})
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      win,
		Title:       locales.ExportUpsSave(),
		DefaultPath: name,
		Filters: []mygo.FileFilter{
			{
				Name:       "UPS patch",
				Extensions: []string{"ups"},
			},
		},
	})
	if err != nil || path == "" {
		return fault.Wrap(err, "app.save_ups", fault.Context{})
	}
	err = os.WriteFile(path, patch, 0o600)
	return fault.Wrap(err, "app.save_ups", fault.Context{
		Path: filepath.Base(path),
	})
}
