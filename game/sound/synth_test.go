package sound_test

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/woxQAQ/febuildergba-mygo/game/sound"
)

const romBase = 0x08000000

// synthROM builds a minimal synthetic GBA image carrying a DirectSound sample,
// a PSG wave, a keysplit/drum sub-group, a voice group and a multi-track song.
func synthROM() ([]byte, sound.Song) {
	data := make([]byte, 0x4000)

	// 1. DirectSound looped sine-like wave at 0x1000 (rate = 16000 Hz, 64 samples).
	const waveAt = 0x1000
	const waveSamples = 64
	binary.LittleEndian.PutUint16(data[waveAt+0:], 0)            // PCM8
	binary.LittleEndian.PutUint16(data[waveAt+2:], 0x4000)       // looped
	binary.LittleEndian.PutUint32(data[waveAt+4:], 16000*1024)   // freq * 1024
	binary.LittleEndian.PutUint32(data[waveAt+8:], 0)            // loop start
	binary.LittleEndian.PutUint32(data[waveAt+12:], waveSamples) // size
	for i := range waveSamples {
		v := int(math.Sin(float64(i)/float64(waveSamples)*2*math.Pi) * 100)
		data[waveAt+16+i] = byte(v & 0xFF)
	}

	// 2. 16-byte 4-bit PSG wave at 0x1200.
	const psgWaveAt = 0x1200
	for i := range 16 {
		data[psgWaveAt+i] = 0xF0
	}

	// 3. Keysplit table at 0x1300 (maps all keys to sub-tone 0).
	const keyMapAt = 0x1300

	// 4. Sub-voicegroup at 0x1400 (tone 0: DirectSound; tone 36: drum hit).
	const subGroupAt = 0x1400
	writeDSTone := func(at int, key byte) {
		data[at+0] = 0x00
		data[at+1] = key
		data[at+2] = 0
		data[at+3] = 0
		binary.LittleEndian.PutUint32(data[at+4:], romBase+waveAt)
		// A=255, D=200, S=200, R=128
		binary.LittleEndian.PutUint32(data[at+8:], 0x80C8C8FF)
	}
	writeDSTone(subGroupAt, 60)
	writeDSTone(subGroupAt+36*sound.ToneSize, 48)

	// 5. Main voicegroup at 0x1800:
	//    0: DirectSound
	//    1: PSG Square (50% duty)
	//    2: PSG Wave
	//    3: Keysplit -> subGroupAt + keyMapAt
	//    4: Drum -> subGroupAt
	const groupAt = 0x1800
	writeDSTone(groupAt+0*sound.ToneSize, 60)
	// Tone 1: Square
	sq := groupAt + 1*sound.ToneSize
	data[sq+0] = 0x01
	data[sq+1] = 60
	binary.LittleEndian.PutUint32(data[sq+4:], 2)          // 50% duty
	binary.LittleEndian.PutUint32(data[sq+8:], 0x010C0100) // A=0, D=1, S=12, R=1
	// Tone 2: PSG Wave
	pw := groupAt + 2*sound.ToneSize
	data[pw+0] = 0x03
	data[pw+1] = 60
	binary.LittleEndian.PutUint32(data[pw+4:], romBase+psgWaveAt)
	binary.LittleEndian.PutUint32(data[pw+8:], 0x010C0100)
	// Tone 3: Keysplit
	ks := groupAt + 3*sound.ToneSize
	data[ks+0] = 0x40
	binary.LittleEndian.PutUint32(data[ks+4:], romBase+subGroupAt)
	binary.LittleEndian.PutUint32(data[ks+8:], romBase+keyMapAt)
	// Tone 4: Drum
	dr := groupAt + 4*sound.ToneSize
	data[dr+0] = 0x80
	binary.LittleEndian.PutUint32(data[dr+4:], romBase+subGroupAt)

	// 6. Track 0 at 0x2000: tempo 120 BPM (0x3C), voice 0, vol 100, pan left,
	//    loopStart at note 60 (24 ticks), wait 24, note 64 (24 ticks), wait 24,
	//    GOTO loopStart.
	const track0At = 0x2000
	const loopTarget = track0At + 8 // right after TEMPO, VOICE, VOL, PAN
	t0 := []byte{
		0xBB,
		60, // TEMPO 120 BPM
		0xBD,
		0, // VOICE 0 (DirectSound)
		0xBE,
		100, // VOL 100
		0xBF,
		0, // PAN hard left
		// loopTarget (offset +8):
		0xE7,
		60,
		100,  // NOTE 24 ticks, C4, vel 100
		0x98, // WAIT 24 ticks
		0xE7,
		64,
		100,  // NOTE 24 ticks, E4, vel 100
		0x98, // WAIT 24 ticks
		0xB2, // GOTO loopTarget
	}
	t0 = binary.LittleEndian.AppendUint32(t0, romBase+loopTarget)
	t0 = append(t0, 0xB1) // FINE
	copy(data[track0At:], t0)

	// 7. Track 1 at 0x2100: PSG square + pattern call + keysplit + drum, pan right.
	const track1At = 0x2100
	const pattAt = 0x2140
	patt := []byte{
		0xDC,
		67,
		90,   // NOTE 12 ticks, G4
		0x8C, // WAIT 12 ticks
		0xB4, // PEND
	}
	copy(data[pattAt:], patt)
	t1 := []byte{
		0xBD,
		1, // VOICE 1 (PSG Square)
		0xBE,
		90,
		0xBF,
		127,  // PAN hard right
		0xB3, // PATT pattAt
	}
	t1 = binary.LittleEndian.AppendUint32(t1, romBase+pattAt)
	t1 = append(t1,
		0xBD, 3, // Keysplit
		0xDC, 60, 90,
		0x8C,
		0xBD, 4, // Drum
		0xDC, 36, 100,
		0x8C,
		0xBD, 2, // PSG Wave
		0xDC, 72, 90,
		0x8C,
		0xB1, // FINE
	)
	copy(data[track1At:], t1)

	// 8. Song header at 0x0800.
	const headerAt = 0x0800
	data[headerAt+0] = 2  // 2 tracks
	data[headerAt+2] = 0  // priority
	data[headerAt+3] = 20 // reverb
	binary.LittleEndian.PutUint32(data[headerAt+4:], romBase+groupAt)
	binary.LittleEndian.PutUint32(data[headerAt+8:], romBase+track0At)
	binary.LittleEndian.PutUint32(data[headerAt+12:], romBase+track1At)

	song := sound.Song{
		ID:         1,
		Header:     romBase + headerAt,
		Tracks:     2,
		Reverb:     20,
		VoiceGroup: romBase + groupAt,
		TrackSlots: []int{headerAt + 8, headerAt + 12},
	}
	return data, song
}

