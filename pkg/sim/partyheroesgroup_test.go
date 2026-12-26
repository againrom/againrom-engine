package sim

import (
	"bytes"
	"slices"
	"testing"
)

func init() {
	worldMethods = append(worldMethods, "SetMainHeroes", "SetStartingHero")
	slices.Sort(worldMethods)
	worldWriters = append(worldWriters, "SetMainHeroes", "SetStartingHero")
}

// partyGroup is the party group value written out, as sim tests import only the
// standard library; the binder and editor tests pin it to the shared constant.
const partyGroup uint32 = 0xfffffffe

// partyHeroesWorld holds two party heroes (the player's persistent-band
// actors, one in an authored group), a party-owned animal outside the band,
// an enemy of the same band and an enemy group member. The second game's
// variant runs the same fixture.
func partyHeroesWorld(t *testing.T, second bool) *World {
	t.Helper()
	h1 := engFighter(1, SelfSlot, 5, 5)
	h1.TypeID, h1.Group = HumanTypeID, 7
	h2 := engFighter(2, SelfSlot, 7, 5)
	h2.TypeID = HeroTypeID(true, true)
	pet := engFighter(3, SelfSlot, 9, 5)
	foe := engFighter(4, 2, 40, 40)
	foe.TypeID = HumanTypeID
	grunt := engFighter(5, 3, 50, 50)
	grunt.Group = 20
	merc := engFighter(6, SelfSlot, 11, 5)
	merc.TypeID = HumanTypeID
	w := engWorld(t, engRel(t), h1, h2, pet, foe, grunt, merc)
	w.SetMainHeroes([]EntityID{1, 2})
	if second {
		asSecondGame(t, w)
	}
	return w
}

const playerGroupBase uint32 = 0xffffff00

// The Player's group value names every live unit of one player, a hired
// mercenary and an animal included, and nothing of any other player.
func TestPlayerGroupCountsExactlyThatPlayersUnits(t *testing.T) {
	partyHeroesGames(t, func(t *testing.T, second bool) {
		w := partyHeroesWorld(t, second)
		for value, want := range map[uint32]int32{playerGroupBase + SelfSlot: 4, playerGroupBase + 2: 1, playerGroupBase + 3: 1} {
			if got := partyGroupCount(t, w, second, value); got != want {
				t.Errorf("group value %d counts %d, want %d", value, got, want)
			}
		}
	})
}

// partyGroupCount is the count check of value read once on w.
func partyGroupCount(t *testing.T, w *World, second bool, value uint32) int32 {
	t.Helper()
	check := groupCheck(0, value)
	w.script = mustScript(t, []ScriptCheck{check}, nil, nil)
	if second {
		w.script = secondGameScript(t, []ScriptCheck{check}, nil, nil)
	}
	w.fitScriptState()
	w.scriptPass(nil)
	return int32(w.ScriptRegister(0))
}

// An order through a Player's group is carried out by no unit: every order lives in
// a registry Group's own words and the set is none, so the world and the
// registry are byte-equal before and after.
func TestReservedGroupValuesCarryNoOrder(t *testing.T) {
	partyHeroesGames(t, func(t *testing.T, second bool) {
		for _, value := range []uint32{playerGroupBase + SelfSlot, playerGroupBase + 2} {
			for _, order := range []int32{1, 2, 3, 4, 5, 10, 11, 14, 15, 17, 18} {
				w := partyHeroesWorld(t, second)
				before, regBefore := w.Hash(), valueOrderRegistry(w)
				in := partyOrder(order, 30, 30)
				in.Group, in.HasUnit, in.Unit = value, true, 4
				w.runInstant(in)
				if w.Hash() != before || !bytes.Equal(regBefore, valueOrderRegistry(w)) {
					t.Errorf("order %d through %d changed the world", order, value)
				}
			}
		}
	})
}

