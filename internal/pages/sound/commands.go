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

// operandKey identifies one operand input: operands are addressed by position, so the
// index belongs to the widget identity.
type operandKey struct {
	operand int
}

// tracks lists the command streams the song's header names and offers the selected
// one for editing. The walk is the only way to know a track's extent, so a stream
// that does not reach FINE is listed as read only rather than guessed at.
func (p *Page) tracks(c *ui.Context, current *entry, song sound.Song) {
	views, err := current.draft.Tracks(song.ID)
	if err != nil || len(views) == 0 {
		ui.Column(c.Key("song-tracks-empty")).
			Grow(1).
			MinHeight(0).
			Children(func() {
				ui.Text(c, locales.SongTrackNone()).
					TextColor(c.Theme().TextMuted)
				if err != nil {
					ui.Text(c, components.ErrorText(err)).
						FontSize(components.FontCaption).
						TextColor(c.Theme().Danger)
				}
			})
		return
	}
	if current.track >= len(views) {
		current.track = 0
	}
	status := p.playbackStatus()
	columns := []ui.TableColumn{
		{
			ID:    "mute",
			Title: "",
			Width: 36,
			Fixed: true,
		},
		{
			ID:    "track",
			Title: locales.SongTrackIndex(),
			Width: 52,
			Align: ui.End,
		},
		{
			ID:    "notes",
			Title: locales.SongTrackNotes(),
			Width: 60,
			Align: ui.End,
		},
		{
			ID:    "ticks",
			Title: locales.SongTrackTicks(),
			Width: 68,
			Align: ui.End,
		},
		{
			ID:    "bytes",
			Title: locales.SongTrackBytes(),
			Width: 64,
			Align: ui.End,
		},
		{
			ID:       "address",
			Title:    locales.SongTrackAddress(),
			MinWidth: 96,
		},
	}
	current.trackList.Selected = &current.track
	ui.Table(c.Key("track-rows"), &current.trackList, columns, len(views),
		func(row, column int) {
			view := views[row]
			switch column {
			case 0:
				muted := view.Index < 64 && (status.TrackMask&(1<<view.Index)) != 0
				icon := icons.Lucide.Volume2()
				if muted {
					icon = icons.Lucide.VolumeX()
				}
				components.ActionToggle(
					c.Key(view.Index),
					&muted,
					icon,
					locales.SongTrackMute(),
				).
					Size(24, 22).
					Disabled(p.state.Busy || p.Playback.SetTrackMuted == nil).
					OnChange(func() {
						if p.Playback.SetTrackMuted != nil {
							p.Playback.SetTrackMuted(view.Index, muted)
						}
					})
			case 1:
				ui.Textf(c, "%d", view.Index).FontFeatures("tnum")
			case 2:
				ui.Textf(c, "%d", view.Notes).FontFeatures("tnum")
			case 3:
				ui.Textf(c, "%d", view.Ticks).FontFeatures("tnum")
			case 4:
				ui.Textf(c, "%d", view.End-view.At).FontFeatures("tnum")
			case 5:
				element := components.TableCell(
					c,
					fmt.Sprintf("0x%08X", view.Address),
				).Font("monospace")
				if view.Err != nil {
					element.TextColor(c.Theme().Danger).
						Tooltip(locales.SongTrackUnreadable())
				} else if view.Edited {
					element.Tooltip(locales.SongTrackEdited())
				}
			}
		}).Shrink(0).Height(float32(min(150, max(66, (len(views)+1)*30))))
	p.commands(c, current, song.ID, views[current.track])
}

// commands shows the selected stream's commands and the fields of the one the
// operator picked. A command the draft added has no bytes yet, so its offset reads as
// pending rather than as a place in the image.
func (p *Page) commands(
	c *ui.Context,
	current *entry,
	songID int,
	view sound.TrackView,
) {
	if !view.Editable {
		ui.Column(c.Key("song-commands-read-only")).
			Grow(1).
			MinHeight(0).
			Gap(4).
			Children(func() {
				ui.Text(c, locales.SongTrackReadOnly()).
					FontSize(components.FontCaption).
					TextColor(c.Theme().TextMuted)
				if view.Err != nil {
					ui.Text(c, components.ErrorText(view.Err)).
						FontSize(components.FontCaption).
						TextColor(c.Theme().Danger)
				}
			})
		return
	}
	if current.command >= len(view.Commands) {
		current.command = max(len(view.Commands)-1, 0)
	}
	columns := []ui.TableColumn{
		{
			ID:    "index",
			Title: "#",
			Width: 44,
			Align: ui.End,
		},
		{
			ID:    "kind",
			Title: locales.SongCommandKind(),
			Width: 96,
		},
		{
			ID:       "operands",
			Title:    locales.SongCommandOperands(),
			MinWidth: 96,
		},
		{
			ID:    "wait",
			Title: locales.SongCommandWait(),
			Width: 84,
			Align: ui.End,
		},
		{
			ID:    "offset",
			Title: locales.SongCommandOffset(),
			Width: 96,
		},
	}
	current.commandList.Selected = &current.command
	ui.Table(c.Key("command-rows"), &current.commandList, columns,
		len(view.Commands), func(row, column int) {
			command := view.Commands[row]
			switch column {
			case 0:
				ui.Textf(c, "%d", row).FontFeatures("tnum")
			case 1:
				components.TableCell(c, commandKindLabel(command.Kind()))
			case 2:
				components.TableCell(c, operandsText(command)).
					Font("monospace")
			case 3:
				ui.Textf(c, "%d", command.Wait).FontFeatures("tnum")
			case 4:
				if command.At < 0 {
					components.TableCell(c, locales.SongCommandPending()).
						TextColor(c.Theme().TextMuted)
					return
				}
				components.TableCell(c, fmt.Sprintf("0x%06X", command.At)).
					Font("monospace")
			}
		}).Grow(1).Height(0).MinHeight(88)
	p.commandForm(c, current, songID, view)
}

