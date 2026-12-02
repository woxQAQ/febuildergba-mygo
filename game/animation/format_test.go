package animation_test

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/animation"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

func openAnimation(t *testing.T, version string) (*game.Session, animation.Format) {
	t.Helper()
	session := testutil.Open(t, testutil.NewAnimationFixture(version))
	return session, session.AnimationFormat()
}

// TestAnimationListReadsRowsAndTheirPayloads covers the list as a page needs it: names,
// the five payload offsets, and the compressed streams whose extents come from their own
// headers rather than from a guess.
func TestAnimationListReadsRowsAndTheirPayloads(t *testing.T) {
	for _, version := range testutil.Games() {
		t.Run(version.Name, func(t *testing.T) {
			session, format := openAnimation(t, version.Name)
			data := session.Document.Snapshot().Data
			list, err := session.AnimationList(data)
			if err != nil {
				t.Fatal(err)
			}
			// The fixture writes two readable rows and leaves a row of zeroes after them.
			if len(list.Records) != 2 {
				t.Fatalf("rows = %d, want 2", len(list.Records))
			}
			first := list.Records[0]
			if first.Name != "lorm_sp1" || first.Err != nil {
				t.Fatalf("first row = %+v", first)
			}
			fixture := testutil.NewAnimationFixture(version.Name)
			for name, want := range map[string][2]int{
				"section": {first.Section, fixture.GetPosition("animation_section")},
				"frame":   {first.Frame, fixture.GetPosition("animation_frame")},
				"right":   {first.Right, fixture.GetPosition("animation_right")},
				"left":    {first.Left, fixture.GetPosition("animation_left")},
				"palette": {first.Palette, fixture.GetPosition("animation_palette")},
			} {
				if want[0] != want[1] {
					t.Fatalf("%s = %#x, want %#x", name, want[0], want[1])
				}
			}
			claims := format.Claims(data)
			for _, stream := range []int{
				first.Frame,
				first.Right,
				first.Left,
				first.Palette,
			} {
				size, ok := animation.StreamSize(data, stream)
				if !ok || size <= 4 {
					t.Fatalf("stream %#x size = %d, %v", stream, size, ok)
				}
				if !coveredBy(claims, stream, stream+size) {
					t.Fatalf("claims do not cover the stream at %#x", stream)
				}
			}
			section := first.Section
			if !coveredBy(
				claims,
				section,
				section+animation.SectionSlots*4,
			) {
				t.Fatal("claims do not cover the section table")
			}
			if !coveredBy(claims, format.List, format.List+4) {
				t.Fatal("claims do not cover the list slot")
			}
		})
	}
}

func coveredBy(claims []romwrite.Claim, start, end int) bool {
	return slices.ContainsFunc(claims, func(claim romwrite.Claim) bool {
		return claim.Start <= start && end <= claim.End
	})
}

// TestAnimationListStopsWhereARowDoesNotRead covers the end of the scan: the table has no
// terminator, so the first row whose three required words do not resolve ends the list
// rather than becoming a row of damage.
func TestAnimationListStopsWhereARowDoesNotRead(t *testing.T) {
	session, format := openAnimation(t, "FE8U")
	data := session.Document.Snapshot().Data
	fixture := testutil.NewAnimationFixture("FE8U")
	broken := append([]byte(nil), data...)
	binary.LittleEndian.PutUint32(
		broken[fixture.GetPosition("animation_rows")+32+animation.RightWord:],
		0,
	)
	list, err := animation.Read(broken, format)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Records) != 1 {
		t.Fatalf("rows = %d, want 1", len(list.Records))
	}
}

