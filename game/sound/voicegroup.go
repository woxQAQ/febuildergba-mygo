package sound

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// The voice group a song header names is a table of tones, each twelve bytes: the
// type byte, three parameter bytes and two words whose meaning depends on the
// type. The pinned instrument editor shows the parameters as B1, B2 and B3 for
// every type; they are the tone's base key, gate length and pan/sweep.
const (
	ToneSize = 12
	MaxTones = 128
	// toneParams is where the three parameter bytes start.
	toneParams = 1
	// toneWords is where the type-specific words start.
	toneWords = 4
)

// ToneKind is the type byte read into the name the pinned editor gives it.
type ToneKind uint8

const (
	ToneUnknown ToneKind = iota
	ToneDirectSound
	ToneWave
	ToneSquare
	ToneNoise
	ToneKeysplit
	ToneDrum
)

func (k ToneKind) String() string {
	switch k {
	case ToneDirectSound:
		return "direct_sound"
	case ToneWave:
		return "wave"
	case ToneSquare:
		return "square"
	case ToneNoise:
		return "noise"
	case ToneKeysplit:
		return "keysplit"
	case ToneDrum:
		return "drum"
	default:
		return "unknown"
	}
}

// kindOf decodes the type byte the way the pinned reader classifies it. The wave
// and square sets overlap on 0x03; a type that carries a sample is reported as the
// wave it must then point at.
func kindOf(data []byte, at int) ToneKind {
	switch data[at] {
	case 0x00, 0x08, 0x10, 0x18:
		return ToneDirectSound
	case 0x03, 0x0B:
		return ToneWave
	case 0x40:
		return ToneKeysplit
	case 0x80:
		return ToneDrum
	case 0x01, 0x02, 0x09, 0x0A, 0x0C:
		return ToneSquare
	case 0x04:
		return ToneNoise
	default:
		return ToneUnknown
	}
}

// Tone is one voice group row. The parameter bytes are editable; the words are
// read only, because what a pointer means depends on the type.
type Tone struct {
	Index int
	// Type is the raw type byte; Kind is that byte decoded.
	Type byte
	Kind ToneKind
	// Key, Length and Pan are the three parameter bytes: the base key the tone is
	// played at, its gate length, and the panning with its sweep bit.
	Key    byte
	Length byte
	Pan    byte
	// Words are the two type-specific words as read; Pointers says which of them
	// the type requires to resolve inside the image.
	Words    [2]uint32
	Pointers []int
	// At is the tone's offset in the image, and Err reports an unreadable row.
	At  int
	Err error
}

// Group is a voice group table as one image holds it.
type Group struct {
	Address int // cartridge address the song header names
	At      int // table offset in the image, -1 when unreadable
	Tones   []Tone
}

var ErrTone = fault.Code{
	ID:   "game.tone_unreadable",
	Kind: fault.InvalidData,
}

// ReadGroup reads the voice group a cartridge address names. A table that does not
// fit is truncated to the rows that do, and each row keeps whatever was readable.
func ReadGroup(data []byte, address int) (Group, error) {
	group := Group{
		Address: address,
		At:      -1,
	}
	at, ok := resolve(data, address)
	if !ok {
		return group, ErrData
	}
	group.At = at
	count := MaxTones
	if !gba.Within(data, at, ToneSize*MaxTones) {
		count = (len(data) - at) / ToneSize
	}
	for index := range count {
		entryAt := at + index*ToneSize
		if !gba.Within(data, entryAt, ToneSize) {
			break
		}
		group.Tones = append(group.Tones, readTone(data, index, entryAt))
	}
	return group, nil
}

func readTone(data []byte, index, at int) Tone {
	tone := Tone{
		Index:  index,
		Type:   data[at],
		Kind:   kindOf(data, at),
		Key:    data[at+toneParams],
		Length: data[at+toneParams+1],
		Pan:    data[at+toneParams+2],
		At:     at,
	}
	tone.Words[0] = gba.Uint32(data, at+toneWords)
	tone.Words[1] = gba.Uint32(data, at+toneWords+4)
	switch tone.Kind {
	case ToneDirectSound, ToneWave, ToneDrum:
		tone.Pointers = []int{toneWords}
	case ToneKeysplit:
		// A keysplit names four groups of subtones; the pinned reader requires the
		// first two words to be pointers, which is what a damaged table loses first.
		tone.Pointers = []int{toneWords, toneWords + 4}
	}
	for _, offset := range tone.Pointers {
		if _, ok := gba.Pointer(data, at+offset); !ok {
			tone.Err = ErrTone
		}
	}
	return tone
}

// Pointed reports whether the tone's word at w resolves inside the image, for
// readers that follow it.
func (t Tone) Pointed(data []byte, index int) bool {
	if index < 0 || index > 1 {
		return false
	}
	_, ok := gba.Pointer(data, t.At+toneWords+index*4)
	return ok
}

// voiceOwner names a voice group. Songs share groups, so the group is its own
// resource: the index is its place among the distinct addresses the table names,
// which is stable for one image and readable in a claim list.
func voiceOwner(index int) romwrite.Owner {
	return romwrite.Owner{
		Resource: "voicegroup",
		ID:       index,
	}
}

// VoiceOwners maps each distinct voice group address to its owner, in address order, so
// a caller holding an ordinal can find the address it names.
func (f Format) VoiceOwners(data []byte) map[int]romwrite.Owner {
	table, err := Read(data, f)
	if err != nil {
		return nil
	}
	return f.voiceOwners(table.Songs)
}

// voiceOwners maps each distinct voice group address to its owner, in address
// order, so two songs naming the same group share one owner instead of claiming
// each other's bytes.
func (f Format) voiceOwners(songs []Song) map[int]romwrite.Owner {
	addresses := make([]int, 0, len(songs))
	seen := make(map[int]bool, len(songs))
	for _, song := range songs {
		if song.VoiceGroup == 0 || seen[song.VoiceGroup] {
			continue
		}
		seen[song.VoiceGroup] = true
		addresses = append(addresses, song.VoiceGroup)
	}
	slices.Sort(addresses)
	owners := make(map[int]romwrite.Owner, len(addresses))
	for index, address := range addresses {
		owners[address] = voiceOwner(index)
	}
	return owners
}

// groupClaims protects every tone table the songs name, whole: a tone row is not
// independently pointed at, so the row's extent comes from the table.
//
// A pointer that resolves inside the song table itself is not a group. Some songs name
// their score or a nearby structure from the voice group word, and claiming 128 rows
// there would swallow the table rows — confirmed bytes — and block writes to them. The
// table is the stronger declaration, so a candidate that overlaps it is left unclaimed
// and stays visible as an unattributed target.
func groupClaims(
	data []byte,
	owners map[int]romwrite.Owner,
	claims []romwrite.Claim,
	table romwrite.Range,
) []romwrite.Claim {
	for address, owner := range owners {
		at, ok := resolve(data, address)
		if !ok || !gba.Within(data, at, ToneSize) {
			continue
		}
		length := ToneSize * MaxTones
		if !gba.Within(data, at, length) {
			length = (len(data) - at) / ToneSize * ToneSize
		}
		if length <= 0 {
			continue
		}
		if at < table.End && table.Start < at+length {
			continue
		}
		claims = append(claims, romwrite.Claim{
			Start: at,
			End:   at + length,
			Owner: owner,
		})
	}
	return claims
}
