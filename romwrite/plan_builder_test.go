package romwrite_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

func TestEncodedReplacementAndRelocationCompose(t *testing.T) {
	data, protection, record, palette, movement := resourceEditFixture()
	copy(data[32:40], []byte{
		0x24,
		0,
		0,
		8,
		0xB1,
		0xB2,
		0xB3,
		0xB4,
	})
	doc := openResourceDocument(t, data)
	builder := romwrite.NewBuilder(data, protection)
	if at, err := builder.AppendEncoded(func(at int) ([]byte, error) {
		if at != 132 {
			t.Fatalf("first allocation: %d", at)
		}
		return []byte{
			0x11,
			0x12,
			0x13,
		}, nil
	}); err != nil || at != 132 {
		t.Fatalf("first payload: %d, %v", at, err)
	}
	before := builder.Plan()
	encodingFailure := errors.New("encoding failed")
	if _, err := builder.ReplaceEncoded(func(at int) ([]byte, error) {
		if at != 136 {
			t.Fatalf("replacement destination: %d", at)
		}
		return []byte{
			0xFF,
		}, encodingFailure
	}, movement); !errors.Is(err, encodingFailure) || !reflect.DeepEqual(builder.Plan(), before) {
		t.Fatalf("encoding failure changed the plan: %v", err)
	}
	if _, err := builder.AppendEncoded(func(int) ([]byte, error) {
		_, err := builder.Append([]byte{
			0xFF,
		})
		return nil, err
	}); !errors.Is(err, romwrite.ErrRange) || !reflect.DeepEqual(builder.Plan(), before) {
		t.Fatalf("reentrant encoding changed the plan: %v", err)
	}
	move := romwrite.Move{
		Owner: palette.Owner,
		Source: romwrite.Range{
			Start: 32,
			End:   40,
		},
		References: []romwrite.Reference{
			{
				Owner:   palette.Owner,
				Address: 8,
			},
			{
				Address: 32,
				Offset:  4,
			},
		},
		Available: []romwrite.FreeRange{
			{
				Start:  64,
				End:    80,
				Source: "declared allocation",
			},
		},
	}
	wrongOwner := move
	wrongOwner.References = []romwrite.Reference{
		{
			Owner:   movement.Owner,
			Address: 8,
		},
	}
	if _, err := builder.Relocate(
		wrongOwner,
	); !errors.Is(err, romwrite.ErrClaim) ||
		!reflect.DeepEqual(builder.Plan(), before) {
		t.Fatalf("relocation skipped pointer ownership: %v", err)
	}
	conflict := move
	conflict.Available = []romwrite.FreeRange{
		{
			Start:  48,
			End:    64,
			Source: "conflicting allocation",
		},
	}
	if _, err := builder.Relocate(
		conflict,
	); !errors.Is(err, romwrite.ErrClaim) ||
		!reflect.DeepEqual(builder.Plan(), before) {
		t.Fatalf("relocation skipped existing-range protection: %v", err)
	}
	for _, missing := range []romwrite.Protection{
		{
			Pointer: protection.Pointer,
		},
		{
			Range: protection.Range,
		},
	} {
		unguarded := romwrite.NewBuilder(data, missing)
		if _, err := unguarded.Relocate(
			move,
		); !errors.Is(err, romwrite.ErrClaim) ||
			len(unguarded.Plan().Edit.Changes) != 0 {
			t.Fatalf("relocation accepted missing protection: %v", err)
		}
	}
	if destination, err := builder.Relocate(
		move,
	); err != nil ||
		destination != (romwrite.Range{
			Start: 64,
			End:   72,
		}) {
		t.Fatalf("relocation: %+v, %v", destination, err)
	}
	before = builder.Plan()
	if err := builder.Patch(
		palette.Owner,
		32,
		[]byte{
			0,
		},
	); !errors.Is(err, romwrite.ErrRange) ||
		!reflect.DeepEqual(builder.Plan(), before) {
		t.Fatalf("later write changed the retained source: %v", err)
	}
	another := romwrite.Move{
		Owner: movement.Owner,
		Source: romwrite.Range{
			Start: 48,
			End:   56,
		},
		References: []romwrite.Reference{
			{
				Owner:   movement.Owner,
				Address: 12,
			},
		},
		Available: move.Available,
	}
	if _, err := builder.Relocate(
		another,
	); !errors.Is(err, romwrite.ErrRange) ||
		!reflect.DeepEqual(builder.Plan(), before) {
		t.Fatalf("relocation reused an earlier allocation: %v", err)
	}
	if destination, err := builder.ReplaceEncoded(func(at int) ([]byte, error) {
		if at != 136 {
			t.Fatalf(
				"failed or reused allocations changed the next append: %d",
				at,
			)
		}
		content := binary.LittleEndian.AppendUint32(
			nil,
			testutil.PointerWord(at+4),
		)
		return append(content, 0xA1, 0xA2, 0xA3, 0xA4), nil
	}, movement); err != nil || destination != 136 {
		t.Fatalf("encoded replacement: %d, %v", destination, err)
	}
	if err := builder.Patch(record, 16, []byte{
		0x31,
		0x32,
	}); err != nil {
		t.Fatal(err)
	}
	plan := builder.Plan()
	if plan.Destination != (romwrite.Range{
		Start: 64,
		End:   144,
	}) {
		t.Fatalf("allocation envelope: %+v", plan.Destination)
	}
	if err := doc.ApplyEdit(0, "composed relocation", plan.Edit); err != nil {
		t.Fatal(err)
	}
	want := append(
		bytes.Clone(data),
		0xFF,
		0xFF,
		0xFF,
		0x11,
		0x12,
		0x13,
		0xFF,
		0x8C,
		0,
		0,
		8,
		0xA1,
		0xA2,
		0xA3,
		0xA4,
	)
	copy(want[8:18], []byte{
		0x40,
		0,
		0,
		8,
		0x88,
		0,
		0,
		8,
		0x31,
		0x32,
	})
	copy(want[64:72], []byte{
		0x44,
		0,
		0,
		8,
		0xB1,
		0xB2,
		0xB3,
		0xB4,
	})
	if !bytes.Equal(doc.Snapshot().Data, want) {
		t.Fatal(
			"combined writes, internal fixup, retained source or independent reference differ",
		)
	}
	if !doc.Undo() || !bytes.Equal(doc.Snapshot().Data, data) ||
		doc.State().CanUndo {
		t.Fatal("relocation and append did not undo together")
	}
	if !doc.Redo() || !bytes.Equal(doc.Snapshot().Data, want) {
		t.Fatal("relocation and append did not redo together")
	}
}

