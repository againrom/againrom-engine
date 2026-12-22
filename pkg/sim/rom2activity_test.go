package sim

import (
	"bytes"
	"testing"
)

func secondGameActivityWorld(t *testing.T, controlledX, controlledY int32) *World {
	t.Helper()
	s := secondGameScript(t, nil, []ScriptInstant{{Op: 39, Group: 9, HasGroup: true}}, nil)
	enemy := engFighter(2, 2, 96, 96)
	enemy.AttackCharge = 1
	enemy.Group = 9
	victim := engFighter(3, 3, 97, 96)
	w, err := NewRelatedWorld(1, Bounds{Width: 128, Height: 128}, ModeCanonical, Terrain{}, []Entity{{ID: 1, Owner: SelfSlot, X: controlledX, Y: controlledY, HP: 20, MaxHP: 20}, enemy, victim}, s, engRel(t, [3]uint32{2, 3, 1}))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestSecondGameClearForcedActivityGatesOrdinaryCombat(t *testing.T) {
	w := secondGameActivityWorld(t, 1, 1)
	w.runInstant(ScriptInstant{Op: 39, Group: 9, HasGroup: true})
	scriptTicks(w, 40, nil)
	victim, _ := w.Entity(3)
	if victim.HP != 20 {
		t.Fatalf("inactive ordinary group damaged victim: HP%d", victim.HP)
	}
}

func TestSecondGameActivityKeepsForceProximityAndDamageBranches(t *testing.T) {
	for _, tc := range []struct {
		name          string
		x, y          int32
		clear, damage bool
		secondHuman   bool
		dead, offMap  bool
	}{{"force", 1, 1, false, false, false, false, false}, {"coarse corner", 80, 80, true, false, false, false, false},
		{"damaged", 1, 1, true, true, false, false, false}, {"another human owner", 80, 80, true, false, true, false, false},
		{"dead player body", 80, 80, true, false, false, true, false}, {"off-map player unit", 80, 80, true, false, false, false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			w := secondGameActivityWorld(t, tc.x, tc.y)
			if tc.secondHuman {
				w.entities[0].Owner = 4
				if err := w.RestoreCurrentPlayers([]SavedGroupPlayer{{ID: 91, Slot: 4}},
					[]PlayerParticipant{{PlayerID: 91}}, true); err != nil {
					t.Fatal(err)
				}
			}
			if tc.clear {
				w.runInstant(ScriptInstant{Op: 39, Group: 9, HasGroup: true})
			}
			if tc.dead {
				w.entities[0].HP = -1
			}
			w.entities[0].OffMap = tc.offMap
			if tc.damage {
				w.entities[indexOfEntity(w.entities, 2)].HP--
			}
			scriptTicks(w, 40, nil)
			victim, _ := w.Entity(3)
			if victim.HP == 20 {
				t.Fatal("active group did not attack")
			}
		})
	}
}

func TestSecondGameInactiveUnitStillExecutesExplicitMove(t *testing.T) {
	w := secondGameActivityWorld(t, 1, 1)
	w.runInstant(ScriptInstant{Op: 39, Group: 9, HasGroup: true})
	before, _ := w.Entity(2)
	Step(w, []Command{MoveTo(2, CellPoint{X: 90, Y: 96})})
	scriptTicks(w, 40, nil)
	after, _ := w.Entity(2)
	if after.X == before.X || after.CommandGroup == 0 {
		t.Fatalf("explicit move lost to inactivity: %+v", after)
	}
}

func TestSecondGameActivityClearStopsAnExistingOrdinaryAttack(t *testing.T) {
	w := secondGameActivityWorld(t, 1, 1)
	w.entities[indexOfEntity(w.entities, 2)].Facing = 64
	scriptTicks(w, 8, nil)
	victim, _ := w.Entity(3)
	if victim.HP == 20 {
		t.Fatal("forced actor did not begin attack")
	}
	w.runInstant(ScriptInstant{Op: 39, Group: 9, HasGroup: true})
	w.recountROM2Activity()
	before := victim.HP
	scriptTicks(w, 8, nil)
	victim, _ = w.Entity(3)
	if victim.HP != before {
		t.Fatalf("inactive existing ordinary attack continued: %d -> %d", before, victim.HP)
	}
}

func TestSecondGameActivityClearSurvivesColdWorldAndReportParity(t *testing.T) {
	w := secondGameActivityWorld(t, 1, 1)
	w.runInstant(ScriptInstant{Op: 39, Group: 9, HasGroup: true})
	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var cold World
	if err := cold.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 40; n++ {
		Step(w, nil)
		StepReported(&cold, nil)
		a, err := w.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		b, err := cold.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) || w.Hash() != cold.Hash() {
			t.Fatalf("group activity differed after restore at%d", n)
		}
	}
	victim, _ := cold.Entity(3)
	if victim.HP != 20 {
		t.Fatal("cold inactive group attacked")
	}
}

func TestSecondGameActivityRecountsOnceEverySixteenTicks(t *testing.T) {
	s := secondGameScript(t, nil, nil, nil)
	human := Entity{ID: 1, Owner: SelfSlot, X: 1, Y: 1, HP: 20, MaxHP: 20}
	enemy := engFighter(2, 2, 96, 96)
	enemy.Group = 9
	w, err := NewRelatedWorld(1, Bounds{Width: 128, Height: 128}, ModeCanonical, Terrain{}, []Entity{human, enemy}, s, engRel(t))
	if err != nil {
		t.Fatal(err)
	}
	// The first use builds the mask away from every human unit; the next
	// recount stands on the group pass's own tick (R2-ENGINE-4543).
	if w.rom2ActivityMask().groupActive(2, 9) {
		t.Fatal("the far group is active")
	}
	// Move the human into the group's 5x5 coarse block: between recounts
	// the cached mask stays inactive.
	w.entities[indexOfEntity(w.entities, 1)].X, w.entities[indexOfEntity(w.entities, 1)].Y = 96, 96
	for w.tick%scriptCycle != scriptPassPhase {
		Step(w, nil)
	}
	if w.rom2ActivityMask().groupActive(2, 9) {
		t.Fatal("group woke before the next recount")
	}
	Step(w, nil)
	if !w.rom2ActivityMask().groupActive(2, 9) {
		t.Fatal("group stayed inactive after the recount tick")
	}
}

func TestSecondGameDecodedWorldRecountsActivityOnFirstUse(t *testing.T) {
	w := secondGameActivityWorld(t, 1, 1)
	Step(w, nil)
	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var cold World
	if err := cold.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	if cold.activityCache != nil {
		t.Fatal("decoded World carried an activity cache")
	}
	if !cold.rom2ActivityMask().groupActive(2, 9) {
		t.Fatal("decoded World did not recount on first use")
	}
}

func TestSecondGameActivityDoesNotChangeFirstGameGroups(t *testing.T) {
	// The controlled actor stands where the first game's activity cover
	// holds the Group (AI-ACTIVITY-324).
	w := secondGameActivityWorld(t, 90, 90)
	w.script = nil
	w.rom2, w.game = nil, gameProfile{}
	w.constructSessionClock()
	// A first-game World holds the registry its own constructor builds.
	w.savedGroups = nil
	w.constructGroups(false)
	scriptTicks(w, 40, nil)
	victim, _ := w.Entity(3)
	if victim.HP == 20 {
		t.Fatal("first-game guard inherited second-game activity gate")
	}
}
