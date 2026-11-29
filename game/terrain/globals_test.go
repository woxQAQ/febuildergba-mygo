package terrain_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/terrain"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

func globalKinds(version string) []terrain.Kind {
	kinds := []terrain.Kind{
		terrain.Recovery,
		terrain.StatusRecovery,
		terrain.InfoDisplay,
	}
	if version != "FE6" {
		kinds = append(kinds, terrain.Ballista)
	}
	return kinds
}

func globalPositions(
	f *testutil.FixtureBuilder,
	kind terrain.Kind,
) (site, address int) {
	switch kind {
	case terrain.Recovery:
		return f.GetPosition(
				"terrain_recovery_site",
			), f.GetPosition(
				"terrain_recovery",
			)
	case terrain.StatusRecovery:
		return f.GetPosition(
				"terrain_status_site",
			), f.GetPosition(
				"terrain_status",
			)
	case terrain.InfoDisplay:
		return f.GetPosition("terrain_info_site"), f.GetPosition("terrain_info")
	case terrain.Ballista:
		return f.GetPosition(
				"terrain_ballista_site",
			), f.GetPosition(
				"terrain_ballista",
			)
	}
	return -1, -1
}

func TestSharedTerrainTableWorkflow(t *testing.T) {
	for _, version := range []string{
		"FE8U",
		"FE8J",
		"FE7U",
		"FE7J",
		"FE6",
	} {
		for _, kind := range globalKinds(version) {
			t.Run(version+"/"+string(kind), func(t *testing.T) {
				f := testutil.NewTerrainGlobalsFixture(version)
				count := 65
				if version == "FE6" {
					count = 51
				}
				site, address := globalPositions(f, kind)
				s := testutil.Open(t, f)
				before := s.Document.Snapshot()
				draft, err := s.Terrain.NewGlobalDraft(kind)
				if err != nil {
					t.Fatal(err)
				}
				values := draft.Values()
				if len(values) != count || values[0] != -1 ||
					values[2] != -2 || values[count-1] != -128 {
					t.Fatalf("shared table decode: %d values", len(values))
				}
				if err := draft.Set(count, 1); !errors.Is(err, edit.ErrValue) {
					t.Fatalf("out-of-range terrain id: %v", err)
				}
				if err := draft.Set(0, 128); !errors.Is(err, edit.ErrValue) {
					t.Fatalf("out-of-range value: %v", err)
				}
				if err := draft.Set(2, 50); err != nil {
					t.Fatal(err)
				}
				if !draft.Modified() {
					t.Fatal("edit did not mark the draft modified")
				}
				plan, err := s.Terrain.PlanGlobal(draft)
				if err != nil {
					t.Fatal(err)
				}
				if s.Document.State().Revision != before.Revision ||
					s.Document.State().Dirty {
					t.Fatal("preview changed document")
				}
				move := plan.Move()
				if move.Destination != len(before.Data) ||
					len(move.Changes) != 1 ||
					move.Changes[0] != (terrain.Change{
						Terrain: 2,
						Before:  -2,
						After:   50,
					}) {
					t.Fatalf("unexpected move: %+v", move)
				}
				if kind == terrain.InfoDisplay {
					if len(move.Shared) != 1 ||
						move.Shared[0].Class.ID != 1 ||
						move.Shared[0].Kind != terrain.Normal {
						t.Fatalf("shared class load missing: %+v", move.Shared)
					}
				} else if len(move.Shared) != 0 {
					t.Fatalf("unexpected shared loads: %+v", move.Shared)
				}
				if err := s.Terrain.ApplyGlobal(plan); err != nil {
					t.Fatal(err)
				}
				after := s.Document.Snapshot()
				if gba.Uint32(after.Data, site) !=
					testutil.PointerWord(move.Destination) {
					t.Fatal("shared table pointer not updated")
				}
				if !bytes.Equal(
					before.Data[address:address+count+4],
					after.Data[address:address+count+4],
				) {
					t.Fatal("old payload or its unknown tail changed")
				}
				want := bytes.Clone(before.Data[address : address+count])
				want[2] = 50
				if !bytes.Equal(
					want,
					after.Data[move.Destination:move.Destination+count],
				) {
					t.Fatal("new payload lost edits or original values")
				}
				if draft.Current(s.Terrain) {
					t.Fatal("applied draft retained an old stamp")
				}
				if !s.Document.Undo() ||
					!bytes.Equal(before.Data, s.Document.Snapshot().Data) ||
					!s.Document.Redo() ||
					!bytes.Equal(after.Data, s.Document.Snapshot().Data) {
					t.Fatal("shared table history")
				}
				if err := s.Document.Save(); err != nil {
					t.Fatal(err)
				}
				reopened, err := game.Open(s.Document.State().Path)
				if err != nil {
					t.Fatal(err)
				}
				reload, err := reopened.Terrain.NewGlobalDraft(kind)
				if err != nil {
					t.Fatal(err)
				}
				if got := reload.Values(); len(got) != count || got[2] != 50 {
					t.Fatal("saved shared table lost the edit")
				}
			})
		}
	}
}