func TestPlayerGroupCountsLiveUnitsAndTakesThemOffAndBackOnTheMap(t *testing.T) {
	partyHeroesGames(t, func(t *testing.T, second bool) {
		w := partyHeroesWorld(t, second)
		check := groupCheck(0, playerGroupBase+SelfSlot)
		w.script = mustScript(t, []ScriptCheck{check}, nil, nil)
		if second {
			w.script = secondGameScript(t, []ScriptCheck{check}, nil, nil)
		}
		w.fitScriptState()
		w.scriptPass(nil)
		if got := w.ScriptRegister(0); got != 4 {
			t.Fatalf("count is %d, want the player's 4 units", got)
		}
		w.runInstant(ScriptInstant{Op: ScriptInstantGroupOffMap, Group: playerGroupBase + 2, HasGroup: true})
		for i := range w.entities {
			if want := w.entities[i].ID == 4; w.entities[i].OffMap != want {
				t.Errorf("unit %d off the map is %v, want %v", w.entities[i].ID, w.entities[i].OffMap, want)
			}
		}
		w.runInstant(ScriptInstant{Op: ScriptInstantGroupOnMap, Group: playerGroupBase + 2, HasGroup: true})
		if w.entities[indexOfEntity(w.entities, 4)].OffMap {
			t.Error("the unit did not come back")
		}
	})
}

// A party member that is a hired mercenary is outside Main Heroes though it is
// in the persistent type band and owned by the player.
func TestPartyHeroesGroupLeavesAMercenaryOut(t *testing.T) {
	partyHeroesGames(t, func(t *testing.T, second bool) {
		w := partyHeroesWorld(t, second)
		if got := partyGroupCount(t, w, second, partyGroup); got != 2 {
			t.Fatalf("Main Heroes counts %d, want the 2 permanent members", got)
		}
	})
}

func partyHeroesGames(t *testing.T, run func(t *testing.T, second bool)) {
	for name, second := range map[string]bool{"first game": false, "second game": true} {
		t.Run(name, func(t *testing.T) { run(t, second) })
	}
}

func partyOrder(order int32, x, y int32) ScriptInstant {
	return ScriptInstant{Op: ScriptInstantGroupOrder, Group: partyGroup, HasGroup: true,
		Args: [scriptParams]int32{order, x, y}}
}

func TestRepeatedOrdersOnAMainHeroesMap(t *testing.T) {
	partyHeroesGames(t, func(t *testing.T, second bool) {
		w := partyHeroesWorld(t, second)
		checks := []ScriptCheck{groupCheck(0, partyGroup), groupCheck(1, playerGroupBase+SelfSlot), groupCheck(2, 12), groupCheck(3, 1)}
		move := partyOrder(4, 30, 30)
		if second {
			w.script = secondGameScript(t, checks, []ScriptInstant{move}, nil)
		} else {
			w.script = mustScript(t, checks, []ScriptInstant{move}, nil)
		}
		w.fitScriptState()
		w.structures = []Structure{{ID: 0, Kind: 28, Width: 1, Height: 1, Col: 20, Row: 20, MaxHealth: 1}}
		w.applyCommands([]Command{UseStructure(1, 0), UseStructure(2, 0), UseStructure(6, 0)}, nil)
		if len(w.StructureUses()) != 3 {
			t.Fatal("the heroes and mercenary must be heading to the lever")
		}
		for _, id := range []EntityID{1, 2, 6} {
			if g := w.savedGroupFor(id); g == nil || g.Selector <= 12 || g.Selector >= playerGroupBase {
				t.Fatalf("unit %d did not get a fresh group above the named groups: %+v", id, g)
			}
		}
		before := w.Hash()
		for _, order := range []int32{subCommandAttack, subCommandDefend, subCommandFollow} {
			in := partyOrder(order, 0, 0)
			in.HasUnit, in.Unit = true, 99
			w.runInstant(in)
			if w.Hash() != before {
				t.Fatalf("order %d at a missing unit changed the party", order)
			}
		}
		w.runInstant(move)
		if g := w.savedGroupFor(1); g == nil || g != w.savedGroupFor(2) || g.AI[0x20] != orderMove {
			t.Fatalf("heroes did not join the new move group: %+v", g)
		}
		if uses := w.StructureUses(); len(uses) != 1 || uses[0].Entity != 6 {
			t.Fatalf("only the mercenary should still use the lever, got %v", uses)
		}
		w.applyCommands([]Command{GroupPatrolTo(6, CellPoint{X: 24, Y: 24}, 1)}, nil)
		if w.usingStructure(6) {
			t.Fatal("the patrol kept the lever order")
		}
		w.script.checks[0] = groupCheck(0, ^uint32(0))
		if id := w.freeSavedSelector(); id <= 1 || id == 12 || id == ^uint32(0) || w.game.scriptLimits().ReservedGroup(id) {
			t.Fatalf("command group selector after the highest named group = %d", id)
		}
	})
}

