package patches

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game"
	"github.com/woxQAQ/febuildergba-mygo/game/graphics"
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

// thumbKinds maps the field kinds that name a picture this build can render to the
// picture editor that owns it.
var thumbKinds = map[string]graphics.Kind{
	"ITEM":     graphics.ItemIcon,
	"ITEMICON": graphics.ItemIcon,
	"PORTRAIT": graphics.Portrait,
	"FACE":     graphics.Portrait,
}

// links resolves what a field's value names with the editors the session already has:
// text IDs through the text table and record references through the record tables.
// Icons come from the picture editors and are not resolved here.
type links struct {
	session *game.Session
}

// Thumbnail renders the picture a field's value names, for the kinds this build can
// draw. A kind without a picture, or a value that does not decode, has none.
func (l links) Thumbnail(kind string, value uint32) *ui.Bitmap {
	if l.session == nil {
		return nil
	}
	pictureKind, ok := thumbKinds[strings.ToUpper(strings.TrimSpace(kind))]
	if !ok {
		return nil
	}
	preview, err := l.session.Images.Preview(graphics.Ref{
		Kind: pictureKind,
		ID:   int(value),
	})
	if err != nil || preview.Image == nil {
		return nil
	}
	bitmap := ui.NewBitmap(preview.Image)
	bitmap.Pixelated()
	return bitmap
}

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
