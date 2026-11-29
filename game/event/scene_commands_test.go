package event_test

import (
	"bytes"
	"encoding/hex"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// These literal scenes follow the native catalogs independently of the schema:
// background conversation, recruitment, movement and an item reward.
func sceneFixture(
	t *testing.T,
	version string,
) (*testutil.FixtureBuilder, []byte, []byte) {
	t.Helper()
	var original, changed string
	switch version {
	case "FE8U", "FE8J":
		original = `21171000 20230000 4021060000000000 20171000 20123100
			201A0000 201B0100 201D0000 221B0000 20240000
			22340100 402F04000100050A 20300000 4005030001000000 20370100
			20143200 20160600 21140600 23171000 22171000 28020700 20020900 2137FFFF 20010000`
		changed = `21171000 20230000 4021060000000000 20171000 20123200
			201A0000 201B0100 201D0000 221B0000 20240000
			22340200 402FFFFF0100FF0A 20300000 4005030002000000 2037FDFF
			20143200 20160600 21140600 23171000 22171000 28020700 20020900 2137FFFF 20010000`
	case "FE7J":
		original = `8C001000 90000000 05000600 8D001000 76003100
			0D00000001000000 09000000 91000000
			630000000100000000000000 240000000100000005000A00 39000000
			5A0000000100000001000000
			77003200 7D000600 78000600 7A000400 8E001000 8F001000 250000000100000005000A0004000000 0A00000000000000`
		changed = `8C001000 90000000 05000600 8D001000 76003200
			0D00000001000000 09000000 91000000
			630000000200000000000000 2400000001000000FFFF0A00 39000000
			5A0000000100000002000000
			77003200 7D000600 78000600 7A000400 8E001000 8F001000 250000000100000005000A0004000000 0A00000000000000`
	case "FE7U":
		original = `8E001000 92000000 05000600 8F001000 78003100
			0D00000001000000 09000000 93000000
			650000000100000000000000 260000000100000005000A00 3B000000
			5C0000000100000001000000
			79003200 7F000600 7A000600 7C000400 90001000 91001000 270000000100000005000A0004000000 0A00000000000000`
		changed = `8E001000 92000000 05000600 8F001000 78003200
			0D00000001000000 09000000 93000000
			650000000200000000000000 2600000001000000FFFF0A00 3B000000
			5C0000000100000002000000
			79003200 7F000600 7A000600 7C000400 90001000 91001000 270000000100000005000A0004000000 0A00000000000000`
	case "FE6":
		original = `4300000010000000 47000000 0300000006000000 4400000010000000 3600000031000000
			0700000001000000 05000000 48000000
			2B0000000100000000000000 0F0000000100000005000A00 14000000
			270000000100000001000000
			3700000032000000 3C00000006000000 38000000 3900000004000000 4500000010000000 4600000010000000 0600000000000000`
		changed = `4300000010000000 47000000 0300000006000000 4400000010000000 3600000032000000
			0700000001000000 05000000 48000000
			2B0000000200000000000000 0F00000001000000FFFF0A00 14000000
			270000000100000002000000
			3700000032000000 3C00000006000000 38000000 3900000004000000 4500000010000000 4600000010000000 0600000000000000`
	default:
		t.Fatal("unsupported scene fixture version")
	}
	decode := func(source string) []byte {
		data, err := hex.DecodeString(strings.Join(strings.Fields(source), ""))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	prefix, changedPrefix, tail := cameraSceneParts(version)
	if version != "FE8J" && version != "FE8U" {
		// Native early return (1) leaves later labels searchable; END (0) does not.
		original = strings.TrimSuffix(original, "00000000") + "01000000"
		changed = strings.TrimSuffix(changed, "00000000") + "01000000"
	}
	f := testutil.NewScriptFixture(version)
	before := decode(prefix + original + tail)
	after := decode(changedPrefix + changed + tail)
	f.WriteAt(f.GetPosition("script_root"), before)
	return f, before, after
}

func sceneInstruction(
	t *testing.T,
	d *event.ScriptDraft,
	op event.ScriptOp,
) int {
	t.Helper()
	index := slices.IndexFunc(
		d.Instructions(),
		func(row event.ScriptInstruction) bool {
			return row.Op == op
		},
	)
	if index < 0 {
		t.Fatalf("scene has no %s", op)
	}
	return index
}

func TestScriptSceneWorkflow(t *testing.T) {
	for _, fixture := range testutil.Games() {
		t.Run(fixture.Name, func(t *testing.T) {
			f, _, changed := sceneFixture(t, fixture.Name)
			s := testutil.Open(t, f)
			site, root := f.GetPosition(
				"script_site",
			), f.GetPosition(
				"script_root",
			)
			before := s.Document.Snapshot()
			d, err := s.Events.NewScriptDraft(0, site)
			if err != nil {
				t.Fatal(err)
			}
			if !d.Complete() || !d.Relocatable() {
				t.Fatal("native scene must support structural editing")
			}
			set := func(op event.ScriptOp, field string, value int64) {
				t.Helper()
				if err := d.Set(
					sceneInstruction(t, d, op),
					field,
					value,
				); err != nil {
					t.Fatal(err)
				}
			}
			set(event.ScriptCameraUnit, event.ScriptCharacter, 2)
			switch fixture.Name {
			case "FE8J", "FE8U":
				set(event.ScriptCameraPosition, event.ScriptX, -1)
				set(event.ScriptCursorUnit, event.ScriptCharacter, -2)
				set(
					event.ScriptCheckUnitExists,
					event.ScriptCharacter,
					0,
				)
				set(
					event.ScriptCheckUnitAlive,
					event.ScriptCharacter,
					-3,
				)
				set(
					event.ScriptCheckUnitDeployed,
					event.ScriptCharacter,
					-2,
				)
				set(
					event.ScriptCheckUnitFaction,
					event.ScriptCharacter,
					-1,
				)
			default:
				x := int64(-1)
				if fixture.Name != "FE6" {
					x = 0xFF
				}
				set(event.ScriptCameraPosition, event.ScriptX, x)
				set(
					event.ScriptCursorFlashUnit,
					event.ScriptCharacter,
					2,
				)
				set(
					event.ScriptBranchNoAliveAlly,
					event.ScriptCharacter,
					3,
				)
			}
			set(event.ScriptMusic, event.ScriptSong, 0x32)
			set(event.ScriptJoinPlayer, event.ScriptCharacter, 2)
			set(event.ScriptMoveUnit, event.ScriptX, -1)
			if fixture.Name == "FE8U" || fixture.Name == "FE8J" {
				set(event.ScriptMoveUnit, event.ScriptSpeed, -1)
				rewardSlot := slices.IndexFunc(
					d.Instructions(),
					func(row event.ScriptInstruction) bool {
						return row.Op == event.ScriptSetSlot &&
							row.Raw[2] == 3
					},
				)
				if err := d.Set(
					rewardSlot,
					event.ScriptSlotValue,
					2,
				); err != nil {
					t.Fatal(err)
				}
				set(event.ScriptGiveItemSlot, event.ScriptCharacter, -3)
			} else {
				set(event.ScriptGiveItem, event.ScriptItem, 2)
			}
			plan, err := s.Events.PlanScriptEdit(d)
			if err != nil {
				t.Fatal(err)
			}
			if plan.Relocated() || len(plan.Uses()) < 2 ||
				!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatal(
					"parameter preview must preserve ROM and describe aliases",
				)
			}
			set(event.ScriptMusic, event.ScriptSong, 0x33)
			if err := s.Events.ApplyScriptEdit(plan); err != nil {
				t.Fatal(err)
			}
			expected := bytes.Clone(before.Data)
			copy(expected[root:], changed)
			if !bytes.Equal(expected, s.Document.Snapshot().Data) {
				t.Fatal("scene operand bytes or immutable plan")
			}
			if !s.Document.Undo() ||
				!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatal("scene undo")
			}
			if !s.Document.Redo() ||
				!bytes.Equal(expected, s.Document.Snapshot().Data) {
				t.Fatal("scene redo")
			}

			d, err = s.Events.NewScriptDraft(0, site)
			if err != nil {
				t.Fatal(err)
			}
			moveIndex := sceneInstruction(t, d, event.ScriptMoveUnit)
			if value, _ := d.Value(moveIndex, event.ScriptX); value != -1 {
				t.Fatal("signed destination was lost")
			}
			last := len(d.Instructions()) - 1
			if err := d.Insert(last, event.ScriptJoinNPC); err != nil {
				t.Fatal(err)
			}
			if err := d.Set(last, event.ScriptCharacter, 3); err != nil {
				t.Fatal(err)
			}
			// The fixed native bytes below cover each faction encoding, separately
			// from the parameter edits above and from the decoder used after saving.
			npc := []byte{
				0x23,
				0x34,
				3,
				0,
			}
			const endLength = 4
			switch fixture.Name {
			case "FE6":
				npc = []byte{
					0x2B,
					0,
					0,
					0,
					3,
					0,
					0,
					0,
					0x40,
					0,
					0,
					0,
				}
			case "FE7J":
				npc = []byte{
					0x63,
					0,
					0,
					0,
					3,
					0,
					0,
					0,
					0x40,
					0,
					0,
					0,
				}
			case "FE7U":
				npc = []byte{
					0x65,
					0,
					0,
					0,
					3,
					0,
					0,
					0,
					0x40,
					0,
					0,
					0,
				}
			}
			packed := bytes.Clone(changed[:len(changed)-endLength])
			packed = append(packed, npc...)
			packed = append(packed, changed[len(changed)-endLength:]...)
			plan, err = s.Events.PlanScriptEdit(d)
			if err != nil {
				t.Fatal(err)
			}
			if !plan.Relocated() {
				t.Fatal("scene insertion must append")
			}
			if err := s.Events.ApplyScriptEdit(plan); err != nil {
				t.Fatal(err)
			}
			after := s.Document.Snapshot()
			if !bytes.Equal(
				after.Data[plan.Destination():plan.Destination()+plan.Length()],
				packed,
			) {
				t.Fatal("relocated scene bytes")
			}
			preserved := bytes.Clone(after.Data[:len(expected)])
			copy(preserved[site:site+4], expected[site:site+4])
			if !bytes.Equal(preserved, expected) {
				t.Fatal(
					"relocation changed old resources or an independent reference",
				)
			}
			alias, err := s.Events.Script(0, f.GetPosition("script_alias_site"))
			if err != nil || alias.Entry.Address != root {
				t.Fatal("independent alias moved")
			}
			if !s.Document.Undo() ||
				!bytes.Equal(expected, s.Document.Snapshot().Data) {
				t.Fatal("structural scene undo")
			}
			if !s.Document.Redo() ||
				!bytes.Equal(after.Data, s.Document.Snapshot().Data) {
				t.Fatal("structural scene redo")
			}
			path := filepath.Join(t.TempDir(), "scene.gba")
			if err := s.Document.SaveAs(path, false); err != nil {
				t.Fatal(err)
			}
			reopened, err := game.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(after.Data, reopened.Document.Snapshot().Data) {
				t.Fatal("scene changed on save")
			}
			d, err = reopened.Events.NewScriptDraft(0, site)
			if err != nil {
				t.Fatal(err)
			}
			if err := d.Remove(
				sceneInstruction(t, d, event.ScriptJoinNPC),
			); err != nil {
				t.Fatal(err)
			}
			continued, err := reopened.Events.PlanScriptEdit(d)
			if err != nil {
				t.Fatal(err)
			}
			if err := reopened.Events.ApplyScriptEdit(continued); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(
				reopened.Document.Snapshot().Data[continued.Destination():continued.Destination()+continued.Length()],
				changed,
			) {
				t.Fatal("continued scene editing")
			}
		})
	}
}

