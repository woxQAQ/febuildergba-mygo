package sound_test

import (
	"encoding/binary"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/sound"
)

// waveAt writes a wave header plus payload at offset and points at it, so the reader can
// resolve it like it does in an image.
func waveAt(
	data []byte,
	at int,
	kind byte,
	rate, declared int,
	payload []byte,
) {
	data[at] = kind
	// #nosec G115 -- the test's own rates and lengths.
	binary.LittleEndian.PutUint32(data[at+4:], uint32(rate*1024))
	// #nosec G115 -- the test's own rates and lengths.
	binary.LittleEndian.PutUint32(data[at+12:], uint32(declared))
	copy(data[at+16:], payload)
}

// TestReadWaveDecodesPCM covers the uncompressed form: the stored bytes are the samples,
// offset to the unsigned range a WAV holds.
func TestReadWaveDecodesPCM(t *testing.T) {
	data := make([]byte, 0x200)
	waveAt(data, 0x100, 0x00, 13379, 4, []byte{0x00, 0x7F, 0x80, 0xFF})
	wave, err := sound.ReadWave(data, 0x08000100)
	if err != nil {
		t.Fatal(err)
	}
	if wave.Rate != 13379 || wave.Compressed {
		t.Fatalf("wave = %+v", wave)
	}
	want := []byte{0x80, 0xFF, 0x00, 0x7F}
	if string(wave.Samples) != string(want) {
		t.Fatalf("samples = % x", wave.Samples)
	}
	file := wave.WAV()
	if string(file[:4]) != "RIFF" || string(file[8:12]) != "WAVE" ||
		binary.LittleEndian.Uint32(file[24:]) != 13379 ||
		binary.LittleEndian.Uint32(file[40:]) != 4 {
		t.Fatalf("wav header = % x", file[:44])
	}
}

// TestReadWaveDecodesDeltas covers the delta form against the step table: a block of
// one-step nibbles must rise by one per sample, which is what the table says and what the
// pinned decoder's first-byte rule allows.
func TestReadWaveDecodesDeltas(t *testing.T) {
	data := make([]byte, 0x200)
	payload := make([]byte, 33)
	payload[0] = 0x80 // start at zero
	for index := 1; index < len(payload); index++ {
		payload[index] = 0x11 // both nibbles are step 1
	}
	waveAt(data, 0x100, 0x01, 8000, 64, payload)
	wave, err := sound.ReadWave(data, 0x08000100)
	if err != nil {
		t.Fatal(err)
	}
	if !wave.Compressed || len(wave.Samples) != 64 {
		t.Fatalf(
			"samples = %d compressed=%v",
			len(wave.Samples),
			wave.Compressed,
		)
	}
	// The first byte after the initial sample contributes one delta, not two.
	for index, sample := range wave.Samples {
		if sample != byte(index) {
			t.Fatalf("sample %d = %#x", index, sample)
		}
	}
}

// TestReadWaveRefusesATruncatedPayload covers the extent check: a declared length past the
// image is damage, not a short sample.
func TestReadWaveRefusesATruncatedPayload(t *testing.T) {
	data := make([]byte, 0x120)
	waveAt(data, 0x100, 0x00, 8000, 0x100, nil)
	if _, err := sound.ReadWave(data, 0x08000100); err == nil {
		t.Fatal("a wave running past the image was accepted")
	}
}
