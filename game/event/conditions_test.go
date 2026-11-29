package event_test

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image"
	"path/filepath"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/deployment"
	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

func TestAreaReinforcementWorkflow(t *testing.T) {
	for _, fixture := range testutil.Games() {
		t.Run(fixture.Name, func(t *testing.T) {
			f := testutil.NewAreaFixture(fixture.Name)
			s := testutil.Open(t, f)
			before := s.Document.Snapshot()
			native, err := s.Events.Conditions(0, event.AlwaysEvents)
			if err != nil {
				t.Fatal(err)
			}
			if native.Pointer != f.GetPosition("deploy_header")+12 ||
				len(native.Events) != 3 ||
				len(native.Events[1].Raw) != 12 ||
				native.Events[1].Area() != image.Rect(2, 3, 5, 7) ||
				len(native.Events[1].Groups) != 1 {
				t.Fatalf("fixed native area conditions: %+v", native)
			}
			d, err := s.Events.NewConditions(0, event.AlwaysEvents)
			if err != nil {
				t.Fatal(err)
			}
			for field, value := range map[string]int64{
				event.AreaX1: 7,
				event.AreaY1: 8,
				event.AreaX2: 2,
				event.AreaY2: 3,
			} {
				if err := d.Set(1, field, value); err != nil {
					t.Fatal(err)
				}
			}
			reversed := d.Events()[1].Area()
			if fixture.Name == "FE8U" || fixture.Name == "FE8J" {
				if reversed != image.Rect(2, 3, 8, 9) {
					t.Fatal("FE8 reversed endpoints lost")
				}
			} else if !reversed.Empty() {
				t.Fatal("reversed FE6/7 range must not trigger")
			}
			for field, value := range map[string]int64{
				event.AreaX1:    -3,
				event.AreaY1:    4,
				event.AreaX2:    6,
				event.AreaY2:    8,
				event.EventFlag: 0x29,
			} {
				if err := d.Set(1, field, value); err != nil {
					t.Fatal(err)
				}
			}
			if err := d.Add(s.Events); err != nil {
				t.Fatal(err)
			}
			added := len(d.Events()) - 1
			if err := d.Set(added, event.EventFlag, 0x2B); err != nil {
				t.Fatal(err)
			}
			for field, value := range map[string]int64{
				event.AreaX1: 1,
				event.AreaY1: 2,
				event.AreaX2: 3,
				event.AreaY2: 4,
			} {
				if err := d.Set(added, field, value); err != nil {
					t.Fatal(err)
				}
			}
			units := d.Deployment(added)
			for field, value := range map[string]int64{
				"deploy_character": 2,
				"deploy_class":     3,
				"deploy_level":     9,
				"deploy_start_x":   4,
				"deploy_start_y":   5,
				"deploy_end_x":     6,
				"deploy_end_y":     7,
				"deploy_item_1":    0x12,
			} {
				if err := units.Set(0, field, value); err != nil {
					t.Fatal(err)
				}
			}
			if err := units.Duplicate(0); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatal("draft mutated document")
			}
			plan, err := s.Events.PlanConditions(d)
			if err != nil {
				t.Fatal(err)
			}
			if plan.Before() != 3 || plan.After() != 4 ||
				len(plan.Uses()) != 2 {
				t.Fatal("shared header preview")
			}
			if err := d.Set(1, event.AreaX1, 99); err != nil {
				t.Fatal(err)
			}
			if err := units.Set(0, "deploy_level", 12); err != nil {
				t.Fatal(err)
			}
			if err := s.Events.ApplyConditions(plan); err != nil {
				t.Fatal(err)
			}
			result, err := s.Events.Conditions(0, event.AlwaysEvents)
			if err != nil {
				t.Fatal(err)
			}
			after := s.Document.Snapshot()
			expected := bytes.Clone(native.Events[1].Raw)
			expected[2], expected[3], expected[8], expected[9], expected[10], expected[11] = 0x29, 0, 0xFD, 4, 6, 8
			if !bytes.Equal(expected, result.Events[1].Raw) ||
				result.Events[1].Area() != image.Rect(-3, 4, 7, 9) {
				t.Fatal("signed bounds or immutable preview")
			}
			for _, i := range []int{
				0,
				2,
			} {
				if !bytes.Equal(native.Events[i].Raw, result.Events[i].Raw) {
					t.Fatal("non-area condition changed")
				}
			}
			condition := result.Events[added]
			if condition.Kind != 11 || condition.Flag != 0x2B ||
				condition.Area() != image.Rect(1, 2, 4, 5) ||
				len(condition.Groups) != 1 ||
				len(condition.Warnings) != 0 {
				t.Fatalf("new area event: %+v", condition)
			}
			group := condition.Groups[0]
			if group.Err != nil || len(group.Units) != 2 ||
				group.Units[0].Level != 9 ||
				group.Units[0].Faction != 2 ||
				group.Units[0].Start != image.Pt(4, 5) ||
				group.Units[0].End != image.Pt(6, 7) {
				t.Fatalf("area deployment: %+v", group)
			}
			literals := map[string]string{
				"FE8U": "402C0100000000002030000020010000",
				"FE8J": "402C0100000000002030000020010000",
				"FE7U": "32000000000000003B0000000A00000000000000",
				"FE7J": "3000000000000000390000000A00000000000000",
				"FE6":  "1200000000000000140000000600000000000000",
			}
			script, err := hex.DecodeString(literals[fixture.Name])
			if err != nil {
				t.Fatal(err)
			}
			actual := bytes.Clone(
				after.Data[condition.Script : condition.Script+len(script)],
			)
			clear(actual[4:8])
			if !bytes.Equal(actual, script) {
				t.Fatalf("native script literal: %X", actual)
			}
			prefix := bytes.Clone(after.Data[:len(before.Data)])
			copy(
				prefix[native.Pointer:native.Pointer+4],
				before.Data[native.Pointer:native.Pointer+4],
			)
			if !bytes.Equal(prefix, before.Data) {
				t.Fatal("unrelated pointer, turn table or old resource changed")
			}
			shared, err := s.Events.Conditions(1, event.AlwaysEvents)
			if err != nil || shared.Address != result.Address {
				t.Fatal("shared pointer not updated")
			}
			if !s.Document.Undo() ||
				!bytes.Equal(s.Document.Snapshot().Data, before.Data) {
				t.Fatal("atomic undo")
			}
			if !s.Document.Redo() ||
				!bytes.Equal(s.Document.Snapshot().Data, after.Data) {
				t.Fatal("atomic redo")
			}
			path := filepath.Join(t.TempDir(), "areas.gba")
			if err := s.Document.SaveAs(path, false); err != nil {
				t.Fatal(err)
			}
			reopened, err := game.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			deployed, err := reopened.Deployments.NewDraft(0, group.Pointer)
			if err != nil {
				t.Fatal(err)
			}
			if err := deployed.Set(0, "deploy_level", 10); err != nil {
				t.Fatal(err)
			}
			deployment, err := reopened.Deployments.Plan(deployed)
			if err != nil {
				t.Fatal(err)
			}
			if err := reopened.Deployments.Apply(deployment); err != nil {
				t.Fatal(err)
			}
			removal, err := reopened.Events.NewConditions(
				0,
				event.AlwaysEvents,
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := removal.Remove(added); err != nil {
				t.Fatal(err)
			}
			deletion, err := reopened.Events.PlanConditions(removal)
			if err != nil {
				t.Fatal(err)
			}
			if err := reopened.Events.ApplyConditions(deletion); err != nil {
				t.Fatal(err)
			}
			remaining, err := reopened.Events.Conditions(
				0,
				event.AlwaysEvents,
			)
			if err != nil || len(remaining.Events) != 3 ||
				remaining.Events[1].X1 != -3 {
				t.Fatal("reopened conditions or deletion")
			}
		})
	}
}

