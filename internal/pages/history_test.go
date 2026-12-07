package pages

import (
	"fmt"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/internal/components"
)

func TestNavHistoryBackForwardTruncateAndBounds(t *testing.T) {
	var h navHistory
	h.reset()

	if h.canBack() || h.canForward() {
		t.Fatalf("empty history should not allow back or forward")
	}

	var restored []string
	rec := func(page workspacePage, key string) {
		h.record(page, components.NavState{
			Key: key,
			Restore: func() {
				restored = append(restored, string(page)+":"+key)
			},
		})
	}

	rec(charactersPage, "units/1/0")
	// Duplicate key on same page is ignored.
	rec(charactersPage, "units/1/0")
	// Transient empty key on same page (e.g. empty search filter) is ignored.
	rec(charactersPage, "")
	if h.canBack() {
		t.Fatalf("expected single entry after duplicate and transient empty key")
	}

	rec(classesPage, "classes/2/0")
	rec(textsPage, "text/0014")
	if !h.canBack() || h.canForward() {
		t.Fatalf("expected canBack=true canForward=false")
	}

	// Step back twice.
	e, ok := h.back()
	if !ok || e.page != classesPage || e.key != "classes/2/0" {
		t.Fatalf("first back = (%+v, %v), want classes/2/0", e, ok)
	}
	e.restore()
	// Recording immediately after a restore frame is suppressed once.
	rec(classesPage, "classes/2/0")

	e, ok = h.back()
	if !ok || e.page != charactersPage || e.key != "units/1/0" {
		t.Fatalf("second back = (%+v, %v), want units/1/0", e, ok)
	}
	e.restore()
	rec(charactersPage, "units/1/0")

	if h.canBack() || !h.canForward() {
		t.Fatalf("expected canBack=false canForward=true at oldest entry")
	}

	// Step forward once.
	e, ok = h.forward()
	if !ok || e.page != classesPage || e.key != "classes/2/0" {
		t.Fatalf("forward = (%+v, %v), want classes/2/0", e, ok)
	}
	e.restore()
	rec(classesPage, "classes/2/0")

	// Navigating to a new destination truncates forward history.
	rec(songsPage, "song/5/0")
	if h.canForward() {
		t.Fatalf("expected forward stack truncated on new navigation")
	}
	e, ok = h.back()
	if !ok || e.page != classesPage {
		t.Fatalf("back after branch = (%+v, %v), want classesPage", e, ok)
	}

	// Verify bounded capacity.
	h.reset()
	for i := range maxNavHistory + 20 {
		rec(textsPage, fmt.Sprintf("text/%04X", i))
	}
	if len(h.entries) != maxNavHistory {
		t.Fatalf("history length = %d, want %d", len(h.entries), maxNavHistory)
	}
	if len(restored) != 3 {
		t.Fatalf("restored calls = %v, want 3 entries", restored)
	}
}
