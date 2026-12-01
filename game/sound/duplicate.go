package sound

import (
	"bytes"
	"encoding/binary"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

var (
	// ErrNoFreeRow reports a table with no reserved row left to hold a copy.
	ErrNoFreeRow = fault.Code{
		ID:   "game.song_no_free_row",
		Kind: fault.Conflict,
	}
	// ErrCopy reports a song that cannot be copied: a reserved row, a header that does
	// not read, or a track that does not end.
	ErrCopy = fault.Code{
		ID:   "game.song_not_copyable",
		Kind: fault.InvalidInput,
	}
	// ErrShared reports a voice group whose sample this import cannot carry: a record
	// whose extent the header does not establish, or a drum set or keysplit whose table
	// names further rows this copy does not interpret, and whose bytes are not already
	// here. The copy would name bytes that are not here, which plays as silence or noise.
	ErrShared = fault.Code{
		ID:   "game.song_samples_missing",
		Kind: fault.Conflict,
	}
)

// Duplication describes a copy: the row it fills and the payloads it allocates. The
// values are file offsets, which a review can compare with the source.
type Duplication struct {
	Source int
	Target int
	// Foreign marks a copy taken from another image: the samples it names were carried
	// or matched here, rather than shared by construction as a same-image copy does.
	Foreign bool
	// Header is the new header's offset; Tracks and VoiceGroup are the payloads it
	// names, in track order.
	Header     int
	Tracks     []int
	VoiceGroup int
	// VoiceGroupPtrs are the pointer words a same-image copy still holds: they name data
	// the copy does not move, so they keep pointing where they did. An import carries
	// its samples, so it reports Samples instead.
	VoiceGroupPtrs int
	// Samples counts the records an import appended and SampleBytes their bytes;
	// SharedSamples counts the rows whose sample this image already held, byte for byte.
	Samples       int
	SampleBytes   int
	SharedSamples int
}

// PlanDuplicate copies a song into the table's first reserved row: the header, the
// tracks it names and the voice group they play with. The copied tracks have their
// loop and call targets rewritten by the distance the copy moves them, because those
// operands are addresses inside the same stream.
func (e *Editor) PlanDuplicate(
	d *Draft,
	source int,
) (plan *Plan, copy Duplication, err error) {
	defer func() {
		err = fault.Wrap(err, "song.duplicate", fault.Context{
			Resource: "song",
		})
	}()
	if d == nil {
		return nil, copy, rom.ErrStale
	}
	if err = d.binding.Check(e.context); err != nil {
		return nil, copy, err
	}
	if e.source.ProtectRange == nil {
		return nil, copy, edit.ErrLayout
	}
	song, ok := d.table.Song(source)
	if !ok || song.Empty || song.Err != nil {
		return nil, copy, ErrCopy
	}
	target, ok := d.freeRow()
	if !ok {
		return nil, copy, ErrNoFreeRow
	}
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, copy, err
	}
	builder := romwrite.NewBuilder(image.Data, romwrite.Protection{
		Range: e.source.ProtectRange,
	})
	owner := e.format.owner(target.ID)
	copy = Duplication{
		Source: source,
		Target: target.ID,
	}
	tracks := song.TrackList(image.Data)
	newTracks := make([]int, 0, len(tracks))
	for _, track := range tracks {
		if track.Err != nil || track.Length() <= 0 {
			return nil, copy, ErrCopy
		}
		content := image.Data[track.At:track.End]
		at, appendErr := builder.Append(content)
		if appendErr != nil {
			return nil, copy, appendErr
		}
		newTracks = append(newTracks, at)
		if patchErr := rewriteTargets(
			builder,
			owner,
			image.Data,
			track,
			at,
		); patchErr != nil {
			return nil, copy, patchErr
		}
	}
	copy.Tracks = newTracks
	if group, groupErr := ReadGroup(
		image.Data,
		song.VoiceGroup,
	); groupErr == nil &&
		group.At >= 0 {
		length := ToneSize * MaxTones
		if !gba.Within(image.Data, group.At, length) {
			length = (len(image.Data) - group.At) / ToneSize * ToneSize
		}
		at, appendErr := builder.Append(image.Data[group.At : group.At+length])
		if appendErr != nil {
			return nil, copy, appendErr
		}
		copy.VoiceGroup = at
		copy.VoiceGroupPtrs = countPointers(
			image.Data[group.At : group.At+length],
		)
	}
	header, headerErr := headerBytes(
		image.Data,
		song,
		newTracks,
		copy.VoiceGroup,
	)
	if headerErr != nil {
		return nil, copy, headerErr
	}
	at, appendErr := builder.Append(header)
	if appendErr != nil {
		return nil, copy, appendErr
	}
	copy.Header = at
	word := make([]byte, 4)
	binary.LittleEndian.PutUint32(
		word,
		uint32(0x08000000+at),
	) // #nosec G115 -- planAppend bounds the address.
	if patchErr := builder.Patch(owner, target.Slot, word); patchErr != nil {
		return nil, copy, patchErr
	}
	plan = &Plan{
		commit: edit.NewCommit(d.binding, "song", builder.Plan().Edit),
		copy:   &copy,
	}
	return plan, copy, nil
}

