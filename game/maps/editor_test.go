package maps_test

import (
	"bytes"
	"errors"
	"image"
	"reflect"
	"slices"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/chapter"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/maps"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

func TestMapEditingWorkflow(t *testing.T) {
	for _, version := range []string{
		"FE6",
		"FE7J",
		"FE7U",
		"FE8J",
		"FE8U",
	} {
		t.Run(version, func(t *testing.T) {
			f := testutil.NewMapFixture(version)
			stride := 148
			if version == "FE6" {
				stride = 68
			}
			if version == "FE7U" {
				stride = 152
			}
			base, source := f.GetPosition(
				"chapters",
			), f.GetPosition(
				"map_layout",
			)
			f.WriteAt(base+stride*2, f.Bytes()[base:base+stride])
			f.WritePointer(f.GetPosition("map_layout_list")+6*4, source)
			// Independent literal stream: two cells and four uninterpreted bytes.
			f.WriteAt(
				source,
				[]byte{
					0x10,
					10,
					0,
					0,
					0,
					2,
					1,
					0,
					0,
					4,
					0,
					0xA5,
					0x5A,
					0,
					0xC3,
					0x7E,
				},
			)
			s := testutil.Open(t, f)
			before := s.Document.Snapshot()
			d, err := s.Maps.NewDraft(0)
			if err != nil {
				t.Fatal(err)
			}
			set, err := d.Tileset()
			if err != nil || len(set.Cells) < 2 ||
				set.Cells[1] != (maps.Cell{
					Tile:    4,
					Terrain: 0x21,
				}) {
				t.Fatal("native tileset choices", err)
			}
			if err = d.Stroke([]image.Point{
				{
					X: 0,
				},
				{
					X: 1,
				},
			}, 4); err != nil {
				t.Fatal(err)
			}
			if !d.Undo() || d.Modified() || !d.Redo() {
				t.Fatal("one stroke must be one draft operation")
			}
			plan, err := s.Maps.Plan(d)
			if err != nil {
				t.Fatal(err)
			}
			if plan.ChangedCells() != 1 || plan.Source() != source ||
				plan.Destination() != len(before.Data) {
				t.Fatal("wrong map allocation or changed cell count")
			}
			uses := plan.Uses()
			if len(uses) != 3 || !uses[0].Updated || uses[1].Updated ||
				!uses[2].Updated {
				t.Fatal("shared and independent entries", uses)
			}
			uses[0].Updated = false
			if !plan.Uses()[0].Updated {
				t.Fatal("mutable preview ownership")
			}
			if err = d.Fill(image.Rect(0, 0, 2, 1), 0); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before.Data, s.Document.Snapshot().Data) ||
				s.Document.State().Dirty {
				t.Fatal("draft or preview wrote ROM")
			}
			if err = s.Maps.Apply(plan); err != nil {
				t.Fatal(err)
			}
			after := s.Document.Snapshot()
			at, valid := gba.Pointer(after.Data, plan.Pointer())
			if !valid || at != plan.Destination() ||
				len(after.Data) != at+plan.Length() {
				t.Fatal("pointer and file length were not committed together")
			}
			decoded, err := gba.DecompressLZ77(after.Data[at:], 3074)
			if err != nil ||
				!bytes.Equal(
					decoded,
					[]byte{
						2,
						1,
						4,
						0,
						4,
						0,
						0xA5,
						0x5A,
						0xC3,
						0x7E,
					},
				) {
				t.Fatal("mutable plan or lost unknown tail", decoded, err)
			}
			preserved := bytes.Clone(after.Data[:len(before.Data)])
			copy(
				preserved[plan.Pointer():plan.Pointer()+4],
				before.Data[plan.Pointer():plan.Pointer()+4],
			)
			if !bytes.Equal(preserved, before.Data) {
				t.Fatal(
					"map edit touched old resources or independent references",
				)
			}
			for _, chapter := range []int{
				0,
				1,
				2,
			} {
				preview, readErr := s.Maps.Read(chapter)
				want := uint16(4)
				if chapter == 1 {
					want = 0
				}
				if readErr != nil || preview.Cells[0].Tile != want {
					t.Fatal("wrong shared chapter result", chapter, readErr)
				}
			}
			if !s.Document.Undo() ||
				!bytes.Equal(before.Data, s.Document.Snapshot().Data) ||
				!s.Document.Redo() ||
				!bytes.Equal(after.Data, s.Document.Snapshot().Data) {
				t.Fatal("map document history")
			}
			if err = s.Document.Save(); err != nil {
				t.Fatal(err)
			}
			reopened, err := game.Open(s.Document.State().Path)
			if err != nil {
				t.Fatal(err)
			}
			next, err := reopened.Maps.NewDraft(0)
			if err != nil {
				t.Fatal(err)
			}
			if err = next.Stroke([]image.Point{
				{
					X: 1,
				},
			}, 0); err != nil {
				t.Fatal(err)
			}
			nextPlan, err := reopened.Maps.Plan(next)
			if err != nil {
				t.Fatal(err)
			}
			if err = reopened.Maps.Apply(nextPlan); err != nil {
				t.Fatal(err)
			}
			preview, err := reopened.Maps.Read(0)
			if err != nil ||
				!slices.Equal(
					preview.Cells,
					[]maps.Cell{
						{
							Tile:    4,
							Terrain: 0x21,
						},
						{
							Tile:    0,
							Terrain: 1,
						},
					},
				) {
				t.Fatal("cannot continue drawing after reopen", err)
			}
		})
	}
}