func TestScriptSceneGuards(t *testing.T) {
	for _, fixture := range testutil.Games() {
		t.Run(fixture.Name, func(t *testing.T) {
			f, _, _ := sceneFixture(t, fixture.Name)
			s := testutil.Open(t, f)
			before := s.Document.Snapshot()
			d, err := s.Events.NewScriptDraft(0, f.GetPosition("script_site"))
			if err != nil {
				t.Fatal(err)
			}
			index := sceneInstruction(t, d, event.ScriptMoveUnit)
			rows := d.Instructions()
			for _, value := range []int64{
				-0x8001,
				0x8000,
			} {
				if err := d.Set(
					index,
					event.ScriptX,
					value,
				); !errors.Is(
					err,
					edit.ErrValue,
				) {
					t.Fatalf("out of range coordinate: %v", err)
				}
				if !bytes.Equal(rows[index].Raw, d.Instructions()[index].Raw) {
					t.Fatal("invalid draft edit changed bytes")
				}
			}
			fade := sceneInstruction(t, d, event.ScriptFadeToBlack)
			for _, speed := range []int64{
				0,
				0x8000,
				0xFFFF,
			} {
				if err := d.Set(
					fade,
					event.ScriptSpeed,
					speed,
				); !errors.Is(
					err,
					edit.ErrValue,
				) {
					t.Fatal(
						"zero or negative native fade speed must not create a stalled fade",
					)
				}
			}
			if err := d.Set(index, event.ScriptX, 4); err != nil {
				t.Fatal(err)
			}
			plan, err := s.Events.PlanScriptEdit(d)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Document.ApplyEdit(
				before.Revision,
				"external edit",
				rom.Edit{
					Size: len(before.Data),
					Changes: []rom.Change{
						{
							Offset: 0x100,
							Data: []byte{
								0x51,
							},
						},
					},
				},
			); err != nil {
				t.Fatal(err)
			}
			conflicted := s.Document.Snapshot()
			if err := s.Events.ApplyScriptEdit(
				plan,
			); !errors.Is(
				err,
				rom.ErrStale,
			) {
				t.Fatalf("stale scene preview: %v", err)
			}
			if !bytes.Equal(conflicted.Data, s.Document.Snapshot().Data) {
				t.Fatal("failed scene apply changed document")
			}
		})
	}
}

