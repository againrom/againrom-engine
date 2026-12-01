package sim

import (
	"encoding/binary"
	"testing"
)

// adWorld stands one computer unit in a Group with dirty command fields.
func adWorld(t *testing.T, second bool) (*World, int) {
	t.Helper()
	m := asFoe(asFoeA, 20, 20)
	m.Group, m.Reach = 10, 3
	w := asWorld(t, second, asFighter(asHero, SelfSlot, 5, 5), m)
	i := indexOfEntity(w.entities, asFoeA)
	o := w.ensureSavedOrder(i)
	binary.LittleEndian.PutUint32(o.Raw[0x50:], 1)
	binary.LittleEndian.PutUint32(o.Raw[0x60:], 7)
	o.Raw[0x14], o.Raw[8] = 99, 1
	w.entities[i].X, w.entities[i].Y = 21, 22
	return w, i
}

// Opcode 6 selectors 1 and 18 reset each member's command fields (+0x50
// and +0x60 zero, +0x14 the range byte, +0x08 zero), then give it order 0xb
// at its own cell (R2-ENGINE-2191).
func TestAreaDefenceResetsEachMembersCommandFields(t *testing.T) {
	for _, sel := range []int32{1, subCommandDwell} {
		w, i := adWorld(t, true)
		w.runInstant(ScriptInstant{Op: ScriptInstantGroupOrder, Group: 10, HasGroup: true,
			Args: [scriptParams]int32{sel, 4}})
		o := w.savedOrder(asFoeA)
		if o == nil {
			t.Fatalf("selector %d: no saved order", sel)
		}
		if got := binary.LittleEndian.Uint32(o.Raw[0x50:]); got != 0 {
			t.Errorf("selector %d: command +0x50 is %d, want 0", sel, got)
		}
		if got := binary.LittleEndian.Uint32(o.Raw[0x60:]); got != 0 {
			t.Errorf("selector %d: command +0x60 is %d, want 0", sel, got)
		}
		if want := uint8(w.attackRange(i)); o.Raw[0x14] != want || o.Raw[8] != 0 {
			t.Errorf("selector %d: command +0x14 %d, +8 %d, want %d and 0", sel, o.Raw[0x14], o.Raw[8], want)
		}
		if o.State != 0xb || w.entities[i].ActorState != 0xb {
			t.Errorf("selector %d: order %#x, state %#x, want 0xb", sel, o.State, w.entities[i].ActorState)
		}
		if got := binary.LittleEndian.Uint16(o.Raw[:]); got != 21|22<<8 {
			t.Errorf("selector %d: command cell %#x, want the member's own (21,22)", sel, got)
		}
	}
}
