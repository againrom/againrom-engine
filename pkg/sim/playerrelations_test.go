package sim

import (
	"bytes"
	"slices"
	"testing"

	"againrom/pkg/rules"
)

func TestScriptsReadAndChangeRelations(t *testing.T) {
	// relate runs one set_relation in an event and says what was refused.
	relate := func(t *testing.T, w *World, from, to int64, relation rules.Relation) (refused string) {
		t.Helper()
		inEvent(t, w, func(e RuleEvent) {
			var err error
			if refused, err = e.Act.SetRelation(from, to, relation); err != nil {
				t.Fatal(err)
			}
			if got, err := e.Units.Relation(from, to); refused == "" && (err != nil || got != relation) {
				t.Fatalf("%d treats %d as %d %v, want %d", from, to, got, err, relation)
			}
		})
		return refused
	}
	const side, gone = 4, 7
	eachGame(t, func(t *testing.T, second bool) {
		w := asWorld(t, second, asFighter(1, SelfSlot, 3, 3), asFoe(2, 40, 40), asFighter(3, side, 20, 20), asFighter(4, gone, 30, 30))
		w.SeatHuman(SelfSlot)
		w.SeatHuman(gone)
		w.leaves[gone] = playerLeft
		units := NewScriptUnits(w, nil)
		want := []rules.Player{{ID: SelfSlot, Human: true, Playing: true, Units: 1}, {ID: side, Playing: true, Units: 1},
			{ID: asSide, Playing: true, Units: 1}, {ID: gone, Human: true, Units: 1}}
		if got, err := units.Players(); err != nil || !slices.Equal(got, want) {
			t.Fatalf("players %+v %v, want %+v", got, err, want)
		}
		units.SetViewer(SelfSlot)
		for i := range want[1:] {
			want[i+1].Units = rules.UnitsUntold
		}
		if got, err := units.Players(); err != nil || !slices.Equal(got, want) {
			t.Fatalf("a window reads players %+v %v, want %+v", got, err, want)
		}
		if got, err := units.Relation(gone, gone); err != nil || got != rules.RelationAlly {
			t.Fatal("a player and himself", got, err)
		}
		for _, n := range []int64{-1, 0, 9, 1 << 40} {
			if _, err := units.Relation(SelfSlot, n); err == nil {
				t.Fatal("a relation to no player", n)
			}
		}

		const high = 0x54
		w.relations.Set(side, SelfSlot, high|3)
		if got, _ := units.Relation(side, SelfSlot); got != rules.RelationHostile {
			t.Fatal("the hostile bit does not win", got)
		}
		for _, relation := range []rules.Relation{rules.RelationAlly, rules.RelationNeutral, rules.RelationHostile, rules.RelationHostile} {
			if why := relate(t, w, side, SelfSlot, relation); why != "" || w.relations.Byte(side, SelfSlot) != high|byte(relation) || w.relations.Byte(SelfSlot, side) != 0 {
				t.Fatalf("relation %d: %q, cells %#x and %#x", relation, why, w.relations.Byte(side, SelfSlot), w.relations.Byte(SelfSlot, side))
			}
		}

		refuse := func(want string, from, to int64, relation rules.Relation) {
			t.Helper()
			before, draws := mustMarshal(t, w), w.RandomState()
			if why := relate(t, w, from, to, relation); why != want || w.RandomState() != draws || !bytes.Equal(before, mustMarshal(t, w)) {
				t.Fatalf("%d to %d: %q, want %q and nothing changed", from, to, why, want)
			}
		}
		for _, pair := range [][2]int64{{SelfSlot, SelfSlot}, {SelfSlot, 9}, {9, SelfSlot}, {gone, side}, {side, gone}, {0, side}, {-1, side}, {side, 1 << 40}} {
			refuse("owner", pair[0], pair[1], rules.RelationHostile)
		}
		// The new unit without a named owner goes to the side the first person
		// treats as hostile by the same reading.
		if slot, ok := w.spawnOwner(rules.UnitOwnerChoice{}); !ok || slot != asSide {
			t.Fatal("the hostile side is", slot, ok)
		}
		if why := relate(t, w, SelfSlot, side, rules.RelationHostile); why != "" {
			t.Fatal(why)
		}
		if slot, ok := w.spawnOwner(rules.UnitOwnerChoice{}); !ok || slot != side {
			t.Fatal("the hostile side is now", slot, ok)
		}
		w.SetNetworkSession(true)
		refuse("diplomacy", SelfSlot, side, rules.RelationAlly)
		if why := relate(t, w, side, SelfSlot, rules.RelationAlly); why != "" {
			t.Fatal("a computer's own row in a network game:", why)
		}
		w.build.SessionFixedDiplomacy, w.build.SessionMap, w.build.GameType = true, true, GameDeathmatch
		refuse("diplomacy", side, SelfSlot, rules.RelationNeutral)

		// A guard of a neutral side fights once its side is hostile, and lets go
		// when it is an ally. The World loaded in the fight goes the same way.
		hero := asFighter(1, SelfSlot, 3, 3)
		hero.DamageBase = 0
		w = asWorld(t, second, hero, asFighter(2, side, 40, 40))
		w.scripted.words = spawnWords{}
		guard, why := spawnAt(t, w, "walker", cell{5, 3}, side)
		if guard == 0 {
			t.Fatal(why)
		}
		// Only a unit with a definition turns the sides hostile by its blow.
		w.entities[indexOfEntity(w.entities, guard)].TypeID = 70
		w.relations.Set(side, SelfSlot, high)
		worlds := []*World{w}
		run := func(steps int, each func(fights bool)) {
			t.Helper()
			for n := range steps {
				for _, on := range worlds {
					Step(on, nil)
				}
				if last := worlds[len(worlds)-1]; last.Hash() != w.Hash() {
					t.Fatal("the loaded World differs at step", n)
				}
				e := entityAt(t, w, guard)
				each(e.HasAttackTarget)
			}
		}
		change := func(from, to int64, relation rules.Relation) {
			t.Helper()
			for _, on := range worlds {
				if why := relate(t, on, from, to, relation); why != "" {
					t.Fatal(why)
				}
			}
		}
		run(100, func(fights bool) {
			if fights {
				t.Fatal("a neutral side attacks")
			}
		})
		change(side, SelfSlot, rules.RelationHostile)
		fought := false
		run(200, func(fights bool) { fought = fought || fights })
		if !fought || entityAt(t, w, 1).HP == hero.HP {
			t.Fatal("the hostile side does not attack", fought)
		}
		if w.relations.Byte(side, SelfSlot) != high|relationHostile || !w.relations.Hostile(SelfSlot, side) {
			t.Fatalf("a blow left the cells %#x and %#x", w.relations.Byte(side, SelfSlot), w.relations.Byte(SelfSlot, side))
		}
		cold := mustUnmarshal(t, mustMarshal(t, w))
		cold.scripted.words = spawnWords{}
		worlds = append(worlds, cold)
		change(side, SelfSlot, rules.RelationAlly)
		change(SelfSlot, side, rules.RelationAlly)
		run(300, func(bool) {})
		run(100, func(fights bool) {
			if fights {
				t.Fatal("an ally is chosen again")
			}
		})
		if cold.relations.Byte(side, SelfSlot) != high|relationLocked {
			t.Fatalf("the loaded cell is %#x", cold.relations.Byte(side, SelfSlot))
		}
	})
}