// Independent native fragments extend the conversation/recruitment fixture with
// focus effects and a conditional exit beyond its first terminator.
func cameraSceneParts(version string) (before, after, tail string) {
	switch version {
	case "FE8J", "FE8U":
		return `20330200 4005020000000000 400C09000C000200
			22330200 400C09000C000200 23330200 25330100
			2026050A 2826050A 21260100 29260100
			203B050A 213B0100 243B050A 253B0100 223B0000`,
			`20330000 4005020000000000 400C09000C000200
			2233FDFF 400C09000C000200 2333FEFF 2533FFFF
			2026FF0A 2826050A 21260200 29260100
			203B050A 213BFEFF 243B050A 253B0100 223B0000`,
			`20080900 223B0000 20010000`
	case "FE7J":
		return `440000000900000002000000 450000000900000002000000
			1D00050A 2000050A 1E000100
			6400000005000A00 6500000001000000 6600000005000A00 67000000`,
			`440000000900000003000000 450000000900000002000000
			1D00FF0A 2000050A 1E000200
			6400000005000A00 6500000002000000 6600000005000A00 67000000`,
			`4200000009000000 67000000 0A00000000000000`
	case "FE7U":
		return `460000000900000002000000 470000000900000002000000
			1F00050A 2200050A 20000100
			6600000005000A00 6700000001000000 6800000005000A00 69000000`,
			`460000000900000003000000 470000000900000002000000
			1F00FF0A 2200050A 20000200
			6600000005000A00 6700000002000000 6800000005000A00 69000000`,
			`4400000009000000 69000000 0A00000000000000`
	case "FE6":
		return `1D0000000900000002000000 1E0000000900000002000000
			0B00000005000A00 0C00000001000000
			2C00000005000A00 2D00000001000000 2E00000005000A00 2F000000`,
			`1D0000000900000003000000 1E0000000900000002000000
			0B000000FFFF0A00 0C00000002000000
			2C00000005000A00 2D00000002000000 2E00000005000A00 2F000000`,
			`1B00000009000000 2F000000 0600000000000000`
	}
	panic("unsupported scene version")
}

