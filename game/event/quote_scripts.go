package event

import (
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// QuoteScripts selects native battle and defeat script roots independently of
// chapter and world-map contexts.
const QuoteScripts = -2

func (s *Editor) QuoteScriptsAvailable() bool {
	return s.source.QuoteScripts != nil
}

func (s *Editor) quoteScriptIndex(format Format) (scriptIndex, error) {
	if !s.QuoteScriptsAvailable() {
		return scriptIndex{}, edit.ErrField
	}
	entries, complete := s.source.QuoteScripts(s.image.Data)
	for i, entry := range entries {
		if entry.Err != nil {
			continue
		}
		parsed := scriptEntry(
			s.image.Data,
			QuoteScripts,
			entry.Pointer,
			entry.Source,
		)
		parsed.Record = entry.Record
		entries[i] = parsed
	}
	result := format.indexScripts(s.image.Data, entries)
	result.partial = result.partial || !complete
	return result, nil
}

// QuoteClaims declares decoded instruction bytes and hosted entry sites for
// independently cataloged battle and defeat scripts, so parameter and
// structural writes share the ordinary event-script ownership. Record entry
// sites are hosted by their quote table; discovered call sites are hosted by
// the script code.
func (f Format) QuoteClaims(
	data []byte,
	entries []ScriptEntry,
) []romwrite.Claim {
	var claims []romwrite.Claim
	for i, entry := range entries {
		if entry.Err != nil {
			continue
		}
		parsed := scriptEntry(data, QuoteScripts, entry.Pointer, entry.Source)
		parsed.Record = entry.Record
		entries[i] = parsed
	}
	index := f.indexScripts(data, entries)
	for _, entry := range index.entries {
		if entry.Address >= 0xC0 && gba.Within(data, entry.Address, 4) {
			claims = append(
				claims,
				romwrite.Claim{
					Start: entry.Address,
					End:   entry.Address + 4,
					Owner: ScriptCodeOwner(),
				},
			)
		}
		if entry.Err != nil || entry.Pointer < 0xC0 ||
			!gba.Within(data, entry.Pointer, 4) {
			continue
		}
		host := ScriptCodeOwner()
		if entry.Source != "script_call_entry" {
			host = romwrite.Owner{
				Resource: entry.Source,
			}
		}
		claims = append(
			claims,
			romwrite.Claim{
				Start: entry.Pointer,
				End:   entry.Pointer + 4,
				Owner: ScriptOwner(entry.Pointer),
				Host:  host,
				Site:  true,
			},
		)
	}
	for _, program := range index.programs {
		for _, row := range program.rows {
			claims = append(
				claims,
				romwrite.Claim{
					Start: row.instruction.Address,
					End:   row.instruction.Address + len(row.instruction.Raw),
					Owner: ScriptCodeOwner(),
				},
			)
		}
	}
	return claims
}
