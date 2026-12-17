package chapters

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/deployment"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type entryDraft struct {
	data         *deployment.Draft
	preview      *deployment.Plan
	selected     int
	lastSelected int
	list         binding.Cursor
	inputs       map[inputKey]*numberDraft
	pathMode     int
	paths        map[int]*pathState
}

type chapterSelection struct {
	choice  string
	pointer int
}

func (v *Page) OpenDeployment(state *editor.State, chapter, site int) {
	table := state.Session.Records.Table(records.Chapters)
	if table == nil || table.Err != nil {
		state.SetErr(edit.ErrLayout)
		return
	}
	for _, row := range table.Rows {
		if row.ID == chapter {
			v.load(state, row)
			v.selectMode(deploymentMode)
			v.selections[chapter] = &chapterSelection{
				pointer: site,
			}
			return
		}
	}
	state.SetErr(edit.ErrField)
}

func (v *Page) draft(
	state *editor.State,
	group deployment.Group,
) *entryDraft {
	entry := v.entries[group.Pointer]
	if entry != nil && !entry.data.Modified() && !entry.invalid() &&
		!entry.pendingPathInput() &&
		!entry.data.Current(state.Session.Deployments) {
		delete(v.entries, group.Pointer)
		entry = nil
	}
	if entry == nil {
		data, err := state.Session.Deployments.NewDraft(
			v.chapter,
			group.Pointer,
		)
		if err != nil {
			state.SetErr(err)
			return nil
		}
		entry = &entryDraft{
			data:         data,
			lastSelected: -1,
		}
		v.entries[group.Pointer] = entry
	}
	return entry
}

func (v *Page) caption(group deployment.Group) string {
	count, suffix := len(group.Units), ""
	if entry := v.entries[group.Pointer]; entry != nil {
		count = entry.data.Count()
		if entry.data.Modified() {
			suffix = " *"
		}
	}
	return fmt.Sprintf(
		"%s · %d · 0x%08X%s",
		locales.Label(group.Label),
		count,
		group.Pointer,
		suffix,
	)
}

func (v *Page) group(
	state *editor.State,
) (deployment.Group, bool) {
	if v.err != nil {
		ui.Text(components.ErrorText(v.err)).
			Tooltip(v.err.Error()).
			Style(style.TextColor(style.Palette.Danger))
		return deployment.Group{}, false
	}
	if len(v.resource.Groups) == 0 {
		return deployment.Group{}, false
	}
	selection := v.selections[v.chapter]
	if selection == nil {
		selection = &chapterSelection{
			pointer: v.resource.Groups[0].Pointer,
		}
		for _, group := range v.resource.Groups {
			if group.Err == nil && len(group.Units) > 0 {
				selection.pointer = group.Pointer
				break
			}
		}
		v.selections[v.chapter] = selection
	}
	options := make([]string, len(v.resource.Groups))
	selected := 0
	for i, group := range v.resource.Groups {
		options[i] = v.caption(group)
		if group.Pointer == selection.pointer {
			selected = i
		}
	}
	if !slices.Contains(options, selection.choice) {
		selection.choice = options[selected]
	}
	ui.Row().Key("deployment-source").
		Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
		Children(func() {
			ui.Text(locales.DeployEntry()).
				Style(style.FontWeight(style.Bold)).
				Tooltip(locales.DeployScope())
			binding.Choice(&selection.choice, options).Key("deployment-entry").
				Label(locales.Deployments()+" / "+locales.DeployEntry()).
				Style(style.Width(520), style.MaxWidth(style.Percent(100))).
				Disabled(state.Busy).
				OnChange(func() {
					if index := slices.Index(
						options,
						selection.choice,
					); index >= 0 {
						selection.pointer = v.resource.Groups[index].Pointer
					}
				})
		})
	for _, group := range v.resource.Groups {
		if group.Pointer == selection.pointer {
			return group, true
		}
	}
	selection.pointer = v.resource.Groups[selected].Pointer
	return v.resource.Groups[selected], true
}

func (e *entryDraft) invalid() bool {
	for _, path := range e.paths {
		if path.cells.Invalid() {
			return true
		}
	}
	for _, input := range e.inputs {
		if input.invalid {
			return true
		}
	}
	return false
}

func (v *Page) actions(
	state *editor.State,
	group deployment.Group,
	entry *entryDraft,
) {
	stale := !entry.data.Current(state.Session.Deployments)
	disabled := state.Busy || stale
	if stale {
		ui.Text(locales.DeployStale()).
			Style(style.TextColor(style.Palette.Danger))
	}
	if entry.data.Modified() || stale || entry.invalid() {
		ui.Row().
			Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
			Children(func() {
				ui.Button(locales.DeployPreview()).
					Disabled(disabled || entry.invalid() || !entry.data.Modified()).
					OnClick(binding.Action(func() {
						preview, err := state.Session.Deployments.Plan(
							entry.data,
						)
						entry.preview = preview
						state.SetErr(err)
					}))
				ui.Button(locales.DeployReload()).
					Disabled(state.Busy).
					OnClick(binding.Action(func() {
						delete(v.entries, group.Pointer)
					}))
				if entry.data.Modified() {
					ui.Text(locales.DeployDraft()).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
				}
			})
	}
}

func (v *Page) preview(
	state *editor.State,
	group deployment.Group,
	entry *entryDraft,
) {
	if entry.preview == nil {
		return
	}
	preview := entry.preview
	components.ReviewSurface().Children(func() {
		ui.Text(locales.DeployPreview()).Style(style.FontWeight(style.Bold))
		ui.Textf("%s: %d → %d · 0x%08X · %d B", locales.Deployments(), preview.Before(), preview.After(), preview.Destination(), preview.Length()).
			Style(style.FontFeatures("tnum")).
			Selectable()
		ui.Text(locales.DeployPreviewScope()).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		ui.Text(locales.DeployUses()).Style(style.FontWeight(style.Bold))
		ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
			for _, use := range preview.Uses() {
				ui.Button(fmt.Sprintf("%02X %s", use.Chapter, nameOf(state.Session, records.Chapters, use.Chapter))).
					Disabled(state.Busy).
					OnClick(binding.Action(func() {
						v.nav.Jump(records.Chapters, use.Chapter)
					}))
			}
		})
		ui.Row().
			Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
			Children(func() {
				ui.PrimaryButton(locales.DeployApply()).
					Disabled(state.Busy || !entry.data.Current(state.Session.Deployments) || entry.invalid()).
					OnClick(binding.Action(func() {
						if state.SetErr(state.ApplyDraft(func() error {
							return state.Session.Deployments.Apply(
								preview,
							)
						})); state.Err == nil {
							delete(v.entries, group.Pointer)
						}
					}))
				ui.Button(locales.Cancel()).
					Disabled(state.Busy).
					OnClick(binding.Action(func() {
						entry.preview = nil
					}))
			})
	})
}