func TestPartyHeroesGroupIsHeldAsNoRegistryGroup(t *testing.T) {
	partyHeroesGames(t, func(t *testing.T, second bool) {
		w := partyHeroesWorld(t, second)
		w.runInstant(partyOrder(4, 30, 30))
		for _, g := range w.savedGroups.Groups {
			if g.Selector == partyGroup {
				t.Errorf("the party order left a Group record under the reserved value")
			}
		}
		if _, _, ok := regState(w, SelfSlot, partyGroup); ok {
			t.Errorf("the party value is held as a registry Group")
		}
	})
}

func TestPartyHeroesGroupCountReadsTheLiveHeroes(t *testing.T) {
	partyHeroesGames(t, func(t *testing.T, second bool) {
		w := partyHeroesWorld(t, second)
		w.script = mustScript(t, []ScriptCheck{groupCheck(0, partyGroup)}, nil, nil)
		if second {
			w.script = secondGameScript(t, []ScriptCheck{groupCheck(0, partyGroup)}, nil, nil)
		}
		w.fitScriptState()
		w.scriptPass(nil)
		if got := w.ScriptRegister(0); got != 2 {
			t.Fatalf("count is %d, want the 2 party heroes", got)
		}
		killGroupMember(t, w, 2)
		w.scriptPass(nil)
		if got := w.ScriptRegister(0); got != 1 {
			t.Fatalf("count after one hero fell is %d, want 1", got)
		}
	})
}

func TestPartyHeroesGroupTakesHeroesOffAndBackOnTheMap(t *testing.T) {
	partyHeroesGames(t, func(t *testing.T, second bool) {
		w := partyHeroesWorld(t, second)
		w.runInstant(ScriptInstant{Op: ScriptInstantGroupOffMap, Group: partyGroup, HasGroup: true})
		for i := range w.entities {
			want := w.entities[i].ID == 1 || w.entities[i].ID == 2
			if w.entities[i].OffMap != want {
				t.Errorf("unit %d off the map is %v, want %v", w.entities[i].ID, w.entities[i].OffMap, want)
			}
		}
		w.runInstant(ScriptInstant{Op: ScriptInstantGroupOnMap, Group: partyGroup, HasGroup: true})
		for i := range w.entities {
			if w.entities[i].OffMap {
				t.Errorf("unit %d is still off the map", w.entities[i].ID)
			}
		}
	})
}

func TestPartyHeroesGroupWithoutAGroupFlagChangesNothing(t *testing.T) {
	partyHeroesGames(t, func(t *testing.T, second bool) {
		w := partyHeroesWorld(t, second)
		in := partyOrder(4, 30, 30)
		in.HasGroup = false
		w.runInstant(in)
		if w.entities[0].HasTarget || w.entities[1].HasTarget {
			t.Error("an unresolved party value ordered a hero")
		}
	})
}

func TestPartyHeroesGroupCrossesTheByteFormAsTheScriptHoldsIt(t *testing.T) {
	s := mustScript(t, []ScriptCheck{groupCheck(0, partyGroup)},
		[]ScriptInstant{partyOrder(4, 30, 30)}, nil)
	h1 := Entity{ID: 1, X: 5, Y: 5, Owner: SelfSlot, HP: 10, MaxHP: 10, TypeID: HumanTypeID}
	h2 := Entity{ID: 2, X: 6, Y: 5, Owner: SelfSlot, HP: 10, MaxHP: 10, TypeID: HumanTypeID}
	w := scriptWorld(t, s, []Entity{h1, h2})
	w.SetMainHeroes([]EntityID{1, 2})
	scriptTicks(w, 8, nil)
	if got := w.ScriptRegister(0); got != 2 {
		t.Fatalf("count is %d before the cut", got)
	}
	form, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var back World
	if err := back.UnmarshalBinary(form); err != nil {
		t.Fatal(err)
	}
	back.SetMainHeroes([]EntityID{1, 2}) // the session derives it from the party at LOAD
	if c := back.Script().Checks()[0]; c.Group != partyGroup || !c.HasGroup {
		t.Fatalf("the check came back as %+v", c)
	}
	if in := back.Script().Instants()[0]; in.Group != partyGroup || !in.HasGroup {
		t.Fatalf("the order came back as %+v", in)
	}
	for i := 0; i < 20; i++ {
		Step(w, nil)
		Step(&back, nil)
		if w.Hash() != back.Hash() {
			t.Fatalf("the resumed world diverged at tick %d", w.Tick())
		}
	}
	if got := back.ScriptRegister(0); got != 2 {
		t.Fatalf("count after the cut is %d", got)
	}
}
