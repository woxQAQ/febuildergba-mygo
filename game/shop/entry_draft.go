package shop

import (
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
)

// EntryDraft owns one selected preparation/default/world-map reference. Its
// inventory can be replaced with a fresh empty list without writing a null pointer.
type EntryDraft struct {
	binding   edit.Stamp
	entry     Entry
	inventory *Draft
}

func (d *EntryDraft) Entry() Entry {
	return d.entry
}

func (d *EntryDraft) Inventory() *Draft {
	return d.inventory
}

func (d *EntryDraft) Current(
	s *Editor,
) bool {
	return d != nil && d.binding.Current(s.context)
}

func (d *EntryDraft) Modified() bool {
	return d.inventory != nil && d.inventory.Modified()
}

// Clear also initializes a confirmed world-map slot whose pointer is null.
// It always uses a zero first halfword, including when the old terminator's
// second byte was nonzero.
func (d *EntryDraft) Clear() {
	d.inventory = NewDraft()
}

func (s *Editor) NewDraft(key Key) (*EntryDraft, error) {
	s.Refresh()
	if err := s.context.Validate(s.image.Data); err != nil {
		return nil, err
	}
	for _, entry := range s.entries {
		if entry.Key != key {
			continue
		}
		if key.Origin == Chapter {
			return nil, edit.ErrField
		}
		if entry.Err != nil && (key.Origin != WorldMap || !entry.Null) {
			return nil, entry.Err
		}
		draft := &EntryDraft{
			binding: s.binding,
			entry:   entry,
		}
		if entry.Err == nil {
			inventory, err := Read(s.image.Data, entry.Address)
			if err != nil {
				return nil, err
			}
			draft.inventory = inventory
		}
		return draft, nil
	}
	return nil, edit.ErrField
}
