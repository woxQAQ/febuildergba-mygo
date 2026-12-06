package sound

import (
	"maps"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// Three tables beside the song table are lists the engine reads by index: which song plays for
// a boss character, which backgrounds the sound room shows, and where a class's footsteps are.
// Each row holds one value the game reads, so an edit replaces that value and nothing else.
const (
	// BossRowSize is one boss music row: the character byte, three bytes nothing reads, and
	// the song word.
	BossRowSize = 8
	// BossSongOffset is the song word inside one boss music row.
	BossSongOffset = 4
	// RoomCGRowSize is one sound room background row: a single CG word.
	RoomCGRowSize = 4
	// FootStepRowSize is one class footstep row: a pointer to that class's steps.
	FootStepRowSize = 4
	// bossLookahead and bossWarmup are the pinned reader's stop rule: after the first ten
	// rows, ten rows of zeroes end the table.
	bossLookahead = 10
	bossWarmup    = 10
	// bossEndMark ends a boss music table: the character byte and its neighbor are FF.
	bossEndMark = 0xFFFF
	// ListLimit bounds every scan, so a stray pointer run is not read as a list.
	ListLimit = 2048
)

// ErrList reports a list whose declared slot does not name one.
var ErrList = fault.Code{
	ID:   "game.sound_list_unreadable",
	Kind: fault.InvalidData,
}

// ErrListValue reports a value a row cannot hold or an address that is not a footstep group.
var ErrListValue = fault.Code{
	ID:   "game.sound_list_value",
	Kind: fault.InvalidInput,
}

// BossMusic is one row of the boss music table: the character whose appearance starts the
// song, and the song.
type BossMusic struct {
	ID int
	At int
	// Character is the unit ID the row names; Song is the song ID.
	Character int
	Song      int
}

// SoundRoomCG is one row of the sound room background list: the CG the sound room shows.
type SoundRoomCG struct {
	ID int
	At int
	CG int
}

// FootSteps is one row of the class footstep list. Row zero is the class the patch's switch
// statement starts at, so Class is that base plus the row, and Address is the cartridge address
// of that class's steps.
type FootSteps struct {
	ID    int
	At    int
	Class int
	// Address is the footstep group the row names, zero for a row that names none.
	Address int
}

// BossMusic reads the boss music table. A version without the table, as FE6 is, reports that
// its slot names nothing rather than an empty table.
func (f Format) BossMusic(data []byte) ([]BossMusic, error) {
	start, err := f.listStart(data, f.Boss)
	if err != nil {
		return nil, err
	}
	rows := make([]BossMusic, 0, 16)
	for id := range ListLimit {
		at := start + id*BossRowSize
		if !gba.Within(data, at, BossRowSize) {
			break
		}
		if gba.Uint16(data, at) == bossEndMark {
			break
		}
		if id >= bossWarmup && emptyBossRun(data, at, bossLookahead) {
			break
		}
		rows = append(rows, BossMusic{
			ID:        id,
			At:        at,
			Character: int(data[at]),
			Song:      int(gba.Uint32(data, at+BossSongOffset)),
		})
	}
	return rows, nil
}

// emptyBossRun reports whether count rows from at are all zeroes, which is where the pinned
// reader stops a boss music table.
func emptyBossRun(data []byte, at, count int) bool {
	for row := range count {
		site := at + row*BossRowSize
		if !gba.Within(data, site, BossRowSize) {
			return false
		}
		if gba.Uint32(data, site) != 0 {
			return false
		}
	}
	return true
}

// SoundRoomCGs reads the sound room background list, which ends at a row of FF bytes.
func (f Format) SoundRoomCGs(data []byte) ([]SoundRoomCG, error) {
	start, err := f.listStart(data, f.RoomCG)
	if err != nil {
		return nil, err
	}
	rows := make([]SoundRoomCG, 0, 32)
	for id := range ListLimit {
		at := start + id*RoomCGRowSize
		if !gba.Within(data, at, RoomCGRowSize) {
			break
		}
		word := gba.Uint32(data, at)
		if word == emptyRoomMark {
			break
		}
		rows = append(rows, SoundRoomCG{
			ID: id,
			At: at,
			CG: int(word),
		})
	}
	return rows, nil
}

// FootStepRows reads the class footstep list. The table exists only where the class footstep
// patch is installed, and a retail image already holds a pointer and a byte that look like one at
// those slots, so the patch is recognized by the Thumb shape it writes: a SUB immediate on a
// class ID followed by a CMP immediate that gives the last ID. Row zero is the SUB operand, the
// row count is one more than the CMP operand.
func (f Format) FootStepRows(data []byte) ([]FootSteps, error) {
	if f.FootSteps == 0 {
		return nil, ErrList
	}
	base, count, ok := switch2Rows(data, f.Switch2)
	if !ok {
		return nil, ErrList
	}
	start, err := f.listStart(data, f.FootSteps)
	if err != nil {
		return nil, err
	}
	rows := make([]FootSteps, 0, count)
	for id := range min(count, ListLimit) {
		at := start + id*FootStepRowSize
		if !gba.Within(data, at, FootStepRowSize) {
			break
		}
		row := FootSteps{
			ID:    id,
			At:    at,
			Class: base + id,
		}
		if address := gba.Uint32(data, at); address != 0 {
			row.Address = int(address)
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, ErrList
	}
	return rows, nil
}

// switch2Rows reads the switch statement the footstep patch rewrote: the class it starts at, and
// how many rows the statement covers. An older compiler puts a `ldr r2, [sp]` between the two
// comparisons, which moves them two bytes apart, so the shape is read at both spacings. The
// pinned expansion writes the row count at the second spacing, and the pinned reader does not
// account for it; this follows the expansion.
func switch2Rows(data []byte, slot int) (base, count int, ok bool) {
	if slot == 0 || !gba.Within(data, slot, 6) {
		return 0, 0, false
	}
	extra := 0
	if gba.Uint16(data, slot+2) == 0x9A00 {
		extra = 2
	}
	// SUB immediate on a register, then CMP immediate: both opcodes are in the ranges the
	// compiler emits for `sub r0, #x` and `cmp r0, #y`.
	if op := data[slot+1]; op < 0x38 || op > 0x3D {
		return 0, 0, false
	}
	if op := data[slot+3+extra]; op < 0x28 || op > 0x2D {
		return 0, 0, false
	}
	return int(data[slot]), int(data[slot+2+extra]) + 1, true
}

// listStart resolves the pointer one slot holds.
func (f Format) listStart(data []byte, slot int) (int, error) {
	if slot < 0xC0 {
		return 0, ErrList
	}
	start, ok := gba.Pointer(data, slot)
	if !ok {
		return 0, ErrList
	}
	return start, nil
}

// listOwner names one row of a list in resource claims and in a plan's writes.
func listOwner(resource string, id int) romwrite.Owner {
	return romwrite.Owner{
		Resource: resource,
		ID:       id,
	}
}

// The three lists as resources, so a plan states which table a write belongs to.
const (
	BossMusicResource = "boss_music"
	SoundRoomResource = "sound_room_cg"
	FootStepsResource = "class_footsteps"
)

// Lists edits the three tables beside the song table. Every row holds one value the engine
// reads, so a write replaces that value where it lies and leaves the rest of the row as the
// image wrote it.
type Lists struct {
	context *edit.Context
	format  Format
	source  Source
}

func NewLists(context *edit.Context, format Format, source Source) *Lists {
	return &Lists{
		context: context,
		format:  format,
		source:  source,
	}
}

// ListDraft holds one reading of the three lists. Nothing is written until Plan asks for the
// bytes.
type ListDraft struct {
	binding  edit.Stamp
	image    []byte
	boss     []BossMusic
	room     []SoundRoomCG
	feet     []FootSteps
	original listValues
	edited   listValues
}

// listValues holds one value per row of each list, keyed by row position, so a draft can tell
// what moved without copying whole rows.
type listValues struct {
	boss map[int]int
	room map[int]int
	feet map[int]int
}

func (v listValues) clone() listValues {
	return listValues{
		boss: cloneMap(v.boss),
		room: cloneMap(v.room),
		feet: cloneMap(v.feet),
	}
}

func cloneMap(values map[int]int) map[int]int {
	if values == nil {
		return map[int]int{}
	}
	copied := make(map[int]int, len(values))
	maps.Copy(copied, values)
	return copied
}

func (l *Lists) NewDraft() (draft *ListDraft, err error) {
	defer func() {
		err = fault.Wrap(err, "sound.read_lists", fault.Context{
			Resource: "sound_list",
		})
	}()
	image := l.context.Capture()
	if err = l.context.Validate(image.Data); err != nil {
		return nil, err
	}
	draft = &ListDraft{
		binding: image.Stamp(),
		image:   image.Data,
	}
	// A list the version does not declare, or one the image cannot supply, is empty rather
	// than fatal: an image that has a boss music table and no sound room backgrounds is
	// ordinary.
	draft.boss, _ = l.format.BossMusic(image.Data)
	draft.room, _ = l.format.SoundRoomCGs(image.Data)
	draft.feet, _ = l.format.FootStepRows(image.Data)
	draft.original = listValues{
		boss: make(map[int]int, len(draft.boss)),
		room: make(map[int]int, len(draft.room)),
		feet: make(map[int]int, len(draft.feet)),
	}
	for _, row := range draft.boss {
		draft.original.boss[row.ID] = row.Song
	}
	for _, row := range draft.room {
		draft.original.room[row.ID] = row.CG
	}
	for _, row := range draft.feet {
		draft.original.feet[row.ID] = row.Address
	}
	draft.edited = draft.original.clone()
	return draft, nil
}

func (d *ListDraft) Current(l *Lists) bool {
	return d != nil && d.binding.Current(l.context)
}

// Boss reports the boss music rows, with the songs the draft holds.
func (d *ListDraft) Boss() []BossMusic {
	rows := slices.Clone(d.boss)
	for index := range rows {
		rows[index].Song = d.edited.boss[rows[index].ID]
	}
	return rows
}

// RoomCGs reports the sound room backgrounds the draft holds.
func (d *ListDraft) RoomCGs() []SoundRoomCG {
	rows := slices.Clone(d.room)
	for index := range rows {
		rows[index].CG = d.edited.room[rows[index].ID]
	}
	return rows
}

// FootSteps reports the class footstep rows the draft holds.
func (d *ListDraft) FootSteps() []FootSteps {
	rows := slices.Clone(d.feet)
	for index := range rows {
		rows[index].Address = d.edited.feet[rows[index].ID]
	}
	return rows
}

// SetBossSong changes which song one boss character starts. The song ID is a table index, so
// only the image's song count bounds it.
func (d *ListDraft) SetBossSong(row, song int) error {
	if _, ok := d.original.boss[row]; !ok || song < 0 || song > ListLimit {
		return ErrListValue
	}
	d.edited.boss[row] = song
	return nil
}

// SetRoomCG changes the background one sound room row shows.
func (d *ListDraft) SetRoomCG(row, cg int) error {
	if _, ok := d.original.room[row]; !ok || cg < 0 {
		return ErrListValue
	}
	d.edited.room[row] = cg
	return nil
}

// SetFootStep points one class's footsteps at a group another row already names. The pinned
// editor offers preset groups from configuration data the repository does not carry, so this
// offers the groups the image itself has rather than addresses from nowhere.
func (d *ListDraft) SetFootStep(row, address int) error {
	class, ok := d.original.feet[row]
	if !ok || address < 0 {
		return ErrListValue
	}
	if address == class {
		return nil
	}
	named := false
	for _, held := range d.original.feet {
		if held == address && address != 0 {
			named = true
			break
		}
	}
	if !named {
		return ErrListValue
	}
	d.edited.feet[row] = address
	return nil
}

// FootStepGroups lists the distinct groups the list already names, so a page can offer them.
func (d *ListDraft) FootStepGroups() []int {
	groups := make([]int, 0, len(d.original.feet))
	for _, address := range d.original.feet {
		if address == 0 || slices.Contains(groups, address) {
			continue
		}
		groups = append(groups, address)
	}
	slices.Sort(groups)
	return groups
}

// Modified reports whether the draft holds an edit.
func (d *ListDraft) Modified() bool {
	return len(changedValues(d.original.boss, d.edited.boss)) > 0 ||
		len(changedValues(d.original.room, d.edited.room)) > 0 ||
		len(changedValues(d.original.feet, d.edited.feet)) > 0
}

// changedValues lists the rows whose value the draft moved.
func changedValues(original, edited map[int]int) []int {
	var rows []int
	for row, value := range edited {
		if original[row] != value {
			rows = append(rows, row)
		}
	}
	slices.Sort(rows)
	return rows
}

// ListChange is one row of one list before and after.
type ListChange struct {
	Resource string
	Row      int
	Before   int
	After    int
}

type ListPlan struct {
	commit  *edit.Commit
	changes []ListChange
}

func (p *ListPlan) Changes() []ListChange {
	if p == nil {
		return nil
	}
	return slices.Clone(p.changes)
}

func (p *ListPlan) Current(l *Lists) bool {
	return p != nil && p.commit.Current(l.context)
}

// Plan turns the draft into one edit: each moved value replaces the word the row holds.
func (l *Lists) Plan(d *ListDraft) (plan *ListPlan, err error) {
	defer func() {
		err = fault.Wrap(err, "sound.plan_lists", fault.Context{
			Resource: "sound_list",
		})
	}()
	if d == nil {
		return nil, rom.ErrStale
	}
	if err = d.binding.Check(l.context); err != nil {
		return nil, err
	}
	if !d.Modified() {
		return nil, edit.ErrValue
	}
	if l.source.ProtectRange == nil {
		return nil, edit.ErrLayout
	}
	image := l.context.Capture()
	if err = l.context.Validate(image.Data); err != nil {
		return nil, err
	}
	builder := romwrite.NewBuilder(image.Data, romwrite.Protection{
		Range:   l.source.ProtectRange,
		Pointer: l.source.ProtectPointer,
	})
	plan = &ListPlan{}
	for _, row := range changedValues(d.original.boss, d.edited.boss) {
		at := d.boss[row].At + BossSongOffset
		if err := builder.Patch(
			listOwner(BossMusicResource, row),
			at,
			wordBytes(d.edited.boss[row]),
		); err != nil {
			return nil, err
		}
		plan.changes = append(plan.changes, ListChange{
			Resource: BossMusicResource,
			Row:      row,
			Before:   d.original.boss[row],
			After:    d.edited.boss[row],
		})
	}
	for _, row := range changedValues(d.original.room, d.edited.room) {
		if err := builder.Patch(
			listOwner(SoundRoomResource, row),
			d.room[row].At,
			wordBytes(d.edited.room[row]),
		); err != nil {
			return nil, err
		}
		plan.changes = append(plan.changes, ListChange{
			Resource: SoundRoomResource,
			Row:      row,
			Before:   d.original.room[row],
			After:    d.edited.room[row],
		})
	}
	for _, row := range changedValues(d.original.feet, d.edited.feet) {
		if err := builder.Patch(
			listOwner(FootStepsResource, row),
			d.feet[row].At,
			pointerBytesOf(d.edited.feet[row]),
		); err != nil {
			return nil, err
		}
		plan.changes = append(plan.changes, ListChange{
			Resource: FootStepsResource,
			Row:      row,
			Before:   d.original.feet[row],
			After:    d.edited.feet[row],
		})
	}
	plan.commit = edit.NewCommit(d.binding, "sound_list", builder.Plan().Edit)
	return plan, nil
}

func (l *Lists) Apply(plan *ListPlan) error {
	if plan == nil {
		return rom.ErrStale
	}
	return fault.Wrap(plan.commit.Apply(l.context), "sound.apply_lists", fault.Context{
		Resource: "sound_list",
	})
}

// wordBytes encodes one value the row stores as a word.
func wordBytes(value int) []byte {
	// #nosec G115 -- the setters bounded every value to the width the row holds.
	word := uint32(value)
	return []byte{
		byte(word & 0xFF),
		byte(word >> 8 & 0xFF),
		byte(word >> 16 & 0xFF),
		byte(word >> 24 & 0xFF),
	}
}

// pointerBytesOf encodes an address a footstep row stores; a row that names nothing keeps the
// zero word the image holds.
func pointerBytesOf(address int) []byte {
	return wordBytes(address)
}
