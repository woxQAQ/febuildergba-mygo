// Package animation reads the battle animation list: what a class's animation word
// reaches, and the payload pointers each list row names.
//
// The chain has two steps. A class record's animation word points at a list of
// item-or-weapon-type rows, and each of those rows names one animation by number. The
// list itself is a table of 32-byte rows keyed by that number.
package animation

import (
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

const (
	// RecordSize is one list row: a twelve-byte name and five pointer words.
	RecordSize = 32
	// nameSize is the fixed-width name at the start of a row.
	nameSize = 12
	// MaxRows bounds the scan. The list has no terminator, so a bound keeps a stray
	// pointer run from being read as animation after animation.
	MaxRows = 2048
	// SectionSlots is how many display modes the section table addresses.
	SectionSlots = 0xC
	// SPEntrySize is one row of the list a class names.
	SPEntrySize = 4
	// MaxSPEntries bounds one class's list.
	MaxSPEntries = 256
	// payloadLimit bounds an LZ77 stream the list points at, matching what the
	// rendering data of one animation can plausibly hold.
	payloadLimit = 1 << 20
	// sectionSize is the uncompressed section table's length.
	sectionSize = SectionSlots * 4
)

// ErrList reports a list whose slot does not name one.
var ErrList = fault.Code{
	ID:   "game.invalid_animation_list",
	Kind: fault.InvalidData,
}

// The five words a row holds after its name, in order.
const (
	SectionWord = 12
	FrameWord   = 16
	RightWord   = 20
	LeftWord    = 24
	PaletteWord = 28
)

// Format locates the animation list. The class field that reaches a list is a record
// column of the classes table, so it stays with the record layout.
type Format struct {
	// List is the position of the word naming the list.
	List int
}

// Record is one animation the list names.
type Record struct {
	ID int
	// At is the row's offset, -1 when the row is outside the image.
	At   int
	Name string
	// Section, Frame, Right, Left and Palette are the payload offsets the row names,
	// in the order the row stores them; -1 when a word does not resolve.
	Section int
	Frame   int
	Right   int
	Left    int
	Palette int
	// SectionAt, FrameAt, RightAt, LeftAt and PaletteAt are the pointer positions, so
	// a caller can show where a word is rather than only what it names.
	SectionAt int
	FrameAt   int
	RightAt   int
	LeftAt    int
	PaletteAt int
	// Err reports a row the list claims but the image does not hold.
	Err error
}

// List is the animation table as one image declares it.
type List struct {
	Start   int // table offset, -1 when the slot does not resolve
	Records []Record
}

func (l List) Record(id int) (Record, bool) {
	if id < 0 || id >= len(l.Records) {
		return Record{}, false
	}
	return l.Records[id], true
}

// SPEntry is one row of the list a class names: which item or weapon type selects an
// animation, and which animation it selects.
type SPEntry struct {
	At int
	// Value is the item ID or the weapon type index, depending on Selector.
	Value int
	// Selector says what Value means: zero names an item, one a weapon type. Other
	// values are kept as read but have no established meaning.
	Selector int
	// Animation is the list number the row names, as stored: animation numbers in
	// these rows start at one, while Record.ID starts at zero.
	Animation int
	// Err reports a row whose word does not resolve.
	Err error
}

// AnimationID is the zero-based list number the row selects.
func (e SPEntry) AnimationID() int {
	return e.Animation - 1
}

// Read resolves the list and every row it holds. Rows are read while the three words
// the pinned reader requires — section data, and both OAM streams — resolve; the scan
// stops at the first row that does not, because the table has no terminator.
func Read(data []byte, format Format) (List, error) {
	list := List{Start: -1}
	start, ok := gba.Pointer(data, format.List)
	if !ok {
		return list, ErrList
	}
	list.Start = start
	for id := range MaxRows {
		at := start + id*RecordSize
		if !gba.Within(data, at, RecordSize) {
			break
		}
		if !rowReadable(data, at) {
			break
		}
		list.Records = append(list.Records, readRecord(data, id, at))
	}
	if len(list.Records) == 0 {
		return list, ErrList
	}
	return list, nil
}

// rowReadable is the pinned reader's test for "this row holds an animation": the
// section data and both OAM words resolve.
func rowReadable(data []byte, at int) bool {
	for _, word := range []int{SectionWord, RightWord, LeftWord} {
		if _, ok := gba.Pointer(data, at+word); !ok {
			return false
		}
	}
	return true
}

func readRecord(data []byte, id, at int) Record {
	record := Record{
		ID:        id,
		At:        at,
		Name:      readName(data, at),
		Section:   -1,
		Frame:     -1,
		Right:     -1,
		Left:      -1,
		Palette:   -1,
		SectionAt: at + SectionWord,
		FrameAt:   at + FrameWord,
		RightAt:   at + RightWord,
		LeftAt:    at + LeftWord,
		PaletteAt: at + PaletteWord,
	}
	for _, word := range []struct {
		site   int
		target *int
	}{
		{record.SectionAt, &record.Section},
		{record.FrameAt, &record.Frame},
		{record.RightAt, &record.Right},
		{record.LeftAt, &record.Left},
		{record.PaletteAt, &record.Palette},
	} {
		if offset, ok := gba.Pointer(data, word.site); ok {
			*word.target = offset
		}
	}
	if record.Frame < 0 || record.Right < 0 || record.Left < 0 ||
		record.Palette < 0 {
		record.Err = ErrList
	}
	return record
}

// readName decodes the fixed-width name. A row may hold fewer characters than its
// field, and the bytes after the terminator are left as they are.
func readName(data []byte, at int) string {
	field := data[at : at+nameSize]
	text := string(field)
	if end := strings.IndexByte(text, 0); end >= 0 {
		text = text[:end]
	}
	return strings.TrimSpace(text)
}

// ReadSP resolves the item-or-weapon list a class's animation word names. The word is
// a pointer, so a class that names none reports no entries rather than an error.
func ReadSP(data []byte, address int) ([]SPEntry, error) {
	at, ok := resolve(data, address)
	if !ok {
		return nil, ErrList
	}
	var entries []SPEntry
	for index := range MaxSPEntries {
		site := at + index*SPEntrySize
		if !gba.Within(data, site, SPEntrySize) {
			break
		}
		word := gba.Uint32(data, site)
		if word == 0 {
			return entries, nil
		}
		entries = append(entries, SPEntry{
			At:        site,
			Value:     int(word & 0xFF),
			Selector:  int(word >> 8 & 0xFF),
			Animation: int(word >> 16),
		})
	}
	return entries, nil
}

// resolve converts a cartridge address to an offset inside the image.
func resolve(data []byte, address int) (int, bool) {
	if address < 0x08000000 || address > 0x08000000+len(data)-1 {
		return 0, false
	}
	return address - 0x08000000, true
}

// owner names an animation in resource claims.
func (f Format) owner(id int) romwrite.Owner {
	return romwrite.Owner{
		Resource: "battle_animation",
		ID:       id,
	}
}

// Claims declares the list, one row per animation with its five pointer positions, and
// the payloads a row names: the section table and the three compressed streams when
// they decode inside the image.
func (f Format) Claims(data []byte) []romwrite.Claim {
	list, err := Read(data, f)
	if err != nil {
		return nil
	}
	root := f.owner(-1)
	claims := []romwrite.Claim{}
	if format := f.List; format >= 0xC0 && gba.Within(data, format, 4) {
		claims = append(claims, romwrite.Claim{
			Start: format,
			End:   format + 4,
			Owner: root,
			Site:  true,
		})
	}
	for _, record := range list.Records {
		owner := f.owner(record.ID)
		claims = append(claims, romwrite.Claim{
			Start: record.At,
			End:   record.At + RecordSize,
			Owner: owner,
		})
		for _, site := range []struct {
			at     int
			target int
		}{
			{record.SectionAt, record.Section},
			{record.FrameAt, record.Frame},
			{record.RightAt, record.Right},
			{record.LeftAt, record.Left},
			{record.PaletteAt, record.Palette},
		} {
			if site.target < 0 {
				continue
			}
			claims = append(claims, romwrite.Claim{
				Start: site.at,
				End:   site.at + 4,
				Owner: owner,
				Host:  owner,
				Site:  true,
			})
		}
		if record.Section >= 0 && gba.Within(data, record.Section, sectionSize) {
			claims = append(claims, romwrite.Claim{
				Start: record.Section,
				End:   record.Section + sectionSize,
				Owner: owner,
			})
		}
		for _, stream := range []int{
			record.Frame,
			record.Right,
			record.Left,
			record.Palette,
		} {
			if stream < 0 {
				continue
			}
			_, consumed, err := gba.DecompressLZ77Stream(
				data[stream:],
				payloadLimit,
			)
			if err != nil || consumed <= 0 {
				continue
			}
			claims = append(claims, romwrite.Claim{
				Start: stream,
				End:   stream + consumed,
				Owner: owner,
			})
		}
	}
	return claims
}

// SPClaims declares what a class's animation word reaches: the word itself as a pointer
// position owned by that class, and the list it names as that class's payload. A list two
// classes name is claimed once, so writing it in place by the other class is refused rather
// than changing both.
func (f Format) SPClaims(
	data []byte,
	words []ClassWord,
	owner func(int) romwrite.Owner,
) []romwrite.Claim {
	var claims []romwrite.Claim
	seen := make(map[int]bool, len(words))
	for _, word := range words {
		who := owner(word.Class)
		if word.WordAt >= 0xC0 && gba.Within(data, word.WordAt, 4) {
			claims = append(claims, romwrite.Claim{
				Start: word.WordAt,
				End:   word.WordAt + 4,
				Owner: who,
				Host:  who,
				Site:  true,
			})
		}
		at, ok := resolve(data, word.Address)
		if !ok || seen[at] {
			continue
		}
		seen[at] = true
		entries, err := ReadSP(data, word.Address)
		if err != nil {
			continue
		}
		length := (len(entries) + 1) * SPEntrySize
		if !gba.Within(data, at, length) {
			continue
		}
		claims = append(claims, romwrite.Claim{
			Start: at,
			End:   at + length,
			Owner: who,
		})
	}
	return claims
}

// StreamSize reports how many bytes a compressed payload occupies, so a caller can
// report a row's footprints without decoding it.
func StreamSize(data []byte, at int) (int, bool) {
	if at < 0 || at >= len(data) {
		return 0, false
	}
	_, consumed, err := gba.DecompressLZ77Stream(data[at:], payloadLimit)
	if err != nil || consumed <= 0 {
		return 0, false
	}
	return consumed, true
}
