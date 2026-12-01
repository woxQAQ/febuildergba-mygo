package sound

import (
	"encoding/binary"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// ErrSample reports a file an import cannot turn into a record: not a RIFF wave, a
// compression the engine does not play from this header, or too few frames to
// describe.
var ErrSample = fault.Code{
	ID:   "game.sample_unimportable",
	Kind: fault.InvalidInput,
}

// sampleLimit bounds the frames one record declares, matching what the reader
// accepts, so an imported record stays readable.
const sampleLimit = 4 << 20

// EncodeSample turns a RIFF wave file into the record the engine reads: a sixteen
// byte header followed by signed eight-bit samples. Frames are mixed down to one
// channel and quantized, so a sixteen-bit stereo file works; the header keeps the
// file's own rate, because resampling is not part of an import.
//
// The header is the shape the pinned writer produces. The word at +0 stays zero:
// an imported sample does not loop and is not delta-coded. The rate is stored
// shifted by ten bits, the word at +8 is left zero as that writer leaves it, and
// the declared count is one less than the frames the file holds, because that
// writer starts the payload at the second frame and ends it with a zero byte the
// count does not cover.
func EncodeSample(file []byte) (record []byte, rate, frames int, err error) {
	rate, channels, bits, data, err := readWAV(file)
	if err != nil {
		return nil, 0, 0, err
	}
	width := bits / 8
	stride := channels * width
	frames = len(data) / stride
	if frames < 2 {
		return nil, 0, 0, ErrSample
	}
	if frames > sampleLimit {
		return nil, 0, 0, ErrSample
	}
	samples := make([]byte, frames)
	for frame := range frames {
		sum := 0
		for channel := range channels {
			at := frame*stride + channel*width
			if width == 1 {
				sum += int(data[at]) - 0x80
				continue
			}
			// #nosec G115 -- the stored pairs are signed samples; the conversion is the
			// interpretation, not an overflow.
			sum += int(int16(binary.LittleEndian.Uint16(data[at:]))) >> 8
		}
		// #nosec G115 -- the sum is bounded by one channel's eight-bit range.
		samples[frame] = byte(sum / channels)
	}
	record = make([]byte, waveHeader, waveHeader+frames)
	binary.LittleEndian.PutUint32(
		record[4:],
		uint32(rate<<10), // #nosec G115 -- readWAV bounds the rate.
	)
	binary.LittleEndian.PutUint32(
		record[12:],
		uint32(frames-1), // #nosec G115 -- sampleLimit bounds the count.
	)
	record = append(record, samples[1:]...)
	return append(record, 0), rate, frames, nil
}

// readWAV walks the chunks of a RIFF wave file and reports the fields an eight-bit
// record needs. Only uncompressed PCM is accepted: the engine plays eight-bit
// samples, and a file it cannot be reduced to would need a decoder that is not
// part of an import.
func readWAV(file []byte) (rate, channels, bits int, data []byte, err error) {
	if len(file) < 12 || string(file[0:4]) != "RIFF" ||
		string(file[8:12]) != "WAVE" {
		return 0, 0, 0, nil, ErrSample
	}
	format := 0
	for at := 12; at+8 <= len(file); {
		id := string(file[at : at+4])
		size := int(binary.LittleEndian.Uint32(file[at+4:]))
		start := at + 8
		if size < 0 || size > len(file)-start {
			// A chunk that claims more than the file holds keeps what is there,
			// which is how the pinned reader treats a truncated data chunk.
			size = len(file) - start
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return 0, 0, 0, nil, ErrSample
			}
			format = int(binary.LittleEndian.Uint16(file[start:]))
			channels = int(binary.LittleEndian.Uint16(file[start+2:]))
			rate = int(binary.LittleEndian.Uint32(file[start+4:]))
			bits = int(binary.LittleEndian.Uint16(file[start+14:]))
		case "data":
			data = file[start : start+size]
		}
		at = start + size
		if size%2 == 1 {
			at++
		}
	}
	if format != 1 || channels < 1 || channels > 8 || rate < 1 ||
		rate > sampleLimit || (bits != 8 && bits != 16) || len(data) == 0 {
		return 0, 0, 0, nil, ErrSample
	}
	return rate, channels, bits, data, nil
}

