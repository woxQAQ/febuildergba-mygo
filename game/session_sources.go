package game

// Domain source adapters: each domain editor receives the current record layout,
// resource validation and external declarations through these Session methods.

import (
	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/animation"
	"github.com/woxQAQ/febuildergba-mygo/game/arena"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/quote"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/shop"
	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/game/support"
	"github.com/woxQAQ/febuildergba-mygo/game/terrain"
	"github.com/woxQAQ/febuildergba-mygo/game/worldmap"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

func (s *Session) arenaTable(
	data []byte,
	kind records.Kind,
) (records.Table, error) {
	for _, table := range s.Records.Inspect(data).Tables {
		if table.Kind == kind {
			return table, table.Err
		}
	}
	return records.Table{}, edit.ErrLayout
}

func (s *Session) arenaIDs(data []byte, kind records.Kind) ([]int, error) {
	table, err := s.arenaTable(data, kind)
	if err != nil {
		return nil, err
	}
	var ids []int
	for _, row := range table.Rows {
		if row.ID > 0 && row.ID <= 255 {
			ids = append(ids, row.ID)
		}
	}
	return ids, nil
}

func (s *Session) arenaSource() arena.Source {
	return arena.Source{
		Classes: func(data []byte) ([]arena.Class, error) {
			table, err := s.arenaTable(data, records.Classes)
			if err != nil {
				return nil, err
			}
			var flags *records.Field
			for _, field := range table.Fields {
				if field.ID == "flags" {
					flags = new(field)
					break
				}
			}
			if flags == nil {
				return nil, edit.ErrLayout
			}
			var classes []arena.Class
			for _, row := range table.Rows {
				if row.ID > 0 && row.ID <= 255 {
					classes = append(
						classes,
						arena.Class{
							ID:       row.ID,
							Promoted: flags.Value(data, row.Address)&0x100 != 0,
						},
					)
				}
			}
			return classes, nil
		},
		Items: func(data []byte) ([]int, error) {
			return s.arenaIDs(data, records.Items)
		},
		Units: func(data []byte) ([]int, error) {
			return s.arenaIDs(data, records.Units)
		},
		ProtectPointer: func(data []byte, owner romwrite.Owner, site int) error {
			return s.guardPointer(data, owner, site, arena.ErrReference)
		},
	}
}

func (s *Session) quoteScriptEntries(data []byte) ([]event.ScriptEntry, bool) {
	references, complete := s.format.quotes.ScriptReferences(data)
	entries := make([]event.ScriptEntry, len(references))
	for i, reference := range references {
		entries[i] = event.ScriptEntry{
			Chapter: event.QuoteScripts,
			Pointer: reference.Pointer,
			Source: string(
				reference.Kind,
			),
			Record: reference.Record,
			Err:    reference.Err,
		}
	}
	return entries, complete
}

func (s *Session) quoteSource() quote.Source {
	return quote.Source{
		ProtectPointer: func(data []byte, owner romwrite.Owner, site int) error {
			return s.guardPointer(data, owner, site, edit.ErrLayout)
		},
		ValidateText: func(data []byte, id uint16) error {
			_, err := s.format.text.Read(data, id)
			return err
		},
	}
}

func (s *Session) shopSource() shop.Source {
	return shop.Source{
		References: s.shopReferences,
		ProtectPointer: func(data []byte, owner romwrite.Owner, site int) error {
			return s.guardPointer(data, owner, site, edit.ErrLayout)
		},
	}
}

func (s *Session) shopReferences(data []byte) ([]shop.Reference, []error) {
	g := s.format
	var result []shop.Reference
	var warnings []error
	config := g.chapterConfig()
	for _, table := range s.Records.Inspect(data).Tables {
		if table.Kind != records.Chapters {
			continue
		}
		if table.Err != nil {
			warnings = append(warnings, table.Err)
			continue
		}
		for _, row := range table.Rows {
			conditions, err := config.Conditions(
				data,
				row.ID,
				row.Address,
				event.LocationEvents,
			)
			if err != nil {
				warnings = append(
					warnings,
					fault.Wrap(
						err,
						"game.shop_chapter_references",
						fault.Context{
							Resource: "chapter",
							Field:    "locations",
							RecordID: &row.ID,
						},
					),
				)
				continue
			}
			for i, condition := range conditions.Events {
				if condition.OperandKind != event.ShopTarget {
					continue
				}
				result = append(result, shop.Reference{
					Key: shop.Key{
						Origin: shop.Chapter,
						ID:     row.ID,
						Slot:   i,
					},
					Pointer: condition.Address + 4,
					Name:    row.Name,
					Kind:    int(condition.Location.ShopKind),
				})
			}
		}
	}
	nodes, err := g.worldmap.Nodes(data)
	if err != nil {
		warnings = append(warnings, err)
	}
	var aliases map[byte]string
	if g.features != nil {
		aliases, _ = g.features(data)
	}
	for _, node := range nodes {
		name, _ := g.text.ReadName(data, node.Name, aliases)
		for kind, site := range node.Shops {
			result = append(result, shop.Reference{
				Key: shop.Key{
					Origin: shop.WorldMap,
					ID:     node.ID,
					Slot:   kind,
				},
				Pointer: site,
				Name:    name,
				Kind:    kind,
			})
		}
	}
	return result, warnings
}

// inventoryUses combines native owners without scanning pointer-shaped bytes.
func (s *Session) inventoryUses(data []byte, address int) []shop.Reference {
	refs, _ := s.shopReferences(data)
	refs = append(s.format.shops.References(), refs...)
	var result []shop.Reference
	defaults, _ := s.format.shops.Default(data)
	for _, ref := range refs {
		at, valid := gba.Pointer(data, ref.Pointer)
		if gba.Within(data, ref.Pointer, 4) &&
			gba.Uint32(data, ref.Pointer) == 0 &&
			(ref.Key.Origin == shop.Chapter || ref.Key.Origin == shop.Preparation) &&
			defaults != nil {
			at, valid = defaults.Address(), true
		}
		if valid && at == address {
			result = append(result, ref)
		}
	}
	return result
}

func supportUnits(data []byte, table records.Table) []support.Unit {
	var result []support.Unit
	if table.Err != nil || table.Stride < 48 {
		return result
	}
	var affinity records.Field
	for _, field := range table.Fields {
		if field.ID == "affinity" {
			affinity = field
			break
		}
	}
	for _, row := range table.Rows {
		if row.ID > 0 && row.ID <= 255 {
			result = append(
				result,
				support.Unit{
					ID: row.ID,
					Affinity: uint8( // #nosec G115 -- Native affinity field is one byte.
						affinity.Value(data, row.Address),
					),
					Pointer: row.Address + 44,
					Name:    row.Name,
					Host:    recordOwner(records.Units, row.ID),
				},
			)
		}
	}
	return result
}

func (s *Session) supportUnits(data []byte) ([]support.Unit, error) {
	for _, table := range s.Records.Inspect(data).Tables {
		if table.Kind != records.Units {
			continue
		}
		if table.Err != nil {
			return nil, table.Err
		}
		if table.Stride < 48 {
			return nil, edit.ErrLayout
		}
		return supportUnits(data, table), nil
	}
	return nil, edit.ErrLayout
}

func (s *Session) supportSource() support.Source {
	return support.Source{
		Units: s.supportUnits,
		ValidateText: func(data []byte, id uint16) error {
			_, err := s.format.text.Read(data, id)
			return err
		},
		ProtectPointer: func(data []byte, owner romwrite.Owner, site int) error {
			return s.guardPointer(data, owner, site, edit.ErrLayout)
		},
	}
}

func terrainClasses(table records.Table) []terrain.Class {
	if table.Err != nil {
		return nil
	}
	result := make([]terrain.Class, len(table.Rows))
	for i, row := range table.Rows {
		result[i] = terrain.Class{
			ID:      row.ID,
			Name:    row.Name,
			Address: row.Address,
			Length:  table.Stride,
			Host:    recordOwner(records.Classes, row.ID),
		}
	}
	return result
}

func (s *Session) terrainClasses(data []byte) ([]terrain.Class, error) {
	for _, table := range s.Records.Inspect(data).Tables {
		if table.Kind != records.Classes {
			continue
		}
		if table.Err != nil {
			return nil, table.Err
		}
		return terrainClasses(table), nil
	}
	return nil, edit.ErrLayout
}

func (s *Session) terrainSource() terrain.Source {
	return terrain.Source{
		Classes: s.terrainClasses,
		ProtectPointer: func(data []byte, owner romwrite.Owner, site int) error {
			return s.guardPointer(data, owner, site, edit.ErrLayout)
		},
	}
}

func (s *Session) worldmapSource() worldmap.Source {
	return worldmap.Source{
		ValidateChapter: func(data []byte, id int) error {
			for _, table := range s.Records.Inspect(data).Tables {
				if table.Kind != records.Chapters {
					continue
				}
				if table.Err != nil {
					return table.Err
				}
				for _, row := range table.Rows {
					if row.ID == id {
						return nil
					}
				}
				return edit.ErrValue
			}
			return edit.ErrLayout
		},
		ValidateText: func(data []byte, id uint16) error {
			_, err := s.format.text.Read(data, id)
			return err
		},
		ProtectRange:   s.protectRange,
		ProtectPointer: s.protectPointer,
	}
}

// AnimationList reads the battle animation list of the supplied image. Nothing here
// writes it yet: the list is read so a page can name what a class plays and so claims
// can declare the payloads.
func (s *Session) AnimationList(data []byte) (animation.List, error) {
	return animation.Read(data, s.format.animations)
}

// AnimationFormat reports where this version declares its animation list.
func (s *Session) AnimationFormat() animation.Format {
	return s.format.animations
}

// AnimationUser is one class row that selects an animation, with the row of its own list
// that does it.
type AnimationUser struct {
	Class int
	Name  string
	Entry animation.SPEntry
}

// animationClassWords lists where each class keeps its animation word and what the word
// names, which is what tells a list one class uses from a list several share.
func (s *Session) animationClassWords(data []byte) []animation.ClassWord {
	var words []animation.ClassWord
	for _, table := range s.Records.Inspect(data).Tables {
		if table.Kind != records.Classes || table.Err != nil {
			continue
		}
		for _, row := range table.Rows {
			site := row.Address + s.format.classAnimationOffset
			if !gba.Within(data, site, 4) {
				continue
			}
			words = append(
				words,
				animation.ClassWord{
					Class:   row.ID,
					WordAt:  site,
					Address: int(gba.Uint32(data, site)),
				},
			)
		}
	}
	return words
}

// AnimationUsers lists the class rows whose item-or-weapon list selects the animation,
// in class order. It answers "who would change if this record changed" before anything
// is written: the animation list is shared, and two classes may name one row.
func (s *Session) AnimationUsers(data []byte, id int) []AnimationUser {
	var users []AnimationUser
	names := make(map[int]string)
	for _, table := range s.Records.Inspect(data).Tables {
		if table.Kind != records.Classes || table.Err != nil {
			continue
		}
		for _, row := range table.Rows {
			names[row.ID] = row.Name
		}
	}
	for _, word := range s.animationClassWords(data) {
		if word.Address == 0 {
			continue
		}
		entries, err := animation.ReadSP(data, word.Address)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.AnimationID() != id {
				continue
			}
			users = append(users, AnimationUser{
				Class: word.Class,
				Name:  names[word.Class],
				Entry: entry,
			})
		}
	}
	return users
}

// SongTable reads the song table of the supplied image. Editing goes through
// Session.Songs, which keeps a draft; this reads without holding one, for
// callers that report or browse.
func (s *Session) SongTable(data []byte) (sound.Table, error) {
	return sound.Read(data, s.format.songs)
}

// SongFormat reports where this version declares its song table and sound room,
// so a caller can tell an absent table from an unreadable one.
func (s *Session) SongFormat() sound.Format {
	return s.format.songs
}

// VoiceGroupAt reports the address an ordinal names, in the order the claims use: the
// distinct addresses the table names, sorted. Callers that hold an ordinal from a claim
// need the address to find the song that names it.
func (s *Session) VoiceGroupAt(data []byte, ordinal int) (int, bool) {
	for address, owner := range s.format.songs.VoiceOwners(data) {
		if owner.ID == ordinal {
			return address, true
		}
	}
	return 0, false
}
