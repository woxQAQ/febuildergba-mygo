package records

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (entry *profileState) choice(
	id string,
	value int64,
	label string,
) *choiceDraft {
	draft := entry.choices[id]
	if draft == nil {
		draft = &choiceDraft{}
		entry.choices[id] = draft
	}
	if !draft.initialized || draft.value != value || draft.text == draft.label {
		draft.text, draft.label, draft.value, draft.initialized = label, label, value, true
	}
	return draft
}

func (a *form) profileClass(
	kind records.Kind,
	row records.Row,
	entry *profileState,
	id string,
) ui.Element {
	table := a.state.Session.Records.Table(kind)
	field, exists := profileField(table, id)
	if !exists {
		return ui.Element{}
	}
	value, err := a.state.Session.Records.Value(kind, row.ID, id)
	if err != nil {
		return ui.Element{}
	}
	var labels []string
	var ids []int
	target := -1
	caption := fmt.Sprintf("%02X · %s", value, locales.RecordUnknownReference())
	if classes := a.state.Session.Records.Table(
		records.Classes,
	); classes != nil &&
		classes.Err == nil {
		for _, class := range classes.Rows {
			label := fmt.Sprintf("%02X · %s", class.ID, class.Name)
			labels = append(labels, label)
			ids = append(ids, class.ID)
			if int64(class.ID) == value {
				caption = label
				target = class.ID
			}
		}
	}
	if target < 0 {
		labels = append(labels, caption)
		ids = append(ids, int(value))
	}
	draft := entry.choice(id, value, caption)
	return ui.Column().Key(id).Style(style.Gap(4)).Children(func() {
		help := locales.RecordDefaultClassHelp()
		if kind == records.Classes {
			help = locales.RecordRelatedClassHelp()
		}
		ui.Text(locales.Label(id)).
			Style(style.FontSize(components.FontCaption)).
			Tooltip(help)
		ui.Row().
			Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(0), style.Align(style.Center)).
			Children(func() {
				if target >= 0 {
					icon := a.thumbnails.Standing(
						thumbnailSources(a.state),
						target,
					)
					if icon.Available() {
						ui.Row().Key("class-icon").
							Style(style.Padding(0, 6, 0, 0), style.NoShrink(true)).
							Children(func() {
								icon.Inline(22, caption)
							})
					}
				}
				components.TextDraft(
					a.state,
					binding.Combobox(&draft.text, labels).
						Style(style.Grow(1), style.MinWidth(0), style.Height(26)).
						Label(a.fieldLabel(kind, field)).
						Tooltip(help).
						Disabled(a.state.Busy).
						OnChange(func() {
							if index := slices.Index(
								labels,
								draft.text,
							); index >= 0 {
								a.state.SetErr(a.state.Edit(func() error {
									return a.state.Session.Records.Set(
										kind,
										[]int{row.ID},
										id,
										int64(ids[index]),
									)
								}))
							}
						}),
				)
				components.ReferenceLink(locales.OpenReference(caption),
					a.state.Busy || target < 0 || a.jump == nil,
					func() {
						a.jump(records.Classes, target)
					},
				)
			})
	})
}

