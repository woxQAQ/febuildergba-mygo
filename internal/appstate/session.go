package appstate

import (
	"encoding/json"
	"errors"
	"os"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/internal/applog"
)

// Session remembers recently opened ROM paths across developer rebuilds. Only
// path snapshots cross the writer boundary; ROM documents remain owned by the
// windows that opened them. Disabled sessions read and write nothing, so a
// production launch never touches the developer cache.
type Session struct {
	path    string
	enabled bool
	updates chan []string
	done    chan struct{}
}

// New starts the writer for path. The caller must Close it to flush the queued
// snapshot; a disabled session needs no Close.
func New(path string, enabled bool) *Session {
	session := &Session{
		path:    path,
		enabled: enabled,
	}
	if !enabled {
		return session
	}
	session.updates = make(chan []string, 1)
	session.done = make(chan struct{})
	go func() {
		defer close(session.done)
		for paths := range session.updates {
			applog.RecordError("app.remember_dev_session", session.write(paths))
		}
	}()
	return session
}

// StartupPaths prefers explicit command-line paths over the remembered ones, so
// an explicit launch replaces rather than extends a rebuild's restore list.
func (session *Session) StartupPaths(explicit []string) ([]string, error) {
	if len(explicit) > 0 {
		return slices.Clone(explicit), nil
	}
	return session.Restore()
}

// Restore reads the paths remembered by the previous rebuild. A missing cache is
// empty rather than an error; damaged contents are reported so a caller can tell
// "nothing remembered" from "cache unreadable".
func (session *Session) Restore() ([]string, error) {
	if session == nil || !session.enabled {
		return nil, nil
	}
	content, err := os.ReadFile(
		session.path,
	) // #nosec G304 -- Application-owned developer cache.
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fault.Wrap(
			err,
			"app.restore_dev_session",
			fault.Context{
				Path: session.path,
			},
		)
	}
	var state struct {
		ROMs []string `json:"roms"`
	}
	if err := json.Unmarshal(content, &state); err != nil {
		return nil, fault.Wrap(
			err,
			"app.restore_dev_session",
			fault.Context{
				Path: session.path,
			},
		)
	}
	return state.ROMs, nil
}

// Remember queues a snapshot for the writer. The caller slice is not retained,
// and only the latest snapshot matters: a queued write that has not started is
// replaced instead of accumulating.
func (session *Session) Remember(paths []string) {
	if session == nil || !session.enabled || len(paths) == 0 {
		return
	}
	snapshot := slices.Clone(paths)
	slices.Sort(snapshot)
	snapshot = slices.Compact(snapshot)
	select {
	case session.updates <- snapshot:
	default:
		select {
		case <-session.updates:
		default:
		}
		session.updates <- snapshot
	}
}

// Close flushes the queued snapshot and stops the writer.
func (session *Session) Close() {
	if session == nil || session.done == nil {
		return
	}
	close(session.updates)
	<-session.done
	session.done = nil
}

func (session *Session) write(paths []string) (err error) {
	defer func() {
		err = fault.Wrap(err, "app.remember_dev_session", fault.Context{
			Path: session.path,
		})
	}()
	state := struct {
		ROMs []string `json:"roms"`
	}{paths}
	content, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return Write(session.path, append(content, '\n'))
}
