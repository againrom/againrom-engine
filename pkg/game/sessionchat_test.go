package game

import (
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/audio"
	"againrom/pkg/base"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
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
	// A second-game session sends a plain line too, and each prefix picks who
	// reads it.
	if mw1.mission == nil {
		mw1.mission = &missionNotices{}
	}
	if mw1.mission.buildings.visits = true; mw1.chatGame() != &secondChat {
		t.Fatal("the fixture is no session map")
	}
	mw1.view.SetFont(missionFont())
	mw1.chatCommand("plainword")
	if !lines("nextword") || !slices.ContainsFunc(mw2.view.MessageLines(), func(l ui.MessageLine) bool { return strings.HasSuffix(l.Text, ": plainword") }) {
		t.Fatal("a session's plain line did not reach the other player")
	}
	name := mw2.cheatDisplayPlayerName(mw2.localSlot)
	for _, c := range []struct {
		line, text string
		heard      ui.ChatKind
	}{{"all", "all", ui.ChatPlain}, {"=all", "all", ui.ChatShout}, {"-" + name + " you", " you", ui.ChatOne}, {"-" + mw2.cheatDisplayPlayerName(mw1.localSlot) + " me", " me", 0}, {"=", "", 0}} {
		if text, heard := mw2.heardChat(mw1.localSlot, c.line); text != c.text || heard != c.heard {
			t.Errorf("%q reads %q of kind %v; want %q, %v", c.line, text, heard, c.text, c.heard)
		}
	}
	for _, allied := range []byte{0, alliedRelation} {
		sim.Step(mw2.world, []sim.Command{sim.SetRelation(mw1.localSlot, mw2.localSlot, alliedRelation, allied)})
		if _, heard := mw2.heardChat(mw1.localSlot, "-~friends"); heard != map[byte]ui.ChatKind{alliedRelation: ui.ChatAllies}[allied] {
			t.Errorf("allied %d: the line to the allies is heard as %v", allied, heard)
		}
	}
	sim.Step(mw2.world, []sim.Command{sim.SetRelation(mw2.localSlot, mw1.localSlot, silentRelation, silentRelation)})
	if lines("again") {
		t.Fatal("a silenced player's line was shown")
	}
}

// A received session chat line whose sender is no player of the session: the
// second game shows the raw text in white, with no name and no sound, for the
// same life as a named line; the first game drops it (R2-ENGINE-6053). A line
// of a known sender keeps its name and its sound in both games.
func TestSessionChatLineOfASenderNoPlayerHas(t *testing.T) {
	for _, tc := range []struct {
		name  string
		game  base.Game
		shown bool
	}{{"first game", base.GameROM1, false}, {"second game", base.GameROM2, true}} {
		t.Run(tc.name, func(t *testing.T) {
			mw1, mw2, t1, t2 := lockstepFixtureNetPair(t)
			mw2.view.SetFont(missionFont())
			slot := int(ui.UISoundQuestNotice)
			p := &fixedUISoundPlayer{}
			mw2.view.SetAudio(p, fixedUISoundBank{slot: {Rate: audio.DeviceRate, PCM: []int16{int16(slot)}}})
			mw2.mission = &missionNotices{table: readUnder(tc.game, &mapload.Table{})}
			// deliver sends line and steps the joined peer once it is on the wire.
			deliver := func(from uint32, text string) {
				t.Helper()
				if err := sendChat(t1, newChatLine(from, text), "", mw2.lockstep.gen, false); err != nil {
					t.Fatal(err)
				}
				for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
					t2.mu.Lock()
					waiting := len(t2.chats)
					t2.mu.Unlock()
					if waiting != 0 {
						mw2.takeSessionChat()
						return
					}
				}
				t.Fatalf("the line %q never reached the joined peer", text)
			}
			deliver(mw1.localSlot, "known word")
			named := mw2.view.MessageLines()
			if len(named) == 0 || !strings.HasSuffix(named[len(named)-1].Text, ": known word") || !slices.Equal(p.slots, []int{slot}) {
				t.Fatalf("a known sender's line is %+v with sounds %v", named, p.slots)
			}
			p.slots = nil
			mw2.view.ClearMessages()
			sender := uint32(9)
			if slices.Contains(mw2.lockstep.players, sender) {
				t.Fatalf("the fixture session already holds player %d", sender)
			}
			deliver(sender, "raw words")
			lines := mw2.view.MessageLines()
			if !tc.shown {
				if len(lines) != 0 || len(p.slots) != 0 {
					t.Fatalf("the first game showed %+v and sounded %v", lines, p.slots)
				}
				return
			}
			if len(lines) != 1 || lines[0].Text != "raw words" || lines[0].Ink != ui.MessageWhite || lines[0].Life != consoleLineLife {
				t.Fatalf("the unknown sender's line is %+v, want the raw text in white for %v", lines, consoleLineLife)
			}
			if len(p.slots) != 0 {
				t.Fatalf("the unknown sender's line sounded %v, want no sound", p.slots)
			}
		})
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
