//go:build integration

package integration

import (
	"bytes"
	"errors"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// editSoundLists changes one value in the boss music table and one class's footstep group,
// checking the bytes, the history and a reopened file.
func editSoundLists(t *testing.T, s *game.Session) {
	draft, err := s.SoundLists.NewDraft()
	if err != nil {
		t.Skipf("no id lists: %v", err)
	}
	boss := draft.Boss()
	rooms := draft.RoomCGs()
	feet := draft.FootSteps()
	if len(boss) == 0 && len(rooms) == 0 && len(feet) == 0 {
		t.Skip("this version declares no id list beside the song table")
	}
	before := s.Document.Snapshot()
	if len(boss) > 0 {
		if err := draft.SetBossSong(boss[0].ID, boss[0].Song+1); err != nil {
			t.Fatal(err)
		}
	}
	if len(rooms) > 0 {
		if err := draft.SetRoomCG(rooms[0].ID, rooms[0].CG+1); err != nil {
			t.Fatal(err)
		}
	}
	if groups := draft.FootStepGroups(); len(groups) > 1 {
		for _, row := range draft.FootSteps() {
			if row.Address == groups[0] {
				continue
			}
			if err := draft.SetFootStep(row.ID, groups[0]); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if !draft.Modified() {
		t.Skip("no row to change")
	}
	plan, err := s.SoundLists.Plan(draft)
	if errors.Is(err, romwrite.ErrClaim) {
		t.Skipf("the lists are declared elsewhere: %v", err)
	}
	checkPlan(t, s, before, err)
	if err := s.SoundLists.Apply(plan); err != nil {
		t.Fatal(err)
	}
	after := s.Document.Snapshot()
	if len(after.Data) != len(before.Data) {
		t.Fatal("a list edit changed the file length")
	}
	// The values read back, and every other byte is the one the image held.
	read, err := s.SoundLists.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	changed := 0
	for index := range before.Data {
		if before.Data[index] != after.Data[index] {
			changed++
		}
	}
	if changed == 0 || changed > 8 {
		t.Fatalf("bytes changed = %d", changed)
	}
	if len(boss) > 0 && read.Boss()[0].Song != boss[0].Song+1 {
		t.Fatalf("boss song = %d", read.Boss()[0].Song)
	}
	reopened := historyAndReopen(t, s, before)
	if !bytes.Equal(reopened.Document.Snapshot().Data, after.Data) {
		t.Fatal("the reopened file does not hold the edit")
	}
	if !s.Document.Undo() {
		t.Fatal("the edit is not undoable")
	}
	if !bytes.Equal(s.Document.Snapshot().Data, before.Data) {
		t.Fatal("undo did not restore the lists")
	}
	t.Logf(
		"boss=%d rooms=%d feet=%d changed-bytes=%d",
		len(boss),
		len(rooms),
		len(feet),
		changed,
	)
}
