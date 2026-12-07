package sound

import (
	"encoding/binary"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// A direct sound wave is a sixteen-byte header followed by its samples: eight-bit mono
// PCM, or blocks of four-bit deltas. The header's rate is stored shifted by ten bits,
// which is what the engine feeds the mixer.
const (
	waveHeader = 16
	// waveDPCM marks a wave whose payload is delta-coded.
	waveDPCM = 0x01
	// dpcmBlock is one delta block: an initial sample and thirty-two delta bytes, which
	// decode to sixty-four samples.
	dpcmBlock = 33
	// dpcmSamples is what one block decodes to.
	dpcmSamples = 64
)

// dpcmSteps maps a four-bit delta index onto the step it adds, the magnitude table the
// pinned decoder uses.
var dpcmSteps = [16]int{0, 1, 4, 9, 16, 25, 36, 49, -64, -49, -36, -25, -16, -9, -4, -1}

var ErrWave = fault.Code{
	ID:   "game.wave_unreadable",
	Kind: fault.InvalidData,
}

// Wave is a decoded sample: unsigned eight-bit mono data and the rate the header declares.
type Wave struct {
	Rate       int
	ExactRate  float64
	Samples    []byte
	Compressed bool
	Looped     bool
	LoopStart  int
	// Declared is the sample count the header records, which a compressed wave pads to
	// whole blocks.
	Declared int
}

// ReadWave decodes the wave a cartridge address names.
func ReadWave(data []byte, address int) (Wave, error) {
	at, ok := resolve(data, address)
	if !ok || !gba.Within(data, at, waveHeader) {
		return Wave{}, ErrWave
	}
	rawRate := gba.Uint32(data, at+4)
	declared := int(gba.Uint32(data, at+12))
	wave := Wave{
		Rate:      int(rawRate) / 1024,
		ExactRate: float64(rawRate) / 1024.0,
		Looped:    (gba.Uint16(data, at+2) & 0x4000) != 0,
		LoopStart: int(gba.Uint32(data, at+8)),
		Declared:  declared,
	}
	if declared < 0 || declared > 4<<20 || wave.Rate <= 0 {
		return Wave{}, ErrWave
	}
	if data[at] != waveDPCM {
		if !gba.Within(data, at+waveHeader, declared) {
			return Wave{}, ErrWave
		}
		wave.Samples = make([]byte, declared)
		for index := range wave.Samples {
			wave.Samples[index] = data[at+waveHeader+index] + 0x80
		}
		return wave, nil
	}
	wave.Compressed = true
	blocks := declared / dpcmSamples
	if declared%dpcmSamples != 0 {
		blocks++
	}
	if !gba.Within(data, at+waveHeader, blocks*dpcmBlock) {
		return Wave{}, ErrWave
	}
	wave.Samples = make([]byte, 0, blocks*dpcmSamples)
	sample := 0
	for block := range blocks {
		start := at + waveHeader + block*dpcmBlock
		// The block opens with the absolute sample the deltas start from.
		sample = int(data[start]) - 0x80
		wave.Samples = append(
			wave.Samples,
			byte(sample),
		) // #nosec G115 -- eight-bit output.
		for index := 1; index < dpcmBlock; index++ {
			value := data[start+index]
			// The first byte's high nibble is skipped: the pinned decoder treats the byte
			// after the initial sample as a single delta.
			if index != 1 {
				sample += dpcmSteps[(value>>4)&0x0F]
				wave.Samples = append(
					wave.Samples,
					byte(sample),
				) // #nosec G115 -- eight-bit output.
			}
			sample += dpcmSteps[value&0x0F]
			wave.Samples = append(
				wave.Samples,
				byte(sample),
			) // #nosec G115 -- eight-bit output.
		}
	}
	return wave, nil
}

// WAV renders the sample as a RIFF file: eight-bit mono PCM, so the bytes the engine
// stores are the bytes the file plays.
func (w Wave) WAV() []byte {
	if w.Rate <= 0 || len(w.Samples) == 0 {
		return nil
	}
	rate := uint32(
		w.Rate,
	) // #nosec G115 -- the reader bounds the rate to a positive int.16
	file := make([]byte, 0, 44+len(w.Samples))
	file = append(file, "RIFF"...)
	// #nosec G115 -- a wave payload is bounded by the image size.
	file = binary.LittleEndian.AppendUint32(file, uint32(36+len(w.Samples)))
	file = append(file, "WAVE"...)
	file = append(file, "fmt "...)
	file = binary.LittleEndian.AppendUint32(file, 16)
	file = binary.LittleEndian.AppendUint16(file, 1) // PCM
	file = binary.LittleEndian.AppendUint16(file, 1) // mono
	file = binary.LittleEndian.AppendUint32(file, rate)
	file = binary.LittleEndian.AppendUint32(file, rate)
	file = binary.LittleEndian.AppendUint16(file, 1)
	file = binary.LittleEndian.AppendUint16(file, 8)
	file = append(file, "data"...)
	// #nosec G115 -- a wave payload is bounded by the image size.
	file = binary.LittleEndian.AppendUint32(file, uint32(len(w.Samples)))
	return append(file, w.Samples...)
}
