package diagnostic_test

import (
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/diagnostic"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/references"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// image writes pointer words at the declared sites and returns the bytes.
func image(words map[int]uint32, size int) []byte {
	data := make([]byte, size)
	for at, word := range words {
		for i := range 4 {
			data[at+i] = byte(word >> (i * 8) & 0xFF)
		}
	}
	return data
}

// graph declares one payload region and the given pointer sites.
func graph(data []byte, sites ...references.Site) *references.Graph {
	nodes := []references.Node{
		{
			Start: 0x200,
			End:   0x240,
			Owner: romwrite.Owner{
				Resource: "text",
			},
		},
	}
	return references.New(data, nodes, sites)
}

func rootSite(address int) references.Site {
	return references.Site{
		Address: address,
		Owner: romwrite.Owner{
			Resource: "text",
			ID:       -1,
		},
		Pointer: true,
	}
}

// TestInspectTranslatesTheGraphProblems covers the reference half of a scan: a
// zero root is damage, a declared pointer position holding neither a pointer nor
// zero disagrees with its domain, and a target no region covers is a gap.
func TestInspectTranslatesTheGraphProblems(t *testing.T) {
	data := image(map[int]uint32{
		0x100: 0,          // unset root
		0x104: 0xFFFFFFFF, // neither pointer nor zero
		0x108: 0x08000300, // resolves past every declared region
		0x10C: 0x08000210, // resolves inside the declared region
	}, 0x400)
	report := diagnostic.Inspect(diagnostic.Input{
		Data: data,
		Graph: graph(
			data,
			rootSite(0x100),
			rootSite(0x104),
			rootSite(0x108),
			rootSite(0x10C),
		),
	})
	if got, want := report.Count(diagnostic.UnsetRoot), 1; got != want {
		t.Fatalf("unset roots: %d, want %d", got, want)
	}
	if got, want := report.Count(diagnostic.NotAPointer), 1; got != want {
		t.Fatalf("not a pointer: %d, want %d", got, want)
	}
	if got, want := report.Count(diagnostic.UnknownTarget), 1; got != want {
		t.Fatalf("unknown target: %d, want %d", got, want)
	}
	// The site that resolves inside a declared region is a normal reference and
	// produces nothing.
	for _, finding := range report.Findings {
		if finding.Where == 0x10C {
			t.Fatalf("a resolved reference was reported: %+v", finding)
		}
	}
	// A zero pointer inside a record is how an unset optional field is recorded,
	// so only roots earn a finding.
	row := references.Site{
		Address: 0x120,
		Owner: romwrite.Owner{
			Resource: "items",
			ID:       3,
		},
		Pointer: true,
	}
	report = diagnostic.Inspect(diagnostic.Input{
		Data: image(map[int]uint32{
			0x120: 0,
			0x200: 0,
		}, 0x400),
		Graph: graph(image(map[int]uint32{
			0x120: 0,
			0x200: 0,
		}, 0x400), row),
	})
	if got := report.Count(diagnostic.UnsetRoot); got != 0 {
		t.Fatalf("an unset record field was reported: %d", got)
	}
	// Every finding keeps the severity that decides how loudly to show it.
	for _, finding := range report.Findings {
		if finding.Code != diagnostic.UnknownTarget &&
			finding.Severity == diagnostic.Note {
			t.Fatalf("unexpected note: %+v", finding)
		}
	}
}

// textInput builds a table whose single field is a text reference.
func textInput(value uint16, count int) diagnostic.Input {
	row := records.Row{
		ID:      2,
		Address: 0x300,
	}
	table := records.Table{
		Address: 0x300,
		Stride:  2,
		Count:   1,
		Kind:    records.Items,
		Fields: []records.Field{
			{
				ID:     "name_id",
				Offset: 0,
				Width:  2,
				Text:   text.Name,
			},
		},
		Rows: []records.Row{row},
	}
	data := make([]byte, 0x400)
	data[0x300] = byte(value & 0xFF)
	data[0x301] = byte(value >> 8)
	return diagnostic.Input{
		Data:   data,
		Tables: []records.Table{table},
		Texts: text.Table{
			Address: 0x200,
			Count:   count,
		},
	}
}

// TestInspectReportsTextReferencesBeyondTheTable covers the record half: a text
// reference the table cannot satisfy is an error carrying the value and the
// limit; zero means "no text" and a satisfied reference is normal.
func TestInspectReportsTextReferencesBeyondTheTable(t *testing.T) {
	report := diagnostic.Inspect(textInput(5, 3))
	findings := report.Severe(diagnostic.Error)
	if len(findings) != 1 {
		t.Fatalf("findings: %+v", report.Findings)
	}
	finding := findings[0]
	if finding.Code != diagnostic.TextOutOfRange ||
		finding.Owner != (romwrite.Owner{
			Resource: "items",
			ID:       2,
		}) ||
		finding.Record != 2 || finding.Field != "name_id" ||
		finding.Where != 0x300 || finding.Value != 5 || finding.Limit != 3 {
		t.Fatalf("finding: %+v", finding)
	}
	for _, value := range []uint16{0, 2} {
		if got := len(
			diagnostic.Inspect(textInput(value, 3)).Findings,
		); got != 0 {
			t.Fatalf("value %d: %d findings", value, got)
		}
	}
	// A text table this build could not locate skips the check instead of
	// reporting every reference in the image.
	if got := len(diagnostic.Inspect(textInput(5, 0)).Findings); got != 0 {
		t.Fatalf("missing table: %d findings", got)
	}
}

// TestInspectReportsUnreadableTables covers the first thing an operator has to
// see: a table whose pointer leads nowhere leaves its whole resource unreadable.
func TestInspectReportsUnreadableTables(t *testing.T) {
	table := records.Table{
		Address: 0,
		Stride:  0,
		Count:   0,
		Kind:    records.Units,
		Pointer: 0x1A0,
		Err:     edit.ErrLayout,
	}
	report := diagnostic.Inspect(diagnostic.Input{
		Data:   make([]byte, 0x400),
		Tables: []records.Table{table},
	})
	findings := report.Severe(diagnostic.Error)
	if len(findings) != 1 {
		t.Fatalf("findings: %+v", report.Findings)
	}
	finding := findings[0]
	if finding.Code != diagnostic.UnreadableTable ||
		finding.Owner != (romwrite.Owner{
			Resource: "units",
			ID:       -1,
		}) ||
		finding.Where != 0x1A0 {
		t.Fatalf("finding: %+v", finding)
	}
}

// TestReportOrdersByAddress covers the report order the interface relies on:
// findings are grouped by where they are, then by code, so two scans of one image
// show the same list.
func TestReportOrdersByAddress(t *testing.T) {
	input := textInput(5, 3)
	input.Tables = append(input.Tables, records.Table{
		Kind:    records.Units,
		Pointer: 0x100,
		Err:     edit.ErrLayout,
	})
	first := diagnostic.Inspect(input).Findings
	second := diagnostic.Inspect(input).Findings
	if len(first) != 2 {
		t.Fatalf("findings: %+v", first)
	}
	for index := range first {
		if first[index] != second[index] {
			t.Fatal("two scans disagree")
		}
	}
	if first[0].Where != 0x100 || first[1].Where != 0x300 {
		t.Fatalf("order: %+v", first)
	}
}

// TestInspectChecksScriptOperands covers the operands the event index reaches: a
// text operand past the table, a word that claims to be a pointer and leaves the
// image, an operand that names no resource at all, and a pointer into bytes no
// resource covers.
func TestInspectChecksScriptOperands(t *testing.T) {
	data := make([]byte, 0x1000)
	graph := references.New(data, []references.Node{
		{
			Start: 0x800,
			End:   0x880,
			Owner: romwrite.Owner{
				Resource: "events",
			},
		},
	}, nil)
	inputs := []event.ScriptOperand{
		// A text operand past the table.
		{
			Field:   "text",
			Target:  event.ScriptTextTarget,
			Value:   9,
			Address: 0x100,
			Scope:   1,
		},
		// A pointer past the end of the image.
		{
			Field:   "event",
			Target:  event.ScriptEventTarget,
			Value:   0x08800000,
			Address: 0x110,
			Scope:   1,
		},
		// A plain index: not a pointer, so it names no resource and is not a
		// finding.
		{
			Field:   "unit",
			Target:  event.ScriptDeploymentTarget,
			Value:   2,
			Address: 0x120,
			Scope:   1,
		},
		// A pointer into bytes no resource covers.
		{
			Field:   "movement",
			Target:  event.ScriptMovementTarget,
			Value:   0x08000900,
			Address: 0x130,
			Scope:   1,
		},
	}
	report := diagnostic.Inspect(diagnostic.Input{
		Data:  data,
		Graph: graph,
		Texts: text.Table{
			Address: 0x200,
			Count:   4,
		},
		Scripts: inputs,
	})
	if got, want := report.Count(diagnostic.TextOutOfRange), 1; got != want {
		t.Fatalf("text operands: %d, want %d", got, want)
	}
	if got, want := report.Count(diagnostic.ScriptPointer), 1; got != want {
		t.Fatalf("script pointers: %d, want %d", got, want)
	}
	if got, want := report.Count(diagnostic.UnknownTarget), 1; got != want {
		t.Fatalf("unknown targets: %d, want %d", got, want)
	}
	// The findings name the instruction and the scope rather than the table.
	for _, finding := range report.Findings {
		if finding.Owner != (romwrite.Owner{
			Resource: "event.script",
			ID:       1,
		}) {
			t.Fatalf("owner: %+v", finding)
		}
		if finding.Code == diagnostic.UnknownTarget && finding.Target != 0x900 {
			t.Fatalf("unknown target: %+v", finding)
		}
	}
	// A text table this build could not locate leaves script text operands alone.
	report = diagnostic.Inspect(diagnostic.Input{
		Data:    data,
		Graph:   graph,
		Scripts: inputs[:1],
	})
	if got := report.Count(diagnostic.TextOutOfRange); got != 0 {
		t.Fatalf("missing table: %d", got)
	}
}

// TestInspectCollapsesOneOperandReachedTwice covers the deduplication: the same
// instruction reached through two scopes is one place in the image.
func TestInspectCollapsesOneOperandReachedTwice(t *testing.T) {
	operand := event.ScriptOperand{
		Field:   "event",
		Target:  event.ScriptEventTarget,
		Value:   0x08000900,
		Address: 0x130,
		Scope:   1,
	}
	second := operand
	second.Scope = 2
	data := make([]byte, 0x1000)
	report := diagnostic.Inspect(diagnostic.Input{
		Data:    data,
		Graph:   references.New(data, nil, nil),
		Scripts: []event.ScriptOperand{operand, second},
	})
	if len(report.Findings) != 1 {
		t.Fatalf("findings: %+v", report.Findings)
	}
}

// TestInspectChecksImagePayloads covers the geometry half: a plain sheet has to
// be in the image, and a compressed stream has to decode to the size the domain
// declares.
func TestInspectChecksImagePayloads(t *testing.T) {
	data := make([]byte, 0x400)
	plain := []byte{0xAA, 0xBB, 0xCC, 0xDD}
	copy(data[0x200:], plain)
	encoded, err := gba.CompressLZ77(make([]byte, 0x40))
	if err != nil {
		t.Fatal(err)
	}
	copy(data[0x300:], encoded)
	cases := []struct {
		name  string
		image diagnostic.Image
		want  bool
	}{
		{"plain fits", diagnostic.Image{
			At:   0x200,
			Size: 4,
		}, false},
		{"plain past end", diagnostic.Image{
			At:   0x3FE,
			Size: 4,
		}, true},
		{
			"stream fits",
			diagnostic.Image{
				At:         0x300,
				Size:       0x40,
				Compressed: true,
			},
			false,
		},
		{
			"stream too small",
			diagnostic.Image{
				At:         0x300,
				Size:       0x80,
				Compressed: true,
			},
			true,
		},
	}
	for _, test := range cases {
		report := diagnostic.Inspect(diagnostic.Input{
			Data:   data,
			Images: []diagnostic.Image{test.image},
		})
		found := report.Count(diagnostic.ImagePayload) == 1
		if found != test.want {
			t.Fatalf(
				"%s: %d findings",
				test.name,
				report.Count(diagnostic.ImagePayload),
			)
		}
	}
	finding := diagnostic.Inspect(diagnostic.Input{
		Data: data,
		Images: []diagnostic.Image{
			{
				Owner: romwrite.Owner{
					Resource: "itemicon",
				},
				At:         0x300,
				Size:       0x80,
				Compressed: true,
			},
		},
	}).Findings[0]
	if finding.Where != 0x300 || finding.Limit != 0x80 || finding.Value == 0 {
		t.Fatalf("finding: %+v", finding)
	}
}

// TestInspectChecksConditionTexts covers what a condition list entry names: a
// text ID past the table is an error at the entry, and one the table holds is
// normal. Flags are not compared, because their validity is configuration data
// this build does not carry.
func TestInspectChecksConditionTexts(t *testing.T) {
	condition := diagnostic.Condition{
		Owner: romwrite.Owner{
			Resource: "event.conditions",
			ID:       1,
		},
		Address: 0x180,
		Texts:   []uint16{1, 7},
	}
	report := diagnostic.Inspect(diagnostic.Input{
		Data: make([]byte, 0x400),
		Texts: text.Table{
			Address: 0x200,
			Count:   4,
		},
		Conditions: []diagnostic.Condition{condition},
	})
	findings := report.Severe(diagnostic.Error)
	if len(findings) != 1 {
		t.Fatalf("findings: %+v", report.Findings)
	}
	finding := findings[0]
	if finding.Code != diagnostic.TextOutOfRange || finding.Where != 0x180 ||
		finding.Value != 7 || finding.Limit != 4 ||
		finding.Owner != condition.Owner {
		t.Fatalf("finding: %+v", finding)
	}
	// A table this build could not locate leaves condition texts alone.
	report = diagnostic.Inspect(diagnostic.Input{
		Data:       make([]byte, 0x400),
		Conditions: []diagnostic.Condition{condition},
	})
	if got := report.Count(diagnostic.TextOutOfRange); got != 0 {
		t.Fatalf("missing table: %d", got)
	}
}
