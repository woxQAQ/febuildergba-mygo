package sound

import (
	"encoding/binary"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// Source supplies what the domain cannot derive from the image: authorization
// for the header bytes a draft replaces, and for the track word a rewritten
// stream redirects.
type Source struct {
	ProtectRange   func([]byte, romwrite.Owner, romwrite.Range) error
	ProtectPointer func([]byte, romwrite.Owner, int) error
}

type Editor struct {
	context *edit.Context
	format  Format
	source  Source
}

func New(context *edit.Context, format Format, source Source) *Editor {
	return &Editor{context, format, source}
}

// Field names the part of a header a draft can change. The track count stays
// read-only: changing it moves the pointers that follow and needs a song-level plan
// of its own. A track's commands are edited through the track draft, not here.
type Field uint8

const (
	Priority Field = iota
	Reverb
	VoiceGroup
)

// Draft holds one reading of the table. Every edit is a value in this snapshot;
// nothing is written until Plan asks for the bytes.
type Draft struct {
	binding  edit.Stamp
	image    []byte
	table    Table
	original []Song
	// owners names each voice group the table reaches, and groups holds the ones
	// this draft has read, with their values at that time.
	owners map[int]romwrite.Owner
	groups map[int]*groupDraft
	// tracks holds the command streams this draft has edited or displayed.
	tracks map[trackKey]*trackDraft
}

// ToneField names a tone parameter byte a draft can change. The bytes after them
// mean different things per type, so they stay read only.
type ToneField uint8

const (
	ToneKey ToneField = iota
	ToneLength
	TonePan
)

// groupDraft is one voice group as a draft holds it.
type groupDraft struct {
	group    Group
	original []Tone
}

func (e *Editor) NewDraft() (draft *Draft, err error) {
	defer func() {
		err = fault.Wrap(err, "song.read", fault.Context{
			Resource: "song",
		})
	}()
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	table, readErr := Read(image.Data, e.format)
	if readErr != nil {
		return nil, readErr
	}
	return &Draft{
		binding:  image.Stamp(),
		image:    image.Data,
		table:    table,
		original: slices.Clone(table.Songs),
		owners:   e.format.voiceOwners(table.Songs),
		groups:   make(map[int]*groupDraft),
		tracks:   make(map[trackKey]*trackDraft),
	}, nil
}

func (d *Draft) Current(e *Editor) bool {
	return d != nil && d.binding.Current(e.context)
}

func (d *Draft) Songs() []Song {
	return slices.Clone(d.table.Songs)
}

func (d *Draft) Address() int {
	return d.table.Start
}

func (d *Draft) Modified() bool {
	if !slices.EqualFunc(d.original, d.table.Songs, sameFields) {
		return true
	}
	for _, group := range d.groups {
		if d.groupModified(group) {
			return true
		}
	}
	for _, track := range d.tracks {
		if track.modified() {
			return true
		}
	}
	return false
}

// sameFields compares what a draft can write. Track counts and names come from
// the image and cannot change here, so they are not part of the comparison.
func sameFields(a, b Song) bool {
	return a.ID == b.ID &&
		a.Priority == b.Priority &&
		a.Reverb == b.Reverb &&
		a.VoiceGroup == b.VoiceGroup
}

func (d *Draft) song(id int) *Song {
	if id < 0 || id >= len(d.table.Songs) {
		return nil
	}
	return &d.table.Songs[id]
}

// Set writes one header field. A row whose header could not be read is not
// editable, because the position of the field inside it is not established; a
// reserved row is not editable either, because nothing plays it.
func (d *Draft) Set(id int, field Field, value int) error {
	song := d.song(id)
	if song == nil || song.Err != nil || song.Empty {
		return ErrValue
	}
	switch field {
	case Priority:
		if value < 0 || value > 255 {
			return ErrValue
		}
		song.Priority = value
	case Reverb:
		if value < 0 || value >= ReverbLimit {
			return ErrValue
		}
		song.Reverb = value
	case VoiceGroup:
		if _, ok := resolve(d.image, value); !ok {
			return ErrValue
		}
		song.VoiceGroup = value
	default:
		return ErrValue
	}
	return nil
}

// Group returns the voice group the song names, reading it the first time. A song
// without a group, or one whose group does not resolve, reports the domain error.
func (d *Draft) Group(id int) (*Group, error) {
	song, ok := d.table.Song(id)
	if !ok || song.VoiceGroup == 0 {
		return nil, ErrData
	}
	if draft := d.groups[song.VoiceGroup]; draft != nil {
		return &draft.group, nil
	}
	group, err := ReadGroup(d.image, song.VoiceGroup)
	if err != nil {
		return nil, err
	}
	draft := &groupDraft{
		group:    group,
		original: slices.Clone(group.Tones),
	}
	d.groups[song.VoiceGroup] = draft
	return &draft.group, nil
}

// SetTone writes one parameter byte of a tone. A tone whose type is unclassified or
// whose type-specific pointer does not resolve is not editable: what follows the
// type byte is then unknown.
func (d *Draft) SetTone(
	songID, index int,
	field ToneField,
	value int,
) error {
	song, ok := d.table.Song(songID)
	if !ok {
		return ErrValue
	}
	group := d.groups[song.VoiceGroup]
	if group == nil || index < 0 || index >= len(group.group.Tones) ||
		value < 0 ||
		value > 255 {
		return ErrValue
	}
	tone := &group.group.Tones[index]
	if tone.Err != nil || tone.Kind == ToneUnknown {
		return ErrValue
	}
	switch field {
	case ToneKey:
		tone.Key = byte(value) // #nosec G115 -- bounded above.
	case ToneLength:
		tone.Length = byte(value) // #nosec G115 -- bounded above.
	case TonePan:
		tone.Pan = byte(value) // #nosec G115 -- bounded above.
	default:
		return ErrValue
	}
	return nil
}

// groupModified reports whether a loaded voice group differs from what was read.
func (d *Draft) groupModified(group *groupDraft) bool {
	return !slices.EqualFunc(group.original, group.group.Tones,
		func(a, b Tone) bool {
			return a.Key == b.Key && a.Length == b.Length && a.Pan == b.Pan
		})
}

// resolve reports whether a cartridge address points inside the image.
func resolve(data []byte, address int) (int, bool) {
	if address < 0x08000000 || address > 0x08000000+len(data)-1 {
		return 0, false
	}
	return address - 0x08000000, true
}

// Change is one song before and after, so a review can name the fields that move.
type Change struct {
	ID     int
	Before Song
	After  Song
}

type Plan struct {
	commit  *edit.Commit
	changes []Change
	// tracks records the command streams the plan writes, as a review sees them.
	tracks []TrackChange
	// copy records a duplication, which appends payloads rather than changing fields.
	copy *Duplication
	// sample records an imported wave, which appends a record and repoints one row.
	sample *SampleImport
	// midi records an imported score, which replaces one track's stream.
	midi *MIDIImport
}

// Sample reports the wave an import appends, or nil for another kind of plan.
func (p *Plan) Sample() *SampleImport {
	if p == nil || p.sample == nil {
		return nil
	}
	value := *p.sample
	return &value
}

// MIDI reports the score an import wrote, or nil for another kind of plan.
func (p *Plan) MIDI() *MIDIImport {
	if p == nil || p.midi == nil {
		return nil
	}
	value := *p.midi
	return &value
}

// Copy reports the duplication a plan performs, or nil for a field edit.
func (p *Plan) Copy() *Duplication {
	if p == nil || p.copy == nil {
		return nil
	}
	value := *p.copy
	value.Tracks = slices.Clone(p.copy.Tracks)
	return &value
}

func (p *Plan) Current(e *Editor) bool {
	return p != nil && p.commit.Current(e.context)
}

func (p *Plan) Changes() []Change {
	return slices.Clone(p.changes)
}

func (p *Plan) Size() int {
	return p.commit.Size()
}

// Plan turns the draft into header bytes. Each song's changed fields become one
// patch bounded by that header, so authorization is asked for the smallest range
// that actually differs.
func (e *Editor) Plan(d *Draft) (plan *Plan, err error) {
	defer func() {
		err = fault.Wrap(err, "song.plan", fault.Context{
			Resource: "song",
		})
	}()
	if d == nil {
		return nil, rom.ErrStale
	}
	if err = d.binding.Check(e.context); err != nil {
		return nil, err
	}
	if !d.Modified() {
		return nil, ErrValue
	}
	if e.source.ProtectRange == nil {
		return nil, edit.ErrLayout
	}
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	builder := romwrite.NewBuilder(image.Data, romwrite.Protection{
		Range:   e.source.ProtectRange,
		Pointer: e.source.ProtectPointer,
	})
	plan = &Plan{}
	for index, song := range d.table.Songs {
		before := d.original[index]
		if sameFields(before, song) {
			continue
		}
		if err = plan.patch(builder, e.format, before, song); err != nil {
			return nil, err
		}
		plan.changes = append(plan.changes, Change{
			ID:     song.ID,
			Before: before,
			After:  song,
		})
	}
	for _, group := range d.groups {
		if !d.groupModified(group) {
			continue
		}
		if err = plan.patchGroup(builder, d, group); err != nil {
			return nil, err
		}
	}
	if err = e.planTracks(plan, builder, d, image.Data); err != nil {
		return nil, err
	}
	plan.commit = edit.NewCommit(d.binding, d.label(), builder.Plan().Edit)
	return plan, nil
}

// patch writes the fields that differ as one contiguous range when they are
// adjacent, and as separate patches when they are not.
func (p *Plan) patch(
	builder *romwrite.Builder,
	format Format,
	before, after Song,
) error {
	owner := format.owner(after.ID)
	if before.Priority != after.Priority || before.Reverb != after.Reverb {
		content := []byte{byte(after.Priority), byte(after.Reverb)} // #nosec G115 -- Set bounds both fields to one byte.
		if err := builder.Patch(owner, after.HeaderAt+2, content); err != nil {
			return err
		}
	}
	if before.VoiceGroup != after.VoiceGroup {
		content := make([]byte, 4)
		// #nosec G115 -- Set resolved the address inside the image, so it is a
		// non-negative value below the cartridge window's size.
		binary.LittleEndian.PutUint32(content, uint32(after.VoiceGroup))
		if err := builder.Patch(
			owner,
			after.VoiceGroupAt,
			content,
		); err != nil {
			return err
		}
	}
	return nil
}

// label names the commit by what it wrote, so the history reads as the resource the
// operator edited rather than as the song table every path shares.
func (d *Draft) label() string {
	for _, track := range d.tracks {
		if track.modified() {
			return "track"
		}
	}
	if len(d.groups) > 0 {
		return "voicegroup"
	}
	return "song"
}

// patchGroup writes the parameter bytes of every changed tone. The three bytes are
// adjacent, so one patch covers a row even when only one of them moved.
func (p *Plan) patchGroup(
	builder *romwrite.Builder,
	d *Draft,
	group *groupDraft,
) error {
	owner := d.owners[group.group.Address]
	for index, tone := range group.group.Tones {
		before := group.original[index]
		if before.Key == tone.Key && before.Length == tone.Length &&
			before.Pan == tone.Pan {
			continue
		}
		content := []byte{tone.Key, tone.Length, tone.Pan}
		if err := builder.Patch(
			owner,
			tone.At+toneParams,
			content,
		); err != nil {
			return err
		}
	}
	return nil
}

func (e *Editor) Apply(plan *Plan) error {
	if plan == nil {
		return rom.ErrStale
	}
	return fault.Wrap(plan.commit.Apply(e.context), "song.apply", fault.Context{
		Resource: "song",
	})
}

// Resolves reports whether an address resolves inside the image, which is all the
// domain can prove about a voice group: the identity of the table it names is not
// in the bytes the pointer reaches.
func Resolves(data []byte, address int) (int, bool) {
	return resolve(data, address)
}
