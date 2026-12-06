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

const (
	// maxAnimationFile bounds one file of a serialized animation. A sheet is a 264×64 indexed image,
	// so this is generous while still refusing a file that is not one of these.
	maxAnimationFile = 8 << 20
	// maxAnimationSheets bounds how many sheets the reader looks for.
	maxAnimationSheets = 255
)

// ErrAnimationFile reports a file a serialized animation needs but cannot supply.
var ErrAnimationFile = fault.Code{
	ID:   "app.animation_file",
	Kind: fault.InvalidData,
}

// ErrExportEmpty reports a rendering that produced nothing to write.
var ErrExportEmpty = fault.Code{
	ID:   "app.export_empty",
	Kind: fault.InvalidData,
}

// exportAnimationFiles writes one animation as the pinned editor's form: the operator names the main
// file, and the files that go beside it land there under the names the main file refers to.
// Rendering reads the session snapshot, so it happens on the UI thread once the chosen name is
// known; the dialog and the writes run off it.
func exportAnimationFiles(
	win *mygo.Window,
	workspace *pages.Workspace,
	name string,
	render func(base string) ([]byte, []pages.NamedFile, error),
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
					fault.Context{
						Path: filepath.Base(path),
					},
				))
				win.Update(func() {
					workspace.Editor.SetBusy(false)
					workspace.Editor.Report("app.export_animation_script", err)
				})
			}()
		})
	}()
}

// writeAnimationFiles writes the file the operator named and every file that goes beside it into
// that file's own directory. The names the main file refers to are the names written here, so a
// caller that renames one has to rewrite the main file as well.
func writeAnimationFiles(
	path string,
	main []byte,
	siblings []pages.NamedFile,
) error {
	if len(main) == 0 {
		return fault.New(
			ErrExportEmpty,
			"app.export_animation_script",
			fault.Context{
				Path: filepath.Base(path),
			},
			nil,
		)
	}
	directory := filepath.Dir(path)
	if err := os.WriteFile(path, main, 0o600); err != nil {
		return err
	}
	for _, file := range siblings {
		target := filepath.Join(directory, filepath.Base(file.Name))
		if err := os.WriteFile(target, file.Content, 0o600); err != nil {
			return fmt.Errorf("%s: %w", file.Name, err)
		}
	}
	return nil
}

// chooseAnimationStream asks the operator for a serialized animation and reads the files it names
// beside it. The pinned layout names them after the stream's own base: one frame dump and one image
// per sheet, numbered from one, so the reading stops at the first number that is not there.
func chooseAnimationStream(
	win *mygo.Window,
	workspace *pages.Workspace,
	done func(animation.SerializedFile, string, error),
) {
	if workspace.Editor.Busy || done == nil {
		return
	}
	workspace.Editor.SetBusy(true)
	title := locales.AnimationImportStream()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win,
			Title:  title,
			Filters: []mygo.FileFilter{
				{
					Name:       "FEditor",
					Extensions: []string{"bin"},
				},
			},
		})
		var file animation.SerializedFile
		var name string
		if err == nil && len(paths) > 0 {
			name = filepath.Base(paths[0])
			file, err = readAnimationStream(paths[0])
		}
		win.Update(func() {
			workspace.Editor.SetBusy(false)
			if err != nil {
				workspace.Editor.Report("app.import_animation_stream", err)
				done(animation.SerializedFile{}, "", err)
				return
			}
			if name != "" {
				done(file, name, nil)
			}
		})
	}()
}

// chooseAnimationText asks the operator for a text-form animation and reads the images beside it. The
// script names them, but the window does not parse the format: it hands every image in the same
// directory over, bounded, and the page decides which ones the script uses.
func chooseAnimationText(
	win *mygo.Window,
	workspace *pages.Workspace,
	done func([]byte, map[string][]byte, string, error),
) {
	if workspace.Editor.Busy || done == nil {
		return
	}
	workspace.Editor.SetBusy(true)
	title := locales.AnimationImportScript()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win,
			Title:  title,
			Filters: []mygo.FileFilter{
				{
					Name:       "TXT",
					Extensions: []string{"txt"},
				},
			},
		})
		var content []byte
		var images map[string][]byte
		var name string
		if err == nil && len(paths) > 0 {
			name = filepath.Base(paths[0])
			content, images, err = readAnimationText(paths[0])
		}
		win.Update(func() {
			workspace.Editor.SetBusy(false)
			if err != nil {
				workspace.Editor.Report("app.import_animation_text", err)
				done(nil, nil, "", err)
				return
			}
			if name != "" {
				done(content, images, name, nil)
			}
		})
	}()
}

// readAnimationText reads one script and every image beside it, which is what the text form refers to
// by name. The image count and each file are bounded, so a directory that is not one of these stops
// the reading instead of filling memory.
func readAnimationText(path string) ([]byte, map[string][]byte, error) {
	content, err := readResourceFile(path, maxAnimationFile, ErrAnimationFile)
	if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return nil, nil, err
	}
	images := make(map[string][]byte, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || len(images) >= maxAnimationSheets {
			continue
		}
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".png") {
			continue
		}
		picture, err := readResourceFile(
			filepath.Join(filepath.Dir(path), entry.Name()),
			maxAnimationFile,
			ErrAnimationFile,
		)
		if err != nil {
			return nil, nil, err
		}
		images[entry.Name()] = picture
	}
	return content, images, nil
}

// readAnimationStream reads one serialized animation: the stream, the frame dump beside it, and the
// sheet images the dump indexes.
func readAnimationStream(path string) (animation.SerializedFile, error) {
	stream, err := readResourceFile(path, maxAnimationFile, ErrAnimationFile)
	if err != nil {
		return animation.SerializedFile{}, err
	}
	directory := filepath.Dir(path)
	base := strings.TrimSuffix(
		filepath.Base(path),
		filepath.Ext(path),
	)
	frameData, err := readResourceFile(
		filepath.Join(directory, base+" Frame Data.dmp"),
		maxAnimationFile,
		ErrAnimationFile,
	)
	if err != nil {
		return animation.SerializedFile{}, err
	}
	file := animation.SerializedFile{
		Stream:    stream,
		FrameData: frameData,
	}
	for number := 1; number <= maxAnimationSheets; number++ {
		sheet, err := readResourceFile(
			filepath.Join(directory, fmt.Sprintf("%s Sheet %d.png", base, number)),
			maxAnimationFile,
			ErrAnimationFile,
		)
		if err != nil {
			break
		}
		file.Sheets = append(file.Sheets, sheet)
	}
	if len(file.Sheets) == 0 {
		return animation.SerializedFile{}, fault.New(
			ErrAnimationFile,
			"app.import_animation_stream",
			fault.Context{
				Path: base,
			},
			nil,
		)
	}
	return file, nil
}
