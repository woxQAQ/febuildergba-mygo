package components

import (
	"fmt"

	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// OwnerLabel names a claimed resource without interpreting it: the catalog
// already holds one label per resource, and the ID distinguishes the row. An ID
// below zero is the resource itself, which is how declarations name a table root.
func OwnerLabel(owner romwrite.Owner) string {
	if owner.Resource == "" {
		return ""
	}
	name := locales.Label(owner.Resource)
	if owner.ID >= 0 {
		return fmt.Sprintf("%s %d", name, owner.ID)
	}
	return name
}