func TestScriptCameraConditionsAndStructure(t *testing.T) {
	for _, fixture := range testutil.Games() {
		t.Run(fixture.Name, func(t *testing.T) {
			f, original, _ := sceneFixture(t, fixture.Name)
			s := testutil.Open(t, f)
			site := f.GetPosition("script_site")
			before := s.Document.Snapshot()
			d, err := s.Events.NewScriptDraft(0, site)
			if err != nil {
				t.Fatal(err)
			}
			camera := sceneInstruction(t, d, event.ScriptCameraPosition)
			for _, value := range []int64{
				-0x8001,
				0x10000,
			} {
				if err := d.Set(
					camera,
					event.ScriptX,
					value,
				); !errors.Is(
					err,
					edit.ErrValue,
				) {
					t.Fatalf("coordinate range: %v", err)
				}
			}
			if d.Modified() {
				t.Fatal("invalid coordinates modified draft")
			}
			// The conditional exit must remain visible past the first end.
			label := sceneInstruction(t, d, event.ScriptLabel)
			if err := d.Remove(label); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Events.PlanScriptEdit(
				d,
			); !errors.Is(
				err,
				event.ErrScript,
			) {
				t.Fatalf("deleting a referenced label: %v", err)
			}
			if !bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatal("invalid branch plan wrote document")
			}
			d, err = s.Events.NewScriptDraft(0, site)
			if err != nil {
				t.Fatal(err)
			}
			branchOp := event.ScriptBranchNoAliveAlly
			conditionLength := 12
			cameraRaw := []byte{
				0x0C,
				0,
				0,
				0,
				4,
				0,
				0,
				0,
			}
			switch fixture.Name {
			case "FE8J", "FE8U":
				branchOp, conditionLength = event.ScriptCheckUnitExists, 4
				cameraRaw = []byte{
					0x21,
					0x26,
					4,
					0,
				}
			case "FE7J":
				cameraRaw = []byte{
					0x1E,
					0,
					4,
					0,
				}
			case "FE7U":
				cameraRaw = []byte{
					0x20,
					0,
					4,
					0,
				}
			}
			if err := d.Insert(0, branchOp); err != nil {
				t.Fatal(err)
			}
			if err := d.Set(0, event.ScriptCharacter, 2); err != nil {
				t.Fatal(err)
			}
			if branchOp == event.ScriptBranchNoAliveAlly {
				if err := d.Set(0, event.ScriptLabelID, 10); err != nil {
					t.Fatal(err)
				}
				if _, err := s.Events.PlanScriptEdit(
					d,
				); !errors.Is(
					err,
					event.ErrScript,
				) {
					t.Fatalf("new branch must validate its label: %v", err)
				}
				if err := d.Set(0, event.ScriptLabelID, 9); err != nil {
					t.Fatal(err)
				}
			}
			if err := d.Insert(1, event.ScriptCameraUnit); err != nil {
				t.Fatal(err)
			}
			if err := d.Set(1, event.ScriptCharacter, 3); err != nil {
				t.Fatal(err)
			}
			if err := d.Duplicate(1); err != nil {
				t.Fatal(err)
			}
			if err := d.Set(2, event.ScriptCharacter, 4); err != nil {
				t.Fatal(err)
			}
			if err := d.Move(2, 1); err != nil {
				t.Fatal(err)
			}
			if err := d.Remove(2); err != nil {
				t.Fatal(err)
			}
			plan, err := s.Events.PlanScriptEdit(d)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Events.ApplyScriptEdit(plan); err != nil {
				t.Fatal(err)
			}
			want := append(
				bytes.Clone(original[:conditionLength]),
				cameraRaw...)
			want = append(want, original...)
			data := s.Document.Snapshot().Data
			if !plan.Relocated() ||
				!bytes.Equal(
					data[plan.Destination():plan.Destination()+plan.Length()],
					want,
				) {
				t.Fatal(
					"insert/copy/reorder/delete changed native focus or condition encoding",
				)
			}
			if !s.Document.Undo() ||
				!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatal("focus structure did not undo atomically")
			}
		})
	}
}

