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
// for the header bytes a draft replaces.
type Source struct {
	ProtectRange func([]byte, romwrite.Owner, romwrite.Range) error
}

type Editor struct {
	context *edit.Context
	format  Format
	source  Source
}

func New(context *edit.Context, format Format, source Source) *Editor {
	return &Editor{context, format, source}
}

// Field names the part of a header a draft can change. The track count and the
// track pointers stay read-only: changing them moves the pointers that follow
// and needs a song-level plan we do not have.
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
	return !slices.EqualFunc(d.original, d.table.Songs, sameFields)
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
		Range: e.source.ProtectRange,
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
	plan.commit = edit.NewCommit(d.binding, "song", builder.Plan().Edit)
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
		content := []byte{
			byte(after.Priority),
			byte(after.Reverb),
		} // #nosec G115 -- Set bounds both fields to one byte.
		if err := builder.Patch(owner, after.HeaderAt+2, content); err != nil {
			return err
		}
	}
	if before.VoiceGroup != after.VoiceGroup {
		content := make([]byte, 4)
		binary.LittleEndian.PutUint32(
			content,
			uint32(
				after.VoiceGroup,
			), // #nosec G115 -- Set resolved the address inside the image.
		)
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
