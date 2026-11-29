package patch

import (
	"image"
	"slices"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// ErrInstall marks an unusable install operation.
var ErrInstall = fault.Code{
	ID:   "game.invalid_patch_install",
	Kind: fault.InvalidInput,
}

// ErrUnsupportedInstall marks a recognized installer operation that this
// build does not implement yet.
var ErrUnsupportedInstall = fault.Code{
	ID:   "game.unsupported_patch_install",
	Kind: fault.Unsupported,
}

// Source injects the session's range write protection for installs and the
// ROM-derived macros an assembly payload resolves.
type Source struct {
	ProtectRange func(data []byte, owner romwrite.Owner, region romwrite.Range) error
	Prelude      func(data []byte) Prelude
	// Original returns the unmodified image when the operator supplied one; the
	// UNINSTALL operations restore bytes from it.
	Original func() ([]byte, bool)
	// Loaded holds the installs earlier sessions stored beside the ROM, oldest
	// first. They are listed and revertable exactly like the ones this session
	// applies.
	Loaded []InstallRecord
	// Remember stores one applied install beside the ROM. A failure is reported
	// after the edit stands, because the bytes are already written.
	Remember func(InstallRecord) error
}

// Editor owns patch install drafts against one document.
type Editor struct {
	context *edit.Context
	catalog Catalog
	source  Source
	texts   text.Format
	// records remembers the installs this session applied, so the same settings
	// can be reverted later without an unmodified ROM.
	records []InstallRecord
}

func NewEditor(
	context *edit.Context,
	catalog Catalog,
	source Source,
	texts text.Format,
) *Editor {
	return &Editor{
		context: context,
		catalog: catalog,
		source:  source,
		texts:   texts,
		records: slices.Clone(source.Loaded),
	}
}

// AddrDraft edits one ADDR patch's value. It binds the definition, the
// document revision and the resolved target addresses.
type AddrDraft struct {
	binding    edit.Stamp
	definition *Definition
	size       int
	hex        bool
	valueType  string
	addresses  []int
	value      int64
	original   []int64
}

// NewAddrDraft resolves an ADDR definition against the current snapshot. Only
// 1/2/4-byte knobs are supported; the legacy long-form variant is not.
func (e *Editor) NewAddrDraft(d *Definition) (result *AddrDraft, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.patch_addr_draft",
			fault.Context{
				Path: d.Path,
			},
		)
	}()
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	if d.Type != "ADDR" || d.Install == nil {
		return nil, ErrInstall
	}
	size := d.Install.DataSize
	if size == 0 {
		size = 1
	}
	if size != 1 && size != 2 && size != 4 {
		return nil, ErrInstall
	}
	parts := strings.FieldsFunc(d.Install.Address, func(r rune) bool {
		return r == ';' || r == ' '
	})
	if len(parts) == 0 {
		return nil, ErrInstall
	}
	draft := &AddrDraft{
		binding:    image.Stamp(),
		definition: d,
		size:       size,
		hex:        d.Install.Hex,
		valueType:  d.Install.ValueType,
	}
	for _, part := range parts {
		address, err := e.catalog.resolve(image.Data, d, part)
		if err != nil {
			return nil, err
		}
		if !gba.Within(image.Data, address, size) {
			return nil, fault.Wrap(
				ErrAddress,
				"game.patch_addr_target",
				fault.Context{
					Field: part,
				},
			)
		}
		draft.addresses = append(draft.addresses, address)
		var value int64
		for i := range size {
			value |= int64(image.Data[address+i]) << (i * 8)
		}
		draft.original = append(draft.original, value)
	}
	draft.value = draft.original[0]
	return draft, nil
}

func (d *AddrDraft) Current(e *Editor) bool {
	return d != nil && d.binding.Current(e.context)
}

func (d *AddrDraft) Hex() bool {
	return d.hex
}

func (d *AddrDraft) ValueType() string {
	return d.valueType
}

func (d *AddrDraft) Size() int {
	return d.size
}

func (d *AddrDraft) Value() int64 {
	return d.value
}

func (d *AddrDraft) Addresses() []int {
	return append([]int(nil), d.addresses...)
}

func (d *AddrDraft) Modified() bool {
	return d.value != d.original[0]
}

// Max is the largest accepted value for the draft's size.
func (d *AddrDraft) Max() int64 {
	return 1<<(8*d.size) - 1
}

func (d *AddrDraft) Set(value int64) error {
	if value < 0 || value > d.Max() {
		return edit.ErrValue
	}
	d.value = value
	return nil
}

// InstallMove is one planned write in an install preview. Appended moves add a
// payload at [Address, Address+Size) without replacing existing bytes. Before
// and After keep only the leading display bytes; Size is authoritative.
// Operation indexes the definition's installer steps, so one step that writes
// several ranges stays identifiable.
type InstallMove struct {
	Operation int
	Address   int
	Before    []byte
	After     []byte
	Size      int
	Appended  bool
}

// installDisplayBytes bounds the byte excerpts kept for the preview.
const installDisplayBytes = 32

// installPreviewMoves bounds the moves returned for display. Large text installs
// plan thousands of writes; the commit keeps all of them, while the preview lists
// the leading ones and reports the total.
const installPreviewMoves = 128

