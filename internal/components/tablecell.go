package components

import (
	"github.com/egoist/mygo/ui"
)

// TableCell renders one cell or list row: a single line, with its whole text as the
// tooltip. A row is laid out at the height the container gives it, so a cell that wraps
// is cut off; naming the rule once keeps every table from having to remember it.
func TableCell(c *ui.Context, text string) ui.Element {
	return ui.Text(c, text).SingleLine().Tooltip(text)
}

// TableCellMuted is TableCell in the muted color, for rows that are present but carry no
// data the operator can act on.
func TableCellMuted(c *ui.Context, text string) ui.Element {
	return TableCell(c, text).TextColor(c.Theme().TextMuted)
}

// TableCellNumber is TableCell for a figure, tabular so digits line up down the column.
func TableCellNumber(c *ui.Context, text string) ui.Element {
	return TableCell(c, text).FontFeatures("tnum")
}
