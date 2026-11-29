package game

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/game/diagnostic"
	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// iconBytes is the decoded size of one native item icon: 16x16 pixels at four
// bits per pixel.
const iconBytes = 16 * 16 / 2

// Diagnose reports where the image and this build's declarations disagree. It
// hands the scan the same interpretation the editors use — the record tables of
// one snapshot and the reference graph behind them — so a finding never
// contradicts what a page shows. The text table is resolved here because a
// missing table means "no check", not "every reference is bad".
func (s *Session) Diagnose(data []byte) diagnostic.Report {
	scripts, _ := s.Events.OperandUses()
	table, err := s.format.text.Table(data)
	if err != nil {
		// A table this build cannot locate is reported by the record checks; the
		// text check has nothing to compare against.
		table = text.Table{}
	}
	return diagnostic.Inspect(diagnostic.Input{
		Data:       data,
		Graph:      s.ReferenceGraph(data),
		Tables:     s.Records.Inspect(data).Tables,
		Texts:      table,
		Scripts:    scripts,
		Conditions: s.conditionOperands(data),
		Images:     s.declaredImages(data),
	})
}

// conditionOperands collects the text operands of every confirmed condition
// list. Flags are left out on purpose: their validity comes from the pinned
// editor's configuration data, which this repository does not carry, so the scan
// has no range to compare against.
func (s *Session) conditionOperands(data []byte) []diagnostic.Condition {
	chapters := s.Records.Table(records.Chapters)
	if chapters == nil || chapters.Err != nil {
		return nil
	}
	config := s.format.chapterConfig()
	var result []diagnostic.Condition
	for _, row := range chapters.Rows {
		for _, kind := range event.Tables() {
			conditions, err := config.Conditions(
				data,
				row.ID,
				row.Address,
				kind,
			)
			if err != nil {
				continue
			}
			owner := event.ConditionsOwner(conditions.Pointer, kind)
			for _, condition := range conditions.Events {
				if len(condition.Texts) == 0 {
					continue
				}
				result = append(result, diagnostic.Condition{
					Owner:   owner,
					Address: condition.Address,
					Texts:   slices.Clone(condition.Texts),
				})
			}
		}
	}
	return result
}

// declaredImages names the image payloads whose required size this build knows
// from the geometry it reads. Only the item icon sheet qualifies today: it is one
// plain sheet of 32 bytes per icon, so a truncated sheet is one length. Portraits
// and scene art stay out: their required size comes from per-record geometry that
// no declared extent carries, and decoding every sheet would cost more than the
// rest of the scan.
func (s *Session) declaredImages(data []byte) []diagnostic.Image {
	table := s.ItemIcons.Table()
	if table.Err != nil || table.Count < 1 {
		return nil
	}
	at, ok := gba.Pointer(data, s.format.icons.Pointer)
	if !ok {
		return nil
	}
	return []diagnostic.Image{
		{
			Owner: romwrite.Owner{
				Resource: "itemicon",
			},
			At:   at,
			Size: table.Count * iconBytes,
		},
	}
}
