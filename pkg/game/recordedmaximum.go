package game

import (
	"math"

	"againrom/pkg/formats/sav"
)

// settleRecordedMaximum sets the negative maximum of health of each unit at no
// health in doc to 0, which LOAD admits, and reports a change. doc is the
// records of a mission file read with its rows, which state no maximum: the
// word of the record says all. That of a living unit is unsigned.
func settleRecordedMaximum(doc *sav.DocumentData) bool {
	changed := false
	for i := range doc.Objects {
		record := &doc.Objects[i]
		if record.Class != "Unit" && record.Class != "Human" && record.Class != "Humanoid" {
			continue
		}
		health, err := savedStructureValue(record, "Health")
		most, missing := savedStructureValue(record, "HealthMax")
		lives := health != 0 && health <= math.MaxInt16
		if err != nil || missing != nil || lives || most <= math.MaxInt16 || most > math.MaxUint16 {
			continue
		}
		mustSetValue(record, "HealthMax", 0)
		changed = true
	}
	return changed
}
