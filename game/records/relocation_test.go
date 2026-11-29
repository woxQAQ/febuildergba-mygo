package records_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

func TestTableMoves(t *testing.T) {
	for _, fixture := range testutil.Games() {
		for _, kind := range records.Kinds {
			t.Run(fixture.Name+"/"+string(kind), func(t *testing.T) {
				f := fixture.Build()
				// This pointer-shaped value is not a rule-confirmed reference.
				f.WritePointer(0x400, f.GetPosition(string(kind)+"_base"))
				s := testutil.Open(t, f)
				before := s.Document.Snapshot()
				table := *s.Records.Table(kind)
				move, err := s.Records.PlanTableMove(kind, nil)
				if err != nil {
					t.Fatal(err)
				}
				if s.Document.State().Revision != before.Revision ||
					s.Document.State().Dirty {
					t.Fatal("preview changed document")
				}
				if move.Destination() != len(before.Data) ||
					move.ReferenceCount() < 1 {
					t.Fatalf(
						"unexpected destination %X or reference count %d",
						move.Destination(),
						move.ReferenceCount(),
					)
				}
				wantLength := table.Count * table.Stride
				if kind != records.Units {
					wantLength += table.Stride // The stopping record must survive relocation.
				} else if fixture.Name == "FE6" {
					wantLength += table.Stride // Includes the hidden ID 0.
				}
				if move.Length() != wantLength {
					t.Fatalf(
						"copied length %d, want %d",
						move.Length(),
						wantLength,
					)
				}
				if err := s.Records.ApplyTableMove(move); err != nil {
					t.Fatal(err)
				}
				after := s.Document.Snapshot()
				if gba.Uint32(
					after.Data,
					table.Pointer,
				) != testutil.PointerWord(move.Destination()) {
					t.Fatal("table pointer not updated")
				}
				if !bytes.Equal(
					before.Data[0x400:0x404],
					after.Data[0x400:0x404],
				) ||
					!bytes.Equal(
						before.Data[move.Source():move.Source()+move.Length()],
						after.Data[move.Source():move.Source()+move.Length()],
					) ||
					!bytes.Equal(
						before.Data[move.Source():move.Source()+move.Length()],
						after.Data[move.Destination():move.Destination()+move.Length()],
					) {
					t.Fatal(
						"source or unselected pointer changed, or copied bytes differ",
					)
				}
				if !s.Document.Undo() || s.Document.State().CanUndo ||
					!bytes.Equal(before.Data, s.Document.Snapshot().Data) ||
					s.Document.State().Dirty {
					t.Fatal(
						"one undo did not restore complete document and length",
					)
				}
				s.Refresh()
				if s.Records.Table(kind).Address != table.Address ||
					!s.Document.Redo() {
					t.Fatal("undo interpretation or redo failed")
				}
				s.Refresh()
				if !bytes.Equal(after.Data, s.Document.Snapshot().Data) ||
					s.Records.Table(kind).Count != table.Count {
					t.Fatal("redo did not restore moved table")
				}
				if err := s.Document.Save(); err != nil {
					t.Fatal(err)
				}
				reopened, err := game.Open(s.Document.State().Path)
				if err != nil {
					t.Fatal(err)
				}
				if reopened.Records.Table(
					kind,
				).Address != s.Records.Table(
					kind,
				).Address ||
					reopened.Records.Table(kind).Count != table.Count {
					t.Fatal("saved table cannot be automatically located")
				}
				field := "base.hp"
				switch kind {
				case records.Items:
					field = "combat.might"
				case records.Chapters:
					field = "fog_level"
				}
				if err := reopened.Records.Set(
					kind,
					[]int{
						table.FirstID,
					},
					field,
					23,
				); err != nil {
					t.Fatal(err)
				}
				if got, err := reopened.Records.Value(
					kind,
					table.FirstID,
					field,
				); err != nil ||
					got != 23 {
					t.Fatalf("moved record edit: %d, %v", got, err)
				}
			})
		}
	}
}