// SampleImport describes what an import writes: the record it appends and the tone
// row it repoints. The values are file offsets, which a review can compare with the
// row it names.
type SampleImport struct {
	// Group is the voice group the row belongs to, and Tone its index there.
	Group int
	Tone  int
	// Record is the appended record's offset and Length its bytes; Rate and
	// Samples describe what it declares.
	Record  int
	Length  int
	Rate    int
	Samples int
	// Previous is the record the row named before, zero when it named none.
	Previous int
	// Reused reports a record this image held that the import rewrote where it was,
	// because this row alone named it and the new record fit: no space is appended.
	Reused bool
	// PreviousLength is the extent the replaced record declared, zero when the import
	// appended.
	PreviousLength int
}

// PlanSampleImport encodes one wave file as a tone's sample: the record is appended
// and the row's first word is pointed at it. The type byte must carry a sample;
// an unclassified row keeps the meaning of its words unknown, so it is refused
// rather than overwritten. A row that names no sample, or one whose pointer does
// not resolve, is filled: the type established the word, and an import never reads
// what it replaces.
func (e *Editor) PlanSampleImport(
	d *Draft,
	songID, index int,
	file []byte,
) (plan *Plan, result SampleImport, err error) {
	defer func() {
		err = fault.Wrap(err, "sample.import", fault.Context{
			Resource: "voicegroup",
		})
	}()
	if d == nil {
		return nil, result, rom.ErrStale
	}
	if err = d.binding.Check(e.context); err != nil {
		return nil, result, err
	}
	if e.source.ProtectRange == nil {
		return nil, result, edit.ErrLayout
	}
	record, rate, frames, err := EncodeSample(file)
	if err != nil {
		return nil, result, err
	}
	group, err := d.Group(songID)
	if err != nil {
		return nil, result, err
	}
	if index < 0 || index >= len(group.Tones) {
		return nil, result, ErrValue
	}
	tone := group.Tones[index]
	if tone.At < 0 ||
		(tone.Kind != ToneDirectSound && tone.Kind != ToneWave) {
		return nil, result, ErrValue
	}
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, result, err
	}
	builder := romwrite.NewBuilder(image.Data, romwrite.Protection{
		Range: e.source.ProtectRange,
	})
	owner := d.owners[group.Address]
	result = SampleImport{
		Group:    group.Address,
		Tone:     index,
		Length:   len(record),
		Rate:     rate,
		Samples:  frames,
		Previous: int(tone.Words[0]),
	}
	// A record this image already holds and nothing else names is rewritten where it is:
	// the import then costs no space, and the row keeps naming the same offset.
	if reuse, ok := reclaimable(image.Data, d.table, tone, record); ok {
		if patchErr := builder.Patch(owner, reuse.At, record); patchErr == nil {
			result.Record = reuse.At
			result.Reused = true
			result.PreviousLength = reuse.Extent
			plan = &Plan{
				sample: &result,
			}
			plan.commit = edit.NewCommit(
				d.binding,
				"voicegroup",
				builder.Plan().Edit,
			)
			return plan, result, nil
		}
	}
	at, err := builder.Append(record)
	if err != nil {
		return nil, result, err
	}
	// #nosec G115 -- append bound the offset by rom.MaxSize.
	word := binary.LittleEndian.AppendUint32(nil, uint32(0x08000000+at))
	if err = builder.Patch(owner, tone.At+toneWords, word); err != nil {
		return nil, result, err
	}
	result.Record = at
	plan = &Plan{
		sample: &result,
	}
	plan.commit = edit.NewCommit(d.binding, "voicegroup", builder.Plan().Edit)
	return plan, result, nil
}