// TestAnimationSPListNamesWhatAClassPlays covers the first step of the chain: a class word
// reaches item-or-weapon rows, and each row names a one-based list number.
func TestAnimationSPListNamesWhatAClassPlays(t *testing.T) {
	session, _ := openAnimation(t, "FE8U")
	data := session.Document.Snapshot().Data
	entries, err := animation.ReadSP(data, 0x081D8000)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	if entries[0].Value != 0x22 || entries[0].Selector != 0 ||
		entries[0].Animation != 1 || entries[0].AnimationID() != 0 {
		t.Fatalf("first entry = %+v", entries[0])
	}
	if entries[1].Value != 0x03 || entries[1].Selector != 1 ||
		entries[1].AnimationID() != 1 {
		t.Fatalf("second entry = %+v", entries[1])
	}
	// Class 1 names the list; class 0 names nothing.
	first := session.AnimationUsers(data, 0)
	if len(first) != 1 || first[0].Class != 1 || first[0].Entry.Selector != 0 {
		t.Fatalf("users of animation 0 = %+v", first)
	}
	second := session.AnimationUsers(data, 1)
	if len(second) != 1 || second[0].Entry.Selector != 1 {
		t.Fatalf("users of animation 1 = %+v", second)
	}
	if none := session.AnimationUsers(data, 2); len(none) != 0 {
		t.Fatalf("users of an unplayed animation = %+v", none)
	}
}

// TestAnimationClaimsNameTheRowOwner covers sharing: a row and its payloads belong to the
// animation, so another resource cannot write them without saying so.
func TestAnimationClaimsNameTheRowOwner(t *testing.T) {
	session, format := openAnimation(t, "FE8U")
	data := session.Document.Snapshot().Data
	list, err := session.AnimationList(data)
	if err != nil {
		t.Fatal(err)
	}
	claims := format.Claims(data)
	first := list.Records[0]
	var owners []int
	for _, claim := range claims {
		if claim.Start <= first.At &&
			first.At+animation.RecordSize <= claim.End &&
			claim.Owner.Resource == "battle_animation" {
			owners = append(owners, claim.Owner.ID)
		}
	}
	if !slices.Contains(owners, 0) {
		t.Fatalf("row 0 is not owned by animation 0: %v", owners)
	}
	if slices.Contains(owners, 1) {
		t.Fatalf("row 0 is also owned by animation 1: %v", owners)
	}
}

// TestAnimationSharingNamesTheBytesAnotherRecordAlsoUses covers what a write through one
// record would change elsewhere: the fixture's two rows name the same five payloads and the
// same tile sheet, so everything is shared until the record is made independent.
func TestAnimationSharingNamesTheBytesAnotherRecordAlsoUses(t *testing.T) {
	session, _ := openAnimation(t, "FE8U")
	data := session.Document.Snapshot().Data
	list, err := session.AnimationList(data)
	if err != nil {
		t.Fatal(err)
	}
	shared := list.Sharing(data)[0]
	if len(shared) != animation.PayloadCount+1 {
		t.Fatalf("record 0 shares %d payloads: %+v", len(shared), shared)
	}
	sheets := 0
	for _, one := range shared {
		if !slices.Contains(one.Records, 1) {
			t.Fatalf("record 0 shares %+v without record 1", one)
		}
		if one.Sheet {
			sheets++
		}
	}
	if sheets != 1 {
		t.Fatalf("shared tile sheets = %d", sheets)
	}
	// Making the record independent copies the section table and the four streams, so those
	// words stop being shared. The tile sheet is named from inside the compressed frame
	// stream and is not copied, which is what the remaining entry says.
	draft, err := session.Animations.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	if err := draft.Independent(0); err != nil {
		t.Fatal(err)
	}
	plan, err := session.Animations.Plan(draft)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Animations.Apply(plan); err != nil {
		t.Fatal(err)
	}
	data = session.Document.Snapshot().Data
	list, err = session.AnimationList(data)
	if err != nil {
		t.Fatal(err)
	}
	left := list.Sharing(data)[0]
	if len(left) != 1 || !left[0].Sheet ||
		!slices.Equal(left[0].Records, []int{1}) {
		t.Fatalf("after independence record 0 shares %+v", left)
	}
}