func TestScriptUnitConditionFindsLaterDeployment(t *testing.T) {
	for _, fixture := range testutil.Games() {
		t.Run(fixture.Name, func(t *testing.T) {
			f, original, _ := sceneFixture(t, fixture.Name)
			endLength := 8
			load := []byte{
				0x12,
				0,
				0,
				0,
				0,
				0,
				0,
				0,
			}
			switch fixture.Name {
			case "FE8J", "FE8U":
				endLength, load = 4, []byte{
					0x40,
					0x2C,
					1,
					0,
					0,
					0,
					0,
					0,
				}
			case "FE7J":
				load[0] = 0x30
			case "FE7U":
				load[0] = 0x32
			}
			at := f.GetPosition("script_root") + len(original) - endLength
			f.WriteAt(at, append(load, original[len(original)-endLength:]...))
			f.WritePointer(at+4, f.GetPosition("objective_units"))
			s := testutil.Open(t, f)
			groups, err := s.Events.Deployments(0)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, group := range groups.Groups {
				if group.Pointer == at+4 {
					found = group.Err == nil && len(group.Units) > 0
				}
			}
			if !found {
				t.Fatal(
					"unit-condition branch hid deployment after an early end",
				)
			}
		})
	}
}

func TestScriptCameraWithOpaqueInstruction(t *testing.T) {
	for _, fixture := range testutil.Games() {
		t.Run(fixture.Name, func(t *testing.T) {
			f, original, _ := sceneFixture(t, fixture.Name)
			// Nonzero reserved operands do not become editable simply because
			// the same opcode has a confirmed zero-operand form.
			opaque := []byte{
				0x22,
				0x3B,
				0xA5,
				0x5A,
			}
			offset := 2
			switch fixture.Name {
			case "FE6":
				opaque, offset = []byte{
					0x2F,
					0,
					0xA5,
					0x5A,
				}, 4
			case "FE7J":
				opaque = []byte{
					0x67,
					0,
					0xA5,
					0x5A,
				}
			case "FE7U":
				opaque = []byte{
					0x69,
					0,
					0xA5,
					0x5A,
				}
			}
			f.WriteAt(f.GetPosition("script_root"), append(opaque, original...))
			s := testutil.Open(t, f)
			before := s.Document.Snapshot()
			d, err := s.Events.NewScriptDraft(0, f.GetPosition("script_site"))
			if err != nil {
				t.Fatal(err)
			}
			if !d.Complete() || d.Relocatable() ||
				d.Instructions()[0].Editable {
				t.Fatal("opaque instruction lost its editing boundary")
			}
			if err := d.Insert(
				0,
				event.ScriptCursorClear,
			); !errors.Is(
				err,
				event.ErrScriptStructure,
			) {
				t.Fatalf("opaque script insertion: %v", err)
			}
			index := sceneInstruction(t, d, event.ScriptCameraUnit)
			if err := d.Set(index, event.ScriptCharacter, 2); err != nil {
				t.Fatal(err)
			}
			plan, err := s.Events.PlanScriptEdit(d)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Events.ApplyScriptEdit(plan); err != nil {
				t.Fatal(err)
			}
			want := bytes.Clone(before.Data)
			want[d.Instructions()[index].Address+offset] = 2
			if plan.Relocated() ||
				!bytes.Equal(want, s.Document.Snapshot().Data) {
				t.Fatal(
					"camera operand edit changed opaque or neighboring bytes",
				)
			}
		})
	}
}
