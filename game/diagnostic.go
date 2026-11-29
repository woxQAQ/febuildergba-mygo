package game

import (
	"github.com/woxQAQ/febuildergba-mygo/game/diagnostic"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
)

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
		Data:    data,
		Graph:   s.ReferenceGraph(data),
		Tables:  s.Records.Inspect(data).Tables,
		Texts:   table,
		Scripts: scripts,
	})
}
