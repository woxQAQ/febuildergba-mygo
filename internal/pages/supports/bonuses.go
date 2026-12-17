package supports

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/support"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type bonusInput struct {
	text    string
	invalid bool
	focus   ui.Element
}

type bonusState struct {
	draft        *support.BonusDraft
	plan         *support.BonusPlan
	err          error
	inputs       map[string]*bonusInput
	review       components.DraftReview
	retry        ui.Element
	focusKey     string
	restoreFocus bool
}

func (s *bonusState) invalid() bool {
	for _, value := range s.inputs {
		if value.invalid {
			return true
		}
	}
	return false
}

func affinityCaption(id uint8) string {
	labels := []string{
		locales.AffinityNone(),
		locales.AffinityFire(),
		locales.AffinityThunder(),
		locales.AffinityWind(),
		locales.AffinityIce(),
		locales.AffinityDark(),
		locales.AffinityLight(),
		locales.AffinityAnima(),
	}
	if int(id) < len(labels) {
		return fmt.Sprintf("%02X %s", id, labels[id])
	}
	return fmt.Sprintf("%02X", id)
}

func bonusLabels() [6]string {
	return [6]string{
		locales.SupportBonusAttack(),
		locales.SupportBonusDefense(),
		locales.SupportBonusHit(),
		locales.SupportBonusAvoid(),
		locales.SupportBonusCritical(),
		locales.SupportBonusDodge(),
	}
}

func (p *Page) bonusDraft() *bonusState {
	e := p.state.Session.Supports
	entry := p.bonuses
	if entry != nil && entry.draft != nil && !entry.draft.Current(e) &&
		!entry.draft.Modified() &&
		!entry.invalid() {
		entry = nil
	}
	if entry == nil {
		entry = &bonusState{
			inputs: make(map[string]*bonusInput),
		}
		entry.draft, entry.err = e.NewBonusDraft()
		p.bonuses = entry
	}
	return entry
}

func (p *Page) focusBonusEditor(entry *bonusState) {
	if field := entry.inputs[entry.focusKey]; field != nil &&
		field.focus.Valid() {
		field.focus.Focus()
		return
	}
	if entry.draft != nil {
		if rows := entry.draft.Rows(); len(rows) > 0 {
			key := fmt.Sprintf("%d/%d", rows[0].Index, support.AttackBonus)
			if field := entry.inputs[key]; field != nil &&
				field.focus.Valid() {
				field.focus.Focus()
				return
			}
		}
	}
	if entry.retry.Valid() {
		entry.retry.Focus()
		return
	}
	p.sections.Focus()
}

func (p *Page) bonusView() {
	entry := p.bonusDraft()
	reload := func() {
		if p.state.Busy || p.bonuses != entry {
			return
		}
		p.bonuses = nil
		fresh := p.bonusDraft()
		fresh.focusKey, fresh.restoreFocus = entry.focusKey, true
	}
	available := components.ContentWidth(p.state, 0, 32)
	binding.ScrollView(entry).
		Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16), style.Gap(12)).
		Children(func() {
			if entry.draft == nil {
				components.InlineError(entry.err)
				ui.Button(locales.QuoteReload()).
					Ref(&entry.retry).
					Style(style.AlignSelf(style.Start)).
					Disabled(p.state.Busy).
					OnClick(binding.Action(reload))
				return
			}
			stale := !entry.draft.Current(p.state.Session.Supports)
			if stale && entry.plan == nil {
				components.StaleBanner(
					locales.SupportStale(),
				)
			}
			components.PageHeader(components.PageHeaderOptions{
				Title: locales.SupportBonuses(),
				Help:  locales.SupportBonusScope(),
			})
			if entry.draft.Modified() || entry.invalid() || stale {
				entry.review.Render(p.state, components.DraftReviewActions{
					PreviewLabel: locales.SupportPreview(),
					Reviewed:     entry.plan != nil,
					Stale:        stale,
					CanPreview:   !entry.invalid() && entry.draft.Modified(),
					Preview: func() bool {
						if p.bonuses != entry ||
							!entry.draft.Current(p.state.Session.Supports) {
							return false
						}
						entry.plan, entry.err = p.state.Session.Supports.PlanBonuses(
							entry.draft,
						)
						p.state.Report("editor.operation", entry.err)
						return entry.plan != nil
					},
					Edit: func() {
						if p.bonuses == entry &&
							entry.draft.Current(p.state.Session.Supports) {
							entry.plan = nil
							p.focusBonusEditor(entry)
						}
					},
					Reload: reload,
				})
				if entry.invalid() {
					ui.Text(locales.SupportBonusRange()).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
				}
			}
			components.InlineError(entry.err)
			if entry.plan != nil {
				p.bonusPreview(entry, reload)
			}
			rows := entry.draft.Rows()
			if len(rows) == 0 {
				components.EmptyPane(locales.SupportBonusEmpty())
				return
			}
			components.FluidMatrix(
				max(float32(300), available),
				640,
				0,
				[]style.Track{
					style.Fixed(144),
					style.Fr(1),
					style.Fr(1),
					style.Fr(1),
					style.Fr(1),
					style.Fr(1),
					style.Fr(1),
				},
				func() {
					ui.Text(locales.Affinity()).
						Style(style.FontWeight(style.Bold))
					for _, label := range bonusLabels() {
						ui.Text(label).
							Style(style.FontSize(components.FontCaption), style.TextAlign(style.End), style.Padding(0, 6, 0, 6))
					}
					for _, row := range rows {
						caption := affinityCaption(row.Affinity)
						label := ui.Text(caption).
							Style(style.SingleLine(true))
						if !row.Effective {
							label.Style(style.TextColor(style.Palette.TextMuted)).
								Tooltip(locales.SupportBonusShadowed())
						}
						for kind, value := range row.Values {
							p.bonusField(
								entry,
								row,
								support.BonusKind(kind),
								value,
								caption,
							)
						}
					}
				})
		})
	if entry.restoreFocus {
		p.focusBonusEditor(entry)
		entry.restoreFocus = false
	}
}

