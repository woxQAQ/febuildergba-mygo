//go:build integration

package integration

import (
	"bytes"
	"errors"
	"image"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/animation"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// editAnimation copies an animation's payloads, renames it and retargets a class that selects
// it, checking each step against what the image held before.
func editAnimation(t *testing.T, s *game.Session) {
	initial := s.Document.Snapshot()
	list, err := s.AnimationList(initial.Data)
	if err != nil {
		t.Skipf("no animation list: %v", err)
	}
	var chosen animation.Record
	var baseline *image.RGBA
	for _, record := range list.Records {
		if record.Err != nil {
			continue
		}
		renderer, renderErr := animation.NewRenderer(initial.Data, record)
		if renderErr != nil {
			continue
		}
		drawn, renderErr := renderer.Draw(animation.View{})
		if renderErr != nil {
			continue
		}
		chosen, baseline = record, drawn.Image
		break
	}
	if baseline == nil {
		t.Skip("no animation renders")
	}

	// The copy keeps every payload's bytes and the frame it draws.
	draft, err := s.Animations.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	if err := draft.Independent(chosen.ID); err != nil {
		t.Skipf("payloads do not decode: %v", err)
	}
	before := s.Document.Snapshot()
	plan, err := s.Animations.Plan(draft)
	if errors.Is(err, romwrite.ErrClaim) {
		t.Skipf("payloads are declared elsewhere: %v", err)
	}
	checkPlan(t, s, before, err)
	if err := s.Animations.Apply(plan); err != nil {
		t.Fatal(err)
	}
	after := s.Document.Snapshot()
	if len(after.Data) <= len(before.Data) {
		t.Fatal("the copy did not grow the image")
	}
	copied, err := s.AnimationList(after.Data)
	if err != nil {
		t.Fatal(err)
	}
	moved := copied.Records[chosen.ID]
	for index, pair := range [][2]int{
		{chosen.Section, moved.Section},
		{chosen.Frame, moved.Frame},
		{chosen.Right, moved.Right},
		{chosen.Left, moved.Left},
		{chosen.Palette, moved.Palette},
	} {
		if pair[1] <= pair[0] {
			t.Fatalf("payload %d did not move: %d → %d", index, pair[0], pair[1])
		}
	}
	copyBytes := len(after.Data) - len(before.Data)
	// The old payloads still hold their bytes, and the record draws the same frame.
	for _, pair := range [][3]int{
		{chosen.Frame, chosen.Frame, streamSizeAt(t, before.Data, chosen.Frame)},
		{chosen.Right, chosen.Right, streamSizeAt(t, before.Data, chosen.Right)},
		{chosen.Left, chosen.Left, streamSizeAt(t, before.Data, chosen.Left)},
		{chosen.Palette, chosen.Palette, streamSizeAt(t, before.Data, chosen.Palette)},
	} {
		if !bytes.Equal(
			before.Data[pair[0]:pair[0]+pair[2]],
			after.Data[pair[1]:pair[1]+pair[2]],
		) {
			t.Fatal("the copy does not hold the payload's bytes")
		}
		if !bytes.Equal(
			before.Data[pair[0]:pair[0]+pair[2]],
			after.Data[pair[0]:pair[0]+pair[2]],
		) {
			t.Fatal("the old payload's bytes changed")
		}
	}
	renderer, err := animation.NewRenderer(after.Data, moved)
	if err != nil {
		t.Fatal(err)
	}
	redrawn, err := renderer.Draw(animation.View{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(redrawn.Image.Pix, baseline.Pix) {
		t.Fatal("the copied record draws another frame")
	}
	reopened := historyAndReopen(t, s, before)
	if got := len(reopened.Document.Snapshot().Data); got != len(after.Data) {
		t.Fatalf("reopened length = %d, want %d", got, len(after.Data))
	}

	// A rename lands in the row's name field.
	fresh := openCopy(t, initial.Data)
	draft, err = fresh.Animations.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	name := "itest_anime"
	if err := draft.SetName(chosen.ID, name); err != nil {
		t.Fatal(err)
	}
	before = fresh.Document.Snapshot()
	plan, err = fresh.Animations.Plan(draft)
	checkPlan(t, fresh, before, err)
	if err := fresh.Animations.Apply(plan); err != nil {
		t.Fatal(err)
	}
	renamed, err := fresh.AnimationList(fresh.Document.Snapshot().Data)
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Records[chosen.ID].Name != name {
		t.Fatalf("name = %q", renamed.Records[chosen.ID].Name)
	}

	// Retargeting a class moves its selection to another animation.
	users := fresh.AnimationUsers(before.Data, chosen.ID)
	if len(users) == 0 || len(list.Records) < 2 {
		t.Skip("no class selects the first animation")
	}
	target := chosen.ID + 1
	if target >= len(list.Records) {
		target = 0
	}
	if target == chosen.ID {
		t.Skip("only one animation in this input")
	}
	fresh = openCopy(t, initial.Data)
	draft, err = fresh.Animations.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	user := users[0]
	entries, err := draft.SPEntries(user.Class)
	if err != nil {
		t.Fatal(err)
	}
	index := -1
	for at, entry := range entries {
		if entry.At == user.Entry.At {
			index = at
		}
	}
	if index < 0 {
		t.Fatal("the row the reading named is not in the draft's list")
	}
	if err := draft.SetSPEntry(
		user.Class,
		index,
		user.Entry.Value,
		user.Entry.Selector,
		target+1,
	); err != nil {
		t.Fatal(err)
	}
	before = fresh.Document.Snapshot()
	plan, err = fresh.Animations.Plan(draft)
	checkPlan(t, fresh, before, err)
	if err := fresh.Animations.Apply(plan); err != nil {
		t.Fatal(err)
	}
	after = fresh.Document.Snapshot()
	if got := fresh.AnimationUsers(after.Data, chosen.ID); len(got) != len(users)-1 {
		t.Fatalf("the class still selects animation %d: %+v", chosen.ID, got)
	}
	if got := fresh.AnimationUsers(after.Data, target); len(got) == 0 {
		t.Fatalf("nothing selects animation %d", target)
	}
	t.Logf(
		"animation=%d copied=%d bytes name=%q class=%d %d→%d",
		chosen.ID,
		copyBytes,
		name,
		user.Class,
		chosen.ID,
		target,
	)
}

// streamSizeAt reports how many bytes one compressed payload occupies.
func streamSizeAt(t *testing.T, data []byte, at int) int {
	t.Helper()
	size, ok := animation.StreamSize(data, at)
	if !ok {
		t.Fatalf("stream at %#x does not decode", at)
	}
	return size
}

// exchangeSerializedAnimation exports one record in the pinned serialized form and imports it into
// another record, which is the byte-mapped exchange: the payloads move, the picture stays.
func exchangeSerializedAnimation(t *testing.T, s *game.Session) {
	initial := s.Document.Snapshot()
	list, err := s.AnimationList(initial.Data)
	if err != nil {
		t.Skipf("no animation list: %v", err)
	}
	var source animation.Record
	var baseline []byte
	for _, record := range list.Records {
		if record.Err != nil || record.ID+1 >= len(list.Records) {
			continue
		}
		exported, exportErr := animation.ExportSerialize(initial.Data, record, "itest")
		if exportErr != nil {
			continue
		}
		renderer, renderErr := animation.NewRenderer(initial.Data, record)
		if renderErr != nil {
			continue
		}
		drawn, renderErr := renderer.Draw(animation.View{})
		if renderErr != nil {
			continue
		}
		sheets := make([][]byte, 0, len(exported.Sheets))
		for _, sheet := range exported.Sheets {
			sheets = append(sheets, sheet.PNG)
		}
		plan, planErr := s.Animations.ImportSerialized(record.ID+1, animation.SerializedFile{
			Stream:    exported.Stream,
			FrameData: exported.FrameData,
			Sheets:    sheets,
		})
		if planErr != nil {
			continue
		}
		source, baseline = record, drawn.Image.Pix
		checkPlan(t, s, initial, nil)
		if err := s.Animations.Apply(plan); err != nil {
			t.Fatal(err)
		}
		break
	}
	if baseline == nil {
		t.Skip("no record exports and imports")
	}
	after := s.Document.Snapshot()
	if len(after.Data) <= len(initial.Data) {
		t.Fatal("the import did not append its payloads")
	}
	moved, err := s.AnimationList(after.Data)
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := animation.NewRenderer(after.Data, moved.Records[source.ID+1])
	if err != nil {
		t.Fatal(err)
	}
	drawn, err := renderer.Draw(animation.View{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(drawn.Image.Pix, baseline) {
		t.Fatal("the imported record draws another frame")
	}
	if !s.Document.Undo() {
		t.Fatal("the import is not undoable")
	}
	if !bytes.Equal(initial.Data, s.Document.Snapshot().Data) {
		t.Fatal("undo did not restore the image")
	}
	t.Logf("record %d imported %d sheets, image grew by %d bytes",
		source.ID+1, len(source.Name), len(after.Data)-len(initial.Data))
}

// exchangeTextAnimation exports one record as a script with its wide images and imports it into
// another record, which is the text form's round trip: the pictures are rebuilt into a new sheet.
func exchangeTextAnimation(t *testing.T, s *game.Session) {
	initial := s.Document.Snapshot()
	list, err := s.AnimationList(initial.Data)
	if err != nil {
		t.Skipf("no animation list: %v", err)
	}
	var source animation.Record
	var baseline []uint8
	for _, record := range list.Records {
		if record.Err != nil || record.ID+1 >= len(list.Records) {
			continue
		}
		exported, exportErr := animation.ExportText(initial.Data, record, "itest")
		if exportErr != nil {
			continue
		}
		images := make(map[string][]byte, len(exported.Frames))
		for _, frame := range exported.Frames {
			images[frame.Name] = frame.PNG
		}
		script, parseErr := animation.ParseText(exported.Script)
		if parseErr != nil {
			continue
		}
		renderer, renderErr := animation.NewRenderer(initial.Data, record)
		if renderErr != nil {
			continue
		}
		drawn, renderErr := renderer.Draw(animation.View{})
		if renderErr != nil {
			continue
		}
		plan, planErr := s.Animations.ImportText(record.ID+1, animation.TextFile{
			Script: script,
			Images: images,
		})
		if planErr != nil {
			continue
		}
		source, baseline = record, drawn.Indices
		checkPlan(t, s, initial, nil)
		if err := s.Animations.Apply(plan); err != nil {
			t.Fatal(err)
		}
		break
	}
	if baseline == nil {
		t.Skip("no record survives the text form")
	}
	after := s.Document.Snapshot()
	if len(after.Data) <= len(initial.Data) {
		t.Fatal("the import did not append its payloads")
	}
	moved, err := s.AnimationList(after.Data)
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := animation.NewRenderer(after.Data, moved.Records[source.ID+1])
	if err != nil {
		t.Fatal(err)
	}
	drawn, err := renderer.Draw(animation.View{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(drawn.Indices, baseline) {
		t.Fatal("the imported record draws other palette indices")
	}
	if !s.Document.Undo() {
		t.Fatal("the import is not undoable")
	}
	if !bytes.Equal(initial.Data, s.Document.Snapshot().Data) {
		t.Fatal("undo did not restore the image")
	}
	t.Logf("record %d rebuilt %d frames, image grew by %d bytes",
		source.ID+1, len(drawn.Indices), len(after.Data)-len(initial.Data))
}
