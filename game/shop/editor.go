package shop

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// Source supplies confirmed references and prevents damaged owner layouts from
// overwriting unrelated live resources. Unresolved owners remain diagnostics.
type Source struct {
	References     func([]byte) ([]Reference, []error)
	ProtectPointer func(data []byte, owner romwrite.Owner, site int) error
}

type Entry struct {
	Reference

	Address     int
	Count       int
	Null        bool
	UsesDefault bool
	Empty       bool
	Err         error
}

type Editor struct {
	context  *edit.Context
	format   Format
	source   Source
	image    edit.Input
	binding  edit.Stamp
	entries  []Entry
	warnings []error
}

func New(context *edit.Context, format Format, source Source) *Editor {
	return &Editor{
		context: context,
		format:  format,
		source:  source,
	}
}

func (s *Editor) Refresh() {
	if s.binding.Current(s.context) {
		return
	}
	s.image = s.context.Capture()
	s.binding = s.image.Stamp()
	s.entries, s.warnings = nil, nil
	refs := s.format.References()
	if s.source.References != nil {
		additional, warnings := s.source.References(s.image.Data)
		refs = append(refs, additional...)
		s.warnings = warnings
	}
	for _, ref := range refs {
		s.entries = append(s.entries, s.readEntry(ref))
	}
}

func (s *Editor) Entries() ([]Entry, []error) {
	s.Refresh()
	return slices.Clone(s.entries), slices.Clone(s.warnings)
}

func (s *Editor) readEntry(ref Reference) Entry {
	entry := Entry{
		Reference: ref,
	}
	data := s.image.Data
	if ref.Pointer < 0xC0 || ref.Pointer%4 != 0 ||
		!gba.Within(data, ref.Pointer, 4) {
		entry.Err = ErrInventory
		return entry
	}
	entry.Null = gba.Uint32(data, ref.Pointer) == 0
	var inventory *Draft
	if entry.Null &&
		(ref.Key.Origin == Chapter || ref.Key.Origin == Preparation) {
		inventory, entry.Err = s.format.Default(data)
		entry.UsesDefault = true
	} else if address, valid := gba.Pointer(
		data,
		ref.Pointer,
	); valid {
		inventory, entry.Err = Read(data, address)
	} else {
		entry.Err = ErrInventory
	}
	if inventory != nil {
		entry.Address, entry.Count = inventory.Address(), inventory.Count()
		entry.Empty = inventory.WorldMapHidden()
	}
	return entry
}
