package game

import (
	"testing"

	"againrom/pkg/ui"
)

// MENU-110: the chat's event 255 is the lost-mission number, as a script's is.
func TestChatEventLostNumberLosesTheMission(t *testing.T) {
	mw, _ := missionDriverFor(t, missionWorld(t, nil, nil), nil, missionSource{})
	mw.view.SetFont(missionFont())
	mw.chatCommand("#event 255")
	missionSteps(mw, 2)
	if _, kind, open := mw.view.NoticeState(); !open || kind != ui.NoticeFailure {
		t.Fatalf("#event 255 opened %v/%v, want the lost-mission panel", kind, open)
	}
}
