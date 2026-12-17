package texteditor

import (
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (p *Page) SetFileActions(
	importFile func(*text.File, func(*text.Import, string, error)),
	exportFile func(*text.File, []uint16),
) {
	p.importFile, p.exportFile = importFile, exportFile
}

func (p *Page) Deactivate() {
	p.fileEpoch++
}

func (p *Page) chooseFile() {
	if p.state.Busy || p.importFile == nil {
		return
	}
	p.fileEpoch++
	session, epoch := p.state.Session, p.fileEpoch
	source, err := session.Texts.File()
	if err != nil {
		p.fileErr = err
		p.state.Report("editor.operation", err)
		return
	}
	p.importFile(source, func(draft *text.Import, name string, err error) {
		if p.state.Session != session || p.fileEpoch != epoch ||
			!source.Current(session.Texts) {
			return
		}
		if err != nil {
			p.fileErr = err
			return
		}
		if draft == nil {
			return
		}
		p.fileDraft, p.fileName, p.fileRows = draft, name, draft.Entries()
		p.fileComparison = nil
		p.fileSelection, p.fileList = 0, binding.Cursor{}
		p.filePlan, p.fileErr = session.Texts.PlanImport(draft)
		if p.filePlan != nil {
			p.fileRows = p.filePlan.Entries()
		}
		if errors.Is(p.fileErr, edit.ErrValue) {
			p.fileErr = nil
		}
		p.state.Report("editor.operation", p.fileErr)
		p.reviewFocus.Focus()
	})
}

func (p *Page) fileActions() {
	var ids []uint16
	pending := false
	for _, entry := range p.rows {
		if entry.Err != nil {
			continue
		}
		ids = append(ids, entry.ID)
		if draft := p.drafts[entry.ID]; draft != nil &&
			draft.text != draft.original {
			pending = true
		}
	}
	ui.Column().
		Key("text-files").
		Style(style.Gap(6), style.NoShrink(true)).
		Children(func() {
			ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
				ui.Button(locales.TextFileExport()).Key("export").
					Disabled(p.state.Busy || p.exportFile == nil || len(ids) == 0).
					OnClick(binding.Action(func() {
						source, err := p.state.Session.Texts.File()
						p.fileErr = err
						p.state.Report("editor.operation", err)
						if err == nil {
							p.exportFile(source, ids)
						}
					}))
				ui.Button(locales.TextFileImport()).Key("import").
					Ref(&p.filesFocus).
					Disabled(p.state.Busy || p.importFile == nil).
					OnClick(binding.Action(p.chooseFile))
			})
			if skipped := len(p.rows) - len(ids); skipped > 0 {
				ui.Text(locales.TextFileSkipped(skipped)).
					Style(style.FontSize(components.FontCaption))
			}
			if pending {
				ui.Text(locales.TextFileExportDrafts()).
					Style(style.FontSize(components.FontCaption))
			}
			if p.fileErr != nil {
				ui.Text(components.ErrorText(p.fileErr)).
					Style(style.TextColor(style.Palette.Danger)).
					Tooltip(p.fileErr.Error())
			}
		})
}

func (p *Page) closeFileReview() {
	p.fileDraft, p.filePlan, p.fileRows, p.fileErr = nil, nil, nil, nil
	p.fileComparison = nil
	p.fileName = ""
	p.fileEpoch++
	p.filesFocus.Focus()
}

func fileRowStatus(row text.FileEntry) string {
	if row.Err != nil {
		return locales.TextFileErrors()
	}
	if row.Changed {
		return locales.TextFileChanged()
	}
	return locales.TextFileUnchanged()
}

// comparison is the read-only comparison state of the selected import entry:
// it keeps identity by import source, entry and Before/After strings, and
// preserves the DiffView scroll position and text selection across builds.
// The buffers are display copies of Before/After, never a source of truth
// for the import, the document or history.
type comparison struct {
	source *text.Import
	id     uint16
	before string
	after  string
	diff   *editor.DiffState
}

// comparisonSplitWidth is the available logical width in DIP at which the
// comparison lays the two texts side by side instead of unified. The
// fileReview scroll view pads its content by 12 on each side.
const comparisonSplitWidth = 760

// comparisonFor returns the comparison state of the selected entry,
// rebuilding the buffers and DiffState only when the import, entry or the
// actual strings change. Both sides stay read-only, without hunk actions,
// and the full texts are never collapsed.
func (p *Page) comparisonFor(row text.FileEntry) *editor.DiffState {
	cmp := p.fileComparison
	if cmp == nil || cmp.source != p.fileDraft || cmp.id != row.ID ||
		cmp.before != row.Before || cmp.after != row.After {
		cmp = &comparison{
			source: p.fileDraft,
			id:     row.ID,
			before: row.Before,
			after:  row.After,
			diff: &editor.DiffState{
				Old:             editor.NewBuffer(row.Before),
				New:             editor.NewBuffer(row.After),
				Editable:        false,
				HunkActions:     false,
				Wrap:            true,
				ExpandUnchanged: true,
			},
		}
		p.fileComparison = cmp
	}
	return cmp.diff
}

