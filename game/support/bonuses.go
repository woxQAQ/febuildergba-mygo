package support

import (
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// BonusKind follows the native six unsigned-byte bonus fields. Values are the
// raw contributions per support level; the engine halves the accumulated sum.
type BonusKind uint8

const (
	AttackBonus BonusKind = iota
	DefenseBonus
	HitBonus
	AvoidBonus
	CriticalBonus
	DodgeBonus
)

const (
	bonusStride   = 8
	maxBonusRows  = 256
	bonusResource = "support_bonuses"
)

// AffinityBonuses retains native row identity, including repeated affinity IDs.
// Only the first matching row contributes to the engine's lookup.
type AffinityBonuses struct {
	Index     int
	Address   int
	Affinity  uint8
	Values    [6]uint8
	Effective bool
}

type bonusTable struct {
	address int
	raw     []byte
	err     error
}

func (f Format) bonuses(data []byte) (table bonusTable) {
	at, valid := gba.Pointer(data, f.BonusPointer)
	if !valid || at < 0xC0 || at%4 != 0 {
		table.err = ErrData
		return
	}
	table.address = at
	for index := 0; index <= maxBonusRows; index++ {
		row := at + index*bonusStride
		if !gba.Within(data, row, bonusStride) {
			break
		}
		table.raw = append(table.raw, data[row:row+bonusStride]...)
		if data[row] == 0 {
			return
		}
	}
	table.err = ErrData
	return
}

func (f Format) bonusClaims(data []byte) []romwrite.Claim {
	if f.BonusPointer < 0xC0 || !gba.Within(data, f.BonusPointer, 4) {
		return nil
	}
	owner := romwrite.Owner{
		Resource: bonusResource,
	}
	result := []romwrite.Claim{
		{
			Start: f.BonusPointer,
			End:   f.BonusPointer + 4,
			Owner: owner,
			Site:  true,
		},
	}
	if table := f.bonuses(data); len(table.raw) > 0 {
		result = append(result, romwrite.Claim{
			Start: table.address,
			End:   table.address + len(table.raw),
			Owner: owner,
		})
	}
	return result
}
