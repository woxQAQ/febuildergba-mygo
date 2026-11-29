package patch

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// textOwner names the text table resource. Rewriting table entries and moving
// the primary pointer stays inside the declarations the text domain owns;
// appended streams are new bytes.
var textOwner = romwrite.Owner{
	Resource: "text",
}

// extendTable grows the text table so the declared highest ID exists. The
// legacy key names a data count without the zero ID, so the table gains one
// entry more than the declared count.
func (s *binPlan) extendTable(
	operation binOperation,
) ([]InstallMove, error) {
	count, err := parseCount(operation.target)
	if err != nil {
		return nil, installDefinitionError(
			s.definition,
			operation.target,
			ErrInstall,
			err,
		)
	}
	installer := s.texts.NewInstaller(s.builder, s.working, textOwner)
	expansion, err := installer.Expand(count + 1)
	if err != nil {
		return nil, err
	}
	s.working = installer.Image()
	if !expansion.Changed() {
		return nil, nil
	}
	return []InstallMove{
		s.appendedMove(expansion.Stream),
		s.appendedMove(expansion.Table),
		{
			Address: expansion.Pointer.Offset,
			Before:  expansion.PointerBefore,
			After:   expansion.Pointer.Data,
			Size:    len(expansion.Pointer.Data),
		},
	}, nil
}

// writeText writes one payload into an existing text ID. Growth is a separate
// operation, so a definition that writes a new ID must expand the table first.
func (s *binPlan) writeText(
	operation binOperation,
) ([]InstallMove, error) {
	id, err := parseCount(operation.target)
	if err != nil || id > 0x7FFF {
		return nil, installDefinitionError(
			s.definition,
			operation.target,
			ErrInstall,
			err,
		)
	}
	payload, err := s.editor.catalog.readPayload(
		s.definition,
		operation.payload,
	)
	if err != nil {
		return nil, err
	}
	installer := s.texts.NewInstaller(s.builder, s.working, textOwner)
	stream, err := installer.Write(
		uint16(id), // #nosec G115 -- the legacy ID range is bounded above.
		installText(s.texts, string(payload)),
	)
	if err != nil {
		return nil, err
	}
	s.working = installer.Image()
	return []InstallMove{
		s.appendedMove(stream.Destination),
		{
			Address: stream.Entry.Offset,
			Before:  stream.Previous,
			After:   stream.Entry.Data,
			Size:    len(stream.Entry.Data),
		},
	}, nil
}

// appendedMove describes one payload this install appended.
func (s *binPlan) appendedMove(region romwrite.Range) InstallMove {
	if region.Start < 0 || region.End > len(s.working) ||
		region.End <= region.Start {
		return InstallMove{
			Appended: true,
		}
	}
	return InstallMove{
		Address:  region.Start,
		After:    s.working[region.Start:region.End],
		Size:     region.End - region.Start,
		Appended: true,
	}
}

// installText converts a legacy payload into the native text language. Known
// FEditorAdv markers become commands, one and two byte hexadecimal markers become
// codes, `[N]` and `[X]` write nothing, and text the language cannot express
// stays literal. A portrait argument spelled as two one-byte markers is merged
// into one code, as the legacy writer stores it.
func installText(format text.Format, content string) string {
	var out strings.Builder
	out.Grow(len(content))
	portrait := false
	for at := 0; at < len(content); {
		switch content[at] {
		case '\\':
			out.WriteString("\\\\")
			at++
			portrait = false
		case '[':
			end := strings.IndexByte(content[at:], ']')
			if end < 0 {
				out.WriteString("\\[")
				at++
				portrait = false
				continue
			}
			name := content[at+1 : at+end]
			width := end + 1
			if code, ok := hexMarker(name); ok {
				if portrait && code <= 0xFF {
					if high, more, ok := hexMarkerAt(content[at+width:]); ok &&
						high <= 0xFF {
						fmt.Fprintf(&out, "[0x%04X]", high<<8|code)
						at += width + more
						portrait = false
						continue
					}
				}
				fmt.Fprintf(&out, "[0x%04X]", code)
				at += width
				portrait = false
				continue
			}
			marker, accepted := format.CommandMarker(name)
			switch {
			case !accepted:
				out.WriteString("\\[")
				out.WriteString(name)
				out.WriteString("]")
				portrait = false
			case marker == "":
				// `[N]` and `[X]` mark untranslated text and write no bytes.
				portrait = false
			default:
				out.WriteString(marker)
				portrait = marker == "[LoadFace]"
			}
			at += width
		default:
			out.WriteByte(content[at])
			at++
			portrait = false
		}
	}
	return out.String()
}

// hexMarker reads the value of a `0x..` marker name with one to four digits.
func hexMarker(name string) (uint16, bool) {
	rest, hex := strings.CutPrefix(name, "0x")
	if !hex || rest == "" || len(rest) > 4 {
		return 0, false
	}
	code, err := strconv.ParseUint(rest, 16, 16)
	if err != nil {
		return 0, false
	}
	return uint16(code), true
}

// hexMarkerAt reads a hexadecimal marker at the start of content and returns its
// value with the number of bytes consumed.
func hexMarkerAt(content string) (code uint16, width int, ok bool) {
	if !strings.HasPrefix(content, "[") {
		return 0, 0, false
	}
	end := strings.IndexByte(content, ']')
	if end < 0 {
		return 0, 0, false
	}
	code, ok = hexMarker(content[1:end])
	if !ok {
		return 0, 0, false
	}
	return code, end + 1, true
}
