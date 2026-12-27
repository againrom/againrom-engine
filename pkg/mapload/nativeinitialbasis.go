package mapload

import (
	"encoding/binary"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// nativeInitialBase records only the fresh constructor's established prefix.
// UNIT-CTOR-004 joins Unit Base initialization to SAV-1032 and
// SAV-HUMGAPS-449. Human skills 1..5 have separate maintained producers.
// The final two bytes remain unknown; this function never replays on rebuild.
func nativeInitialBase(skills *[data.SkillSlots]int32) sim.NativeActorBasis {
	b := sim.NativeActorBasis{BasePresent: true, BaseKnown: 0x003fffff, DefencePresent: true, DefenceKnown: 1 << 16}
	if skills != nil {
		for i := 1; i < data.SkillSlots; i++ {
			binary.LittleEndian.PutUint16(b.Base[2+2*i:4+2*i], uint16(skills[i]))
		}
	}
	return b
}

// buildRules is t's build rules; no table has the zero rules.
func buildRules(t *Table) sim.BuildRules {
	if t == nil {
		return sim.BuildRules{}
	}
	return t.Build
}

func nativeInitialModifier(b sim.NativeActorBasis, worn *[sim.EquipSlots]sim.ItemInstance, t *Table, general int32, humanoid, fighter bool, extra ...sim.Position) sim.NativeActorBasis {
	b = b.WithModifier([64]byte{})
	for slot, item := range sim.Worn(worn, extra...) {
		kind := item.Kind
		item = SourceConstructedItem(item, t)
		item.Kind = kind
		if slot < sim.EquipSlots {
			worn[slot] = item
		}
		b = sim.UpdateNativeEquipmentBasis(b, item, sim.NativeModifierAttach, general, humanoid, sim.NativeClass{Present: true, Fighter: fighter}, buildRules(t))
	}
	if humanoid && b.ModifierByteKnown(58) {
		b.Defence[16] = b.Modifier[58]
	}
	return b
}
