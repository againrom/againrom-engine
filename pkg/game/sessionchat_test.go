package game

import (
	"strings"
	"testing"
	"time"

	"againrom/pkg/sim"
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
	sim.Step(mw2.world, []sim.Command{sim.SetRelation(mw2.localSlot, mw1.localSlot, silentRelation, silentRelation)})
	if lines("again") {
		t.Fatal("a silenced player's line was shown")
	}
}
