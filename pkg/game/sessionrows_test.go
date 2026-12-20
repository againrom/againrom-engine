package game

import (
	"reflect"
	"testing"

	"againrom/pkg/base"
)

// TestFirstGameSessionTakesTheSessionDeliveryChatAudienceAndMenu enters a
// first-game multiplayer map and checks that its message delivery, chat
// adapter, event audience and menu conduct are the session's rows, and that
// the same mission read as a campaign map keeps the first game's.
func TestFirstGameSessionTakesTheSessionDeliveryChatAudienceAndMenu(t *testing.T) {
	f, _, _, _, _ := returnSession(t, sessionEndCases()[0])
	mw := f.live
	m := mw.mission
	if !m.session() {
		t.Fatal("the first-game multiplayer map is not a session map")
	}

	want := sessionMessagePolicy
	want.source = messageLatches
	if got := m.messagePolicy(); got != want {
		t.Fatalf("session delivery row %+v, want %+v", got, want)
	}
	m.open, m.pendingMessages = true, nil
	mw.acceptMissionMessages([]int32{7}, messageLatches)
	if !reflect.DeepEqual(m.pendingMessages, []int32{7}) {
		t.Fatalf("a message raised under an open notice left %v, want it held", m.pendingMessages)
	}

	if mw.chatGame() != &secondChat {
		t.Fatal("the session chat is not the session adapter")
	}
	before := len(mw.view.MessageLines())
	mw.chatCommand("hello")
	mw.chatCommand("#killall")
	if got := len(mw.view.MessageLines()); got != before {
		t.Fatalf("session chat posted %d lines, want none", got-before)
	}
	if a := mw.eventAudience(1); a.NPCPresent == nil || a.tagRules() != (firstEventTags{}) {
		t.Fatalf("session audience %+v, want the session adapter over the first game's tags", a)
	}
	if first, second := filesOf(base.GameROM1).gameMenu.Session, filesOf(base.GameROM2).gameMenu.Session; first == nil || first != second {
		t.Fatalf("session menu conduct %v and %v, want one row", first, second)
	}

	m.buildings.visits = false
	m.open, m.pendingMessages = true, nil
	mw.acceptMissionMessages([]int32{7}, messageLatches)
	if m.messagePolicy() != missionMessagePolicies[0] || len(m.pendingMessages) != 0 || mw.chatGame() != &firstChat {
		t.Fatalf("a first-game campaign map kept %v under an open notice or took another row", m.pendingMessages)
	}
}
