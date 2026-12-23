package components

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// TextCaption keeps selectors short; TextPreview retains the complete body.
func TextCaption(id uint32, plain string) string {
	body := []rune(strings.Join(strings.Fields(plain), " "))
	if len(body) > 48 {
		body = append(body[:48], '…')
	}
	if id == 0 {
		body = []rune(locales.QuoteNoText())
	} else if len(body) == 0 {
		body = []rune(locales.QuoteControlOnly())
	}
	return fmt.Sprintf("%04X · %s", id, string(body))
}

// TextReferenceState retains the selected caption across deferred input notices.
// The observed ID follows external edits, undo and record navigation.
type TextReferenceState struct {
	choice      string
	id          uint32
	initialized bool
}

// TextReferenceActions supplies the selection and reading operations. Choose
// commits a new reference; Open reads the chosen text in place.
type TextReferenceActions struct {
	Choose func(uint16)
	Open   func(uint16)
}

// TextReference selects an existing text ID and reads it in place. The domain
// editor owns the index cache and invalidates it with document/layout changes.
// Typing filters choices; only choosing an entry changes the reference.
func TextReference(
	state *editor.State,
	reference *TextReferenceState,
	id uint32,
	label string,
	disabled bool,
	actions TextReferenceActions,
) ui.Element {
	var control ui.Element
	entries, err := state.Session.Texts.Entries()
	labels := []string{TextCaption(0, "")}
	values := map[string]uint16{
		labels[0]: 0,
	}
	caption := fmt.Sprintf("%04X", id)
	if id == 0 {
		caption = labels[0]
	}
	for _, entry := range entries {
		if entry.Err != nil {
			continue
		}
		option := TextCaption(uint32(entry.ID), entry.Plain)
		labels = append(labels, option)
		values[option] = entry.ID
		if uint32(entry.ID) == id {
			caption = option
		}
	}
	if !reference.initialized || reference.id != id ||
		!slices.Contains(labels, reference.choice) {
		reference.choice = caption
		reference.id, reference.initialized = id, true
	}
	selected := &reference.choice
	ui.Column().Style(style.Gap(6)).Children(func() {
		ui.Row().
			Style(style.Gap(0), style.Align(style.Center)).
			Children(func() {
				control = TextDraft(
					state,
					binding.Combobox(selected, labels).Key("text-id").
						Style(style.Width(240), style.Grow(1), style.MinWidth(0), style.MaxWidth(style.Percent(100))).
						Label(label).Tooltip(locales.QuoteReferenceHelp()).
						Disabled(state.Busy || disabled || err != nil).
						OnChange(func() {
							if value, ok := values[*selected]; ok &&
								actions.Choose != nil {
								actions.Choose(value)
							}
						}),
				)
				if actions.Open != nil {
					textID := id
					ReferenceLinkPreview(
						locales.QuoteOpenText()+fmt.Sprintf(" %04X", id),
						state.Busy || id == 0 || id > 65535,
						func() {
							actions.Open(uint16(id))
						},
						func(panel ui.Element) {
							panel.Style(style.MaxWidth(360))
							ui.Textf("0x%04X", textID).
								Style(style.Font("monospace"), style.FontSize(FontCaption), style.FontWeight(style.Bold))
							TextPreview(state.Session.Texts, textID)
						},
					)
					// #nosec G115 -- Enabled only for bounded IDs.
				}
			})
		if err != nil {
			ui.Text(ErrorText(err)).
				Style(style.FontSize(FontCaption), style.TextColor(style.Palette.Danger))
		}
		TextPreview(state.Session.Texts, id)
	})
	return control
}

