// Package game selects native versions and assembles editors for an open ROM.
package game

import (
	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/animation"
	"github.com/woxQAQ/febuildergba-mygo/game/arena"
	"github.com/woxQAQ/febuildergba-mygo/game/chapter"
	"github.com/woxQAQ/febuildergba-mygo/game/deployment"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/graphics"
	"github.com/woxQAQ/febuildergba-mygo/game/itemicon"
	"github.com/woxQAQ/febuildergba-mygo/game/maps"
	"github.com/woxQAQ/febuildergba-mygo/game/patch"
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
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// Session assembles the editors for one document and the detected game version.
// Each editor owns its interpretation and cache; all edits share document history.
type Session struct {
	Document     *rom.Document
	Bytes        *edit.Bytes
	Records      *records.Editor
	Texts        *text.Editor
	Portraits    *portrait.Editor
	Sprites      *sprite.Reader
	Images       *graphics.Editor
	ItemIcons    *itemicon.Reader
	Songs        *sound.Editor
	SoundLists   *sound.Lists
	Animations   *animation.Editor
	Chapters     *chapter.Editor
	Events       *event.Editor
	Deployments  *deployment.Editor
	Maps         *maps.Editor
	Shops        *shop.Editor
	Quotes       *quote.Editor
	Supports     *support.Editor
	Arena        *arena.Editor
	Terrain      *terrain.Editor
	WorldMap     *worldmap.Editor
	PatchInstall *patch.Editor
	// reference is the unmodified image the operator supplied for installer
	// operations that restore bytes from it. It is held in memory only.
	reference []byte
	// history is the install record kept beside the ROM, so an install can be
	// reverted in a later session.
	history     *patch.History
	historyPath string
	format      format
	context     *edit.Context
	claimsStamp edit.Stamp
	claimsData  []byte
	claimsCache []romwrite.Claim
}

// SetReference records the unmodified image an installer may restore bytes from.
// The image has to be the same game version, because a restore copies bytes by
// address; it is kept in memory and never written. The caller reads the file off
// the UI thread and passes the bytes in.
func (s *Session) SetReference(data []byte, path string) (err error) {
	defer func() {
		err = fault.Wrap(err, "game.read_reference", fault.Context{
			Path: path,
		})
	}()
	if !s.format.Match(data) {
		return fault.New(
			ErrReference,
			"game.read_reference",
			fault.Context{
				Path: path,
			},
			nil,
		)
	}
	s.reference = data
	return nil
}

// Reference returns the unmodified image, when one was supplied.
func (s *Session) Reference() ([]byte, bool) {
	if len(s.reference) == 0 {
		return nil, false
	}
	return s.reference, true
}

// historySuffix names the install record kept beside a ROM.
const historySuffix = ".patches.json"

// rememberInstall appends one applied install to the record beside the ROM and
// writes it, so a later session can still revert it.
func (s *Session) rememberInstall(record patch.InstallRecord) (err error) {
	if s.history == nil {
		return nil
	}
	s.history.Add(record)
	s.history.Game = s.Version()
	s.history.Size = len(s.Document.Snapshot().Data)
	return s.history.Save(s.historyPath)
}

// InstallHistoryPath names the install record beside the ROM.
func (s *Session) InstallHistoryPath() string {
	return s.historyPath
}

// ErrReference marks a reference image that is not the session's game version.
var ErrReference = fault.Code{
	ID:   "game.reference_mismatch",
	Kind: fault.InvalidData,
}

func Open(path string) (session *Session, err error) {
	defer func() {
		err = fault.Wrap(err, "game.open", fault.Context{
			Path: path,
		})
	}()
	doc, err := rom.Open(path)
	if err != nil {
		return nil, err
	}
	image := doc.Snapshot()
	for _, format := range []format{fe8uFormat(), fe8jFormat(), fe7uFormat(), fe7jFormat(), fe6Format()} {
		if !format.Match(image.Data) {
			continue
		}
		context := edit.New(doc, format.Match)
		s := &Session{
			Document: doc,
			format:   format,
			context:  context,
		}
		s.historyPath = path + historySuffix
		s.history, err = patch.LoadHistory(s.historyPath)
		if err != nil {
			return nil, err
		}
		s.Bytes = edit.NewBytes(context)
		s.Texts = text.New(
			context,
			format.text,
			func(data []byte, id uint16) text.References {
				references := s.Records.TextReferences(data, id)
				references.Uses = append(
					references.Uses,
					format.quotes.TextUses(data, id)...)
				references.Uses = append(
					references.Uses,
					format.supports.TextUses(data, id)...)
				references.Uses = append(
					references.Uses,
					format.worldmap.TextUses(data, id)...)
				uses, complete := s.Events.TextUses(id)
				references.Uses = append(references.Uses, uses...)
				references.Incomplete = !complete
				// A text entry lives inside the text table, so the table's own
				// claim cannot guard its entries against other domains.
				var external []romwrite.Range
				for _, claim := range s.claims(data) {
					if claim.Owner.Resource != "text" {
						external = append(external, claim.Range)
					}
				}
				references.Ranges = external
				return references
			},
		)
		s.Records = records.New(
			context,
			func(data []byte) records.Format {
				resolved := format.recordFormat(data)
				resolved.Protected = func(data []byte) []romwrite.Range {
					return romwrite.ClaimRanges(s.claims(data))
				}
				return resolved
			},
			s.Texts,
			romwrite.Protection{
				Pointer: s.protectPointer,
				Range:   s.protectRange,
			},
		)
		s.Portraits = portrait.New(
			context,
			format.portraits,
			format.genericPortraits,
			s.Records,
			func(data []byte) []romwrite.Range {
				return romwrite.ClaimRanges(s.claims(data))
			},
		)
		s.WorldMap = worldmap.New(context, format.worldmap, s.worldmapSource())
		chapterConfig := format.chapterConfig()
		chapterConfig.WorldMap = s.WorldMap
		chapterConfig.Portraits = s.Portraits
		chapterConfig.InventoryUses = s.inventoryUses
		if format.quotes.HasScripts() {
			chapterConfig.QuoteScripts = s.quoteScriptEntries
		}
		chapterConfig.ProtectPointer = s.protectPointer
		chapterConfig.ProtectRange = s.protectRange
		s.Chapters = chapter.New(context, chapterConfig, s.Records)
		s.Events, s.Deployments, s.Maps = s.Chapters.Events, s.Chapters.Deployments, s.Chapters.Maps
		s.Shops = shop.New(context, format.shops, s.shopSource())
		s.Quotes = quote.New(context, format.quotes, s.quoteSource())
		s.Supports = support.New(context, format.supports, s.supportSource())
		s.Arena = arena.New(context, format.arena, s.arenaSource())
		s.Terrain = terrain.New(
			context,
			format.terrain,
			s.terrainSource(),
		)
		s.PatchInstall = patch.NewEditor(
			context,
			patch.Catalog{
				FS: patch.Bundled(),
			},
			patch.Source{
				ProtectRange: s.protectRange,
				Original:     s.Reference,
				Loaded:       s.history.Records(),
				Remember:     s.rememberInstall,
				Prelude: func(data []byte) patch.Prelude {
					return patch.Prelude{
						Language: format.patchPrelude.Language,
						Defines:  format.preludeDefines(data),
					}
				},
			},
			format.text,
		)
		spriteFormat := format.sprites
		spriteFormat.ItemIcons = format.icons.Pointer
		s.Sprites = sprite.New(context, spriteFormat)
		s.ItemIcons = itemicon.New(context, format.icons)
		s.Animations = animation.New(context, format.animations, animation.Source{
			ClassWords:     s.animationClassWords,
			ClassOwner:     func(class int) romwrite.Owner { return recordOwner(records.Classes, class) },
			ProtectRange:   s.protectRange,
			ProtectPointer: s.protectPointer,
		})
		s.Songs = sound.New(context, format.songs, sound.Source{
			ProtectRange:   s.protectRange,
			ProtectPointer: s.protectPointer,
		})
		s.SoundLists = sound.NewLists(context, format.songs, sound.Source{
			ProtectRange:   s.protectRange,
			ProtectPointer: s.protectPointer,
		})
		s.Images = graphics.New(context, map[graphics.Kind]graphics.Backend{
			graphics.Portrait: format.portraits,
			graphics.ItemIcon: format.icons,
		}, s.imageReferences)
		s.Refresh()
		return s, nil
	}
	return nil, edit.ErrVersion
}

func (s *Session) Version() string {
	return s.format.id
}

func (s *Session) Refresh() {
	s.Records.Refresh()
}
