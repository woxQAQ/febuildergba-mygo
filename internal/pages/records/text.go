package records

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

type textDraft struct {
	text     string
	original string
	textID   uint16
	epoch    uint64
	preview  *text.Plan
	err      error
}

func (draft *textDraft) modified() bool {
	return draft.text != draft.original
}

func (draft *textDraft) matches(value text.Value) bool {
	return draft.textID == value.ID && draft.original == value.Content
}

// Names retain the record reader's display semantics; descriptions retain
// the complete editable control language. Read errors never become new text.
func (a *form) textSource(key fieldKey) (text.Value, error) {
	if key.Field != "name_id" {
		return a.state.Session.Records.Text(key.Kind, key.Record, key.Field)
	}
	_, row, _, err := a.state.Session.Records.Resolve(
		key.Kind,
		key.Record,
		key.Field,
	)
	if err != nil {
		return text.Value{}, err
	}
	return text.Value{
		ID:       row.NameID,
		Content:  row.Name,
		Editable: row.NameID != 0 && row.TextError == nil,
	}, row.TextError
}

func (a *form) textDraftFor(
	key fieldKey,
	value text.Value,
	readErr error,
) *textDraft {
	if a.texts == nil {
		a.texts = make(map[fieldKey]*textDraft)
	}
	draft := a.texts[key]
	if draft == nil ||
		!draft.modified() && readErr == nil && !draft.matches(value) {
		draft = &textDraft{
			text:     value.Content,
			original: value.Content,
			textID:   value.ID,
		}
		a.texts[key] = draft
	}
	if readErr != nil || !value.Editable || !draft.matches(value) ||
		draft.epoch != a.state.HistoryEpoch ||
		draft.preview != nil &&
			draft.preview.Revision() != a.state.Session.Document.State().Revision {
		draft.preview = nil
	}
	draft.epoch = a.state.HistoryEpoch
	return draft
}

func (a *form) checkTextDraft(key fieldKey, draft *textDraft) error {
	if a.state.Busy || a.texts[key] != draft {
		return rom.ErrStale
	}
	value, err := a.textSource(key)
	if err != nil {
		return err
	}
	if !value.Editable || !draft.matches(value) {
		return rom.ErrStale
	}
	return nil
}

func (a *form) previewText(key fieldKey, draft *textDraft) {
	draft.preview = nil
	draft.err = a.checkTextDraft(key, draft)
	if draft.err == nil {
		draft.preview, draft.err = a.state.Session.Records.PlanTextEdit(
			key.Kind, key.Record, key.Field, draft.text,
		)
	}
	a.state.Report("editor.operation", draft.err)
}

func (a *form) textPreview(
	key fieldKey,
	draft *textDraft,
	label string,
	unavailable bool,
) {
	edit := draft.preview
	if edit == nil {
		return
	}
	uses := edit.Uses()
	components.ReviewSurface().Children(func() {
		ui.Text(
			locales.TextEditSummary(
				fmt.Sprintf("0x%04X", edit.TextID()),
				len(uses),
			),
		).Style(style.FontSize(components.FontCaption))
		components.TextUses(
			a.state,
			uses,
			edit.UsesComplete(),
			nil,
		)
		ui.Row().
			Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
			Children(func() {
				ui.PrimaryButton(label).
					Disabled(a.state.Busy || unavailable).
					OnClick(binding.Action(func() {
						if err := a.state.Edit(func() error {
							if err := a.checkTextDraft(key, draft); err != nil {
								return err
							}
							if draft.preview != edit {
								return rom.ErrStale
							}
							return a.state.Session.Texts.Apply(edit)
						}); err != nil {
							draft.err, draft.preview = err, nil
							return
						}
						delete(a.texts, key)
					}))
				ui.Button(locales.Cancel()).
					Disabled(a.state.Busy).
					OnClick(binding.Action(func() {
						draft.preview = nil
					}))
			})
	})
}

