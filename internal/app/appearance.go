package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/internal/applog"
	"github.com/woxQAQ/febuildergba-mygo/internal/appstate"
)

// restoreAppearance applies the saved source before the first window opens.
// The worker serializes writes and drains the last choice at shutdown.
func (m *application) restoreAppearance() func() {
	directory, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		applog.RecordError("app.restore_appearance", err)
		return func() {}
	}
	path := filepath.Join(directory, "appearance")
	content, err := os.ReadFile(
		path,
	) // #nosec G304 -- Application-owned preference.
	switch {
	case err == nil:
		switch source := mygo.ThemeSource(strings.TrimSpace(string(content))); source {
		case mygo.ThemeLight, mygo.ThemeDark, mygo.ThemeSystem:
			mygo.Theme.SetSource(source)
		}
	case !errors.Is(err, os.ErrNotExist):
		applog.RecordError("app.restore_appearance", err)
	}

	updates := make(chan mygo.ThemeSource, 1)
	done := make(chan struct{})
	m.appearanceUpdates = updates
	go func() {
		defer close(done)
		for source := range updates {
			err := appstate.Write(path, []byte(string(source)+"\n"))
			applog.RecordError(
				"app.save_appearance",
				fault.Wrap(
					err,
					"app.save_appearance",
					fault.Context{
						Path: path,
					},
				),
			)
		}
	}()
	return func() {
		close(updates)
		<-done
	}
}

// setAppearance runs on the UI thread. The queued choice supersedes any write
// that the worker has yet to start.
func (m *application) setAppearance(source mygo.ThemeSource) {
	if source == mygo.Theme.Source() {
		return
	}
	mygo.Theme.SetSource(source)
	if m.appearanceUpdates != nil {
		select {
		case <-m.appearanceUpdates:
		default:
		}
		m.appearanceUpdates <- source
	}
}
