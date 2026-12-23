package sim

import (
	"bytes"
	"encoding/binary"
	"fmt"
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

// AI-350, AI-364, R2-ENGINE-2998. The turn here is the attack's: a turn in place
// freezes (R2-ENGINE-5906).
func TestSleepingGroupEndsWhatItBeganInBothGames(t *testing.T) {
	for _, second := range []bool{false, true} {
		for _, tc := range []struct {
			name    string
			victimX int32
			begun   func(e *Entity) bool
		}{
			{"step", 104, func(e *Entity) bool { return e.Transit > 0 }},
			{"blow", 97, func(e *Entity) bool { return e.AttackPhase == AttackCharging && e.AttackCountdown > 1 }},
			{"turn", 95, func(e *Entity) bool { return e.Turning() }},
		} {
			t.Run(fmt.Sprintf("%s/second=%v", tc.name, second), func(t *testing.T) {
				w := secondGameActivityWorld(t, 1, 1)
				e, victim := &w.entities[1], &w.entities[2]
				e.Speed, e.ScanRange, e.AttackCharge, e.AttackRelax, e.RotationSpeed, e.Facing = 20, 12, 8, 4, 8, 64
				victim.X, victim.HP, victim.MaxHP, victim.DamageBase = tc.victimX, 900, 900, 0
				if !second {
					w.script, w.rom2, w.game, w.savedGroups = nil, nil, gameProfile{}, nil
					w.constructSessionClock()
					w.constructGroups(false)
				}
				force := func(on bool) {
					if !second {
						var word uint32
						if on {
							word = 1
						}
						binary.LittleEndian.PutUint32(regGroup(t, w, 2, 9).AI[0x48:], word)
						w.refreshSavedGroupActivity()
						return
					}
					for i := range w.rom2.Groups {
						w.rom2.Groups[i].Forced = on
					}
					w.recountROM2Activity()
				}
				run := func(n int) {
					for range n {
						Step(w, nil)
					}
				}
				force(true)
				for n := 0; n < 400 && !tc.begun(e); n++ {
					Step(w, nil)
				}
				if !tc.begun(e) {
					t.Fatalf("fixture: no %s began: %+v", tc.name, *e)
				}
				x, hp := e.X, victim.HP
				force(false)
				run(200)
				if e.Transit != 0 || e.Turning() || !e.atLoadTurn() || max(e.X-x, x-e.X) > 1 || tc.name == "blow" == (victim.HP == hp) {
					t.Fatalf("asleep, the unit did not end its %s: %+v, victim %d of %d", tc.name, *e, victim.HP, hp)
				}
				at, stood := *e, victim.HP
				run(200)
				if at != *e || victim.HP != stood {
					t.Fatalf("asleep, the unit went on: %+v to %+v, victim %d to %d", at, *e, stood, victim.HP)
				}
				force(true)
				run(400)
				if victim.HP == stood {
					t.Fatalf("awake, the unit did not go on: %+v", *e)
				}
			})
		}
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
	// The first Step counts the mask away from every human unit; the next
	// recount stands on the group pass's own tick (R2-ENGINE-4543).
	Step(w, nil)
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

// R2-ENGINE-4543: a spell's recount stores the byte, a wound alone does not.
func TestSecondGameSpellRecountStoresTheGroupByte(t *testing.T) {
	heal := secondRow(SpellRule{ID: 24, School: 5, ManaCost: 15, MaxRange: 8, DamageMin: 10, DamageMax: 20, TargetsUnit: true, Restorative: true})
	caster := effectMage(1, 2, 2, 1<<24)
	caster.Owner, caster.Mana, caster.MaxMana = SelfSlot, 200, 200
	friend := spEnt(2, 4, 2)
	friend.Owner, friend.HP, friend.MaxHP = SelfSlot, 50, 100
	enemy := engFighter(3, 2, 96, 96)
	enemy.Group = 9
	w := secondWorld(t, 7, Bounds{Width: 128, Height: 128}, []SpellRule{heal}, caster, friend, enemy)
	scriptTicks(w, scriptCycle+1, nil)
	gate := func() uint8 { return regGroup(t, w, 2, 9).AI[0x45] }
	if got := gate(); got != 0 {
		t.Fatalf("the far group's byte = %d, want 0", got)
	}
	w.entities[indexOfEntity(w.entities, 3)].HP--
	Step(w, nil)
	if got := gate(); got != 0 {
		t.Fatalf("a wound between recounts stored byte %d", got)
	}
	// Of the spells only Summon and Animate Dead recount (R2-ENGINE-5778).
	if !w.castSpell(indexOfEntity(w.entities, 1), 2, 24, nil) {
		t.Fatal("the Heal was refused")
	}
	if got := gate(); got != 0 {
		t.Fatalf("a Heal stored byte %d, want no recount", got)
	}
	w.recountROM2Activity()
	if !w.rom2ActivityMask().groupActive(2, 9) || gate() != 1 {
		t.Fatalf("after the spell's recount the group's byte = %d, want 1", gate())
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
