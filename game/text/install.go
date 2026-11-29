package text

import (
	"bytes"
	"encoding/binary"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// maxTableCount bounds a text table: entries above it are outside the readable
// ID range, so an expansion stops at the same limit.
const maxTableCount = 0x7FFF

// Expansion records one accepted table growth: the appended table, the shared
// empty stream its added entries point at, and the rewritten primary pointer with
// the word it replaced.
type Expansion struct {
	Table         romwrite.Range
	Stream        romwrite.Range
	Pointer       rom.Change
	PointerBefore []byte
}

// Changed reports whether the expansion wrote bytes.
func (e Expansion) Changed() bool {
	return e.Table != (romwrite.Range{})
}

// Stream records one accepted text-ID write: the entry word with the word it
// replaced, and the appended stream.
type Stream struct {
	Entry       rom.Change
	Previous    []byte
	Destination romwrite.Range
}

// Installer plans text operations for an installer against one accumulated
// image and records every accepted write in the caller's builder. Each call
// mirrors its bytes into Image, so the next operation reads the result: a moved
// table, a new ID or an earlier payload. Callers pass the builder's source with
// all previously accepted operations applied. A rejected call leaves the plan
// unusable, so the caller must discard the whole install instead of applying it.
type Installer struct {
	format  Format
	builder *romwrite.Builder
	owner   romwrite.Owner
	image   []byte
}

// NewInstaller binds one installer step to the caller's builder and image. The
// owner names the resource whose declarations authorize rewriting table bytes;
// appended streams are new bytes and need no declaration.
func (f Format) NewInstaller(
	builder *romwrite.Builder,
	image []byte,
	owner romwrite.Owner,
) *Installer {
	return &Installer{
		format:  f,
		builder: builder,
		owner:   owner,
		image:   image,
	}
}

// Image returns the accumulated image after the accepted operations.
func (i *Installer) Image() []byte {
	return i.image
}

// Expand grows the primary pointer table so IDs below count exist. Added entries
// share one empty stream encoded with this ROM's own code tree, so every new ID
// reads as empty text. The old table keeps its bytes and only the primary
// pointer moves; independent references to the old extent keep their contents.
func (i *Installer) Expand(count int) (result Expansion, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.expand_text_table",
			fault.Context{
				Resource: Resource,
			},
		)
	}()
	table, err := i.format.Table(i.image)
	if err != nil {
		return Expansion{}, err
	}
	if table.Recovered || count > maxTableCount {
		return Expansion{}, ErrText
	}
	if count <= table.Count {
		return Expansion{}, nil
	}
	empty, err := i.format.encodeTextUnits(i.image, table.Address, nil, false)
	if err != nil {
		return Expansion{}, err
	}
	stream, err := i.builder.Append(empty)
	if err != nil {
		return Expansion{}, err
	}
	i.mirror(stream, empty)
	content := make([]byte, count*4)
	copy(content, i.image[table.Address:table.Address+table.Count*4])
	emptyPointer := pointerWord(stream)
	for at := table.Count * 4; at < len(content); at += 4 {
		binary.LittleEndian.PutUint32(content[at:], emptyPointer)
	}
	destination, err := i.builder.Append(content)
	if err != nil {
		return Expansion{}, err
	}
	i.mirror(destination, content)
	previous := wordAt(i.image, i.format.Pointer)
	pointer := rom.Change{
		Offset: i.format.Pointer,
		Data:   binary.LittleEndian.AppendUint32(nil, pointerWord(destination)),
	}
	if err = i.builder.Patch(
		i.owner,
		pointer.Offset,
		pointer.Data,
	); err != nil {
		return Expansion{}, err
	}
	i.apply(pointer)
	return Expansion{
		Table: romwrite.Range{
			Start: destination,
			End:   destination + len(content),
		},
		Stream: romwrite.Range{
			Start: stream,
			End:   stream + len(empty),
		},
		Pointer:       pointer,
		PointerBefore: previous,
	}, nil
}

// Write encodes one ID's content and repoints its entry. The ID must exist in
// the current primary table; growth is a separate step. Payload codes this
// format cannot name are written as the bytes they declare. The accepted bytes
// are read back and must decode to the same content.
func (i *Installer) Write(
	id uint16,
	content string,
) (result Stream, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.install_text",
			fault.Context{
				Resource:   Resource,
				ResourceID: new(int(id)),
			},
		)
	}()
	table, err := i.format.Table(i.image)
	if err != nil {
		return Stream{}, err
	}
	if table.Recovered || id == 0 || int(id) >= table.Count {
		return Stream{}, ErrText
	}
	entry := table.Address + int(id)*4
	value, err := i.format.parseDescription(content, true)
	if err != nil {
		return Stream{}, err
	}
	stream, flag, err := i.format.streamFor(i.image, entry, value.units)
	if err != nil {
		return Stream{}, err
	}
	destination, err := i.builder.Append(stream)
	if err != nil {
		return Stream{}, err
	}
	i.mirror(destination, stream)
	previous := wordAt(i.image, entry)
	word := rom.Change{
		Offset: entry,
		Data: binary.LittleEndian.AppendUint32(nil,
			pointerWord(destination)|flag),
	}
	if err = i.builder.Patch(i.owner, word.Offset, word.Data); err != nil {
		return Stream{}, err
	}
	i.apply(word)
	decoded, err := i.format.Read(i.image, id)
	if err != nil {
		return Stream{}, err
	}
	if decoded.Content != value.Content {
		return Stream{}, fault.New(
			ErrTextEncoding,
			"game.verify_text",
			fault.Context{
				Resource:   Resource,
				ResourceID: new(int(id)),
			},
			nil,
		)
	}
	return Stream{
		Entry:    word,
		Previous: previous,
		Destination: romwrite.Range{
			Start: destination,
			End:   destination + len(stream),
		},
	}, nil
}

// mirror copies an appended payload into the accumulated image, filling the
// alignment gap with FF like a document resize.
func (i *Installer) mirror(destination int, content []byte) {
	if size := destination + len(content); size > len(i.image) {
		i.image = append(
			i.image,
			bytes.Repeat([]byte{
				0xFF,
			}, size-len(i.image))...)
	}
	copy(i.image[destination:], content)
}

// apply mirrors an in-place table write.
func (i *Installer) apply(change rom.Change) {
	copy(i.image[change.Offset:], change.Data)
}

// wordAt copies the four bytes at site, or nothing when the site is outside the
// image.
func wordAt(image []byte, site int) []byte {
	if site < 0 || site+4 > len(image) {
		return nil
	}
	return append([]byte(nil), image[site:site+4]...)
}

// pointerWord converts a file offset to its GBA pointer, matching the document's
// offset semantics.
func pointerWord(offset int) uint32 {
	return uint32(
		0x08000000 + offset,
	) // #nosec G115 -- offsets stay below 32 MiB.
}
