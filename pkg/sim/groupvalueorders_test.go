package sim

import (
	"bytes"
	"fmt"
	"testing"
)

// valueOrderWorld holds player 3's two units in authored group 20, the player's
// two heroes in authored group 7, one hostile unit near each pair and nothing
// else of either player.
func valueOrderWorld(t *testing.T, second bool) *World {
	t.Helper()
	h1 := engFighter(1, SelfSlot, 5, 5)
	h1.TypeID, h1.Group = HumanTypeID, 7
	h2 := engFighter(2, SelfSlot, 7, 5)
	h2.TypeID, h2.Group = HumanTypeID, 7
	g1 := engFighter(10, 3, 30, 30)
	g1.Group = 20
	g2 := engFighter(11, 3, 32, 30)
	g2.Group = 20
	foe := engFighter(4, 2, 6, 8)
	foe2 := engFighter(6, 2, 31, 33)
	rel := engRel(t, [3]uint32{2, SelfSlot, 1}, [3]uint32{SelfSlot, 2, 1}, [3]uint32{2, 3, 1}, [3]uint32{3, 2, 1})
	w := engWorld(t, rel, h1, h2, g1, g2, foe, foe2)
	w.SetMainHeroes([]EntityID{1, 2})
	if second {
		asSecondGame(t, w)
	}
	return w
}

// valueOrderRegistry is every registry Group's words, selector and members.
func valueOrderRegistry(w *World) []byte {
	var b bytes.Buffer
	for _, g := range w.savedGroups.Groups {
		b.Write(g.AI[:])
		fmt.Fprintf(&b, "%d/%d:", g.Selector, len(g.Members))
		for _, m := range g.Members {
			fmt.Fprintf(&b, "%d,", m.Entity)
		}
	}
	return b.Bytes()
}

// valueOrders are the orders of action 6 the story names, and the three that
// name a unit.
var valueOrders = []int32{1, 2, 3, 4, 5, 10, 11, 14, 15, 17, 18}

func valueOrderInstant(sel uint32, order int32) ScriptInstant {
	return ScriptInstant{Op: ScriptInstantGroupOrder, Group: sel, HasGroup: true, HasUnit: true, Unit: 4,
		Args: [scriptParams]int32{order, 12, 12}}
}

func stepValueOrderWorld(w *World, steps int) {
	for i := 0; i < steps; i++ {
		Step(w, nil)
	}
}

// The authored group of exactly the members is ordered; the two values are
// not: through either value no order is carried out, so 150 steps later the
// world and every Group record equal the world no order was given to, in both
// games.
func TestReservedGroupValuesCarryNoOrderToTheirMembers(t *testing.T) {
	for _, second := range []bool{false, true} {
		idle := valueOrderWorld(t, second)
		stepValueOrderWorld(idle, 150)
		for _, value := range []uint32{0xffffff03, 0xfffffffe, 0xffffff01} {
			for _, order := range valueOrders {
				w := valueOrderWorld(t, second)
				w.runInstant(valueOrderInstant(value, order))
				stepValueOrderWorld(w, 150)
				if w.Hash() != idle.Hash() || !bytes.Equal(valueOrderRegistry(w), valueOrderRegistry(idle)) {
					t.Errorf("second=%v: order %d through %d changed the world", second, order, value)
				}
			}
		}
		for _, c := range []struct{ authored uint32 }{{20}, {7}} {
			w := valueOrderWorld(t, second)
			w.runInstant(valueOrderInstant(c.authored, 2))
			stepValueOrderWorld(w, 150)
			if w.Hash() == idle.Hash() {
				t.Errorf("second=%v: the authored control group %d was not ordered", second, c.authored)
			}
		}
	}
}

// An order through a value, a save between it and the arrival, and a load: the
// resumed world stays equal to the world no order was given to.
func TestReservedGroupOrderAcrossSaveAndLoad(t *testing.T) {
	for _, second := range []bool{false, true} {
		idle := valueOrderWorld(t, second)
		stepValueOrderWorld(idle, 150)
		for _, value := range []uint32{0xffffff03, 0xfffffffe} {
			w := valueOrderWorld(t, second)
			w.runInstant(valueOrderInstant(value, 4))
			stepValueOrderWorld(w, 20)
			form, err := w.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			var back World
			if err := back.UnmarshalBinary(form); err != nil {
				t.Fatal(err)
			}
			back.SetMainHeroes([]EntityID{1, 2})
			stepValueOrderWorld(&back, 130)
			if back.Hash() != idle.Hash() {
				t.Errorf("second=%v: the order through %d came back after LOAD", second, value)
			}
		}
	}
}