// commandForm edits the selected command and offers the sequence edits this slice
// supports. Inserting a template rather than arbitrary bytes keeps every command the
// draft writes one the pinned parser can read back.
func (p *Page) commandForm(
	c *ui.Context,
	current *entry,
	songID int,
	view sound.TrackView,
) {
	command := view.Commands[current.command]
	if current.commandTrack != current.track ||
		current.commandLoaded != current.command ||
		current.commandType.text != fmt.Sprintf("0x%02X", command.Type) {
		current.commandTrack = current.track
		current.commandLoaded = current.command
		current.commandType = value{
			text: fmt.Sprintf("0x%02X", command.Type),
		}
		current.operands = make([]value, len(command.Operands))
		for index, operand := range command.Operands {
			current.operands[index] = value{
				text: operandText(
					command,
					index,
					operand,
				),
			}
		}
	}
	ui.Column(c.Key("command-form")).Shrink(0).Gap(6).Children(func() {
		ui.Row(c).Wrap().Gap(8).AlignItems(ui.End).Children(func() {
			if limit := command.TypeLimit(); limit.Max > 0 {
				p.commandTypeField(c, current, songID, command, limit)
			}
			for index := range command.Operands {
				p.commandOperandField(c, current, songID, command, index)
			}
		})
		ui.Row(c).Wrap().Gap(8).Shrink(0).Children(func() {
			insertion := current.command + 1
			ui.Button(c.Key("command-add-note"), locales.SongCommandAddNote()).
				Tooltip(locales.SongCommandAddNoteHint()).
				Disabled(p.state.Busy).
				OnClick(func() {
					p.insertCommand(
						current,
						songID,
						insertion,
						sound.CommandValue{
							Type:     0xD0,
							Operands: []int{0x3C, 0x64},
						},
					)
				})
			ui.Button(c.Key("command-add-wait"), locales.SongCommandAddWait()).
				Tooltip(locales.SongCommandAddWaitHint()).
				Disabled(p.state.Busy).
				OnClick(func() {
					p.insertCommand(
						current,
						songID,
						insertion,
						sound.CommandValue{
							Type: 0x98,
						},
					)
				})
			ui.Button(c.Key("command-delete"), locales.SongCommandDelete()).
				Tooltip(locales.SongCommandDeleteHint()).
				Disabled(p.state.Busy).
				OnClick(func() {
					current.err = current.draft.DeleteCommand(
						songID,
						current.track,
						current.command,
					)
					current.plan = nil
					p.state.Report("editor.operation", current.err)
				})
			ui.Button(c.Key("command-reset"), locales.SongCommandReset()).
				Tooltip(locales.SongCommandResetHint()).
				Disabled(p.state.Busy || !view.Edited).
				OnClick(func() {
					current.err = current.draft.ResetTrack(
						songID,
						current.track,
					)
					current.plan = nil
					p.state.Report("editor.operation", current.err)
				})
		})
	})
}

// insertCommand adds one command after the selected one. The read-back check refuses
// a command placed past FINE, so the page does not have to know where the end is.
func (p *Page) insertCommand(
	current *entry,
	songID, position int,
	value sound.CommandValue,
) {
	current.err = current.draft.InsertCommand(
		songID,
		current.track,
		position,
		value,
	)
	current.plan = nil
	p.state.Report("editor.operation", current.err)
}

// commandTypeField edits the command's own byte, which is how a note's length and a
// wait's index are changed.
func (p *Page) commandTypeField(
	c *ui.Context,
	current *entry,
	songID int,
	command sound.Command,
	limit sound.OperandLimit,
) {
	label := commandTypeTitle(limit.Kind)
	ui.Column(c.Key("command-type")).Width(116).Gap(3).Children(func() {
		ui.Text(c, label).
			FontSize(components.FontCaption).
			SingleLine().
			Tooltip(label)
		input := components.TextDraft(
			p.state,
			ui.TextInput(c, &current.commandType.text).
				Label(label).
				Font("monospace").
				Disabled(p.state.Busy),
		)
		if current.commandType.invalid {
			input.Error(locales.GameInvalidValue())
		}
		input.OnChange(func() {
			current.plan = nil
			current.commandType.invalid = true
			parsed, err := strconv.ParseUint(
				strings.TrimPrefix(
					strings.TrimPrefix(
						strings.TrimSpace(current.commandType.text),
						"0x",
					),
					"0X",
				),
				16,
				8,
			)
			if err == nil && current.draft.SetType(
				songID,
				current.track,
				current.command,
				byte(parsed),
			) == nil {
				current.commandType.invalid = false
			}
		})
	})
}

