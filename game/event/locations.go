package event

import (
	"bytes"
	"encoding/binary"
	"image"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/shop"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// ConditionTarget describes the native meaning of the word at offset 4.
// Only ConditionScript participates in script discovery and relocation.
type ConditionTarget uint8

const (
	ConditionScript ConditionTarget = iota
	RewardTarget
	ShopTarget
	RandomRewardTarget
	NoTarget
	UnknownTarget
)

type LocationKind string

const (
	House         LocationKind = "location_house"
	Village       LocationKind = "location_village"
	VillageCenter LocationKind = "location_village_center"
	Seize         LocationKind = "location_seize"
	Chest         LocationKind = "location_chest"
	Door          LocationKind = "location_door"
	Shop          LocationKind = "location_shop"
	RandomChest   LocationKind = "location_random_chest"
	ScriptChest   LocationKind = "location_script_chest"
)

const (
	LocationX  = "location_x"
	LocationY  = "location_y"
	ChestItem  = "chest_item"
	ChestMoney = "chest_money"
)

// Location is a decoded tile trigger. Command IDs are version-specific; Kind
// describes confirmed combinations of condition type and tile command.
type Location struct {
	Kind        LocationKind
	Position    image.Point
	Command     int
	Item        int
	Money       int
	GoldItem    int
	GoldMinimum int
	ItemMaximum int
	ShopKind    ShopKind
}

type locationLayout struct {
	visit          byte
	seize          byte
	chest          byte
	door           byte
	center         byte
	shop           byte
	goldItem       int
	goldMinimum    int
	itemMaximum    int
	commandWidth   int
	indirectChest  LocationKind
	indirectTarget ConditionTarget
}

func wordLocations(goldItem int) locationLayout {
	return locationLayout{
		visit:          0x0E,
		seize:          0x0F,
		chest:          0x12,
		door:           0x10,
		center:         0x1D,
		shop:           0x13,
		goldItem:       goldItem,
		itemMaximum:    65535,
		commandWidth:   1,
		indirectChest:  ScriptChest,
		indirectTarget: ConditionScript,
	}
}

func (f Format) location(raw []byte) (Location, ConditionTarget) {
	location := Location{
		Position:    image.Pt(int(raw[8]), int(raw[9])),
		Command:     int(raw[10]),
		Item:        int(gba.Uint16(raw, 4)),
		Money:       int(gba.Uint16(raw, 6)),
		GoldItem:    f.locations.goldItem,
		GoldMinimum: f.locations.goldMinimum,
		ItemMaximum: f.locations.itemMaximum,
	}
	kind := gba.Uint16(raw, 0)
	// Door commands consume one byte even in the halfword location layout.
	if f.locations.commandWidth == 2 && kind != 8 {
		location.Command = int(gba.Uint16(raw, 10))
	}
	command := location.Command
	visit, seize, chest := int(
		f.locations.visit,
	), int(
		f.locations.seize,
	), int(
		f.locations.chest,
	)
	door, center, shop := int(
		f.locations.door,
	), int(
		f.locations.center,
	), int(
		f.locations.shop,
	)
	switch {
	case (kind == 5 || kind == 6) && command == visit:
		location.Kind = House
		if kind == 6 {
			location.Kind = Village
		}
		return location, ConditionScript
	case (kind == 5 || kind == 6) && command == seize:
		location.Kind = Seize
		return location, ConditionScript
	case (kind == 5 || kind == 6) && command == center:
		location.Kind = VillageCenter
		return location, NoTarget
	case kind == 5 && command == chest:
		location.Kind = f.locations.indirectChest
		return location, f.locations.indirectTarget
	case kind == 7 && command == chest:
		location.Kind = Chest
		return location, RewardTarget
	case kind == 8 && command == door:
		location.Kind = Door
		return location, ConditionScript
	case kind == 10 && command >= shop && command <= shop+2:
		location.Kind = Shop
		location.ShopKind = ShopKind(
			command - shop,
		) // #nosec G115 -- Three confirmed native commands.
		return location, ShopTarget
	default:
		return location, UnknownTarget
	}
}

func (d *ConditionDraft) locationFields(index int) []records.Field {
	location, _ := d.original.format.location(d.records[index].raw)
	switch location.Kind {
	case House, Village, VillageCenter, Seize, Chest, Door, ScriptChest, Shop:
	default:
		return nil
	}
	fields := []records.Field{
		{
			ID:     LocationX,
			Offset: 8,
			Width:  1,
		},
		{
			ID:     LocationY,
			Offset: 9,
			Width:  1,
		},
		{
			ID:     EventFlag,
			Offset: 2,
			Width:  2,
			Hex:    true,
		},
	}
	if location.Kind == Chest {
		fields = append(fields,
			records.Field{
				ID:     ChestItem,
				Offset: 4,
				Width:  2,
				Hex:    true,
			},
			records.Field{
				ID:     ChestMoney,
				Offset: 6,
				Width:  2,
			})
	}
	return fields
}

// AddLocation creates a native trigger. Visits own an ordinary dialog draft;
// seize references the chapter ending, and doors use the native map-change marker.
func (d *ConditionDraft) AddLocation(s *Editor, kind LocationKind) error {
	if !d.Current(s) {
		return rom.ErrStale
	}
	if d.original.Table != LocationEvents {
		return edit.ErrField
	}
	if len(d.records) >= maxEventConditions {
		return edit.ErrValue
	}
	f := d.original.format
	raw := make([]byte, 12)
	raw[0], raw[10] = 5, f.locations.visit
	record := eventRecord{
		raw: raw,
	}
	switch kind {
	case House, Village:
		if kind == Village {
			raw[0] = 6
		}
		record.message = new(uint16)
	case Seize:
		raw[10] = f.locations.seize
		raw[2] = 3
		for _, ref := range d.scripts {
			if ref.Kind == ChapterEndingScript {
				record.event.Script = ref.Address
				binary.LittleEndian.PutUint32(
					raw[4:],
					uint32(0x08000000+ref.Address),
				) // #nosec G115 -- References are bounded to ROM.
				break
			}
		}
		if record.event.Script == 0 {
			return ErrEventConditions
		}
	case Chest:
		raw[0], raw[4], raw[10] = 7, 1, f.locations.chest
	case Shop:
		raw[0], raw[10] = 10, byte(
			f.shopCommand(Armory),
		) // #nosec G115 -- Native tile command fits in a byte.
		record.inventory = shop.NewDraft()
	case Door:
		raw[0], raw[4], raw[10] = 8, 1, f.locations.door
		record.event.Script = 1
	default:
		return edit.ErrValue
	}
	record.event.decode(raw, f, LocationEvents)
	d.records = append(d.records, record)
	return nil
}

// CopyLocation preserves the complete record and independently owns generated
// dialog and inventory drafts. Unmodified referenced resources remain shared.
func (d *ConditionDraft) CopyLocation(index int) error {
	if d.original.Table != LocationEvents || index < 0 ||
		index >= len(d.records) {
		return edit.ErrField
	}
	if len(d.records) >= maxEventConditions {
		return edit.ErrValue
	}
	record := d.records[index]
	record.raw = bytes.Clone(record.raw)
	record.event.Address = 0
	if record.message != nil {
		record.message = new(*record.message)
	}
	if record.inventory != nil {
		record.inventory = record.inventory.Clone()
	}
	d.records = append(d.records, record)
	return nil
}

// SetLocationPosition validates both coordinates before changing either byte.
func (d *ConditionDraft) SetLocationPosition(
	index int,
	position image.Point,
) error {
	if d.original.Table != LocationEvents || index < 0 ||
		index >= len(d.records) ||
		len(d.locationFields(index)) == 0 {
		return edit.ErrField
	}
	if position.X < 0 || position.X > 255 || position.Y < 0 ||
		position.Y > 255 {
		return edit.ErrValue
	}
	d.records[index].raw[8], d.records[index].raw[9] = byte(
		position.X,
	), byte(
		position.Y,
	)
	return nil
}

// SetChestReward changes both reward halfwords as one draft operation. Zero
// selects a different native execution path and is not a direct chest reward.
func (d *ConditionDraft) SetChestReward(index, item, money int) error {
	if d.original.Table != LocationEvents || index < 0 ||
		index >= len(d.records) {
		return edit.ErrField
	}
	location, _ := d.original.format.location(d.records[index].raw)
	if location.Kind != Chest {
		return edit.ErrField
	}
	if item <= 0 || item > location.ItemMaximum || money < 0 || money > 65535 ||
		(item == location.GoldItem && money < location.GoldMinimum) {
		return edit.ErrValue
	}
	binary.LittleEndian.PutUint16(
		d.records[index].raw[4:],
		uint16(item),
	) // #nosec G115 -- Reward halfwords are bounded above.
	binary.LittleEndian.PutUint16(
		d.records[index].raw[6:],
		uint16(money),
	)
	return nil
}

func (d *ConditionDraft) validateLocation(record eventRecord) error {
	if d.original.Table != LocationEvents {
		return nil
	}
	location, target := d.original.format.location(record.raw)
	if target == RewardTarget &&
		!bytes.Equal(record.raw[4:8], record.event.Raw[4:8]) {
		if location.Item == 0 || location.Item > location.ItemMaximum ||
			(location.Item == location.GoldItem && location.Money < location.GoldMinimum) {
			return edit.ErrValue
		}
	}
	return nil
}

// Non-script resources are protected only after their own bounded terminator
// is found. Unknown targets remain opaque and never enter the script scanner.
// InventoryRegion reports the confirmed inventory extent referenced by a
// location event. Discovery warnings belong to the reading path and are not
// recorded here.
func (c Condition) InventoryRegion(data []byte) (romwrite.Range, bool) {
	if c.OperandKind != ShopTarget && c.OperandKind != RandomRewardTarget {
		return romwrite.Range{}, false
	}
	probe := c
	regions := locationResources(data, &probe)
	if len(regions) == 0 {
		return romwrite.Range{}, false
	}
	return regions[0], true
}

func locationResources(data []byte, condition *Condition) []romwrite.Range {
	if condition.OperandKind != ShopTarget &&
		condition.OperandKind != RandomRewardTarget {
		return nil
	}
	at, ok := gba.Pointer(data, condition.Address+4)
	if !ok || at < 0xC0 || at%2 != 0 {
		condition.Warnings = append(condition.Warnings, ErrEventConditions)
		return nil
	}
	for i := 0; i < 256 && gba.Within(data, at+i*2, 2); i++ {
		if data[at+i*2] == 0 {
			end := at + i*2 + 2
			if condition.OperandKind == ShopTarget &&
				gba.Within(data, at, shop.PayloadSize) {
				end = max(end, at+shop.PayloadSize)
			}
			return []romwrite.Range{
				{
					Start: at,
					End:   end,
				},
			}
		}
	}
	condition.Warnings = append(condition.Warnings, ErrEventConditions)
	return nil
}