func TestPointerRetargetAndClearHistory(t *testing.T) {
	data, protection, _, pointer, _ := resourceEditFixture()
	doc := openResourceDocument(t, data)
	builder := romwrite.NewBuilder(data, protection)
	if err := builder.Repoint(pointer, 0); err != nil {
		t.Fatal(err)
	}
	if err := doc.ApplyEdit(
		0,
		"point at ROM start",
		builder.Plan().Edit,
	); err != nil {
		t.Fatal(err)
	}
	atStart := doc.Snapshot()
	if !bytes.Equal(atStart.Data[8:12], []byte{
		0,
		0,
		0,
		8,
	}) {
		t.Fatal("file offset zero became a null pointer")
	}
	pointer.ExpectedWord = 0x08000000
	builder = romwrite.NewBuilder(atStart.Data, protection)
	if err := builder.ClearPointer(pointer); err != nil {
		t.Fatal(err)
	}
	if err := doc.ApplyEdit(
		atStart.Revision,
		"clear pointer",
		builder.Plan().Edit,
	); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(doc.Snapshot().Data[8:12], []byte{
		0,
		0,
		0,
		0,
	}) {
		t.Fatal("clearing did not write a null pointer")
	}
	if !doc.Undo() || !bytes.Equal(doc.Snapshot().Data, atStart.Data) ||
		!doc.Undo() ||
		!bytes.Equal(doc.Snapshot().Data, data) {
		t.Fatal("retarget and clear did not retain distinct history operations")
	}
}