// comparisonView presents the full Before/After of the selected entry as a
// DiffView: side by side on wide windows and unified on narrow ones, in a
// bounded height that scrolls internally so the full texts stay reachable.
// Theme and font size follow the window defaults.
func (p *Page) comparisonView(row text.FileEntry) {
	diff := p.comparisonFor(row)
	width := components.WorkspaceWidth(p.state)
	if width-24 >= comparisonSplitWidth {
		diff.Layout = editor.DiffSplit
		ui.Row().Key("sides").Style(style.Gap(12)).Children(func() {
			ui.Text(locales.Before()).
				Key("before").
				Style(style.FontWeight(style.Bold), style.Grow(1))
			ui.Text(locales.After()).
				Key("after").
				Style(style.FontWeight(style.Bold), style.Grow(1))
		})
	} else {
		diff.Layout = editor.DiffUnified
		ui.Text(locales.Before() + " → " + locales.After()).Key("sides").
			Style(style.FontWeight(style.Bold))
	}
	editor.DiffView(diff).
		Style(style.Width(style.Fill)).
		Style(style.Height(240))
}

func (p *Page) fileReview() {
	changed, invalid := 0, 0
	for _, row := range p.fileRows {
		if row.Err != nil {
			invalid++
		} else if row.Changed {
			changed++
		}
	}
	current := p.fileDraft.Current(p.state.Session.Texts)
	ui.Column().Key("file-review").
		Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), style.Padding(16), style.Gap(10)).
		Children(func() {
			components.PageHeader(components.PageHeaderOptions{
				Title: p.fileName,
				Actions: func() {
					ui.PrimaryButton(locales.TextFileApply()).
						Disabled(p.state.Busy || p.fileErr != nil || !p.filePlan.Current(p.state.Session.Texts)).
						OnClick(binding.Action(func() {
							p.fileErr = p.state.ApplyDraft(
								func() error {
									return p.state.Session.Texts.ApplyImport(
										p.filePlan,
									)
								},
							)
							if p.fileErr != nil {
								return
							}
							for _, row := range p.fileRows {
								if row.Changed {
									delete(p.drafts, row.ID)
								}
							}

							p.closeFileReview()
							p.refresh()
						}))
					ui.Button(locales.TextFileChoose()).Key("choose").
						Ref(&p.reviewFocus).
						Disabled(p.state.Busy || p.importFile == nil).
						OnClick(binding.Action(p.chooseFile))
					ui.Button(locales.TextFileReturn()).
						Disabled(p.state.Busy).
						OnClick(binding.Action(func() {
							p.closeFileReview()
						}))
				},
			})
			components.InlineError(p.fileErr)
			if !current {
				components.StaleBanner(locales.DeployStale())
			}
			for _, row := range p.fileRows {
				if draft := p.drafts[row.ID]; row.Changed && row.Err == nil &&
					draft != nil &&
					draft.text != draft.original {
					components.NoticeBanner(
						style.Palette.Warning,
						locales.TextFileReplaceDrafts(),
					)
					break
				}
			}
			ui.Row().Key("summary").
				Style(style.Wrap(true), style.Gap(12), style.Align(style.Center)).
				Children(func() {
					ui.Textf(
						"%s: %d · %s: %d · %s: %d",
						locales.TextFileChanged(),
						changed,
						locales.TextFileUnchanged(),
						len(p.fileRows)-changed-invalid,
						locales.TextFileErrors(),
						invalid,
					).Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"))
					if p.filePlan != nil {
						ui.Textf("+%d B", p.filePlan.AddedBytes()).
							Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
					}
				})
			p.fileList.Selected = &p.fileSelection
			p.fileList.Key = func(index int) any {
				return p.fileRows[index].ID
			}
			if p.fileSplit == 0 {
				p.fileSplit = 45
			}
			ui.SplitVerticalPercent(binding.Position(&p.fileSplit), func() {
				binding.Table(&p.fileList, []ui.TableColumn{
					{
						ID:    "id",
						Title: "ID",
						Width: 70,
						Fixed: true,
					},
					{
						ID:    "line",
						Title: locales.TextFileLine(),
						Width: 90,
						Fixed: true,
					},
					{
						ID:    "status",
						Title: locales.TextFileStatus(),
						Width: 100,
						Fixed: true,
					},
					{
						ID:    "text",
						Title: locales.TextContent(),
					},
				}, len(p.fileRows), func(index, column int) {
					row := p.fileRows[index]
					switch column {
					case 0:
						ui.Textf("%04X", row.ID).
							Style(style.FontFeatures("tnum"))
					case 1:
						ui.Textf("%d", row.Line).
							Style(style.FontFeatures("tnum"))
					case 2:
						ui.Text(fileRowStatus(row))
					default:
						if row.Err != nil {
							ui.Text(components.ErrorText(row.Err)).
								Style(style.SingleLine(true), style.TextColor(style.Palette.Danger))
						} else {
							ui.Text(strings.ReplaceAll(row.After, "\n", " ")).
								Style(style.SingleLine(true))
						}
					}
				}).Key("entries").
					Style(style.Width(style.Fill), style.Height(style.Fill)).
					Disabled(p.state.Busy)
			}, func() {
				binding.ScrollView("details").
					Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(8, 0, 0, 0), style.Gap(8)).
					Children(func() {
						if p.fileSelection < 0 ||
							p.fileSelection >= len(p.fileRows) {
							return
						}
						row := p.fileRows[p.fileSelection]
						components.InlineError(row.Err)
						ui.Column().
							Key(row.ID).
							Style(style.Gap(8)).
							Children(func() {
								p.comparisonView(row)
								if p.filePlan != nil && row.Changed {
									ui.Text(locales.TextEditSummary(fmt.Sprintf("0x%04X", row.ID), len(row.Uses))).
										Style(style.FontSize(components.FontCaption))
									components.TextUses(
										p.state,
										row.Uses,
										!row.UsesIncomplete,
										p.openUse,
									)
								}
							})
					})
			}).Key("file-review-split").
				Style(style.Grow(1), style.MinHeight(0))
		})
}
