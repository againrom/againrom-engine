package sim

import (
	"encoding/binary"
	"fmt"

	"againrom/pkg/intmath"
)

// The form-74 suffix stores only explicit per-instance weights, each named by
// its item's place in eachOwnedItem. The in-memory owner remains
// ItemInstance/ItemStack; no sidecar is retained. A weight past the word is a
// row of the wide section.
func itemWeightFault(code uint16, present bool, weight int32) error {
	if !present && weight != 0 {
		return fmt.Errorf("absent item weight has residue %d", weight)
	}
	if code == 0 && present {
		return fmt.Errorf("empty item has explicit weight")
	}
	return nil
}

func (w *World) itemWeightsFault() (fault error) {
	w.eachOwnedItem(func(o uint32, _ itemPlace, i *ItemInstance) {
		if err := itemWeightFault(i.Code, i.WeightPresent, i.Weight); fault == nil && err != nil {
			fault = fmt.Errorf("sim: item %d: %w", o, err)
		}
	})
	return
}

func (w *World) instanceWeightSectionLen() int {
	n := 4
	w.eachOwnedItem(func(_ uint32, _ itemPlace, i *ItemInstance) {
		if i.WeightPresent {
			n += 6
		}
	})
	return n
}

func (w *World) encodeInstanceWeights(b []byte, off int) int {
	start := off
	w.eachOwnedItem(func(o uint32, _ itemPlace, i *ItemInstance) {
		if i.WeightPresent {
			binary.LittleEndian.PutUint32(b[off:], o)
			binary.LittleEndian.PutUint16(b[off+4:], intmath.Word(i.Weight))
			off += 6
		}
	})
	binary.LittleEndian.PutUint32(b[off:], uint32(off-start))
	return off + 4
}

func (w *World) decodeInstanceWeights(b []byte) error {
	if len(b)%6 != 0 {
		return fmt.Errorf("sim: invalid instance-weight span")
	}
	for off := 6; off < len(b); off += 6 {
		if binary.LittleEndian.Uint32(b[off:]) <= binary.LittleEndian.Uint32(b[off-6:]) {
			return fmt.Errorf("sim: instance-weight ordinals are not strictly increasing")
		}
	}
	// No allocation depends on a supplied ordinal or record count. Walk the
	// actual decoded population once and reject any unconsumed record.
	off := 0
	var fault error
	w.eachOwnedItem(func(o uint32, _ itemPlace, i *ItemInstance) {
		if off < len(b) && binary.LittleEndian.Uint32(b[off:]) == o {
			if i.Code == 0 {
				fault = fmt.Errorf("sim: instance-weight ordinal %d names an empty item", o)
			}
			i.WeightPresent, i.Weight = true, int32(int16(binary.LittleEndian.Uint16(b[off+4:])))
			off += 6
		}
	})
	if fault != nil {
		return fault
	}
	if off != len(b) {
		return fmt.Errorf("sim: instance-weight ordinal is outside the item population")
	}
	for i, stacks := range w.carried {
		for j, stack := range stacks {
			if (stack.Code == 0 || stack.Count == 0) && !emptyOrderedStack(stack) {
				return fmt.Errorf("sim: entity record %d: carried stack %d has invalid null slot", i, j)
			}
		}
	}
	return nil
}
