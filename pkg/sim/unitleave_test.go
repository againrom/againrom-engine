package sim

import (
	"bytes"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestUnitLeaveCoverage(t *testing.T) {
	covered := map[string]absenceRule{}
	for _, row := range unitLeaveRules {
		if row.reader == 0 || row.fields == "" || (row.ways == 0) != (row.effect == nil) {
			t.Errorf("incomplete unit policy for %q", row.fields)
		}
		for _, path := range strings.Fields(row.fields) {
			if prior := covered[path]; prior != 0 && prior != row.reader {
				t.Errorf("conflicting reader policies for World.%s", path)
			}
			covered[path] = row.reader
		}
	}

	// Only the ancestors are marked. Two fields of one type need two paths.
	ancestors := map[reflect.Type]bool{}
	var walk func(reflect.Type, string)
	walk = func(typ reflect.Type, path string) {
		if typ == reflect.TypeFor[EntityID]() {
			if covered[path] == 0 {
				t.Errorf("World.%s has no unit leave policy", path)
			}
			return
		}
		if ancestors[typ] {
			return
		}
		ancestors[typ] = true
		defer delete(ancestors, typ)
		switch typ.Kind() {
		case reflect.Pointer:
			walk(typ.Elem(), path)
		case reflect.Array, reflect.Slice:
			walk(typ.Elem(), path+"[]")
		case reflect.Map:
			walk(typ.Key(), path+"{key}")
			walk(typ.Elem(), path+"{value}")
		case reflect.Struct:
			for i := 0; i < typ.NumField(); i++ {
				field := typ.Field(i)
				walk(field.Type, strings.TrimPrefix(path+"."+field.Name, "."))
			}
		}
	}
	walk(reflect.TypeFor[World](), "")
}

func TestUnitLeaveRoundTrip(t *testing.T) {
	intercept := InnQuest{Kind: innIntercept, Owner: 2, Giver: 9, Target: 9, Subject: 1}
	offer := intercept
	offer.State = innOffered
	other := intercept
	other.Owner, other.Subject = 1, 3
	withQuests := func(w *World) *World {
		w.inn.InnQuests = []InnQuest{intercept, offer, other}
		return w
	}
	leave := func(t *testing.T, w *World) {
		before := w.inn.InnQuests
		w.removePlayerUnits(2)
		if before[0].Owner != 2 || before[0].State != innActive {
			t.Fatal("departure changed shared quest list")
		}
	}
	released := func(w *World) bool {
		q := w.inn.InnQuests
		return len(q) == 2 && q[0].State == innOffered && q[1].Owner == 1 && !w.innNamed(false, 0, 1) && w.innNamed(false, 0, 3)
	}
	retire := func(id EntityID) func(*testing.T, *World) {
		return func(t *testing.T, w *World) {
			t.Helper()
			if err := w.RetireUnboundConstructors([]EntityID{id}); err != nil {
				t.Fatal(err)
			}
			if _, ok := w.Entity(id); ok {
				t.Fatalf("constructor %d still present", id)
			}
		}
	}
	approaching := func(t *testing.T) *World {
		t.Helper()
		w := approachWorld(t)
		armApproach(t, w, Cast(1, 2, 1))
		for range 20 {
			Step(w, nil)
		}
		if e := spAt(t, w, 1); !e.Pursuit.Held || e.Pursuit.Victim != 2 || e.HasAttackTarget {
			t.Fatal("no independent spell pursuit")
		}
		return w
	}
	finishFlyer := func(t *testing.T, w *World) {
		t.Helper()
		w.entities[1].Domain = DomainAir
		w.entities[1].setCurrentHealth(-10)
		w.clearFelled(1)
		w.entities[1].Dwell = 0
		Step(w, nil)
	}
	castEnded := func(w *World) bool {
		_, present := w.Entity(2)
		return !present && len(w.entities) == 1 && !w.entities[0].Pursuit.Held &&
			len(w.bookCasts) == 0 && len(w.scrollCasts) == 0 && w.entities[0].PendingOrder.Kind == PendingNone
	}
	playerGoes := func(t *testing.T, w *World) {
		t.Helper()
		w.SetNetworkSession(true)
		w.SeatHuman(SelfSlot)
		w.SeatHuman(2)
		w.markLeave(2, 0)
		w.fullTick++
		w.tick = uint64(w.fullTick)*scriptCycle + worldPassPhase
		Step(w, nil)
		if !w.PlayerLeft(2) {
			t.Fatal("player still present after the world pass")
		}
	}
	// The player's unit is gone and the cast walks on to its cell (AI-1896).
	castGoesOn := func(w *World) bool {
		if len(w.bookCasts) != 1 || len(w.entities) != 1 {
			return false
		}
		c, e := w.bookCasts[0], w.entities[0]
		return c.Phase == bookApproach && c.AtCell && c.Target == 0 && c.X == 12 && c.Y == 8 &&
			!e.Pursuit.Held && e.HasTarget && e.TargetX == 12 && e.TargetY == 8
	}
	for _, tc := range []struct {
		name    string
		build   func(*testing.T) *World
		depart  func(*testing.T, *World)
		remains func(*World) bool
	}{
		{"quest owner leaves", func(t *testing.T) *World {
			a := spEnt(2, 4, 4)
			a.Owner = 2
			return withQuests(summonWorld(t, 37, 0, a, spEnt(3, 5, 5)))
		}, leave, func(w *World) bool {
			_, present := w.Entity(2)
			return !present && released(w)
		}},
		{"quest owner has no units", func(t *testing.T) *World {
			return withQuests(summonWorld(t, 37, 0, spEnt(3, 5, 5)))
		}, leave, released},
		{"first game keeps contracts until seat reset", func(t *testing.T) *World {
			return withQuests(spWorld(t, 37, nil, spEnt(1, 4, 4), spEnt(3, 5, 5)))
		}, leave, func(w *World) bool { return len(w.inn.InnQuests) == 3 && w.innNamed(false, 0, 1) }},
		{"seat reused after departure", func(t *testing.T) *World {
			return withQuests(spWorld(t, 37, nil, spEnt(1, 4, 4), spEnt(3, 5, 5)))
		}, func(t *testing.T, w *World) {
			w.removePlayerUnits(2)
			w.ClearSeat(2)
		}, func(w *World) bool {
			return len(w.inn.InnQuests) == 1 && w.inn.InnQuests[0].Owner == 1
		}},
		{"hero keeps personal settings", func(t *testing.T) *World {
			w := secondWorld(t, 1, Bounds{Width: 40, Height: 40}, nil, outpostActor(1, SelfSlot, 3, 20, 20))
			fields := slices.Grow(w.Rules().LiveFields(), 1)[:1]
			fields[0].Mod, fields[0].Key, fields[0].Hero, fields[0].Max = "test", "hero", true, 10
			w.SetRules(w.Rules().WithLiveFields(fields, "hero-settings"))
			if err := w.SeatLiveSettings([]LiveSetting{{Actor: 1, Field: 0, Value: 3}}); err != nil {
				t.Fatal(err)
			}
			w.setMissionDoll(1, 17)
			w.entities[0].setCurrentHealth(-50)
			w.entities[0].CorpseDecayed = true
			return w
		}, func(t *testing.T, w *World) { w.returnHero(0, CellPoint{X: 20, Y: 20}) }, func(w *World) bool {
			e, ok := w.Entity(1)
			return ok && e.Alive() && w.MissionDollOf(1) == 17 && w.LiveValue(1, 0) == 3
		}},
		{"departure during spell approach", approaching, playerGoes, castGoesOn},
		{"departure during a missile scroll's approach", func(t *testing.T) *World {
			w := approachWorld(t)
			w.carried[0] = []ItemStack{StackItem(ItemInstance{Code: 0xe10, Kind: 4, Price: 50,
				Effects: []ItemEffect{{Kind: 41, Operand: 1 | 1<<16}}}, 1)}
			stepRead(w, []Command{UseScroll(1, 0, 2)})
			for range 5 {
				Step(w, nil)
			}
			if len(w.scrollCasts) != 1 || w.scrollCasts[0].Started || !w.entities[0].HasTarget {
				t.Fatalf("no scroll on its way: %+v", w.scrollCasts)
			}
			return w
		}, playerGoes, func(w *World) bool {
			if len(w.scrollCasts) != 1 || len(w.entities) != 1 {
				return false
			}
			c, e := w.scrollCasts[0], w.entities[0]
			return !c.Started && c.AtCell && c.Target == 0 && c.X == 12 && c.Y == 8 && e.HasTarget && e.TargetX == 12 && e.TargetY == 8
		}},
		{"flyer goes before approaching caster", approaching, func(t *testing.T, w *World) {
			if err := w.RestoreActorTraversal([]EntityID{2, 1}); err != nil {
				t.Fatal(err)
			}
			finishFlyer(t, w)
		}, castEnded},
		{"flyer goes after approaching caster", approaching, finishFlyer, castEnded},
		{"flyer goes after stored cast", func(t *testing.T) *World {
			w := manualCastWorld(t)
			Step(w, []Command{Cast(1, 2, 1)})
			if p := w.entities[0].PendingOrder; p.Kind != PendingActorCast || !p.Stored {
				t.Fatal("cast was not stored")
			}
			return w
		}, finishFlyer, castEnded},
		{"flyer goes after scroll reader", func(t *testing.T) *World {
			w := scrollFixtureWorld(t, 12, 1)
			Step(w, []Command{UseScroll(1, 0, 2)})
			if len(w.scrollCasts) != 1 || w.scrollCasts[0].Queued {
				t.Fatal("no active scroll reservation")
			}
			return w
		}, finishFlyer, func(w *World) bool { return castEnded(w) && len(w.carried[0]) == 1 }},
		{"decay with an independent pursuit", func(t *testing.T) *World {
			w := spWorld(t, 17, nil, spEnt(1, 2, 2), spEnt(2, 3, 3), spEnt(3, 4, 4))
			w.entities[0].Pursuit = PursuitSearch{Held: true, Victim: 2, Count: 3}
			w.entities[2].Pursuit = PursuitSearch{Held: true, Victim: 1, Count: 4}
			return w
		}, func(t *testing.T, w *World) {
			w.entities[1].HP, w.entities[1].Decay = controlSpiritCorpseHP, DecayStage(consumedCorpseStage)
			if !w.remove([]EntityID{2}, &unitLeave{way: recordDecayed}) {
				t.Fatal("decay refused")
			}
		}, func(w *World) bool {
			return len(w.entities) == 2 && w.entities[0].Pursuit == (PursuitSearch{}) &&
				w.entities[1].Pursuit == (PursuitSearch{Held: true, Victim: 1, Count: 4})
		}},
		{"constructor with a book cast", func(t *testing.T) *World {
			w := manualCastWorld(t)
			orderAndBegin(w, []Command{Cast(1, 2, 1)})
			if len(w.bookCasts) != 1 || w.bookCasts[0].Phase != bookCharging {
				t.Fatal("book cast missing")
			}
			return w
		}, retire(1), func(w *World) bool { return len(w.bookCasts) == 0 }},
		{"constructor with a scroll", func(t *testing.T) *World {
			w := scrollFixtureWorld(t, 12, 1)
			Step(w, []Command{UseScroll(1, 0, 2)})
			if len(w.scrollCasts) != 1 {
				t.Fatal("reserved scroll missing")
			}
			return w
		}, retire(1), func(w *World) bool { return len(w.scrollCasts) == 0 }},
		{"constructor using a fountain", func(t *testing.T) *World {
			w := structureUseWorld(t, 15)
			if !w.beginStructureUse(0, 0) {
				t.Fatal("fountain use refused")
			}
			return w
		}, retire(0), func(w *World) bool { return len(w.structureUses) == 0 }},
		{"constructor with a weapon set", func(t *testing.T) *World {
			w := spWorld(t, 17, nil, spEnt(1, 2, 2), spEnt(2, 3, 3))
			w.equipment[0][0] = ItemInstance{Code: 1, Kind: 2, kit: 1}
			row := handSet{actor: 1}
			row.marks[0][0] = 1
			w.setHandMarks(row)
			return w
		}, retire(1), func(w *World) bool { return len(w.handSets) == 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := tc.build(t)
			tc.depart(t, w)
			if !tc.remains(w) {
				t.Fatal("wrong state after departure")
			}
			form, err := w.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			var cold World
			cold.CopyCarriedInputs(w)
			if err := cold.UnmarshalBinary(form); err != nil {
				t.Fatal(err)
			}
			again, err := cold.MarshalBinary()
			if err != nil || !bytes.Equal(form, again) || w.Hash() != cold.Hash() || !tc.remains(&cold) {
				t.Fatalf("round trip changed the remaining state: %v", err)
			}
			scroll := len(w.scrollCasts) != 0
			if !w.networkSession || len(w.bookCasts) == 0 && !scroll {
				return
			}
			// A player who enters meanwhile sees the same cast end.
			joined := tc.build(t)
			joined.SetNetworkSession(true)
			if err := joined.RestoreSession(form, w.SessionWords()); err != nil {
				t.Fatal(err)
			}
			for range 300 {
				Step(w, nil)
				Step(joined, nil)
				if w.Hash() != joined.Hash() {
					t.Fatalf("the entering player's World parted at tick %d", w.Tick())
				}
			}
			if len(w.bookCasts) != 0 || len(w.scrollCasts) != 0 || len(w.carried[0]) != 0 || w.entities[0].Mana == 100 != scroll {
				t.Fatalf("the cast did not end: %+v, %+v, pack %+v", w.bookCasts, w.scrollCasts, w.carried[0])
			}
		})
	}
}
