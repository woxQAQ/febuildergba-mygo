package game

import (
	"fmt"
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/game/animation"
	"github.com/woxQAQ/febuildergba-mygo/game/arena"
	"github.com/woxQAQ/febuildergba-mygo/game/chapter"
	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/itemicon"
	"github.com/woxQAQ/febuildergba-mygo/game/maps"
	"github.com/woxQAQ/febuildergba-mygo/game/patch/ea"
	"github.com/woxQAQ/febuildergba-mygo/game/portrait"
	"github.com/woxQAQ/febuildergba-mygo/game/quote"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/shop"
	"github.com/woxQAQ/febuildergba-mygo/game/sound"
	"github.com/woxQAQ/febuildergba-mygo/game/sprite"
	"github.com/woxQAQ/febuildergba-mygo/game/support"
	"github.com/woxQAQ/febuildergba-mygo/game/terrain"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/game/worldmap"
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// format groups the locations and encodings consumed by the shared editors.
type format struct {
	id        string
	header    string
	minimum   int
	tables    []records.Rule
	chapters  chapter.Format
	events    event.Format
	maps      maps.Format
	text      text.Format
	portraits portrait.Format
	// genericPortraits locates the version's generic mini-portrait table.
	genericPortraits portrait.GenericFormat
	icons            itemicon.Format
	supports         support.Format
	arena            arena.Format
	quotes           quote.Format
	terrain          terrain.Format
	sprites          sprite.Format
	songs            sound.Format
	animations       animation.Format
	// classAnimationOffset is the class record's battle-animation pointer
	// position, 48 in FE6 and 52 in the later generations.
	classAnimationOffset int
	traits               []records.RecordTrait
	itemTraits           []records.RecordTrait
	itemUseEffects       []records.ItemChoice
	itemWeaponEffects    []records.ItemChoice
	weaponThresholds     []int64
	shops                shop.Format
	worldmap             worldmap.Format
	features             func([]byte) (map[byte]string, []string)
	patchPrelude         patchPrelude
}

// patchPrelude carries what the pinned install wrapper told the assembler about
// the ROM: the table slots it exposed as macros and the language its event codes
// belong to.
type patchPrelude struct {
	Language ea.Language
	// Guard is the macro that marks the game for a definition's version check.
	Guard    string
	Pointers []patchPointer
}

// patchPointer names the ROM slots that can hold one table the wrapper handed
// over as a macro. The pinned editor searched its candidates in order, so a
// version whose table moved still resolves.
type patchPointer struct {
	Name  string
	Slots []int
}

// defines renders the prelude for one snapshot. A slot that does not resolve is
// left out, so a payload that needs it stops instead of writing at zero.
func (g format) preludeDefines(data []byte) map[string]string {
	defines := make(map[string]string, len(g.patchPrelude.Pointers)+1)
	if g.patchPrelude.Guard != "" {
		defines[g.patchPrelude.Guard] = "1"
	}
	for _, pointer := range g.patchPrelude.Pointers {
		for _, slot := range pointer.Slots {
			offset, ok := gba.Pointer(data, slot)
			if !ok {
				continue
			}
			defines[pointer.Name] = fmt.Sprintf("0x%08X", offset+0x08000000)
			break
		}
	}
	return defines
}

func (g format) Match(data []byte) bool {
	return len(data) >= g.minimum && string(data[0xAC:0xB2]) == g.header
}

func (g format) recordFormat(data []byte) records.Format {
	var aliases map[byte]string
	var patches []string
	if g.features != nil {
		aliases, patches = g.features(data)
	}
	return records.Format{
		TextAliases:          aliases,
		Rules:                g.tableRules(data),
		Patches:              patches,
		Traits:               g.traits,
		ItemTraits:           g.itemTraits,
		ItemUseEffects:       g.itemUseEffects,
		ItemWeaponEffects:    g.itemWeaponEffects,
		WeaponThresholds:     g.weaponThresholds,
		ClassResources:       g.classResources(),
		ClassAnimationOffset: g.classAnimationOffset,
		NameOf: func(id uint16) (string, error) {
			return g.text.ReadName(data, id, aliases)
		},
	}
}

// classResources names the pointer operands a class record holds for this
// version's terrain tables. Records read them as plain columns, so browsing a
// class does not depend on the terrain editor.
func (g format) classResources() []records.ClassColumn {
	var columns []records.ClassColumn
	for _, column := range g.terrain.Columns() {
		columns = append(columns, records.ClassColumn{
			Label:  "record_" + string(column.Kind),
			Offset: column.Offset,
			Length: g.terrain.Count(),
		})
	}
	return columns
}

func (g format) chapterConfig() chapter.Config {
	return chapter.Config{
		Table:  g.chapters,
		Events: g.events,
		Maps:   g.maps,
		Text:   g.text,
		Shops:  g.shops,
	}
}

func (g format) tableRules(data []byte) []records.Rule {
	rules := slices.Clone(g.tables)
	textTable, _ := g.text.Table(data)
	return append(rules, g.chapters.Rule(data, textTable.Count))
}