func (a *form) profileEnum(
	kind records.Kind,
	row records.Row,
	id string,
	keys []string,
) ui.Element {
	table := a.state.Session.Records.Table(kind)
	entry := a.profileFor(kind, row.ID)
	field, exists := profileField(table, id)
	if !exists {
		return ui.Element{}
	}
	value, err := a.state.Session.Records.Value(kind, row.ID, id)
	if err != nil {
		return ui.Element{}
	}
	labels := make([]string, len(keys))
	for index, key := range keys {
		labels[index] = locales.Label(key)
	}
	caption := fmt.Sprintf("%d · %s", value, locales.RecordUnknownReference())
	if value >= 0 && value < int64(len(labels)) {
		caption = labels[value]
	} else {
		labels = append(labels, caption)
	}
	draft := entry.choice(id, value, caption)
	return ui.Column().Key(id).Style(style.Gap(4)).Children(func() {
		ui.Text(locales.Label(id)).Style(style.FontSize(components.FontCaption))
		ui.Row().
			Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).
			Children(func() {
				if id == "affinity" {
					a.thumbnails.Affinity(thumbnailSources(a.state), int(value)).
						Inline(16, caption)
				}
				binding.Choice(&draft.text, labels).
					Style(style.Grow(1), style.MinWidth(0), style.Height(26)).
					Label(a.fieldLabel(kind, field)).
					Disabled(a.state.Busy).
					OnChange(func() {
						if index := slices.Index(
							labels,
							draft.text,
						); index >= 0 &&
							index < len(keys) {
							a.state.SetErr(a.state.Edit(func() error {
								return a.state.Session.Records.Set(
									kind,
									[]int{row.ID},
									id,
									int64(index),
								)
							}))
						}
					})
			})
	})
}

func (a *form) profileWeapons(
	kind records.Kind,
	row records.Row,
	table *records.Table,
	available float32,
) {
	weapons, err := a.state.Session.Records.WeaponSkills(kind, row.ID)
	if err != nil {
		components.InlineError(err)
		return
	}
	tracks := []style.Track{style.Fixed(92)}
	for range weapons {
		tracks = append(tracks, style.Fr(1))
	}
	components.FluidMatrix(
		available,
		620,
		0,
		tracks,
		func() {
			ui.Text("")
			for _, weapon := range weapons {
				a.profileRank(kind, row, weapon)
			}
			label := locales.Label(records.GroupWeapon)
			if kind == records.Classes {
				label = locales.RecordClassRanks()
			}
			ui.Text(label)
			for _, weapon := range weapons {
				field, _ := profileField(table, weapon.Field)
				a.numberField(kind, row, field, weapon.Value)
			}
		},
	)
}

func (a *form) profileRank(
	kind records.Kind,
	row records.Row,
	weapon records.WeaponSkill,
) {
	rank := rankCaption(weapon.EffectiveRank)
	if weapon.Inherited && weapon.ReferenceError != nil {
		rank = "?"
	}
	help := locales.Label(weapon.Weapon) + "\n" + locales.RecordWeaponsHelp()
	if weapon.Inherited {
		help += "\n" + locales.RecordInherit() + " " + rank
	}
	if weapon.ReferenceError != nil {
		help += "\n" + components.ErrorText(weapon.ReferenceError)
	}
	control := ui.ButtonBase().Key("rank/"+weapon.Field).
		Style(style.Height(24), style.Padding(2, 4), style.Radius(2), style.Cursor(style.CursorPointer)).
		Label(locales.RecordWeaponRank() + " / " + locales.Label(weapon.Weapon)).
		Value(rank).
		Tooltip(help).
		Disabled(a.state.Busy)
	control.Style(style.Hover(style.Background(style.Palette.SurfaceHover)))
	control.Children(func() {
		ui.Row().
			Style(style.Gap(4), style.Align(style.Center)).
			Children(func() {
				icon := a.thumbnails.Weapon(
					thumbnailSources(a.state),
					slices.Index(records.WeaponNames, weapon.Weapon),
				)
				if icon.Available() {
					icon.View(16, locales.Label(weapon.Weapon))
				} else {
					ui.Text(locales.Label(weapon.Weapon)).
						Style(style.FontSize(components.FontCaption))
				}
				ui.Textf("%s ▾", rank).
					Style(style.FontSize(components.FontCaption), style.TextAlign(style.End), style.Grow(1))
			})
	})
	control.PopoverMenuButton(func(menu *ui.Menu) {
		for _, option := range []string{"none", "E", "D", "C", "B", "A", "S"} {
			label := rankCaption(option)
			if option == "none" && kind == records.Units {
				inherited := rankCaption(weapon.ClassRank)
				if weapon.ReferenceError != nil {
					inherited = "?"
				}
				label = locales.RecordInherit() + " " + inherited
			}
			menu.Item(label).
				Radio(option == weapon.Rank).
				OnClick(binding.Action(func() {
					a.state.SetErr(a.state.Edit(func() error {
						return a.state.Session.Records.SetWeaponRank(
							kind, row.ID, weapon.Field, option,
						)
					}))
				}))
		}
	})
}

