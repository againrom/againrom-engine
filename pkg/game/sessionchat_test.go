package game

import (
	"strings"
	"testing"
	"time"
)

func TestSessionChatLineReachesTheOtherPlayerUnlessHeSilencesTheSender(t *testing.T) {
	mw1, mw2, _, _ := lockstepFixtureNetPair(t)
	mw2.view.SetFont(missionFont())
	lines := func(word string) bool {
		mw1.sendSessionChat(word)
		for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			mw2.takeSessionChat()
			for _, l := range mw2.view.MessageLines() {
				if strings.Contains(l.Text, word) {
					return true
				}
			}
		}
		return false
	}
	if !lines("hello") {
		t.Fatal("the other player's line did not arrive")
	}
	mw2.silent = map[uint32]bool{mw1.localSlot: true}
	if lines("again") {
		t.Fatal("a silenced player's line was shown")
	}
}
