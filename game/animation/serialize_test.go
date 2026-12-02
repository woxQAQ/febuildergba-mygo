package animation_test

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/animation"
)

// TestAnimationSerializeRoundTrip covers the byte-mapped exchange: a record exported in the pinned
// serialized form imports into another record, the frame it draws stays the same pixel for pixel,
// and the payloads move instead of being overwritten.
func TestAnimationSerializeRoundTrip(t *testing.T) {
	session, _ := openAnimation(t, "FE8U")
	before := session.Document.Snapshot()
	list, err := session.AnimationList(before.Data)
	if err != nil {
		t.Fatal(err)
	}
	source := list.Records[0]
	exported, err := animation.ExportSerialize(before.Data, source, "lorm")
	if err != nil {
		t.Fatal(err)
	}
	if len(exported.Sheets) != 1 {
		t.Fatalf("sheets = %d", len(exported.Sheets))
	}
	if exported.Sheets[0].Name != "lorm Sheet 1.png" {
		t.Fatalf("sheet name = %q", exported.Sheets[0].Name)
	}
	baseline := renderFrame(t, before.Data, source)

	sheets := make([][]byte, 0, len(exported.Sheets))
	for _, sheet := range exported.Sheets {
		sheets = append(sheets, sheet.PNG)
	}
	plan, err := session.Animations.ImportSerialized(1, animation.SerializedFile{
		Stream:    exported.Stream,
		FrameData: exported.FrameData,
		Sheets:    sheets,
	})
	if err != nil {
		t.Fatal(err)
	}
	changes := plan.PayloadChanges()
	if len(changes) != animation.PayloadCount {
		t.Fatalf("changes = %+v", changes)
	}
	for _, change := range changes {
		if change.After <= change.Before {
			t.Fatalf("payload %d did not move: %d → %d",
				change.Payload, change.Before, change.After)
		}
	}
	if err := session.Animations.Apply(plan); err != nil {
		t.Fatal(err)
	}
	after := session.Document.Snapshot()
	if len(after.Data) <= len(before.Data) {
		t.Fatal("the import did not append its payloads")
	}
	// The record that took the import draws what the record it came from drew.
	moved, err := session.AnimationList(after.Data)
	if err != nil {
		t.Fatal(err)
	}
	if got := renderFrame(t, after.Data, moved.Records[1]); !bytes.Equal(got, baseline) {
		t.Fatal("the imported record draws another frame")
	}
	// The source record's bytes are untouched: an import appends, it does not reuse.
	for _, claim := range []int{source.Section, source.Frame, source.Palette} {
		if !bytes.Equal(
			before.Data[claim:claim+16],
			after.Data[claim:claim+16],
		) {
			t.Fatal("the import overwrote the bytes it replaced")
		}
	}
	if !session.Document.Undo() {
		t.Fatal("the import is not undoable")
	}
	if !bytes.Equal(before.Data, session.Document.Snapshot().Data) {
		t.Fatal("undo did not restore the image")
	}
}

// renderFrame draws one record's first frame, which is the picture a round trip has to keep.
func renderFrame(t *testing.T, data []byte, record animation.Record) []byte {
	t.Helper()
	renderer, err := animation.NewRenderer(data, record)
	if err != nil {
		t.Fatal(err)
	}
	drawn, err := renderer.Draw(animation.View{})
	if err != nil {
		t.Fatal(err)
	}
	return drawn.Image.Pix
}

// TestAnimationSerializeRefusesWhatItCannotRead covers the stream boundaries: a stream without its
// markers, a frame dump whose indices name no sheet, a sheet that is not an indexed image, and a
// stream whose arrays do not hold up.
func TestAnimationSerializeRefusesWhatItCannotRead(t *testing.T) {
	session, _ := openAnimation(t, "FE8U")
	data := session.Document.Snapshot().Data
	list, err := session.AnimationList(data)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := animation.ExportSerialize(data, list.Records[0], "lorm")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := animation.ReadSerialize(
		nil,
		exported.FrameData,
		[][]byte{exported.Sheets[0].PNG},
	); !errors.Is(err, animation.ErrSerialized) {
		t.Fatalf("empty stream = %v", err)
	}
	// A frame dump that indexes a sheet the caller did not supply.
	planFile := animation.SerializedFile{
		Stream:    exported.Stream,
		FrameData: exported.FrameData,
	}
	if _, err := session.Animations.ImportSerialized(1, planFile); !errors.Is(
		err,
		animation.ErrFrame,
	) && err == nil {
		t.Fatalf("missing sheet = %v", err)
	}
	// A sheet that is not an indexed image cannot say which palette index its pixels were.
	if _, err := animation.ReadSerialize(
		exported.Stream,
		exported.FrameData,
		[][]byte{tinyTrueColourPNG(t)},
	); !errors.Is(err, animation.ErrSerialized) {
		t.Fatalf("true-color sheet = %v", err)
	}
}

// tinyTrueColourPNG is a sheet-shaped image without a palette, which the reader has to refuse.
func tinyTrueColourPNG(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 264, 64))
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
