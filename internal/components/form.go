package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
)

// Semantic widths keep short numeric fields compact instead of stretching them
// across wide desktop viewports.
const (
	CompactFieldWidth      float32 = 96
	MediumFieldWidth       float32 = 156
	EntityFieldWidth       float32 = 260
	EntityFieldMaxWidth    float32 = 340
	DefaultFormMaxWidth    float32 = 980
	DefaultSplitBreakpoint float32 = 720
)

// ContentWidth returns the usable logical width of a detail pane after
// subtracting the workspace navigation rail, an optional page sidebar and
// horizontal padding.
func ContentWidth(
	c *ui.Context,
	state *editor.State,
	sidebar, padding float32,
) float32 {
	return max(float32(0), WorkspaceWidth(c, state)-sidebar-padding)
}

// FormMeasure frames a structured form column so it grows smoothly with the
// viewport up to maxWidth (defaulting to DefaultFormMaxWidth when <= 0) without
// overflowing narrow windows.
func FormMeasure(
	c *ui.Context,
	available, maxWidth float32,
) ui.Element {
	if maxWidth <= 0 {
		maxWidth = DefaultFormMaxWidth
	}
	width := available
	if width <= 0 {
		width = maxWidth
	}
	return ui.Column(c).
		Width(min(maxWidth, width)).
		MaxWidthPercent(100).
		MinWidth(0)
}

// FieldColumns computes the number of equal-width columns that fit inside
// available width for cells of at least minCellWidth separated by gap.
func FieldColumns(
	available, minCellWidth, gap float32,
	minCols, maxCols int,
) int {
	if minCols < 1 {
		minCols = 1
	}
	if maxCols < minCols {
		maxCols = minCols
	}
	if minCellWidth <= 0 || available <= 0 {
		return minCols
	}
	cols := int((available + gap) / (minCellWidth + gap))
	return max(minCols, min(maxCols, cols))
}

// FieldGrid lays out form fields in an adaptive equal-track grid that fills
// available width on wide windows and smoothly collapses columns as the
// container narrows. Use FieldFlow instead when fields have compact semantic
// widths (short numbers, coordinates, flags) that should not stretch wide.
func FieldGrid(
	c *ui.Context,
	available, minCellWidth float32,
	maxCols int,
) ui.Element {
	cols := FieldColumns(available, minCellWidth, 12, 1, maxCols)
	return ui.Grid(c).
		Columns(cols).
		GapX(12).
		GapY(10).
		WidthPercent(100).
		MinWidth(0)
}

// FieldFlow lays out fields at their intrinsic semantic widths in a wrapping
// horizontal flow so short numbers, flags and entity pickers stay compact on
// wide monitors while wrapping cleanly on narrow viewports.
func FieldFlow(c *ui.Context) ui.Element {
	return ui.Row(c).
		WidthPercent(100).
		MinWidth(0).
		Wrap().
		Gap(12).
		AlignItems(ui.End)
}

// FieldCell renders a standard vertical form field (caption label above,
// fluid control below) with optional contextual help on the label.
func FieldCell(
	c *ui.Context,
	label, help string,
	content func(),
) ui.Element {
	return ui.Column(c).
		Gap(4).
		MinWidth(0).
		Children(func() {
			if label != "" {
				text := ui.Text(c, label).
					FontSize(FontCaption).
					TextColor(c.Theme().TextMuted).
					SingleLine().
					MinWidth(0)
				if help != "" {
					text.Tooltip(help)
				}
			}
			if content != nil {
				content()
			}
		})
}

// FluidMatrix renders a proportional data matrix that stretches smoothly up to
// maxWidth (when > 0) and scrolls horizontally only when narrower than
// minWidth. Capping maxWidth prevents short numeric columns from stretching
// into absurdly wide inputs on large desktop displays.
func FluidMatrix(
	c *ui.Context,
	available, minWidth, maxWidth float32,
	tracks []ui.Track,
	content func(),
) ui.Element {
	viewWidth := max(float32(0), available)
	if maxWidth > 0 && viewWidth > maxWidth {
		viewWidth = maxWidth
	}
	gridWidth := max(viewWidth, minWidth)
	return ui.ScrollHorizontal(c).
		Width(viewWidth).
		MaxWidthPercent(100).
		Children(func() {
			ui.Grid(c).
				Width(gridWidth).
				ColumnTracks(tracks...).
				GapX(6).
				GapY(4).
				AlignItems(ui.Center).
				Children(content)
		})
}

// ToolbarDivider renders a quiet 1px vertical separator between toolbar groups.
func ToolbarDivider(c *ui.Context) ui.Element {
	return ui.Box(c).
		Width(1).
		Height(18).
		Background(c.Theme().Border).
		Shrink(0)
}

// CanvasToolbar combines related canvas controls (tone, tools, grid, history,
// zoom) into a single horizontal bar with subtle dividers between groups
// instead of stacking multiple single-purpose rows above a canvas.
func CanvasToolbar(c *ui.Context, groups ...func()) ui.Element {
	return ui.Row(c).
		WidthPercent(100).
		MinWidth(0).
		Wrap().
		Gap(8).
		AlignItems(ui.Center).
		Children(func() {
			rendered := 0
			for index, group := range groups {
				if group == nil {
					continue
				}
				if rendered > 0 {
					ToolbarDivider(c.Key(index))
				}
				ui.Row(c.Key(struct {
					g int
				}{index})).
					Gap(6).
					AlignItems(ui.Center).
					Shrink(0).
					Children(group)
				rendered++
			}
		})
}

