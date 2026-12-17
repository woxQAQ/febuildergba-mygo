package components

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// DraftReview shares preview, continue-editing and discard controls. The owner
// retains the draft and immutable plan, validates its source and commits changes.
type DraftReview struct {
	preview ui.Element
	edit    ui.Element
}

type DraftReviewActions struct {
	PreviewLabel string
	PreviewHelp  string
	Reviewed     bool
	Stale        bool
	CanPreview   bool
	Preview      func() bool
	Edit         func()
	Reload       func()
}

func (view *DraftReview) Render(
	state *editor.State,
	actions DraftReviewActions,
) {
	ui.Column().Key(view).Style(style.Gap(8)).Children(func() {
		if actions.Reviewed && actions.Stale {
			NoticeBanner(style.Palette.Danger, locales.DraftReviewStale())
		}
		ui.Row().Key("actions").
			Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
			Children(func() {
				if actions.Reviewed {
					ui.Button(locales.DraftReviewEdit()).Key("edit").
						Ref(&view.edit).
						Disabled(state.Busy || actions.Stale || actions.Edit == nil).
						OnClick(binding.Action(func() {
							if !state.Busy && !actions.Stale &&
								actions.Edit != nil {
								actions.Edit()
							}
						}))
				} else {
					ui.Button(actions.PreviewLabel).Key("preview").
						Tooltip(actions.PreviewHelp).
						Ref(&view.preview).
						Disabled(state.Busy || actions.Stale || !actions.CanPreview || actions.Preview == nil).
						OnClick(binding.Action(func() {
							if !state.Busy && !actions.Stale &&
								actions.CanPreview &&
								actions.Preview != nil &&
								actions.Preview() {
								view.edit.Focus()
							}
						}))
				}
				ui.Button(locales.DeployReload()).Key("reload").
					Disabled(state.Busy || actions.Reload == nil).
					OnClick(binding.Action(func() {
						if !state.Busy && actions.Reload != nil {
							actions.Reload()
						}
					}))
			})
	})
}