func TestSharedTerrainTableRejectsUnavailableAndStale(t *testing.T) {
	f := testutil.NewTerrainGlobalsFixture("FE6")
	s := testutil.Open(t, f)
	if _, err := s.Terrain.NewGlobalDraft(
		terrain.Ballista,
	); !errors.Is(err, edit.ErrField) {
		t.Fatalf("FE6 offered a ballista table: %v", err)
	}
	draft, err := s.Terrain.NewGlobalDraft(terrain.Recovery)
	if err != nil {
		t.Fatal(err)
	}
	if err := draft.Set(0, 9); err != nil {
		t.Fatal(err)
	}
	plan, err := s.Terrain.PlanGlobal(draft)
	if err != nil {
		t.Fatal(err)
	}
	other := testutil.Open(t, testutil.NewTerrainGlobalsFixture("FE6"))
	if err := other.Terrain.ApplyGlobal(plan); !errors.Is(err, rom.ErrStale) ||
		other.Document.State().Dirty {
		t.Fatalf("foreign plan changed document: %v", err)
	}
	later, err := s.Terrain.NewGlobalDraft(terrain.StatusRecovery)
	if err != nil {
		t.Fatal(err)
	}
	if err := later.Set(1, 3); err != nil {
		t.Fatal(err)
	}
	bump, err := s.Terrain.PlanGlobal(later)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Terrain.ApplyGlobal(bump); err != nil {
		t.Fatal(err)
	}
	if err := s.Terrain.ApplyGlobal(plan); !errors.Is(err, rom.ErrStale) {
		t.Fatalf("stale plan after an edit: %v", err)
	}
}

func TestSharedTerrainTableEmptyAndDamaged(t *testing.T) {
	for _, scenario := range []string{
		"empty",
		"damaged",
	} {
		t.Run(scenario, func(t *testing.T) {
			f := testutil.NewTerrainGlobalsFixture("FE8U")
			site := f.GetPosition("terrain_recovery_site")
			if scenario == "empty" {
				f.WriteU32(site, 0)
			} else {
				f.WriteU32(site, 0x03000000)
			}
			s := testutil.Open(t, f)
			draft, err := s.Terrain.NewGlobalDraft(terrain.Recovery)
			if scenario == "damaged" {
				if err == nil {
					t.Fatal("damaged site produced a readable draft")
				}
				return
			}
			if err != nil || !draft.Empty() {
				t.Fatalf("empty table: %v", err)
			}
			if err := draft.Set(0, 1); !errors.Is(err, terrain.ErrTable) {
				t.Fatalf("empty table accepted a value: %v", err)
			}
			if _, err := s.Terrain.PlanGlobal(
				draft,
			); !errors.Is(err, edit.ErrValue) {
				t.Fatalf("unmodified empty draft planned an edit: %v", err)
			}
		})
	}
}

func TestSharedTerrainTableClaimsProtectNeighbors(t *testing.T) {
	f := testutil.NewTerrainGlobalsFixture("FE8U")
	at := f.GetPosition("terrain_recovery")
	s := testutil.Open(t, f)
	before, state := s.Document.Snapshot(), s.Document.State()
	if _, err := s.Records.PlanTableMove(records.Items, []romwrite.FreeRange{
		{
			Start:  at + 4,
			End:    at + 0x80,
			Source: "declared interval overlapping a shared terrain table",
		},
	}); !errors.Is(err, romwrite.ErrRange) {
		t.Fatalf("table move could overwrite a shared terrain table: %v", err)
	}
	if state != s.Document.State() ||
		!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
		t.Fatal("rejected move changed bytes or document history")
	}
}
