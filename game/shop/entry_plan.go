package shop

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// EntryPlan freezes both the appended inventory and its one selected pointer.
// Known uses describe sharing before the change, not a complete ROM reference index.
type EntryPlan struct {
	commit   *edit.Commit
	before   int
	after    int
	count    int
	uses     []Reference
	affected []Reference
}

func (p *EntryPlan) Before() int {
	return p.before
}

func (p *EntryPlan) After() int {
	return p.after
}

func (p *EntryPlan) Count() int {
	return p.count
}

func (p *EntryPlan) Size() int {
	return p.commit.Size()
}

func (p *EntryPlan) Uses() []Reference {
	return slices.Clone(p.uses)
}

func (p *EntryPlan) Affected() []Reference {
	return slices.Clone(p.affected)
}

func (p *EntryPlan) Current(
	s *Editor,
) bool {
	return p != nil && p.commit.Current(s.context)
}

func (s *Editor) Plan(d *EntryDraft) (*EntryPlan, error) {
	if d == nil {
		return nil, rom.ErrStale
	}
	if err := d.binding.Check(s.context); err != nil {
		return nil, err
	}
	s.Refresh()
	if err := s.context.Validate(s.image.Data); err != nil {
		return nil, err
	}
	if !d.Modified() {
		return nil, edit.ErrValue
	}
	if s.source.ProtectPointer == nil {
		return nil, edit.ErrLayout
	}
	builder := romwrite.NewBuilder(
		s.image.Data,
		romwrite.Protection{
			Pointer: s.source.ProtectPointer,
		},
	)
	after, err := builder.Replace(d.inventory.Payload(), romwrite.PointerSite{
		Owner:        d.entry.Key.Owner(),
		Address:      d.entry.Pointer,
		ExpectedWord: gba.Uint32(s.image.Data, d.entry.Pointer),
	})
	if err != nil {
		return nil, err
	}
	result := &EntryPlan{
		commit: edit.NewCommit(
			d.binding,
			"Edit shop inventory",
			builder.Plan().Edit,
		),
		before: d.entry.Address,
		after:  after,
		count:  d.inventory.Count(),
	}
	for _, entry := range s.entries {
		if d.entry.Address != 0 && entry.Address == d.entry.Address {
			result.uses = append(result.uses, entry.Reference)
		}
		if entry.Pointer == d.entry.Pointer ||
			(d.entry.Key.Origin == Default && entry.UsesDefault) {
			result.affected = append(result.affected, entry.Reference)
		}
	}
	return result, nil
}

func (s *Editor) Apply(plan *EntryPlan) error {
	if plan == nil {
		return rom.ErrStale
	}
	return plan.commit.Apply(s.context)
}
