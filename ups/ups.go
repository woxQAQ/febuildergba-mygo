// Package ups reads and writes the UPS patch format: the difference between two
// images, recorded as runs of differing bytes so a patch carries no unchanged data.
package ups

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
)

// Magic begins every patch.
const Magic = "UPS1"

var (
	// ErrFormat reports bytes that are not a patch this package writes or reads.
	ErrFormat = errors.New("ups: not a UPS patch")
	// ErrChecksum reports a patch whose recorded image does not match the one supplied.
	ErrChecksum = errors.New("ups: checksum mismatch")
	// ErrTruncated reports a result shorter than its source, which no hunk can express.
	ErrTruncated = errors.New("ups: the result is shorter than its source")
)

// Patch is one difference between a source image and its modified form.
type Patch struct {
	// Source and Result are the checksums the format records, in file order.
	Source uint32
	Result uint32
	// Bytes is the patch body: hunks of encoded skip and difference runs.
	Bytes []byte
}

// Create records the difference between source and result. A result longer than its
// source is carried as a hunk that starts at the source's end; a shorter one is refused,
// because the format records no length and a hunk cannot take bytes away.
func Create(source, result []byte) ([]byte, error) {
	if len(result) < len(source) {
		return nil, ErrTruncated
	}
	body := make([]byte, 0, len(result)/64+len(Magic)+8)
	body = append(body, Magic...)
	previous := 0
	// A hunk begins at the first byte that differs and ends where the images agree
	// again, which is what the format's zero byte marks.
	for at := 0; at < max(len(source), len(result)); {
		if at < len(source) && at < len(result) && source[at] == result[at] {
			at++
			continue
		}
		start := at
		for at < max(len(source), len(result)) {
			if at < len(source) && at < len(result) &&
				source[at] == result[at] {
				break
			}
			at++
		}
		body = appendNumber(body, start-previous)
		for offset := start; offset < at; offset++ {
			body = append(body, differenceAt(source, result, offset))
		}
		body = append(body, 0)
		previous = at
	}
	body = binary.LittleEndian.AppendUint32(body, crc32.ChecksumIEEE(source))
	body = binary.LittleEndian.AppendUint32(body, crc32.ChecksumIEEE(result))
	return body, nil
}

// differenceAt is the byte a patch stores at offset: the XOR where both images hold a
// byte, and the result's own byte past the source's end.
func differenceAt(source, result []byte, offset int) byte {
	if offset >= len(source) {
		return result[offset]
	}
	if offset >= len(result) {
		return source[offset]
	}
	return source[offset] ^ result[offset]
}

// Read checks a patch's magic and checksums against the image it applies to.
func Read(patch, source []byte) (Patch, error) {
	result := Patch{}
	if len(patch) < len(Magic)+8 || string(patch[:len(Magic)]) != Magic {
		return result, ErrFormat
	}
	body := patch[len(Magic) : len(patch)-8]
	result.Bytes = bytes.Clone(body)
	result.Source = binary.LittleEndian.Uint32(patch[len(patch)-8:])
	result.Result = binary.LittleEndian.Uint32(patch[len(patch)-4:])
	if result.Source != crc32.ChecksumIEEE(source) {
		return result, ErrChecksum
	}
	return result, nil
}

// Apply writes the patch over source and checks that the outcome is the image the patch
// recorded. A patch whose result does not match is not applied: the difference is
// correct or it is not.
func Apply(patch, source []byte) ([]byte, error) {
	parsed, err := Read(patch, source)
	if err != nil {
		return nil, err
	}
	result := bytes.Clone(source)
	at := 0
	output := 0
	for at < len(parsed.Bytes) {
		skip, next, ok := readNumber(parsed.Bytes, at)
		if !ok {
			return nil, ErrFormat
		}
		at = next
		output += skip
		if at >= len(parsed.Bytes) {
			break
		}
		for at < len(parsed.Bytes) && parsed.Bytes[at] != 0 {
			value := parsed.Bytes[at]
			at++
			for len(result) <= output {
				result = append(result, 0)
			}
			if output < len(source) {
				result[output] = source[output] ^ value
			} else {
				result[output] = value
			}
			output++
		}
		// The zero byte ends the hunk, and the next hunk starts one byte later.
		if at < len(parsed.Bytes) {
			at++
		}
	}
	if crc32.ChecksumIEEE(result) != parsed.Result {
		return nil, ErrChecksum
	}
	return result, nil
}

// appendNumber writes the format's variable-length number: seven bits at a time, with
// the continuation bit set and the remainder decremented, which is what makes the
// encoding unique.
func appendNumber(body []byte, value int) []byte {
	for {
		part := byte(value & 0x7F)
		value >>= 7
		if value == 0 {
			return append(body, part)
		}
		body = append(body, 0x80|part)
		value--
	}
}

// readNumber reads what appendNumber wrote. Each continuation byte carries seven bits
// and a running carry, because the encoder decrements what it has left before the next
// byte; the decoder adds the same carry back.
func readNumber(body []byte, at int) (int, int, bool) {
	value := 0
	shift := 1
	for {
		if at >= len(body) {
			return 0, at, false
		}
		part := body[at]
		at++
		value += int(part&0x7F) * shift
		if part&0x80 == 0 {
			return value, at, true
		}
		shift <<= 7
		value += shift
		if shift > 1<<28 {
			return 0, at, false
		}
	}
}