// SplitPaneOptions configures an adaptive two-pane layout that places primary
// beside secondary when space permits and stacks them vertically below
// Breakpoint.
type SplitPaneOptions struct {
	// Breakpoint is the minimum available width for side-by-side placement.
	// Defaults to DefaultSplitBreakpoint when <= 0.
	Breakpoint float32
	// PrimaryWidth sets a fixed primary pane width in side-by-side mode.
	// When <= 0 and SecondaryWidth <= 0, PrimaryRatio is used instead.
	PrimaryWidth float32
	// SecondaryWidth sets a fixed secondary pane width in side-by-side mode
	// while the primary pane takes the remaining width (Grow(1)).
	SecondaryWidth float32
	// PrimaryRatio sets the primary pane's share of available width in
	// side-by-side mode when both PrimaryWidth and SecondaryWidth are <= 0
	// (default 0.45).
	PrimaryRatio float32
	// PrimaryMinWidth clamps proportional primary widths in side-by-side mode.
	PrimaryMinWidth float32
	// PrimaryMaxWidth caps proportional primary widths when > 0.
	PrimaryMaxWidth float32
	// SecondaryMinWidth ensures the secondary pane keeps at least this width
	// in side-by-side mode; if both minimums plus Gap exceed available width,
	// SplitPane stacks vertically.
	SecondaryMinWidth float32
	// Gap between panes (default 16).
	Gap float32
	// FillHeight stretches both panes to fill the parent height in side-by-side
	// mode (for independently scrolling panes like asset previews + user lists).
	FillHeight bool
	// NoGap sets Gap to 0 when panes share a dividing border instead of spacing.
	NoGap bool
}

// SplitPane lays out a primary visual pane and a secondary control/detail pane.
// When available width is at least the effective breakpoint, panes sit side by
// side with exact computed widths passed to each builder; on narrow viewports
// they stack vertically so both panes receive full width without forcing outer
// horizontal scrollbars.
func SplitPane(
	c *ui.Context,
	available float32,
	opts SplitPaneOptions,
	primary, secondary func(width float32),
) ui.Element {
	gap := opts.Gap
	if opts.NoGap {
		gap = 0
	} else if gap <= 0 {
		gap = 16
	}
	breakpoint := opts.Breakpoint
	if breakpoint <= 0 {
		breakpoint = DefaultSplitBreakpoint
	}
	minPrimary := opts.PrimaryMinWidth
	if opts.PrimaryWidth > 0 {
		minPrimary = opts.PrimaryWidth
	}
	minSecondary := opts.SecondaryMinWidth
	if opts.SecondaryWidth > 0 {
		minSecondary = opts.SecondaryWidth
	}
	effectiveBreakpoint := max(
		breakpoint,
		minPrimary+minSecondary+gap,
	)
	wide := available >= effectiveBreakpoint
	if !wide {
		col := ui.Column(c).
			WidthPercent(100).
			MinWidth(0).
			Gap(gap)
		if opts.FillHeight {
			col.Fill()
		}
		return col.Children(func() {
			pri := ui.Column(c.Key("primary")).
				WidthPercent(100).
				MinWidth(0).
				Gap(8)
			if opts.FillHeight {
				pri.Basis(180).Grow(1).MinHeight(0)
			}
			pri.Children(func() {
				if primary != nil {
					primary(available)
				}
			})
			sec := ui.Column(c.Key("secondary")).
				WidthPercent(100).
				MinWidth(0).
				Gap(10)
			if opts.FillHeight {
				sec.Basis(200).Grow(2).MinHeight(0)
			}
			sec.Children(func() {
				if secondary != nil {
					secondary(available)
				}
			})
		})
	}

	var primaryW, secondaryW float32
	fixedSecondary := opts.SecondaryWidth > 0 && opts.PrimaryWidth <= 0
	if fixedSecondary {
		secondaryW = opts.SecondaryWidth
		primaryW = max(float32(0), available-gap-secondaryW)
	} else if opts.PrimaryWidth > 0 {
		primaryW = opts.PrimaryWidth
		secondaryW = max(float32(0), available-gap-primaryW)
	} else {
		ratio := opts.PrimaryRatio
		if ratio <= 0 || ratio >= 1 {
			ratio = 0.45
		}
		primaryW = (available - gap) * ratio
		if opts.PrimaryMinWidth > 0 {
			primaryW = max(opts.PrimaryMinWidth, primaryW)
		}
		if opts.PrimaryMaxWidth > 0 {
			primaryW = min(opts.PrimaryMaxWidth, primaryW)
		}
		if opts.SecondaryMinWidth > 0 {
			primaryW = min(primaryW, max(0, available-gap-opts.SecondaryMinWidth))
		}
		secondaryW = max(float32(0), available-gap-primaryW)
	}

	align := ui.Start
	if opts.FillHeight {
		align = ui.Stretch
	}
	row := ui.Row(c).
		WidthPercent(100).
		MinWidth(0).
		Gap(gap).
		AlignItems(align)
	if opts.FillHeight {
		row.Fill()
	}
	return row.Children(func() {
		pri := ui.Column(c.Key("primary")).
			MinWidth(0).
			Gap(8)
		if fixedSecondary {
			pri.Grow(1)
		} else {
			pri.Width(primaryW).Shrink(0)
		}
		if opts.FillHeight {
			pri.MinHeight(0)
		}
		pri.Children(func() {
			if primary != nil {
				primary(primaryW)
			}
		})
		sec := ui.Column(c.Key("secondary")).
			MinWidth(0).
			Gap(10)
		if fixedSecondary {
			sec.Width(secondaryW).Shrink(0)
		} else {
			sec.Grow(1)
		}
		if opts.FillHeight {
			sec.MinHeight(0)
		}
		sec.Children(func() {
			if secondary != nil {
				secondary(secondaryW)
			}
		})
	})
}