func TestMapDraftGesturesAndFailures(t *testing.T) {
	f := testutil.NewMapFixture("FE8U")
	// 4 x 3 with twelve initial tile-zero cells, independently encoded.
	f.WriteAt(
		f.GetPosition("map_layout"),
		[]byte{
			0x10,
			26,
			0,
			0,
			0,
			4,
			3,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
			0,
		},
	)
	s := testutil.Open(t, f)
	d, err := s.Maps.NewDraft(0)
	if err != nil {
		t.Fatal(err)
	}
	if err = d.Stroke([]image.Point{
		{},
		{
			X: 3,
		},
	}, 4); err != nil {
		t.Fatal(err)
	}
	for x := range 4 {
		if cell, _ := d.Cell(x, 0); cell.Tile != 4 {
			t.Fatal("sparse stroke left a hole")
		}
	}
	if !d.Undo() || d.Modified() || !d.Redo() {
		t.Fatal("stroke history")
	}
	if err = d.Fill(image.Rect(1, 1, 4, 3), 4); err != nil {
		t.Fatal(err)
	}
	before, _ := d.Preview()
	for _, operation := range []func() error{
		func() error {
			return d.Stroke([]image.Point{
				{},
				{
					X: 4,
				},
			}, 0)
		},
		func() error {
			return d.Stroke([]image.Point{
				{},
			}, 0xFFFF)
		},
		func() error {
			return d.Fill(image.Rect(-1, 0, 1, 1), 0)
		},
		func() error {
			return d.Fill(image.Rectangle{}, 0)
		},
	} {
		if err = operation(); !errors.Is(err, edit.ErrValue) {
			t.Fatal("invalid painting accepted", err)
		}
		after, _ := d.Preview()
		if !slices.Equal(before.Cells, after.Cells) {
			t.Fatal("failed gesture partially changed draft")
		}
	}
	if !d.Undo() || !d.CanRedo() {
		t.Fatal("rectangle history")
	}
	if err = d.Stroke([]image.Point{
		{
			Y: 2,
		},
	}, 4); err != nil || d.CanRedo() {
		t.Fatal("new stroke did not replace redo branch", err)
	}
	if s.Document.State().Dirty {
		t.Fatal("draft history changed document")
	}
}

