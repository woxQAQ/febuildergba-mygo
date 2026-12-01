package event

import (
	"bytes"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/deployment"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// ConditionDraft edits a complete condition list. Native scripts remain untouched;
// generated scripts and shop inventory drafts are committed with their references.
type ConditionDraft struct {
	binding  edit.Stamp
	chapter  int
	original Conditions
	records  []eventRecord
	scripts  []EventScriptRef
}

func (d *ConditionDraft) Current(s *Editor) bool {
	return d.binding.Current(s.context)
}

func (d *ConditionDraft) Modified() bool {
	if len(d.records) != len(d.original.Events) {
		return true
	}
	for i, record := range d.records {
		if record.deployment != nil || record.message != nil ||
			(record.inventory != nil && record.inventory.Modified()) ||
			!bytes.Equal(record.raw, d.original.Events[i].Raw) {
			return true
		}
	}
	return false
}

func (d *ConditionDraft) Table() Table {
	return d.original.Table
}

func (d *ConditionDraft) Events() []Condition {
	events := make([]Condition, len(d.records))
	for i, record := range d.records {
		event := record.event
		event.decode(record.raw, d.original.format, d.original.Table)
		event.Texts = slices.Clone(record.event.Texts)
		if record.message != nil {
			event.Texts = nil
			if *record.message > 0 {
				event.Texts = []uint16{
					*record.message,
				}
			}
		}
		events[i] = event
	}
	return events
}

func (d *ConditionDraft) Fields(index int) []records.Field {
	if index < 0 || index >= len(d.records) {
		return nil
	}
	if d.original.Table == LocationEvents {
		return d.locationFields(index)
	}
	if fields := d.objectiveFields(index); len(fields) > 0 {
		return fields
	}
	if int(
		gba.Uint16(d.records[index].raw, 0),
	) != d.original.format.condition(
		d.original.Table,
	) {
		return nil
	}
	if d.original.Table == TalkEvents {
		fields := []records.Field{
			{
				ID:     TalkInitiator,
				Offset: 8,
				Width:  1,
				Hex:    true,
			},
			{
				ID:     TalkTarget,
				Offset: 9,
				Width:  1,
				Hex:    true,
			},
			{
				ID:     EventFlag,
				Offset: 2,
				Width:  2,
				Hex:    true,
			},
		}
		if width := d.original.format.conditions.talkModeWidth; width != 0 {
			fields = append(
				fields,
				records.Field{
					ID:     TalkMode,
					Offset: 12,
					Width:  width,
				},
				records.Field{
					ID:     TalkFlag,
					Offset: 14,
					Width:  2,
					Hex:    true,
				},
			)
		}
		return fields
	}
	if d.original.Table == AlwaysEvents {
		return []records.Field{
			{
				ID:     AreaX1,
				Offset: 8,
				Width:  1,
				Signed: true,
			},
			{
				ID:     AreaY1,
				Offset: 9,
				Width:  1,
				Signed: true,
			},
			{
				ID:     AreaX2,
				Offset: 10,
				Width:  1,
				Signed: true,
			},
			{
				ID:     AreaY2,
				Offset: 11,
				Width:  1,
				Signed: true,
			},
			{
				ID:     EventFlag,
				Offset: 2,
				Width:  2,
				Hex:    true,
			},
		}
	}
	fields := []records.Field{
		{
			ID:     TurnStart,
			Offset: 8,
			Width:  1,
		},
		{
			ID:     TurnEnd,
			Offset: 9,
			Width:  1,
		},
		{
			ID:     TurnPhase,
			Offset: 10,
			Width:  2,
			Hex:    true,
		},
		{
			ID:     EventFlag,
			Offset: 2,
			Width:  2,
			Hex:    true,
		},
	}
	if len(d.records[index].raw) == 16 {
		fields = append(
			fields,
			records.Field{
				ID:     TurnRoute,
				Offset: 12,
				Width:  4,
			},
		)
	}
	return fields
}

func (d *ConditionDraft) Value(index int, id string) (int64, error) {
	for _, field := range d.Fields(index) {
		if field.ID == id {
			return field.Value(d.records[index].raw, 0), nil
		}
	}
	return 0, edit.ErrField
}

func (d *ConditionDraft) Set(index int, id string, value int64) (err error) {
	ctx := fault.Context{
		Resource: eventConditionsResource,
		RecordID: new(index),
		Field:    id,
		Value:    new(value),
	}
	defer func() {
		err = fault.Wrap(err, "game.change_event_draft", ctx)
	}()
	for _, field := range d.Fields(index) {
		if field.ID != id {
			continue
		}
		low, high := field.Bounds()
		if d.original.Table == LocationEvents {
			location, _ := d.original.format.location(d.records[index].raw)
			if id == ChestItem {
				low, high = 1, int64(location.ItemMaximum)
			}
			if id == ChestMoney && location.Item == location.GoldItem {
				low = int64(location.GoldMinimum)
			}
		}
		if value < low || value > high {
			ctx.Bounds = &fault.Bounds{
				Min: low,
				Max: high,
			}
			return edit.ErrValue
		}
		for i := range field.Width {
			d.records[index].raw[field.Offset+i] = byte(
				(value >> (i * 8)) & 0xFF,
			)
		}
		return nil
	}
	return edit.ErrField
}

func (d *ConditionDraft) Add(s *Editor) error {
	if !d.Current(s) {
		return rom.ErrStale
	}
	if len(d.records) >= maxEventConditions {
		return edit.ErrValue
	}
	if d.original.Table == LocationEvents {
		return edit.ErrField
	}
	kind := d.original.format.condition(d.original.Table)
	raw := make([]byte, d.original.format.eventStride(d.original.Table, kind))
	raw[0] = byte(
		kind,
	) // #nosec G115 -- Confirmed native condition kinds fit in a byte.
	if d.original.Table == TalkEvents {
		raw[8], raw[9] = 1, 2
		d.records = append(
			d.records,
			eventRecord{
				event: Condition{
					Kind: kind,
				},
				raw:     raw,
				message: new(uint16),
			},
		)
		return nil
	}
	if d.original.Table == TurnEvents {
		raw[8], raw[10] = 3, 0x80
	}
	units := s.deployments.NewGroup(
		d.chapter,
		d.original.format.units,
		d.original.Table.source(),
		2,
	)
	if err := units.Add(); err != nil {
		return err
	}
	d.records = append(
		d.records,
		eventRecord{
			event: Condition{
				Kind:         kind,
				reversedArea: d.original.format.conditions.reversedArea,
			},
			raw:        raw,
			deployment: units,
		},
	)
	return nil
}

func (d *ConditionDraft) Remove(index int) error {
	if index < 0 || index >= len(d.records) {
		return edit.ErrField
	}
	d.records = slices.Delete(d.records, index, index+1)
	return nil
}

func (d *ConditionDraft) Deployment(index int) *deployment.Draft {
	if index < 0 || index >= len(d.records) {
		return nil
	}
	return d.records[index].deployment
}
