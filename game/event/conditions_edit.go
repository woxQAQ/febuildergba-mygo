package event

import (
	"bytes"
	"encoding/binary"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/deployment"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/shop"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

const (
	TurnStart     = "turn_start"
	TurnEnd       = "turn_end"
	TurnPhase     = "turn_phase"
	EventFlag     = "event_flag"
	EventTrigger  = "event_trigger_flag"
	AreaX1        = "area_x1"
	AreaY1        = "area_y1"
	AreaX2        = "area_x2"
	AreaY2        = "area_y2"
	TurnRoute     = "turn_route"
	TalkInitiator = "talk_initiator"
	TalkTarget    = "talk_target"
	TalkMode      = "talk_mode"
	TalkFlag      = "talk_flag"
)

type eventRecord struct {
	event        Condition
	raw          []byte
	deployment   *deployment.Draft
	message      *uint16
	inventory    *shop.Draft
	inventoryErr error
}

func (s *Editor) NewConditions(
	chapter int,
	table Table,
) (*ConditionDraft, error) {
	resource, err := s.Conditions(chapter, table)
	if err != nil {
		return nil, err
	}
	d := &ConditionDraft{
		binding:  s.image.Stamp(),
		chapter:  chapter,
		original: resource,
	}
	for _, event := range resource.Events {
		record := eventRecord{
			event: event,
			raw:   bytes.Clone(event.Raw),
		}
		if table == LocationEvents && event.OperandKind == ShopTarget {
			address, valid := gba.Pointer(s.image.Data, event.Address+4)
			if gba.Uint32(s.image.Data, event.Address+4) == 0 &&
				s.source.DefaultShop != nil {
				record.inventory, record.inventoryErr = s.source.DefaultShop(
					s.image.Data,
				)
			} else if valid {
				record.inventory, record.inventoryErr = shop.Read(
					s.image.Data,
					address,
				)
			} else {
				record.inventoryErr = shop.ErrInventory
			}
		}
		d.records = append(d.records, record)
	}
	if table == AlwaysEvents || table == LocationEvents {
		objectives := resource
		if table == LocationEvents {
			objectives, _ = s.Conditions(chapter, AlwaysEvents)
		}
		d.scripts = s.objectiveScripts(objectives, chapter)
	}
	return d, nil
}

func (s *Editor) PlanConditions(
	d *ConditionDraft,
) (result *ConditionPlan, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.plan_event_conditions",
			fault.Context{
				Resource: eventConditionsResource,
			},
		)
	}()
	s.Refresh()
	if d == nil {
		return nil, rom.ErrStale
	}
	if err = d.binding.Check(s.context); err != nil {
		return nil, err
	}
	if !d.Modified() {
		return nil, edit.ErrValue
	}
	site := d.original.Pointer
	builder := romwrite.NewBuilder(
		s.image.Data,
		romwrite.Protection{
			Pointer: s.source.ProtectPointer,
		},
	)
	var inventories []InventoryChange
	if _, err = builder.ReplaceEncoded(func(base int) ([]byte, error) {
		var content []byte
		offsets := make([]int, len(d.records))
		for i, record := range d.records {
			if err = d.validateLocation(record); err != nil {
				return nil, err
			}
			if record.message != nil {
				if _, readErr := s.DialogueText(
					*record.message,
				); readErr != nil {
					return nil, readErr
				}
				if d.original.Table == TalkEvents {
					for _, offset := range d.original.format.conditions.talkRequired {
						if record.raw[offset] == 0 {
							return nil, edit.ErrValue
						}
					}
				}
			}
			offsets[i] = len(content)
			content = append(content, record.raw...)
		}
		content = append(content, 0, 0, 0, 0)
		for i, record := range d.records {
			if record.inventory != nil && record.inventory.Modified() {
				for len(content)%2 != 0 {
					content = append(content, 0)
				}
				address := base + len(content)
				content = append(content, record.inventory.Payload()...)
				binary.LittleEndian.PutUint32(
					content[offsets[i]+4:],
					uint32(0x08000000+address),
				) // #nosec G115 -- Builder bounds the complete payload.
				inventories = append(inventories, InventoryChange{
					Location: i,
					Before:   record.inventory.Address(),
					After:    address,
					Count:    record.inventory.Count(),
					Uses:     s.inventoryUses(record.inventory.Address()),
				})
			}
			if record.deployment == nil && record.message == nil {
				continue
			}
			for len(content)%4 != 0 {
				content = append(content, 0)
			}
			scriptOffset := len(content)
			if record.message != nil {
				content = append(
					content,
					d.original.format.dialogueScript(*record.message)...)
			} else {
				if !record.deployment.Current(s.deployments) {
					return nil, rom.ErrStale
				}
				if err = record.deployment.Validate(); err != nil {
					return nil, err
				}
				content = append(
					content,
					d.original.format.reinforcementScript()...)
				for len(content)%4 != 0 {
					content = append(content, 0)
				}
				unitOffset := len(content)
				content = append(
					content,
					record.deployment.Payload(base+unitOffset)...)
				binary.LittleEndian.PutUint32(
					content[scriptOffset+4:],
					uint32(0x08000000+base+unitOffset),
				) // #nosec G115 -- Builder bounds the complete resource before application.
			}
			binary.LittleEndian.PutUint32(
				content[offsets[i]+4:],
				uint32(0x08000000+base+scriptOffset),
			) // #nosec G115 -- Builder bounds the complete resource before application.
		}
		return content, nil
	}, romwrite.PointerSite{
		Owner:        ConditionsOwner(site, d.original.Table),
		Address:      site,
		ExpectedWord: gba.Uint32(s.image.Data, site),
	}); err != nil {
		return nil, err
	}
	plan := builder.Plan()
	result = &ConditionPlan{
		commit: edit.NewCommit(
			d.binding,
			eventConditionsResource,
			plan.Edit,
		),
		chapter:     d.chapter,
		pointer:     site,
		before:      len(d.original.Events),
		after:       len(d.records),
		plan:        plan,
		inventories: inventories,
	}
	if chapters := s.records.Table(
		records.Chapters,
	); chapters != nil &&
		chapters.Err == nil {
		for _, row := range chapters.Rows {
			turns, readErr := s.Conditions(row.ID, d.original.Table)
			if readErr == nil && turns.Pointer == site {
				result.uses = append(result.uses, row.ID)
			}
		}
	}
	return result, nil
}

func (s *Editor) ApplyConditions(plan *ConditionPlan) (err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.apply_event_conditions",
			fault.Context{
				Resource: eventConditionsResource,
			},
		)
	}()
	if plan == nil {
		return rom.ErrStale
	}
	if err := plan.commit.Apply(s.context); err != nil {
		return err
	}
	s.Refresh()
	return nil
}

func (f Format) reinforcementScript() []byte {
	return bytes.Clone(f.scripts.reinforcement)
}
