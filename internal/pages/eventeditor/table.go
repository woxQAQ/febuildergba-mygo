package eventeditor

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

func (page *Page) instructionTable(
	draft *draftState,
	rows []event.ScriptInstruction,
) {
	draft.list.Key = func(index int) any {
		return rows[index].ID
	}
	columns := []ui.TableColumn{
		{
			ID:    "address",
			Title: locales.ScriptAddress(),
			Width: 100,
			Fixed: true,
		},
		{
			ID:    "command",
			Title: locales.ScriptCommand(),
		},
		{
			ID:    "operands",
			Title: locales.ScriptOperands(),
		},
	}
	binding.Table(&draft.list, columns, len(rows), func(index, column int) {
		row := rows[index]
		switch column {
		case 0:
			if row.Address == 0 {
				ui.Text("+")
			} else {
				ui.Textf("%08X", row.Address).
					Style(style.Font("monospace"))
			}
		case 1:
			ui.Text(locales.Label(string(row.Op))).
				Style(style.SingleLine(true)).
				Tooltip(locales.Label(string(row.Op)))
		case 2:
			if row.Op == event.ScriptUnknown || row.Op == event.ScriptASM {
				ui.Textf("% X", row.Raw).
					Style(style.SingleLine(true), style.Font("monospace"))
			} else {
				var values []string
				for _, field := range draft.data.Fields(index) {
					value, _ := draft.data.Value(index, field.ID)
					format := "%d"
					if field.Hex && value >= 0 {
						format = "0x%X"
					}
					values = append(values, fmt.Sprintf(format, value))
				}
				ui.Text(strings.Join(values, " · ")).
					Style(style.SingleLine(true), style.FontFeatures("tnum"))
			}
		}
	}).Key("script-instructions").
		Style(style.Grow(1), style.MinHeight(120)).
		Label(locales.ScriptInstructions())
}
