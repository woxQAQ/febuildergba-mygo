package romwrite_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

func relocationProtection() romwrite.Protection {
	owner := romwrite.Owner{
		Resource: "resource",
	}
	claims := []romwrite.Claim{
		{
			Start: 4,
			End:   8,
			Owner: owner,
			Site:  true,
		},
		{
			Start: 8,
			End:   12,
			Owner: romwrite.Owner{
				Resource: "independent",
			},
			Site: true,
		},
		{
			Start: 32,
			End:   48,
			Owner: owner,
		},
	}
	return romwrite.Protection{
		Pointer: func(_ []byte, owner romwrite.Owner, site int) error {
			return romwrite.CheckPointerWrite(claims, owner, site)
		},
		Range: func(_ []byte, owner romwrite.Owner, region romwrite.Range) error {
			return romwrite.CheckRangeWrite(claims, owner, region)
		},
	}
}

func TestResourceMove(t *testing.T) {
	for _, reuse := range []bool{
		false,
		true,
	} {
		t.Run(
			map[bool]string{
				false: "append",
				true:  "declared space",
			}[reuse],
			func(t *testing.T) {
				data := make([]byte, 129)
				binary.LittleEndian.PutUint32(data[4:], 0x08000020)
				binary.LittleEndian.PutUint32(
					data[8:],
					0x08000020,
				) // Unselected shared reference.
				binary.LittleEndian.PutUint32(
					data[32:],
					0x08000024,
				) // Known internal reference.
				copy(data[36:48], "resourceDATA")
				owner := romwrite.Owner{
					Resource: "resource",
				}
				move := romwrite.Move{
					Owner:  owner,
					Source: romwrite.Range{32, 48},
					References: []romwrite.Reference{
						{
							Owner:   owner,
							Address: 4,
						},
						{
							Address: 32,
							Offset:  4,
						},
					},
				}
				want := 132
				if reuse {
					move.Available = []romwrite.FreeRange{
						{
							Range:  romwrite.Range{65, 96},
							Source: "explicit allocation",
						},
					}
					want = 68
				}
				path := filepath.Join(t.TempDir(), "resource.gba")
				if err := os.WriteFile(path, data, 0o600); err != nil {
					t.Fatal(err)
				}
				doc, err := rom.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				builder := romwrite.NewBuilder(data, relocationProtection())
				if _, err = builder.Relocate(move); err != nil {
					t.Fatal(err)
				}
				plan := builder.Plan()
				if plan.Destination.Start != want {
					t.Fatalf(
						"destination %d, want %d",
						plan.Destination.Start,
						want,
					)
				}
				if err := doc.ApplyEdit(0, "move", plan.Edit); err != nil {
					t.Fatal(err)
				}
				after := doc.Snapshot().Data
				if binary.LittleEndian.Uint32(
					after[4:],
				) != uint32(
					0x08000000+want,
				) ||
					binary.LittleEndian.Uint32(
						after[want:],
					) != uint32(
						0x08000000+want+4,
					) ||
					!bytes.Equal(after[8:12], data[8:12]) ||
					!bytes.Equal(after[32:48], data[32:48]) ||
					!bytes.Equal(after[want+4:want+16], data[36:48]) {
					t.Fatal("resource or selected references differ")
				}
				if !reuse &&
					!bytes.Equal(after[129:132], []byte{
						0xFF,
						0xFF,
						0xFF,
					}) {
					t.Fatal("alignment gap was not filled with FF")
				}
				if !doc.Undo() || !bytes.Equal(data, doc.Snapshot().Data) ||
					doc.State().CanUndo {
					t.Fatal("move did not undo completely")
				}
			},
		)
	}
}

