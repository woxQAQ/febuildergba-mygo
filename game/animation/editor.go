package animation

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// A class selects an animation through one row of its own item-or-weapon list, and a record
// carries the name the page shows. Both are written through a draft: the values are held
// until a plan turns them into bytes and reads them back.
var (
	// ErrSPEntry reports a row an edit cannot express: an index the list does not hold, or
	// an animation number outside what one row stores.
	ErrSPEntry = fault.Code{
		ID:   "game.animation_sp_entry",
		Kind: fault.InvalidInput,
	}
	// ErrName reports a name that does not fit the fixed field or that the engine's
	// character set cannot hold.
	ErrName = fault.Code{
		ID:   "game.animation_name",
		Kind: fault.InvalidInput,
	}
)

// NameSize is the fixed name field at the start of a record.
const NameSize = nameSize

// ClassWord is one class's animation word: the class it belongs to, the position of the
// pointer, and the list it currently names.
type ClassWord struct {
	Class   int
	WordAt  int
	Address int
}

// Source supplies what the domain cannot derive from the image: where the class words are,
// and authorization for the bytes a plan writes.
type Source struct {
	// ClassWords lists the classes whose animation word resolves, so the domain can tell a
	// list one class names from a list several share.
	ClassWords func([]byte) []ClassWord
	// ProtectRange guards an in-place write against the session's claims.
	ProtectRange func([]byte, romwrite.Owner, romwrite.Range) error
	// ProtectPointer guards the class word a rewritten list is pointed at.
	ProtectPointer func([]byte, romwrite.Owner, int) error
	// ClassOwner names the class record a word belongs to, so a write is authorized by the
	// record that holds the field.
	ClassOwner func(int) romwrite.Owner
}

type Editor struct {
	context *edit.Context
	format  Format
	source  Source
}

func New(context *edit.Context, format Format, source Source) *Editor {
	return &Editor{context: context, format: format, source: source}
}

// spDraft is one class's list as the draft holds it.
type spDraft struct {
	class    int
	address  int
	wordAt   int
	original []SPEntry
	entries  []SPEntry
}

// Draft holds the edits of one reading.
type Draft struct {
	binding edit.Stamp
	image   []byte
	table   List
	// classWords holds where each class's animation word is, as the reading found it.
	classWords []ClassWord
	// lists holds the lists the draft has read, keyed by class.
	lists map[int]*spDraft
	// names holds the records whose name the draft changed, with the name they had.
	names    map[int]string
	original map[int]string
	// payloads holds the records whose payload words the draft changed or marked for a copy.
	payloads map[int]*payloadDraft
}

