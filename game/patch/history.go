package patch

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
)

// historyVersion is the layout of the install record beside a ROM. A reader that
// does not know a version ignores the file instead of guessing at its fields.
const historyVersion = 1

// ErrHistory marks an unreadable install record.
var ErrHistory = fault.Code{
	ID:   "game.patch_history",
	Kind: fault.InvalidData,
}

// History is the install record kept beside a ROM, so an install can be reverted in
// a later session. It holds the same information the editor keeps in memory: the
// definition each install came from and the bytes it replaced.
type History struct {
	Version  int     `json:"version"`
	Game     string  `json:"game"`
	Size     int     `json:"size"`
	Installs []Entry `json:"installs"`
}

// Entry is one stored install: the definition path, the file length before it, and
// the writes it made with the bytes each replaced.
type Entry struct {
	Definition string       `json:"definition"`
	Size       int          `json:"size"`
	Moves      []MoveRecord `json:"moves"`
}

// MoveRecord is one stored write. Before is base64 because the bytes are raw.
type MoveRecord struct {
	Address  int    `json:"address"`
	Size     int    `json:"size"`
	Appended bool   `json:"appended,omitempty"`
	Before   string `json:"before,omitempty"`
	After    string `json:"after,omitempty"`
}

// LoadHistory reads the record beside a ROM. A missing file is an empty record; an
// unreadable one is reported, because silently ignoring it would make a later revert
// look unavailable without saying why.
func LoadHistory(path string) (*History, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return &History{
				Version: historyVersion,
			}, nil
		}
		return nil, fault.Wrap(
			err,
			"game.read_patch_history",
			fault.Context{
				Path: path,
			},
		)
	}
	var history History
	if err = json.Unmarshal(data, &history); err != nil {
		return nil, fault.New(
			ErrHistory,
			"game.read_patch_history",
			fault.Context{
				Path: path,
			},
			err,
		)
	}
	if history.Version != historyVersion {
		return &History{
			Version: historyVersion,
		}, nil
	}
	return &history, nil
}

// Save writes the record beside its ROM.
func (h *History) Save(path string) (err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.write_patch_history",
			fault.Context{
				Path: path,
			},
		)
	}()
	if h == nil {
		return nil
	}
	h.Version = historyVersion
	if err := trimHistory(h); err != nil {
		return err
	}
	data, err := json.Marshal(h)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// Records returns the stored installs as the editor's own records, newest last.
func (h *History) Records() []InstallRecord {
	if h == nil {
		return nil
	}
	records := make([]InstallRecord, 0, len(h.Installs))
	for _, entry := range h.Installs {
		records = append(records, entry.record())
	}
	return records
}

// Add appends one applied install and drops the oldest beyond the editor's limit.
func (h *History) Add(record InstallRecord) {
	if h == nil {
		return
	}
	entry := Entry{
		Definition: record.Definition,
		Size:       record.Size,
	}
	for _, move := range record.Moves {
		entry.Moves = append(entry.Moves, MoveRecord{
			Address:  move.Address,
			Size:     move.Size,
			Appended: move.Appended,
			Before:   base64.StdEncoding.EncodeToString(move.Before),
			After:    base64.StdEncoding.EncodeToString(move.After),
		})
	}
	h.Installs = append(h.Installs, entry)
	if len(h.Installs) > installRecords {
		h.Installs = h.Installs[len(h.Installs)-installRecords:]
	}
}

// record turns one stored entry back into an editor record.
func (entry Entry) record() InstallRecord {
	record := InstallRecord{
		Definition: entry.Definition,
		Size:       entry.Size,
	}
	for _, move := range entry.Moves {
		record.Moves = append(record.Moves, InstallMove{
			Address:  move.Address,
			Size:     move.Size,
			Appended: move.Appended,
			Before:   decodeBytes(move.Before),
			After:    decodeBytes(move.After),
		})
	}
	return record
}

// trimHistory reads every stored payload back, so a damaged record cannot be saved
// over the healthy one.
func trimHistory(h *History) error {
	for _, entry := range h.Installs {
		for _, move := range entry.Moves {
			if _, err := base64.StdEncoding.DecodeString(
				move.Before,
			); err != nil {
				return err
			}
			if _, err := base64.StdEncoding.DecodeString(
				move.After,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

// decodeBytes reads one stored payload, treating a damaged one as absent so a revert
// refuses rather than writing garbage.
func decodeBytes(text string) []byte {
	if text == "" {
		return nil
	}
	data, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return nil
	}
	return slices.Clone(data)
}
