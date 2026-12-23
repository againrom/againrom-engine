package sim

import (
	"fmt"
	"testing"
)

var healGames = []bool{false, true}

// hurtComputerMage is a wounded computer mage that books Heal at cost.
func hurtComputerMage(t *testing.T, second bool, mana int32, cost uint16) *World {
	t.Helper()
	w, heal, _, _ := drawWorld(t, second, 60)
	e := &w.entities[0]
	e.Mana, e.MaxMana, e.HP = mana, 65535, e.MaxHP-10
	e.Book.Slots[heal-1].ManaCost = cost
	w.tick = scriptPassPhase
	if !second {
		// The session clock has advanced when a step reaches the sweep.
		w.tick++
	}
	return w
}

func TestComputerHealReadsTheWholeMana(t *testing.T) {
	for _, second := range healGames {
		for _, tc := range []struct {
			mana int32
			want bool
		}{{10, false}, {11, true}, {12, true}, {32767, true}, {32768, true}} {
			w := hurtComputerMage(t, second, tc.mana, 3)
			before := w.rng
			w.supportCast(0)
			if got := len(w.bookCasts) == 1; got != tc.want || w.rng != before {
				t.Errorf("second %v mana %d: cast %v, want %v; drew %v", second, tc.mana, got, tc.want, w.rng != before)
			}
		}
		// AI-1558, R2-ENGINE-3818: both games heal only in the step that runs
		// the Group pass.
		for _, tc := range []struct {
			entry uint64
			want  bool
		}{{scriptPassPhase - 1, false}, {scriptPassPhase, true}, {scriptPassPhase + 1, false}} {
			w := hurtComputerMage(t, second, 11, 3)
			w.tick = tc.entry
			Step(w, nil)
			if got := len(w.bookCasts) == 1; got != tc.want {
				t.Errorf("second %v: the step entered at tick %d healed %v, want %v", second, tc.entry, got, tc.want)
			}
		}
	}
}

// A Heal above the mana ends the attempt: no cast and no draw.
func TestComputerHealAsksNoCost(t *testing.T) {
	for _, second := range healGames {
		for _, cost := range []uint16{14, 15, 16} {
			w := hurtComputerMage(t, second, 15, cost)
			before := w.rng
			w.supportCast(0)
			if got := len(w.bookCasts) == 1; got != (cost <= 15) || w.rng != before {
				t.Errorf("second %v cost %d at mana 15: cast %v, drew %v", second, cost, got, w.rng != before)
			}
		}
	}
}

// A drawn unit above its maximum health takes the Heal arm, which asks no
// cost, so the attempt ends before the Defensive draw.
func TestComputerDrawnHealAsksNoCost(t *testing.T) {
	for _, second := range healGames {
		for _, cost := range []uint16{60, 61} {
			w, heal, _, _ := drawWorld(t, second, 60, ownUnit(2, 3, 2, 101))
			w.entities[0].Book.Slots[heal-1].ManaCost = cost
			w.supportDraw(0, []int{1}, computerSupportPolicy)
			for _, c := range w.bookCasts {
				if c.Spell != heal {
					t.Errorf("second %v cost %d: the draw went on to spell %d", second, cost, c.Spell)
				}
			}
			if got := len(w.bookCasts) == 1; got != (cost <= 60) {
				t.Errorf("second %v cost %d at mana 60: cast %v", second, cost, got)
			}
		}
	}
}

func TestComputerMageReadsNoHealPercentage(t *testing.T) {
	for _, second := range healGames {
		for _, mana := range []int32{9, 10, 11} {
			w := hurtComputerMage(t, second, mana, 3)
			w.ImportAutoHealing(7, 0)
			w.stepComputerSupport(nil)
			if got := len(w.bookCasts) == 1; got != (mana >= 11) {
				t.Errorf("second %v mana %d: cast %v", second, mana, got)
			}
		}
	}
}