func rmsStereo(buf []int16) (float64, float64) {
	var sumL, sumR float64
	n := len(buf) / 2
	for i := range n {
		l := float64(buf[i*2]) / 32768.0
		r := float64(buf[i*2+1]) / 32768.0
		sumL += l * l
		sumR += r * r
	}
	return math.Sqrt(sumL / float64(n)), math.Sqrt(sumR / float64(n))
}

func TestSynthRendersLoopingStereoAudioAndRespectsControls(t *testing.T) {
	data, song := synthROM()
	synth, err := sound.NewSynth(data, song, sound.SynthSampleRate)
	if err != nil {
		t.Fatalf("NewSynth failed: %v", err)
	}
	if !synth.HasLoop() {
		t.Fatalf("expected song with 0xB2 to report HasLoop")
	}
	// At 120 BPM (48 ticks/sec), 48 ticks is 1.0 second.
	if dur := synth.Duration(); dur < 900*time.Millisecond || dur > 1200*time.Millisecond {
		t.Fatalf("unexpected duration: %v", dur)
	}

	// Render 0.5s with both tracks unmuted -> both L and R channels carry signal.
	buf := make([]int16, sound.SynthSampleRate) // 0.5s stereo
	synth.Render(buf)
	l, r := rmsStereo(buf)
	if l < 0.01 || r < 0.01 {
		t.Fatalf("expected audible stereo signal, got rms L=%.4f R=%.4f", l, r)
	}

	// Muting track 0 (hard left) leaves right channel louder than left (minus small reverb bleed).
	synth.Reset()
	synth.SetTrackMuted(0, true)
	synth.Render(buf)
	lMuted, rMuted := rmsStereo(buf)
	if rMuted <= lMuted {
		t.Fatalf("expected right channel > left when track 0 muted, got L=%.4f R=%.4f", lMuted, rMuted)
	}
	synth.SetTrackMuted(0, false)

	// With loop enabled, rendering past 2x duration keeps playing without finishing.
	synth.Reset()
	synth.SetLoop(true)
	for range 6 {
		synth.Render(buf)
	}
	if synth.Finished() {
		t.Fatalf("expected looped synth to keep playing")
	}

	// Disabling loop lets the song finish cleanly within a few buffers.
	synth.SetLoop(false)
	for range 12 {
		synth.Render(buf)
		if synth.Finished() {
			break
		}
	}
	if !synth.Finished() {
		t.Fatalf("expected non-looping synth to finish")
	}

	// Seek rewinds and positions accurately.
	synth.Seek(500 * time.Millisecond)
	if synth.Finished() {
		t.Fatalf("expected synth not finished after seek to midpoint")
	}
	if pos := synth.Position(); pos < 450*time.Millisecond || pos > 550*time.Millisecond {
		t.Fatalf("unexpected position after seek: %v", pos)
	}
}

func TestToneSynthAndErrorRejection(t *testing.T) {
	data, song := synthROM()
	group, err := sound.ReadGroup(data, song.VoiceGroup)
	if err != nil {
		t.Fatalf("ReadGroup failed: %v", err)
	}
	toneSynth, err := sound.NewToneSynth(data, group.Tones[0], 60, 110, sound.SynthSampleRate)
	if err != nil {
		t.Fatalf("NewToneSynth failed: %v", err)
	}
	buf := make([]int16, sound.SynthSampleRate/2) // 0.25s stereo
	toneSynth.Render(buf)
	l, r := rmsStereo(buf)
	if l < 0.01 || r < 0.01 {
		t.Fatalf("expected audible tone preview, got rms L=%.4f R=%.4f", l, r)
	}

	if _, err := sound.NewSynth(data, sound.Song{
		Empty: true,
	}, sound.SynthSampleRate); !errors.Is(err, sound.ErrTrack) {
		t.Fatalf("expected ErrTrack for empty song, got %v", err)
	}
	if _, err := sound.NewToneSynth(data, sound.Tone{
		Kind: sound.ToneUnknown,
	}, 60, 100, sound.SynthSampleRate); !errors.Is(err, sound.ErrTone) {
		t.Fatalf("expected ErrTone for unknown tone, got %v", err)
	}
}
