package binding

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Cursor translates a filtered row position used by the page into the
// stable record key used by a native collection. A pending reveal also
// works before the target page mounts.
type Cursor struct {
	Selected  *int
	Key       func(int) any
	Label     func(int) string
	Header    func(int) bool
	Selection *ui.Set[any]
	FollowEnd bool
	scroll    *ui.ScrollState
	reveal    func(*ui.ListElement[int, any])
}

func (c *Cursor) ScrollTo(row int, align style.Alignment) {
	c.reveal = func(rows *ui.ListElement[int, any]) { rows.ScrollTo(row, align) }
}
func (c *Cursor) ScrollIntoView(row int) { c.ScrollTo(row, style.Center) }
func (c *Cursor) ScrollToEnd() {
	c.reveal = func(rows *ui.ListElement[int, any]) { rows.ScrollToEnd() }
}

func Scroll(place **ui.ScrollState) *ui.ScrollState {
	if *place == nil {
		*place = ui.NewScrollState()
	}
	return *place
}

func (c *Cursor) items(count int) ([]int, func(int) any) {
	indices := make([]int, count)
	for i := range indices {
		indices[i] = i
	}
	if c != nil && c.Key != nil {
		return indices, c.Key
	}
	return indices, func(i int) any { return i }
}

func (c *Cursor) attach(
	owner ui.Element,
	rows *ui.ListElement[int, any],
	count int,
	key func(int) any,
) {
	if c == nil {
		return
	}
	if c.scroll == nil {
		c.scroll = ui.NewScrollState()
	}
	rows.TrackScroll(c.scroll)
	if c.Header != nil {
		rows.Header(c.Header)
	}
	if c.Label != nil {
		rows.RowLabel(c.Label)
	}
	if c.FollowEnd {
		rows.FollowEnd()
	}

	if dst := c.Selected; dst != nil {
		var id any
		if *dst >= 0 && *dst < count {
			id = key(*dst)
		}
		selected := ui.NewSignal(id)
		rows.Select(selected)
		owner.OnChange(func() {
			id := selected.Peek()
			*dst = -1
			for i := range count {
				if key(i) == id {
					*dst = i
					break
				}
			}
			Changed()
		})
	}
	if c.reveal != nil {
		c.reveal(rows)
		c.reveal = nil
	}
}

func Table(
	c *Cursor,
	columns []ui.TableColumn,
	count int,
	cell func(int, int),
) ui.Element {
	items, key := c.items(count)
	// Portraits and two-line entries can be taller than the table header.
	// Measure each row so selection and scrolling cover its whole content.
	table := ui.Table(items, key, columns, cell).RowHeight(0)
	if c != nil && c.Selection != nil {
		table.SelectMany(c.Selection)
	}
	c.attach(table.Element, table.Rows, count, key)
	return table.Element
}

func List(c *Cursor, count int, row func(int)) ui.Element {
	return Rows(c, count, func(i int, _ ui.ListRow) { row(i) })
}

func Rows(c *Cursor, count int, row func(int, ui.ListRow)) ui.Element {
	items, key := c.items(count)
	list := ui.List(items, key, row)
	if c != nil && c.Selection != nil {
		list.SelectMany(c.Selection)
	}
	c.attach(list.Element, list, count, key)
	return list.Element
}
