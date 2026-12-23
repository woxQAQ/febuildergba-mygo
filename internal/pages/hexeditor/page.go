// Package hexeditor owns the byte editor and its revision-bound draft.
package hexeditor

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	myeditor "github.com/egoist/mygo/ui/editor"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/icons"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

const rawViewLimit = 4096

var (
	errInvalidHex = fault.Code{
		ID:   "input.invalid_hex",
		Kind: fault.InvalidInput,
	}
	errRawLength = fault.Code{
		ID:   "input.raw_length",
		Kind: fault.InvalidInput,
	}
	errRawReadFirst = fault.Code{
		ID:   "input.raw_read_first",
		Kind: fault.Conflict,
	}
)

type rawDraft struct {
	address    string
	length     string
	original   string
	text       string
	region     *edit.Region
	generation uint64
	err        error
}

func formatHex(data []byte) string {
	var text strings.Builder
	for i, b := range data {
		if i > 0 {
			if i%16 == 0 {
				text.WriteByte('\n')
			} else {
				text.WriteByte(' ')
			}
		}
		fmt.Fprintf(&text, "%02X", b)
	}
	return text.String()
}

func decodeHex(text string, length int) ([]byte, error) {
	compact := strings.Join(strings.Fields(text), "")
	if len(compact) != length*2 {
		return nil, errInvalidHex
	}
	data, err := hex.DecodeString(compact)
	if err != nil {
		return nil, fault.New(
			errInvalidHex,
			"input.decode_hex",
			fault.Context{},
			err,
		)
	}
	return data, nil
}

func (a *Page) rawRange() (int, int, error) {
	address, err := input.ParseAddress(a.raw.address)
	if err != nil {
		return 0, 0, err
	}
	length, err := input.ParseInteger(a.raw.length)
	if err != nil || length < 1 || length > rawViewLimit {
		return 0, 0, fault.New(
			errRawLength,
			"input.raw_length",
			fault.Context{
				Value: new(length),
				Bounds: &fault.Bounds{
					Min: 1,
					Max: rawViewLimit,
				},
			},
			err,
		)
	}
	return address, int(length), nil
}

func (a *Page) readRaw() {
	if a.state.Busy || a.state.Session == nil {
		return
	}
	address, length, err := a.rawRange()
	if err != nil {
		a.raw.err = err
		return
	}
	region, err := a.state.Session.Bytes.Read(address, length)
	if err != nil {
		a.raw.err = err
		return
	}
	a.raw.region = region
	a.raw.generation++
	a.raw.original = formatHex(region.Bytes())
	a.raw.text = a.raw.original
	a.raw.err = nil
	a.refresh()
}

func (a *Page) applyRaw() {
	if a.state.Busy || a.state.Session == nil || a.raw.region == nil {
		return
	}
	address, length, err := a.rawRange()
	if err != nil {
		a.raw.err = err
		return
	}
	if address != a.raw.region.Address() ||
		length != len(a.raw.region.Bytes()) {
		a.raw.err = errRawReadFirst
		return
	}
	data, err := decodeHex(a.raw.text, length)
	if err != nil {
		a.raw.err = err
		return
	}
	if err := a.state.ApplyDraft(
		func() error {
			return a.state.Session.Bytes.Apply(a.raw.region, data)
		},
	); err != nil {
		a.raw.err = err
		return
	}

	a.readRaw()
}

func (a *Page) Open(address, length int) {
	a.raw.address = fmt.Sprintf("%08X", address)
	a.raw.length = strconv.Itoa(length)
	a.readRaw()
}