// TextReferences browses texts discovered in an existing script. Choosing a
// reference changes only the reader, never the script or its operands.
func TextReferences(
	state *editor.State,
	selected *string,
	ids []uint16,
	open func(uint16),
) {
	if len(ids) == 0 {
		return
	}
	labels := make([]string, len(ids))
	for i, id := range ids {
		value, err := state.Session.Texts.Value(id)
		labels[i] = fmt.Sprintf("%04X", id)
		if err == nil {
			labels[i] = TextCaption(uint32(id), value.Plain)
		}
	}
	if !slices.Contains(labels, *selected) {
		*selected = labels[0]
	}
	ui.Column().Style(style.Gap(6)).Children(func() {
		ui.Row().
			Style(style.Gap(0), style.Align(style.Center)).
			Children(func() {
				binding.Choice(selected, labels).Key("text-reference").
					Style(style.Width(240), style.Grow(1), style.MinWidth(0), style.MaxWidth(style.Percent(100))).
					Label(locales.EventTextRefs()).Disabled(state.Busy)
				id := ids[max(0, slices.Index(labels, *selected))]
				ReferenceLinkPreview(
					locales.QuoteOpenText()+fmt.Sprintf(" %04X", id),
					state.Busy || id == 0 || open == nil,
					func() {
						open(id)
					},
					func(panel ui.Element) {
						panel.Style(style.MaxWidth(360))
						ui.Textf("0x%04X", id).
							Style(style.Font("monospace"), style.FontSize(FontCaption), style.FontWeight(style.Bold))
						TextPreview(state.Session.Texts, uint32(id))
					},
				)
			})
		id := ids[max(0, slices.Index(labels, *selected))]
		TextPreview(state.Session.Texts, uint32(id))
	})
}

// TextUses renders the same confirmed usage scope in browsing and write reviews.
func TextUses(
	state *editor.State,
	uses []text.Use,
	complete bool,
	open func(text.Use),
) {
	c := ui.Current()
	ui.Text(locales.TextKnownUses(len(uses))).
		Style(style.FontSize(FontCaption))
	if !complete {
		ui.Text(locales.TextUsesIncomplete()).
			Style(style.FontSize(FontCaption), style.TextColor(style.Palette.Warning))
	}
	if len(uses) == 0 {
		return
	}
	ui.List(uses, func(use text.Use) text.Use { return use }, func(use text.Use, _ ui.ListRow) {
		caption := fmt.Sprintf(
			"%s %02X · %s",
			locales.Label(use.Kind),
			use.ID,
			locales.Label(use.Field),
		)
		if use.Kind == event.TextUse {
			scope := fmt.Sprintf(
				"%s %02X",
				locales.Label("chapters"),
				use.ID,
			)
			switch use.ID {
			case event.WorldMapScripts:
				scope = locales.ScriptWorldmapDirectory()
			case event.QuoteScripts:
				scope = locales.ScriptQuoteDirectory()
				if use.Record >= 0 {
					scope += fmt.Sprintf(" · %04X", use.Record)
				}
			}
			caption = fmt.Sprintf(
				"%s · %s · %s · %08X",
				scope,
				locales.Label(use.Source),
				locales.Label(use.Field),
				use.Address,
			)
		}
		if open == nil {
			ui.Text(caption).Selectable()
			return
		}
		tooltip := caption
		if use.Pointer != 0 {
			tooltip += fmt.Sprintf(
				" · %s %08X",
				locales.Address(),
				use.Pointer,
			)
		}
		ui.Button(caption).
			Style(style.AlignSelf(style.Start), style.MaxWidth(style.Percent(
				100)), style.MinWidth(0)).
			Tooltip(tooltip).
			Disabled(state.Busy).
			OnClick(binding.Action(func() {
				open(use)
			}))
	}).
		Label(locales.TextKnownUses(len(uses))).
		Style(style.Height(min(140, ui.Untrack(c.Theme).Space(9)*float32(len(uses))))).
		Key("uses")
}

// TextPreview uses the decoded reading view without truncation. Long content
// scrolls inside a bounded surface, including in a surrounding page scroller.
func TextPreview(texts *text.Editor, id uint32) {
	c := ui.Current()
	if id > 65535 {
		ui.Text(locales.GameInvalidValue()).
			Style(style.TextColor(style.Palette.Danger))
		return
	}
	value, err := texts.Value(uint16(id))
	if err != nil {
		ui.Text(ErrorText(err)).
			Style(style.FontSize(FontCaption), style.TextColor(style.Palette.Danger))
		return
	}
	body := value.Plain
	if id == 0 {
		body = locales.QuoteNoText()
	} else if strings.TrimSpace(body) == "" {
		body = locales.QuoteControlOnly()
	}
	height := min(
		float32(144),
		max(float32(52), float32(strings.Count(body, "\n")+1)*18+16),
	)
	binding.ScrollView(id).
		Style(style.Height(height), style.Padding(8, 12), style.Background(StageSurface(ui.Untrack(c.Theme))), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(ui.Untrack(c.Theme).Radius)).
		Label(locales.QuoteReadingPreview()).Children(func() {
		ui.Text(body).Selectable()
	})
}
