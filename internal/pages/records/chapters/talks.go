package chapters

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func characterCaption(session *game.Session, id int, anyInitiator bool) string {
	if id == 0 && anyInitiator {
		return "00 · " + locales.TalkAnyone()
	}
	return fmt.Sprintf("%02X · %s", id, nameOf(session, records.Units, id))
}

func (v *Page) talkCharacter(
	state *editor.State,
	entry *eventState,
	field records.Field,
) {
	if entry.inputs == nil {
		entry.inputs = make(map[inputKey]*numberDraft)
	}
	value, _ := entry.data.Value(entry.selected, field.ID)
	anyInitiator := field.ID == event.TalkInitiator &&
		len(entry.data.Fields(entry.selected)) > 3
	var choices []string
	choices = append(choices, characterCaption(state.Session, 0, anyInitiator))
	known := value == 0
	if table := state.Session.Records.Table(
		records.Units,
	); table != nil &&
		table.Err == nil {
		for _, row := range table.Rows {
			if row.ID <= 0 || row.ID > 255 {
				continue
			}
			choices = append(
				choices,
				characterCaption(state.Session, row.ID, false),
			)
			known = known || int64(row.ID) == value
		}
	}
	caption := characterCaption(state.Session, int(value), anyInitiator)
	if !known {
		choices = append(choices, caption)
	}
	key := inputKey{entry.selected, field.ID}
	input := entry.inputs[key]
	if input == nil {
		input = &numberDraft{}
		entry.inputs[key] = input
	}
	if input.value != value || !slices.Contains(choices, input.text) {
		input.text, input.value = caption, value
	}
	components.TextDraft(
		state,
		binding.Combobox(&input.text, choices).Key("value").
			Style(style.Width(180), style.Grow(1), style.MinWidth(0), style.MaxWidth(style.Percent(
				100))).
			Label(locales.TalkEvents()+" / "+locales.Label(field.ID)).
			Disabled(state.Busy || !entry.data.Current(state.Session.Events)).
			OnChange(func() {
				encoded, _, _ := strings.Cut(input.text, " · ")
				id, err := strconv.ParseInt(encoded, 16, 16)
				if err == nil {
					state.SetErr(entry.data.Set(entry.selected, field.ID, id))
				}
				entry.preview = nil
			}),
	)
}

func (v *Page) talkDetails(
	state *editor.State,
	entry *eventState,
	condition event.Condition,
) {
	fields := entry.data.Fields(entry.selected)
	if len(fields) > 0 && condition.Flag == 0 {
		ui.Text(locales.TalkRepeat()).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
	}
	if len(fields) == 5 && fields[3].Width == 2 &&
		(condition.TalkMode == 1 || condition.TalkMode == 2) {
		ui.Text(locales.TalkDisabledMode()).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
	}
	if id, created := entry.data.Dialog(entry.selected); created {
		v.dialogueContent(state, entry, id)
	} else {
		v.eventLinks(state, condition)
		eventTexts(state, entry, condition, v.nav.OpenText)
	}
}