func displayExcerpt(data []byte) []byte {
	if len(data) > installDisplayBytes {
		data = data[:installDisplayBytes]
	}
	return append([]byte(nil), data...)
}

// InstallPlan is one immutable install preview tied to one document revision.
// Conflicts lists the planned writes that replace confirmed resources; applying
// such a plan needs an explicit authorization.
type InstallPlan struct {
	commit    *edit.Commit
	moves     []InstallMove
	conflicts []Conflict
	// picture is the imported picture a preview renders, for definitions that
	// install one; byte installers leave it nil.
	picture *image.RGBA
	// definition is the path of the definition the plan installs, so a revert can
	// name it.
	definition string
}

func (p *InstallPlan) Current(e *Editor) bool {
	return p != nil && p.commit.Current(e.context)
}

// Picture returns the imported picture a plan writes, or nil when the definition
// installs bytes rather than a picture.
func (p *InstallPlan) Picture() *image.RGBA {
	if p == nil || p.picture == nil {
		return nil
	}
	picture := image.NewRGBA(p.picture.Bounds())
	copy(picture.Pix, p.picture.Pix)
	return picture
}

// Conflicts returns the planned writes that replace bytes a confirmed resource
// claims, in planning order.
func (p *InstallPlan) Conflicts() []Conflict {
	return append([]Conflict(nil), p.conflicts...)
}

func (p *InstallPlan) Moves() []InstallMove {
	shown := p.moves
	if len(shown) > installPreviewMoves {
		shown = shown[:installPreviewMoves]
	}
	moves := make([]InstallMove, len(shown))
	for i, move := range shown {
		moves[i] = InstallMove{
			Operation: move.Operation,
			Address:   move.Address,
			Before:    displayExcerpt(move.Before),
			After:     displayExcerpt(move.After),
			Size:      move.Size,
			Appended:  move.Appended,
		}
	}
	return moves
}

// MoveCount returns the number of writes the plan commits.
func (p *InstallPlan) MoveCount() int {
	return len(p.moves)
}

// PlanAddrInstall freezes the draft's value writes with range protection;
// targets overlapping confirmed resources stop the plan with their claim
// error.
func (e *Editor) PlanAddrInstall(
	d *AddrDraft,
) (result *InstallPlan, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.plan_patch_install",
			fault.Context{
				Path: d.definition.Path,
			},
		)
	}()
	if d == nil {
		return nil, rom.ErrStale
	}
	if err = d.binding.Check(e.context); err != nil {
		return nil, err
	}
	image := e.context.Capture()
	if err = e.context.Validate(image.Data); err != nil {
		return nil, err
	}
	if !d.Modified() {
		return nil, edit.ErrValue
	}
	payload := make([]byte, d.size)
	for i := range payload {
		payload[i] = byte( // #nosec G115 -- the draft bounds the value to its size.
			d.value >> (i * 8),
		)
	}
	owner := romwrite.Owner{
		Resource: "patch",
		ID:       -1,
	}
	// A value draft may target bytes another resource declares; the overlap is
	// reported for review instead of stopping the plan.
	recorder := &conflictRecorder{
		check: e.source.ProtectRange,
	}
	protection := romwrite.Protection{}
	if recorder.check != nil {
		protection.Range = recorder.protection
	}
	builder := romwrite.NewBuilder(image.Data, protection)
	plan := &InstallPlan{
		definition: d.definition.Path,
	}
	for index, address := range d.addresses {
		recorder.operation = index
		before := make([]byte, d.size)
		copy(before, image.Data[address:address+d.size])
		if err := builder.Patch(owner, address, payload); err != nil {
			return nil, err
		}
		plan.moves = append(plan.moves, InstallMove{
			Address: address,
			Before:  before,
			After:   append([]byte(nil), payload...),
			Size:    len(payload),
		})
	}
	plan.commit = edit.NewCommit(
		d.binding,
		"patch.install",
		builder.Plan().Edit,
	)
	plan.conflicts = recorder.conflicts
	return plan, nil
}

// ApplyInstall commits a plan whose writes stay inside every confirmed resource.
// A plan that replaces confirmed data is refused until the caller authorizes it.
func (e *Editor) ApplyInstall(plan *InstallPlan) error {
	if plan == nil {
		return rom.ErrStale
	}
	if len(plan.conflicts) > 0 {
		conflict := plan.conflicts[0]
		return fault.New(
			ErrConflictsPending,
			"game.apply_patch_install",
			fault.Context{
				Resource: conflict.Resource,
				Range: &fault.Range{
					Offset: conflict.Range.Start,
					Length: conflict.Range.End - conflict.Range.Start,
				},
			},
			nil,
		)
	}
	return e.ApplyAuthorizedInstall(plan)
}

// ApplyAuthorizedInstall commits a plan after the user accepted the confirmed
// resources it replaces. The plan stays bound to its document revision, so an
// authorization cannot move to another input.
func (e *Editor) ApplyAuthorizedInstall(plan *InstallPlan) error {
	if plan == nil {
		return rom.ErrStale
	}
	size := len(e.context.Capture().Data)
	if err := plan.commit.Apply(e.context); err != nil {
		return err
	}
	record := e.remember(plan.definition, plan, size)
	if e.source.Remember == nil {
		return nil
	}
	return e.source.Remember(record)
}