func TestParticipantHealComparesWholeNumbers(t *testing.T) {
	for _, tc := range []struct {
		mana, floor int32
		want        bool
	}{{49, 50, false}, {50, 50, false}, {51, 50, true}, {0, -1, false}, {1, -1, true},
		{32767, 50, true}, {32768, 50, true}, {65535, 65534, true}, {65534, 65534, false}} {
		caster := acCaster(1, 2, 2, tc.mana, 1<<6, 0)
		caster.Owner, caster.MaxMana = SelfSlot, 65535
		caster.ActorLoad.Source = SourceActor{Class: 1, HasSpellbook: true}
		caster.ActorLoad.Source.SetNumber(NumberManaFloor, tc.floor)
		w := &World{entities: []Entity{caster}, game: newGameProfile(ScriptROM1)}
		w.ImportAutoHealing(SelfSlot, 50)
		if got := w.globalHealAllowed(0); got != tc.want {
			t.Errorf("mana %d floor %#x: allowed %v, want %v", tc.mana, uint32(tc.floor), got, tc.want)
		}
	}
}

func TestEscortHealComparesWholeNumbers(t *testing.T) {
	for _, tc := range []struct {
		hp, mana, maxMana int32
		percent           uint32
		want              bool
	}{
		{49, 9, 50, 0, false}, {49, 10, 50, 0, true}, {49, 11, 50, 0, true},
		{49, 32767, 50, 0, true}, {49, 32768, 50, 0, true},
		{49, 10, 100, 102, true}, {49, 10, 100, 103, false}, {49, 10, 100, 104, false},
		{49, 10, 32767, 50, true}, {49, 10, 40000, 50, true}, {49, 10, 40000, 101, false},
		{99, 10, 100, 1, false}, {49, 10, 100, 1, true}, {99, 10, 99, 1, true},
	} {
		t.Run(fmt.Sprint(tc), func(t *testing.T) {
			w := residueDefender(t, tc.hp, tc.mana, tc.percent)
			w.entities[1].MaxMana = tc.maxMana
			if got := w.escortHeal(1, 0); got != tc.want {
				t.Fatalf("escort heal %v, want %v", got, tc.want)
			}
		})
	}
}

// No percentage: first game full mana, or 95 percent if equipped; second 95 percent.
func TestEscortHealFloorWithoutAPercentage(t *testing.T) {
	for _, tc := range []struct {
		second      bool
		armed       bool
		hp, maxMana int32
		want        bool
	}{
		{false, false, 99, 1, false}, {false, false, 99, 3, false}, {false, false, 49, 2, true}, {false, false, 49, 4, true},
		{false, true, 99, 1, true}, {false, true, 99, 2, false}, {false, true, 99, 3, false}, {false, true, 49, 2, true},
		{true, false, 99, 1, true}, {true, false, 99, 2, false}, {true, false, 99, 3, false}, {true, false, 49, 3, true},
	} {
		w, _ := secondHealWorld(t, tc.second)
		w.autoHealing[2] = autoHealingPolicy{}
		if tc.armed {
			w.equipment[1][slotWeapon] = ItemInstance{Code: 0x0901, Kind: 1}
		}
		w.entities[0].HP, w.entities[1].MaxMana = tc.hp, tc.maxMana
		if got := w.escortHeal(1, 0); got != tc.want {
			t.Errorf("second %v armed %v health %d maximum mana %d: %v, want %v", tc.second, tc.armed, tc.hp, tc.maxMana, got, tc.want)
		}
	}
}

func TestSecondGameHumanHealReadsTheWholeMana(t *testing.T) {
	for _, tc := range []struct {
		mana int32
		cost uint16
		want bool
	}{{4, 3, false}, {5, 3, true}, {6, 3, true}, {19, 20, false}, {20, 20, true}, {21, 20, true},
		{32767, 3, true}, {32768, 3, true}} {
		w, _, heal := computerSupportFixture(t, true, SelfSlot, 0, tc.mana, true, false, 3)
		e := &w.entities[0]
		e.MaxMana, e.HP, e.Book = 65535, e.MaxHP-10, Spellbook{}
		for i := range w.spells {
			if w.spells[i].ID == heal {
				w.spells[i].ManaCost = int32(tc.cost)
			}
		}
		w.supportCast(0)
		if got := len(w.bookCasts) == 1; got != tc.want {
			t.Errorf("mana %d cost %d: cast %v, want %v", tc.mana, tc.cost, got, tc.want)
		}
	}
}
