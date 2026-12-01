package patch

import (
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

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
