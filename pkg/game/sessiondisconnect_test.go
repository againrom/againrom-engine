package game

import (
	"fmt"
	"slices"
	"testing"

	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The host puts a player out of the running map, by the button of the
// Diplomacy window or by the typed line, in both games. That player reads why
// and may join again; the host reads one line and plays on. A third engine
// takes the player out at the host's tick, also when every turn waits for him.
// A guest puts nobody out, and the host not himself. A question that stood while
// the player left puts out nobody who has his place since.
func TestTheHostDisconnectsAPlayer(t *testing.T) {
	mws := leaveFixture(t)
	for turn := range 4 {
		for _, mw := range mws {
			lockstepLeaveTurn(t, mw, turn)
		}
	}
	for _, mw := range mws[:2] {
		for ticks := 1; ticks != 0; {
			ticks, _ = mw.tryLockstepTurn()
		}
	}
	mws[1].disconnect(3)
	mws[0].disconnect(sim.SelfSlot)
	for i, mw := range mws[:2] {
		if ticks, _ := mw.tryLockstepTurn(); ticks != 0 || len(mw.lockstep.gone) != 0 {
			t.Fatalf("engine %d ran %d ticks without player 3, gone %v", i, ticks, mw.lockstep.gone)
		}
	}
	mws[0].disconnect(3)
	var left [2]uint64
	for turn := range 12 {
		for i, mw := range mws[:2] {
			lockstepTurnWithin(t, mw, turn)
			if left[i] == 0 && mw.world.PlayerLeft(3) {
				left[i] = mw.world.Tick()
			}
		}
		if a, b := mws[0].world.Hash(), mws[1].world.Hash(); a != b {
			t.Fatalf("turn %d: worlds differ: %#x and %#x", turn, a, b)
		}
	}
	if left[0] == 0 || left[0] != left[1] || unitsOf(mws[1].world, 3) != 0 {
		t.Fatalf("player 3 left at ticks %v with %d units on the map", left, unitsOf(mws[1].world, 3))
	}
	for i, mw := range mws {
		mw.lockstep.receive()
		want, out := SessionPlaying, []uint32{3}
		if i == 2 {
			want, out = SessionKicked, nil
		}
		if mw.lockstep.end != want || !slices.Equal(mw.lockstep.out, out) {
			t.Fatalf("engine %d: end %d, put out %v; want %d and %v", i, mw.lockstep.end, mw.lockstep.out, want, out)
		}
	}

	for k, c := range visitCases() {
		t.Run(c.name, func(t *testing.T) {
			s := newRulesSession(t, c, [2]string{})
			s.turns(t, 3)
			host, joined := s.f[0].live, s.f[1].live
			slot := joined.localSlot
			line := fmt.Sprintf(s.f[0].Words.Engine.Text("session.net.removed"), host.cheatDisplayPlayerName(slot))
			joined.chatCommand(fmt.Sprintf("#disconnect %d", host.localSlot))
			s.turns(t, 3)
			if host.lockstep.end != SessionPlaying || joined.lockstep.end != SessionPlaying {
				t.Fatalf("the guest's line ended the sessions %d and %d", host.lockstep.end, joined.lockstep.end)
			}
			if k == 0 {
				sessionMenuPage("diplomacy")(t, s.f[0], s.app[0])
				for _, action := range []string{"disconnect", "disconnect-back", "disconnect", "disconnect-confirm"} {
					if err := s.app[0].HeadlessGameMenuAction(action); err != nil {
						t.Fatal(err)
					}
					if action != "disconnect-confirm" && host.lockstep.gone[slot] != SessionPlaying {
						t.Fatalf("%s put the player out", action)
					}
				}
			} else {
				host.chatCommand(fmt.Sprintf("#Disconnect %d", slot))
			}
			told := false
			s.step(t, "the end of his session", func() bool {
				told = told || slices.ContainsFunc(host.view.MessageLines(), func(l ui.MessageLine) bool { return l.Text == line })
				return s.app[1].HeadlessNoticeOpen() && unitsOf(host.world, slot) == 0
			})
			if !told || host.lockstep.end != SessionPlaying || s.app[0].Screen() != ui.ScreenMap || joined.lockstep.end != SessionKicked {
				t.Fatalf("the host read the line %v on %v, ends %d and %d", told, s.app[0].Screen(), host.lockstep.end, joined.lockstep.end)
			}
			sessionKey(t, s.app[1], "enter")
			if _, open := s.app[1].HeadlessConnection(); !open {
				t.Fatalf("he stands on %v, want Create or Join Game", s.app[1].Screen())
			}
			if got, want := s.app[1].HeadlessMessage(), s.f[1].Words.Engine.Text("session.net.kicked"); got != want {
				t.Fatalf("he reads %q, want %q", got, want)
			}
			s.joinRunning(t, "his return")
			s.turns(t, 3)
			sessionMenuPage("diplomacy")(t, s.f[0], s.app[0])
			if err := s.app[0].HeadlessGameMenuAction("disconnect"); err != nil {
				t.Fatal(err)
			}
			sessionChangeMap(t, s.f[1], s.app[1])
			s.step(t, "his window", func() bool {
				if s.app[1].HeadlessNoticeOpen() {
					sessionKey(t, s.app[1], "enter")
				}
				_, open := s.app[1].HeadlessConnection()
				return open
			})
			s.joinRunning(t, "the next player")
			if err := s.app[0].HeadlessGameMenuAction("disconnect-confirm"); err != nil {
				t.Fatal(err)
			}
			s.turns(t, 2*LockstepCommandDelay)
			if end := s.f[1].live.lockstep.end; end != SessionPlaying || len(host.lockstep.players) != 2 {
				t.Fatalf("the question about the one who left ended the next player's session: %d, players %v", end, host.lockstep.players)
			}
		})
	}
}
