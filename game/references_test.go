package game_test

import (
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// TestReferenceReportNamesTheTableARootPointerReaches covers the reverse query on
// a real layout: the items table payload is covered by its own rows, the table
// root pointer is a use of it, and a region nothing declares has neither.
func TestReferenceReportNamesTheTableARootPointerReaches(t *testing.T) {
	s := testutil.Open(t, testutil.NameFixture())
	data := s.Document.Snapshot().Data
	table := s.Records.Table(records.Items)
	region := romwrite.Range{
		Start: table.Address,
		End:   table.Address + table.Count*table.Stride,
	}
	report := s.ReferenceReport(data, region)
	if len(report.Covered) == 0 {
		t.Fatalf("no covered region for the item table: %+v", report)
	}
	owners := make(map[romwrite.Owner]bool)
	for _, node := range report.Covered {
		owners[node.Owner] = true
	}
	if !owners[romwrite.Owner{
		Resource: string(records.Items),
		ID:       1,
	}] {
		t.Fatalf("item row is not covered: %+v", report.Covered)
	}
	found := false
	for _, use := range report.Uses {
		if use.Address == table.Pointer && use.Target == table.Address {
			found = true
		}
	}
	if !found {
		t.Fatalf("table root is not a use: %+v", report.Uses)
	}
	// A region nothing declares is reported as such, so a caller cannot mistake
	// unknown bytes for an unused resource.
	loose := s.ReferenceReport(
		data,
		romwrite.Range{
			Start: 0xF00000,
			End:   0xF00010,
		},
	)
	if len(loose.Covered) != 0 || len(loose.Uses) != 0 {
		t.Fatalf("unknown region: %+v", loose)
	}
}