// commandOperandField edits one operand. The limit comes from the command's own form,
// so a value that would change the command's width is refused instead of written.
func (p *Page) commandOperandField(
	c *ui.Context,
	current *entry,
	songID int,
	command sound.Command,
	index int,
) {
	limits := command.Limits()
	if index >= len(limits) || index >= len(current.operands) {
		return
	}
	limit := limits[index]
	label := operandTitle(limit.Kind)
	state := &current.operands[index]
	width := float32(116)
	if limit.Kind == sound.OperandTarget {
		width = 136
	}
	ui.Column(c.Key(operandKey{
		operand: index,
	})).
		Width(width).
		Gap(3).
		Children(func() {
			ui.Text(c, label).
				FontSize(components.FontCaption).
				SingleLine().
				Tooltip(label)
			input := components.TextDraft(
				p.state,
				ui.TextInput(c, &state.text).
					Label(label).
					Disabled(p.state.Busy),
			)
			if limit.Kind == sound.OperandTarget {
				input.Font("monospace")
			} else {
				input.FontFeatures("tnum").TextAlign(ui.End)
			}
			if state.invalid {
				input.Error(locales.GameInvalidValue())
			}
			input.OnChange(func() {
				current.plan = nil
				state.invalid = false
				parsed, err := parseOperand(limit.Kind, state.text)
				if err != nil || current.draft.SetOperand(
					songID,
					current.track,
					current.command,
					index,
					parsed,
				) != nil {
					state.invalid = true
				}
			})
		})
}

// parseOperand reads an operand the way it is shown: a decimal number, or a hex
// offset for a jump target.
func parseOperand(kind sound.OperandKind, text string) (int, error) {
	text = strings.TrimSpace(text)
	if kind != sound.OperandTarget {
		return strconv.Atoi(text)
	}
	digits := strings.TrimPrefix(strings.TrimPrefix(text, "0x"), "0X")
	value, err := strconv.ParseUint(digits, 16, 32)
	return int(value), err
}

// operandText shows a jump target as the offset the walk resolved, and every other
// operand as a decimal value.
func operandText(command sound.Command, index, value int) string {
	if limit := command.Limits(); index < len(limit) &&
		limit[index].Kind == sound.OperandTarget {
		return fmt.Sprintf("0x%06X", value)
	}
	return strconv.Itoa(value)
}

func operandsText(command sound.Command) string {
	if len(command.Operands) == 0 {
		return "—"
	}
	parts := make([]string, len(command.Operands))
	for index, operand := range command.Operands {
		parts[index] = operandText(command, index, operand)
	}
	return strings.Join(parts, " ")
}

// commandKindLabel names what a command does. A byte the reader does not classify keeps
// its number, since guessing a name would invite editing bytes we cannot describe.
func commandKindLabel(kind sound.CommandKind) string {
	switch kind {
	case sound.CommandWait:
		return locales.SongCommandWaitKind()
	case sound.CommandNote:
		return locales.SongCommandNote()
	case sound.CommandTie:
		return locales.SongCommandTie()
	case sound.CommandEOT:
		return locales.SongCommandEot()
	case sound.CommandEnd:
		return locales.SongCommandEnd()
	case sound.CommandLoop:
		return locales.SongCommandLoop()
	case sound.CommandCall:
		return locales.SongCommandCall()
	case sound.CommandMemory:
		return locales.SongCommandMemory()
	case sound.CommandParameter:
		return locales.SongCommandParameter()
	default:
		return locales.SongCommandUnknown()
	}
}

func commandTypeTitle(kind sound.OperandKind) string {
	if kind == sound.OperandWait {
		return locales.SongCommandWaitIndex()
	}
	return locales.SongCommandLength()
}

func operandTitle(kind sound.OperandKind) string {
	switch kind {
	case sound.OperandKey:
		return locales.SongCommandKey()
	case sound.OperandVelocity:
		return locales.SongCommandVelocity()
	case sound.OperandGate:
		return locales.SongCommandGate()
	case sound.OperandTarget:
		return locales.SongCommandTarget()
	default:
		return locales.SongCommandValue()
	}
}

// trackReview names what a plan does to the streams, so a reader sees whether the
// bytes move before applying.
func trackReview(change sound.TrackChange) string {
	if change.Relocated {
		return locales.SongTrackRelocated(
			change.Index,
			change.Before,
			change.After,
		)
	}
	return locales.SongTrackValues(change.Index, change.Before, change.After)
}
