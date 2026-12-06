package app

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages"
)

// exportMIDI writes a rendered song where the operator says.
func exportMIDI(
	win *mygo.Window,
	workspace *pages.Workspace,
	name string,
	content []byte,
) {
	exportFile(
		win,
		workspace,
		name,
		content,
		locales.SongExportMidi(),
		"mid",
		"MIDI",
	)
}

// exportSample writes one decoded sample as a WAV file.
func exportSample(
	win *mygo.Window,
	workspace *pages.Workspace,
	name string,
	content []byte,
) {
	exportFile(
		win,
		workspace,
		name,
		content,
		locales.SongExportSample(),
		"wav",
		"WAV",
	)
}

// chooseSample asks for a WAV file to import as a tone's sample and reads it, handing
// the bytes back on the UI thread. The dialog and the read happen off it.
func chooseSample(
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
			Title:  locales.SongImportSampleTitle(),
			Filters: []mygo.FileFilter{
				{
					Name:       "WAV",
					Extensions: []string{"wav"},
				},
			},
		})
		var file []byte
		name := ""
		if err == nil && len(paths) > 0 {
			name = filepath.Base(paths[0])
			file, err = os.ReadFile(paths[0])
			err = fault.Wrap(
				err,
				"app.read_sample",
				fault.Context{
					Path: name,
				},
			)
		}
		win.Update(func() {
			workspace.Editor.SetBusy(false)
			done(file, name, err)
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
				fault.Context{
					Path: name,
				},
			)
		}
		win.Update(func() {
			workspace.Editor.SetBusy(false)
			done(source, name, err)
		})
	}()
}

// chooseMIDI asks for a Standard MIDI File to import as a song track and reads it,
// handing the bytes back on the UI thread. The dialog and the read happen off it.
func chooseMIDI(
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
			Title:  locales.SongImportMidiTitle(),
			Filters: []mygo.FileFilter{
				{
					Name:       "MIDI",
					Extensions: []string{"mid", "midi"},
				},
			},
		})
		var file []byte
		name := ""
		if err == nil && len(paths) > 0 {
			name = filepath.Base(paths[0])
			file, err = os.ReadFile(paths[0])
			err = fault.Wrap(
				err,
				"app.read_midi",
				fault.Context{
					Path: name,
				},
			)
		}
		win.Update(func() {
			workspace.Editor.SetBusy(false)
			done(file, name, err)
		})
	}()
}
