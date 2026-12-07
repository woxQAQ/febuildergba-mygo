package sound

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// tones shows the voice group the selected song names. The type byte decides what
// the rest of the row means, so only the three parameter bytes are editable.
func (p *Page) tones(c *ui.Context, current *entry) {
	group, err := current.draft.Group(current.song)
	if err != nil || group == nil || len(group.Tones) == 0 {
		ui.Column(c.Key("tones")).Grow(1).MinHeight(0).Gap(8).Children(func() {
			ui.Text(c, locales.SongNoVoiceGroup()).
				TextColor(c.Theme().TextMuted)
			if err != nil {
				ui.Text(c, components.ErrorText(err)).
					FontSize(components.FontCaption).
					TextColor(c.Theme().Danger)
			}
		})
		return
	}
	if current.tone >= len(group.Tones) {
		current.tone = 0
	}
	columns := []ui.TableColumn{
		{
			ID:    "tone",
			Title: "#",
			Width: 44,
			Align: ui.End,
		},
		{
			ID:       "type",
			Title:    locales.SongToneType(),
			MinWidth: 130,
		},
		{
			ID:    "key",
			Title: locales.SongToneKey(),
			Width: 82,
			Align: ui.End,
		},
		{
			ID:    "length",
			Title: locales.SongToneLength(),
			Width: 60,
			Align: ui.End,
		},
		{
			ID:    "pan",
			Title: locales.SongTonePan(),
			Width: 60,
			Align: ui.End,
		},
	}
	current.tones.Selected = &current.tone
	ui.Table(c.Key("tone-rows"), &current.tones, columns, len(group.Tones),
		func(row, column int) {
			tone := group.Tones[row]
			switch column {
			case 0:
				ui.Textf(c, "%d", tone.Index).FontFeatures("tnum")
			case 1:
				element := components.TableCell(c, toneKindLabel(tone.Kind))
				if tone.Err != nil {
					element.TextColor(c.Theme().Danger)
				}
			case 2:
				components.TableCellNumber(c, formatMIDIKey(int(tone.Key)))
			case 3:
				ui.Textf(c, "%d", tone.Length).FontFeatures("tnum")
			case 4:
				ui.Textf(c, "%d", tone.Pan).FontFeatures("tnum")
			}
		}).Grow(1).Height(0).MinHeight(96)
	p.toneForm(c, current, group)
}

func (p *Page) toneForm(c *ui.Context, current *entry, group *sound.Group) {
	tone := group.Tones[current.tone]
	if current.toneAddress != group.Address ||
		current.toneLoaded != current.tone {
		current.toneAddress = group.Address
		current.toneLoaded = current.tone
		current.key = value{
			text: strconv.Itoa(int(tone.Key)),
		}
		current.length = value{
			text: strconv.Itoa(int(tone.Length)),
		}
		current.pan = value{
			text: strconv.Itoa(int(tone.Pan)),
		}
	}
	editable := tone.Err == nil && tone.Kind != sound.ToneUnknown
	ui.Row(c.Key("tone-form")).
		Wrap().
		Gap(8).
		AlignItems(ui.End).
		Shrink(0).
		Children(func() {
			if editable {
				p.toneField(c, current, tone, sound.ToneKey, &current.key)
				p.toneField(c, current, tone, sound.ToneLength, &current.length)
				p.toneField(c, current, tone, sound.TonePan, &current.pan)
				if p.Playback.PlayTone != nil {
					ui.Button(c.Key("tone-preview"), "").
						Shrink(0).
						Label(locales.SongTonePlay()).
						Tooltip(locales.SongTonePlayHint()).
						Disabled(p.state.Busy).
						OnClick(func() {
							p.previewTone(tone)
						}).
						Children(func() {
							components.ActionLabel(
								c,
								icons.Lucide.Play(),
								locales.SongTonePlay(),
							)
						})
				}
			}
			if tone.At >= 0 &&
				(tone.Kind == sound.ToneDirectSound || tone.Kind == sound.ToneWave) {
				if tone.Err == nil {
					ui.Button(c, locales.SongExportSample()).Shrink(0).
						Tooltip(locales.SongExportSampleHint()).
						Disabled(p.state.Busy || p.ExportWave == nil).
						OnClick(func() {
							p.exportSample(tone)
						})
				}
				ui.Button(c, locales.SongImportSample()).Shrink(0).
					Tooltip(locales.SongImportSampleHint()).
					Disabled(p.state.Busy || p.ChooseSample == nil).
					OnClick(func() {
						p.importSample(current, tone)
					})
			}
		})
	if !editable {
		ui.Text(c, locales.SongToneReadOnly()).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
	}
}

func (p *Page) toneField(
	c *ui.Context,
	current *entry,
	tone sound.Tone,
	field sound.ToneField,
	state *value,
) {
	label := toneFieldTitle(field)
	ui.Column(c.Key(field)).Width(124).MaxWidthPercent(100).Gap(3).Children(func() {
		ui.Text(c, label).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted).
			SingleLine().
			Tooltip(label)
		input := components.TextDraft(
			p.state,
			ui.TextInput(c, &state.text).Label(label).
				FontFeatures("tnum").TextAlign(ui.End).Disabled(p.state.Busy),
		)
		if state.invalid {
			input.Error(locales.GameInvalidValue())
		}
		input.OnChange(func() {
			current.plan = nil
			state.invalid = false
			parsed, err := strconv.Atoi(strings.TrimSpace(state.text))
			if err != nil ||
				current.draft.SetTone(
					current.song,
					tone.Index,
					field,
					parsed,
				) != nil {
				state.invalid = true
			}
		})
	})
}

func toneFieldTitle(field sound.ToneField) string {
	switch field {
	case sound.ToneKey:
		return locales.SongToneKeyField()
	case sound.ToneLength:
		return locales.SongToneLengthField()
	default:
		return locales.SongTonePanField()
	}
}

// toneKindLabel names the type byte. An unclassified type keeps its number, since
// guessing a name would invite editing bytes we cannot describe.
func toneKindLabel(kind sound.ToneKind) string {
	switch kind {
	case sound.ToneDirectSound:
		return locales.SongToneDirectSound()
	case sound.ToneWave:
		return locales.SongToneWave()
	case sound.ToneSquare:
		return locales.SongToneSquare()
	case sound.ToneNoise:
		return locales.SongToneNoise()
	case sound.ToneKeysplit:
		return locales.SongToneKeysplit()
	case sound.ToneDrum:
		return locales.SongToneDrum()
	default:
		return locales.SongToneUnknown()
	}
}

var midiNoteNames = [...]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}

func formatMIDIKey(key int) string {
	if key < 0 || key > 127 {
		return strconv.Itoa(key)
	}
	return fmt.Sprintf("%d (%s%d)", key, midiNoteNames[key%12], key/12-1)
}
