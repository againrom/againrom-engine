package game

import (
	"testing"

	"againrom/pkg/sim"
)

func TestFallRuleDecidesTheGuardedCharacterLoss(t *testing.T) {
	for _, tc := range []struct {
		fall fallRule
		lost bool
	}{{fallDefeats, true}, {fallReturns, false}} {
		entities := []sim.Entity{{ID: 1, Owner: sim.SelfSlot, HP: 10, MaxHP: 10},
			{ID: 2, Owner: sim.SelfSlot, HP: -10, MaxHP: 10, TypeID: sim.HumanTypeID, Humanoid: true}}
		mw := partyWorld(t, heroWorld(t, nil, nil, entities), townCompanionParty(), []sim.EntityID{1, 2})
		mw.mission.fall = tc.fall
		sim.Step(mw.world, nil) // the teardown is the next pass's (MOVE-133)
		if _, lost := mw.guardedCharacterLost(); lost != tc.lost {
			t.Fatalf("fall rule %d: lost %v, want %v", tc.fall, lost, tc.lost)
		}
	}
}

// The outpost rule is a value of the fill; the entry body declares what the
// value names and nothing when it names none.
func TestEntryOutpostValuesDecideTheDeclaration(t *testing.T) {
	address, ok := MissionMap(10)
	if !ok {
		t.Fatal("no map for mission 10")
	}
	if campaignEntry(noGuests{}).outposts != nil {
		t.Fatal("the campaign entry names an outpost rule; its map declares its own")
	}
	s := &mapSession{entry: MapEntry{Source: address}, end: func(*Mission) string { return "" }}
	session := sessionEntry(s)
	if session.outposts == nil || session.outposts.Rule != sim.SessionOutpostRule {
		t.Fatalf("session outposts %+v, want the session rule", session.outposts)
	}
	session.mapFile = mapInContainer
	e := newEntryFixture(t, &recordingAudio{})
	r := e.request()
	r.fill = session
	if _, err := enterMission(r, e.ports); err != nil {
		t.Fatalf("enterMission with the session's values: %v", err)
	}
}
