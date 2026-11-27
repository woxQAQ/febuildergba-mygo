package text

import (
	"bytes"
	"errors"

	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// unhuffmanFlag marks an entry whose bytes are uncompressed. The community
// anti-Huffman patch replaces the decode routine with one that tests this bit
// before decoding, so a flagged pointer reads plain bytes instead of a code
// stream.
const unhuffmanFlag = 0x80000000

// Signature is one confirmed byte pattern at a file offset. Version files own
// the patterns; the format only compares them against a snapshot.
type Signature struct {
	Address int
	Bytes   []byte
}

// UnhuffmanInstalled reports whether a confirmed patched decode routine in the
// snapshot accepts uncompressed entries. Detection uses the given bytes, so an
// installer sees the result change after writing the patch in an earlier step.
func (f Format) UnhuffmanInstalled(data []byte) bool {
	for _, signature := range f.UnhuffmanSignatures {
		if gba.Within(data, signature.Address, len(signature.Bytes)) &&
			bytes.Equal(
				data[signature.Address:signature.Address+len(signature.Bytes)],
				signature.Bytes,
			) {
			return true
		}
	}
	return false
}

// unhuffmanStream writes units as plain bytes: one byte per unit, two bytes
// little-endian for units that carry a pair or a portrait argument, then the
// two zero bytes the patched routine expects.
func unhuffmanStream(units []textUnit) []byte {
	stream := make([]byte, 0, len(units)*2+2)
	for _, unit := range units {
		stream = append(
			stream,
			byte(unit.symbol),
		) // #nosec G115 -- low byte of a 16-bit code.
		if unit.symbol > 0xFF {
			stream = append(
				stream,
				byte(unit.symbol>>8),
			) // #nosec G115 -- high byte.
		}
	}
	return append(stream, 0, 0)
}

// streamFor encodes a description for one entry, falling back to uncompressed
// bytes only when the code tree cannot represent the content and the snapshot
// carries the patched decode routine. The second result is the pointer flag
// the entry needs.
func (f Format) streamFor(
	data []byte,
	entry int,
	units []textUnit,
) ([]byte, uint32, error) {
	stream, err := f.encodeTextUnits(data, entry, units, false)
	if err == nil {
		return stream, 0, nil
	}
	if !errors.Is(err, ErrTextEncoding) || !f.UnhuffmanInstalled(data) {
		return nil, 0, err
	}
	return unhuffmanStream(units), unhuffmanFlag, nil
}