func TestComposedResourceEditHistory(t *testing.T) {
	data, protection, record, palette, movement := resourceEditFixture()
	doc := openResourceDocument(t, data)
	image := doc.Snapshot()
	builder := romwrite.NewBuilder(image.Data, protection)
	path := []byte{
		0x91,
		0x92,
		0x93,
	}
	if destination, err := builder.Append(
		path,
	); err != nil ||
		destination != 132 {
		t.Fatalf("path allocation: %d, %v", destination, err)
	}
	pixels := []byte{
		0xA1,
		0xA2,
		0xA3,
		0xA4,
		0xA5,
	}
	if destination, err := builder.Replace(
		pixels,
		palette,
	); err != nil ||
		destination != 136 {
		t.Fatalf("palette replacement: %d, %v", destination, err)
	}
	preview := builder.Plan()
	if err := builder.Repoint(movement, 132); err != nil {
		t.Fatal(err)
	}
	if err := builder.Patch(record, 16, []byte{
		0x31,
		0x32,
	}); err != nil {
		t.Fatal(err)
	}
	if len(preview.Edit.Changes) != 3 {
		t.Fatal("later operations changed an earlier preview")
	}
	path[0], pixels[0] = 0, 0
	for i := range preview.Edit.Changes {
		clear(preview.Edit.Changes[i].Data)
		preview.Edit.Changes[i].Offset = 0
	}
	preview.Edit.Size = 1
	plan := builder.Plan()
	if plan.Destination != (romwrite.Range{
		Start: 132,
		End:   141,
	}) ||
		plan.Edit.Size != 141 {
		t.Fatalf("combined allocation: %+v", plan)
	}
	if !bytes.Equal(image.Data, data) ||
		!bytes.Equal(doc.Snapshot().Data, data) ||
		doc.State().CanUndo {
		t.Fatal("planning changed the source or document history")
	}
	if err := doc.ApplyEdit(
		image.Revision,
		"replace resources",
		plan.Edit,
	); err != nil {
		t.Fatal(err)
	}
	want := append(
		bytes.Clone(data),
		0xFF,
		0xFF,
		0xFF,
		0x91,
		0x92,
		0x93,
		0xFF,
		0xA1,
		0xA2,
		0xA3,
		0xA4,
		0xA5,
	)
	copy(want[8:18], []byte{
		0x88,
		0,
		0,
		8,
		0x84,
		0,
		0,
		8,
		0x31,
		0x32,
	})
	if !bytes.Equal(doc.Snapshot().Data, want) {
		t.Fatal(
			"replacement, independent reference, old resource or unknown bytes differ",
		)
	}
	if !doc.Undo() || !bytes.Equal(doc.Snapshot().Data, data) ||
		doc.State().CanUndo {
		t.Fatal("one undo did not restore all bytes and the original length")
	}
	if !doc.Redo() || !bytes.Equal(doc.Snapshot().Data, want) ||
		doc.State().CanRedo {
		t.Fatal("one redo did not restore the complete edit")
	}
	before := doc.State()
	if err := doc.ApplyEdit(
		image.Revision,
		"stale replacement",
		plan.Edit,
	); !errors.Is(err, rom.ErrStale) ||
		doc.State() != before {
		t.Fatalf("stale plan changed the document: %v", err)
	}
}