// PlanImport copies a song from another image of the same version: the header, the tracks
// and the voice group, then every sample the group names that this image does not already
// hold byte for byte. A record is appended once however many rows name it, and the copy's
// own rows are pointed at it, so the imported song plays what it played in its image.
func (e *Editor) PlanImport(
	d *Draft,
	source []byte,
	id int,
) (plan *Plan, copy Duplication, err error) {
	defer func() {
		err = fault.Wrap(err, "song.import", fault.Context{
			Resource: "song",
		})
	}()
	if d == nil {
		return nil, copy, rom.ErrStale
	}
	if err = d.binding.Check(e.context); err != nil {
		return nil, copy, err
	}
	if e.source.ProtectRange == nil {
		return nil, copy, edit.ErrLayout
	}
	foreign, readErr := Read(source, e.format)
	if readErr != nil {
		return nil, copy, readErr
	}
	song, ok := foreign.Song(id)
	if !ok || song.Empty || song.Err != nil {
		return nil, copy, ErrCopy
	}
	target, ok := d.freeRow()
	if !ok {
		return nil, copy, ErrNoFreeRow
	}
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, copy, err
	}
	builder := romwrite.NewBuilder(image.Data, romwrite.Protection{
		Range: e.source.ProtectRange,
	})
	owner := e.format.owner(target.ID)
	copy = Duplication{
		Source:  id,
		Target:  target.ID,
		Foreign: true,
	}
	newTracks := make([]int, 0, len(song.TrackSlots))
	for _, track := range song.TrackList(source) {
		if track.Err != nil || track.Length() <= 0 {
			return nil, copy, ErrCopy
		}
		at, appendErr := builder.Append(source[track.At:track.End])
		if appendErr != nil {
			return nil, copy, appendErr
		}
		newTracks = append(newTracks, at)
		if patchErr := rewriteTargets(
			builder,
			owner,
			source,
			track,
			at,
		); patchErr != nil {
			return nil, copy, patchErr
		}
	}
	copy.Tracks = newTracks
	group, groupErr := ReadGroup(source, song.VoiceGroup)
	if groupErr == nil && group.At >= 0 {
		length := ToneSize * MaxTones
		if !gba.Within(source, group.At, length) {
			length = (len(source) - group.At) / ToneSize * ToneSize
		}
		at, appendErr := builder.Append(source[group.At : group.At+length])
		if appendErr != nil {
			return nil, copy, appendErr
		}
		copy.VoiceGroup = at
		if carryErr := carrySamples(
			builder,
			owner,
			image.Data,
			source,
			group,
			at,
			&copy,
		); carryErr != nil {
			return nil, copy, carryErr
		}
	}
	header, headerErr := headerBytes(source, song, newTracks, copy.VoiceGroup)
	if headerErr != nil {
		return nil, copy, headerErr
	}
	at, appendErr := builder.Append(header)
	if appendErr != nil {
		return nil, copy, appendErr
	}
	copy.Header = at
	if patchErr := builder.Patch(
		owner,
		target.Slot,
		pointerWord(at),
	); patchErr != nil {
		return nil, copy, patchErr
	}
	plan = &Plan{
		commit: edit.NewCommit(d.binding, "song", builder.Plan().Edit),
		copy:   &copy,
	}
	return plan, copy, nil
}

// carrySamples points the copied voice group's rows at records this image holds: a record
// the image already holds byte for byte is reused where it is, and one it lacks is
// appended once. A drum set or a keysplit names a table of further rows, which this import
// does not interpret, so its table must already be here unchanged.
func carrySamples(
	builder *romwrite.Builder,
	owner romwrite.Owner,
	image, source []byte,
	group Group,
	copyAt int,
	copy *Duplication,
) error {
	carried := make(map[string]int)
	for _, tone := range group.Tones {
		if len(tone.Pointers) == 0 || tone.Err != nil {
			continue
		}
		at, ok := gba.Pointer(source, tone.At+toneWords)
		if !ok {
			// A row that names nothing keeps its word: there is no data to carry.
			continue
		}
		length, sized := sampleLength(source, at)
		if !sized {
			return sampleError(tone)
		}
		record := source[at : at+length]
		here := sameSample(image, tone.At+toneWords, record)
		if tone.Kind != ToneDirectSound && tone.Kind != ToneWave {
			// A drum set or a keysplit names a table of further rows, which this
			// import does not interpret: its bytes must already be here unchanged.
			if !here {
				return sampleError(tone)
			}
			copy.SharedSamples++
			continue
		}
		if here {
			copy.SharedSamples++
			continue
		}
		destination, appended := carried[string(record)]
		if !appended {
			var err error
			destination, err = builder.Append(record)
			if err != nil {
				return err
			}
			carried[string(record)] = destination
			copy.Samples++
			copy.SampleBytes += len(record)
		}
		if err := builder.Patch(
			owner,
			copyAt+(tone.At-group.At)+toneWords,
			pointerWord(destination),
		); err != nil {
			return err
		}
	}
	return nil
}

