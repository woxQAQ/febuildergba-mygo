package supports

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/support"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type bonusInput struct {
	text    string
	invalid bool
	focus   ui.Handle
}

type bonusState struct {
	draft        *support.BonusDraft
	plan         *support.BonusPlan
	err          error
	inputs       map[string]*bonusInput
	review       components.DraftReview
	retry        ui.Handle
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

func (p *Page) focusBonusEditor(c *ui.Context, entry *bonusState) {
	if field := entry.inputs[entry.focusKey]; field != nil &&
		c.Resolve(field.focus).Valid() {
		field.focus.Focus(c)
		return
	}
	if entry.draft != nil {
		if rows := entry.draft.Rows(); len(rows) > 0 {
			key := fmt.Sprintf("%d/%d", rows[0].Index, support.AttackBonus)
			if field := entry.inputs[key]; field != nil &&
				c.Resolve(field.focus).Valid() {
				field.focus.Focus(c)
				return
			}
		}
	}
	if c.Resolve(entry.retry).Valid() {
		entry.retry.Focus(c)
		return
	}
	p.sections.Focus(c)
}

func (p *Page) bonusView(c *ui.Context) {
	entry := p.bonusDraft()
	reload := func() {
		if p.state.Busy || p.bonuses != entry {
			return
		}
		p.bonuses = nil
		fresh := p.bonusDraft()
		fresh.focusKey, fresh.restoreFocus = entry.focusKey, true
	}
	available := components.ContentWidth(c, p.state, 0, 32)
	ui.Scroll(c.Key(entry)).Fill().Padding(16).Children(func() {
		components.FormMeasure(c, available, 780).Gap(12).Children(func() {
			if entry.draft == nil {
				components.InlineError(c, entry.err)
				ui.Button(c, locales.QuoteReload()).
					Bind(&entry.retry).
					AlignSelf(ui.Start).
					Disabled(p.state.Busy).
					OnClick(reload)
				return
			}
			stale := !entry.draft.Current(p.state.Session.Supports)
			if stale && entry.plan == nil {
				components.StaleBanner(
					c.Key("stale"),
					locales.SupportStale(),
				)
			}
			components.PageHeader(c.Key("bonus-header"), components.PageHeaderOptions{
				Title: locales.SupportBonuses(),
				Help:  locales.SupportBonusScope(),
			})
			if entry.draft.Modified() || entry.invalid() || stale {
				entry.review.Render(c, p.state, components.DraftReviewActions{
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
							p.focusBonusEditor(c, entry)
						}
					},
					Reload: reload,
				})
				if entry.invalid() {
					ui.Text(c, locales.SupportBonusRange()).
						FontSize(components.FontCaption).
						TextColor(c.Theme().Danger)
				}
			}
			components.InlineError(c, entry.err)
			if entry.plan != nil {
				p.bonusPreview(c, entry, reload)
			}
			rows := entry.draft.Rows()
			if len(rows) == 0 {
				components.EmptyPane(c, locales.SupportBonusEmpty())
				return
			}
			components.FluidMatrix(
				c.Key("bonus-table"),
				max(float32(300), available),
				640,
				740,
				[]ui.Track{
					ui.Fixed(144),
					ui.Fr(1),
					ui.Fr(1),
					ui.Fr(1),
					ui.Fr(1),
					ui.Fr(1),
					ui.Fr(1),
				},
				func() {
					ui.Text(c, locales.Affinity()).Bold()
					for _, label := range bonusLabels() {
						ui.Text(c, label).
							FontSize(components.FontCaption).
							TextAlign(ui.End).
							PaddingX(6)
					}
					for _, row := range rows {
						caption := affinityCaption(row.Affinity)
						label := ui.Text(c, caption).
							SingleLine()
						if !row.Effective {
							label.TextColor(c.Theme().TextMuted).
								Tooltip(locales.SupportBonusShadowed())
						}
						for kind, value := range row.Values {
							p.bonusField(
								c,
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
	})
	if entry.restoreFocus {
		p.focusBonusEditor(c, entry)
		entry.restoreFocus = false
	}
}

func (p *Page) bonusField(
	c *ui.Context,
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
		ui.TextInput(c.Key(key), &field.text).
			Bind(&field.focus).
			Height(26).
			Padding(3, 6).FontFeatures("tnum").TextAlign(ui.End).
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
	if control.Focused() {
		entry.focusKey = key
	}
	if field.invalid {
		control.Error(locales.SupportBonusRange())
	}
}

func (p *Page) bonusPreview(c *ui.Context, entry *bonusState, reload func()) {
	plan := entry.plan
	components.ReviewSurface(c.Key("bonus-preview")).Children(func() {
		ui.Text(c, locales.SupportBonusApplyHelp()).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
		if plan.UsesError() != nil {
			ui.Text(c, locales.SupportBonusUsersIncomplete()+" "+components.ErrorText(plan.UsesError())).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Warning)
		}
		for _, change := range plan.Changes() {
			ui.Column(c.Key(change.Index)).Gap(4).Children(func() {
				ui.Text(c, affinityCaption(change.Affinity)).
					Bold()
				ui.Row(c).Wrap().Gap(12).Children(func() {
					for kind, value := range change.After {
						if value != change.Before[kind] {
							ui.Textf(c, "%s: %d → %d", bonusLabels()[kind], change.Before[kind], value).
								FontSize(components.FontCaption)
						}
					}
				})
				if !change.Effective {
					ui.Text(c, locales.SupportBonusShadowed()).
						FontSize(components.FontCaption)
				}
				if len(change.Units) > 0 {
					ui.Scroll(c).MaxHeight(100).Children(func() {
						ui.Row(c).Wrap().Gap(6).Children(func() {
							for _, unit := range change.Units {
								ui.Button(c.Key(unit.ID), fmt.Sprintf("%02X %s", unit.ID, unit.Name)).
									Disabled(p.state.Busy || p.openSupport == nil).
									OnClick(func() {
										p.openSupport(unit.ID)
									})
							}
						})
					})
				}
			})
		}
		ui.PrimaryButton(c, locales.SupportApply()).AlignSelf(ui.Start).
			Disabled(p.state.Busy || entry.invalid() || !plan.Current(p.state.Session.Supports)).
			OnClick(func() {
				if p.state.Busy || p.bonuses != entry ||
					entry.plan != plan ||
					!plan.Current(p.state.Session.Supports) {
					return
				}
				entry.err = p.state.Edit(func() error {
					return p.state.Session.Supports.ApplyBonuses(
						plan,
					)
				})
				if entry.err == nil {
					reload()
					p.state.HistoryEpoch++
					p.state.Session.Refresh()
				}
			})
	})
}
