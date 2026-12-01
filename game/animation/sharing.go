package animation

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// SharedPayload names bytes one record's payloads occupy that another record also names, so a
// write through one record would change both. The five words a record holds are its own; the
// bytes they name are not.
type SharedPayload struct {
	// Payload is the word the bytes belong to; Sheet marks a tile sheet a frame addresses,
	// which no ROM pointer reaches because the address lives inside the compressed frame
	// stream.
	Payload Payload
	Sheet   bool
	At      int
	// Records are the other records naming the same bytes, in row order.
	Records []int
}

// Sharing reports, per record, what its payloads share with other records of the same list.
// A record naming bytes alone is absent, so a page can tell the two cases apart without
// walking the list itself.
func (l List) Sharing(data []byte) map[int][]SharedPayload {
	// named holds every record that names one offset, in row order.
	named := make(map[int][]int, len(l.Records)*PayloadCount)
	sheets := make(map[int][]int, len(l.Records))
	for _, record := range l.Records {
		for payload := range PayloadCount {
			at := payloadOf(record, Payload(payload))
			if at >= 0 {
				named[at] = append(named[at], record.ID)
			}
		}
		sheets[record.ID] = sheetsOf(data, record)
		for _, sheet := range sheets[record.ID] {
			named[sheet] = append(named[sheet], record.ID)
		}
	}
	sharing := make(map[int][]SharedPayload, len(l.Records))
	for _, record := range l.Records {
		var shared []SharedPayload
		for payload := range PayloadCount {
			at := payloadOf(record, Payload(payload))
			others := witnesses(named, at, record.ID)
			if len(others) == 0 {
				continue
			}
			shared = append(shared, SharedPayload{
				Payload: Payload(payload),
				At:      at,
				Records: others,
			})
		}
		for _, sheet := range sheets[record.ID] {
			others := witnesses(named, sheet, record.ID)
			if len(others) == 0 {
				continue
			}
			shared = append(shared, SharedPayload{
				Sheet:   true,
				At:      sheet,
				Records: others,
			})
		}
		if len(shared) > 0 {
			sharing[record.ID] = shared
		}
	}
	return sharing
}

// witnesses lists the records other than one that name an offset.
func witnesses(named map[int][]int, at, id int) []int {
	if at < 0 {
		return nil
	}
	var others []int
	for _, record := range named[at] {
		if record == id || slices.Contains(others, record) {
			continue
		}
		others = append(others, record)
	}
	return others
}

// sheetsOf lists the tile sheets one record's frames address, read out of its decompressed
// frame stream. A record whose frame data does not decode names no sheets, which is the same
// state a page shows as "this frame does not draw".
func sheetsOf(data []byte, record Record) []int {
	if record.Frame < 0 || record.Frame >= len(data) {
		return nil
	}
	frameData, err := gba.DecompressLZ77(data[record.Frame:], payloadLimit)
	if err != nil {
		return nil
	}
	var sheets []int
	for _, frame := range framesOf(frameData, 0, len(frameData)) {
		offset, ok := resolve(data, frame.Graphics)
		if !ok || slices.Contains(sheets, offset) {
			continue
		}
		sheets = append(sheets, offset)
	}
	return sheets
}
