package sound_test

import (
	"encoding/binary"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
)

// wavFile builds a RIFF wave file around already-encoded samples, so a test states the
// bytes it hands the importer instead of reusing the readable form as its expectation.
func wavFile(rate, channels, bits int, samples []byte) []byte {
	width := bits / 8
	file := make([]byte, 0, 44+len(samples))
	file = append(file, "RIFF"...)
	// #nosec G115 -- a test's own file length.
	file = binary.LittleEndian.AppendUint32(file, uint32(36+len(samples)))
	file = append(file, "WAVE"...)
	file = append(file, "fmt "...)
	file = binary.LittleEndian.AppendUint32(file, 16)
	file = binary.LittleEndian.AppendUint16(file, 1) // PCM
	// #nosec G115 -- a test's own channel count.
	file = binary.LittleEndian.AppendUint16(file, uint16(channels))
	// #nosec G115 -- a test's own rate.
	file = binary.LittleEndian.AppendUint32(file, uint32(rate))
	// #nosec G115 -- a test's own rate.
	file = binary.LittleEndian.AppendUint32(file, uint32(rate*channels*width))
	// #nosec G115 -- a test's own frame width.
	file = binary.LittleEndian.AppendUint16(file, uint16(channels*width))
	// #nosec G115 -- a test's own sample width.
	file = binary.LittleEndian.AppendUint16(file, uint16(bits))
	file = append(file, "data"...)
	// #nosec G115 -- a test's own file length.
	file = binary.LittleEndian.AppendUint32(file, uint32(len(samples)))
	return append(file, samples...)
}

// TestSampleImportAppendsARecordAndRepointsTheRow covers the workflow an operator runs
// on a direct sound tone: the file becomes the record shape the pinned writer produces
// (rate shifted by ten bits, a count one below the frames, the payload starting at the
// second frame) and the row's first word names it.
func TestSampleImportAppendsARecordAndRepointsTheRow(t *testing.T) {
	session := testutil.Open(t, testutil.NewSongFixture("FE8U"))
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	// Tone 0 of the first group is a direct sound row pointing at 0x18B000.
	file := wavFile(8000, 1, 8, []byte{0x00, 0x40, 0x80, 0xC0, 0xFF})
	plan, imported, err := session.Songs.PlanSampleImport(draft, 0, 0, file)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Samples != 5 || imported.Rate != 8000 ||
		imported.Previous != 0x0818B000 ||
		imported.Length != 16+5 {
		t.Fatalf("import = %+v", imported)
	}
	if reported := plan.Sample(); reported == nil ||
		*reported != imported {
		t.Fatalf("plan sample = %v", reported)
	}
	if !plan.Current(session.Songs) {
		t.Fatal("a fresh plan reports stale")
	}
	if err := session.Songs.Apply(plan); err != nil {
		t.Fatal(err)
	}

	data := session.Document.Snapshot().Data
	at := imported.Record
	want := []byte{
		0x00,
		0x00,
		0x00,
		0x00, // no loop, not delta-coded
		0x00,
		0x00,
		0x7D,
		0x00, // 8000 << 10
		0x00,
		0x00,
		0x00,
		0x00, // the word the pinned writer leaves zero
		0x04,
		0x00,
		0x00,
		0x00, // four samples declared
		0xC0,
		0x00,
		0x40,
		0x7F,
		0x00, // frames two onwards, then the zero
	}
	if string(data[at:at+len(want)]) != string(want) {
		t.Fatalf("record = % x", data[at:at+len(want)])
	}
	pointer := binary.LittleEndian.Uint32(data[0x186004:])
	// #nosec G115 -- the plan bounded the offset by the image size.
	if pointer != uint32(0x08000000+at) {
		t.Fatalf("pointer = %#x, want %#x", pointer, 0x08000000+at)
	}
	wave, err := sound.ReadWave(data, int(pointer))
	if err != nil {
		t.Fatal(err)
	}
	if wave.Rate != 8000 || wave.Compressed ||
		string(wave.Samples) != string([]byte{0x40, 0x80, 0xC0, 0xFF}) {
		t.Fatalf("wave = %+v", wave)
	}

	if !session.Document.Undo() {
		t.Fatal("the import is not undoable")
	}
	if got := binary.LittleEndian.Uint32(
		session.Document.Snapshot().Data[0x186004:],
	); got != 0x0818B000 {
		t.Fatalf("undo left the pointer at %#x", got)
	}
}

// TestSampleImportMixesAndQuantizesSixteenBitStereo covers a file the engine cannot
// store as it stands: frames are averaged down to one channel and quantized to eight
// bits, which is what makes an ordinary stereo file usable.
func TestSampleImportMixesAndQuantizesSixteenBitStereo(t *testing.T) {
	session := testutil.Open(t, testutil.NewSongFixture("FE8U"))
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	// Two frames per sample, left then right, as little-endian pairs.
	frames := []byte{
		0x00,
		0x40,
		0x00,
		0xC0, // 16384 and -16384 average to 0
		0x00,
		0x01,
		0x00,
		0x01, // 256 and 256 average to 1
		0x00,
		0xFF,
		0x00,
		0xFF, // -256 and -256 average to -1
		0x00,
		0x7F,
		0x00,
		0x7F, // 32512 averages to 127
	}
	plan, imported, err := session.Songs.PlanSampleImport(
		draft,
		0,
		0,
		wavFile(13379, 2, 16, frames),
	)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Samples != 4 || imported.Rate != 13379 {
		t.Fatalf("import = %+v", imported)
	}
	if err := session.Songs.Apply(plan); err != nil {
		t.Fatal(err)
	}
	data := session.Document.Snapshot().Data
	want := []byte{0x01, 0xFF, 0x7F, 0x00}
	at := imported.Record + 16
	if string(data[at:at+len(want)]) != string(want) {
		t.Fatalf("payload = % x", data[at:at+len(want)])
	}
}

// TestSampleImportRefusesRowsWithoutASample covers the rows whose words mean something
// else: a square tone and an unclassified type keep their meaning, so the import stops
// instead of writing a pointer over them.
func TestSampleImportRefusesRowsWithoutASample(t *testing.T) {
	session := testutil.Open(t, testutil.NewSongFixture("FE8U"))
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	file := wavFile(8000, 1, 8, []byte{0x00, 0x40, 0x80})
	for _, index := range []int{1, 4, -1, 128} {
		if _, _, err := session.Songs.PlanSampleImport(
			draft,
			0,
			index,
			file,
		); err == nil {
			t.Fatalf("tone %d accepted an import", index)
		}
	}
	if _, _, err := session.Songs.PlanSampleImport(
		draft,
		0,
		0,
		[]byte("RIFF"),
	); err == nil {
		t.Fatal("a file that is not a wave was accepted")
	}
}

// TestSampleImportPlanGoesStale covers the two-step install: a plan frozen against one
// revision must not write after another edit moved the document on.
func TestSampleImportPlanGoesStale(t *testing.T) {
	session := testutil.Open(t, testutil.NewSongFixture("FE8U"))
	file := wavFile(8000, 1, 8, []byte{0x00, 0x40, 0x80})
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	stale, _, err := session.Songs.PlanSampleImport(draft, 0, 0, file)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := session.Songs.PlanSampleImport(draft, 2, 0, file)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Songs.Apply(second); err != nil {
		t.Fatal(err)
	}
	if stale.Current(session.Songs) {
		t.Fatal("a plan outlived the edit that followed it")
	}
	if err := session.Songs.Apply(stale); err == nil {
		t.Fatal("a stale import was applied")
	}
}
