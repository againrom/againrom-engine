package sim

import "testing"

// Give All has no bound in the first game (TRIG-GIVEALL-025). The second game
// reads the receiver's entry count once: below 1024 the whole pack moves, past
// 1024 too; from 1024 on the receiver keeps its pack and the giver's goods are
// lost (R2-ENGINE-2344).
func TestGiveAllReadsTheReceiversBound(t *testing.T) {
	const giver, receiver EntityID = 1, 2
	codes := func(n, from int) []uint16 {
		out := make([]uint16, n)
		for i := range out {
			out[i] = uint16(from + i)
		}
		return out
	}
	for _, tc := range []struct {
		name     string
		dialect  ScriptDialect
		held     int
		receives int
	}{
		{"first game at the bound", ScriptROM1, 1024, 1027},
		{"second game below", ScriptROM2, 1023, 1026},
		{"second game at the bound", ScriptROM2, 1024, 1024},
	} {
		pour := ScriptInstant{Op: ScriptInstantGiveAll, Unit: giver, HasUnit: true, Unit2: receiver, HasUnit2: true}
		s := fireOnce(t, []ScriptInstant{pour}, 0)
		w, err := NewStockedWorld(1, cyBounds, ModeCanonical, Terrain{},
			[]Entity{{ID: giver, X: 1, Y: 1}, {ID: receiver, X: 2, Y: 2}}, s, Relations{}, nil,
			[]Stock{{ID: giver, Items: codes(3, 0x3000)}, {ID: receiver, Items: codes(tc.held, 0x1000)}})
		if err != nil {
			t.Fatal(err)
		}
		w.game = newGameProfile(tc.dialect)
		w.runInstant(pour)
		got, _ := w.CarriedStacks(receiver)
		left, _ := w.CarriedStacks(giver)
		if len(got) != tc.receives || len(left) != 0 {
			t.Errorf("%s: receiver holds %d entries, giver %d; want %d and 0", tc.name, len(got), len(left), tc.receives)
		}
	}
}
