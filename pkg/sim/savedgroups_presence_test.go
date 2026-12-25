package sim

import (
	"reflect"
	"testing"
)

// A script order given while a member is off the map stands for him too, and he
// carries it out once he is back.
func TestAMemberOffTheMapTakesHisGroupsScriptOrder(t *testing.T) {
	w, here := savedGroupWorld(t), savedGroupWorld(t)
	w.takeOffMap(0)
	move := ScriptInstant{HasGroup: true, Group: 19, Args: [10]int32{4, 20, 21}}
	w.cmdSavedGroupOrder(move)
	here.cmdSavedGroupOrder(move)
	got, want := w.savedOrder(10).walkCell(), here.savedOrder(10).walkCell()
	if got != want || got == (cell{15, 14}) {
		t.Fatalf("the absent member is ordered to %v, want %v as one on the map", got, want)
	}
	if !w.placeAt(0, 8, 8) {
		t.Fatal("the member found no place")
	}
	w.engagementPass()
	if e := w.entities[0]; !e.HasTarget || e.TargetX != got.x || e.TargetY != got.y {
		t.Fatalf("back on the map he goes to %d,%d (%v), want %v", e.TargetX, e.TargetY, e.HasTarget, got)
	}
	w.takeOffMap(0)
	w.cmdSavedGroupOrder(ScriptInstant{HasGroup: true, Group: 19, HasUnit: true, Unit: 30, Args: [10]int32{subCommandFollow, 1}})
	if w.entities[0].EscortTarget != 30 {
		t.Fatal("the absent member did not take the order to follow")
	}
}

// A script order given while a member lies fallen stands for him too: he does
// not move, and healed he goes where his Group was sent (AI-332,
// R2-ENGINE-1696).
func TestAFallenMemberTakesHisGroupsScriptOrder(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, here := savedGroupWorld(t), savedGroupWorld(t)
		if second {
			w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
			here.rom2, here.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
		}
		w.entities[0].HP = -3
		move := ScriptInstant{HasGroup: true, Group: 19, Args: [10]int32{4, 20, 21}}
		w.cmdSavedGroupOrder(move)
		here.cmdSavedGroupOrder(move)
		got, want := w.savedOrder(10).walkCell(), here.savedOrder(10).walkCell()
		if got != want || got == (cell{15, 14}) || w.savedOrder(10).Raw[8] != 1 {
			t.Fatalf("the fallen member is ordered to %v, prepared byte %d, want %v as one who stands and 1", got, w.savedOrder(10).Raw[8], want)
		}
		if w.entities[0].HasTarget {
			t.Fatal("the fallen member walks")
		}
		w.entities[0].HP = 50
		w.engagementPass()
		if e := w.entities[0]; !e.HasTarget || e.TargetX != got.x || e.TargetY != got.y {
			t.Fatalf("healed he goes to %d,%d (%v), want %v", e.TargetX, e.TargetY, e.HasTarget, got)
		}
	})
}

// OffMap is presence, not structural membership. The hidden member is the
// CURRENT head, deliberately ahead of a visible successor with a lower ID.
// Both must remain counted, but only the visible successor may decide.
func TestSavedGroupsStandingOffMapRetainsOrderAndCannotAcquireAcrossSave(t *testing.T) {
	for _, hostile := range []bool{false, true} {
		name := "peaceful-retained-move"
		owner := uint32(1)
		if hostile {
			name, owner = "nearby-hostile", 2
		}
		t.Run(name, func(t *testing.T) {
			w, err := NewRelatedWorld(1113, Bounds{40, 40}, ModeCanonical, Terrain{}, []Entity{
				{ID: 10, Owner: 1, X: 10, Y: 10, HP: 100, MaxHP: 100, Speed: 20, ScanRange: 10, Reach: 2, DamageBase: 5, AlwaysHits: true, TargetX: 17, TargetY: 17, HasTarget: true},
				{ID: 20, Owner: 1, X: 11, Y: 10, HP: 100, MaxHP: 100, Speed: 20, ScanRange: 10, Reach: 2, TargetX: 17, TargetY: 17, HasTarget: true},
				{ID: 30, Owner: owner, X: 12, Y: 10, HP: 100, MaxHP: 100, Speed: 20},
			}, nil, acEnemies(t))
			if err != nil {
				t.Fatal(err)
			}
			g := SavedGroup{ID: 91, Selector: 101, Members: []SavedGroupMember{{Archive: 2, Entity: 20, Bound: true}, {Archive: 1, Entity: 10, Bound: true}}}
			g.AI[0x20], g.AI[0x45] = 0xff, 1
			orders := []SavedActorOrder{{Entity: 10, State: 1}, {Entity: 20, State: 1}}
			for i := range orders {
				orders[i].Raw[8], orders[i].Raw[10], orders[i].Raw[11] = 1, 17, 17
			}
			if err := w.ImportSavedGroups([]SavedGroup{g}, orders); err != nil {
				t.Fatal(err)
			}
			w.script = mustScript(t, []ScriptCheck{{Op: ScriptCheckGroupCount, HasGroup: true, Group: 101, Register: 0}}, nil, nil)
			w.takeOffMap(indexOfEntity(w.entities, 20))
			w.tick = scriptPassPhase
			beforeEntity, beforeOrder := w.entities[1], *w.savedOrder(20)
			beforeGroups, _, _ := w.SavedGroups()
			form, err := w.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			var fresh World
			if err := fresh.UnmarshalBinary(form); err != nil {
				t.Fatal(err)
			}
			for tick := range 35 {
				Step(w, nil)
				Step(&fresh, nil)
				if w.Hash() != fresh.Hash() {
					t.Fatalf("native continuation changed at tick%d", tick)
				}
				for _, current := range []*World{w, &fresh} {
					if current.entities[1] != beforeEntity || !reflect.DeepEqual(*current.savedOrder(20), beforeOrder) {
						t.Fatalf("hidden ff member changed retained state at tick%d", tick)
					}
					groups, _, _ := current.SavedGroups()
					if !reflect.DeepEqual(groups, beforeGroups) || current.ScriptRegister(0) != 2 {
						t.Fatalf("presence changed current membership/order/count at tick%d", tick)
					}
				}
				if tick == 0 {
					active := w.entities[0]
					if hostile && (!active.HasAttackTarget || active.AttackTarget != 30) {
						t.Fatal("visible successor did not acquire the hostile", active)
					}
					// A human participant's unit with no target leaves the
					// order 0 (AI-ACQUIRE-002, AI-349).
					if !hostile && (active.HasTarget || w.savedOrder(10).Raw[8] != 0) {
						t.Fatal("visible successor did not execute peaceful acquire", active)
					}
				}
			}
		})
	}
}