func (a *form) textReferenceDraft(key fieldKey) *fieldDraft {
	if a.drafts == nil {
		a.drafts = make(map[fieldKey]*fieldDraft)
	}
	if a.drafts[key] == nil {
		a.drafts[key] = &fieldDraft{}
	}
	return a.drafts[key]
}

func (a *form) textReferenceField(
	kind records.Kind,
	row records.Row,
	field records.Field,
) {
	key := fieldKey{kind, row.ID, field.ID}
	draft := a.textReferenceDraft(key)
	value, err := a.state.Session.Records.Value(kind, row.ID, field.ID)
	ui.Column().Key(field.ID).Style(style.Gap(4)).Children(func() {
		label := locales.Label(field.ID)
		help := label
		if kind == records.Chapters &&
			(field.ID == "objective_text_id" || field.ID == "objective_detail_text_id") {
			help += "\n" + locales.ChapterObjectiveHelp()
		}
		ui.Text(label).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted)).
			Tooltip(help)
		if err != nil {
			ui.Text(components.ErrorText(err)).
				Style(style.TextColor(style.Palette.Danger))
			return
		}
		if value < 0 || value > 0xFFFFFFFF {
			ui.Text(locales.GameInvalidValue()).
				Style(style.TextColor(style.Palette.Danger))
			return
		}
		components.TextReference(
			a.state,
			&draft.reference,
			uint32(value),
			a.fieldLabel(kind, field),
			false,
			components.TextReferenceActions{
				Choose: func(id uint16) {
					a.state.SetErr(a.state.Edit(func() error {
						return a.state.Session.Records.Set(
							kind,
							[]int{row.ID},
							field.ID,
							int64(id),
						)
					}))
				},
				Open: a.openText,
			},
		).
			Ref(&draft.input)
	})
}

func (a *form) descriptionEditors(
	kind records.Kind,
	row records.Row,
	table *records.Table,
) {
	a.descriptions(kind, row, table, 112)
}

func (a *form) descriptions(
	kind records.Kind,
	row records.Row,
	table *records.Table,
	height float32,
) {
	for _, field := range table.Fields {
		if field.Text == text.Description {
			a.descriptionEditor(kind, row, field, height)
		}
	}
}

func (a *form) descriptionEditor(
	kind records.Kind,
	row records.Row,
	field records.Field,
	height float32,
) ui.Element {
	key := fieldKey{
		Kind:   kind,
		Record: row.ID,
		Field:  field.ID,
	}
	value, err := a.textSource(key)
	draft := a.textDraftFor(key, value, err)
	stale := err == nil && !draft.matches(value)
	pending := draft.modified() || stale
	unavailable := err != nil || !value.Editable || stale
	label := locales.Label(strings.TrimSuffix(field.ID, "_id"))
	compact := kind == records.Units || kind == records.Classes
	return ui.Column().
		Key(field.ID + "-editor").
		Style(style.Gap(4)).
		Children(func() {
			if err == nil && value.ID == 0 && !pending {
				if compact {
					a.recordTextAction(key, label, 0)
					return
				}
				ui.Row().
					Style(style.Height(26), style.Align(style.Center)).
					Children(func() {
						ui.Text(label).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
					})
				a.recordTextAction(key, label, 0)
				return
			}
			if compact {
				ui.Row().
					Style(style.Gap(6), style.Align(style.Start)).
					Children(func() {
						components.TextDraft(
							a.state,
							binding.Text(&draft.text, ui.TextArea).
								Placeholder(label).
								Style(style.Height(height), style.Grow(1), style.MinWidth(0)).
								Label(label).
								Tooltip(locales.DescriptionEditScope()).
								ReadOnly(err != nil || !value.Editable).
								Disabled(a.state.Busy).
								OnChange(func() {
									draft.preview, draft.err = nil, nil
								}),
						)
						a.recordTextAction(key, label, value.ID)
					})
			} else {
				ui.Row().
					Style(style.Height(26), style.Gap(6), style.Align(style.Center)).
					Children(func() {
						ui.Text(label).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Grow(1))
						a.recordTextAction(key, label, value.ID)
					})
				components.TextDraft(
					a.state,
					binding.Text(&draft.text, ui.TextArea).
						Style(style.Height(height)).
						Label(label).
						Tooltip(locales.DescriptionEditScope()).
						ReadOnly(err != nil || !value.Editable).
						Disabled(a.state.Busy).
						OnChange(func() {
							draft.preview, draft.err = nil, nil
						}),
				)
			}
			if pending {
				ui.Row().Style(style.Gap(8)).Children(func() {
					ui.Button(locales.PreviewText()).
						Disabled(a.state.Busy || unavailable).
						OnClick(binding.Action(func() {
							a.previewText(key, draft)
						}))
					cancel := locales.Cancel()
					if stale || err != nil {
						cancel = locales.ReloadText()
					}
					ui.Button(cancel).
						Disabled(a.state.Busy).
						OnClick(binding.Action(func() {
							delete(a.texts, key)
						}))
				})
			}
			if stale {
				ui.Text(locales.TextDraftStale()).
					Style(style.TextColor(style.Palette.Danger))
			}
			switch {
			case err != nil:
				ui.Text(components.ErrorText(err)).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
			case !value.Editable:
				ui.Text(components.ErrorText(value.ReadOnlyReason)).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			}
			if draft.err != nil {
				ui.Text(components.ErrorText(draft.err)).
					Style(style.TextColor(style.Palette.Danger))
			}
			a.textPreview(key, draft, locales.ApplyText(), unavailable)
		})
}

