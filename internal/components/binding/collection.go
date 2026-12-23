package binding

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Cursor translates a filtered row position used by the page into the
// stable record key used by a native collection. A pending reveal also
// works before the target page mounts.
type Cursor struct {
	Selected   *int
	Key        func(int) any
	Label      func(int) string
	Header     func(int) bool
	Selection  *ui.Set[any]
	FollowEnd  bool
	Sort       *ui.SortOrder
	Layout     *ui.TableLayout
	Reorder    func(rows []int, to int)
	OnActivate func(int)
	CellMenu   func(m *ui.Menu, row, col int)
	scroll     *ui.ScrollState
	reveal     func(*ui.ListElement[int, any])
	gridReveal func(*ui.GridElement[int, any])
}

func (c *Cursor) ScrollTo(row int, align style.Alignment) {
	c.reveal = func(rows *ui.ListElement[int, any]) { rows.ScrollTo(row, align) }
	c.gridReveal = func(grid *ui.GridElement[int, any]) { grid.ScrollTo(row, align) }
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
	if c != nil {
		if c.Selection != nil {
			table.SelectMany(c.Selection)
		}
		if c.Sort != nil {
			order := ui.NewSignal(*c.Sort)
			table.Sort(order)
			ui.Watch(order.Get, func(next, _ ui.SortOrder) {
				if next != *c.Sort {
					*c.Sort = next
					Changed()
				}
			})
		}
		if c.Layout != nil {
			layout := ui.NewSignalFunc(*c.Layout, ui.TableLayout.Equal)
			table.Columns(layout)
			ui.WatchFunc(
				layout.Get,
				func(next, _ ui.TableLayout) {
					if !next.Equal(*c.Layout) {
						*c.Layout = next
					}
				},
				ui.TableLayout.Equal,
			)
		}
		if c.Reorder != nil {
			reorder := c.Reorder
			table.Reorder(func(rows []int, to int) {
				reorder(rows, to)
				Changed()
			})
		}
		if c.OnActivate != nil {
			activate := c.OnActivate
			table.OnActivate(func(row int) {
				activate(row)
				Changed()
			})
		}
		if c.CellMenu != nil {
			menu := c.CellMenu
			table.CellMenu(func(m *ui.Menu, row, col int) {
				menu(m, row, col)
			})
		}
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
	if c != nil {
		if c.Selection != nil {
			list.SelectMany(c.Selection)
		}
		if c.Reorder != nil {
			reorder := c.Reorder
			list.Reorder(func(rows []int, to int) {
				reorder(rows, to)
				Changed()
			})
		}
		if c.OnActivate != nil {
			activate := c.OnActivate
			list.OnActivate(func(item int) {
				activate(item)
				Changed()
			})
		}
	}
	c.attach(list.Element, list, count, key)
	return list.Element
}

// ReorderIndex converts a single-row drag-reorder callback (moved before index
// to) into a source/destination swap index pair suitable for domain Move APIs.
func ReorderIndex(rows []int, to, count int) (from, dst int, ok bool) {
	if len(rows) != 1 || count <= 1 {
		return 0, 0, false
	}
	from = rows[0]
	if from < 0 || from >= count || to < 0 || to > count {
		return 0, 0, false
	}
	dst = to
	if from < to {
		dst = to - 1
	}
	if dst < 0 || dst >= count || dst == from {
		return 0, 0, false
	}
	return from, dst, true
}

// Grid mounts a virtualized ui.GridView bound to Cursor's selection, scroll,
// activation and reorder callbacks.
func Grid(
	c *Cursor,
	count int,
	minWidth, height float32,
	cell func(int, ui.ListRow),
) ui.Element {
	items, key := c.items(count)
	grid := ui.GridView(items, key, cell).CellSize(minWidth, height)
	if c != nil {
		if c.scroll == nil {
			c.scroll = ui.NewScrollState()
		}
		grid.TrackScroll(c.scroll)
		if c.Label != nil {
			grid.ItemLabel(c.Label)
		}
		if c.Selection != nil {
			grid.SelectMany(c.Selection)
		}
		if dst := c.Selected; dst != nil {
			var id any
			if *dst >= 0 && *dst < count {
				id = key(*dst)
			}
			selected := ui.NewSignal(id)
			grid.Select(selected)
			grid.OnChange(func() {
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
		if c.Reorder != nil {
			reorder := c.Reorder
			grid.Reorder(func(rows []int, to int) {
				reorder(rows, to)
				Changed()
			})
		}
		if c.OnActivate != nil {
			activate := c.OnActivate
			grid.OnActivate(func(item int) {
				activate(item)
				Changed()
			})
		}
		if c.gridReveal != nil {
			c.gridReveal(grid)
			c.gridReveal = nil
		}
	}
	return grid.Element
}
