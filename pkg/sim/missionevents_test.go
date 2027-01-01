package sim

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Each player with a living hero is told the start and the win once, on every
// machine alike, and what he is given then stands in the World.
func TestMissionFactsReachEachPlayerOnce(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		build := func(told *[]string) *World {
			w := asWorld(t, second, asFighter(1, SelfSlot, 3, 3), asFighter(2, 2, 40, 40), asFighter(3, SelfSlot, 5, 3),
				asFighter(4, 4, 40, 10), asFighter(5, 5, 10, 40))
			for _, slot := range []uint32{SelfSlot, 2, 5} {
				w.SeatHuman(slot)
			}
			w.SetMainHeroes([]EntityID{3, 1, 2, 4})
			hears := func(word string) RuleDecision {
				return RuleDecision{Calls: 64, Decide: func(e RuleEvent, _ bool) int64 {
					var ids []uint32
					for _, u := range e.Party {
						ids = append(ids, u.ID)
					}
					*told = append(*told, fmt.Sprint(word, " ", e.Tick, " ", ids))
					lead := eventTarget{Recipient: RuleRecipient{ID: ids[0]}}
					if _, ok := e.Act.Modify(lead, eventField{Kind: "gold"}, 10); !ok || !e.NoEnemy || e.NoHero || e.Hero.ID != ids[0] {
						t.Error("the lead hero is not the event's", e.Hero.ID, ids)
					}
					if _, ok := e.Act.Spend(3); !ok {
						t.Error("his player did not pay", ids)
					}
					return 0
				}}
			}
			w.SetRules(w.Rules().WithDecision(ruleMissionStarted, hears("started")).WithDecision(ruleMissionWon, hears("won")))
			return w
		}
		purses := func(w *World, want ...int64) {
			t.Helper()
			for i, slot := range []uint32{SelfSlot, 2, 4, 5} {
				if got := w.Balance(slot); got != want[i] {
					t.Fatalf("player %d holds %d, want %d", slot, got, want[i])
				}
			}
		}
		var host, guest []string
		w := build(&host)
		Step(w, nil)
		if want := []string{"started 0 [3 1]", "started 0 [2]"}; !slices.Equal(host, want) {
			t.Fatalf("told %q, want %q", host, want)
		}
		purses(w, 7, 7, 0, 0)

		w.SeatHuman(4)
		w.scripted.entered = []uint32{4}
		form, err := w.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		joined := build(&guest)
		if err := joined.RestoreSession(form, w.SessionWords()); err != nil {
			t.Fatal(err)
		}
		joined.SetMainHeroes([]EntityID{3, 1, 2, 4})
		host = nil
		both := func(steps int) {
			t.Helper()
			for range steps {
				Step(w, nil)
				Step(joined, nil)
				if w.Hash() != joined.Hash() {
					t.Fatal("the machines differ at", w.Tick())
				}
			}
		}
		both(8)
		if want := []string{"started 1 [4]"}; !slices.Equal(host, want) || !slices.Equal(guest, want) {
			t.Fatalf("the entry told %q and %q, want %q", host, guest, want)
		}
		purses(w, 7, 7, 7, 0)

		host, guest = nil, nil
		for range 40 {
			w.won, joined.won = 1, 1
			both(1)
		}
		if w.Outcome() != OutcomeWon || len(host) != 3 || !slices.Equal(host, guest) {
			t.Fatalf("outcome %v, told %q and %q", w.Outcome(), host, guest)
		}
		for i, party := range []string{"[3 1]", "[2]", "[4]"} {
			if want := strings.TrimSuffix(host[0], "[3 1]") + party; !strings.HasPrefix(want, "won ") || host[i] != want {
				t.Fatalf("the win told %q, want %q", host[i], want)
			}
		}
		purses(w, 14, 14, 14, 0)

		var lost []string
		l := build(&lost)
		for range 40 {
			l.won, l.lost = 1, 1
			Step(l, nil)
		}
		if l.Outcome() != OutcomeLost || len(lost) != 2 {
			t.Fatalf("outcome %v, told %q", l.Outcome(), lost)
		}

		// A second is told once for the whole map. One person's purse pays, and
		// nobody's with two. A World saved on a second tells it after the LOAD.
		for _, people := range [][]uint32{{SelfSlot}, {SelfSlot, 2, 5}} {
			clock := func(told *[]string) *World {
				c := build(told)
				c.humanSlots = [len(c.humanSlots)]uint8{}
				for _, slot := range people {
					c.SeatHuman(slot)
				}
				c.SetRules(c.Rules().WithDecision(ruleMissionStarted, RuleDecision{}).WithDecision(ruleMissionSecond, RuleDecision{Calls: 1, Decide: func(e RuleEvent, _ bool) int64 {
					var ids []uint32
					for _, u := range e.Party {
						ids = append(ids, u.ID)
					}
					_, paid := e.Act.Spend(0)
					*told = append(*told, fmt.Sprint(e.Tick, " ", ids, " ", paid, " ", e.Party != nil))
					return 0
				}}))
				return c
			}
			var here, loaded []string
			c := clock(&here)
			for range 32 {
				Step(c, nil)
			}
			saved := mustMarshal(t, c)
			cold := clock(&loaded)
			if err := cold.RestoreSession(saved, c.SessionWords()); err != nil {
				t.Fatal(err)
			}
			cold.SetMainHeroes([]EntityID{3, 1, 2, 4})
			for range 17 {
				Step(c, nil)
				Step(cold, nil)
				if c.Hash() != cold.Hash() {
					t.Fatal("the loaded World differs at", c.Tick())
				}
			}
			tail := " [3 1] true true"
			if len(people) > 1 {
				tail = " [3 1 2] false true"
			}
			if want := []string{"16" + tail, "32" + tail, "48" + tail}; !slices.Equal(here, want) || !slices.Equal(loaded, want[1:]) {
				t.Fatalf("seconds told %q and after the LOAD %q, want %q", here, loaded, want)
			}
			for i := range c.entities {
				c.entities[i].OffMap = true
			}
			here = nil
			c.scripted.began, c.scripted.inStep = 64, true
			c.tellSecond()
			if want := []string{"64 [] false true"}; !slices.Equal(here, want) {
				t.Fatalf("with nobody on the map told %q", here)
			}
		}
	})
}