func TestTableMoveRejectsStaleOrForeignPreview(t *testing.T) {
	s := testutil.Open(t, testutil.NewMinimalFE8U())
	move, err := s.Records.PlanTableMove(records.Items, nil)
	if err != nil {
		t.Fatal(err)
	}
	other := testutil.Open(t, testutil.NewMinimalFE8U())
	if err := other.Records.ApplyTableMove(
		move,
	); !errors.Is(err, rom.ErrStale) ||
		other.Document.State().Dirty {
		t.Fatalf("foreign preview: %v", err)
	}
	if err := s.Records.Set(
		records.Items,
		[]int{
			0,
		},
		"combat.might",
		12,
	); err != nil {
		t.Fatal(err)
	}
	stable := s.Document.Snapshot()
	if err := s.Records.ApplyTableMove(
		move,
	); !errors.Is(err, rom.ErrStale) ||
		!bytes.Equal(stable.Data, s.Document.Snapshot().Data) {
		t.Fatalf("stale preview changed document: %v", err)
	}
	move, err = s.Records.PlanTableMove(records.Items, nil)
	if err != nil {
		t.Fatal(err)
	}
	table := s.Records.Table(records.Items)
	if err := s.Records.UseLayout(records.Items, table.Layout); err != nil {
		t.Fatal(err)
	}
	if err := s.Records.ApplyTableMove(
		move,
	); !errors.Is(
		err,
		edit.ErrLayout,
	) {
		t.Fatalf("manual interpretation accepted old preview: %v", err)
	}
	if _, err := s.Records.PlanTableMove(
		records.Items,
		nil,
	); !errors.Is(
		err,
		edit.ErrLayout,
	) {
		t.Fatalf("manual layout produced automatic move: %v", err)
	}
}

func TestTableMoveUsesDeclaredSpace(t *testing.T) {
	s := testutil.Open(t, testutil.NewMinimalFE8U())
	available := romwrite.Range{
		Start: 0x400000,
		End:   0x401000,
	}
	free := []romwrite.FreeRange{
		{
			Range:  available,
			Source: "explicitly reserved test interval",
		},
	}
	move, err := s.Records.PlanTableMove(records.Items, free)
	if err != nil {
		t.Fatal(err)
	}
	originalSize := s.Document.State().Size
	if move.Destination() != free[0].Start || move.Size() != originalSize {
		t.Fatal("declared range was not used")
	}
	if err := s.Records.ApplyTableMove(move); err != nil {
		t.Fatal(err)
	}
	if s.Records.Table(records.Items).Address != free[0].Start ||
		s.Document.State().Size != originalSize {
		t.Fatal("relocation did not use declared range")
	}
	free[0].Start, free[0].End = s.Records.Table(
		records.Units,
	).Address, s.Records.Table(
		records.Units,
	).Address+52
	if _, err := s.Records.PlanTableMove(
		records.Items,
		free,
	); !errors.Is(
		err,
		romwrite.ErrRange,
	) {
		t.Fatalf("overlapping known table: %v", err)
	}
}