func rankCaption(rank string) string {
	if rank == "none" {
		return "—"
	}
	return rank
}

func (a *form) profileTraits(
	kind records.Kind,
	row records.Row,
) {
	flags, err := a.state.Session.Records.Value(kind, row.ID, "flags")
	if err != nil {
		return
	}
	traits := a.state.Session.Records.RecordTraits(kind)
	width := components.WorkspaceWidth(a.state)
	columns := 4
	if width-a.sidebar < 800 {
		columns = 2
	}
	ui.Column().Key("profile-traits").Style(style.Gap(6)).Children(func() {
		ui.Text(locales.RecordTraits()).
			Style(style.FontWeight(style.Bold)).
			Tooltip(locales.RecordTraitsHelp())
		ui.Box().
			Style(style.Columns(style.Repeat(columns, style.Fr(1))), style.GapX(16), style.GapY(12)).
			Children(func() {
				for bank := range 4 {
					bankTraits := traits[bank*8 : (bank+1)*8]
					groupTitle := fmt.Sprintf(
						"%s %d (0x%02X)",
						locales.RecordTraits(),
						bank+1,
						(flags>>(bank*8))&0xFF,
					)
					knownMask := int64(0)
					allKnownOn := true
					hasKnown := false
					for _, trait := range bankTraits {
						if !trait.Known {
							continue
						}
						hasKnown = true
						bit := int64(1) << trait.Bit
						knownMask |= bit
						if flags&bit == 0 {
							allKnownOn = false
						}
					}
					ui.Column().Key(bank).Style(style.Gap(2)).Children(func() {
						ui.CheckboxGroup(groupTitle, func() {
							for _, trait := range bankTraits {
								if !trait.Known {
									continue
								}
								on := flags&(int64(1)<<trait.Bit) != 0
								label := locales.Label(trait.Label)
								binding.Checkbox(&on, label).Key(trait.Bit).
									Style(style.Height(23), style.FontSize(components.FontCaption)).
									Label(locales.RecordTraits() + " / " + label).
									Tooltip(locales.Label(trait.Help)).
									Disabled(a.state.Busy).
									OnChange(func() {
										a.state.SetErr(
											a.state.Edit(
												func() error {
													return a.state.Session.Records.SetRecordTrait(
														kind,
														row.ID,
														trait.Bit,
														on,
													)
												},
											),
										)
									})
							}
						}).
							Style(style.FontSize(components.FontCaption)).
							Disabled(a.state.Busy || !hasKnown).
							OnChange(func() {
								nextFlags := flags &^ knownMask
								if !allKnownOn {
									nextFlags |= knownMask
								}
								if nextFlags == flags {
									return
								}
								a.state.SetErr(
									a.state.Edit(func() error {
										return a.state.Session.Records.Set(
											kind,
											[]int{row.ID},
											"flags",
											nextFlags,
										)
									}),
								)
								binding.Changed()
							})
						for _, trait := range bankTraits {
							if trait.Known {
								continue
							}
							on := flags&(int64(1)<<trait.Bit) != 0
							label := fmt.Sprintf(
								"%s %d",
								locales.RecordUnknownBit(),
								trait.Bit,
							)
							binding.Checkbox(&on, label).Key(trait.Bit).
								Style(style.Height(23), style.FontSize(components.FontCaption), style.Padding(0, 0, 0, 20)).
								Label(locales.RecordTraits() + " / " + label).
								Disabled(true)
						}
					})
				}
			})
	})
}