func TestAreaDraftIsolation(t *testing.T) {
	for _, name := range []string{
		"foreign document",
		"revision",
		"layout",
		"opaque",
		"signed bounds",
		"unknown table",
	} {
		t.Run(name, func(t *testing.T) {
			f := testutil.NewAreaFixture("FE8U")
			s := testutil.Open(t, f)
			d, err := s.Events.NewConditions(0, event.AlwaysEvents)
			if err != nil {
				t.Fatal(err)
			}
			if err := d.Add(s.Events); err != nil {
				t.Fatal(err)
			}
			plan, err := s.Events.PlanConditions(d)
			if err != nil {
				t.Fatal(err)
			}
			switch name {
			case "foreign document":
				s = testutil.Open(t, f)
			case "revision":
				if err := s.Records.Set(
					records.Units,
					[]int{
						1,
					},
					"base.hp",
					9,
				); err != nil {
					t.Fatal(err)
				}
			case "layout":
				if err := s.Records.UseLayout(
					records.Chapters,
					s.Records.Table(records.Chapters).Layout,
				); err != nil {
					t.Fatal(err)
				}
			case "opaque", "signed bounds":
				index, field, value := 1, event.AreaX1, int64(128)
				if name == "opaque" {
					index, value = 0, 1
				}
				raw := d.Events()[index].Raw
				if err := d.Set(
					index,
					field,
					value,
				); err == nil ||
					!bytes.Equal(raw, d.Events()[index].Raw) {
					t.Fatal("rejected edit mutated draft")
				}
				if err := d.Set(1, event.AreaY1, -129); err == nil {
					t.Fatal("signed underflow")
				}
				return
			case "unknown table":
				if _, err := s.Events.NewConditions(
					0,
					event.Table(255),
				); !errors.Is(
					err,
					event.ErrEventConditions,
				) {
					t.Fatal("unknown header slot accepted")
				}
				return
			}
			before := s.Document.Snapshot()
			if err := s.Events.ApplyConditions(
				plan,
			); !errors.Is(err, rom.ErrStale) ||
				!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatal("stale area edit changed document")
			}
		})
	}
}

