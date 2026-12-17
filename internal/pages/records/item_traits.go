package records

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (a *form) itemTraits(row records.Row, available float32) {
	flags, err := a.state.Session.Records.Value(records.Items, row.ID, "flags")
	if err != nil {
		ui.Text(components.ErrorText(err)).
			Style(style.TextColor(style.Palette.Danger))
		return
	}
	traits := a.state.Session.Records.RecordTraits(records.Items)
	var known int64
	for _, trait := range traits {
		if trait.Known {
			known |= int64(1) << trait.Bit
		}
	}
	columns := 3
	if available < 360 {
		columns = 2
	}
	if available < 240 {
		columns = 1
	}
	ui.Column().Key("item-traits").Style(style.Gap(12)).Children(func() {
		ui.Text(locales.RecordTraits()).
			Style(style.FontWeight(style.Bold)).
			Tooltip(locales.ItemTraitsHelp())
		ui.Box().
			Style(style.Columns(style.Repeat(columns, style.Fr(1))), style.GapX(14), style.GapY(12)).
			Children(func() {
				for _, group := range []string{
					records.ItemTraitUsage,
					records.ItemTraitCombat,
					records.ItemTraitRestrictions,
				} {
					ui.Column().
						Key(group).
						Style(style.MinWidth(0), style.Gap(1)).
						Children(func() {
							ui.Row().
								Style(style.Gap(8), style.Align(style.Center), style.Padding(0, 0, 4, 0), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).
								Children(func() {
									ui.Text(locales.Label(group)).
										Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted), style.Grow(1))
								})
							for _, trait := range traits {
								if !trait.Known || trait.Group != group {
									continue
								}
								on := flags&(int64(1)<<trait.Bit) != 0
								label := locales.Label(trait.Label)
								binding.Checkbox(&on, label).Key(trait.Bit).
									Style(style.Height(23)).
									Label(locales.RecordTraits() + " / " + label).
									Tooltip(locales.Label(trait.Help)).
									Disabled(a.state.Busy).
									OnChange(func() {
										a.state.SetErr(
											a.state.Edit(func() error {
												return a.state.Session.Records.SetRecordTrait(
													records.Items,
													row.ID,
													trait.Bit,
													on,
												)
											}),
										)
									})
							}
						})
				}
			})
		if unknown := flags &^ known; unknown != 0 {
			ui.Text(locales.ItemUnknownTraits(fmt.Sprintf("0x%08X", unknown))).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		}
	})
}
