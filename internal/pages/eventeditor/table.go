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
	canEdit := !page.state.Busy &&
		draft.data.Current(page.state.Session.Events) &&
		draft.data.Relocatable()
	if canEdit {
		draft.list.Reorder = func(moved []int, to int) {
			from, dst, ok := binding.ReorderIndex(moved, to, len(rows))
			if !ok {
				return
			}
			page.state.SetErr(draft.data.Move(from, dst))
			if page.state.Err == nil {
				draft.structuralChanged(dst)
			}
		}
	} else {
		draft.list.Reorder = nil
	}
	draft.list.CellMenu = func(menu *ui.Menu, rowIdx, _ int) {
		if rowIdx < 0 || rowIdx >= len(rows) {
			return
		}
		row := rows[rowIdx]
		if row.Address > 0 {
			menu.Item(locales.CopyAddress()).OnClick(func() {
				binding.Copy(fmt.Sprintf("0x%08X", row.Address), locales.ToastCopied())
			})
		}
		if canEdit {
			if row.Address > 0 {
				menu.Separator()
			}
			menu.Item(locales.ScriptCopy()).OnClick(binding.Action(func() {
				page.state.SetErr(draft.data.Duplicate(rowIdx))
				if page.state.Err == nil {
					draft.structuralChanged(rowIdx + 1)
				}
			}))
			menu.Item(locales.ScriptDelete()).OnClick(binding.Action(func() {
				page.state.SetErr(draft.data.Remove(rowIdx))
				if page.state.Err == nil {
					draft.structuralChanged(max(0, rowIdx-1))
				}
			}))
		}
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
