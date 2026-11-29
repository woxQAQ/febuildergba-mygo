package records

import (
	"bytes"
	"encoding/binary"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/rom"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// ErrGrowUnsupported rejects record growth for tables without a confirmed
// addressing limit.
var ErrGrowUnsupported = fault.Code{
	ID:   "game.unsupported_table_grow",
	Kind: fault.Unsupported,
}

// MovePlan is an immutable preview tied to one document revision.
type MovePlan struct {
	commit *edit.Commit
	kind   Kind
	source romwrite.Range
	plan   romwrite.WritePlan
	refs   int
}

func (m *MovePlan) Source() int {
	return m.source.Start
}

func (m *MovePlan) Destination() int {
	return m.plan.Destination.Start
}

func (m *MovePlan) Length() int {
	return m.source.End - m.source.Start
}

func (m *MovePlan) Size() int {
	return m.plan.Edit.Size
}

func (m *MovePlan) ReferenceCount() int {
	return m.refs
}

func (m *MovePlan) Revision() uint64 {
	return m.commit.Revision()
}

// PlanTableMove appends by default. Reusing existing bytes requires declared
// free ranges.
func (s *Editor) PlanTableMove(
	kind Kind,
	available []romwrite.FreeRange,
) (result *MovePlan, err error) {
	defer func() {
		err = fault.Wrap(err, "game.plan_table_move", fault.Context{
			Table: string(kind),
		})
	}()
	s.Refresh()
	table := s.Table(kind)
	if table == nil || table.Err != nil || table.Manual {
		return nil, edit.ErrLayout
	}
	input := s.context.Capture()
	if input.Stamp().Revision() != s.binding.Revision() {
		return nil, rom.ErrStale
	}
	move, err := s.definition.TableMove(input.Data, *table)
	if err != nil {
		return nil, err
	}
	move.Available = available
	for _, other := range s.Tables() {
		if other.Manual && other.Err == nil {
			move.Reserved = append(
				move.Reserved,
				romwrite.Range{
					Start: other.Address,
					End:   other.Address + other.Stride*other.Count,
				},
			)
		}
	}
	builder := romwrite.NewBuilder(input.Data, s.protection)
	if _, err = builder.Relocate(move); err != nil {
		return nil, err
	}
	plan := builder.Plan()
	// Re-run automatic interpretation against the prospective bytes before
	// offering the move.
	data := bytes.Repeat([]byte{
		0xFF,
	}, plan.Edit.Size)
	copy(data, input.Data)
	for _, change := range plan.Edit.Changes {
		copy(data[change.Offset:], change.Data)
	}
	inspection := s.source(data).Inspect(data, nil)
	valid := false
	for _, candidate := range inspection.Tables {
		if candidate.Kind == kind {
			valid = candidate.Err == nil &&
				candidate.Address == plan.Destination.Start+table.Address-move.Source.Start &&
				candidate.Count == table.Count
		}
	}
	if !valid {
		return nil, edit.ErrLayout
	}
	return &MovePlan{
		commit: edit.NewCommit(
			input.Stamp(),
			"move."+string(kind),
			plan.Edit,
		),
		kind:   kind,
		source: move.Source,
		plan:   plan,
		refs:   len(move.References),
	}, nil
}

func (s *Editor) ApplyTableMove(move *MovePlan) (err error) {
	ctx := fault.Context{}
	if move != nil {
		ctx.Table = string(move.kind)
	}
	defer func() {
		err = fault.Wrap(err, "game.apply_table_move", ctx)
	}()
	if move == nil {
		return rom.ErrStale
	}
	// A manual source table cannot be relocated by an automatic plan,
	// independently of the commit's interpretation and revision checks.
	if _, manual := s.layouts[move.kind]; manual {
		return edit.ErrLayout
	}
	if err := move.commit.Apply(s.context); err != nil {
		return err
	}
	s.Refresh()
	return nil
}

// GrowPlan is an immutable preview tied to one document revision.
type GrowPlan struct {
	commit *edit.Commit
	kind   Kind
	source romwrite.Range
	plan   romwrite.WritePlan
	refs   int
	count  int
}

func (g *GrowPlan) Source() int {
	return g.source.Start
}

func (g *GrowPlan) Destination() int {
	return g.plan.Destination.Start
}

// Length is the grown image's byte length, including the stopping record.
func (g *GrowPlan) Length() int {
	return g.plan.Destination.End - g.plan.Destination.Start
}

func (g *GrowPlan) Size() int {
	return g.plan.Edit.Size
}

func (g *GrowPlan) ReferenceCount() int {
	return g.refs
}

// Count is the target record count, excluding the stopping record.
func (g *GrowPlan) Count() int {
	return g.count
}

func (g *GrowPlan) Revision() uint64 {
	return g.commit.Revision()
}

// GrowLimit reports the confirmed record limit for adding records, or zero
// when the table's addressing rules do not offer growth.
func (s *Editor) GrowLimit(kind Kind) int {
	s.Refresh()
	for _, rule := range s.definition.Rules {
		if rule.Kind == kind {
			return rule.GrowMax
		}
	}
	return 0
}

// PlanTableGrow relocates an automatically located table with added records,
// keeping the old bytes and the stopping record in place. New records copy
// the table's first record. The plan appends at the ROM end.
func (s *Editor) PlanTableGrow(
	kind Kind,
	count int,
) (result *GrowPlan, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.plan_table_grow",
			fault.Context{
				Table: string(kind),
			},
		)
	}()
	s.Refresh()
	table := s.Table(kind)
	if table == nil || table.Err != nil || table.Manual {
		return nil, edit.ErrLayout
	}
	input := s.context.Capture()
	if input.Stamp().Revision() != s.binding.Revision() {
		return nil, rom.ErrStale
	}
	growth, err := s.definition.TableGrow(input.Data, *table, count)
	if err != nil {
		return nil, err
	}
	builder := romwrite.NewBuilder(input.Data, s.protection)
	destination, err := builder.ReplaceEncoded(func(at int) ([]byte, error) {
		return growth.Encode(input.Data, at), nil
	}, growth.Sites...)
	if err != nil {
		return nil, err
	}
	plan := builder.Plan()
	// Re-run automatic interpretation against the prospective bytes before
	// offering the growth.
	data := bytes.Repeat([]byte{
		0xFF,
	}, plan.Edit.Size)
	copy(data, input.Data)
	for _, change := range plan.Edit.Changes {
		copy(data[change.Offset:], change.Data)
	}
	inspection := s.source(data).Inspect(data, nil)
	valid := false
	for _, candidate := range inspection.Tables {
		if candidate.Kind == kind {
			valid = candidate.Err == nil &&
				candidate.Address == destination+table.Address-growth.Source.Start &&
				candidate.Count == count
		}
	}
	if !valid {
		return nil, edit.ErrLayout
	}
	return &GrowPlan{
		commit: edit.NewCommit(
			input.Stamp(),
			"grow."+string(kind),
			plan.Edit,
		),
		kind:   kind,
		source: growth.Source,
		plan:   plan,
		refs:   len(growth.Sites),
		count:  count,
	}, nil
}