func (p *Page) bonusField(
	entry *bonusState,
	row support.AffinityBonuses,
	kind support.BonusKind,
	value uint8,
	caption string,
) {
	stale := !entry.draft.Current(p.state.Session.Supports)
	key := fmt.Sprintf("%d/%d", row.Index, kind)
	field := entry.inputs[key]
	if field == nil {
		field = &bonusInput{
			text: strconv.Itoa(int(value)),
		}
		entry.inputs[key] = field
	}
	help := locales.SupportBonusScope()
	if !row.Effective {
		help = locales.SupportBonusShadowed() + "\n" + help
	}
	control := components.TextDraft(
		p.state,
		binding.Text(&field.text, ui.TextInput).Key(key).
			Ref(&field.focus).
			Style(style.Height(26), style.Padding(3, 6), style.FontFeatures("tnum"), style.TextAlign(style.End)).
			Label(fmt.Sprintf("%s / %s / #%d", caption, bonusLabels()[kind], row.Index+1)).
			Tooltip(help).
			Disabled(p.state.Busy || stale).OnChange(func() {
			entry.plan = nil
			parsed, err := input.ParseInteger(field.text)
			field.invalid = err != nil || parsed < 0 || parsed > 255
			if !field.invalid {
				entry.err = entry.draft.Set(row.Index, kind, int(parsed))
			}
		}),
	)
	ui.Watch(control.Focused, func(focused, _ bool) {
		if focused {
			entry.focusKey = key
		}
	})
	if field.invalid {
		control.Error(locales.SupportBonusRange())
	}
}

func (p *Page) bonusPreview(entry *bonusState, reload func()) {
	plan := entry.plan
	components.ReviewSurface().Children(func() {
		ui.Text(locales.SupportBonusApplyHelp()).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		if plan.UsesError() != nil {
			ui.Text(locales.SupportBonusUsersIncomplete()+" "+components.ErrorText(plan.UsesError())).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Warning))
		}
		for _, change := range plan.Changes() {
			ui.Column().Key(change.Index).Style(style.Gap(4)).Children(func() {
				ui.Text(affinityCaption(change.Affinity)).
					Style(style.FontWeight(style.Bold))
				ui.Row().
					Style(style.Wrap(true), style.Gap(12)).
					Children(func() {
						for kind, value := range change.After {
							if value != change.Before[kind] {
								ui.Textf("%s: %d → %d", bonusLabels()[kind], change.Before[kind], value).
									Style(style.FontSize(components.FontCaption))
							}
						}
					})
				if !change.Effective {
					ui.Text(locales.SupportBonusShadowed()).
						Style(style.FontSize(components.FontCaption))
				}
				if len(change.Units) > 0 {
					ui.ScrollView().
						Style(style.MaxHeight(100)).
						Children(func() {
							ui.Row().
								Style(style.Wrap(true), style.Gap(6)).
								Children(func() {
									for _, unit := range change.Units {
										ui.Button(fmt.Sprintf("%02X %s", unit.ID, unit.Name)).
											Key(unit.ID).
											Disabled(p.state.Busy).
											OnClick(binding.Action(func() {
												p.OpenUnit(unit.ID)
											}))
									}
								})
						})
				}
			})
		}
		ui.PrimaryButton(locales.SupportApply()).
			Style(style.AlignSelf(style.Start)).
			Disabled(p.state.Busy || entry.invalid() || !plan.Current(p.state.Session.Supports)).
			OnClick(binding.Action(func() {
				if p.state.Busy || p.bonuses != entry ||
					entry.plan != plan ||
					!plan.Current(p.state.Session.Supports) {
					return
				}
				entry.err = p.state.ApplyDraft(func() error {
					return p.state.Session.Supports.ApplyBonuses(
						plan,
					)
				})
				if entry.err == nil {
					reload()

					p.state.Session.Refresh()
				}
			}))
	})
}
