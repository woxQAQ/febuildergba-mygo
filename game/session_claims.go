package game

import (
	"bytes"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// recordOwner names a record table row in resource claims; ID -1 marks the
// table's declared root pointers.
func recordOwner(kind records.Kind, id int) romwrite.Owner {
	return romwrite.Owner{
		Resource: string(kind),
		ID:       id,
	}
}

// claims caches declarations only when the supplied read-only bytes match a
// captured document input. Prospective or older images are interpreted without
// publishing their results under the current document's stamp.
func (s *Session) claims(data []byte) []romwrite.Claim {
	if s.claimsStamp.Current(s.context) && bytes.Equal(data, s.claimsData) {
		return s.claimsCache
	}
	input := s.context.Capture()
	claims := s.collectClaims(data)
	if input.Stamp().Current(s.context) && bytes.Equal(data, input.Data) {
		s.claimsStamp = input.Stamp()
		s.claimsData = data
		s.claimsCache = claims
	}
	return claims
}

// protectPointer guards one pointer write against the session's claims. The
// result carries the caller-neutral conflict; domain sources translate it to
// their own stable code.
func (s *Session) protectPointer(
	data []byte,
	owner romwrite.Owner,
	site int,
) error {
	if site < 0xC0 || site%4 != 0 || !gba.Within(data, site, 4) {
		return edit.ErrLayout
	}
	return romwrite.CheckPointerWrite(s.claims(data), owner, site)
}

// protectRange guards an in-place write with the same session claims as
// pointer updates. Payload bounds are checked before overlap authorization.
func (s *Session) protectRange(
	data []byte,
	owner romwrite.Owner,
	region romwrite.Range,
) error {
	if region.Start < 0xC0 || region.End <= region.Start ||
		!gba.Within(data, region.Start, region.End-region.Start) {
		return edit.ErrLayout
	}
	return romwrite.CheckRangeWrite(s.claims(data), owner, region)
}

// guardPointer maps a rejected pointer write to the domain's code.
func (s *Session) guardPointer(
	data []byte,
	owner romwrite.Owner,
	site int,
	code fault.Code,
) error {
	if err := s.protectPointer(data, owner, site); err != nil {
		return fault.New(
			code,
			"game.protect_pointer",
			fault.Context{
				Resource: owner.Resource,
				Range: &fault.Range{
					Offset: site,
					Length: 4,
					Size:   len(data),
				},
			},
			err,
		)
	}
	return nil
}

func (s *Session) collectClaims(data []byte) []romwrite.Claim {
	g := s.format
	var claims []romwrite.Claim
	add := func(start, length int, owner romwrite.Owner) {
		if start >= 0xC0 && length > 0 && gba.Within(data, start, length) {
			claims = append(
				claims,
				romwrite.Claim{
					Start: start,
					End:   start + length,
					Owner: owner,
				},
			)
		}
	}
	addSite := func(site int, owner romwrite.Owner) {
		if site >= 0xC0 && gba.Within(data, site, 4) {
			claims = append(
				claims,
				romwrite.Claim{
					Start: site,
					End:   site + 4,
					Owner: owner,
					Site:  true,
				},
			)
		}
	}

	// Declared table root pointers stay claimed even when inspection fails.
	for _, rule := range g.tableRules(data) {
		for _, site := range rule.Pointers {
			addSite(site, recordOwner(rule.Kind, -1))
		}
	}
	// Record tables and their rows, under the effective layout.
	inspection := s.Records.Inspect(data)
	var chapters *records.Table
	for i := range inspection.Tables {
		table := &inspection.Tables[i]
		addSite(table.Pointer, recordOwner(table.Kind, -1))
		if table.Err != nil {
			continue
		}
		for _, row := range table.Rows {
			add(row.Address, table.Stride, recordOwner(table.Kind, row.ID))
		}
		if table.Kind == records.Chapters {
			chapters = table
		}
	}

	// Text and native image roots.
	textOwner := romwrite.Owner{
		Resource: "text",
	}
	addSite(g.text.Pointer, textOwner)
	addSite(g.text.TreePointer, textOwner)
	addSite(g.text.RootPointer, textOwner)
	addSite(g.icons.Pointer, romwrite.Owner{
		Resource: "itemicon",
	})
	addSite(g.icons.Palette, romwrite.Owner{
		Resource: "itemicon",
	})
	addSite(g.portraits.Pointer, romwrite.Owner{
		Resource: "portrait",
	})
	if table, err := g.text.Table(data); err == nil {
		add(table.Address, table.Count*4, textOwner)
	}

	// Loader shops and world-map nodes own their hosted pointer declarations.
	claims = append(claims, g.shops.Claims(data)...)
	claims = append(claims, g.worldmap.Claims(data)...)
	claims = append(claims, g.events.WorldMapClaims(data, chapters)...)

	// Battle and defeat dialog, supports and class terrain.
	claims = append(claims, g.quotes.Claims(data)...)
	entries, _ := s.quoteScriptEntries(data)
	claims = append(claims, g.events.QuoteClaims(data, entries)...)
	claims = append(claims, g.arena.Claims(data)...)
	units, _ := s.supportUnits(data)
	claims = append(claims, g.supports.Claims(data, units)...)
	if classes, err := s.terrainClasses(data); err == nil {
		claims = append(claims, g.terrain.Claims(data, classes)...)
	}
	claims = append(claims, g.terrain.GlobalClaims(data)...)

	claims = append(claims, g.maps.Claims(data, chapters)...)
	claims = append(claims, g.songs.Claims(data)...)
	claims = append(claims, g.animations.Claims(data)...)
	claims = append(claims, g.animations.SPClaims(
		data,
		s.animationClassWords(data),
		func(class int) romwrite.Owner {
			return recordOwner(records.Classes, class)
		},
	)...)

	// Chapter resources: event headers, condition lists, script code and
	// sites, location payloads and deployment groups.
	if chapters != nil {
		claims = append(claims, g.chapterConfig().Claims(data, chapters)...)
	}
	return claims
}
