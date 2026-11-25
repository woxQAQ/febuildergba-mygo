package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/internal/applog"
)

// settingsStore keeps user-level application preferences between runs. Values
// are read at startup and written synchronously when the user changes them.
type settingsStore struct {
	path           string
	patchDirectory string
}

func newSettingsStore() *settingsStore {
	directory, err := os.UserConfigDir()
	if err != nil {
		applog.RecordError("app.settings_dir", err)
		return &settingsStore{}
	}
	return &settingsStore{
		path: filepath.Join(
			directory,
			"febuildergba-mygo",
			"settings.json",
		),
	}
}

func (s *settingsStore) load() {
	if s.path == "" {
		return
	}
	content, err := os.ReadFile(
		s.path,
	) // #nosec G304 -- Application-owned settings file.
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		applog.RecordError("app.load_settings", fault.Wrap(
			err,
			"app.load_settings",
			fault.Context{Path: s.path},
		))
		return
	}
	var state struct {
		PatchDirectory string `json:"patchDirectory"`
	}
	if err := json.Unmarshal(content, &state); err != nil {
		applog.RecordError("app.load_settings", fault.Wrap(
			err,
			"app.load_settings",
			fault.Context{Path: s.path},
		))
		return
	}
	s.patchDirectory = state.PatchDirectory
}

func (s *settingsStore) PatchDirectory() string { return s.patchDirectory }

func (s *settingsStore) SetPatchDirectory(dir string) error {
	if s.path == "" {
		return nil
	}
	s.patchDirectory = dir
	state := struct {
		PatchDirectory string `json:"patchDirectory"`
	}{dir}
	content, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	directory := filepath.Dir(s.path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fault.Wrap(err, "app.save_settings", fault.Context{Path: s.path})
	}
	file, err := os.CreateTemp(directory, ".settings-*")
	if err != nil {
		return fault.Wrap(err, "app.save_settings", fault.Context{Path: s.path})
	}
	defer func() { _ = file.Close() }()
	if _, err = file.Write(content); err != nil {
		return fault.Wrap(err, "app.save_settings", fault.Context{Path: s.path})
	}
	if err = file.Close(); err != nil {
		return fault.Wrap(err, "app.save_settings", fault.Context{Path: s.path})
	}
	return fault.Wrap(
		os.Rename(file.Name(), s.path),
		"app.save_settings",
		fault.Context{Path: s.path},
	)
}
