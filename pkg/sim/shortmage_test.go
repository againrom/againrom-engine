package sim

import "testing"

func shortMageWorld(t *testing.T, second bool, mutate func(*Entity)) *World {
	t.Helper()
	mage := withdrawalFighter(1, SelfSlot, 20, 20, 100)
	mage.Humanoid, mage.Reach = true, 1
	mutate(&mage)
	foe := withdrawalFighter(2, 3, 25, 20, 100)
	w := engWorld(t, engRel(t, [3]uint32{SelfSlot, 3, relationHostile}, [3]uint32{3, SelfSlot, relationHostile}), mage, foe)
	if second {
		w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
	}
	return w
}

// The second game's standing attack refuses a unit with the mage bit, not a
// unit with mana, when its attack range is below 2 (R2-ENGINE-2876), and its
// group attack order leaves the same unit out whatever its book holds
// (R2-ENGINE-2873).
func TestSecondGameShortRangeMageIsTheMageBitWithRangeBelowTwo(t *testing.T) {
	for _, tc := range []struct {
		name   string
		second bool
		mutate func(*Entity)
		want   bool
	}{
		{"mage bit, reach 1", true, func(e *Entity) { e.NativeClass = NativeClass{Present: true} }, true},
		{"mage bit, reach 2", true, func(e *Entity) { e.NativeClass, e.Reach = NativeClass{Present: true}, 2 }, false},
		{"mana without the mage bit", true, func(e *Entity) { e.MaxMana, e.Mana = 50, 50; e.NativeClass = NativeClass{Present: true, Fighter: true} }, false},
		{"mage bit without mana", true, func(e *Entity) { e.NativeClass = NativeClass{Present: true} }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := shortMageWorld(t, tc.second, tc.mutate)
			if got := w.engageRefused(0, true); got != tc.want {
				t.Fatalf("standing attack refused = %t, want %t", got, tc.want)
			}
			if got := w.stafflessHealer(0); got != tc.want {
				t.Fatalf("left out of a group attack = %t, want %t", got, tc.want)
			}
		})
	}
}
