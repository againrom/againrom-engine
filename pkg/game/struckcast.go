package game

import (
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/savedclass"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// A struck cast is a weapon's spell whose effect goes on the struck unit
// without the spell's area (DIV-7054), or that a blow casts by a chance
// (DIV-7156). The original has none, so its files hold none: a map with one is
// an extended map, a save with one is SAVX, and so is a character file, whose
// original part leaves the spell out.

// struckCastOp names a struck cast in the refusal of an original map.
var struckCastOp = scriptprofile.ExtendedOp{Name: "struck cast", Word: "editor.script.limit.struckcast"}

// struckCasts counts m's item recipes that hold a struck cast.
func struckCasts(m *mapedit.Editor) (n int) {
	view, err := m.View()
	if err != nil {
		return 0
	}
	for _, r := range view.Enchantments {
		if shopstock.CastMarked(shopstock.OperandLow(r.SpellRaw)) && r.X == 0 && r.Y == 0 {
			n++
		}
	}
	return n
}

// struckCastRefusal is the refusal of original map next that holds more struck
// casts than before, nil for none.
func struckCastRefusal(before, next *mapedit.Editor) error {
	n, held := struckCasts(next), 0
	if n != 0 && before != nil {
		held = struckCasts(before)
	}
	if n <= held {
		return nil
	}
	return &mapedit.ScriptLimitError{Limit: mapedit.LimitExtendedOnly, Got: int64(n), Op: struckCastOp}
}

// saveHoldsStruckCast reports a save an item of which holds a struck cast.
func saveHoldsStruckCast(doc sav.DocumentData) bool {
	return slices.ContainsFunc(doc.Objects, func(r sav.DocumentRecordData) bool {
		if r.Class != savedclass.EffectName {
			return false
		}
		kind, kindErr := savedStructureValue(&r, "E3C")
		operand, err := savedStructureValue(&r, "E40")
		return kindErr == nil && err == nil && kind == shopstock.CastKind && shopstock.CastMarked(shopstock.OperandLow(operand))
	})
}

// withoutStruckCast is item without its struck cast, at the price of what is
// left.
func withoutStruckCast(item sim.ItemInstance, t *mapload.Table) sim.ItemInstance {
	if !item.CastMarked() {
		return item
	}
	item = item.Clone()
	item.Effects = slices.DeleteFunc(item.Effects, func(e sim.ItemEffect) bool { return e.Kind == shopstock.CastKind })
	item.SourceEquipment.Spell = sim.SourceItemSpell{}
	item.Price = mapload.RepriceItemInstance(item, t)
	return item
}
