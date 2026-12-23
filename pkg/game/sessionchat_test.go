package game

import (
	"net"
	"slices"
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

// The connect window shows each line after its sender's name, found by his
// slot, and cuts a long line alike on both machines.
func TestConnectWindowChatNamesTheSenderByHisSlot(t *testing.T) {
	f := sessionEndCases()[0].front(t)
	a, b := net.Pipe()
	host := &netGame{f: f, host: true, self: SessionStart{Name: "Host"}, t: newNetTransport(a)}
	guest := &netGame{f: f, self: SessionStart{Name: "Guest"}, peerName: "Host", t: newNetTransport(b)}
	defer host.t.Close()
	defer guest.t.Close()
	long := strings.Repeat("a", netChatTextLimit)
	host.SendChat(" " + long + "b ")
	want := []string{"Host: " + long}
	for end := time.Now().Add(2 * time.Second); len(guest.chat) == 0 && time.Now().Before(end); time.Sleep(time.Millisecond) {
		guest.poll()
	}
	if !slices.Equal(host.chatText(), want) || !slices.Equal(guest.chatText(), want) {
		t.Fatalf("the windows show %q and %q, want %q", host.chatText(), guest.chatText(), want)
	}
}
