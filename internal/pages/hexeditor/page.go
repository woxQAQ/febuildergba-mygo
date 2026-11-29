// Package hexeditor owns the byte editor and its revision-bound draft.
package hexeditor

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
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
	address       string
	length        string
	original      string
	text          string
	region        *edit.Region
	generation    uint64
	originalInput ui.Handle
	editedInput   ui.Handle
	err           error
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
	if err := a.state.Edit(
		func() error {
			return a.state.Session.Bytes.Apply(a.raw.region, data)
		},
	); err != nil {
		a.raw.err = err
		return
	}
	a.state.HistoryEpoch++
	a.readRaw()
}

func (a *Page) Open(address, length int) {
	a.raw.address = fmt.Sprintf("%08X", address)
	a.raw.length = strconv.Itoa(length)
	a.readRaw()
}

func (a *Page) View(c *ui.Context) {
	ui.Column(c.Key("hex-editor")).Grow(1).Padding(12).Gap(10).Children(func() {
		ui.Text(c, locales.HexScope()).TextColor(c.Theme().TextMuted)
		ui.Row(c).Gap(12).AlignItems(ui.End).Children(func() {
			ui.Field(c, locales.RomAddress(), func() {
				components.TextDraft(
					a.state,
					ui.TextInput(c, &a.raw.address).
						Width(190).
						Disabled(a.state.Busy),
				)
			})
			ui.Field(c, locales.ByteCount(), func() {
				components.TextDraft(
					a.state,
					ui.TextInput(c, &a.raw.length).
						Width(100).
						Disabled(a.state.Busy),
				)
			})
			ui.Button(c, locales.ReadBytes()).
				Disabled(a.state.Busy).
				OnClick(a.readRaw)
		})
		if a.raw.err != nil {
			ui.Text(c, components.ErrorText(a.raw.err))
		}
		if a.raw.region == nil {
			ui.Text(c, locales.RawReadFirst())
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
		moved := rangeErr != nil || address != a.raw.region.Address() ||
			length != len(original)
		stale := a.raw.region.Revision() != a.state.Session.Document.State().Revision
		if stale {
			ui.Text(c, locales.RawStale())
		} else if moved {
			ui.Text(c, locales.RawReadFirst())
		}
		ui.Textf(c, "0x%08X – 0x%08X", a.raw.region.Address(), a.raw.region.Address()+len(original)-1).
			Font("monospace")
		ui.Row(c).Grow(1).Gap(16).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c.Key("original")).Grow(1).Gap(6).Children(func() {
				ui.Text(c, locales.OriginalBytes()).
					OnClick(func() {
						a.raw.originalInput.Focus(c)
					})
				ui.TextArea(c.Key(a.raw.generation), &a.raw.original).
					ReadOnly(true).
					Font("monospace").
					Grow(1).
					Label(locales.OriginalBytes()).
					Bind(&a.raw.originalInput)
			})
			ui.Column(c.Key("replacement")).Grow(1).Gap(6).Children(func() {
				ui.Text(c, locales.EditedBytes()).
					OnClick(func() {
						a.raw.editedInput.Focus(c)
					})
				components.TextDraft(
					a.state,
					ui.TextArea(c.Key(a.raw.generation), &a.raw.text).
						Font("monospace").
						Grow(1).
						Disabled(a.state.Busy).
						Label(locales.EditedBytes()).
						Bind(&a.raw.editedInput),
				)
			})
		})
		a.referencesSection(c)
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Button(c, locales.ApplyBytes()).
				Disabled(a.state.Busy || stale || moved || err != nil || changed == 0).
				OnClick(a.applyRaw)
			if err != nil {
				ui.Text(c, locales.InvalidHex())
			} else {
				ui.Textf(c, "%d %s", changed, locales.ChangedBytes())
			}
		})
	})
}

type Page struct {
	state *editor.State
	raw   rawDraft
	refs  referenceView
}

func New(state *editor.State) *Page {
	a := &Page{
		state: state,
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
}