func (e *Editor) NewDraft() (draft *Draft, err error) {
	defer func() {
		err = fault.Wrap(err, "animation.read", fault.Context{
			Resource: "battle_animation",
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
		binding:    image.Stamp(),
		image:      image.Data,
		table:      table,
		classWords: e.source.ClassWords(image.Data),
		lists:      make(map[int]*spDraft),
		names:      make(map[int]string),
		original:   make(map[int]string),
		payloads:   make(map[int]*payloadDraft),
	}, nil
}

func (d *Draft) Current(e *Editor) bool {
	return d != nil && d.binding.Current(e.context)
}

func (d *Draft) Records() []Record {
	return slices.Clone(d.table.Records)
}

// Modified reports whether the draft holds an edit.
func (d *Draft) Modified() bool {
	for _, list := range d.lists {
		if !slices.EqualFunc(list.original, list.entries, sameSP) {
			return true
		}
	}
	for id, name := range d.names {
		if d.original[id] != name {
			return true
		}
	}
	for _, draft := range d.payloads {
		if draft.copy {
			return true
		}
		for index := range PayloadCount {
			if draft.values[index] != payloadOf(draft.record, Payload(index)) {
				return true
			}
		}
	}
	return false
}

func sameSP(a, b SPEntry) bool {
	return a.Value == b.Value && a.Selector == b.Selector &&
		a.Animation == b.Animation
}

// SPEntries reads one class's list as the draft holds it. A class that names no list reports
// an empty result rather than an error: naming none is a state, not damage.
func (d *Draft) SPEntries(class int) ([]SPEntry, error) {
	list, err := d.list(class)
	if err != nil {
		return nil, err
	}
	if list == nil {
		return nil, nil
	}
	return slices.Clone(list.entries), nil
}

// list reads one class's list the first time the draft needs it.
func (d *Draft) list(class int) (*spDraft, error) {
	if list, ok := d.lists[class]; ok {
		return list, nil
	}
	var word *ClassWord
	for index := range d.classWords {
		if d.classWords[index].Class == class {
			word = &d.classWords[index]
			break
		}
	}
	if word == nil || word.Address == 0 {
		return nil, nil
	}
	entries, err := ReadSP(d.image, word.Address)
	if err != nil {
		return nil, err
	}
	list := &spDraft{
		class:    class,
		address:  word.Address,
		wordAt:   word.WordAt,
		original: slices.Clone(entries),
		entries:  entries,
	}
	d.lists[class] = list
	return list, nil
}

// SetSPEntry changes one row of a class's list: what selects the animation and which
// animation it selects. The animation number is stored from one, which is the form the list
// uses; a caller holding a record ID adds one.
func (d *Draft) SetSPEntry(
	class, index, value, selector, animation int,
) error {
	list, err := d.list(class)
	if err != nil {
		return err
	}
	if list == nil || index < 0 || index >= len(list.entries) {
		return ErrSPEntry
	}
	if value < 0 || value > 0xFF || selector < 0 || selector > 0xFF ||
		animation < 0 || animation > 0xFFFF {
		return ErrSPEntry
	}
	list.entries[index] = SPEntry{
		At:        list.entries[index].At,
		Value:     value,
		Selector:  selector,
		Animation: animation,
	}
	return nil
}

// SetName renames one record. The field is fixed width and the engine reads it as a name, so
// only printable ASCII that fits is accepted, and shorter names are padded with zeroes.
func (d *Draft) SetName(id int, name string) error {
	record, ok := d.table.Record(id)
	if !ok || record.At < 0 {
		return ErrName
	}
	if len(name) > NameSize {
		return ErrName
	}
	for _, r := range name {
		if r < 0x20 || r > 0x7E {
			return ErrName
		}
	}
	if _, seen := d.original[id]; !seen {
		d.original[id] = record.Name
	}
	d.names[id] = name
	return nil
}

// Payload names one of the five words a record carries after its name.
type Payload uint8

const (
	SectionPayload Payload = iota
	FramePayload
	RightPayload
	LeftPayload
	PalettePayload
)

// PayloadCount is how many payload words a record carries.
const PayloadCount = 5

// payloadDraft is one record's pointers as the draft holds them.
type payloadDraft struct {
	record Record
	values [PayloadCount]int
	// copy marks a record whose payloads the plan copies, which is how a record stops
	// sharing the bytes other records also name.
	copy bool
}

// Payloads reads one record's payload pointers as the draft holds them.
func (d *Draft) Payloads(id int) (Record, bool) {
	if draft := d.payloads[id]; draft != nil {
		record := draft.record
		return record, true
	}
	record, ok := d.table.Record(id)
	return record, ok
}

// PayloadValues reports the pointers a record has in the draft, in the order Section, Frame,
// Right, Left, Palette.
func (d *Draft) PayloadValues(id int) ([PayloadCount]int, bool) {
	if draft := d.payloads[id]; draft != nil {
		return draft.values, true
	}
	record, ok := d.table.Record(id)
	if !ok {
		return [PayloadCount]int{}, false
	}
	return [PayloadCount]int{
		record.Section,
		record.Frame,
		record.Right,
		record.Left,
		record.Palette,
	}, true
}

// payloadDraftFor reads one record's pointers the first time the draft needs them.
func (d *Draft) payloadDraftFor(id int) (*payloadDraft, error) {
	if draft := d.payloads[id]; draft != nil {
		return draft, nil
	}
	record, ok := d.table.Record(id)
	if !ok || record.At < 0 {
		return nil, ErrFrame
	}
	draft := &payloadDraft{
		record: record,
		values: [PayloadCount]int{
			record.Section,
			record.Frame,
			record.Right,
			record.Left,
			record.Palette,
		},
	}
	d.payloads[id] = draft
	return draft, nil
}

// SetPayload points one of a record's payload words at another offset in the image. The
// target has to be usable for the word it is written to: a section table has to fit, and a
// stream has to decode, because a word that names nothing draws nothing.
func (d *Draft) SetPayload(id int, payload Payload, address int) error {
	if payload >= PayloadCount {
		return ErrFrame
	}
	draft, err := d.payloadDraftFor(id)
	if err != nil {
		return err
	}
	at, ok := resolve(d.image, address)
	if !ok {
		return ErrFrame
	}
	if payload == SectionPayload {
		if !gba.Within(d.image, at, sectionSize) {
			return ErrFrame
		}
	} else if _, ok := StreamSize(d.image, at); !ok {
		return ErrFrame
	}
	if _, ok := d.names[id]; !ok {
		d.originalName(id)
	}
	draft.values[payload] = at
	// A record whose pointers move takes its payload pointers as they are; copying it as
	// well would allocate bytes nothing names.
	draft.copy = false
	return nil
}

// Independent marks one record for a payload copy: the plan appends the section table and
// the four streams and points this record at the copies, so later writes to them no longer
// reach the records that named the same bytes.
func (d *Draft) Independent(id int) error {
	draft, err := d.payloadDraftFor(id)
	if err != nil {
		return err
	}
	for index := range PayloadCount {
		if draft.values[index] != payloadOf(draft.record, Payload(index)) {
			return ErrFrame
		}
	}
	draft.copy = true
	return nil
}

// payloadOf reads one payload word as the record holds it.
func payloadOf(record Record, payload Payload) int {
	switch payload {
	case SectionPayload:
		return record.Section
	case FramePayload:
		return record.Frame
	case RightPayload:
		return record.Right
	case LeftPayload:
		return record.Left
	default:
		return record.Palette
	}
}

// payloadWord reports the position of one payload word in the image.
func payloadWord(record Record, payload Payload) int {
	switch payload {
	case SectionPayload:
		return record.SectionAt
	case FramePayload:
		return record.FrameAt
	case RightPayload:
		return record.RightAt
	case LeftPayload:
		return record.LeftAt
	default:
		return record.PaletteAt
	}
}

// originalName records the name a record had before the draft touched it, so a review can
// state what changed even when only its pointers moved.
func (d *Draft) originalName(id int) {
	if _, seen := d.original[id]; seen {
		return
	}
	if record, ok := d.table.Record(id); ok {
		d.original[id] = record.Name
	}
}

// Copy is one record whose payloads a plan appended.
type Copy struct {
	ID       int
	Payloads int
	Bytes    int
}

// Change is one record before and after, so a review can name what moves.
type Change struct {
	ID     int
	Before string
	After  string
}

// SPChange is one list row before and after.
type SPChange struct {
	Class  int
	Index  int
	Before SPEntry
	After  SPEntry
	// Copied reports a list that was appended because more than one class names it.
	Copied bool
}

// PayloadChange is one payload word before and after, and whether the payload was copied.
type PayloadChange struct {
	ID      int
	Payload Payload
	Before  int
	After   int
	Copied  bool
}

type Plan struct {
	commit   *edit.Commit
	changes  []Change
	lists    []SPChange
	payloads []PayloadChange
	copies   []Copy
}

func (p *Plan) PayloadChanges() []PayloadChange {
	if p == nil {
		return nil
	}
	return slices.Clone(p.payloads)
}

func (p *Plan) Copies() []Copy {
	if p == nil {
		return nil
	}
	return slices.Clone(p.copies)
}

func (p *Plan) Changes() []Change {
	if p == nil {
		return nil
	}
	return slices.Clone(p.changes)
}

func (p *Plan) SPChanges() []SPChange {
	if p == nil {
		return nil
	}
	return slices.Clone(p.lists)
}

func (p *Plan) Current(e *Editor) bool {
	return p != nil && p.commit.Current(e.context)
}

func (p *Plan) Size() int {
	return p.commit.Size()
}

// Plan turns the draft into bytes. A shared list is copied and only this class's word is
// redirected, so the other classes keep selecting what they selected; a name is written where
// the record holds it.
func (e *Editor) Plan(d *Draft) (plan *Plan, err error) {
	defer func() {
		err = fault.Wrap(err, "animation.plan", fault.Context{
			Resource: "battle_animation",
		})
	}()
	if d == nil {
		return nil, rom.ErrStale
	}
	if err = d.binding.Check(e.context); err != nil {
		return nil, err
	}
	if !d.Modified() {
		return nil, edit.ErrValue
	}
	if e.source.ProtectRange == nil || e.source.ProtectPointer == nil ||
		e.source.ClassWords == nil {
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
	if err = e.planNames(plan, builder, d); err != nil {
		return nil, err
	}
	if err = e.planLists(plan, builder, d, image.Data); err != nil {
		return nil, err
	}
	if err = e.planPayloads(plan, builder, d, image.Data); err != nil {
		return nil, err
	}
	plan.commit = edit.NewCommit(d.binding, "battle_animation", builder.Plan().Edit)
	return plan, nil
}

// planNames writes the names a draft changed into the field the record holds.
func (e *Editor) planNames(
	plan *Plan,
	builder *romwrite.Builder,
	d *Draft,
) error {
	ids := make([]int, 0, len(d.names))
	for id := range d.names {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		before, after := d.original[id], d.names[id]
		if before == after {
			continue
		}
		record, ok := d.table.Record(id)
		if !ok || record.At < 0 {
			return ErrName
		}
		field := make([]byte, NameSize)
		copy(field, after)
		if err := builder.Patch(
			e.format.owner(id),
			record.At,
			field,
		); err != nil {
			return err
		}
		plan.changes = append(plan.changes, Change{ID: id, Before: before, After: after})
	}
	return nil
}

// planLists writes the list rows a draft changed. A list one class names is patched where it
// is; a list several share is copied and only this class is pointed at the copy, which is the
// pinned editor's independence step.
func (e *Editor) planLists(
	plan *Plan,
	builder *romwrite.Builder,
	d *Draft,
	image []byte,
) error {
	classes := make([]int, 0, len(d.lists))
	for class, list := range d.lists {
		if list != nil && !slices.EqualFunc(list.original, list.entries, sameSP) {
			classes = append(classes, class)
		}
	}
	slices.Sort(classes)
	words := e.source.ClassWords(image)
	for _, class := range classes {
		list := d.lists[class]
		shared := 0
		for _, word := range words {
			if word.Address != 0 && word.Address == list.address {
				shared++
			}
		}
		changes := listChanges(list)
		if shared > 1 {
			if err := e.copyList(plan, builder, list, changes, image); err != nil {
				return err
			}
			continue
		}
		if err := e.patchList(builder, list, changes); err != nil {
			return err
		}
		plan.lists = append(plan.lists, changes...)
	}
	return nil
}

// listChanges names the rows that differ, so a patch covers only what moved.
func listChanges(list *spDraft) []SPChange {
	var changes []SPChange
	for index := range list.entries {
		if sameSP(list.original[index], list.entries[index]) {
			continue
		}
		changes = append(changes, SPChange{
			Class:  list.class,
			Index:  index,
			Before: list.original[index],
			After:  list.entries[index],
		})
	}
	return changes
}

// patchList writes the changed rows where the list holds them. The list's terminator and the
// rows the draft did not touch stay as the image wrote them.
func (e *Editor) patchList(
	builder *romwrite.Builder,
	list *spDraft,
	changes []SPChange,
) error {
	for _, change := range changes {
		entry := change.After
		if err := builder.Patch(
			e.classOwner(list.class),
			entry.At,
			binaryWord(rowWord(entry)),
		); err != nil {
			return err
		}
	}
	return nil
}

// copyList appends the whole list with the draft's changes and points only this class's word
// at the copy. The old list stays where it was for the classes that still name it.
func (e *Editor) copyList(
	plan *Plan,
	builder *romwrite.Builder,
	list *spDraft,
	changes []SPChange,
	image []byte,
) error {
	content := make([]byte, 0, (len(list.entries)+1)*SPEntrySize)
	for _, entry := range list.entries {
		word := rowWord(entry)
		content = append(content, binaryWord(word)...)
	}
	content = append(content, 0, 0, 0, 0)
	expected := gba.Uint32(image, list.wordAt)
	_, err := builder.ReplaceEncoded(func(destination int) ([]byte, error) {
		// The copy must read back as the draft holds it, which is what keeps a list whose
		// terminator moved from being written short.
		prospective := make([]byte, max(len(image), destination+len(content)))
		copy(prospective, image)
		copy(prospective[destination:], content)
		read, readErr := ReadSP(prospective, 0x08000000+destination)
		if readErr != nil {
			return nil, readErr
		}
		if len(read) != len(list.entries) {
			return nil, ErrSPEntry
		}
		for index := range read {
			if !sameSP(read[index], list.entries[index]) {
				return nil, ErrSPEntry
			}
		}
		return content, nil
	}, romwrite.PointerSite{
		Owner:        e.classOwner(list.class),
		Address:      list.wordAt,
		ExpectedWord: expected,
	})
	if err != nil {
		return err
	}
	for index := range changes {
		changes[index].Copied = true
	}
	plan.lists = append(plan.lists, changes...)
	return nil
}

// classOwner names the record a class word belongs to. A caller that supplies no owner
// function falls back to the list itself, which keeps the domain usable without records.
func (e *Editor) classOwner(class int) romwrite.Owner {
	if e.source.ClassOwner == nil {
		return romwrite.Owner{Resource: "animation_sp", ID: class}
	}
	return e.source.ClassOwner(class)
}

// rowWord packs one list row: the item or weapon type, its selector and the one-based
// animation number. SetSPEntry bounded every field, so the shifts cannot lose bits.
func rowWord(entry SPEntry) uint32 {
	return uint32(entry.Value&0xFF) |
		uint32(entry.Selector&0xFF)<<8 |
		uint32(entry.Animation&0xFFFF)<<16
}

// binaryWord encodes one list row: the item or weapon type, its selector and the one-based
// animation number.
func binaryWord(word uint32) []byte {
	return []byte{
		byte(word & 0xFF),       // #nosec G115 -- the mask keeps eight bits.
		byte(word >> 8 & 0xFF),  // #nosec G115 -- the mask keeps eight bits.
		byte(word >> 16 & 0xFF), // #nosec G115 -- the mask keeps eight bits.
		byte(word >> 24 & 0xFF), // #nosec G115 -- the mask keeps eight bits.
	}
}

func (e *Editor) Apply(plan *Plan) error {
	if plan == nil {
		return rom.ErrStale
	}
	return fault.Wrap(plan.commit.Apply(e.context), "animation.apply", fault.Context{
		Resource: "battle_animation",
	})
}

// planPayloads writes the payload words a draft changed, and copies the payloads of a record
// the operator made independent. The copy is appended first and the words are pointed at it
// afterwards; the bytes are read back from a prospective image before anything is scheduled.
func (e *Editor) planPayloads(
	plan *Plan,
	builder *romwrite.Builder,
	d *Draft,
	image []byte,
) error {
	ids := make([]int, 0, len(d.payloads))
	for id, draft := range d.payloads {
		if draft.copy || draft.moved() {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		draft := d.payloads[id]
		owner := e.format.owner(id)
		if draft.copy {
			if err := e.copyPayloads(plan, builder, draft, owner, image); err != nil {
				return err
			}
			continue
		}
		for payload := range PayloadCount {
			before := payloadOf(draft.record, Payload(payload))
			after := draft.values[payload]
			if before == after {
				continue
			}
			if err := builder.Patch(
				owner,
				payloadWord(draft.record, Payload(payload)),
				pointerBytes(after),
			); err != nil {
				return err
			}
			plan.payloads = append(plan.payloads, PayloadChange{
				ID:      id,
				Payload: Payload(payload),
				Before:  before,
				After:   after,
			})
		}
	}
	return nil
}

// moved reports whether any payload word the draft holds differs from the record.
func (d *payloadDraft) moved() bool {
	for index := range PayloadCount {
		if d.values[index] != payloadOf(d.record, Payload(index)) {
			return true
		}
	}
	return false
}

// copyPayloads appends the section table and the four streams and points the record at the
// copies, which is what makes the record's bytes its own.
func (e *Editor) copyPayloads(
	plan *Plan,
	builder *romwrite.Builder,
	draft *payloadDraft,
	owner romwrite.Owner,
	image []byte,
) error {
	sources := make([][]byte, PayloadCount)
	offsets := make([]int, PayloadCount)
	lengths := make([]int, PayloadCount)
	for payload := range PayloadCount {
		at := payloadOf(draft.record, Payload(payload))
		length := 0
		switch Payload(payload) {
		case SectionPayload:
			if !gba.Within(image, at, sectionSize) {
				return ErrFrame
			}
			length = sectionSize
		default:
			size, ok := StreamSize(image, at)
			if !ok {
				return ErrFrame
			}
			length = size
		}
		sources[payload] = image[at : at+length]
		lengths[payload] = length
	}
	for payload := range PayloadCount {
		at, err := builder.Append(sources[payload])
		if err != nil {
			return err
		}
		offsets[payload] = at
	}
	// The copies are read back from a prospective image: each payload must decode or hold a
	// section table, and its bytes must equal the source's.
	prospective := make([]byte, len(image))
	copy(prospective, image)
	for payload := range PayloadCount {
		at := offsets[payload]
		if at+lengths[payload] > len(prospective) {
			grown := make([]byte, at+lengths[payload])
			copy(grown, prospective)
			prospective = grown
		}
		copy(prospective[at:], sources[payload])
	}
	for payload := range PayloadCount {
		at := offsets[payload]
		if Payload(payload) != SectionPayload {
			if _, ok := StreamSize(prospective, at); !ok {
				return ErrFrame
			}
		}
		if !gba.Within(prospective, at, lengths[payload]) ||
			!slices.Equal(prospective[at:at+lengths[payload]], sources[payload]) {
			return ErrFrame
		}
	}
	for payload := range PayloadCount {
		if err := builder.Patch(
			owner,
			payloadWord(draft.record, Payload(payload)),
			pointerBytes(offsets[payload]),
		); err != nil {
			return err
		}
		plan.payloads = append(plan.payloads, PayloadChange{
			ID:      draft.record.ID,
			Payload: Payload(payload),
			Before:  payloadOf(draft.record, Payload(payload)),
			After:   offsets[payload],
			Copied:  true,
		})
	}
	total := 0
	for _, length := range lengths {
		total += length
	}
	plan.copies = append(plan.copies, Copy{
		ID:       draft.record.ID,
		Payloads: PayloadCount,
		Bytes:    total,
	})
	return nil
}

// SerializedFile is what a serialized animation holds, once its files are read: the stream, the
// frame dump it names, and the sheet PNGs in the order the dump indexes them.
type SerializedFile struct {
	Stream    []byte
	FrameData []byte
	Sheets    [][]byte
}

// ImportSerialized replaces one record's payloads with those a serialized animation holds. Every
// payload is appended and the five words are pointed at the new bytes together, so nothing the
// record named before is overwritten: those bytes may still be read by something this editor does
// not know about, and clearing them is not the same as proving them unused. See the write decision in
// docs/reference/animations.md.
func (e *Editor) ImportSerialized(id int, file SerializedFile) (plan *Plan, err error) {
	defer func() {
		err = fault.Wrap(err, "animation.import_serialized", fault.Context{
			Resource: "battle_animation",
		})
	}()
	payloads, err := ReadSerialize(file.Stream, file.FrameData, file.Sheets)
	if err != nil {
		return nil, err
	}
	return e.importPayloads(id, payloadSet{
		Section:   payloads.Section,
		FrameData: payloads.FrameData,
		Right:     payloads.Right,
		Left:      payloads.Left,
		Palette:   payloads.Palette,
		Sheets:    payloads.Sheets,
	})
}

// ImportText rebuilds one record's payloads from a text-form animation: the composited frame images
// are split back into a tile sheet and sprite lists, and everything is appended beside the record's
// current payloads rather than over them.
func (e *Editor) ImportText(id int, file TextFile) (plan *Plan, err error) {
	defer func() {
		err = fault.Wrap(err, "animation.import_text", fault.Context{
			Resource: "battle_animation",
		})
	}()
	payloads, err := ImportText(file)
	if err != nil {
		return nil, err
	}
	return e.importPayloads(id, payloadSet{
		Section:   payloads.Section,
		FrameData: payloads.FrameData,
		Right:     payloads.Right,
		Left:      payloads.Left,
		Palette:   payloads.Palette,
		Sheets:    payloads.Sheets,
	})
}

// payloadSet is the payload bytes one import appends: the section table, the frame stream with the
// sheets' indices still in it, the two OAM streams, the palette, and the tile sheets those indices
// name.
type payloadSet struct {
	Section   []byte
	FrameData []byte
	Right     []byte
	Left      []byte
	Palette   []byte
	Sheets    [][]byte
}

// importPayloads appends one payload set and points the record's five words at it. The sheets go in
// first because the frame stream has to name them by address.
func (e *Editor) importPayloads(
	id int,
	set payloadSet,
) (plan *Plan, err error) {
	snapshot := e.context.Capture()
	if err = e.context.Validate(snapshot.Data); err != nil {
		return nil, err
	}
	table, readErr := Read(snapshot.Data, e.format)
	if readErr != nil {
		return nil, readErr
	}
	record, ok := table.Record(id)
	if !ok || record.At < 0 {
		return nil, ErrFrame
	}
	if e.source.ProtectRange == nil || e.source.ProtectPointer == nil {
		return nil, edit.ErrLayout
	}
	builder := romwrite.NewBuilder(snapshot.Data, romwrite.Protection{
		Range:   e.source.ProtectRange,
		Pointer: e.source.ProtectPointer,
	})
	// The sheets go in first, because the frame dump has to name them by address.
	addresses := make([]int, 0, len(set.Sheets))
	for _, sheet := range set.Sheets {
		encoded, err := gba.CompressLZ77(sheet)
		if err != nil {
			return nil, err
		}
		at, err := builder.Append(encoded)
		if err != nil {
			return nil, err
		}
		addresses = append(addresses, at)
	}
	frame, err := addressFrames(set.FrameData, addresses)
	if err != nil {
		return nil, err
	}
	targets := make(map[Payload]int, PayloadCount)
	content := make(map[Payload][]byte, PayloadCount)
	content[SectionPayload] = set.Section
	for payload, stream := range map[Payload][]byte{
		FramePayload:   frame,
		RightPayload:   set.Right,
		LeftPayload:    set.Left,
		PalettePayload: set.Palette,
	} {
		encoded, err := gba.CompressLZ77(stream)
		if err != nil {
			return nil, err
		}
		content[payload] = encoded
	}
	for _, payload := range []Payload{
		SectionPayload,
		FramePayload,
		RightPayload,
		LeftPayload,
		PalettePayload,
	} {
		at, err := builder.Append(content[payload])
		if err != nil {
			return nil, err
		}
		targets[payload] = at
	}
	if err := readBack(snapshot.Data, targets, content, set); err != nil {
		return nil, err
	}
	plan = &Plan{}
	owner := e.format.owner(id)
	for _, payload := range []Payload{
		SectionPayload,
		FramePayload,
		RightPayload,
		LeftPayload,
		PalettePayload,
	} {
		before := payloadOf(record, payload)
		after := targets[payload]
		if err := builder.Patch(
			owner,
			payloadWord(record, payload),
			pointerBytes(after),
		); err != nil {
			return nil, err
		}
		plan.payloads = append(plan.payloads, PayloadChange{
			ID:      id,
			Payload: payload,
			Before:  before,
			After:   after,
		})
	}
	plan.copies = append(plan.copies, Copy{
		ID:       id,
		Payloads: PayloadCount,
		Bytes:    appendedBytes(content),
	})
	plan.commit = edit.NewCommit(
		snapshot.Stamp(),
		"battle_animation",
		builder.Plan().Edit,
	)
	return plan, nil
}

// addressFrames replaces each frame record's sheet index with that sheet's address, which is what a
// frame dump imported into an image has to hold.
func addressFrames(frameData []byte, addresses []int) ([]byte, error) {
	frame := slices.Clone(frameData)
	for at := 0; at+12 <= len(frame); {
		if frame[at+3] != frameMark {
			at += 4
			continue
		}
		index := int(gba.Uint32(frame, at+4))
		if index < 0 || index >= len(addresses) {
			return nil, ErrSerialized
		}
		// #nosec G115 -- the address is inside the image the append produced.
		putUint32(frame, at+4, uint32(0x08000000+addresses[index]))
		at += 12
	}
	return frame, nil
}

// readBack decodes what the plan appended inside a prospective image, so an import that would write
// a stream the engine cannot read stops before anything is scheduled.
func readBack(
	image []byte,
	targets map[Payload]int,
	content map[Payload][]byte,
	set payloadSet,
) error {
	prospective := slices.Clone(image)
	for payload, at := range targets {
		end := at + len(content[payload])
		if end > len(prospective) {
			prospective = append(prospective, make([]byte, end-len(prospective))...)
		}
		copy(prospective[at:], content[payload])
	}
	if !slices.Equal(
		prospective[targets[SectionPayload]:targets[SectionPayload]+len(content[SectionPayload])],
		content[SectionPayload],
	) {
		return ErrSerialized
	}
	for _, payload := range []Payload{
		FramePayload,
		RightPayload,
		LeftPayload,
		PalettePayload,
	} {
		at := targets[payload]
		decoded, err := gba.DecompressLZ77(prospective[at:], payloadLimit)
		if err != nil {
			return err
		}
		var want []byte
		switch payload {
		case FramePayload:
			want = set.FrameData
		case RightPayload:
			want = set.Right
		case LeftPayload:
			want = set.Left
		default:
			want = set.Palette
		}
		if payload == FramePayload {
			// The dump the import writes names the sheets by address, so only its shape is compared
			// here; the frames themselves are checked by drawing the record afterwards.
			if len(decoded) != len(want) {
				return ErrSerialized
			}
			continue
		}
		if !slices.Equal(decoded, want) {
			return ErrSerialized
		}
	}
	return nil
}

// appendedBytes is how many bytes the import appended.
func appendedBytes(content map[Payload][]byte) int {
	total := 0
	for _, payload := range content {
		total += len(payload)
	}
	return total
}

// pointerBytes encodes a file offset as the cartridge address a pointer word stores.
func pointerBytes(offset int) []byte {
	// #nosec G115 -- the offset came from the image or from an append inside it.
	return binaryWord(uint32(0x08000000 + offset))
}