func TestMapWriteGuards(t *testing.T) {
	for _, sample := range []struct {
		name   string
		change func(*testutil.FixtureBuilder)
	}{
		{"record table", func(f *testutil.FixtureBuilder) {
			f.WritePointer(f.GetPosition("map_layout_pointer"), f.GetPosition("chapters")-16)
			f.WritePointer(f.GetPosition("chapters"), f.GetPosition("map_layout"))
		}},
		{"palette bytes", func(f *testutil.FixtureBuilder) {
			f.WritePointer(f.GetPosition("map_layout_pointer"), f.GetPosition("map_palette")-16)
			f.WritePointer(f.GetPosition("map_palette"), f.GetPosition("map_layout"))
		}},
		{"compressed tileset bytes", func(f *testutil.FixtureBuilder) {
			f.WritePointer(f.GetPosition("map_layout_pointer"), f.GetPosition("map_config")+16)
			f.WritePointer(f.GetPosition("map_config")+32, f.GetPosition("map_layout"))
		}},
		{"animation entry", func(f *testutil.FixtureBuilder) {
			f.WritePointer(0x30134, f.GetPosition("map_layout_list"))
			f.WriteU8(f.GetPosition("chapters")+9, 4)
		}},
	} {
		t.Run(sample.name, func(t *testing.T) {
			f := testutil.NewMapFixture("FE8U")
			sample.change(f)
			s := testutil.Open(t, f)
			before := s.Document.Snapshot()
			d, err := s.Maps.NewDraft(0)
			if err != nil {
				t.Fatal("readable but unsafe graph", err)
			}
			if err = d.Stroke([]image.Point{
				{},
			}, 4); err != nil {
				t.Fatal(err)
			}
			if _, err = s.Maps.Plan(d); !errors.Is(err, edit.ErrLayout) {
				t.Fatal("unsafe pointer accepted", err)
			}
			if !bytes.Equal(before.Data, s.Document.Snapshot().Data) ||
				s.Document.State().Dirty {
				t.Fatal("unsafe write changed ROM")
			}
		})
	}
}

