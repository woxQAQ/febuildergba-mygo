//go:build integration

package integration

import (
	"bytes"
	"errors"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

func editRecords(t *testing.T, s *game.Session) {
	source := s.Document.Snapshot().Data
	for _, kind := range records.Kinds {
		t.Run(string(kind), func(t *testing.T) {
			s := openCopy(t, source)
			table := requireTable(t, s, kind)
			before := s.Document.Snapshot()
			field, row, value, refused := writableScalar(t, s, table, before)
			if field == nil {
				t.Skip("no scalar field accepted a write in this table")
			}
			if refused > 0 {
				t.Logf(
					"%d candidate fields refused by confirmed declarations",
					refused,
				)
			}
			t.Logf("record=%d, field=%s", row.ID, field.ID)
			// Flipping the low bit changes exactly one bit at the reported field
			// position, irrespective of signedness or the input's original value.
			expected := bytes.Clone(before.Data)
			expected[row.Address+field.Offset] ^= 1
			if !bytes.Equal(expected, s.Document.Snapshot().Data) {
				t.Fatal("scalar edit changed unrelated bytes")
			}
			reopened := historyAndReopen(t, s, before)
			if got, err := reopened.Records.Value(
				kind,
				row.ID,
				field.ID,
			); err != nil ||
				got != value^1 {
				t.Fatalf("edited value after reopening: %d, %v", got, err)
			}
			if err := reopened.Records.Set(
				kind,
				[]int{
					row.ID,
				},
				field.ID,
				value,
			); err != nil {
				t.Fatal(err)
			}
			saveAndReopen(t, reopened, before.Data)
		})
	}
}

// writableScalar flips one scalar field of the table and returns it with the
// value it replaced. Records of different tables may overlap in the declared
// layout, such as a sentinel first record sharing bytes with the previous table's
// tail; a write there is refused by the confirmed declarations, so discovery
// moves on. Any other failure is reported, and no candidate keeps the document
// unchanged because rejected writes stay atomic.
func writableScalar(
	t *testing.T,
	s *game.Session,
	table *records.Table,
	before rom.Snapshot,
) (*records.Field, records.Row, int64, int) {
	t.Helper()
	refused := 0
	for _, row := range table.Rows {
		for _, field := range table.Fields {
			if !scalarField(field) {
				continue
			}
			value, err := s.Records.Value(table.Kind, row.ID, field.ID)
			if err != nil {
				continue
			}
			err = s.Records.Set(
				table.Kind,
				[]int{
					row.ID,
				},
				field.ID,
				value^1,
			)
			if errors.Is(err, romwrite.ErrClaim) {
				refused++
				continue
			}
			if err != nil {
				t.Fatalf(
					"%s record %d field %s: %v",
					table.Kind,
					row.ID,
					field.ID,
					err,
				)
			}
			selected := field
			return &selected, row, value, refused
		}
		if !bytes.Equal(before.Data, s.Document.Snapshot().Data) {
			t.Fatal("a refused candidate changed the document")
		}
	}
	return nil, records.Row{}, 0, refused
}

// scalarField reports whether the field holds one plain number an editor may flip.
func scalarField(field records.Field) bool {
	return field.ID != "id" && field.Text == text.NoRole &&
		field.Reference == "" && field.Asset == "" && !field.Hex &&
		field.Group != records.GroupAdvanced
}

func relocateRecords(t *testing.T, s *game.Session) {
	source := s.Document.Snapshot().Data
	for _, kind := range records.Kinds {
		t.Run(string(kind), func(t *testing.T) {
			s := openCopy(t, source)
			table := requireTable(t, s, kind)
			original := *table
			before := s.Document.Snapshot()
			move, err := s.Records.PlanTableMove(kind, nil)
			checkPlan(t, s, before, err)
			if err := s.Records.ApplyTableMove(move); err != nil {
				t.Fatal(err)
			}
			reopened := historyAndReopen(t, s, before)
			moved := requireTable(t, reopened, kind)
			if moved.Address != move.Destination()+original.Address-move.Source() ||
				moved.Count != original.Count ||
				len(moved.Rows) != len(original.Rows) {
				t.Fatal("table location or record count was not preserved")
			}
			for index, row := range original.Rows {
				got := moved.Rows[index]
				if got.ID != row.ID || got.NameID != row.NameID ||
					got.Name != row.Name {
					t.Fatal("relocation changed record identity or text")
				}
			}
		})
	}
}

func growRecords(t *testing.T, s *game.Session) {
	source := s.Document.Snapshot().Data
	for _, kind := range []records.Kind{
		records.Items,
		records.Chapters,
	} {
		t.Run(string(kind), func(t *testing.T) {
			s := openCopy(t, source)
			table := requireTable(t, s, kind)
			limit := s.Records.GrowLimit(kind)
			if limit <= table.Count {
				t.Skip("table cannot grow or is already at its limit")
			}
			original := *table
			target := min(table.Count+2, limit)
			before := s.Document.Snapshot()
			grow, err := s.Records.PlanTableGrow(kind, target)
			checkPlan(t, s, before, err)
			if err := s.Records.ApplyTableGrow(grow); err != nil {
				t.Fatal(err)
			}
			reopened := historyAndReopen(t, s, before)
			grown := requireTable(t, reopened, kind)
			if grown.Address != grow.Destination()+original.Address-grow.Source() ||
				grown.Count != target ||
				len(grown.Rows) != target {
				t.Fatal("grown table location or record count is wrong")
			}
			for index, row := range original.Rows {
				got := grown.Rows[index]
				if got.ID != row.ID || got.NameID != row.NameID ||
					got.Name != row.Name {
					t.Fatal("growth changed record identity or text")
				}
			}
			first := original.Rows[0]
			for _, row := range grown.Rows[len(original.Rows):] {
				if row.NameID != first.NameID || row.Name != first.Name {
					t.Fatal("added records do not copy the first record")
				}
			}
		})
	}
}
