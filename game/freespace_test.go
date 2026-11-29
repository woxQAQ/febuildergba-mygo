package game_test

import (
	"errors"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// hole marks a uniform zero run inside otherwise recognizable bytes, so the run
// is not part of the image's FF tail.
func hole(fixture *testutil.FixtureBuilder, start, length int) romwrite.Range {
	pattern := make([]byte, 0x3000)
	for i := range pattern {
		pattern[i] = 0xAA
	}
	fixture.WriteAt(start, pattern)
	fixture.WriteAt(start+0x100, make([]byte, length))
	return romwrite.Range{
		Start: start + 0x100,
		End:   start + 0x100 + length,
	}
}

// findFree reports whether ranges holds region.
func findFree(ranges []romwrite.FreeRange, region romwrite.Range) bool {
	for _, free := range ranges {
		if free.Start == region.Start && free.End == region.End &&
			free.Source != "" {
			return true
		}
	}
	return false
}

// TestFreeRangesOfferAProvenHole covers the positive case: a uniform zero run no
// declared resource covers and no word resolves into is offered for reuse, with
// the evidence recorded in Source.
func TestFreeRangesOfferAProvenHole(t *testing.T) {
	fixture := testutil.NameFixture()
	region := hole(fixture, 0x0F00000, 0x2000)
	session := testutil.Open(t, fixture)
	data := session.Document.Snapshot().Data
	if !findFree(session.FreeRanges(data), region) {
		t.Fatal("the hole was not offered")
	}
	free, err := session.ProveFree(data, region)
	if err != nil {
		t.Fatal(err)
	}
	if free.Start != region.Start || free.Source == "" {
		t.Fatalf("evidence: %+v", free)
	}
}

// TestFreeRangesRefuseThreeKindsOfDoubt covers the refusals: bytes a resource
// declares, bytes some word resolves into, and bytes that are not one uniform
// fill. Each answers with its own code so the interface can say which failed.
func TestFreeRangesRefuseThreeKindsOfDoubt(t *testing.T) {
	fixture := testutil.NameFixture()
	pointed := hole(fixture, 0x0F00000, 0x2000)
	fixture.WritePointer(0x0F02200, pointed.Start)
	mixed := romwrite.Range{
		Start: 0x0F04000,
		End:   0x0F04040,
	}
	for i := range 0x40 {
		fixture.WriteAt(
			0x0F04000+i,
			[]byte{
				byte(i % 2),
			},
		) // #nosec G115 -- 0 or 1
	}
	session := testutil.Open(t, fixture)
	// A declared region: clear bytes inside a record row, so the bytes read as
	// empty while the row still owns them.
	table := session.Records.Table(records.Items)
	claimed := romwrite.Range{
		Start: table.Address + table.Stride,
		End:   table.Address + table.Stride + 0x10,
	}
	if err := session.Document.Apply(
		session.Document.State().Revision,
		"test",
		[]rom.Change{
			{
				Offset: claimed.Start,
				Data:   make([]byte, 0x10),
			},
		},
	); err != nil {
		t.Fatal(err)
	}
	data := session.Document.Snapshot().Data
	cases := []struct {
		name   string
		region romwrite.Range
		code   error
	}{
		{"claimed", claimed, game.ErrFreeClaimed},
		{"referenced", pointed, game.ErrFreeReferenced},
		{"mixed", mixed, game.ErrFreeFill},
	}
	for _, test := range cases {
		if _, err := session.ProveFree(
			data,
			test.region,
		); !errors.Is(
			err,
			test.code,
		) {
			t.Fatalf("%s: %v", test.name, err)
		}
	}
	// None of the three appears in the offered list.
	ranges := session.FreeRanges(data)
	for _, test := range cases {
		if findFree(ranges, test.region) {
			t.Fatalf("%s was offered", test.name)
		}
	}
}

// TestProvenFreeRangeIsAReuseTarget covers the two halves together: the evidence
// the session proves is what a table move accepts, and the payload lands inside
// the old bytes instead of being appended.
func TestProvenFreeRangeIsAReuseTarget(t *testing.T) {
	fixture := testutil.NameFixture()
	// Room for the item table plus its growth, in the middle of the image.
	region := hole(fixture, 0x0F00000, 0x1000)
	session := testutil.Open(t, fixture)
	data := session.Document.Snapshot().Data
	free, err := session.ProveFree(data, region)
	if err != nil {
		t.Fatal(err)
	}
	table := session.Records.Table(records.Items)
	move, err := session.Records.PlanTableMove(
		records.Items,
		[]romwrite.FreeRange{
			free,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	destination := move.Destination()
	if destination < region.Start ||
		destination+move.Length() > region.End {
		t.Fatalf("payload landed outside the proven bytes: %+v", destination)
	}
	if err := session.Records.ApplyTableMove(move); err != nil {
		t.Fatal(err)
	}
	moved := session.Records.Table(records.Items)
	if moved.Err != nil || moved.Address != destination {
		t.Fatalf("table did not move: %+v", moved)
	}
	// The old bytes stay as they were: reclaim hands back the hole, it does not
	// erase the table the move copied from.
	after := session.Document.Snapshot().Data
	if after[table.Address] != data[table.Address] {
		t.Fatal("the source table was cleared")
	}
}