func (s *Editor) ApplyTableGrow(grow *GrowPlan) (err error) {
	ctx := fault.Context{}
	if grow != nil {
		ctx.Table = string(grow.kind)
	}
	defer func() {
		err = fault.Wrap(err, "game.apply_table_grow", ctx)
	}()
	if grow == nil {
		return rom.ErrStale
	}
	// A manual source table cannot be relocated by an automatic plan,
	// independently of the commit's interpretation and revision checks.
	if _, manual := s.layouts[grow.kind]; manual {
		return edit.ErrLayout
	}
	if err := grow.commit.Apply(s.context); err != nil {
		return err
	}
	s.Refresh()
	return nil
}

// TableGrowth describes one confirmed capacity increase for an existing
// table: the source extent, the external references and the pointer sites
// inside the copied bytes that follow the relocation.
type TableGrowth struct {
	Owner   romwrite.Owner
	Source  romwrite.Range
	Stride  int
	Records int
	Added   int
	Skip    int
	Sites   []romwrite.PointerSite
	Fixups  []TableFixup
}

// TableFixup is a confirmed pointer inside the table extent whose target also
// lies inside the extent; the grown image remaps it to the moved location.
type TableFixup struct {
	Site   int
	Target int
}

func (g Format) TableGrow(
	data []byte,
	table Table,
	count int,
) (TableGrowth, error) {
	for _, rule := range g.Rules {
		if rule.Kind != table.Kind {
			continue
		}
		if rule.GrowMax == 0 {
			return TableGrowth{}, fault.New(
				ErrGrowUnsupported,
				"game.table_grow_capacity",
				fault.Context{
					Table: string(table.Kind),
				},
				nil,
			)
		}
		if count <= table.Count || count > rule.GrowMax {
			return TableGrowth{}, fault.New(
				edit.ErrValue,
				"game.table_grow_count",
				fault.Context{
					Table: string(table.Kind),
					Value: new(int64(count)),
					Bounds: &fault.Bounds{
						Min: int64(table.Count + 1),
						Max: int64(rule.GrowMax),
					},
				},
				nil,
			)
		}
		source, err := rule.Extent(data, table)
		if err != nil {
			return TableGrowth{}, err
		}
		records := table.Address - source.Start + table.Count*rule.Stride
		if records+rule.Stride != source.End-source.Start {
			// Growth needs the stopping record at the extent's end.
			return TableGrowth{}, fault.Wrap(
				edit.ErrLayout,
				"game.table_terminator",
				fault.Context{
					Table: string(table.Kind),
					Range: &fault.Range{
						Offset: source.End - rule.Stride,
						Length: rule.Stride,
						Size:   len(data),
					},
				},
			)
		}
		growth := TableGrowth{
			Owner: romwrite.Owner{
				Resource: string(table.Kind),
				ID:       -1,
			},
			Source:  source,
			Stride:  rule.Stride,
			Records: table.Count,
			Added:   count - table.Count,
			Skip:    table.Address - source.Start,
		}
		for _, address := range rule.Pointers {
			if target, ok := gba.Pointer(
				data,
				address,
			); ok && target == source.Start {
				growth.Sites = append(
					growth.Sites,
					romwrite.PointerSite{
						Owner:   growth.Owner,
						Address: address,
						ExpectedWord: uint32( // #nosec G115 -- table extents are bounded by rom.MaxSize.
							0x08000000 + target,
						),
					},
				)
			}
		}
		if len(growth.Sites) == 0 {
			return TableGrowth{}, romwrite.ErrReference
		}
		for _, row := range table.Rows {
			for _, offset := range rule.PointerFields {
				growth.fixup(data, row.Address+offset, source)
			}
		}
		for _, offset := range rule.PointerFields {
			growth.fixup(data, source.End-rule.Stride+offset, source)
		}
		return growth, nil
	}
	return TableGrowth{}, edit.ErrLayout
}

