package supports

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// TalkDraft retains pair identities and order, so index and rank identify a
// target within one captured draft. Replacing the draft invalidates the target.
type dialogueTextTarget struct {
	entry *dialogueState
	index int
	rank  int
}

type dialogueTextChoice struct {
	view   components.TextChoice
	target dialogueTextTarget
}

type dialogueTextNavigation struct {
	target dialogueTextTarget
	id     uint16
}

func rankLabel(rank int) string {
	return []string{
		locales.SupportC(),
		locales.SupportB(),
		locales.SupportA(),
	}[rank]
}

func (p *Page) targetText(target dialogueTextTarget) (uint32, error) {
	if p.state.Session == nil || p.entry != target.entry ||
		target.entry.draft == nil ||
		!target.entry.draft.Current(p.state.Session.Supports) ||
		target.rank < 0 ||
		target.rank >= 3 {
		return 0, rom.ErrStale
	}
	rows := target.entry.draft.Talks()
	if target.index < 0 || target.index >= len(rows) {
		return 0, rom.ErrStale
	}
	return rows[target.index].Texts[target.rank], nil
}

func (p *Page) chooseDialogueText(target dialogueTextTarget) {
	if p.state.Busy {
		return
	}
	id, err := p.targetText(target)
	if err != nil {
		p.state.SetErr(err)
		return
	}
	choice := &dialogueTextChoice{
		target: target,
	}
	choice.view.Open(id, p.content.FocusChoose)
	p.choice = choice
}

func (p *Page) textChoiceView(c *ui.Context) {
	choice := p.choice
	if choice == nil {
		return
	}
	target := choice.target
	choice.view.Render(c, p.state, components.TextChoiceTask{
		Field: rankLabel(target.rank),
		Check: func() error {
			_, err := p.targetText(target)
			return err
		},
		Choose: func(id uint16) error {
			if _, err := p.targetText(target); err != nil {
				return err
			}
			if err := target.entry.draft.SetText(
				target.index,
				target.rank,
				id,
			); err != nil {
				return err
			}
			target.entry.plan, target.entry.err, target.entry.editText = nil, nil, nil
			return nil
		},
	})
	if !choice.view.IsOpen() {
		p.choice = nil
	}
}

func (p *Page) editDialogueText(target dialogueTextTarget) {
	if p.state.Busy || p.openText == nil {
		return
	}
	id, err := p.targetText(target)
	if err != nil || id == 0 || id > 65535 {
		return
	}
	entry := target.entry
	if !entry.draft.Modified() {
		p.openText(uint16(id))
		return
	}
	entry.plan, entry.err = p.state.Session.Supports.PlanTalks(entry.draft)
	p.state.Report("support.preview", entry.err)
	if entry.err == nil {
		entry.editText = &dialogueTextNavigation{
			target: target,
			id:     uint16(id),
		}
	}
}

func (p *Page) checkTextNavigation(entry *dialogueState, stale bool) {
	next := entry.editText
	if next == nil {
		return
	}
	id, err := p.targetText(next.target)
	if stale || entry.plan == nil || err != nil || p.rank != next.target.rank ||
		p.selected < 0 || p.selected >= len(p.rows) ||
		p.rows[p.selected].Index != next.target.index || id != uint32(next.id) {
		entry.editText = nil
	}
}