func TestResourcePlanFailureAndRecovery(t *testing.T) {
	data, protection, record, palette, movement := resourceEditFixture()
	for _, scenario := range []struct {
		name string
		fail func(*romwrite.Builder) error
		want error
	}{
		{"second reference mismatch", func(b *romwrite.Builder) error {
			wrong := movement
			wrong.ExpectedWord = 0x08000034
			_, err := b.Replace([]byte{
				1,
				2,
			}, palette, wrong)
			return err
		}, romwrite.ErrReference},
		{"duplicate selected reference", func(b *romwrite.Builder) error {
			_, err := b.Replace([]byte{
				1,
				2,
			}, palette, palette)
			return err
		}, romwrite.ErrRange},
		{"foreign pointer owner", func(b *romwrite.Builder) error {
			wrong := movement
			wrong.Owner = palette.Owner
			_, err := b.Replace([]byte{
				1,
				2,
			}, palette, wrong)
			return err
		}, romwrite.ErrClaim},
		{"unaligned pointer", func(b *romwrite.Builder) error {
			wrong := palette
			wrong.Address++
			_, err := b.Replace([]byte{
				1,
			}, wrong)
			return err
		}, romwrite.ErrRange},
		{"pointer arithmetic overflow", func(b *romwrite.Builder) error {
			wrong := palette
			wrong.Address = int(^uint(0)>>1) - 3
			_, err := b.Replace([]byte{
				1,
			}, wrong)
			return err
		}, romwrite.ErrRange},
		{"overlapping patch", func(b *romwrite.Builder) error {
			return b.Patch(record, 17, []byte{
				1,
				2,
			})
		}, romwrite.ErrRange},
		{"pointer ownership does not grant host ownership", func(b *romwrite.Builder) error {
			return b.Patch(palette.Owner, 8, make([]byte, 16))
		}, romwrite.ErrClaim},
		{"patch outside source", func(b *romwrite.Builder) error {
			return b.Patch(record, len(data), []byte{
				1,
			})
		}, romwrite.ErrRange},
		{"missing replacement references", func(b *romwrite.Builder) error {
			_, err := b.Replace([]byte{
				1,
			})
			return err
		}, romwrite.ErrReference},
		{"empty payload", func(b *romwrite.Builder) error {
			_, err := b.Replace(nil, palette)
			return err
		}, romwrite.ErrRange},
		{"unallocated target", func(b *romwrite.Builder) error {
			return b.Repoint(movement, 135)
		}, romwrite.ErrReference},
		{"non-ROM target", func(b *romwrite.Builder) error {
			return b.Repoint(movement, -1)
		}, romwrite.ErrReference},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			doc := openResourceDocument(t, data)
			builder := romwrite.NewBuilder(data, protection)
			if _, err := builder.Append([]byte{
				0x91,
				0x92,
				0x93,
			}); err != nil {
				t.Fatal(err)
			}
			if err := builder.Patch(
				record,
				16,
				[]byte{
					0x31,
					0x32,
				},
			); err != nil {
				t.Fatal(err)
			}
			before := builder.Plan()
			if err := scenario.fail(builder); !errors.Is(err, scenario.want) {
				t.Fatalf("failure: %v, want %v", err, scenario.want)
			}
			if !reflect.DeepEqual(builder.Plan(), before) ||
				!bytes.Equal(doc.Snapshot().Data, data) ||
				doc.State().CanUndo {
				t.Fatal(
					"failed operation changed the accumulated edit or document",
				)
			}
			if destination, err := builder.Replace(
				[]byte{
					0xA1,
				},
				palette,
			); err != nil ||
				destination != 136 {
				t.Fatalf(
					"recovery consumed space from the failed operation: %d, %v",
					destination,
					err,
				)
			}
			if err := builder.ClearPointer(movement); err != nil {
				t.Fatal(err)
			}
			if err := doc.ApplyEdit(
				0,
				"recovered edit",
				builder.Plan().Edit,
			); err != nil {
				t.Fatal(err)
			}
			want := append(
				bytes.Clone(data),
				0xFF,
				0xFF,
				0xFF,
				0x91,
				0x92,
				0x93,
				0xFF,
				0xA1,
			)
			copy(want[8:18], []byte{
				0x88,
				0,
				0,
				8,
				0,
				0,
				0,
				0,
				0x31,
				0x32,
			})
			if !bytes.Equal(doc.Snapshot().Data, want) || !doc.Undo() ||
				!bytes.Equal(doc.Snapshot().Data, data) ||
				doc.State().CanUndo {
				t.Fatal("recovered composition or its single undo differs")
			}
		})
	}
}

func TestResourcePlanningRequiresProtectionAndCapacity(t *testing.T) {
	data, protection, record, palette, _ := resourceEditFixture()
	builder := romwrite.NewBuilder(data, romwrite.Protection{})
	if _, err := builder.Append([]byte{
		1,
	}); err != nil {
		t.Fatal(err)
	}
	before := builder.Plan()
	if _, err := builder.Replace(
		[]byte{
			2,
		},
		palette,
	); !errors.Is(
		err,
		romwrite.ErrClaim,
	) {
		t.Fatalf("unguarded replacement: %v", err)
	}
	if err := builder.Patch(
		record,
		16,
		[]byte{
			3,
		},
	); !errors.Is(
		err,
		romwrite.ErrClaim,
	) {
		t.Fatalf("unguarded patch: %v", err)
	}
	if err := builder.ClearPointer(
		palette,
	); !errors.Is(
		err,
		romwrite.ErrClaim,
	) {
		t.Fatalf("unguarded repoint: %v", err)
	}
	if !reflect.DeepEqual(builder.Plan(), before) {
		t.Fatal("missing protection changed the plan")
	}
	full := bytes.Repeat([]byte{
		0xFF,
	}, rom.MaxSize-8)
	copy(full, data)
	builder = romwrite.NewBuilder(full, protection)
	if _, err := builder.Append([]byte{
		1,
		2,
		3,
	}); err != nil {
		t.Fatal(err)
	}
	before = builder.Plan()
	if _, err := builder.Replace(
		make([]byte, 5),
		palette,
	); !errors.Is(err, romwrite.ErrCapacity) ||
		!reflect.DeepEqual(builder.Plan(), before) {
		t.Fatalf("capacity failure changed the plan: %v", err)
	}
	if destination, err := builder.Replace(
		[]byte{
			4,
			5,
			6,
			7,
		},
		palette,
	); err != nil || destination != rom.MaxSize-4 ||
		builder.Plan().Edit.Size != rom.MaxSize {
		t.Fatalf("last aligned allocation: %d, %v", destination, err)
	}
}