func TestAreaChapterContext(t *testing.T) {
	for _, fixture := range testutil.Games() {
		t.Run(fixture.Name, func(t *testing.T) {
			f := testutil.NewAreaFixture(fixture.Name)
			const alias, manual = 0x244400, 0x244000
			header := f.GetPosition("deploy_header")
			raw := f.Bytes()
			f.WriteAt(alias, raw[header:header+80])
			f.WritePointer(f.GetPosition("deploy_list")+8, alias)
			f.WritePointer(f.GetPosition("deploy_list")+12, alias)
			s := testutil.Open(t, f)
			table := s.Records.Table(records.Chapters)
			chapter := table.Rows[0]
			f.WriteAt(manual, raw[chapter.Address:chapter.Address+table.Stride])
			offset := 116
			if fixture.Name == "FE7U" {
				offset = 120
			}
			if fixture.Name == "FE6" {
				offset = 58
			}
			f.WriteU8(manual+offset, 3)
			s = testutil.Open(t, f)
			d, err := s.Events.NewConditions(0, event.AlwaysEvents)
			if err != nil {
				t.Fatal(err)
			}
			if err := d.Set(1, event.AreaX1, 4); err != nil {
				t.Fatal(err)
			}
			plan, err := s.Events.PlanConditions(d)
			if err != nil {
				t.Fatal(err)
			}
			if len(plan.Uses()) != 1 || plan.Uses()[0] != 0 {
				t.Fatal("independent header alias counted as shared site")
			}
			if err := s.Events.ApplyConditions(plan); err != nil {
				t.Fatal(err)
			}
			old, err := s.Events.Conditions(1, event.AlwaysEvents)
			if err != nil || old.Address != f.GetPosition("area_table") ||
				old.Events[1].X1 != 2 {
				t.Fatal("independent pointer changed")
			}
			relocation, err := s.Records.PlanTableMove(records.Chapters, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Records.ApplyTableMove(relocation); err != nil {
				t.Fatal(err)
			}
			moved, err := s.Events.Conditions(0, event.AlwaysEvents)
			if err != nil || moved.Events[1].X1 != 4 {
				t.Fatal("chapter relocation lost area context")
			}
			if err := s.Records.UseLayout(
				records.Chapters,
				records.Layout{
					Address: manual,
					Stride:  table.Stride,
					Count:   1,
				},
			); err != nil {
				t.Fatal(err)
			}
			actual, err := s.Events.Conditions(0, event.AlwaysEvents)
			if err != nil || actual.Pointer != alias+12 ||
				actual.Events[1].X1 != 2 {
				t.Fatal("manual layout ignored")
			}
			d, err = s.Events.NewConditions(0, event.AlwaysEvents)
			if err != nil {
				t.Fatal(err)
			}
			if err := d.Add(s.Events); err != nil {
				t.Fatal(err)
			}
			p, err := s.Events.PlanConditions(d)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Events.ApplyConditions(p); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAreaResourceRecovery(t *testing.T) {
	for _, name := range []string{
		"empty pointer",
		"malformed terminator",
		"unterminated",
		"unresolved script",
		"table ownership",
		"script ownership",
		"units ownership",
		"path ownership",
		"last word terminator",
	} {
		t.Run(name, func(t *testing.T) {
			f := testutil.NewAreaFixture("FE8U")
			site := f.GetPosition("deploy_header") + 12
			at := f.GetPosition("area_table")
			switch name {
			case "empty pointer":
				f.WriteU32(site, 0)
			case "malformed terminator":
				f.WriteU32(at+36, 0x12340000)
			case "unterminated":
				for i := range 257 {
					f.WriteAt(
						at+i*12,
						[]byte{
							11,
							0,
							0,
							0,
							0,
							0,
							0,
							0,
							0,
							0,
							3,
							4,
						},
					)
				}
			case "unresolved script":
				f.WriteU32(at+16, 0xDEADBEEF)
			case "last word terminator":
				f.WritePointer(site, len(f.Bytes())-4)
			}
			s := testutil.Open(t, f)
			before := s.Document.Snapshot()
			d, err := s.Events.NewConditions(0, event.AlwaysEvents)
			if name == "malformed terminator" || name == "unterminated" {
				if !errors.Is(err, event.ErrEventConditions) ||
					!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
					t.Fatalf("malformed area table: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			owned := map[string]string{
				"table ownership":  "area_table",
				"script ownership": "area_script",
				"units ownership":  "area_units",
				"path ownership":   "area_path",
			}
			if key, ok := owned[name]; ok {
				start := f.GetPosition(key)
				_, err := s.Records.PlanTableMove(
					records.Items,
					[]romwrite.FreeRange{
						{
							Start:  start,
							End:    start + 0x100,
							Source: "area fixture ownership",
						},
					},
				)
				if !errors.Is(err, romwrite.ErrRange) ||
					!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
					t.Fatalf("live area resource reused: %v", err)
				}
				return
			}
			if name == "unresolved script" && len(d.Events()[1].Warnings) == 0 {
				t.Fatal("missing script warning")
			}
			if err := d.Add(s.Events); err != nil {
				t.Fatal(err)
			}
			plan, err := s.Events.PlanConditions(d)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Events.ApplyConditions(plan); err != nil {
				t.Fatal(err)
			}
			result, err := s.Events.Conditions(0, event.AlwaysEvents)
			if err != nil {
				t.Fatal(err)
			}
			if name == "empty pointer" || name == "last word terminator" {
				if len(result.Events) != 1 {
					t.Fatal("empty area table was not created")
				}
			} else if result.Events[1].Raw[4] != 0xEF {
				t.Fatal("unresolved script was rewritten")
			}
		})
	}
}

func TestReinforcementPathPlan(t *testing.T) {
	for _, version := range []string{
		"FE8U",
		"FE8J",
	} {
		t.Run(version, func(t *testing.T) {
			s := testutil.Open(t, testutil.NewAreaFixture(version))
			d, err := s.Events.NewConditions(0, event.TurnEvents)
			if err != nil {
				t.Fatal(err)
			}
			if err := d.Add(s.Events); err != nil {
				t.Fatal(err)
			}
			index := len(d.Events()) - 1
			units := d.Deployment(index)
			for range 2 {
				if err := units.AddPathStep(0); err != nil {
					t.Fatal(err)
				}
			}
			for field, value := range map[string]int64{
				deployment.MoveX:        4,
				deployment.MoveY:        5,
				deployment.MoveSyncUnit: 2,
				deployment.MoveDelay:    30,
			} {
				if err := units.SetPathField(0, 1, field, value); err != nil {
					t.Fatal(err)
				}
			}
			generation := units.Generation()
			plan, err := s.Events.PlanConditions(d)
			if err != nil {
				t.Fatal(err)
			}
			if err := units.SetPathField(
				0,
				1,
				deployment.MoveX,
				7,
			); err != nil {
				t.Fatal(err)
			}
			if generation == units.Generation() {
				t.Fatal("path edit did not change deployment generation")
			}
			if err := s.Events.ApplyConditions(plan); err != nil {
				t.Fatal(err)
			}
			events, err := s.Events.Conditions(0, event.TurnEvents)
			if err != nil {
				t.Fatal(err)
			}
			group := events.Events[index].Groups[0]
			if group.Units[0].End != image.Pt(4, 5) ||
				group.Units[0].MovementCount != 2 {
				t.Fatal("event plan path was mutable")
			}
			edit, err := s.Deployments.NewDraft(0, group.Pointer)
			if err != nil {
				t.Fatal(err)
			}
			if step := edit.Path(0)[1]; step.SyncUnit != 2 || step.Delay != 30 {
				t.Fatal("reinforcement REDA fields changed")
			}
		})
	}
}

func TestTurnReinforcementWorkflow(t *testing.T) {
	for _, fixture := range testutil.Games() {
		t.Run(fixture.Name, func(t *testing.T) {
			f := testutil.NewTurnFixture(fixture.Name)
			s := testutil.Open(t, f)
			before := s.Document.Snapshot()
			native, err := s.Events.Conditions(0, event.TurnEvents)
			if err != nil {
				t.Fatal(err)
			}
			index := 0
			if fixture.Name == "FE7U" || fixture.Name == "FE7J" {
				index = 1
			}
			condition := native.Events[index]
			if condition.Address != f.GetPosition("turn_condition") ||
				condition.Kind != 2 ||
				condition.Flag != 0x1234 ||
				condition.Start != 3 ||
				condition.End != 5 ||
				condition.Phase != 0x80 ||
				len(condition.Groups) != 1 {
				t.Fatalf("fixed condition: %+v", condition)
			}
			if index == 1 &&
				(len(native.Events[0].Raw) != 12 || len(condition.Raw) != 16 || condition.Route != 4) {
				t.Fatal("mixed FE7 record lengths or route")
			}
			d, err := s.Events.NewConditions(0, event.TurnEvents)
			if err != nil {
				t.Fatal(err)
			}
			for field, value := range map[string]int64{
				event.TurnStart: 7,
				event.TurnEnd:   0,
				event.TurnPhase: 0x40,
				event.EventFlag: 0x4321,
			} {
				if err := d.Set(index, field, value); err != nil {
					t.Fatal(err)
				}
			}
			if err := d.Add(s.Events); err != nil {
				t.Fatal(err)
			}
			added := len(d.Events()) - 1
			units := d.Deployment(added)
			if units == nil || units.Count() != 1 {
				t.Fatal("new row must own an editable deployment")
			}
			for field, value := range map[string]int64{
				"deploy_character": 2,
				"deploy_class":     3,
				"deploy_level":     9,
				"deploy_start_x":   4,
				"deploy_start_y":   5,
				"deploy_end_x":     6,
				"deploy_end_y":     7,
				"deploy_item_1":    0x12,
				"deploy_ai_4":      0xCC,
			} {
				if err := units.Set(0, field, value); err != nil {
					t.Fatal(err)
				}
			}
			if err := units.Duplicate(0); err != nil {
				t.Fatal(err)
			}
			if err := units.Add(); err != nil {
				t.Fatal(err)
			}
			if err := units.Remove(2); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatal("draft changed document")
			}
			plan, err := s.Events.PlanConditions(d)
			if err != nil {
				t.Fatal(err)
			}
			if plan.Before() != len(native.Events) ||
				plan.After() != len(native.Events)+1 ||
				len(plan.Uses()) != 2 {
				t.Fatalf("incorrect plan metadata: %+v", plan)
			}
			// Later draft changes cannot mutate the approved immutable payload.
			if err := d.Set(index, event.TurnStart, 99); err != nil {
				t.Fatal(err)
			}
			if err := units.Set(0, "deploy_level", 12); err != nil {
				t.Fatal(err)
			}
			if err := s.Events.ApplyConditions(plan); err != nil {
				t.Fatal(err)
			}
			after := s.Document.Snapshot()
			r, err := s.Events.Conditions(0, event.TurnEvents)
			if err != nil {
				t.Fatal(err)
			}
			if r.Address != plan.Destination() ||
				len(r.Events) != plan.After() {
				t.Fatal("new condition table")
			}
			got := r.Events[index]
			expected := bytes.Clone(condition.Raw)
			expected[2], expected[3], expected[8], expected[9], expected[10], expected[11] = 0x21, 0x43, 7, 0, 0x40, 0
			if !bytes.Equal(got.Raw, expected) {
				t.Fatalf("target fields: %X != %X", got.Raw, expected)
			}
			for i := range native.Events {
				if i != index &&
					!bytes.Equal(native.Events[i].Raw, r.Events[i].Raw) {
					t.Fatal("opaque or short native record changed")
				}
			}
			conditionEntry := r.Events[added]
			if conditionEntry.Start != 3 || conditionEntry.End != 0 ||
				conditionEntry.Phase != 0x80 ||
				len(conditionEntry.Groups) != 1 ||
				len(conditionEntry.Warnings) != 0 {
				t.Fatalf("generated event: %+v", conditionEntry)
			}
			group := conditionEntry.Groups[0]
			if group.Err != nil || len(group.Units) != 2 ||
				group.Units[0].Level != 9 ||
				group.Units[0].Faction != 2 ||
				group.Units[0].Start.X != 4 ||
				group.Units[0].End.Y != 7 {
				t.Fatalf("new deployment: %+v", group)
			}
			script := after.Data[conditionEntry.Script:group.Address]
			var expectedScript []byte
			switch fixture.Name {
			case "FE8U", "FE8J":
				expectedScript = []byte{
					0x40,
					0x2C,
					1,
					0,
					0,
					0,
					0,
					0,
					0x20,
					0x30,
					0,
					0,
					0x20,
					1,
					0,
					0,
				}
			case "FE7U":
				expectedScript = []byte{
					0x32,
					0,
					0,
					0,
					0,
					0,
					0,
					0,
					0x3B,
					0,
					0,
					0,
					0x0A,
					0,
					0,
					0,
					0,
					0,
					0,
					0,
				}
			case "FE7J":
				expectedScript = []byte{
					0x30,
					0,
					0,
					0,
					0,
					0,
					0,
					0,
					0x39,
					0,
					0,
					0,
					0x0A,
					0,
					0,
					0,
					0,
					0,
					0,
					0,
				}
			default:
				expectedScript = []byte{
					0x12,
					0,
					0,
					0,
					0,
					0,
					0,
					0,
					0x14,
					0,
					0,
					0,
					0x06,
					0,
					0,
					0,
					0,
					0,
					0,
					0,
				}
			}
			binary.LittleEndian.PutUint32(
				expectedScript[4:],
				testutil.PointerWord(group.Address),
			)
			if !bytes.Equal(script, expectedScript) {
				t.Fatalf(
					"literal load/wait/end script: %X != %X",
					script,
					expectedScript,
				)
			}
			preserved := bytes.Clone(after.Data[:len(before.Data)])
			copy(
				preserved[r.Pointer:r.Pointer+4],
				before.Data[r.Pointer:r.Pointer+4],
			)
			if !bytes.Equal(preserved, before.Data) {
				t.Fatal("old resources changed")
			}
			shared, err := s.Events.Conditions(1, event.TurnEvents)
			if err != nil || shared.Address != r.Address {
				t.Fatal("shared header did not follow selected pointer")
			}
			if !s.Document.Undo() ||
				!bytes.Equal(s.Document.Snapshot().Data, before.Data) {
				t.Fatal("atomic undo")
			}
			if !s.Document.Redo() ||
				!bytes.Equal(s.Document.Snapshot().Data, after.Data) {
				t.Fatal("atomic redo")
			}
			s.Refresh()
			output := filepath.Join(t.TempDir(), "turns.gba")
			if err := s.Document.SaveAs(output, false); err != nil {
				t.Fatal(err)
			}
			reopened, err := game.Open(output)
			if err != nil {
				t.Fatal(err)
			}
			reopenedTurns, err := reopened.Events.Conditions(
				0,
				event.TurnEvents,
			)
			if err != nil ||
				!bytes.Equal(
					reopenedTurns.Events[added].Raw,
					conditionEntry.Raw,
				) {
				t.Fatal("save/reopen lost event")
			}
			// The generated group's operand participates in ordinary deployment editing.
			unitDraft, err := reopened.Deployments.NewDraft(0, group.Pointer)
			if err != nil {
				t.Fatal(err)
			}
			if err := unitDraft.Set(0, "deploy_level", 10); err != nil {
				t.Fatal(err)
			}
			unitPlan, err := reopened.Deployments.Plan(unitDraft)
			if err != nil {
				t.Fatal(err)
			}
			if err := reopened.Deployments.Apply(unitPlan); err != nil {
				t.Fatal(err)
			}
			deleteDraft, err := reopened.Events.NewConditions(
				0,
				event.TurnEvents,
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := deleteDraft.Remove(added); err != nil {
				t.Fatal(err)
			}
			deletion, err := reopened.Events.PlanConditions(deleteDraft)
			if err != nil {
				t.Fatal(err)
			}
			if err := reopened.Events.ApplyConditions(deletion); err != nil {
				t.Fatal(err)
			}
			remaining, err := reopened.Events.Conditions(
				0,
				event.TurnEvents,
			)
			if err != nil || len(remaining.Events) != len(native.Events) {
				t.Fatal("remove reinforcement")
			}
		})
	}
}

func TestTurnDraftIsolation(t *testing.T) {
	for _, name := range []string{
		"foreign document",
		"revision",
		"layout",
		"capacity",
		"bad value",
		"opaque record",
	} {
		t.Run(name, func(t *testing.T) {
			f := testutil.NewTurnFixture("FE8U")
			s := testutil.Open(t, f)
			d, err := s.Events.NewConditions(0, event.TurnEvents)
			if err != nil {
				t.Fatal(err)
			}
			if err := d.Add(s.Events); err != nil {
				t.Fatal(err)
			}
			p, err := s.Events.PlanConditions(d)
			if err != nil {
				t.Fatal(err)
			}
			expected := error(rom.ErrStale)
			switch name {
			case "foreign document":
				s = testutil.Open(t, f)
			case "revision":
				if err := s.Records.Set(
					records.Units,
					[]int{
						1,
					},
					"base.hp",
					9,
				); err != nil {
					t.Fatal(err)
				}
			case "layout":
				table := s.Records.Table(records.Chapters)
				if err := s.Records.UseLayout(
					records.Chapters,
					table.Layout,
				); err != nil {
					t.Fatal(err)
				}
			case "capacity":
				snapshot := s.Document.Snapshot()
				if err := s.Document.ApplyEdit(
					snapshot.Revision,
					"capacity",
					rom.Edit{
						Size: rom.MaxSize,
					},
				); err != nil {
					t.Fatal(err)
				}
				s.Refresh()
				d, err = s.Events.NewConditions(0, event.TurnEvents)
				if err != nil {
					t.Fatal(err)
				}
				if err := d.Add(s.Events); err != nil {
					t.Fatal(err)
				}
				before := s.Document.Snapshot()
				_, err = s.Events.PlanConditions(d)
				if !errors.Is(err, romwrite.ErrCapacity) ||
					!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
					t.Fatalf("capacity failure: %v", err)
				}
				return
			case "bad value", "opaque record":
				index, field, value := 0, event.TurnStart, int64(256)
				if name == "opaque record" {
					index, value = 1, 3
				}
				raw := d.Events()[index].Raw
				if err := d.Set(
					index,
					field,
					value,
				); err == nil ||
					!bytes.Equal(raw, d.Events()[index].Raw) {
					t.Fatal("invalid field mutated draft")
				}
				return
			}
			before := s.Document.Snapshot()
			if err := s.Events.ApplyConditions(
				p,
			); !errors.Is(err, expected) ||
				!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatalf("stale edit: %v", err)
			}
		})
	}
}

func TestTurnChapterContext(t *testing.T) {
	for _, fixture := range testutil.Games() {
		t.Run(fixture.Name, func(t *testing.T) {
			f := testutil.NewTurnFixture(fixture.Name)
			const aliasHeader, manual = 0x244400, 0x244000
			header := f.GetPosition("deploy_header")
			raw := f.Bytes()
			f.WriteAt(aliasHeader, raw[header:header+80])
			f.WritePointer(f.GetPosition("deploy_list")+8, aliasHeader)
			s := testutil.Open(t, f)
			table := s.Records.Table(records.Chapters)
			chapter := table.Rows[0]
			current := f.Bytes()
			f.WriteAt(
				manual,
				current[chapter.Address:chapter.Address+table.Stride],
			)
			// The third event entry belongs to the copied manual chapter.
			f.WritePointer(f.GetPosition("deploy_list")+12, aliasHeader)
			eventOffset := 116
			if fixture.Name == "FE7U" {
				eventOffset = 120
			}
			if fixture.Name == "FE6" {
				eventOffset = 58
			}
			f.WriteU8(manual+eventOffset, 3)
			s = testutil.Open(t, f)
			d, err := s.Events.NewConditions(0, event.TurnEvents)
			if err != nil {
				t.Fatal(err)
			}
			index := 0
			if fixture.Name == "FE7U" || fixture.Name == "FE7J" {
				index = 1
			}
			if err := d.Set(index, event.TurnStart, 9); err != nil {
				t.Fatal(err)
			}
			plan, err := s.Events.PlanConditions(d)
			if err != nil {
				t.Fatal(err)
			}
			if len(plan.Uses()) != 1 || plan.Uses()[0] != 0 {
				t.Fatal("separate header alias treated as a shared edit target")
			}
			if err := s.Events.ApplyConditions(plan); err != nil {
				t.Fatal(err)
			}
			unchanged, err := s.Events.Conditions(1, event.TurnEvents)
			if err != nil ||
				unchanged.Address != f.GetPosition("deploy_turns") ||
				unchanged.Events[index].Start != 3 {
				t.Fatal("separate header alias changed")
			}
			move, err := s.Records.PlanTableMove(records.Chapters, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Records.ApplyTableMove(move); err != nil {
				t.Fatal(err)
			}
			relocated, err := s.Events.Conditions(0, event.TurnEvents)
			if err != nil || relocated.Events[index].Start != 9 {
				t.Fatal("chapter relocation lost turn context")
			}
			draft, err := s.Events.NewConditions(0, event.TurnEvents)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Records.UseLayout(
				records.Chapters,
				records.Layout{
					Address: manual,
					Stride:  table.Stride,
					Count:   1,
				},
			); err != nil {
				t.Fatal(err)
			}
			if draft.Current(s.Events) {
				t.Fatal("manual chapter layout did not invalidate draft")
			}
			manualTurns, err := s.Events.Conditions(0, event.TurnEvents)
			if err != nil || manualTurns.Pointer != aliasHeader ||
				manualTurns.Events[index].Start != 3 {
				t.Fatal(
					"manual chapter layout did not select its actual event header",
				)
			}
			manualDraft, err := s.Events.NewConditions(0, event.TurnEvents)
			if err != nil {
				t.Fatal(err)
			}
			if err := manualDraft.Add(s.Events); err != nil {
				t.Fatal(err)
			}
			manualPlan, err := s.Events.PlanConditions(manualDraft)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Events.ApplyConditions(manualPlan); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTurnResourceRecovery(t *testing.T) {
	for _, name := range []string{
		"empty pointer",
		"malformed terminator",
		"unterminated",
		"unresolved script",
		"declared table space",
		"declared script space",
		"declared units space",
	} {
		t.Run(name, func(t *testing.T) {
			f := testutil.NewTurnFixture("FE8U")
			header := f.GetPosition("deploy_header")
			switch name {
			case "empty pointer":
				f.WriteU32(header, 0)
			case "malformed terminator":
				f.WriteU32(f.GetPosition("turn_terminator"), 0x12340000)
			case "unterminated":
				for i := range 257 {
					f.WriteAt(
						f.GetPosition("deploy_turns")+i*12,
						[]byte{
							2,
							0,
							0,
							0,
							0,
							0,
							0,
							0,
							3,
							0,
							0x80,
							0,
						},
					)
				}
			case "unresolved script":
				f.WriteU32(f.GetPosition("turn_condition")+4, 0xDEADBEEF)
			}
			s := testutil.Open(t, f)
			before := s.Document.Snapshot()
			d, err := s.Events.NewConditions(0, event.TurnEvents)
			if name == "malformed terminator" || name == "unterminated" {
				if err == nil ||
					!errors.Is(err, event.ErrEventConditions) ||
					!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
					t.Fatalf("invalid condition table: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if name == "unresolved script" {
				if len(d.Events()[0].Warnings) == 0 {
					t.Fatal("unresolved script not diagnosed")
				}
				if err := d.Set(0, event.TurnStart, 7); err != nil {
					t.Fatal(err)
				}
			}
			if name == "declared table space" ||
				name == "declared script space" ||
				name == "declared units space" {
				at := f.GetPosition("deploy_turns")
				if name == "declared script space" {
					at = f.GetPosition("deploy_script")
				}
				if name == "declared units space" {
					at = f.GetPosition("deploy_units")
				}
				region := romwrite.Range{
					Start: at,
					End:   at + 0x100,
				}
				_, err := s.Records.PlanTableMove(
					records.Items,
					[]romwrite.FreeRange{
						{
							Range:  region,
							Source: "fixture ownership conflict",
						},
					},
				)
				if !errors.Is(err, romwrite.ErrRange) ||
					!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
					t.Fatalf("live event resource reused: %v", err)
				}
				return
			}
			if err := d.Add(s.Events); err != nil {
				t.Fatal(err)
			}
			plan, err := s.Events.PlanConditions(d)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Events.ApplyConditions(plan); err != nil {
				t.Fatal(err)
			}
			result, err := s.Events.Conditions(0, event.TurnEvents)
			if err != nil {
				t.Fatal(err)
			}
			if name == "empty pointer" && len(result.Events) != 1 {
				t.Fatal(
					"empty condition list did not accept a new reinforcement",
				)
			}
			if name == "unresolved script" &&
				(!bytes.Equal(result.Events[0].Raw[4:8], []byte{
					0xEF,
					0xBE,
					0xAD,
					0xDE,
				}) || result.Events[0].Start != 7) {
				t.Fatal(
					"unresolved script was rewritten or hid editable conditions",
				)
			}
		})
	}
}
