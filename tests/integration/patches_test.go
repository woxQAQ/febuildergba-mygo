//go:build integration

package integration

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/patch"
)

// The bundled catalog converted from the pinned legacy patch2 tree is the
// source; ROM inputs are discovered dynamically and no specific patch or
// status distribution is assumed.
func evaluatePatches(t *testing.T, s *game.Session) {
	catalog, err := patch.Scan(patch.Bundled(), s.Version())
	if err != nil {
		t.Skipf("no bundled patch catalog for %s: %v", s.Version(), err)
	}
	if len(catalog.Definitions) == 0 {
		t.Skip("empty legacy patch catalog")
	}
	data := s.Document.Snapshot().Data
	counts := map[patch.Status]int{}
	evals := make([]patch.Evaluation, len(catalog.Definitions))
	for i, definition := range catalog.Definitions {
		evals[i] = catalog.Evaluate(data, definition)
		counts[evals[i].Status]++
	}
	if counts[patch.StatusReady]+counts[patch.StatusInstalled] == 0 {
		t.Fatal("no installable definitions evaluated")
	}
	t.Logf(
		"definitions=%d parseErrors=%d ready=%d installed=%d conflict=%d missing=%d unknown=%d",
		len(catalog.Definitions),
		len(catalog.Errors),
		counts[patch.StatusReady],
		counts[patch.StatusInstalled],
		counts[patch.StatusConflict],
		counts[patch.StatusMissing],
		counts[patch.StatusUnknown],
	)
	// Detection candidates resolve failing prerequisites to the definitions
	// whose install detection covers the same resolved address and bytes.
	index := catalog.DetectionIndex(data)
	linked := 0
	for i, definition := range catalog.Definitions {
		if evals[i].Status != patch.StatusMissing {
			continue
		}
		for _, result := range catalog.EvaluateConditions(data, definition) {
			if result.Matched || result.Err != nil {
				continue
			}
			switch result.Condition.Kind {
			case patch.ConditionIf,
				patch.ConditionIfNot,
				patch.ConditionPatchedIfNot:
			default:
				continue
			}
			key := patch.DetectionKey{
				Address: result.Resolved,
				Bytes:   string(result.Condition.Bytes),
			}
			for _, candidate := range index[key] {
				if candidate == i {
					t.Fatal("definition is its own prerequisite candidate")
				}
				linked++
			}
		}
	}
	t.Logf("prerequisite links=%d", linked)
	// Evaluation is pure on the snapshot: undo and reopen change nothing.
	s.Document.Save()
	reopened, err := game.Open(s.Document.State().Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, definition := range catalog.Definitions {
		again := catalog.Evaluate(reopened.Document.Snapshot().Data, definition)
		first := catalog.Evaluate(data, definition)
		if again.Status != first.Status || again.Detail != first.Detail {
			t.Fatalf(
				"status for %s changed across reopen: %v → %v",
				definition.Path,
				first.Status,
				again.Status,
			)
		}
	}
}

// installPatches applies one installable ADDR definition dynamically chosen
// from the bundled catalog, then verifies bytes, history and status flip.
func installPatches(t *testing.T, s *game.Session) {
	catalog, err := patch.Scan(patch.Bundled(), s.Version())
	if err != nil {
		t.Skipf("no bundled patch catalog for %s: %v", s.Version(), err)
	}
	editor := s.PatchInstall
	apply := func(definition *patch.Definition) bool {
		draft, err := editor.NewAddrDraft(definition)
		if err != nil {
			return false
		}
		value := draft.Value() ^ 1
		if err := draft.Set(value); err != nil {
			return false
		}
		before := s.Document.Snapshot()
		plan, err := editor.PlanAddrInstall(draft)
		if err != nil {
			return false
		}
		moves := plan.Moves()
		if len(moves) == 0 {
			return false
		}
		if err := editor.ApplyInstall(plan); err != nil {
			t.Fatal(err)
		}
		after := s.Document.Snapshot()
		for _, move := range moves {
			if !bytes.Equal(
				move.After,
				after.Data[move.Address:move.Address+len(move.After)],
			) {
				t.Fatalf("install did not write 0x%X", move.Address)
			}
		}
		reopened := historyAndReopen(t, s, before)
		data := reopened.Document.Snapshot().Data
		detect := false
		for _, condition := range definition.Conditions {
			if condition.Kind == patch.ConditionPatched {
				detect = true
			}
		}
		got := catalog.Evaluate(data, definition)
		if detect && got.Status != patch.StatusInstalled {
			t.Fatalf(
				"definition %s not installed after install: %v",
				definition.Path,
				got.Status,
			)
		}
		t.Logf(
			"installed %s at %d address(es), status=%v",
			definition.Path,
			len(moves),
			got.Status,
		)
		return true
	}
	for _, definition := range catalog.Definitions {
		if definition.Type != "ADDR" || definition.Install == nil {
			continue
		}
		detect := false
		for _, condition := range definition.Conditions {
			if condition.Kind == patch.ConditionPatched {
				detect = true
			}
		}
		if detect && apply(definition) {
			return
		}
	}
	for _, definition := range catalog.Definitions {
		if definition.Type != "ADDR" || definition.Install == nil {
			continue
		}
		if apply(definition) {
			return
		}
	}
	t.Skip("no applicable ADDR definition for this ROM")
}

// installBinPatches applies one installable BIN definition from the bundled
// catalog and verifies its payload bytes, document length, history and status.
func installBinPatches(t *testing.T, s *game.Session) {
	catalog, err := patch.Scan(patch.Bundled(), s.Version())
	if err != nil {
		t.Skipf("no bundled patch catalog for %s: %v", s.Version(), err)
	}
	editor := s.PatchInstall
	for _, definition := range catalog.Definitions {
		if definition.Type != "BIN" || definition.Install == nil {
			continue
		}
		before := s.Document.Snapshot()
		status := catalog.Evaluate(before.Data, definition).Status
		if status == patch.StatusInstalled || status == patch.StatusConflict {
			continue
		}
		plan, err := editor.PlanBinInstall(definition)
		if err != nil {
			continue
		}
		moves := plan.Moves()
		if len(moves) == 0 {
			continue
		}
		if err := editor.ApplyInstall(plan); err != nil {
			continue
		}
		after := s.Document.Snapshot()
		if after.Revision == before.Revision {
			continue
		}
		verifyBinMoves(t, definition, moves, after.Data)
		detect := false
		for _, condition := range definition.Conditions {
			if condition.Kind == patch.ConditionPatched {
				detect = true
			}
		}
		reopened := historyAndReopen(t, s, before)
		got := catalog.Evaluate(reopened.Document.Snapshot().Data, definition)
		if detect && got.Status != patch.StatusInstalled {
			t.Fatalf(
				"definition %s not installed after install: %v",
				definition.Path,
				got.Status,
			)
		}
		t.Logf(
			"installed BIN %s with %d write(s), status=%v",
			definition.Path,
			len(moves),
			got.Status,
		)
		return
	}
	t.Skip("no applicable BIN definition for this ROM")
}

// installJumpPatch applies one BIN definition that writes a hook, then checks
// the same payload, hook and history evidence as a plain write install.
func installJumpPatch(t *testing.T, s *game.Session) {
	catalog, err := patch.Scan(patch.Bundled(), s.Version())
	if err != nil {
		t.Skipf("no bundled patch catalog for %s: %v", s.Version(), err)
	}
	editor := s.PatchInstall
	for _, definition := range catalog.Definitions {
		if definition.Type != "BIN" || definition.Install == nil {
			continue
		}
		hasJump := false
		for _, operation := range definition.Install.Operations {
			if strings.HasPrefix(operation.Key, "JUMP:") {
				hasJump = true
				break
			}
		}
		if !hasJump {
			continue
		}
		before := s.Document.Snapshot()
		status := catalog.Evaluate(before.Data, definition).Status
		if status == patch.StatusInstalled || status == patch.StatusConflict {
			continue
		}
		plan, err := editor.PlanBinInstall(definition)
		if err != nil {
			continue
		}
		moves := plan.Moves()
		if len(moves) == 0 {
			continue
		}
		if err := editor.ApplyInstall(plan); err != nil {
			continue
		}
		after := s.Document.Snapshot()
		if after.Revision == before.Revision {
			continue
		}
		verifyBinMoves(t, definition, moves, after.Data)
		reopened := historyAndReopen(t, s, before)
		got := catalog.Evaluate(reopened.Document.Snapshot().Data, definition)
		t.Logf(
			"installed JUMP %s with %d write(s), status=%v",
			definition.Path,
			len(moves),
			got.Status,
		)
		return
	}
	t.Skip("no applicable JUMP definition for this ROM")
}

// installRelocatedPatch applies one BIN definition whose free-area payload
// declares a real assembly base, exercising the LDR relocation pass.
func installRelocatedPatch(t *testing.T, s *game.Session) {
	catalog, err := patch.Scan(patch.Bundled(), s.Version())
	if err != nil {
		t.Skipf("no bundled patch catalog for %s: %v", s.Version(), err)
	}
	editor := s.PatchInstall
	for _, definition := range catalog.Definitions {
		if definition.Type != "BIN" || definition.Install == nil {
			continue
		}
		relocated := false
		for _, operation := range definition.Install.Operations {
			parts := strings.Split(operation.Key, ":")
			if len(parts) != 3 {
				continue
			}
			base := strings.TrimSpace(parts[2])
			if strings.HasPrefix(base, "0x") && len(base) > 4 {
				relocated = true
				break
			}
		}
		if !relocated {
			continue
		}
		before := s.Document.Snapshot()
		status := catalog.Evaluate(before.Data, definition).Status
		if status == patch.StatusInstalled || status == patch.StatusConflict {
			continue
		}
		plan, err := editor.PlanBinInstall(definition)
		if err != nil {
			continue
		}
		moves := plan.Moves()
		if len(moves) == 0 {
			continue
		}
		if err := editor.ApplyInstall(plan); err != nil {
			continue
		}
		after := s.Document.Snapshot()
		if after.Revision == before.Revision {
			continue
		}
		verifyBinMoves(t, definition, moves, after.Data)
		reopened := historyAndReopen(t, s, before)
		got := catalog.Evaluate(reopened.Document.Snapshot().Data, definition)
		t.Logf(
			"installed relocated payload %s with %d write(s), status=%v",
			definition.Path,
			len(moves),
			got.Status,
		)
		return
	}
	t.Skip("no applicable relocated definition for this ROM")
}

// installClearPatch applies one BIN definition that zero-fills ROM ranges, then
// checks history and reopen with the same evidence as other installs.
func installClearPatch(t *testing.T, s *game.Session) {
	catalog, err := patch.Scan(patch.Bundled(), s.Version())
	if err != nil {
		t.Skipf("no bundled patch catalog for %s: %v", s.Version(), err)
	}
	editor := s.PatchInstall
	for _, definition := range catalog.Definitions {
		if definition.Type != "BIN" || definition.Install == nil {
			continue
		}
		hasClear := false
		for _, operation := range definition.Install.Operations {
			if strings.HasPrefix(operation.Key, "CLEAR:") {
				hasClear = true
				break
			}
		}
		if !hasClear {
			continue
		}
		before := s.Document.Snapshot()
		status := catalog.Evaluate(before.Data, definition).Status
		if status == patch.StatusInstalled || status == patch.StatusConflict {
			continue
		}
		plan, err := editor.PlanBinInstall(definition)
		if err != nil {
			continue
		}
		moves := plan.Moves()
		if len(moves) == 0 {
			continue
		}
		if err := editor.ApplyInstall(plan); err != nil {
			continue
		}
		after := s.Document.Snapshot()
		if after.Revision == before.Revision {
			continue
		}
		verifyBinMoves(t, definition, moves, after.Data)
		for _, move := range moves {
			if !bytes.Equal(
				after.Data[move.Address:move.Address+move.Size],
				make([]byte, move.Size),
			) {
				t.Fatalf("clear at 0x%X left non-zero bytes", move.Address)
			}
		}
		reopened := historyAndReopen(t, s, before)
		got := catalog.Evaluate(reopened.Document.Snapshot().Data, definition)
		t.Logf(
			"installed CLEAR %s with %d range(s), status=%v",
			definition.Path,
			len(moves),
			got.Status,
		)
		return
	}
	t.Skip("no applicable CLEAR definition for this ROM")
}

// verifyBinMoves compares every planned write with the saved document, using
// the payload file for BIN/BINF steps and the preview bytes for hooks, clears,
// copies, table growth and text writes. One installer step may write several
// ranges, so each move names the step it came from.
func verifyBinMoves(
	t *testing.T,
	definition *patch.Definition,
	moves []patch.InstallMove,
	data []byte,
) {
	t.Helper()
	for index, move := range moves {
		if move.Operation < 0 ||
			move.Operation >= len(definition.Install.Operations) {
			t.Fatalf("write at 0x%X names a missing step", move.Address)
		}
		operation := definition.Install.Operations[move.Operation]
		end := move.Address + move.Size
		if end > len(data) {
			t.Fatalf("write at 0x%X exceeds the document", move.Address)
		}
		written := data[move.Address:end]
		parts := strings.Split(operation.Key, ":")
		relocated := len(parts) == 3
		if !move.Appended && !relocated &&
			(strings.HasPrefix(operation.Key, "BIN:") ||
				strings.HasPrefix(operation.Key, "BINF:") ||
				strings.HasPrefix(operation.Key, "BINP:") ||
				strings.HasPrefix(operation.Key, "BINAP:")) {
			payload, err := fs.ReadFile(
				patch.Bundled(),
				path.Join(definition.Dir, operation.Value),
			)
			if err != nil {
				t.Fatal(err)
			}
			if move.Size != len(payload) {
				t.Fatalf(
					"payload %s written as %d bytes at 0x%X",
					operation.Value,
					move.Size,
					move.Address,
				)
			}
			// A later step may layer a hook or value over part of the payload;
			// those bytes come from the later write, not from the file.
			for offset := range payload {
				at := move.Address + offset
				if covered(moves[index+1:], at) {
					continue
				}
				if data[at] != payload[offset] {
					t.Fatalf(
						"payload %s not written at 0x%X",
						operation.Value,
						at,
					)
				}
			}
			continue
		}
		if move.Size > len(move.After) {
			if !bytes.Equal(written[:len(move.After)], move.After) {
				t.Fatalf(
					"prefix at 0x%X differs from the preview",
					move.Address,
				)
			}
			continue
		}
		if !bytes.Equal(written, move.After) {
			t.Fatalf("write at 0x%X differs from the preview", move.Address)
		}
	}
}

// covered reports whether a later planned write replaces the byte at offset.
func covered(later []patch.InstallMove, offset int) bool {
	for _, move := range later {
		if offset >= move.Address && offset < move.Address+move.Size {
			return true
		}
	}
	return false
}

// installOverwritePatch applies one BIN definition that replaces bytes a
// confirmed resource claims. The plan is refused until the caller authorizes it,
// then the same payload, history and status evidence as a plain install applies.
func installOverwritePatch(t *testing.T, s *game.Session) {
	catalog, err := patch.Scan(patch.Bundled(), s.Version())
	if err != nil {
		t.Skipf("no bundled patch catalog for %s: %v", s.Version(), err)
	}
	editor := s.PatchInstall
	for _, definition := range catalog.Definitions {
		if definition.Type != "BIN" || definition.Install == nil {
			continue
		}
		before := s.Document.Snapshot()
		status := catalog.Evaluate(before.Data, definition).Status
		if status == patch.StatusInstalled || status == patch.StatusConflict {
			continue
		}
		plan, err := editor.PlanBinInstall(definition)
		if err != nil {
			continue
		}
		conflicts := plan.Conflicts()
		if len(conflicts) == 0 {
			continue
		}
		moves := plan.Moves()
		if len(moves) == 0 {
			continue
		}
		if err := editor.ApplyInstall(plan); !errors.Is(
			err,
			patch.ErrConflictsPending,
		) {
			t.Fatalf("unauthorized install applied: %v", err)
		}
		if s.Document.Snapshot().Revision != before.Revision {
			t.Fatal("refused install changed the document")
		}
		if err := editor.ApplyAuthorizedInstall(plan); err != nil {
			continue
		}
		after := s.Document.Snapshot()
		if after.Revision == before.Revision {
			continue
		}
		verifyBinMoves(t, definition, moves, after.Data)
		reopened := historyAndReopen(t, s, before)
		got := catalog.Evaluate(reopened.Document.Snapshot().Data, definition)
		t.Logf(
			"installed %s over %d confirmed resource(s), status=%v",
			definition.Path,
			len(conflicts),
			got.Status,
		)
		return
	}
	t.Skip("no definition replaces confirmed data for this ROM")
}

// installSwitchPatch picks one SWITCH preset, installs it and checks that the
// definition's declared bytes landed, that a fresh draft reads the preset back,
// and that history restores the previous selection.
func installSwitchPatch(t *testing.T, s *game.Session) {
	catalog, err := patch.Scan(patch.Bundled(), s.Version())
	if err != nil {
		t.Skipf("no bundled patch catalog for %s: %v", s.Version(), err)
	}
	editor := s.PatchInstall
	for _, definition := range catalog.Definitions {
		if definition.Type != "SWITCH" || definition.Install == nil ||
			len(definition.Install.Options) == 0 {
			continue
		}
		before := s.Document.Snapshot()
		status := catalog.Evaluate(before.Data, definition).Status
		if status == patch.StatusInstalled || status == patch.StatusConflict {
			continue
		}
		draft, err := editor.NewSwitchDraft(definition)
		if err != nil {
			continue
		}
		options := draft.Options()
		index := -1
		for candidate := range options {
			if candidate == draft.Selected() {
				continue
			}
			if err := draft.Set(candidate); err == nil {
				index = candidate
				break
			}
		}
		if index < 0 {
			continue
		}
		plan, err := editor.PlanSwitchInstall(draft)
		if err != nil {
			continue
		}
		moves := plan.Moves()
		if len(moves) == 0 {
			continue
		}
		if len(plan.Conflicts()) > 0 {
			err = editor.ApplyAuthorizedInstall(plan)
		} else {
			err = editor.ApplyInstall(plan)
		}
		if err != nil {
			continue
		}
		after := s.Document.Snapshot()
		verifyPresetWrites(t, options[index].Writes, after.Data)
		again, err := editor.NewSwitchDraft(definition)
		if err != nil {
			t.Fatal(err)
		}
		if again.Selected() != index {
			t.Fatalf(
				"installed preset %d read back as %d",
				index,
				again.Selected(),
			)
		}
		reopened := historyAndReopen(t, s, before)
		verifyPresetWrites(
			t,
			options[index].Writes,
			reopened.Document.Snapshot().Data,
		)
		t.Logf(
			"installed %s preset %d (keyword %q) over %d write(s), %d conflict(s)",
			definition.Path,
			index,
			options[index].Keyword,
			len(moves),
			len(plan.Conflicts()),
		)
		return
	}
	t.Skip("no applicable SWITCH definition for this ROM")
}

// verifyPresetWrites compares the preset's declared bytes with the document,
// independent of the plan that produced them.
func verifyPresetWrites(t *testing.T, writes []patch.Preset, data []byte) {
	t.Helper()
	for _, write := range writes {
		address, err := strconv.ParseUint(
			strings.TrimPrefix(write.Address, "0x"),
			16,
			32,
		)
		if err != nil {
			t.Fatalf("preset address %q: %v", write.Address, err)
		}
		fields := strings.Fields(write.Bytes)
		for offset, field := range fields {
			value, err := strconv.ParseUint(
				strings.TrimPrefix(field, "0x"),
				16,
				8,
			)
			if err != nil {
				t.Fatalf("preset byte %q: %v", field, err)
			}
			at := int(address) + offset
			if byte(value&0xFF) != data[at] {
				t.Fatalf(
					"preset byte %d at 0x%X is 0x%02X, wrote 0x%02X",
					offset,
					int(address),
					data[at],
					byte(value&0xFF),
				)
			}
		}
	}
}

// installEAPatch assembles one bundled EA definition, installs it and checks the
// bytes its source asked for, the file length, history and reopen.
func installEAPatch(t *testing.T, s *game.Session) {
	catalog, err := patch.Scan(patch.Bundled(), s.Version())
	if err != nil {
		t.Skipf("no bundled patch catalog for %s: %v", s.Version(), err)
	}
	editor := s.PatchInstall
	failures := map[string]int{}
	for _, definition := range catalog.Definitions {
		if definition.Type != "EA" || definition.Install == nil ||
			definition.Install.Payload == "" {
			continue
		}
		before := s.Document.Snapshot()
		status := catalog.Evaluate(before.Data, definition).Status
		if status == patch.StatusInstalled || status == patch.StatusConflict {
			continue
		}
		plan, err := editor.PlanEAInstall(definition)
		if err != nil {
			failures[fault.CodeOf(err).ID]++
			continue
		}
		moves := plan.Moves()
		if len(moves) == 0 {
			continue
		}
		if len(plan.Conflicts()) > 0 {
			err = editor.ApplyAuthorizedInstall(plan)
		} else {
			err = editor.ApplyInstall(plan)
		}
		if err != nil {
			failures[fault.CodeOf(err).ID]++
			continue
		}
		after := s.Document.Snapshot()
		for index, move := range moves {
			later := moves[index+1:]
			for offset, planned := range move.After {
				address := move.Address + offset
				if address >= len(after.Data) {
					t.Fatalf("write at 0x%X exceeds the document", address)
				}
				// A later statement or payload may rewrite part of this run.
				if covered(later, address) {
					continue
				}
				if after.Data[address] != planned {
					t.Fatalf(
						"byte at 0x%X holds %02X, planned %02X",
						address,
						after.Data[address],
						planned,
					)
				}
			}
		}
		reopened := historyAndReopen(t, s, before)
		got := catalog.Evaluate(reopened.Document.Snapshot().Data, definition)
		t.Logf(
			"assembled %s: %d write(s), %d conflict(s), %d byte(s), status=%v (%d other definitions failed to assemble)",
			definition.Path,
			len(moves),
			len(plan.Conflicts()),
			len(after.Data)-len(before.Data),
			got.Status,
			len(failures),
		)
		return
	}
	t.Skip("no EA definition assembles for this ROM")
}

// installImagePatch imports a synthetic picture into the first bundled IMAGE
// definition whose slots this build can read and write. IMAGE definitions are
// picture editors in the legacy tree: the page shows the slot's current picture
// and an import is the install.
func installImagePatch(t *testing.T, s *game.Session) {
	catalog, err := patch.Scan(patch.Bundled(), s.Version())
	if err != nil {
		t.Skipf("no bundled patch catalog for %s: %v", s.Version(), err)
	}
	editor := s.PatchInstall
	skipped := map[string]int{}
	readable, total := 0, 0
	// A slot shown through a tile map is the wider path, so it wins over a plain
	// slot when both can be imported.
	var chosen *patch.Definition
	var plan *patch.InstallPlan
	var content []byte
	var current *image.RGBA
	for _, definition := range catalog.Definitions {
		if definition.Type != "IMAGE" || definition.Install == nil ||
			definition.Install.Image == nil {
			continue
		}
		total++
		spec := definition.Install.Image
		picture, err := editor.CurrentImage(definition)
		if err != nil {
			skipped[fault.CodeOf(err).ID]++
			continue
		}
		readable++
		if chosen != nil && chosen.Install.Image.TSA.Present() {
			// One slot of each kind is enough; the rest only feed the counts.
			continue
		}
		payload := picturePNG(t, picture, spec.Width, spec.Height)
		candidate, err := editor.PlanImageInstall(definition, payload)
		if err != nil {
			skipped[fault.CodeOf(err).ID]++
			continue
		}
		if chosen == nil ||
			(spec.TSA.Present() && !chosen.Install.Image.TSA.Present()) {
			chosen, plan, content, current = definition, candidate, payload, picture
		}
	}
	if chosen == nil {
		t.Skipf(
			"no IMAGE definition is readable and writable for %s: %d of %d readable, skipped %v",
			s.Version(),
			readable,
			total,
			skipped,
		)
	}
	spec := chosen.Install.Image
	before := s.Document.Snapshot()
	apply := editor.ApplyInstall
	if len(plan.Conflicts()) > 0 {
		apply = editor.ApplyAuthorizedInstall
	}
	if err := apply(plan); err != nil {
		t.Fatalf("apply of %s: %v", chosen.Path, err)
	}
	after := s.Document.Snapshot()
	if len(after.Data) <= len(before.Data) {
		t.Fatalf("import did not extend the file: %d bytes", len(after.Data))
	}
	// Reading the slot back decodes the picture the import encoded, through the
	// tile map when the definition names one.
	decoded, err := editor.CurrentImage(chosen)
	if err != nil {
		t.Fatalf("reopen of the imported slot: %v", err)
	}
	if decoded.Bounds() != current.Bounds() {
		t.Fatalf(
			"decoded bounds %v want %v",
			decoded.Bounds(),
			current.Bounds(),
		)
	}
	source, err := png.Decode(bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	// Colours survive as BGR555, so the decoded pixels name the same ones.
	if got, want := color.NRGBAModel.Convert(decoded.At(0, 0)),
		color.NRGBAModel.Convert(source.At(0, 0)); got != want {
		t.Fatalf("decoded %v want %v", got, want)
	}
	// The written file reopens with the same picture in its slot.
	reopened := historyAndReopen(t, s, before)
	elsewhere, err := reopened.PatchInstall.CurrentImage(chosen)
	if err != nil {
		t.Fatalf("reopen of the saved slot: %v", err)
	}
	if elsewhere.Bounds() != decoded.Bounds() {
		t.Fatalf(
			"reopen bounds %v want %v",
			elsewhere.Bounds(),
			decoded.Bounds(),
		)
	}
	t.Logf(
		"imported a %d×%d picture into %s (tile map %v): %d write(s), %d conflict(s), %d bytes; %d of %d definitions readable; skipped %v",
		spec.Width,
		spec.Height,
		chosen.Path,
		spec.TSA.Present(),
		len(plan.Moves()),
		len(plan.Conflicts()),
		len(after.Data)-len(before.Data),
		readable,
		total,
		skipped,
	)
}

// picturePNG draws a picture from the colours the slot already holds, at the
// geometry the definition declares. The imported picture therefore stays inside
// the palette an import may use.
func picturePNG(t *testing.T, current *image.RGBA, width, height int) []byte {
	t.Helper()
	colours := make([]color.NRGBA, 0, 4)
	for y := 0; y < current.Bounds().Dy() && len(colours) < 2; y++ {
		for x := 0; x < current.Bounds().Dx(); x++ {
			pixel := color.NRGBAModel.Convert(current.At(x, y)).(color.NRGBA)
			if pixel.A == 0 || slices.Contains(colours, pixel) {
				continue
			}
			colours = append(colours, pixel)
			if len(colours) == 2 {
				break
			}
		}
	}
	if len(colours) == 0 {
		colours = append(colours, color.NRGBA{
			R: 255,
			A: 255,
		})
	}
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			canvas.Set(x, y, colours[(x/8+y/8)%len(colours)])
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, canvas); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// editStructPatch opens one record of the first bundled STRUCT definition whose
// table this build resolves, changes a field, and applies the result.
func editStructPatch(t *testing.T, s *game.Session) {
	catalog, err := patch.Scan(patch.Bundled(), s.Version())
	if err != nil {
		t.Skipf("no bundled patch catalog for %s: %v", s.Version(), err)
	}
	editor := s.PatchInstall
	skipped := map[string]int{}
	total, resolved := 0, 0
	for _, definition := range catalog.Definitions {
		if definition.Type != "STRUCT" || definition.Install == nil ||
			definition.Install.Struct == nil {
			continue
		}
		total++
		table, err := editor.StructTable(definition)
		if err != nil {
			skipped[fault.CodeOf(err).ID]++
			continue
		}
		resolved++
		draft, err := editor.NewStructDraft(definition, 0)
		if err != nil {
			skipped[fault.CodeOf(err).ID]++
			continue
		}
		original := draft.Values()
		values := draft.Values()
		field := -1
		for position, value := range original {
			definition := table.Fields[position]
			changed := value ^ 1
			if draft.Set(position, changed) == nil {
				field = position
				break
			}
			_ = definition
		}
		if field < 0 {
			continue
		}
		values = draft.Values()
		before := s.Document.Snapshot()
		plan, err := editor.PlanStructWrite(draft)
		if err != nil {
			skipped[fault.CodeOf(err).ID]++
			continue
		}
		apply := editor.ApplyInstall
		if len(plan.Conflicts()) > 0 {
			apply = editor.ApplyAuthorizedInstall
		}
		if err := apply(plan); err != nil {
			skipped[fault.CodeOf(err).ID]++
			continue
		}
		after := s.Document.Snapshot()
		at := draft.Address()
		moves := plan.Moves()
		for index, move := range moves {
			if covered(moves[index+1:], move.Address) {
				continue
			}
			end := move.Address + move.Size
			if !bytes.Equal(move.After, after.Data[move.Address:end]) {
				t.Fatalf(
					"byte at 0x%X holds % X, planned % X",
					move.Address,
					after.Data[move.Address:end],
					move.After,
				)
			}
		}
		// Reopening the record reads the written value back.
		reopened, err := editor.NewStructDraft(definition, 0)
		if err != nil {
			t.Fatalf("reopen of the edited record: %v", err)
		}
		if got := reopened.Values()[field]; got != values[field] {
			t.Fatalf("field %d reads %X want %X", field, got, values[field])
		}
		reloaded := historyAndReopen(t, s, before)
		elsewhere, err := reloaded.PatchInstall.NewStructDraft(definition, 0)
		if err != nil {
			t.Fatalf("reopen of the saved record: %v", err)
		}
		if got := elsewhere.Values()[field]; got != values[field] {
			t.Fatalf(
				"saved field %d reads %X want %X",
				field,
				got,
				values[field],
			)
		}
		t.Logf(
			"edited record 0 of %s (table 0x%08X, %d×%d B, %d field(s)): field %d %X→%X, %d write(s), %d conflict(s); %d of %d definitions resolved; skipped %v",
			definition.Path,
			table.Start,
			table.Count,
			table.Size,
			len(table.Fields),
			field,
			original[field],
			values[field],
			len(moves),
			len(plan.Conflicts()),
			resolved,
			total,
			skipped,
		)
		_ = at
		return
	}
	t.Skipf(
		"no STRUCT definition resolves for %s: %d of %d resolved, skipped %v",
		s.Version(),
		resolved,
		total,
		skipped,
	)
}

// revertPatchInstall installs one bundled definition and reverts it from the record
// the editor keeps, which is the uninstall this build offers without an unmodified
// ROM.
func revertPatchInstall(t *testing.T, s *game.Session) {
	catalog, err := patch.Scan(patch.Bundled(), s.Version())
	if err != nil {
		t.Skipf("no bundled patch catalog for %s: %v", s.Version(), err)
	}
	editor := s.PatchInstall
	skipped := map[string]int{}
	for _, definition := range catalog.Definitions {
		if definition.Type != "BIN" || definition.Install == nil ||
			len(definition.Install.Operations) == 0 {
			continue
		}
		before := s.Document.Snapshot()
		status := catalog.Evaluate(before.Data, definition).Status
		if status == patch.StatusInstalled || status == patch.StatusConflict {
			continue
		}
		plan, err := editor.PlanBinInstall(definition)
		if err != nil {
			skipped[fault.CodeOf(err).ID]++
			continue
		}
		apply := editor.ApplyInstall
		if len(plan.Conflicts()) > 0 {
			apply = editor.ApplyAuthorizedInstall
		}
		if err := apply(plan); err != nil {
			skipped[fault.CodeOf(err).ID]++
			continue
		}
		records := editor.Records(definition)
		if len(records) == 0 {
			t.Fatalf("install of %s was not recorded", definition.Path)
		}
		// The record is written beside the ROM, so a later session lists the same
		// install and can revert it.
		if err := s.Document.Save(); err != nil {
			t.Fatal(err)
		}
		romPath := strings.TrimSuffix(
			s.InstallHistoryPath(),
			".patches.json",
		)
		elsewhere, err := game.Open(romPath)
		if err != nil {
			t.Fatalf("reopen with the install record: %v", err)
		}
		persisted := elsewhere.PatchInstall.Records(definition)
		if len(persisted) == 0 {
			t.Fatalf(
				"install of %s was not kept beside the ROM",
				definition.Path,
			)
		}
		records = persisted
		revert, err := editor.PlanUninstall(records[0])
		if errors.Is(err, patch.ErrUninstall) {
			// An install that only appended past the end has nothing to restore.
			continue
		}
		if err != nil {
			t.Fatalf("revert of %s: %v", definition.Path, err)
		}
		authorize := editor.ApplyInstall
		if len(revert.Conflicts()) > 0 {
			authorize = editor.ApplyAuthorizedInstall
		}
		if err := authorize(revert); err != nil {
			t.Fatalf("apply of the revert: %v", err)
		}
		after := s.Document.Snapshot()
		// Everything the install wrote inside the image is back to the bytes the
		// first write of that region replaced; appended bytes stay, because the
		// image cannot shrink.
		expected := map[int]byte{}
		for _, move := range records[0].Moves {
			if move.Appended {
				continue
			}
			for offset, value := range move.Before {
				if _, seen := expected[move.Address+offset]; !seen {
					expected[move.Address+offset] = value
				}
			}
		}
		for address, value := range expected {
			if after.Data[address] != value {
				t.Fatalf(
					"revert left %02X at 0x%X, install replaced %02X",
					after.Data[address],
					address,
					value,
				)
			}
		}
		t.Logf(
			"installed and reverted %s: %d write(s), %d revert write(s), %d appended byte(s)",
			definition.Path,
			len(records[0].Moves),
			len(revert.Moves()),
			len(after.Data)-len(before.Data),
		)
		return
	}
	t.Skipf("no BIN definition could be installed and reverted for %s: %v",
		s.Version(), skipped)
}