func resourceEditFixture() ([]byte, romwrite.Protection, romwrite.Owner, romwrite.PointerSite, romwrite.PointerSite) {
	data := bytes.Repeat([]byte{
		0xCC,
	}, 129)
	copy(data[8:16], []byte{
		0x20,
		0,
		0,
		8,
		0x30,
		0,
		0,
		8,
	})
	copy(
		data[24:28],
		[]byte{
			0x20,
			0,
			0,
			8,
		},
	) // Independent reference to the old palette.
	record := romwrite.Owner{
		Resource: "record",
		ID:       1,
	}
	palette := romwrite.PointerSite{
		Owner: romwrite.Owner{
			Resource: "palette",
			ID:       1,
		},
		Address:      8,
		ExpectedWord: 0x08000020,
	}
	movement := romwrite.PointerSite{
		Owner: romwrite.Owner{
			Resource: "movement",
			ID:       1,
		},
		Address:      12,
		ExpectedWord: 0x08000030,
	}
	claims := []romwrite.Claim{
		{
			Start: 8,
			End:   24,
			Owner: record,
		},
		{
			Start: 8,
			End:   12,
			Owner: palette.Owner,
			Host:  record,
			Site:  true,
		},
		{
			Start: 12,
			End:   16,
			Owner: movement.Owner,
			Host:  record,
			Site:  true,
		},
		{
			Start: 32,
			End:   40,
			Owner: palette.Owner,
		},
		{
			Start: 48,
			End:   56,
			Owner: movement.Owner,
		},
	}
	return data, romwrite.Protection{
		Pointer: func(_ []byte, owner romwrite.Owner, site int) error {
			return romwrite.CheckPointerWrite(claims, owner, site)
		},
		Range: func(_ []byte, owner romwrite.Owner, region romwrite.Range) error {
			return romwrite.CheckRangeWrite(claims, owner, region)
		},
	}, record, palette, movement
}

func openResourceDocument(t *testing.T, data []byte) *rom.Document {
	t.Helper()
	path := filepath.Join(t.TempDir(), "resources.gba")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := rom.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// TestOverwritingBuilderLayersWrites keeps the in-order installer semantics: a
// later write replaces the covered bytes and an earlier write keeps only its
// outside parts, while declarations still reject layers over confirmed data.
func TestOverwritingBuilderLayersWrites(t *testing.T) {
	data, protection, record, _, _ := resourceEditFixture()
	owner := romwrite.Owner{
		Resource: "install",
	}
	layered := func(builder *romwrite.Builder) error {
		if err := builder.Patch(owner, 40, []byte{
			1,
			2,
			3,
			4,
			5,
		}); err != nil {
			return err
		}
		return builder.Patch(owner, 42, []byte{
			7,
			8,
		})
	}
	strict := romwrite.NewBuilder(data, protection)
	if err := layered(strict); !errors.Is(err, romwrite.ErrRange) {
		t.Fatalf("strict builder accepted a layer: %v", err)
	}
	builder := romwrite.NewOverwritingBuilder(data, protection)
	if err := layered(builder); err != nil {
		t.Fatal(err)
	}
	plan := builder.Plan()
	changes := plan.Edit.Changes
	want := []rom.Change{
		{
			Offset: 40,
			Data: []byte{
				1,
				2,
			},
		},
		{
			Offset: 42,
			Data: []byte{
				7,
				8,
			},
		},
		{
			Offset: 44,
			Data: []byte{
				5,
			},
		},
	}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("layered writes: %+v", changes)
	}
	if err := builder.Patch(
		record,
		48,
		[]byte{
			0,
		},
	); !errors.Is(
		err,
		romwrite.ErrClaim,
	) {
		t.Fatalf("layer over confirmed data: %v", err)
	}
}