// sampleError names the row an import cannot carry, so the operator knows which tone to
// look at rather than which song failed.
func sampleError(tone Tone) error {
	index := tone.Index
	return fault.Wrap(ErrShared, "song.check_sample", fault.Context{
		Resource:   "song",
		ResourceID: &index,
	})
}

// sameSample reports whether this image already holds the record under the address the
// row names. A record that runs past the image here is not the record.
func sameSample(image []byte, wordAt int, record []byte) bool {
	here, ok := gba.Pointer(image, wordAt)
	if !ok || here+len(record) > len(image) {
		return false
	}
	return bytes.Equal(image[here:here+len(record)], record)
}

// sampleLength is the extent a wave header declares: the sample's own byte count, which
// the header stores for an uncompressed wave and which a compressed one stores as the
// pre-compression length, so its payload is 33 bytes per 64.
func sampleLength(data []byte, at int) (int, bool) {
	if !gba.Within(data, at, 16) {
		return 0, false
	}
	length := int(gba.Uint32(data, at+12))
	if data[at] == 0x01 {
		blocks := length / 64
		if length%64 != 0 {
			blocks++
		}
		length = 33 * blocks
	}
	if length < 0 || length > 4<<20 || !gba.Within(data, at+16, length) {
		return 0, false
	}
	return 16 + length, true
}

// freeRow reports the first reserved row, which is the row a copy fills. Reserved rows
// all point at one header that declares no tracks, so nothing plays them.
func (d *Draft) freeRow() (Song, bool) {
	for _, song := range d.table.Songs {
		if song.Empty {
			return song, true
		}
	}
	return Song{}, false
}

// rewriteTargets moves a copied track's loop and call operands by the distance between
// the source and the copy. An operand that names bytes outside the track is left alone:
// it points at something the copy does not contain, and rewriting it would invent a
// target.
func rewriteTargets(
	builder *romwrite.Builder,
	owner romwrite.Owner,
	data []byte,
	track Track,
	destination int,
) error {
	delta := destination - track.At
	if delta == 0 {
		return nil
	}
	rewritten := make([]byte, track.Length())
	copy(rewritten, data[track.At:track.End])
	for _, command := range track.Commands {
		if command.Type != 0xB2 && command.Type != 0xB3 {
			continue
		}
		if len(command.Operands) != 1 {
			continue
		}
		target := command.Operands[0]
		if target < track.At || target >= track.End {
			continue
		}
		offset := command.At - track.At + 1
		if offset+4 > len(rewritten) {
			continue
		}
		copy(rewritten[offset:], pointerWord(target+delta))
	}
	return builder.Patch(owner, destination, rewritten)
}

// headerBytes builds a header for the copy: the source's counts and levels, then the
// copy's own track and voice group addresses.
func headerBytes(
	data []byte,
	song Song,
	tracks []int,
	voiceGroup int,
) ([]byte, error) {
	if !gba.Within(data, song.HeaderAt, headerPrefix) ||
		len(tracks) != len(song.TrackSlots) {
		return nil, ErrCopy
	}
	header := make([]byte, headerPrefix+len(tracks)*4)
	copy(header, data[song.HeaderAt:song.HeaderAt+4])
	if voiceGroup > 0 {
		copy(header[4:], pointerWord(voiceGroup))
	}
	for index, at := range tracks {
		copy(header[headerPrefix+index*4:], pointerWord(at))
	}
	return header, nil
}

// pointerWord encodes a file offset as a cartridge address, which is how a pointer word
// is stored in the image.
func pointerWord(offset int) []byte {
	word := make([]byte, 4)
	binary.LittleEndian.PutUint32(
		word,
		uint32(0x08000000+offset),
	) // #nosec G115 -- planAppend bounds the address.
	return word
}

// countPointers counts the words of a copied voice group that already point inside the
// image, which is what a review needs to know: those words name data the copy shares
// with the source rather than data it carries.
func countPointers(group []byte) int {
	count := 0
	for at := toneWords; at+4 <= len(group); at += ToneSize {
		word := binary.LittleEndian.Uint32(group[at:])
		if word >= 0x08000000 && word < 0x0A000000 {
			count++
		}
	}
	return count
}