// fixup records a confirmed pointer into the extent. Pointers outside the
// extent keep their values in the grown image.
func (growth *TableGrowth) fixup(
	data []byte,
	site int,
	source romwrite.Range,
) {
	target, ok := gba.Pointer(data, site)
	if !ok || target < source.Start || target >= source.End {
		return
	}
	growth.Fixups = append(
		growth.Fixups,
		TableFixup{
			Site:   site,
			Target: target,
		},
	)
}

// Encode builds the grown image at its destination: existing records, copies
// of the first record and the stopping record, with confirmed internal
// pointers remapped to the moved locations.
func (growth TableGrowth) Encode(data []byte, destination int) []byte {
	stride := growth.Stride
	records := growth.Skip + growth.Records*stride
	terminator := records + growth.Added*stride
	image := make([]byte, terminator+stride)
	existing := data[growth.Source.Start:growth.Source.End]
	copy(image, existing[:records])
	copy(image[terminator:], existing[records:])
	remap := func(target int) uint32 {
		offset := target - growth.Source.Start
		if offset >= records {
			offset += growth.Added * stride
		}
		// #nosec G115 -- destinations are bounded by rom.MaxSize.
		return uint32(0x08000000 + destination + offset)
	}
	template := bytes.Clone(existing[growth.Skip : growth.Skip+stride])
	for _, fixup := range growth.Fixups {
		word := remap(fixup.Target)
		site := fixup.Site - growth.Source.Start
		if site >= records {
			site += growth.Added * stride
		}
		binary.LittleEndian.PutUint32(image[site:], word)
		if offset := site - growth.Skip; offset >= 0 && offset < stride {
			binary.LittleEndian.PutUint32(template[offset:], word)
		}
	}
	for i := range growth.Added {
		copy(image[records+i*stride:], template)
	}
	return image
}

func (g Format) TableMove(data []byte, table Table) (romwrite.Move, error) {
	move := romwrite.Move{
		Owner: romwrite.Owner{
			Resource: string(table.Kind),
			ID:       -1,
		},
	}
	for _, rule := range g.Rules {
		if rule.Kind != table.Kind {
			continue
		}
		source, err := rule.Extent(data, table)
		if err != nil {
			return romwrite.Move{}, err
		}
		move.Source = source
		for _, address := range rule.Pointers {
			if target, ok := gba.Pointer(
				data,
				address,
			); ok &&
				target == source.Start {
				move.References = append(
					move.References,
					romwrite.Reference{
						Owner:   move.Owner,
						Address: address,
					},
				)
			}
		}
		// These fields are known pointers, rather than arbitrary pointer-shaped
		// bytes.
		for _, row := range table.Rows {
			for _, offset := range rule.PointerFields {
				if target, ok := gba.Pointer(
					data,
					row.Address+offset,
				); ok && target >= source.Start &&
					target < source.End {
					move.References = append(
						move.References,
						romwrite.Reference{
							Owner: romwrite.Owner{
								Resource: string(table.Kind),
								ID:       row.ID,
							},
							Address: row.Address + offset,
							Offset:  target - source.Start,
						},
					)
				}
			}
		}
	}
	if len(move.References) == 0 {
		return romwrite.Move{}, romwrite.ErrReference
	}
	move.Reserved = append(move.Reserved, romwrite.Range{
		Start: 0,
		End:   0xC0,
	})
	for _, rule := range g.Rules {
		for _, address := range rule.Pointers {
			move.Reserved = append(
				move.Reserved,
				romwrite.Range{
					Start: address,
					End:   address + 4,
				},
			)
		}
		other := rule.Read(
			data,
			Layout{},
			false,
			func(uint16) (string, error) {
				return "", nil
			},
		)
		if other.Err != nil {
			continue
		}
		region, err := rule.Extent(data, other)
		if err != nil {
			return romwrite.Move{}, err
		}
		move.Reserved = append(move.Reserved, region)
	}
	if g.Protected != nil {
		move.Reserved = append(move.Reserved, g.Protected(data)...)
	}
	return move, nil
}