func (a *Page) View() {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ui.Column().
		Key("hex-editor").
		Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0)).
		Children(func() {
			ui.Row().Key("hex-tools").
				Style(style.Wrap(true), style.Gap(12), style.Padding(8, 14), style.Align(style.End), style.Background(components.ChromeSurface(t)), style.BorderColor(style.Palette.Border), style.NoShrink(true), style.BorderWidth(0, 0, 1, 0)).
				Children(func() {
					components.FieldCell(locales.RomAddress(), "", func() {
						components.TextDraft(
							a.state,
							binding.Text(&a.raw.address, ui.TextInput).
								OnSubmit(binding.Action(a.readRaw)).
								Style(style.Width(176), style.MaxWidth(style.Percent(
									100,
								)), style.Font("monospace"), style.FontFeatures("tnum")).
								Label(locales.RomAddress()).
								Disabled(a.state.Busy),
						)
					})
					components.FieldCell(locales.ByteCount(), "", func() {
						components.TextDraft(
							a.state,
							binding.Text(&a.raw.length, ui.TextInput).
								OnSubmit(binding.Action(a.readRaw)).
								Style(style.Width(96), style.MaxWidth(style.Percent(
									100,
								)), style.FontFeatures("tnum"), style.TextAlign(style.End)).
								Label(locales.ByteCount()).
								Disabled(a.state.Busy),
						)
					})
					ui.Button(locales.ReadBytes()).
						Disabled(a.state.Busy).
						OnClick(binding.Action(a.readRaw))
					ui.Box().Style(style.Grow(1))
					if a.raw.region != nil {
						components.ActionButton(icons.Lucide.Search(), locales.FindInPage()).
							Disabled(a.state.Busy).
							OnClick(func() {
								a.findOpen.Set(true)
							})
						binding.Segmented(&a.viewMode, locales.HexEditView(), locales.HexDiffView()).
							Key("hex-view-mode").
							Disabled(a.state.Busy)
					}
					components.HelpButton(
						locales.HexEditor(),
						locales.HexScope(),
					)
				})
			if a.raw.region != nil {
				ui.Shortcut(ui.Cmd, ui.KeyF, func() {
					a.findOpen.Set(true)
				})
				ui.FindBar(
					a.findOpen,
					a.findQuery,
					func() int {
						return len(hexMatches(a.raw.text, a.findQuery.Get()))
					},
					a.findCurrent,
				)
			}
			ui.Column().
				Key("hex-body").
				Style(style.Grow(1), style.MinHeight(0), style.Padding(14), style.Gap(10)).
				Children(func() {
					components.InlineError(a.raw.err)
					if a.raw.region == nil {
						components.EmptyPane(locales.RawReadFirst())
						return
					}
					original := a.raw.region.Bytes()
					replacement, err := decodeHex(a.raw.text, len(original))
					changed := 0
					if err == nil {
						for i, b := range replacement {
							if b != original[i] {
								changed++
							}
						}
					}
					address, length, rangeErr := a.rawRange()
					moved := rangeErr != nil ||
						address != a.raw.region.Address() ||
						length != len(original)
					stale := a.raw.region.Revision() != a.state.Session.Document.State().Revision
					if stale {
						components.StaleBanner(locales.RawStale())
					} else if moved {
						ui.Text(locales.RawReadFirst()).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
					}
					ui.Textf("0x%08X – 0x%08X", a.raw.region.Address(), a.raw.region.Address()+len(original)-1).
						Style(style.Font("monospace"), style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted)).
						Selectable()
					if a.viewMode == 1 {
						diff := a.diffFor(a.raw.original, a.raw.text)
						if c.Size().Peek().Width >= 820 {
							diff.Layout = myeditor.DiffSplit
						} else {
							diff.Layout = myeditor.DiffUnified
						}
						myeditor.DiffView(diff).
							Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(140))
					} else {
						ui.Row().
							Style(style.Grow(1), style.MinHeight(120), style.Gap(14), style.Align(style.Stretch)).
							Children(func() {
								ui.Column().
									Key("original").
									Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Gap(6)).
									Children(func() {
										caption := ui.Text(locales.OriginalBytes()).
											Style(style.FontSize(components.FontCaption), style.FontWeight(600), style.TextColor(style.Palette.TextMuted))
										binding.Text(&a.raw.original, ui.TextArea).
											Key(a.raw.generation).
											ReadOnly(true).
											Style(style.Font("monospace"), style.Grow(1), style.MinHeight(0)).
											LabelledBy(caption)
									})
								ui.Column().
									Key("replacement").
									Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Gap(6)).
									Children(func() {
										caption := ui.Text(locales.EditedBytes()).
											Style(style.FontSize(components.FontCaption), style.FontWeight(600), style.TextColor(style.Palette.TextMuted))
										textArea := binding.Text(&a.raw.text, ui.TextArea)
										edited := textArea.
											Key(a.raw.generation).
											Style(style.Font("monospace"), style.Grow(1), style.MinHeight(0)).
											Disabled(a.state.Busy).
											LabelledBy(caption)
										components.TextDraft(a.state, edited)
										ui.Watch(
											func() [2]int {
												if !a.findOpen.Get() {
													return [2]int{-1, -1}
												}
												q := a.findQuery.Get()
												idx := a.findCurrent.Get()
												hits := hexMatches(a.raw.text, q)
												if len(hits) == 0 || idx < 0 || idx >= len(hits) {
													return [2]int{-1, -1}
												}
												return hits[idx]
											},
											func(span, prev [2]int) {
												if span[0] >= 0 && span != prev {
													textArea.SetTextSelection(span[0], span[1])
												}
											},
										)
									})
							})
					}
					a.referencesSection()
					ui.Row().
						Style(style.Gap(12), style.Align(style.Center), style.NoShrink(true)).
						Children(func() {
							canApply := !a.state.Busy && !stale && !moved &&
								err == nil &&
								changed > 0
							applyButton := ui.Button[string]
							if canApply {
								applyButton = ui.PrimaryButton[string]
							}
							applyButton(locales.ApplyBytes()).
								Disabled(!canApply).
								OnClick(binding.Action(a.applyRaw))
							if err != nil {
								ui.Text(locales.InvalidHex()).
									Style(style.TextColor(style.Palette.Danger))
							} else {
								ui.Textf("%d %s", changed, locales.ChangedBytes()).
									Style(style.FontSize(components.FontCaption), style.FontFeatures("tnum"), style.TextColor(style.Palette.TextMuted))
							}
						})
				})
		})
}