func TestTableMoveInterpretationLifecycle(t *testing.T) {
	for _, version := range testutil.Games() {
		t.Run(version.Name, func(t *testing.T) {
			for _, reuse := range []bool{
				false,
				true,
			} {
				name := "append-other-layout"
				var free []romwrite.FreeRange
				if reuse {
					name = "reuse-other-layout"
					free = []romwrite.FreeRange{
						{
							Start:  0x400000,
							End:    0x401000,
							Source: "reserved fixture interval",
						},
					}
				}
				t.Run(name, func(t *testing.T) {
					s := testutil.Open(t, version.Build())
					move, err := s.Records.PlanTableMove(records.Items, free)
					if err != nil {
						t.Fatal(err)
					}
					layout := s.Records.Table(records.Units).Layout
					layout.Address, layout.Count = 0x400000, 1
					if reuse {
						layout.Address = move.Destination()
					}
					if err := s.Records.UseLayout(
						records.Units,
						layout,
					); err != nil {
						t.Fatal(err)
					}
					before, state := s.Document.Snapshot(), s.Document.State()
					if err := s.Records.ApplyTableMove(
						move,
					); !errors.Is(
						err,
						rom.ErrStale,
					) {
						t.Fatalf(
							"changed interpretation accepted an old move: %v",
							err,
						)
					}
					if s.Document.State() != state ||
						!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
						t.Fatal("rejected move changed bytes or document state")
					}
					if reuse {
						if _, err := s.Records.PlanTableMove(
							records.Items,
							free,
						); !errors.Is(
							err,
							romwrite.ErrRange,
						) {
							t.Fatalf(
								"new plan reused the manual table: %v",
								err,
							)
						}
					}
				})
			}
			t.Run("restore-same-interpretation", func(t *testing.T) {
				s := testutil.Open(t, version.Build())
				before := s.Document.Snapshot()
				move, err := s.Records.PlanTableMove(records.Items, nil)
				if err != nil {
					t.Fatal(err)
				}
				layout := s.Records.Table(records.Units).Layout
				layout.Address, layout.Count = 0x400000, 1
				if err := s.Records.UseLayout(
					records.Units,
					layout,
				); err != nil {
					t.Fatal(err)
				}
				s.Records.UseAutomaticLayout(records.Units)
				if err := s.Records.ApplyTableMove(move); err != nil {
					t.Fatal(err)
				}
				after := s.Document.Snapshot()
				if len(after.Data) <= len(before.Data) ||
					!s.Document.Undo() || !bytes.Equal(before.Data, s.Document.Snapshot().Data) ||
					s.Document.State().CanUndo || s.Document.State().Dirty ||
					!s.Document.Redo() || !bytes.Equal(after.Data, s.Document.Snapshot().Data) {
					t.Fatal("restored interpretation lost atomic move history")
				}
			})
			t.Run("undo-does-not-revive", func(t *testing.T) {
				s := testutil.Open(t, version.Build())
				move, err := s.Records.PlanTableMove(records.Items, nil)
				if err != nil {
					t.Fatal(err)
				}
				if err := s.Records.Set(
					records.Items,
					[]int{
						0,
					},
					"combat.might",
					42,
				); err != nil {
					t.Fatal(err)
				}
				if !s.Document.Undo() {
					t.Fatal("undo unavailable")
				}
				s.Refresh()
				before, state := s.Document.Snapshot(), s.Document.State()
				if err := s.Records.ApplyTableMove(
					move,
				); !errors.Is(
					err,
					rom.ErrStale,
				) {
					t.Fatalf("undo revived an old move: %v", err)
				}
				if s.Document.State() != state ||
					!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
					t.Fatal("rejected move changed restored bytes or history")
				}
			})
		})
	}
}