// TestAnimationScriptExportsThePinnedSyntax covers the text export: one section per mode, the body
// and weapon blocks paired, the frame lines naming the images the export wrote, and the command
// records written as their own letters.
func TestAnimationScriptExportsThePinnedSyntax(t *testing.T) {
	session, _ := openAnimation(t, "FE8U")
	data := session.Document.Snapshot().Data
	list, err := session.AnimationList(data)
	if err != nil {
		t.Fatal(err)
	}
	record := list.Records[0]
	exported, err := animation.ExportText(data, record, "lorm")
	if err != nil {
		t.Fatal(err)
	}
	text := string(exported.Script)
	if !strings.Contains(text, "/// - Mode 1") ||
		!strings.Contains(text, "/// - End of animation") {
		t.Fatalf("script = %q", text)
	}
	// Modes 2 and 4 never head a section: their frames belong to 1 and 3.
	if strings.Contains(text, "/// - Mode 2") ||
		strings.Contains(text, "/// - Mode 4") {
		t.Fatalf("script names a partner mode: %q", text)
	}
	// The fixture draws the same two frames in its first section, so one image line per frame.
	if len(exported.Frames) == 0 {
		t.Fatal("the export wrote no images")
	}
	first := exported.Frames[0]
	if first.Name != "lorm_000.png" || len(first.PNG) == 0 {
		t.Fatalf("first image = %+v", first)
	}
	// Every image line names an image the export wrote.
	for line := range strings.SplitSeq(text, "\n") {
		_, after, ok := strings.Cut(line, " p- ")
		if !ok {
			continue
		}
		name := strings.TrimSpace(after)
		found := false
		for _, frame := range exported.Frames {
			if frame.Name == name {
				found = true
			}
		}
		if !found {
			t.Fatalf("line names an image the export did not write: %q", line)
		}
	}
	parsed, err := animation.ParseText(exported.Script)
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := animation.NewRenderer(data, record)
	if err != nil {
		t.Fatal(err)
	}
	blocks := renderer.Blocks()
	if len(parsed.Blocks) != len(blocks) {
		t.Fatalf("blocks = %d, want %d", len(parsed.Blocks), len(blocks))
	}
	for index, block := range blocks {
		got := parsed.Blocks[index]
		if got.Mode != index {
			t.Fatalf("block %d has mode %d", index, got.Mode)
		}
		if len(got.Lines) != len(block.Steps) {
			t.Fatalf("block %d holds %d lines, want %d",
				index, len(got.Lines), len(block.Steps))
		}
		for step, line := range got.Lines {
			want := block.Steps[step]
			if line.Draws != want.Draws {
				t.Fatalf("block %d line %d draws = %v", index, step, line.Draws)
			}
			if line.Draws {
				if line.Wait != want.Wait || line.Image == "" {
					t.Fatalf("block %d frame %d = %+v", index, step, line)
				}
				continue
			}
			if line.Command != 0x85000000|want.Command&0xFFFFFF {
				t.Fatalf("block %d command %d = %#08x, want %#08x",
					index, step, line.Command, want.Command)
			}
		}
	}
}

// TestAnimationScriptRefusesWhatItCannotPlace covers the parse boundaries: a line whose shape is
// unknown, an unclosed loop, and a file with no sections.
func TestAnimationScriptRefusesWhatItCannotPlace(t *testing.T) {
	for name, content := range map[string]string{
		"unknown line":    "/// - Mode 1\nhello\n~~~\n",
		"frame no name":   "/// - Mode 1\n4 p-\n~~~\n",
		"unclosed loop":   "/// - Mode 1\nL\n4 p- a.png\n~~~\n",
		"bad command":     "/// - Mode 1\nCzz\n~~~\n",
		"nothing to read": "/// - End of animation\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := animation.ParseText([]byte(content)); err == nil {
				t.Fatalf("%q was accepted", content)
			}
		})
	}
	// A script whose comment carries the pinned file's headers still parses.
	parsed, err := animation.ParseText([]byte(
		"#######################################################\n" +
			"#001 lorm_sp1\n" +
			"/// - Mode 1\n" +
			"4 p- a.png\n" +
			"S1A\n" +
			"C05\n" +
			"~~~\n",
	))
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Blocks) != 1 || len(parsed.Blocks[0].Lines) != 3 {
		t.Fatalf("parsed = %+v", parsed.Blocks)
	}
	if !parsed.Blocks[0].Lines[0].Draws {
		t.Fatal("the frame line was not read as a frame")
	}
	if song := parsed.Blocks[0].Lines[1].Command; song != 0x85000000|0x1A<<8|0x48 {
		t.Fatalf("music command = %#08x", song)
	}
}
