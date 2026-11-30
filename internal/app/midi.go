package app

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages"
)

// exportMIDI writes a rendered song to a file the operator names. The file is
// produced on the calling thread because the rendering reads the session's snapshot,
// and only the write runs off it.
func exportMIDI(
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
			Title:       locales.SongExportMidi(),
			DefaultPath: name,
			Filters: []mygo.FileFilter{
				{
					Name:       "MIDI",
					Extensions: []string{"mid"},
				},
			},
		})
		if err == nil && path != "" {
			err = os.WriteFile(path, content, 0o600)
			err = fault.Wrap(err, "app.export_midi", fault.Context{
				Path: filepath.Base(path),
			})
		}
		win.Update(func() {
			workspace.Editor.SetBusy(false)
			workspace.Editor.Report("app.export_midi", err)
		})
	}()
}

// chooseSongSource asks for another image to import a song from and reads it, handing the
// bytes back on the UI thread.
func chooseSongSource(
	win *mygo.Window,
	workspace *pages.Workspace,
	done func([]byte, string, error),
) {
	if workspace.Editor.Busy {
		return
	}
	workspace.Editor.SetBusy(true)
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win,
			Title:  locales.SongImportTitle(),
			Filters: []mygo.FileFilter{
				{
					Name:       "Game Boy Advance ROM",
					Extensions: []string{"gba"},
				},
			},
		})
		var source []byte
		name := ""
		if err == nil && len(paths) > 0 {
			name = filepath.Base(paths[0])
			source, err = os.ReadFile(paths[0])
			err = fault.Wrap(
				err,
				"app.read_song_source",
				fault.Context{Path: name},
			)
		}
		win.Update(func() {
			workspace.Editor.SetBusy(false)
			done(source, name, err)
		})
	}()
}
