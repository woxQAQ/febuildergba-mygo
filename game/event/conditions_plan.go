package event

import (
	"slices"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

type ConditionPlan struct {
	commit      *edit.Commit
	chapter     int
	pointer     int
	before      int
	after       int
	plan        romwrite.WritePlan
	uses        []int
	inventories []InventoryChange
}

func (e *ConditionPlan) Destination() int {
	return e.plan.Destination.Start
}

func (e *ConditionPlan) Length() int {
	return e.plan.Destination.End - e.plan.Destination.Start
}

func (e *ConditionPlan) Before() int {
	return e.before
}

func (e *ConditionPlan) After() int {
	return e.after
}

func (e *ConditionPlan) Uses() []int {
	return slices.Clone(e.uses)
}