func TestMoveRejectsConflicts(t *testing.T) {
	data := make([]byte, 128)
	binary.LittleEndian.PutUint32(data[4:], 0x08000020)
	for _, tt := range []struct {
		name string
		move romwrite.Move
		want error
	}{
		{"missing reference", romwrite.Move{
			Source: romwrite.Range{32, 48},
		}, romwrite.ErrReference},
		{"wrong pointer", romwrite.Move{
			Source: romwrite.Range{32, 48},
			References: []romwrite.Reference{
				{
					Address: 8,
				},
			},
		}, romwrite.ErrReference},
		{"interior target mismatch", romwrite.Move{
			Source: romwrite.Range{32, 48},
			References: []romwrite.Reference{
				{
					Address: 4,
					Offset:  1,
				},
			},
		}, romwrite.ErrReference},
		{"duplicate reference", romwrite.Move{
			Source: romwrite.Range{32, 48},
			References: []romwrite.Reference{
				{
					Address: 4,
				},
				{
					Address: 4,
				},
			},
		}, romwrite.ErrReference},
		{"unbounded source", romwrite.Move{
			Source: romwrite.Range{32, 129},
			References: []romwrite.Reference{
				{
					Address: 4,
				},
			},
		}, romwrite.ErrRange},
		{"no evidence", romwrite.Move{
			Source: romwrite.Range{32, 48},
			References: []romwrite.Reference{
				{
					Address: 4,
				},
			},
			Available: []romwrite.FreeRange{
				{
					Range: romwrite.Range{64, 96},
				},
			},
		}, romwrite.ErrRange},
		{"source overlap", romwrite.Move{
			Source: romwrite.Range{32, 48},
			References: []romwrite.Reference{
				{
					Address: 4,
				},
			},
			Available: []romwrite.FreeRange{
				{
					Range:  romwrite.Range{40, 96},
					Source: "declared",
				},
			},
		}, romwrite.ErrRange},
		{"reference overlap", romwrite.Move{
			Source: romwrite.Range{32, 48},
			References: []romwrite.Reference{
				{
					Address: 4,
				},
			},
			Available: []romwrite.FreeRange{
				{
					Range:  romwrite.Range{0, 32},
					Source: "declared",
				},
			},
		}, romwrite.ErrRange},
		{"reserved overlap", romwrite.Move{
			Source: romwrite.Range{32, 48},
			References: []romwrite.Reference{
				{
					Address: 4,
				},
			},
			Available: []romwrite.FreeRange{
				{
					Range:  romwrite.Range{64, 96},
					Source: "declared",
				},
			},
			Reserved: []romwrite.Range{
				{80, 84},
			},
		}, romwrite.ErrRange},
		{"free range overlap", romwrite.Move{
			Source: romwrite.Range{32, 48},
			References: []romwrite.Reference{
				{
					Address: 4,
				},
			},
			Available: []romwrite.FreeRange{
				{
					Range:  romwrite.Range{64, 96},
					Source: "declared",
				},
				{
					Range:  romwrite.Range{80, 100},
					Source: "declared",
				},
			},
		}, romwrite.ErrRange},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for i := range tt.move.References {
				tt.move.References[i].Owner = romwrite.Owner{
					Resource: "resource",
				}
			}
			builder := romwrite.NewBuilder(data, relocationProtection())
			if _, err := builder.Relocate(tt.move); !errors.Is(err, tt.want) {
				t.Fatalf("error %v, want %v", err, tt.want)
			}
		})
	}
}

func TestFullROMRequiresDeclaredSpace(t *testing.T) {
	data := bytes.Repeat([]byte{
		0xFF,
	}, rom.MaxSize)
	binary.LittleEndian.PutUint32(data[4:], 0x08000020)
	owner := romwrite.Owner{
		Resource: "resource",
	}
	move := romwrite.Move{
		Owner:  owner,
		Source: romwrite.Range{32, 48},
		References: []romwrite.Reference{
			{
				Owner:   owner,
				Address: 4,
			},
		},
	}
	builder := romwrite.NewBuilder(data, relocationProtection())
	if _, err := builder.Relocate(move); !errors.Is(err, romwrite.ErrCapacity) {
		t.Fatalf("FF bytes treated as free space: %v", err)
	}
	move.Available = []romwrite.FreeRange{
		{
			Range:  romwrite.Range{rom.MaxSize - 16, rom.MaxSize},
			Source: "declared interval",
		},
	}
	_, err := builder.Relocate(move)
	plan := builder.Plan()
	if err != nil || plan.Edit.Size != rom.MaxSize ||
		plan.Destination.Start != rom.MaxSize-16 {
		t.Fatalf("last addressable interval: %+v, %v", plan.Destination, err)
	}
}