func TestTableGrows(t *testing.T) {
	for _, fixture := range testutil.Games() {
		for _, kind := range []records.Kind{
			records.Items,
			records.Chapters,
		} {
			t.Run(fixture.Name+"/"+string(kind), func(t *testing.T) {
				f := fixture.Build()
				tableBase := f.GetPosition(string(kind) + "_base")
				stride := 36
				if kind == records.Chapters {
					stride = map[string]int{
						"FE8U": 148,
						"FE8J": 148,
						"FE7U": 152,
						"FE7J": 148,
						"FE6":  68,
					}[fixture.Name]
				}
				if kind == records.Items && fixture.Name == "FE6" {
					stride = 32
				}
				terminator := tableBase + 2*stride
				// A confirmed pointer into the extent follows the moved
				// target; an unrecognized byte in the stopping record is
				// preserved.
				fixupSite, fixupTarget := tableBase+stride+12, terminator
				if kind == records.Chapters {
					fixupSite, fixupTarget = tableBase+stride, tableBase
				}
				f.WritePointer(fixupSite, fixupTarget)
				f.WriteU8(terminator+20, 0xAA)
				// This pointer-shaped value is not a rule-confirmed reference.
				f.WritePointer(0x400, tableBase)
				s := testutil.Open(t, f)
				before := s.Document.Snapshot()
				table := *s.Records.Table(kind)
				target := table.Count + 3
				grow, err := s.Records.PlanTableGrow(kind, target)
				if err != nil {
					t.Fatal(err)
				}
				if s.Document.State().Revision != before.Revision ||
					s.Document.State().Dirty {
					t.Fatal("preview changed document")
				}
				if grow.Destination() != len(before.Data) ||
					grow.ReferenceCount() < 1 ||
					grow.Count() != target {
					t.Fatalf(
						"unexpected destination %X, reference count %d or count %d",
						grow.Destination(),
						grow.ReferenceCount(),
						grow.Count(),
					)
				}
				if grow.Length() != (target+1)*stride {
					t.Fatalf(
						"grown length %d, want %d",
						grow.Length(),
						(target+1)*stride,
					)
				}
				if err := s.Records.ApplyTableGrow(grow); err != nil {
					t.Fatal(err)
				}
				after := s.Document.Snapshot()
				destination := grow.Destination()
				if gba.Uint32(
					after.Data,
					table.Pointer,
				) != testutil.PointerWord(destination) {
					t.Fatal("table pointer not updated")
				}
				sourceLength := grow.Length() - 3*stride
				if !bytes.Equal(
					before.Data[0x400:0x404],
					after.Data[0x400:0x404],
				) ||
					!bytes.Equal(
						before.Data[grow.Source():grow.Source()+sourceLength],
						after.Data[grow.Source():grow.Source()+sourceLength],
					) {
					t.Fatal("source or unselected pointer changed")
				}
				if !bytes.Equal(
					before.Data[grow.Source():grow.Source()+stride],
					after.Data[destination:destination+stride],
				) {
					t.Fatal("first record changed in the grown image")
				}
				// The second record's internal pointer follows the moved
				// target; its other bytes stay unchanged.
				oldRecord := bytes.Clone(
					before.Data[grow.Source()+stride : grow.Source()+2*stride],
				)
				movedRecord := after.Data[destination+stride : destination+2*stride]
				at := fixupSite - (grow.Source() + stride)
				copy(oldRecord[at:at+4], movedRecord[at:at+4])
				if !bytes.Equal(oldRecord, movedRecord) {
					t.Fatal(
						"copied record changed beyond its confirmed pointer",
					)
				}
				template := before.Data[table.Address : table.Address+stride]
				for i := range 3 {
					added := after.Data[destination+(2+i)*stride:]
					if !bytes.Equal(template, added[:stride]) {
						t.Fatalf(
							"added record %d does not copy the first record",
							i,
						)
					}
				}
				stopping := after.Data[destination+target*stride:]
				if !bytes.Equal(
					before.Data[terminator:terminator+stride],
					stopping[:stride],
				) ||
					stopping[20] != 0xAA ||
					after.Data[terminator+20] != 0xAA {
					t.Fatal(
						"stopping record or its unknown bytes not preserved",
					)
				}
				shift := 0
				if fixupTarget == terminator {
					shift = 3 * stride
				}
				wantFixup := testutil.PointerWord(
					destination + (fixupTarget - grow.Source()) + shift,
				)
				if got := gba.Uint32(
					after.Data,
					destination+stride+(fixupSite-tableBase-stride),
				); got != wantFixup {
					t.Fatalf(
						"internal pointer: got %08X, want %08X",
						got,
						wantFixup,
					)
				}
				if got := s.Records.Table(kind).Count; got != target {
					t.Fatalf("grown record count %d, want %d", got, target)
				}
				if !s.Document.Undo() ||
					!bytes.Equal(before.Data, s.Document.Snapshot().Data) ||
					s.Document.State().Dirty {
					t.Fatal("undo did not restore complete document and length")
				}
				s.Refresh()
				if s.Records.Table(kind).Address != table.Address ||
					!s.Document.Redo() {
					t.Fatal("undo interpretation or redo failed")
				}
				s.Refresh()
				if s.Records.Table(kind).Count != target {
					t.Fatal("redo did not restore grown table")
				}
				if err := s.Document.Save(); err != nil {
					t.Fatal(err)
				}
				reopened, err := game.Open(s.Document.State().Path)
				if err != nil {
					t.Fatal(err)
				}
				grown := reopened.Records.Table(kind)
				if grown.Address != destination ||
					grown.Count != target {
					t.Fatal("saved table cannot be automatically located")
				}
				field := "combat.might"
				if kind == records.Chapters {
					field = "fog_level"
				}
				if err := reopened.Records.Set(
					kind,
					[]int{
						target - 1,
					},
					field,
					23,
				); err != nil {
					t.Fatal(err)
				}
				if got, err := reopened.Records.Value(
					kind,
					target-1,
					field,
				); err != nil || got != 23 {
					t.Fatalf("grown record edit: %d, %v", got, err)
				}
			})
		}
	}
}

