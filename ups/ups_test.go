package ups_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/ups"
)

// TestCreateWritesTheDocumentedHunk checks the patch bytes against the format rather
// than against a round trip: magic, the skip number, the differing byte and the closing
// zero, then both checksums.
func TestCreateWritesTheDocumentedHunk(t *testing.T) {
	source := []byte("abc")
	result := []byte("abd")
	patch, err := ups.Create(source, result)
	if err != nil {
		t.Fatal(err)
	}
	expected := []byte("UPS1")
	expected = append(expected, 0x02)    // skip two bytes
	expected = append(expected, 'c'^'d') // the difference
	expected = append(expected, 0x00)    // the hunk ends here
	expected = binary.LittleEndian.AppendUint32(
		expected,
		crc32.ChecksumIEEE(source),
	)
	expected = binary.LittleEndian.AppendUint32(
		expected,
		crc32.ChecksumIEEE(result),
	)
	if !bytes.Equal(patch, expected) {
		t.Fatalf("patch = % x\nwant     % x", patch, expected)
	}
}

// TestApplyCarriesALongerResult covers the tail: a result longer than its source has no
// source bytes to differ from, so the patch stores the new bytes themselves.
func TestApplyCarriesALongerResult(t *testing.T) {
	source := []byte("ab")
	result := []byte("abXY")
	patch, err := ups.Create(source, result)
	if err != nil {
		t.Fatal(err)
	}
	applied, err := ups.Apply(patch, source)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(applied, result) {
		t.Fatalf("applied = % x", applied)
	}
}

// TestCreateRefusesTruncation covers the format's limit: hunks write bytes at rising
// offsets, so a result shorter than its source cannot be described, and a patch that
// claims to would fail its own checksum when applied.
func TestCreateRefusesTruncation(t *testing.T) {
	if _, err := ups.Create([]byte("abcdef"), []byte("ab")); !errors.Is(
		err,
		ups.ErrTruncated,
	) {
		t.Fatalf("truncating patch = %v", err)
	}
}

// TestApplyRefusesTheWrongImage covers the checksum: a patch is a difference from one
// image, and applying it to another would produce silent corruption.
func TestApplyRefusesTheWrongImage(t *testing.T) {
	patch, err := ups.Create([]byte("abc"), []byte("abd"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ups.Apply(patch, []byte("abc")); err != nil {
		t.Fatal(err)
	}
	if _, err := ups.Apply(patch, []byte("abd")); err == nil {
		t.Fatal("a patch applied to the wrong image")
	}
	if _, err := ups.Read([]byte("not a patch"), nil); err == nil {
		t.Fatal("garbage read as a patch")
	}
}

// TestCreateSkipsUnchangedRuns covers the compression the format exists for: one changed
// byte in a large image costs a skip number, not the image.
func TestCreateSkipsUnchangedRuns(t *testing.T) {
	source := bytes.Repeat([]byte{0x11}, 1<<16)
	result := bytes.Clone(source)
	result[0x8123] = 0x22
	patch, err := ups.Create(source, result)
	if err != nil {
		t.Fatal(err)
	}
	if len(patch) > 32 {
		t.Fatalf("patch = %d bytes", len(patch))
	}
	applied, err := ups.Apply(patch, source)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(applied, result) {
		t.Fatal("applied image differs")
	}
	// A skip past the first 0x7F bytes continues into a second number.
	if patch[4]&0x80 == 0 {
		t.Fatalf("skip number = % x", patch[4:8])
	}
}