func (a *form) nameEditor(
	kind records.Kind,
	row records.Row,
) ui.Element {
	key := fieldKey{
		Kind:   kind,
		Record: row.ID,
		Field:  "name_id",
	}
	value, err := a.textSource(key)
	draft := a.textDraftFor(key, value, err)
	stale := err == nil && !draft.matches(value)
	pending := draft.modified() || stale
	unavailable := err != nil || !value.Editable || stale
	return ui.Column().Key("name-editor").Style(style.Gap(6)).Children(func() {
		ui.Row().
			Style(style.Gap(6), style.Align(style.Center)).
			Children(func() {
				if value.ID == 0 && !pending {
					a.recordTextAction(key, locales.Name(), 0)
					return
				}
				components.TextDraft(
					a.state,
					binding.Text(&draft.text, ui.TextInput).
						Placeholder(locales.Name()).
						Label(locales.Label(string(kind))+" / "+locales.Name()).
						Tooltip(locales.NameEditScope()).
						Style(style.FontSize(components.FontTitle), style.Height(34), style.Grow(1)).
						ReadOnly(err != nil || !value.Editable).
						Disabled(a.state.Busy).
						OnChange(func() {
							draft.preview, draft.err = nil, nil
						}),
				)
				a.recordTextAction(key, locales.Name(), value.ID)
				if pending {
					ui.Button(locales.PreviewName()).
						Disabled(a.state.Busy || unavailable).
						OnClick(binding.Action(func() {
							a.previewText(key, draft)
						}))
					cancel := locales.Cancel()
					if stale || err != nil {
						cancel = locales.ReloadText()
					}
					ui.Button(cancel).
						Disabled(a.state.Busy).
						OnClick(binding.Action(func() {
							delete(a.texts, key)
						}))
				}
			})
		if stale {
			ui.Text(locales.TextDraftStale()).
				Style(style.TextColor(style.Palette.Danger))
		}
		if err != nil {
			ui.Text(components.ErrorText(err)).
				Style(style.TextColor(style.Palette.Danger))
		}
		if draft.err != nil {
			ui.Text(components.ErrorText(draft.err)).
				Style(style.TextColor(style.Palette.Danger))
		}
		a.textPreview(key, draft, locales.ApplyName(), unavailable)
	})
}
