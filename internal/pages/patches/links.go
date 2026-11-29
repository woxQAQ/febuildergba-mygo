package patches

import (
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
)

// recordKinds maps the field kinds a STRUCT definition may name to the record table
// they refer to. A kind outside this map has no name to show, and the page falls back
// to the raw value.
var recordKinds = map[string]records.Kind{
	"UNIT":    records.Units,
	"CLASS":   records.Classes,
	"ITEM":    records.Items,
	"CHAPTER": records.Chapters,
}

// links resolves what a field's value names with the editors the session already has:
// text IDs through the text table and record references through the record tables.
// Icons come from the picture editors and are not resolved here.
type links struct{ session *game.Session }

// Label names the value a field of the given kind holds. The boolean reports whether
// the kind was understood, so a caller can tell "no name" from "not a reference".
func (l links) Label(kind string, value uint32) (string, bool) {
	if l.session == nil {
		return "", false
	}
	kind = strings.ToUpper(strings.TrimSpace(kind))
	if kind == "TEXT" {
		text, err := l.session.Texts.Value(uint16(value & 0xFFFF))
		if err != nil {
			return "", true
		}
		return text.Plain, true
	}
	table, ok := recordKinds[kind]
	if !ok {
		return "", false
	}
	for _, recordsTable := range l.session.Records.Tables() {
		if recordsTable.Kind != table {
			continue
		}
		for _, row := range recordsTable.Rows {
			if row.ID == int(value) {
				return row.Name, true
			}
		}
	}
	return "", true
}