func TestMapPreviewConflicts(t *testing.T) {
	for _, mode := range []string{
		"revision",
		"layout",
		"foreign document",
		"capacity",
	} {
		t.Run(mode, func(t *testing.T) {
			s := testutil.Open(t, testutil.NewMapFixture("FE8U"))
			if mode == "capacity" {
				if err := s.Document.ApplyEdit(
					s.Document.State().Revision,
					"grow",
					rom.Edit{
						Size: rom.MaxSize,
					},
				); err != nil {
					t.Fatal(err)
				}
			}
			d, err := s.Maps.NewDraft(0)
			if err != nil {
				t.Fatal(err)
			}
			if err = d.Stroke([]image.Point{
				{},
			}, 4); err != nil {
				t.Fatal(err)
			}
			if err = d.Resize(3, 2, maps.MapCenter, 4); err != nil {
				t.Fatal(err)
			}
			plan, err := s.Maps.Plan(d)
			if mode == "capacity" {
				if !errors.Is(err, romwrite.ErrCapacity) {
					t.Fatal("full ROM accepted", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "revision":
				err = s.Records.Set(records.Chapters, []int{
					0,
				}, "weather", 2)
			case "layout":
				table := s.Records.Table(records.Chapters)
				err = s.Records.UseLayout(
					records.Chapters,
					records.Layout{
						Address: table.Rows[1].Address,
						Stride:  table.Stride,
						Count:   1,
					},
				)
			case "foreign document":
				s = testutil.Open(t, testutil.NewMapFixture("FE8U"))
			}
			if err != nil {
				t.Fatal(err)
			}
			before := s.Document.Snapshot()
			if d.Current(s.Maps) {
				t.Fatal("obsolete draft accepted")
			}
			if _, err = s.Maps.Plan(d); !errors.Is(err, rom.ErrStale) {
				t.Fatal("stale draft preview", err)
			}
			if err = s.Maps.Apply(plan); !errors.Is(err, rom.ErrStale) {
				t.Fatal("stale plan applied", err)
			}
			if !bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatal("stale map edit changed ROM")
			}
		})
	}
}

func TestMapResizeWorkflow(t *testing.T) {
	for _, version := range []string{
		"FE6",
		"FE7J",
		"FE7U",
		"FE8J",
		"FE8U",
	} {
		t.Run(version, func(t *testing.T) {
			f := testutil.NewMapResizeFixture(version)
			s := testutil.Open(t, f)
			before := s.Document.Snapshot()
			d, err := s.Maps.NewDraft(0)
			if err != nil {
				t.Fatal(err)
			}
			if err = d.Resize(3, 4, maps.MapTopLeft, 0); err != nil {
				t.Fatal(err)
			}
			if cell, _ := d.Cell(1, 2); cell.Tile != 4 {
				t.Fatal("retained cell", cell)
			}
			if d.Width() != 3 || d.Height() != 4 || !d.Modified() {
				t.Fatal("resize dimensions")
			}
			if err = d.Stroke([]image.Point{
				{0, 0},
			}, 4); err != nil {
				t.Fatal(err)
			}
			if !d.Undo() {
				t.Fatal("stroke undo")
			}
			if cell, _ := d.Cell(0, 0); cell.Tile != 0 {
				t.Fatal("stroke was not undone")
			}
			if !d.Undo() || d.Width() != 6 || d.Height() != 10 || d.Modified() {
				t.Fatal("resize undo")
			}
			if !d.Redo() || d.Width() != 3 || d.Height() != 4 {
				t.Fatal("resize redo")
			}
			plan, err := s.Maps.Plan(d)
			if err != nil {
				t.Fatal(err)
			}
			if !plan.Resized() || plan.BeforeSize() != image.Pt(6, 10) ||
				plan.AfterSize() != image.Pt(3, 4) ||
				plan.ChangedCells() != 48 {
				t.Fatalf("resize summary: %+v", plan)
			}
			items := plan.Impacts()
			var area, change, alreadyOutside, script, path bool
			for _, item := range items {
				if item.Chapter == 2 {
					t.Fatal("retained chapter included", item)
				}
				if item.Chapter != 0 {
					continue
				}
				switch {
				case item.Kind == maps.TriggerArea && item.Address == f.GetPosition("area_table")+12:
					area = item.LostCells == 11 && !item.BeforeOutside &&
						item.AfterOutside
				case item.Kind == maps.ChangeArea && item.Index == 2:
					change = item.LostCells == 1 && item.BeforeOutside &&
						item.AfterOutside
				case item.Kind == maps.UnitStart && item.Index == 1 && item.Bounds.Min == image.Pt(7, 12):
					alreadyOutside = item.LostCells == 0 &&
						item.BeforeOutside &&
						item.AfterOutside
				case item.Kind == maps.ScriptPosition && item.Bounds.Min == image.Pt(4, 8):
					script = item.LostCells == 1 && !item.BeforeOutside
				case item.Kind == maps.ScriptPath || item.Kind == maps.MovementNode:
					path = path || (item.LostCells == 1 && !item.BeforeOutside)
				}
			}
			if !area || !change || !alreadyOutside || !script || !path {
				t.Fatalf(
					"impact coverage: area=%v change=%v existing=%v script=%v path=%v\n%+v",
					area,
					change,
					alreadyOutside,
					script,
					path,
					items,
				)
			}
			items[0].Chapter = 99
			if plan.Impacts()[0].Chapter == 99 {
				t.Fatal("mutable impact slice")
			}
			warnings := plan.ImpactWarnings()
			if len(warnings) == 0 {
				t.Fatal("opaque references were not reported")
			}
			warnings[0].Chapter = 99
			if plan.ImpactWarnings()[0].Chapter == 99 {
				t.Fatal("mutable warnings")
			}
			if !bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatal("preview wrote bytes")
			}
			if err = d.Resize(8, 12, maps.MapCenter, 4); err != nil {
				t.Fatal(err)
			}
			if err = s.Maps.Apply(plan); err != nil {
				t.Fatal(err)
			}
			after := s.Document.Snapshot()
			unchanged := bytes.Clone(after.Data[:len(before.Data)])
			copy(
				unchanged[plan.Pointer():plan.Pointer()+4],
				before.Data[plan.Pointer():plan.Pointer()+4],
			)
			if !bytes.Equal(unchanged, before.Data) {
				t.Fatal("resize changed old resource or coordinate bytes")
			}
			layout, err := gba.DecompressLZ77(
				after.Data[plan.Destination():],
				2+1536*2, // Native dimensions followed by at most 1536 tile words.
			)
			if err != nil || len(layout) != 2+3*4*2+4 ||
				!bytes.Equal(
					layout[len(layout)-4:],
					[]byte{
						0xA5,
						0x5A,
						0xC3,
						0x7E,
					},
				) {
				t.Fatal("decoded tail lost", layout, err)
			}
			for chapter := range 3 {
				view, e := s.Maps.Read(chapter)
				if e != nil {
					t.Fatal(e)
				}
				want := image.Pt(3, 4)
				if chapter == 2 {
					want = image.Pt(6, 10)
				}
				if image.Pt(view.Width, view.Height) != want {
					t.Fatal(
						"shared map ownership",
						chapter,
						view.Width,
						view.Height,
					)
				}
			}
			if !s.Document.Undo() ||
				!bytes.Equal(before.Data, s.Document.Snapshot().Data) {
				t.Fatal("atomic resize undo")
			}
			if !s.Document.Redo() ||
				!bytes.Equal(after.Data, s.Document.Snapshot().Data) {
				t.Fatal("atomic resize redo")
			}
			if err = s.Document.Save(); err != nil {
				t.Fatal(err)
			}
			reopened, err := game.Open(s.Document.State().Path)
			if err != nil {
				t.Fatal(err)
			}
			next, err := reopened.Maps.NewDraft(0)
			if err != nil || next.Width() != 3 || next.Height() != 4 {
				t.Fatal("reopened dimensions", err)
			}
			if err = next.Resize(6, 10, maps.MapTopLeft, 4); err != nil {
				t.Fatal(err)
			}
			restored, err := reopened.Maps.Plan(next)
			if err != nil {
				t.Fatal(err)
			}
			resolved := false
			for _, item := range restored.Impacts() {
				if item.Kind == maps.TriggerArea && item.Chapter == 0 {
					resolved = item.BeforeOutside && !item.AfterOutside &&
						item.GainedCells == 11
				}
			}
			if !resolved {
				t.Fatal("expansion did not resolve the trigger area")
			}
		})
	}
}