func TestTableGrowRejectsStaleOrForeignPreview(t *testing.T) {
	s := testutil.Open(t, testutil.NewMinimalFE8U())
	grow, err := s.Records.PlanTableGrow(records.Items, 4)
	if err != nil {
		t.Fatal(err)
	}
	other := testutil.Open(t, testutil.NewMinimalFE8U())
	if err := other.Records.ApplyTableGrow(
		grow,
	); !errors.Is(err, rom.ErrStale) ||
		other.Document.State().Dirty {
		t.Fatalf("foreign preview: %v", err)
	}
	if err := s.Records.Set(
		records.Items,
		[]int{
			0,
		},
		"combat.might",
		12,
	); err != nil {
		t.Fatal(err)
	}
	stable := s.Document.Snapshot()
	if err := s.Records.ApplyTableGrow(
		grow,
	); !errors.Is(err, rom.ErrStale) ||
		!bytes.Equal(stable.Data, s.Document.Snapshot().Data) {
		t.Fatalf("stale preview changed document: %v", err)
	}
	grow, err = s.Records.PlanTableGrow(records.Items, 4)
	if err != nil {
		t.Fatal(err)
	}
	table := s.Records.Table(records.Items)
	if err := s.Records.UseLayout(records.Items, table.Layout); err != nil {
		t.Fatal(err)
	}
	if err := s.Records.ApplyTableGrow(
		grow,
	); !errors.Is(
		err,
		edit.ErrLayout,
	) {
		t.Fatalf("manual interpretation accepted old preview: %v", err)
	}
	if _, err := s.Records.PlanTableGrow(
		records.Items,
		4,
	); !errors.Is(
		err,
		edit.ErrLayout,
	) {
		t.Fatalf("manual layout produced automatic growth: %v", err)
	}
}

func TestTableGrowLimits(t *testing.T) {
	s := testutil.Open(t, testutil.NewMinimalFE8U())
	for kind, want := range map[records.Kind]int{
		records.Units:    0,
		records.Classes:  0,
		records.Items:    256,
		records.Chapters: 255,
	} {
		if got := s.Records.GrowLimit(kind); got != want {
			t.Fatalf("grow limit %s: %d, want %d", kind, got, want)
		}
	}
	for _, kind := range []records.Kind{
		records.Units,
		records.Classes,
	} {
		if _, err := s.Records.PlanTableGrow(kind, 10); !errors.Is(
			err,
			records.ErrGrowUnsupported,
		) {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	items := s.Records.Table(records.Items)
	if _, err := s.Records.PlanTableGrow(
		records.Items,
		items.Count,
	); !errors.Is(err, edit.ErrValue) {
		t.Fatalf("same count: %v", err)
	}
	if _, err := s.Records.PlanTableGrow(
		records.Items,
		257,
	); !errors.Is(err, edit.ErrValue) {
		t.Fatalf("beyond limit: %v", err)
	}
	if _, err := s.Records.PlanTableGrow(
		records.Chapters,
		256,
	); !errors.Is(err, edit.ErrValue) {
		t.Fatalf("chapters beyond limit: %v", err)
	}
	grow, err := s.Records.PlanTableGrow(records.Chapters, 255)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Records.ApplyTableGrow(grow); err != nil {
		t.Fatal(err)
	}
	if got := s.Records.Table(records.Chapters).Count; got != 255 {
		t.Fatalf("grown count %d, want 255", got)
	}
	if !s.Document.Undo() || s.Document.State().Dirty {
		t.Fatal("undo did not restore original length")
	}
}
