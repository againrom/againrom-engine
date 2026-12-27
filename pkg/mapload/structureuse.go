package mapload

import (
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

// PointerSlots is the action slot of each map object, by object index, that
// a type-11c record with a nonzero gate names; the last record wins
// (R2-ENGINE-512). The slot counts the first Position action nodes that
// RuntimeAction admits, the compiler's own source slot (R2-ENGINE-520), and
// may be 0. An object no record names holds PointerUnnamed; a map without
// such a record gives nil.
func PointerSlots(m *alm.Map) []int32 {
	if m == nil {
		return nil
	}
	recs, ok := m.StructureActions()
	if !ok {
		return nil
	}
	src, err := m.Script()
	if err != nil {
		return nil
	}
	return pointerSlots(m.Objects, recs, src.Actions)
}

func pointerSlots(objects []alm.Object, recs []alm.StructureAction, actions []alm.ScriptNode) []int32 {
	var out []int32
	for _, r := range recs {
		slot, ok := actionSlot(actions, r.Position)
		if r.Gate == 0 || !ok {
			continue
		}
		for i, o := range objects {
			if StructureKey(o) != r.ID || !sim.PointerKind(uint16(byte(o.LoadKind()))) {
				continue
			}
			if out == nil {
				out = slices.Repeat([]int32{sim.PointerUnnamed}, len(objects))
			}
			out[i] = slot
		}
	}
	return out
}

// actionSlot is the compiler's source slot of the action node at position: the
// count of earlier nodes RuntimeAction admits (R2-ENGINE-520, R2-ENGINE-1670).
// ok is false for a position past the action array.
func actionSlot(actions []alm.ScriptNode, position uint32) (int32, bool) {
	if uint64(position) >= uint64(len(actions)) {
		return 0, false
	}
	slot := int32(0)
	for _, n := range actions[:position] {
		if RuntimeAction(n) {
			slot++
		}
	}
	return slot, true
}

// StructureUseMetadata resolves the two named original potion identities from
// the installed table. Only their ordinary one-shot pool effects are admitted.
func StructureUseMetadata(s *sim.Structure, kind uint16, table *Table) {
	// The shop discriminator reads the word, the table the byte (ALM-CLS-037).
	if !DefaultKeepsOnZeroWord(uint32(byte(kind))) {
		kind = uint16(byte(kind))
	}
	if s.Kind != kind && sim.PointerKind(kind) {
		s.UseAmount = sim.PointerUnnamed
	}
	s.Kind = kind
	if kind != 15 && kind != 16 {
		return
	}
	name, effect := "Potion Big Healing", uint8(6)
	if kind == 16 {
		name, effect = "Potion Big Mana", 9
	}
	row := MagicItemRowByName(table, name)
	if row == 0 {
		return
	}
	item := ItemInstanceFromCode(uint16(0x0e00|row), table)
	if len(item.Effects) == 1 && item.Effects[0].Kind == effect && (item.Effects[0].Mode == 0 || item.Effects[0].Mode == 8) && item.Effects[0].Operand <= 2147483647 {
		s.UseAmount = int32(item.Effects[0].Operand)
	}
}