func TestMapResizeAnchorsAndLimits(t *testing.T) {
	anchors := []struct {
		anchor maps.Anchor
		point  image.Point
	}{
		{maps.MapTopLeft, image.Pt(0, 0)},
		{maps.MapTop, image.Pt(1, 0)},
		{maps.MapTopRight, image.Pt(3, 0)},
		{maps.MapLeft, image.Pt(0, 1)},
		{maps.MapCenter, image.Pt(1, 1)},
		{maps.MapRight, image.Pt(3, 1)},
		{maps.MapBottomLeft, image.Pt(0, 3)},
		{maps.MapBottom, image.Pt(1, 3)},
		{maps.MapBottomRight, image.Pt(3, 3)},
	}
	for _, version := range []string{
		"FE6",
		"FE7J",
		"FE7U",
		"FE8J",
		"FE8U",
	} {
		t.Run(version, func(t *testing.T) {
			s := testutil.Open(t, testutil.NewMapFixture(version))
			for _, anchor := range anchors {
				d, err := s.Maps.NewDraft(0)
				if err != nil {
					t.Fatal(err)
				}
				if err = d.Resize(5, 4, anchor.anchor, 0); err != nil {
					t.Fatal(err)
				}
				for y := range 4 {
					for x := range 5 {
						cell, _ := d.Cell(x, y)
						want := uint16(0)
						if image.Pt(x, y) == anchor.point.Add(image.Pt(1, 0)) {
							want = 4
						}
						if cell.Tile != want {
							t.Fatal(
								"anchor placement",
								anchor.anchor,
								x,
								y,
								cell.Tile,
								want,
							)
						}
					}
				}
				if err = d.Resize(
					2,
					1,
					anchor.anchor,
					4,
				); err != nil ||
					d.Modified() {
					t.Fatal("odd centered crop", anchor.anchor, err)
				}
				if !d.Undo() || d.Width() != 5 || d.Height() != 4 {
					t.Fatal("crop undo")
				}
				if !d.Undo() || d.Modified() {
					t.Fatal("expansion undo")
				}
				if err = d.Fill(
					image.Rect(0, 0, 2, 1),
					4,
				); err != nil ||
					d.CanRedo() {
					t.Fatal("history branch", err)
				}
			}
			d, _ := s.Maps.NewDraft(0)
			for _, size := range []image.Point{
				{60, 25},
				{24, 63},
				{32, 48},
				{1, 1},
			} {
				if err := d.Resize(
					size.X,
					size.Y,
					maps.MapCenter,
					4,
				); err != nil {
					t.Fatal("valid native size", size, err)
				}
				if _, err := s.Maps.Plan(d); err != nil {
					t.Fatal("preview native size", size, err)
				}
			}
			before, _ := d.Preview()
			for _, invalid := range []struct {
				w      int
				h      int
				anchor maps.Anchor
				tile   uint16
			}{
				{0, 1, maps.MapTopLeft, 0},
				{1, 0, maps.MapTopLeft, 0},
				{61, 1, maps.MapTopLeft, 0},
				{1, 64, maps.MapTopLeft, 0},
				{60, 26, maps.MapTopLeft, 0},
				{2, 1, maps.Anchor(9), 0},
				{2, 1, maps.MapTopLeft, 0xFFFF},
			} {
				if err := d.Resize(
					invalid.w,
					invalid.h,
					invalid.anchor,
					invalid.tile,
				); !errors.Is(
					err,
					edit.ErrValue,
				) {
					t.Fatal("bad resize accepted", invalid, err)
				}
				after, _ := d.Preview()
				if !reflect.DeepEqual(before, after) {
					t.Fatal("failed resize changed draft")
				}
			}
			if s.Document.State().Dirty {
				t.Fatal("draft history changed document")
			}
		})
	}
	withTail := testutil.Open(t, testutil.NewMapResizeFixture("FE8U"))
	d, _ := withTail.Maps.NewDraft(0)
	if err := d.Resize(
		32,
		48,
		maps.MapTopLeft,
		0,
	); !errors.Is(err, edit.ErrValue) ||
		d.Modified() {
		t.Fatal("unknown tail would exceed native unpack buffer", err)
	}
}

