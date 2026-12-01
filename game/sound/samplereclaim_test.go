package sound_test

import (
	"encoding/binary"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/internal/testutil"
)

// waveRecord builds the sixteen-byte header and payload the engine reads, written by
// hand so a test states the record it expects instead of asking the encoder for it.
func waveRecord(rate int, samples []byte) []byte {
	record := make([]byte, 16, 16+len(samples))
	// #nosec G115 -- a test's own rate.
	binary.LittleEndian.PutUint32(record[4:], uint32(rate<<10))
	// #nosec G115 -- a test's own sample count.
	binary.LittleEndian.PutUint32(record[12:], uint32(len(samples)-1))
	return append(record, samples...)
}

// fourFrames is the record an import of four frames writes: the payload starts at the
// second frame and ends with a zero byte the declared count does not cover.
var fourFrames = []byte{
	0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x7D, 0x00,
	0x00, 0x00, 0x00, 0x00,
	0x04, 0x00, 0x00, 0x00,
	0xC0, 0x00, 0x40, 0x7F, 0x00,
}

// TestSampleImportRewritesTheRecordThisRowAloneNames covers reclaiming: when the row is
// the only place that names the record and the new one fits, the bytes are rewritten in
// place, so the image does not grow and the row keeps naming the same offset.
func TestSampleImportRewritesTheRecordThisRowAloneNames(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	old := waveRecord(4000, make([]byte, 24))
	f.WriteAt(0x18B000, old)
	session := testutil.Open(t, f)
	sizeBefore := len(session.Document.Snapshot().Data)
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	file := wavFile(8000, 1, 8, []byte{0x00, 0x40, 0x80, 0xC0, 0xFF})
	plan, imported, err := session.Songs.PlanSampleImport(draft, 0, 0, file)
	if err != nil {
		t.Fatal(err)
	}
	if !imported.Reused || imported.Record != 0x18B000 ||
		imported.Previous != 0x0818B000 ||
		imported.PreviousLength != 16+23 ||
		imported.Length != len(fourFrames) {
		t.Fatalf("import = %+v", imported)
	}
	if err := session.Songs.Apply(plan); err != nil {
		t.Fatal(err)
	}
	data := session.Document.Snapshot().Data
	if len(data) != sizeBefore {
		t.Fatalf("the image grew by %d bytes", len(data)-sizeBefore)
	}
	if string(data[0x18B000:0x18B000+len(fourFrames)]) != string(fourFrames) {
		t.Fatalf("record = % x", data[0x18B000:0x18B000+len(fourFrames)])
	}
	// Bytes past the new record are left as they were: the import replaces a record, it
	// does not clear the space around it.
	tail := 0x18B000 + len(fourFrames)
	if string(
		data[tail:tail+2],
	) != string(
		old[len(fourFrames):len(fourFrames)+2],
	) {
		t.Fatalf("the old tail was cleared: % x", data[tail:tail+2])
	}
	if got := binary.LittleEndian.Uint32(data[0x186004:]); got != 0x0818B000 {
		t.Fatalf("pointer = %#x", got)
	}
	if !session.Document.Undo() {
		t.Fatal("the rewrite is not undoable")
	}
	restored := session.Document.Snapshot().Data
	if string(restored[0x18B000:0x18B000+len(old)]) != string(old) {
		t.Fatal("undo did not restore the record")
	}
}

// TestSampleImportAppendsWhenAnotherRowNamesTheRecord covers sharing: a record another
// song's tone also names is not rewritten, because that song would start playing the new
// sample. The import appends and takes only its own row.
func TestSampleImportAppendsWhenAnotherRowNamesTheRecord(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	f.WriteAt(0x18B000, waveRecord(4000, make([]byte, 24)))
	// Song 2's voice group names the same record.
	f.WritePointer(0x189004, 0x18B000)
	session := testutil.Open(t, f)
	before := session.Document.Snapshot().Data
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	plan, imported, err := session.Songs.PlanSampleImport(
		draft,
		0,
		0,
		wavFile(8000, 1, 8, []byte{0x00, 0x40, 0x80, 0xC0, 0xFF}),
	)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Reused || imported.Record == 0x18B000 {
		t.Fatalf("a shared record was rewritten: %+v", imported)
	}
	if err := session.Songs.Apply(plan); err != nil {
		t.Fatal(err)
	}
	data := session.Document.Snapshot().Data
	if string(data[0x18B000:0x18B018]) != string(before[0x18B000:0x18B018]) {
		t.Fatal("the shared record changed")
	}
	if got := binary.LittleEndian.Uint32(data[0x189004:]); got != 0x0818B000 {
		t.Fatalf("the other song's row moved to %#x", got)
	}
}

// TestSampleImportAppendsWhenAWordPointsIntoTheRecord covers the second piece of
// evidence: a word somewhere else in the image that resolves into the record may be a
// table naming these bytes, so the import does not overwrite them.
func TestSampleImportAppendsWhenAWordPointsIntoTheRecord(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	f.WriteAt(0x18B000, waveRecord(4000, make([]byte, 24)))
	// A word nothing here interprets, resolving inside the record.
	f.WritePointer(0x190000, 0x18B008)
	session := testutil.Open(t, f)
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	_, imported, err := session.Songs.PlanSampleImport(
		draft,
		0,
		0,
		wavFile(8000, 1, 8, []byte{0x00, 0x40, 0x80, 0xC0, 0xFF}),
	)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Reused {
		t.Fatalf("a named record was rewritten: %+v", imported)
	}
}

// TestSampleImportAppendsWhenTheRecordIsTooShort covers the fit rule: a longer import
// cannot replace a shorter record in place, because the bytes after it belong to
// something else.
func TestSampleImportAppendsWhenTheRecordIsTooShort(t *testing.T) {
	f := testutil.NewSongFixture("FE8U")
	f.WriteAt(0x18B000, waveRecord(4000, []byte{0x01, 0x02, 0x03}))
	session := testutil.Open(t, f)
	draft, err := session.Songs.NewDraft()
	if err != nil {
		t.Fatal(err)
	}
	_, imported, err := session.Songs.PlanSampleImport(
		draft,
		0,
		0,
		wavFile(8000, 1, 8, make([]byte, 40)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Reused {
		t.Fatalf("a record that does not fit was rewritten: %+v", imported)
	}
}
