package game

import (
	"math"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// settleNegativeMaximum sets a negative maximum health of a current actor to
// 0, which LOAD admits; only a mod's row gave one.
func settleNegativeMaximum(doc *sav.DocumentData) (bool, error) {
	a, err := readCurrentActions(doc)
	if err != nil || a == nil {
		return false, nil // LOAD refuses a broken record where it reads it.
	}
	changed := false
	for _, b := range a.Bindings {
		v, present := a.Values[b.ID]
		if !present || b.Structure || b.Missing || b.Object == 0 || int(b.Object) > len(doc.Objects) {
			continue
		}
		record := &doc.Objects[b.Object-1]
		if record.Class != "Unit" && record.Class != "Human" && record.Class != "Humanoid" {
			continue
		}
		word, hpErr := savedStructureValue(record, "Health")
		top, maxErr := savedStructureValue(record, "HealthMax")
		if hpErr != nil || maxErr != nil || max(word, top) > math.MaxUint16 {
			continue
		}
		health, most, err := sim.CurrentActorHealthFromWords(uint16(word), uint16(top), v.Widths)
		if err != nil || sim.LifeNonNegative.Holds(int64(most), 0, false) {
			continue
		}
		savedObjectSetValue(record, "HealthMax", 0)
		v.Widths = slices.DeleteFunc(slices.Clone(v.Widths), func(x sim.ActorNumericResidue) bool { return x.Field == 1 })
		if stage, err := savedStructureValue(record, "Stage"); err == nil && stage == uint32(sim.DecayNone) && sim.LifeDecaying.Holds(int64(health), 0, false) {
			v.CheatKilled = true
		}
		a.Values[b.ID], changed = v, true
	}
	if !changed {
		return false, nil
	}
	return true, writeCurrentActions(doc, a)
}