type hexDiffCache struct {
	before string
	after  string
	state  *myeditor.DiffState
}

func (a *Page) diffFor(before, after string) *myeditor.DiffState {
	if a.diff == nil || a.diff.before != before || a.diff.after != after {
		a.diff = &hexDiffCache{
			before: before,
			after:  after,
			state: &myeditor.DiffState{
				Old:             myeditor.NewBuffer(before),
				New:             myeditor.NewBuffer(after),
				Editable:        false,
				HunkActions:     false,
				Wrap:            false,
				ExpandUnchanged: true,
			},
		}
	}
	return a.diff.state
}

// hexMatches returns rune [start, end] spans of case-insensitive matches in formatted hex text.
func hexMatches(text, query string) [][2]int {
	q := strings.ToUpper(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	hay := strings.ToUpper(text)
	var hits [][2]int
	offset := 0
	for offset < len(hay) {
		pos := strings.Index(hay[offset:], q)
		if pos < 0 {
			break
		}
		startByte := offset + pos
		endByte := startByte + len(q)
		startRune := len([]rune(hay[:startByte]))
		endRune := len([]rune(hay[:endByte]))
		hits = append(hits, [2]int{startRune, endRune})
		offset = startByte + max(1, len(q))
	}
	return hits
}

type Page struct {
	state       *editor.State
	raw         rawDraft
	refs        referenceView
	viewMode    int
	diff        *hexDiffCache
	findOpen    *ui.Signal[bool]
	findQuery   *ui.Signal[string]
	findCurrent *ui.Signal[int]
}

func New(state *editor.State) *Page {
	a := &Page{
		state:       state,
		findOpen:    ui.NewSignal(false),
		findQuery:   ui.NewSignal(""),
		findCurrent: ui.NewSignal(0),
	}
	a.Reset()
	return a
}

func (a *Page) Reset() {
	a.raw = rawDraft{
		address:    "00000000",
		length:     "64",
		generation: a.raw.generation + 1,
	}
	a.viewMode = 0
	a.diff = nil
	if a.findOpen != nil {
		a.findOpen.Set(false)
		a.findQuery.Set("")
		a.findCurrent.Set(0)
	}
}
