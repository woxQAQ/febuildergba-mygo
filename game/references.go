package game

import (
	"github.com/woxQAQ/febuildergba-mygo/game/references"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// ReferenceGraph collects the places every domain declares and resolves the
// pointers they hold against data, so a report can name what reaches a region.
// The session claims already distinguish a pointer site from a payload extent;
// this adapter only translates them, which keeps one declaration per resource
// rather than a second, drifting list.
func (s *Session) ReferenceGraph(data []byte) *references.Graph {
	claims := s.claims(data)
	nodes := make([]references.Node, 0, len(claims))
	sites := make([]references.Site, 0, len(claims))
	for _, claim := range claims {
		if claim.Site {
			sites = append(sites, references.Site{
				Address: claim.Start,
				Owner:   claim.Owner,
				Host:    claim.Host,
				Pointer: true,
			})
			continue
		}
		nodes = append(
			nodes,
			references.Node{Range: claim.Range, Owner: claim.Owner},
		)
	}
	return references.New(data, nodes, sites)
}

// ReferenceReport answers who declares and who names the bytes in region. It is
// the reverse direction of the per-domain navigation: the edit that moves a
// payload has to know every place that would follow it.
func (s *Session) ReferenceReport(
	data []byte,
	region romwrite.Range,
) references.Report {
	return s.ReferenceGraph(data).Report(region)
}
