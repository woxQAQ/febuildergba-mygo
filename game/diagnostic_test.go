package game_test

import (
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/diagnostic"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// TestDiagnoseReadsTheSameInterpretationAsThePages covers the wiring: the scan
// resolves the declarations and record tables of one snapshot, so clearing a table
// root is reported against the resource an operator would edit.
func TestDiagnoseReadsTheSameInterpretationAsThePages(t *testing.T) {
	session := testutil.Open(t, testutil.NameFixture())
	data := session.Document.Snapshot().Data
	root := session.Records.Table(records.Items).Pointer
	for _, finding := range session.Diagnose(data).Findings {
		if finding.Owner.Resource == string(records.Items) &&
			finding.Severity == diagnostic.Error {
			t.Fatalf("a healthy item table reported: %+v", finding)
		}
	}
	if err := session.Document.Apply(
		session.Document.State().Revision,
		"test",
		[]rom.Change{
			{
				Offset: root,
				Data:   make([]byte, 4),
			},
		},
	); err != nil {
		t.Fatal(err)
	}
	report := session.Diagnose(session.Document.Snapshot().Data)
	for _, finding := range report.Severe(diagnostic.Error) {
		if finding.Owner.Resource != string(records.Items) {
			continue
		}
		if finding.Code == diagnostic.UnsetRoot && finding.Where == root {
			return
		}
	}
	t.Fatalf("cleared table root not reported: %+v", report.Findings)
}

// TestDiagnoseFindsNoStrayPointerPositions covers the claim rule the scan
// exposed: a position is declared as a pointer site only when the domain read a
// pointer there. Synthetic layouts exercise the condition lists, deployment
// scripts and world-map directories that used to declare junk positions.
func TestDiagnoseFindsNoStrayPointerPositions(t *testing.T) {
	versions := []string{
		"FE8U",
		"FE8J",
		"FE7U",
		"FE7J",
		"FE6",
	}
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			session := testutil.Open(t, testutil.NewScriptTextFixture(version))
			report := session.Diagnose(session.Document.Snapshot().Data)
			for _, finding := range report.Findings {
				if finding.Code == diagnostic.NotAPointer {
					t.Fatalf("declared position holds no pointer: %+v", finding)
				}
				if finding.Code == diagnostic.ScriptPointer {
					t.Fatalf("script operand names nothing: %+v", finding)
				}
			}
		})
	}
}
