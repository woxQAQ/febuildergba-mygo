package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// DraftReview shares preview, continue-editing and discard controls. The owner
// retains the draft and immutable plan, validates its source and commits changes.
type DraftReview struct {
	preview ui.Handle
	edit    ui.Handle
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
	c *ui.Context,
	state *editor.State,
	actions DraftReviewActions,
) {
	t := c.Theme()
	ui.Column(c.Key(view)).Gap(8).Children(func() {
		if actions.Reviewed && actions.Stale {
			ui.Row(c.Key("stale")).
				Padding(6, 10).
				Gap(6).
				AlignItems(ui.Center).
				Background(bannerSurface(t, t.Danger)).
				Border(1, t.Danger.Alpha(0.35)).
				Radius(t.Radius).
				Children(func() {
					ui.Text(c, locales.DraftReviewStale()).
						FontSize(FontCaption).
						TextColor(t.Danger)
				})
		}
		ui.Row(c.Key("actions")).
			Wrap().
			Gap(8).
			AlignItems(ui.Center).
			Children(func() {
				if actions.Reviewed {
					ui.Button(c.Key("edit"), locales.DraftReviewEdit()).
						Bind(&view.edit).
						Disabled(state.Busy || actions.Stale || actions.Edit == nil).
						OnClick(func() {
							if !state.Busy && !actions.Stale &&
								actions.Edit != nil {
								actions.Edit()
							}
						})
				} else {
					ui.Button(c.Key("preview"), actions.PreviewLabel).
						Tooltip(actions.PreviewHelp).
						Bind(&view.preview).
						Disabled(state.Busy || actions.Stale || !actions.CanPreview || actions.Preview == nil).
						OnClick(func() {
							if !state.Busy && !actions.Stale &&
								actions.CanPreview &&
								actions.Preview != nil &&
								actions.Preview() {
								view.edit.Focus(c)
							}
						})
				}
				ui.Button(c.Key("reload"), locales.DeployReload()).
					Disabled(state.Busy || actions.Reload == nil).
					OnClick(func() {
						if !state.Busy && actions.Reload != nil {
							actions.Reload()
						}
					})
			})
	})
}
