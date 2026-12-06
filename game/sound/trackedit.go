package sound

import (
	"bytes"
	"encoding/binary"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// A track is edited at two levels: the values its commands already carry, and the
// sequence of commands itself. Both are held in the draft as values; a plan turns
// them into bytes and reads the result back before it schedules anything, because a
// command stream's meaning depends on the bytes around it — an abbreviated repeat
// names what the command before it wrote, and a note's width depends on its own
// operands.
var (
	// ErrTrackEdit reports an edit that cannot be expressed while keeping the
	// command stream readable: an unreadable track, a value outside what the
	// command can carry, or a command the pinned parser does not classify.
	ErrTrackEdit = fault.Code{
		ID:   "game.track_not_editable",
		Kind: fault.InvalidInput,
	}
	// ErrTrackTarget reports a jump operand that does not resolve inside the image.
	ErrTrackTarget = fault.Code{
		ID:   "game.track_target_unresolved",
		Kind: fault.InvalidInput,
	}
	// ErrTrackShared reports a structural edit this song cannot make alone: another
	// of its tracks jumps into the bytes that would move, so the moved copy would no
	// longer be the stream every track plays.
	ErrTrackShared = fault.Code{
		ID:   "game.track_shared_entry",
		Kind: fault.Conflict,
	}
	// ErrTrackReadback reports a re-serialized stream that does not read back as the
	// draft holds it. Nothing is written: the bytes would mean something else.
	ErrTrackReadback = fault.Code{
		ID:   "game.track_readback_differs",
		Kind: fault.Unsupported,
	}
)

// CommandKind groups commands by what they do, which decides the values an editor
// can name and the range each accepts.
type CommandKind uint8

const (
	CommandUnknown CommandKind = iota
	// CommandWait advances the play position by waitTicks[index].
	CommandWait
	// CommandNote starts a note; its type byte carries the length in ticks.
	CommandNote
	// CommandTie sustains the previous note, CommandEOT ends one.
	CommandTie
	CommandEOT
	// CommandEnd is FINE, the last command of a track.
	CommandEnd
	// CommandLoop and CommandCall jump to a command offset; the operand is an
	// address inside the image.
	CommandLoop
	CommandCall
	// CommandMemory writes four bytes of engine memory. Its meaning is not
	// established, so it stays read only.
	CommandMemory
	// CommandParameter is one byte the engine reads as a value; the pinned reader
	// also treats it as what an abbreviated repeat restates.
	CommandParameter
)

// Kind classifies a command. An abbreviated command keeps the type of the command it
// repeats, so it classifies as that command and stays read only.
func (c Command) Kind() CommandKind {
	switch {
	case c.Abbreviated:
		return CommandParameter
	case c.Type >= waitStart && c.Type <= waitEnd:
		return CommandWait
	case c.Type >= noteStart && c.Type <= noteEnd:
		return CommandNote
	case c.Type == tie:
		return CommandTie
	case c.Type == eot:
		return CommandEOT
	case c.Type == fine:
		return CommandEnd
	case c.Type == 0xB2:
		return CommandLoop
	case c.Type == 0xB3:
		return CommandCall
	case c.Type == memAcc:
		return CommandMemory
	case oneByteOperand(c.Type):
		return CommandParameter
	default:
		return CommandUnknown
	}
}

// OperandLimit is the range one operand accepts. A limit with both fields zero means
// the operand is not editable, so the caller keeps it as read.
type OperandLimit struct {
	Min int
	Max int
	// Kind names what the operand means, so an editor can label it: zero for a value
	// the pinned reader does not interpret.
	Kind OperandKind
}

// OperandKind names the meaning of an operand for labels. The values are grouped by
// what they address, not by command.
type OperandKind uint8

const (
	OperandValue OperandKind = iota
	// OperandKey, OperandVelocity and OperandGate are a note's three operands.
	OperandKey
	OperandVelocity
	OperandGate
	// OperandTarget is a jump destination, written as a cartridge address.
	OperandTarget
	// OperandWait is a wait command's index into the engine table, not a tick count.
	OperandWait
	// OperandLength is a note's type byte, which is how many ticks it sounds for.
	OperandLength
)

// Limits reports what each operand of this command accepts. The list matches
// Command.Operands, so a caller indexes both the same way. An operand that is not
// editable reports an empty range; a jump target reports a kind and no range, because
// the image bounds it.
func (c Command) Limits() []OperandLimit {
	switch c.Kind() {
	case CommandNote:
		// A key above 127 ends the command, and so does a velocity above 127. The
		// ranges therefore follow the form the image wrote: widening one would consume
		// the byte after it.
		limits := make([]OperandLimit, len(c.Operands))
		limits[0] = OperandLimit{
			Min:  0,
			Max:  boundOf(c.Operands[0] > 127, 0xFF, 0x7F),
			Kind: OperandKey,
		}
		if len(limits) > 1 {
			limits[1] = OperandLimit{
				Min:  0,
				Max:  boundOf(c.Operands[1] > 127, 0xFF, 0x7F),
				Kind: OperandVelocity,
			}
		}
		if len(limits) > 2 {
			limits[2] = OperandLimit{
				Min:  1,
				Max:  3,
				Kind: OperandGate,
			}
		}
		return limits
	case CommandParameter:
		return []OperandLimit{
			{
				Min:  0,
				Max:  0xFF,
				Kind: OperandValue,
			},
		}
	case CommandLoop, CommandCall:
		// A target is bounded by the image, so it reports no byte range.
		return []OperandLimit{
			{
				Kind: OperandTarget,
			},
		}
	default:
		return make([]OperandLimit, len(c.Operands))
	}
}

// boundOf picks the limit a value's own form allows.
func boundOf(wide bool, wideMax, narrowMax int) int {
	if wide {
		return wideMax
	}
	return narrowMax
}

// TypeLimit reports the range a command's own byte accepts, which is how a note's
// length and a wait's index are edited. A command whose byte carries no known value
// reports zero, zero.
func (c Command) TypeLimit() OperandLimit {
	switch c.Kind() {
	case CommandNote:
		return OperandLimit{
			Min:  noteStart,
			Max:  noteEnd,
			Kind: OperandLength,
		}
	case CommandWait:
		return OperandLimit{
			Min:  waitStart,
			Max:  waitEnd,
			Kind: OperandWait,
		}
	default:
		return OperandLimit{}
	}
}

// TrackView is one track as a draft holds it. Commands are the draft's: they include
// operands it changed and commands it added, and a command it added reports At -1
// because the bytes do not exist yet.
type TrackView struct {
	Index    int
	Slot     int
	Address  int
	At       int
	End      int
	Commands []Command
	Notes    int
	Ticks    int
	// Terminated reports a stream that reaches FINE, which is what makes its extent
	// known and its commands editable.
	Terminated bool
	// Err is the read error, if the walk did not reach FINE.
	Err error
	// Editable reports whether this draft may change the stream.
	Editable bool
	// Relocated reports a draft that changed the sequence, so applying it appends a
	// copy and points the header's track word at it.
	Relocated bool
	// Edited reports any change, value or sequence.
	Edited bool
}

// CommandValue is a command a draft asks for before it has bytes. Operands follow the
// same order the read commands use.
type CommandValue struct {
	Type     byte
	Operands []int
}

// trackKey names one track of one song.
type trackKey struct {
	song  int
	index int
}

// editCommand is a command the draft holds: its values, and the bytes it occupies in
// the image. The bytes are rewritten from the values whenever they change, so a plan
// never re-derives a width the walk already established.
type editCommand struct {
	Command

	raw []byte
}

// trackDraft is one track as a draft holds it.
type trackDraft struct {
	key    trackKey
	slot   int
	at     int
	end    int
	length int
	// original and commands are aligned while the sequence is unchanged; an insert or
	// a delete marks restructured, after which only commands is written.
	original     []editCommand
	commands     []editCommand
	restructured bool
	// broken marks a stream whose walk did not reach FINE.
	broken bool
	err    error
}

// Tracks reads the tracks a song's header names, as the draft holds them.
func (d *Draft) Tracks(songID int) ([]TrackView, error) {
	song, ok := d.table.Song(songID)
	if !ok {
		return nil, ErrValue
	}
	views := make([]TrackView, 0, len(song.TrackSlots))
	for index := range song.TrackSlots {
		track, err := d.track(songID, index)
		if err != nil {
			return nil, err
		}
		views = append(views, track.view())
	}
	return views, nil
}

// track reads one track the first time a draft needs it.
func (d *Draft) track(songID, index int) (*trackDraft, error) {
	key := trackKey{
		song:  songID,
		index: index,
	}
	if track := d.tracks[key]; track != nil {
		return track, nil
	}
	song, ok := d.table.Song(songID)
	if !ok {
		return nil, ErrValue
	}
	if song.Empty || song.Err != nil {
		return nil, ErrTrackEdit
	}
	if index < 0 || index >= len(song.TrackSlots) {
		return nil, ErrTrackEdit
	}
	read := ReadTrack(d.image, index, song.TrackSlots[index])
	track := &trackDraft{
		key:  key,
		slot: song.TrackSlots[index],
		at:   read.At,
		end:  read.End,
	}
	track.length = read.Length()
	if read.Err != nil || track.length <= 0 {
		track.broken = true
		track.err = ErrTrackEdit
		return track, nil
	}
	// A command's width is the distance to the next command, which the walk already
	// decided; the last command ends where the track does.
	for at := range read.Commands {
		command := read.Commands[at]
		end := read.End
		if at+1 < len(read.Commands) {
			end = read.Commands[at+1].At
		}
		if end < command.At ||
			!gba.Within(d.image, command.At, end-command.At) {
			track.broken = true
			track.err = ErrTrackEdit
			track.commands = nil
			return track, nil
		}
		// The two readings must not share bytes or operands: an edit rewrites the
		// draft's copy and the original has to stay as the image wrote it.
		raw := bytes.Clone(d.image[command.At:end])
		track.original = append(track.original, editCommand{
			Command: cloneCommand(command),
			raw:     raw,
		})
		track.commands = append(track.commands, editCommand{
			Command: cloneCommand(command),
			raw:     bytes.Clone(raw),
		})
	}
	d.tracks[key] = track
	return track, nil
}

func (t *trackDraft) view() TrackView {
	view := TrackView{
		Index:      t.key.index,
		Slot:       t.slot,
		Address:    0x08000000 + t.at,
		At:         t.at,
		End:        t.end,
		Terminated: !t.broken,
		Err:        t.err,
		Editable:   !t.broken,
		Relocated:  t.restructured,
		Edited:     t.modified(),
	}
	view.Commands = make([]Command, len(t.commands))
	for index, command := range t.commands {
		view.Commands[index] = command.Command
		view.Commands[index].Operands = slices.Clone(command.Operands)
	}
	view.Notes, view.Ticks = t.summary()
	return view
}

// summary recounts the notes and the length from the draft's own commands, so a
// command the draft added is reflected in the totals the page shows.
func (t *trackDraft) summary() (notes, ticks int) {
	for _, command := range t.commands {
		switch command.Kind() {
		case CommandNote:
			notes++
		case CommandWait:
			ticks += waitTicks[int(command.Type)-waitStart]
		case CommandLoop, CommandCall:
			ticks += 96
		}
	}
	return notes, ticks
}

// modified reports whether the draft holds a change to this track.
func (t *trackDraft) modified() bool {
	if t.restructured {
		return true
	}
	if len(t.commands) != len(t.original) {
		return true
	}
	for index := range t.commands {
		before, after := t.original[index], t.commands[index]
		if before.Type != after.Type ||
			!slices.Equal(before.Operands, after.Operands) {
			return true
		}
	}
	return false
}

// SetOperand writes one operand of a command. The value is bounded by the form the
// image wrote, so the command keeps its width: a note whose velocity fits in seven
// bits cannot become a three-byte one without changing the command after it.
func (d *Draft) SetOperand(songID, track, command, operand, value int) error {
	edited, err := d.editableTrack(songID, track)
	if err != nil {
		return err
	}
	if command < 0 || command >= len(edited.commands) {
		return ErrTrackEdit
	}
	entry := &edited.commands[command]
	limits := entry.Limits()
	if operand < 0 || operand >= len(limits) {
		return ErrTrackEdit
	}
	limit := limits[operand]
	if limit.Kind == OperandTarget {
		// A jump target is bounded by the image, not by a byte: the operand holds the
		// offset the walk resolved it to, the same form every command uses.
		if !gba.Within(d.image, value, 1) {
			return ErrTrackTarget
		}
	} else if limit.Max < limit.Min || value < limit.Min || value > limit.Max {
		return ErrTrackEdit
	}
	entry.Operands[operand] = value
	entry.writeOperands(0)
	return nil
}

// SetType writes a command's own byte, which is how a note's length and a wait's
// index are edited. Only the two commands whose byte carries a known value accept it.
func (d *Draft) SetType(songID, track, command int, value byte) error {
	edited, err := d.editableTrack(songID, track)
	if err != nil {
		return err
	}
	if command < 0 || command >= len(edited.commands) {
		return ErrTrackEdit
	}
	entry := &edited.commands[command]
	limit := entry.TypeLimit()
	kind := limit.Kind
	if kind != OperandLength && kind != OperandWait {
		return ErrTrackEdit
	}
	if int(value) < limit.Min || int(value) > limit.Max {
		return ErrTrackEdit
	}
	entry.Type = value
	entry.raw[0] = value
	return nil
}

// InsertCommand adds a command at position, which is an index into the draft's
// commands: 0 puts it before the first command, len(commands) after the last. A
// command after FINE is unreachable, so the read-back check refuses it.
func (d *Draft) InsertCommand(
	songID, track, position int,
	value CommandValue,
) error {
	edited, err := d.editableTrack(songID, track)
	if err != nil {
		return err
	}
	if position < 0 || position > len(edited.commands) {
		return ErrTrackEdit
	}
	fresh, err := encodeValue(d.image, value)
	if err != nil {
		return err
	}
	commands := make([]editCommand, 0, len(edited.commands)+1)
	commands = append(commands, edited.commands[:position]...)
	commands = append(commands, fresh)
	commands = append(commands, edited.commands[position:]...)
	edited.commands = commands
	edited.restructured = true
	return nil
}

// DeleteCommand removes one command. The end of the track stays: FINE is what makes
// the stream's extent known, so removing it would leave the track unreadable.
func (d *Draft) DeleteCommand(songID, track, command int) error {
	edited, err := d.editableTrack(songID, track)
	if err != nil {
		return err
	}
	if command < 0 || command >= len(edited.commands) ||
		len(edited.commands) <= 1 {
		return ErrTrackEdit
	}
	entry := edited.commands[command]
	if entry.Kind() == CommandEnd {
		return ErrTrackEdit
	}
	// A jump that lands on the removed command has no position to land on once the
	// stream is rewritten.
	for _, other := range edited.commands {
		if other.Kind() != CommandLoop && other.Kind() != CommandCall {
			continue
		}
		if len(other.Operands) == 1 && other.Operands[0] == entry.At {
			return ErrTrackShared
		}
	}
	commands := slices.Delete(slices.Clone(edited.commands), command, command+1)
	edited.commands = commands
	edited.restructured = true
	return nil
}

// ReplaceTrack replaces a track's whole command sequence, which is how an imported
// score becomes a stream. The end of the track is written after the commands: FINE is
// what makes the stream's extent known.
func (d *Draft) ReplaceTrack(
	songID, track int,
	values []CommandValue,
) error {
	edited, err := d.editableTrack(songID, track)
	if err != nil {
		return err
	}
	if len(values) == 0 {
		return ErrTrackEdit
	}
	fresh := make([]editCommand, 0, len(values)+1)
	for _, value := range values {
		command, err := encodeValue(d.image, value)
		if err != nil {
			return err
		}
		fresh = append(fresh, command)
	}
	fresh = append(fresh, editCommand{
		At:   -1,
		Type: fine,
		raw:  []byte{fine},
	})
	edited.commands = fresh
	edited.restructured = true
	return nil
}

// ResetTrack drops the edits of one track, so the operator can start over without
// closing the draft.
func (d *Draft) ResetTrack(songID, track int) error {
	key := trackKey{
		song:  songID,
		index: track,
	}
	edited := d.tracks[key]
	if edited == nil {
		return ErrTrackEdit
	}
	edited.restructured = false
	edited.commands = make([]editCommand, len(edited.original))
	for index, command := range edited.original {
		edited.commands[index] = editCommand{
			Command: cloneCommand(command.Command),
			raw:     bytes.Clone(command.raw),
		}
	}
	return nil
}

// editableTrack reads one track and refuses the edits an unreadable stream cannot
// support: without FINE its extent is a guess, so its commands are not rewritten.
func (d *Draft) editableTrack(songID, track int) (*trackDraft, error) {
	edited, err := d.track(songID, track)
	if err != nil {
		return nil, err
	}
	if edited.broken {
		return nil, ErrTrackEdit
	}
	return edited, nil
}

func cloneCommand(command Command) Command {
	command.Operands = slices.Clone(command.Operands)
	return command
}

// encodeValue builds the bytes of a command the draft asks for. Only the commands
// this editor can describe are accepted: an unclassified byte, or one whose operands
// the reader does not interpret, would be an invitation to write bytes nothing here
// can read back.
func encodeValue(image []byte, value CommandValue) (editCommand, error) {
	command := Command{
		At:   -1,
		Type: value.Type,
	}
	command.Operands = slices.Clone(value.Operands)
	switch command.Kind() {
	case CommandNote:
		if len(value.Operands) < 1 || len(value.Operands) > 3 {
			return editCommand{}, ErrTrackEdit
		}
		key := value.Operands[0]
		if key < 0 || key > 0xFF {
			return editCommand{}, ErrTrackEdit
		}
		raw := []byte{value.Type, byte(key)} // #nosec G115 -- bounded above.
		if key > 127 {
			// A key above 127 ends the command, so it cannot carry a velocity.
			if len(value.Operands) > 1 {
				return editCommand{}, ErrTrackEdit
			}
			command.Operands = []int{key}
			return editCommand{
				Command: command,
				raw:     raw,
			}, nil
		}
		if len(value.Operands) < 2 {
			return editCommand{}, ErrTrackEdit
		}
		velocity := value.Operands[1]
		if velocity < 0 || velocity > 0x7F {
			return editCommand{}, ErrTrackEdit
		}
		raw = append(raw, byte(velocity)) // #nosec G115 -- bounded above.
		command.Operands = []int{key, velocity}
		if len(value.Operands) < 3 {
			return editCommand{
				Command: command,
				raw:     raw,
			}, nil
		}
		gate := value.Operands[2]
		if gate < 1 || gate > 3 {
			return editCommand{}, ErrTrackEdit
		}
		raw = append(raw, byte(gate)) // #nosec G115 -- bounded above.
		command.Operands = []int{key, velocity, gate}
		return editCommand{
			Command: command,
			raw:     raw,
		}, nil
	case CommandWait, CommandTie, CommandEOT, CommandEnd:
		if len(value.Operands) != 0 {
			return editCommand{}, ErrTrackEdit
		}
		return editCommand{
			Command: command,
			raw:     []byte{value.Type},
		}, nil
	case CommandLoop, CommandCall:
		if len(value.Operands) != 1 {
			return editCommand{}, ErrTrackEdit
		}
		target := value.Operands[0]
		if !gba.Within(image, target, 1) {
			return editCommand{}, ErrTrackTarget
		}
		raw := append([]byte{value.Type}, pointerWord(target)...)
		return editCommand{
			Command: command,
			raw:     raw,
		}, nil
	case CommandParameter:
		if len(value.Operands) != 1 ||
			value.Operands[0] < 0 ||
			value.Operands[0] > 0xFF {
			return editCommand{}, ErrTrackEdit
		}
		raw := []byte{value.Type, byte(value.Operands[0])} // #nosec G115 -- bounded above.
		return editCommand{
			Command: command,
			raw:     raw,
		}, nil
	default:
		return editCommand{}, ErrTrackEdit
	}
}

// writeOperands rewrites a command's operand bytes from its values. delta translates a
// jump target that stays inside the same track, which is how a moved track keeps its
// loop points.
func (c *editCommand) writeOperands(delta int) {
	switch c.Kind() {
	case CommandNote:
		if len(c.raw) < 2 || len(c.Operands) == 0 {
			return
		}
		c.raw[0] = c.Type
		c.raw[1] = byte(
			c.Operands[0],
		) // #nosec G115 -- Limits bounded the value.
		if len(c.Operands) > 1 && len(c.raw) > 2 {
			c.raw[2] = byte(
				c.Operands[1],
			) // #nosec G115 -- Limits bounded the value.
		}
		if len(c.Operands) > 2 && len(c.raw) > 3 {
			c.raw[3] = byte(
				c.Operands[2],
			) // #nosec G115 -- Limits bounded the value.
		}
	case CommandLoop, CommandCall:
		if len(c.raw) < 5 || len(c.Operands) != 1 {
			return
		}
		binary.LittleEndian.PutUint32(
			c.raw[1:],
			uint32(0x08000000+c.Operands[0]+delta),
		) // #nosec G115 -- SetOperand resolved the target inside the image.
	case CommandParameter:
		if len(c.raw) < 2 || len(c.Operands) != 1 {
			return
		}
		c.raw[1] = byte(
			c.Operands[0],
		) // #nosec G115 -- Limits bounded the value.
	}
}

// content splices the draft's commands into a stream. delta translates the jump
// targets that land inside this track, because the copy is written elsewhere.
func (t *trackDraft) content(delta int) []byte {
	var stream bytes.Buffer
	stream.Grow(len(t.commands) * 2)
	for index := range t.commands {
		command := &t.commands[index]
		command.writeOperands(t.translation(command, delta))
		stream.Write(command.raw)
	}
	return stream.Bytes()
}

// translation reports the shift a command's jump target takes: only a target inside
// this track moves with it.
func (t *trackDraft) translation(command *editCommand, delta int) int {
	if delta == 0 ||
		command.Kind() != CommandLoop && command.Kind() != CommandCall {
		return 0
	}
	if len(command.Operands) != 1 {
		return 0
	}
	target := command.Operands[0]
	if target < t.at || target >= t.end {
		return 0
	}
	return delta
}

// verify reads the prospective image back and requires the walk to reproduce the
// draft's commands. This is the check that keeps a rewritten stream from meaning
// something else: an abbreviated repeat whose setter was removed, a note whose
// velocity grew past its width, or a command placed after FINE all change the walk.
func (t *trackDraft) verify(prospective []byte, delta int) error {
	read := ReadTrack(prospective, t.key.index, t.slot)
	if read.Err != nil || !read.Terminated {
		return t.readback("game.track_verify_walk")
	}
	if read.At != t.at+delta || len(read.Commands) != len(t.commands) {
		return t.readback("game.track_verify_shape")
	}
	for index := range t.commands {
		want, got := t.commands[index], read.Commands[index]
		if got.Type != want.Type || got.Abbreviated != want.Abbreviated {
			return t.readback("game.track_verify_command")
		}
		shift := t.translation(&t.commands[index], delta)
		if len(got.Operands) != len(want.Operands) {
			return t.readback("game.track_verify_operands")
		}
		for operand := range want.Operands {
			if got.Operands[operand] != want.Operands[operand]+shift {
				return t.readback("game.track_verify_operand")
			}
		}
	}
	return nil
}

// readback names the song whose track could not be re-read, so the operator knows
// which stream to look at rather than which song the plan was for.
func (t *trackDraft) readback(operation string) error {
	song := t.key.song
	return fault.New(ErrTrackReadback, operation, fault.Context{
		Resource:   "song",
		ResourceID: &song,
		Range: &fault.Range{
			Offset: t.at,
			Length: t.length,
		},
	}, nil)
}
