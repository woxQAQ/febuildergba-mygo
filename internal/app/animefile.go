package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/animation"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages"
)

// ErrExportEmpty reports a rendering that produced nothing to write.
var ErrExportEmpty = fault.Code{
	ID:   "app.export_empty",
	Kind: fault.InvalidData,
}

// exportAnimationScript writes one animation as the pinned editor's text form: the operator names
// the script, and the frame images land beside it under the names the script refers to. Rendering
// reads the session snapshot, so it happens on the UI thread once the chosen name is known; the
// dialog and the writes run off it.
func exportAnimationScript(
	win *mygo.Window,
	workspace *pages.Workspace,
	name string,
	render func(base string) ([]byte, []animation.FrameImage, error),
) {
	if workspace.Editor.Busy || render == nil {
		return
	}
	workspace.Editor.SetBusy(true)
	title := locales.AnimationExportScript()
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			Title:       title,
			DefaultPath: name,
			Filters: []mygo.FileFilter{
				{
					Name:       "TXT",
					Extensions: []string{"txt"},
				},
			},
		})
		if err != nil || path == "" {
			win.Update(func() {
				workspace.Editor.SetBusy(false)
				workspace.Editor.Report("app.export_animation_script", err)
			})
			return
		}
		win.Update(func() {
			base := strings.TrimSuffix(
				filepath.Base(path),
				filepath.Ext(path),
			)
			script, frames, renderErr := render(base)
			go func() {
				writeErr := writeAnimationFiles(path, script, frames)
				err := errors.Join(renderErr, fault.Wrap(
					writeErr,
					"app.export_animation_script",
					fault.Context{Path: filepath.Base(path)},
				))
				win.Update(func() {
					workspace.Editor.SetBusy(false)
					workspace.Editor.Report("app.export_animation_script", err)
				})
			}()
		})
	}()
}

// writeAnimationFiles writes the script and every image it names into the script's own directory.
// The names in the script are the names written here, so a caller that renames one has to rewrite
// the script as well.
func writeAnimationFiles(
	path string,
	script []byte,
	frames []animation.FrameImage,
) error {
	if len(script) == 0 {
		return fault.New(
			ErrExportEmpty,
			"app.export_animation_script",
			fault.Context{Path: filepath.Base(path)},
			nil,
		)
	}
	directory := filepath.Dir(path)
	if err := os.WriteFile(path, script, 0o600); err != nil {
		return err
	}
	for _, frame := range frames {
		target := filepath.Join(directory, filepath.Base(frame.Name))
		if err := os.WriteFile(target, frame.PNG, 0o600); err != nil {
			return fmt.Errorf("%s: %w", frame.Name, err)
		}
	}
	return nil
}
