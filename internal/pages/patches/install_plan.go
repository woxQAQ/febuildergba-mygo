package patches

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// installPlan renders one frozen preview and applies it as one document edit.
func (p *Page) installPlan(
	c *ui.Context,
	plan *patch.InstallPlan,
	scope string,
	apply, cancel func(),
) {
	current := plan.Current(p.state.Session.PatchInstall)
	components.ReviewSurface(c.Key("moves")).Children(func() {
		if !current {
			components.NoticeBanner(
				c.Key("stale"),
				c.Theme().Danger,
				components.ErrorText(rom.ErrStale),
			)
		}
		shown := plan.Moves()
		for _, move := range shown {
			ui.Text(c, installMoveText(move)).
				Font("monospace").
				FontSize(components.FontCaption).
				Selectable()
		}
		if total := plan.MoveCount(); total > len(shown) {
			ui.Text(c, locales.PatchesInstallMovesTruncated(
				strconv.Itoa(len(shown)),
				strconv.Itoa(total),
			)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
		}
		conflicts := plan.Conflicts()
		if len(conflicts) > 0 {
			components.NoticeBanner(
				c.Key("conflicts"),
				c.Theme().Danger,
				locales.PatchesInstallConflicts(),
			)
			for _, conflict := range conflicts {
				ui.Text(c, installConflictText(conflict)).
					Font("monospace").
					FontSize(components.FontCaption).
					Selectable()
			}
		}
		ui.Text(c, scope).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
		label := locales.PatchesApplyInstall()
		if len(conflicts) > 0 {
			label = locales.PatchesInstallAuthorize()
		}
		ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.PrimaryButton(c, label).
				Disabled(p.state.Busy || !current).
				OnClick(apply)
			if cancel != nil {
				ui.Button(c, locales.Cancel()).
					Disabled(p.state.Busy).
					OnClick(cancel)
			}
		})
	})
}

// commitInstall applies a frozen plan. The user accepted the confirmed resources
// the preview listed, so a plan with conflicts uses the authorized path.
func (p *Page) commitInstall(plan *patch.InstallPlan) error {
	editor := p.state.Session.PatchInstall
	if p.state.Busy || !plan.Current(editor) {
		return rom.ErrStale
	}
	apply := editor.ApplyInstall
	if len(plan.Conflicts()) > 0 {
		apply = editor.ApplyAuthorizedInstall
	}
	return p.state.Edit(func() error {
		return apply(plan)
	})
}

// installConflictText names one write that replaces confirmed data.
func installConflictText(conflict patch.Conflict) string {
	resource := conflict.Resource
	if resource == "" {
		resource = locales.PatchesInstallConfirmedData()
	}
	return locales.PatchesInstallConflict(
		strconv.Itoa(conflict.Operation),
		resource,
		fmt.Sprintf("0x%08X", conflict.Range.Start),
		strconv.Itoa(conflict.Range.End-conflict.Range.Start),
	)
}

// installMoveText keeps large payloads readable in the preview: short writes
// show the byte diff, longer and appended payloads show only size and target.
func installMoveText(move patch.InstallMove) string {
	switch {
	case move.Appended:
		return fmt.Sprintf(
			"0x%08X: %s %d B",
			move.Address,
			locales.PatchesInstallAppend(),
			move.Size,
		)
	case move.Size > 8:
		return fmt.Sprintf(
			"0x%08X: %s %d B",
			move.Address,
			locales.PatchesInstallOverwrite(),
			move.Size,
		)
	default:
		return fmt.Sprintf(
			"0x%08X: % X → % X",
			move.Address,
			move.Before,
			move.After,
		)
	}
}

func formatInstallValue(draft *patch.AddrDraft) string {
	if draft.Hex() {
		return fmt.Sprintf("0x%0*X", draft.Size()*2, draft.Value())
	}
	return strconv.FormatInt(draft.Value(), 10)
}