func TestMapResizeIncompleteInspection(t *testing.T) {
	for _, mode := range []string{
		"invalid change root",
		"truncated change table",
		"report limit",
	} {
		t.Run(mode, func(t *testing.T) {
			f := testutil.NewMapResizeFixture("FE8U")
			switch mode {
			case "invalid change root":
				f.WriteU32(f.GetPosition("resize_changes_root"), 0x02000000)
			case "truncated change table":
				at := len(f.Bytes()) - 12
				f.WritePointer(0x221000+9*4, at)
				f.WriteAt(at, []byte{
					1,
					5,
					8,
					1,
					1,
				})
			case "report limit":
				base := f.GetPosition("chapters")
				row := bytes.Clone(f.Bytes()[base : base+148])
				for chapter := range 64 {
					f.WriteAt(base+chapter*148, row)
				}
				f.WritePointer(f.GetPosition("deploy_header")+12, 0x260000)
				for index := range 128 {
					f.WriteAt(
						0x260000+index*12,
						[]byte{
							11,
							0,
							1,
							0,
							0,
							0,
							0,
							0,
							4,
							5,
							4,
							5,
						},
					)
				}
			}
			s := testutil.Open(t, f)
			if mode == "report limit" {
				if err := s.Records.UseLayout(
					records.Chapters,
					records.Layout{
						Address: f.GetPosition("chapters"),
						Stride:  148,
						Count:   64,
					},
				); err != nil {
					t.Fatal(err)
				}
			}
			d, err := s.Maps.NewDraft(0)
			if err != nil {
				t.Fatal(err)
			}
			if err = d.Resize(3, 4, maps.MapTopLeft, 0); err != nil {
				t.Fatal(err)
			}
			plan, err := s.Maps.Plan(d)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, warning := range plan.ImpactWarnings() {
				if mode == "report limit" {
					found = found ||
						errors.Is(warning.Err, chapter.ErrMapImpactLimit)
				} else {
					found = found || warning.Kind == maps.ChangeArea
				}
			}
			if !found || len(plan.Impacts()) > 4096 {
				t.Fatal(
					"missing incomplete-inspection warning",
					plan.ImpactWarnings(),
				)
			}
			if s.Document.State().Dirty {
				t.Fatal("inspection wrote ROM")
			}
		})
	}
}
