package sound

import (
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// sampleReclaim is where an import may write over the record it replaces instead of
// appending a copy: the offset the row names and the extent the old header declares.
type sampleReclaim struct {
	At     int
	Extent int
}

// reclaimable reports whether a new record may replace the one the tone names. Reuse
// needs three things this image can prove: the row is the only place that names the
// record, no other word resolves into it, and the new record fits the extent the old
// header declares. Without all three the import appends, which is always safe but
// leaves the old bytes behind.
//
// The evidence mirrors what the free-space search requires of a run it offers — unclaimed
// and unnamed — applied to one record: the bytes are this row's, so replacing them says
// nothing about anything else. Claims are not consulted here; a write another domain
// declares fails at the plan and the import falls back to appending.
func reclaimable(
	data []byte,
	table Table,
	tone Tone,
	record []byte,
) (sampleReclaim, bool) {
	if tone.At < 0 || len(tone.Pointers) == 0 {
		return sampleReclaim{}, false
	}
	at, ok := gba.Pointer(data, tone.At+toneWords)
	if !ok {
		return sampleReclaim{}, false
	}
	extent, sized := sampleLength(data, at)
	if !sized || len(record) > extent {
		return sampleReclaim{}, false
	}
	own := tone.At + toneWords
	if namedByAnotherTone(data, table, at, own) ||
		pointedByAnotherWord(data, at, extent, own) {
		return sampleReclaim{}, false
	}
	return sampleReclaim{
		At:     at,
		Extent: extent,
	}, true
}

// namedByAnotherTone reports a tone row other than own that names the record, including
// the drum set and keysplit words: a row whose word reached these bytes means the bytes
// are that row's table, not this algorithm's sample.
func namedByAnotherTone(data []byte, table Table, at, own int) bool {
	address := uint32(
		0x08000000 + at,
	) // #nosec G115 -- the offset came from a resolving word.
	seen := make(map[int]bool, len(table.Songs))
	for _, song := range table.Songs {
		if song.VoiceGroup == 0 || seen[song.VoiceGroup] {
			continue
		}
		seen[song.VoiceGroup] = true
		group, err := ReadGroup(data, song.VoiceGroup)
		if err != nil {
			continue
		}
		for _, row := range group.Tones {
			for _, offset := range row.Pointers {
				site := row.At + offset
				if site == own || !gba.Within(data, site, 4) {
					continue
				}
				if gba.Uint32(data, site) == address {
					return true
				}
			}
		}
	}
	return false
}

// pointedByAnotherWord reports a four-aligned word outside the record that resolves into
// it. Words inside the record are its own header and samples, which say nothing about who
// names it.
func pointedByAnotherWord(data []byte, at, extent, own int) bool {
	end := at + extent
	for site := 0; site+4 <= len(data); site += 4 {
		if site >= at && site < end {
			continue
		}
		if site == own {
			continue
		}
		target, ok := gba.Pointer(data, site)
		if !ok || target < at || target >= end {
			continue
		}
		return true
	}
	return false
}
