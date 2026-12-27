package data

import (
	"againrom/pkg/intmath"
	"againrom/pkg/sim"
)

func FoldWear(e Equipment, shapes, materials ScaleTable, shields, armors Collection) EquipMod {
	var mod EquipMod
	for i := range sim.Worn(&e.code) {
		n := i + 1
		code, _ := e.Code(n) // n is always 1..12; the discarded bool is a
		// fact about the slot number n, not about this fold (HeroBodyFor's
		// own precedent, equip.go).
		foldPiece(&mod, code, shapes, materials, shields, armors)
	}
	return mod
}

// FoldLayers is the contribution of clothing layers worn beside the twelve
// slots: each code adds its defence and absorption exactly as a worn item of its
// table does, so a layer enters the same EquipMod sum.
func FoldLayers(mod *EquipMod, codes []ItemCode, shapes, materials ScaleTable, shields, armors Collection) {
	for _, code := range codes {
		foldPiece(mod, code, shapes, materials, shields, armors)
	}
}

func foldPiece(mod *EquipMod, code ItemCode, shapes, materials ScaleTable, shields, armors Collection) {
	switch code.Family() {
	case ItemShield:
		if shields == nil {
			return
		}
		piece, err := ShieldFromCode(code, shapes, materials, shields)
		if err == nil {
			mod.Defence = intmath.Add32(mod.Defence, piece.Defence)
			mod.Absorption = intmath.Add32(mod.Absorption, piece.Absorption)
		}
	default:
		if armors == nil {
			return
		}
		piece, err := ArmorFromCode(code, shapes, materials, armors)
		if err == nil {
			mod.Defence = intmath.Add32(mod.Defence, piece.Defence)
			mod.Absorption = intmath.Add32(mod.Absorption, piece.Absorption)
		}
	}
}
