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

type Plan struct {
	commit  *edit.Commit
	changes []Change
	lists   []SPChange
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
