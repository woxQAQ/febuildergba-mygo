package patch_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
)

// TestHistoryRoundTrip keeps an install record across a file: the writes and the
// bytes they replaced come back exactly, which is what a later revert needs.
func TestHistoryRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fixture.gba.patches.json")
	history, err := patch.LoadHistory(path)
	if err != nil {
		t.Fatalf("missing record was not empty: %v", err)
	}
	if len(history.Records()) != 0 {
		t.Fatalf("empty record holds %d installs", len(history.Records()))
	}
	record := patch.InstallRecord{
		Definition: "FE8U/test/PATCH_x.json",
		Size:       0x1000,
		Moves: []patch.InstallMove{
			{
				Address: 0x200,
				Before: []byte{
					1,
					2,
					3,
					4,
				},
				After: []byte{
					9,
					9,
				},
				Size: 2,
			},
			{
				Address:  0x800,
				Appended: true,
				After: []byte{
					7,
				},
				Size: 1,
			},
		},
	}
	history.Add(record)
	history.Game = "FE8U"
	if err := history.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := patch.LoadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	records := loaded.Records()
	if len(records) != 1 || records[0].Definition != record.Definition ||
		records[0].Size != record.Size {
		t.Fatalf("records: %+v", records)
	}
	moves := records[0].Moves
	if len(moves) != 2 {
		t.Fatalf("moves: %+v", moves)
	}
	if !bytes.Equal(moves[0].Before, record.Moves[0].Before) ||
		!bytes.Equal(moves[0].After, record.Moves[0].After) ||
		moves[0].Address != 0x200 || moves[0].Size != 2 {
		t.Fatalf("first move: %+v", moves[0])
	}
	if !moves[1].Appended || moves[1].Address != 0x800 {
		t.Fatalf("second move: %+v", moves[1])
	}
	// A damaged record is reported instead of being mistaken for an empty one.
	if err := writeFile(path, []byte("{not json")); err != nil {
		t.Fatal(err)
	}
	if _, err := patch.LoadHistory(path); err == nil {
		t.Fatal("damaged record loaded")
	}
}

// writeFile writes a test file.
func writeFile(path string, content []byte) error {
	return os.WriteFile(path, content, 0o600)
}
