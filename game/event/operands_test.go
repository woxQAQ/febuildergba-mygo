package event_test

import (
	"slices"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
)

// TestOperandUsesEnumeratesWhatScriptsName covers the enumeration a diagnostic
// reads: text operands keep their IDs, a call keeps the pointer it jumps to, and
// the walk reports whether it read the whole graph.
func TestOperandUsesEnumeratesWhatScriptsName(t *testing.T) {
	fixture := testutil.NewScriptTextFixture("FE8U")
	session := testutil.Open(t, fixture)
	operands, complete := session.Events.OperandUses()
	if !complete {
		t.Fatal("a fixture walk should be complete")
	}
	var texts []int64
	textSites := make(map[int]bool)
	pointers := 0
	for _, operand := range operands {
		switch operand.Target {
		case event.ScriptTextTarget:
			texts = append(texts, operand.Value)
			textSites[operand.Address] = true
		case event.ScriptEventTarget:
			pointers++
			if operand.Value < 0x08000000 || operand.Value >= 0x0A000000 {
				t.Fatalf("call pointer: %+v", operand)
			}
		}
		// A chapter ID, or one of the independent directories; any other
		// negative scope would mean the walk invented a context.
		if operand.Scope < 0 && operand.Scope != event.WorldMapScripts &&
			operand.Scope != event.QuoteScripts {
			t.Fatalf("scope: %+v", operand)
		}
		if operand.Field == "" {
			t.Fatalf("field: %+v", operand)
		}
	}
	// The same instruction is reached through several entries, so values repeat;
	// the instructions they sit in do not.
	slices.Sort(texts)
	if want := []int64{
		1,
		2,
	}; !slices.Equal(slices.Compact(texts), want) {
		t.Fatalf("text operands: %v, want %v", texts, want)
	}
	if len(textSites) < 2 {
		t.Fatalf("text sites: %v", textSites)
	}
	if pointers == 0 {
		t.Fatal("the call operand was not enumerated")
	}
	// The enumeration is ordered by instruction, so a report built from it is
	// stable.
	for index := 1; index < len(operands); index++ {
		if operands[index-1].Address > operands[index].Address {
			t.Fatalf("unordered: %+v", operands[index-1])
		}
	}
}

// TestOperandUsesAgreesWithTheTextIndex covers the shared traversal: every text
// operand the enumeration finds is a text use the index reports, at the same
// instruction. Two traversals that drifted apart would show up here.
func TestOperandUsesAgreesWithTheTextIndex(t *testing.T) {
	fixture := testutil.NewScriptTextFixture("FE8U")
	session := testutil.Open(t, fixture)
	operands, _ := session.Events.OperandUses()
	checked := 0
	for _, operand := range operands {
		if operand.Target != event.ScriptTextTarget {
			continue
		}
		// #nosec G115 -- Text operands are bounded by the instruction width.
		uses, complete := session.Events.TextUses(uint16(operand.Value))
		if !complete {
			t.Fatalf("text index incomplete for %d", operand.Value)
		}
		found := slices.ContainsFunc(uses, func(use text.Use) bool {
			return use.Address == operand.Address && use.Field == operand.Field
		})
		if !found {
			t.Fatalf("operand %+v is not a text use: %+v", operand, uses)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no text operand to cross-check")
	}
}
