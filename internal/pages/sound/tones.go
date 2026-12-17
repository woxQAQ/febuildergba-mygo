package sound

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// tones shows the voice group the selected song names. The type byte decides what
// the rest of the row means, so only the three parameter bytes are editable.
func (p *Page) tones(current *entry) {
	group, err := current.draft.Group(current.song)
	if err != nil || group == nil || len(group.Tones) == 0 {
		ui.Column().
			Key("tones").
			Style(style.Grow(1), style.MinHeight(0), style.Gap(8)).
			Children(func() {
				ui.Text(locales.SongNoVoiceGroup()).
					Style(style.TextColor(style.Palette.TextMuted))
				if err != nil {
					ui.Text(components.ErrorText(err)).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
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
			Align: style.End,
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
			Align: style.End,
		},
		{
			ID:    "length",
			Title: locales.SongToneLength(),
			Width: 60,
			Align: style.End,
		},
		{
			ID:    "pan",
			Title: locales.SongTonePan(),
			Width: 60,
			Align: style.End,
		},
	}
	current.tones.Selected = &current.tone
	binding.Table(&current.tones, columns, len(group.Tones),
		func(row, column int) {
			tone := group.Tones[row]
			switch column {
			case 0:
				ui.Textf("%d", tone.Index).Style(style.FontFeatures("tnum"))
			case 1:
				element := components.TableCell(toneKindLabel(tone.Kind))
				if tone.Err != nil {
					element.Style(style.TextColor(style.Palette.Danger))
				}
			case 2:
				components.TableCellNumber(formatMIDIKey(int(tone.Key)))
			case 3:
				ui.Textf("%d", tone.Length).Style(style.FontFeatures("tnum"))
			case 4:
				ui.Textf("%d", tone.Pan).Style(style.FontFeatures("tnum"))
			}
		}).Key("tone-rows").
		Style(style.Grow(1), style.Height(0), style.MinHeight(96))
	p.toneForm(current, group)
}

func (p *Page) toneForm(current *entry, group *sound.Group) {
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
	ui.Row().Key("tone-form").
		Style(style.Wrap(true), style.Gap(8), style.Align(style.End), style.NoShrink(true)).
		Children(func() {
			if editable {
				p.toneField(current, tone, sound.ToneKey, &current.key)
				p.toneField(current, tone, sound.ToneLength, &current.length)
				p.toneField(current, tone, sound.TonePan, &current.pan)
				if p.Playback.PlayTone != nil {
					ui.Button("").Key("tone-preview").
						Style(style.NoShrink(true)).
						Label(locales.SongTonePlay()).
						Tooltip(locales.SongTonePlayHint()).
						Disabled(p.state.Busy).
						OnClick(binding.Action(func() {
							p.previewTone(tone)
						})).
						Children(func() {
							components.ActionLabel(
								icons.Lucide.Play(),
								locales.SongTonePlay(),
							)
						})
				}
			}
			if tone.At >= 0 &&
				(tone.Kind == sound.ToneDirectSound || tone.Kind == sound.ToneWave) {
				if tone.Err == nil {
					ui.Button(locales.SongExportSample()).
						Style(style.NoShrink(true)).
						Tooltip(locales.SongExportSampleHint()).
						Disabled(p.state.Busy || p.ExportWave == nil).
						OnClick(binding.Action(func() {
							p.exportSample(tone)
						}))
				}
				ui.Button(locales.SongImportSample()).
					Style(style.NoShrink(true)).
					Tooltip(locales.SongImportSampleHint()).
					Disabled(p.state.Busy || p.ChooseSample == nil).
					OnClick(binding.Action(func() {
						p.importSample(current, tone)
					}))
			}
		})
	if !editable {
		ui.Text(locales.SongToneReadOnly()).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
	}
}

func (p *Page) toneField(
	current *entry,
	tone sound.Tone,
	field sound.ToneField,
	state *value,
) {
	label := toneFieldTitle(field)
	ui.Column().
		Key(field).
		Style(style.Width(124), style.MaxWidth(style.Percent(100)), style.Gap(3)).
		Children(func() {
			ui.Text(label).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).
				Tooltip(label)
			input := components.TextDraft(
				p.state,
				binding.Text(&state.text, ui.TextInput).Label(label).
					Style(style.FontFeatures("tnum"), style.TextAlign(style.End)).
					Disabled(p.state.Busy),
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

var midiNoteNames = [...]string{
	"C",
	"C#",
	"D",
	"D#",
	"E",
	"F",
	"F#",
	"G",
	"G#",
	"A",
	"A#",
	"B",
}

func formatMIDIKey(key int) string {
	if key < 0 || key > 127 {
		return strconv.Itoa(key)
	}
	return fmt.Sprintf("%d (%s%d)", key, midiNoteNames[key%12], key/12-1)
}
