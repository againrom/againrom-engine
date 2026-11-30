package mapload_test

import (
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// An action naming the absent main hero does nothing: its slot stays empty and
// does not run the first built action in its place.
func TestAnActionNamingTheAbsentMainHeroRunsNothing(t *testing.T) {
	src := alm.Script{
		Actions: []alm.ScriptNode{
			node("message", 2, 1, par(1, 7)),
			node("take from 10001", 13, 2, par(4, 10001), par(8, 11)),
		},
		Conditions: []alm.ScriptNode{node("zero", 0x10002, 1, par(1, 0))},
		Triggers: []alm.ScriptTrigger{trg("t", [3]uint32{1}, [3]uint32{1},
			[3]uint32{uint32(sim.ScriptCmpEQ)}, [4]uint32{2}, 1)},
	}
	s, _ := compile(t, src, mapload.ScriptRefs{Roster: true, AbsentHero: true, Companion: 5, HasCompanion: true})
	if got := s.Triggers()[0].Instants[0]; got != sim.ScriptNone {
		t.Errorf("slot 0 runs instant %d, want none", got)
	}
}

// A guest mission without the main hero binds the main hero role to nobody.
// A trigger "the main hero is dead, lose" must then never fire: the companion
// that stands alone does not answer for him, and the absent hero is not dead.
func TestAnAbsentMainHeroIsNotDeadForAGuestMission(t *testing.T) {
	m := startMap(t, 40, 40, mapload.Cell{X: 17, Y: 20})
	party := []mapload.PartyMember{{Class: 100, Saved: &mapload.Saved{Cell: mapload.Cell{X: 17, Y: 20}, HP: 40, MaxHP: 40}}}
	src := alm.Script{
		Conditions: []alm.ScriptNode{
			node("main hero alive", 5, 1, par(4, 10001)),
			node("zero", 0x10002, 2, par(1, 0)),
		},
		Actions: []alm.ScriptNode{node("lose", 5, 10)},
		Triggers: []alm.ScriptTrigger{trg("main hero dead", [3]uint32{1}, [3]uint32{2},
			[3]uint32{uint32(sim.ScriptCmpEQ)}, [4]uint32{10}, 1)},
	}
	refs := mapload.ScriptRefs{Roster: true, AbsentHero: true, Companion: mapload.PartyEntity(m, 0), HasCompanion: true}
	s, _ := compile(t, src, refs)
	w, _, err := mapload.StartMissionScripted(m, nil, mapload.DifficultyNormal, party, s)
	if err != nil {
		t.Fatalf("StartMissionScripted: %v", err)
	}
	for i := 0; i < 64; i++ {
		sim.Step(w, nil)
	}
	if got := w.Outcome(); got != sim.OutcomeUndecided {
		t.Errorf("outcome = %v, want the mission undecided: nobody answers for the absent main hero", got)
	}
}
