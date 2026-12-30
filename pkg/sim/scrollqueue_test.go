package sim

import (
	"bytes"
	"reflect"
	"testing"
)

// scrollQueueWorld is the manual caster carrying a stack of teleport scrolls
// (index 0) and one scroll of the damaging spell (index 1), in the profile of
// the named game.
func scrollQueueWorld(t *testing.T, second bool, teleports uint32) *World {
	t.Helper()
	w := manualCastWorld(t)
	wakeGroups(w)
	if second {
		w.rom2, w.game = &rom2ScriptState{Groups: []CurrentROM2GroupActivity{{Owner: 2, Group: effectiveGroup(&w.entities[0]), Forced: true}}}, newGameProfile(ScriptROM2)
	}
	w.carried[0] = []ItemStack{
		StackItem(ItemInstance{Code: 0xe10, Kind: 4, Price: 50, Effects: []ItemEffect{{Kind: 41, Operand: 26 | 60<<16}}}, teleports),
		StackItem(ItemInstance{Code: 0xe11, Kind: 4, Price: 51, Effects: []ItemEffect{{Kind: 41, Operand: 1 | 60<<16}}}, 1),
	}
	return w
}

func scrollQueueGames(t *testing.T, run func(t *testing.T, second bool)) {
	for _, second := range []bool{false, true} {
		name := "first"
		if second {
			name = "second"
		}
		t.Run(name, func(t *testing.T) { run(t, second) })
	}
}

func scrollQueuedCount(w *World) int {
	n := 0
	for _, c := range w.scrollCasts {
		if c.Queued {
			n++
		}
	}
	return n
}

func teleportStack(w *World) uint32 {
	for _, s := range w.carried[0] {
		if s.Price == 50 {
			return s.Count
		}
	}
	return 0
}

// Two teleport scrolls used in a row both cast, the second after the first.
// In both games the second, read during the started first cast, sits in the
// reader's one scroll pointer: it survives a save, the first cast's release
// destroys it, and the second cast pays Teleport's mana (AI-1274,
// R2-ENGINE-3587).
func TestScrollQueueTwoTeleportsBothCast(t *testing.T) {
	scrollQueueGames(t, func(t *testing.T, second bool) {
		w := scrollQueueWorld(t, second, 2)
		first, next := CellPoint{X: 6, Y: 5}, CellPoint{X: 8, Y: 7}
		stepRead(w, []Command{UseScrollAt(1, 0, first)})
		stepRead(w, []Command{UseScrollAt(1, 0, next)})
		if scrollQueuedCount(w) != 1 || len(w.scrollCasts) != 2 || w.scrollCasts[0].Queued {
			t.Fatalf("second scroll not queued behind the first: %+v", w.scrollCasts)
		}
		if !w.scrollCasts[0].Started || !w.scrollCasts[1].Held {
			t.Fatalf("second scroll not held behind a started cast: %+v", w.scrollCasts)
		}
		if !second {
			form, err := w.MarshalBinary()
			var loaded World
			if err == nil {
				err = loaded.UnmarshalBinary(form)
			}
			if err != nil || !reflect.DeepEqual(loaded.ScrollCasts(), w.ScrollCasts()) || loaded.Hash() != w.Hash() {
				t.Fatalf("held scroll changed through the save (%v): %+v", err, loaded.ScrollCasts())
			}
		}
		var seen []CellPoint
		before, least, spent := w.entities[0].Mana, w.entities[0].Mana, false
		for n := 0; n < 400 && (len(w.scrollCasts) != 0 || len(seen) < 2); n++ {
			Step(w, nil)
			least = min(least, w.entities[0].Mana)
			spent = spent || len(w.scrollCasts) == 1 && w.scrollCasts[0].Spent
			at := CellPoint{X: w.entities[0].X, Y: w.entities[0].Y}
			if (at == first || at == next) && (len(seen) == 0 || seen[len(seen)-1] != at) {
				seen = append(seen, at)
			}
		}
		if !reflect.DeepEqual(seen, []CellPoint{first, next}) || len(w.carried[0]) != 1 || len(w.scrollCasts) != 0 {
			t.Fatalf("relocations %v, pack %+v, casts %+v", seen, w.carried[0], w.scrollCasts)
		}
		if paid := before - least; !spent || paid != 7 {
			t.Fatalf("spent %v, mana paid %d", spent, paid)
		}
	})
}

func TestTwoReservedScrollsCastInOrderAfterLoad(t *testing.T) {
	w := scrollQueueWorld(t, false, 2)
	w.carried[0][0] = StackItem(scrollItemAt(26, 1), 2)
	bindOperationsPack(t, w, 0)
	first, next := CellPoint{X: 14, Y: 6}, CellPoint{X: 14, Y: 9}
	Step(w, []Command{UseScrollAt(1, 0, first), UseScrollAt(1, 0, next)})
	casts := w.ScrollCasts()
	if len(casts) != 2 || casts[0].Started || !casts[1].Queued ||
		casts[0].Reservation == 0 || casts[1].Reservation == 0 || casts[0].Reservation == casts[1].Reservation {
		t.Fatalf("waiting scrolls: %+v", casts)
	}
	w = reloadOperations(t, w)
	if !reflect.DeepEqual(w.ScrollCasts(), casts) {
		t.Fatalf("loaded scrolls: %+v", w.ScrollCasts())
	}
	raw, section := mustMarshal(t, w), w.appendSavedObjects(nil)
	at := bytes.Index(raw, section)
	if at < 0 || len(w.savedObjects.BookRoots) != 0 {
		t.Fatal("expected the two reservations at the end of the object section")
	}
	for _, crossed := range []bool{false, true} {
		bad := bytes.Clone(raw)
		end := at + len(section) - savedObjectsSpanLen
		left, right := bad[end-24:end-12], bad[end-12:end]
		if crossed {
			copy(left, right)
		}
		copy(right, raw[end-24:end-12])
		var rejected World
		if rejected.UnmarshalBinary(bad) == nil {
			t.Fatalf("accepted invalid reservations, crossed=%v", crossed)
		}
	}
	var seen []CellPoint
	for n := 0; n < 400 && len(w.scrollCasts) > 0; n++ {
		Step(w, nil)
		at := CellPoint{X: w.entities[0].X, Y: w.entities[0].Y}
		if (at == first || at == next) && (len(seen) == 0 || seen[len(seen)-1] != at) {
			seen = append(seen, at)
		}
	}
	if !reflect.DeepEqual(seen, []CellPoint{first, next}) || teleportStack(w) != 0 || len(w.scrollCasts) != 0 {
		t.Fatalf("relocations %v, pack %+v, casts %+v", seen, w.carried[0], w.scrollCasts)
	}
}

// Two scrolls read before the first cast starts: the second game casts once,
// at the second read's cell, the first scroll gone from the pack and no mana
// paid (R2-ENGINE-3587); the first game casts both, the second after the
// first.
func TestScrollReadBeforeTheCastStartsReplacesIt(t *testing.T) {
	scrollQueueGames(t, func(t *testing.T, second bool) {
		w := scrollQueueWorld(t, second, 3)
		first, next := CellPoint{X: 6, Y: 5}, CellPoint{X: 8, Y: 7}
		Step(w, []Command{UseScrollAt(1, 0, first), UseScrollAt(1, 0, next)})
		want := map[bool]int{false: 2, true: 1}[second]
		if len(w.scrollCasts) != want || teleportStack(w) != 1 || w.scrollCasts[0].X != map[bool]int32{false: first.X, true: next.X}[second] {
			t.Fatalf("records %d want %d, pack %d: %+v", len(w.scrollCasts), want, teleportStack(w), w.scrollCasts)
		}
		var seen []CellPoint
		before, least := w.entities[0].Mana, w.entities[0].Mana
		for n := 0; n < 400 && len(w.scrollCasts) != 0; n++ {
			Step(w, nil)
			least = min(least, w.entities[0].Mana)
			at := CellPoint{X: w.entities[0].X, Y: w.entities[0].Y}
			if (at == first || at == next) && (len(seen) == 0 || seen[len(seen)-1] != at) {
				seen = append(seen, at)
			}
		}
		wantSeen := map[bool][]CellPoint{false: {first, next}, true: {next}}[second]
		if !reflect.DeepEqual(seen, wantSeen) || teleportStack(w) != 1 || before != least {
			t.Fatalf("relocations %v want %v, pack %d, mana %d to %d", seen, wantSeen, teleportStack(w), before, least)
		}
	})
}

// A hero who leaves the map with two scrolls ordered and none begun keeps both.
func TestMissionReturnGivesBackTheQueuedScroll(t *testing.T) {
	w := scrollQueueWorld(t, false, 3)
	w.entities[0].TypeID = HumanTypeID
	w.applyCommands([]Command{UseScrollAt(1, 0, CellPoint{X: 6, Y: 5}), UseScrollAt(1, 0, CellPoint{X: 8, Y: 7})}, nil)
	if len(w.scrollCasts) != 2 || scrollQueuedCount(w) != 1 || teleportStack(w) != 1 {
		t.Fatalf("pack %d, casts %+v; want one scroll left, one cast and one queued", teleportStack(w), w.scrollCasts)
	}
	if err := w.NormalizeMissionSurvivors(w.entities[0].Owner); err != nil {
		t.Fatal(err)
	}
	if teleportStack(w) != 3 || len(w.scrollCasts) != 0 {
		t.Fatalf("pack %d, casts %+v; want all three scrolls back", teleportStack(w), w.scrollCasts)
	}
}

// A scroll used during a book wind-up leaves the wind-up running and casts
// after the release.
func TestScrollQueueWaitsBehindBookWindUp(t *testing.T) {
	scrollQueueGames(t, func(t *testing.T, second bool) {
		w := scrollQueueWorld(t, second, 1)
		target := CellPoint{X: 6, Y: 5}
		stepRead(w, []Command{Cast(1, 2, 1)})
		if !w.orderStateAt(0).charging() {
			t.Fatal("no wind-up to wait behind")
		}
		stepRead(w, []Command{UseScrollAt(1, 0, target)})
		if scrollQueuedCount(w) != 1 || !w.orderStateAt(0).charging() || teleportStack(w) != 0 {
			t.Fatalf("scroll did not wait: casts %+v book %+v", w.scrollCasts, w.bookCasts)
		}
		hurt, moved := -1, -1
		for n := 0; n < 400 && moved < 0; n++ {
			Step(w, nil)
			if hurt < 0 && w.entities[1].HP < 100 {
				hurt = n
			}
			if w.entities[0].X == target.X && w.entities[0].Y == target.Y {
				moved = n
			}
		}
		if hurt < 0 || moved < 0 || moved <= hurt || len(w.scrollCasts) != 0 {
			t.Fatalf("book hit at %d, teleport at %d, casts %+v", hurt, moved, w.scrollCasts)
		}
	})
}

// A scroll used during a cast recovery waits for the recovery to end and
// pays no mana (R2-ENGINE-3587 for the second game).
func TestScrollQueueWaitsBehindRecovery(t *testing.T) {
	scrollQueueGames(t, func(t *testing.T, second bool) {
		w := scrollQueueWorld(t, second, 1)
		target := CellPoint{X: 6, Y: 5}
		w.entities[0].CastWait = 40
		Step(w, []Command{UseScrollAt(1, 0, target)})
		if scrollQueuedCount(w) != 1 || w.entities[0].CastWait == 0 {
			t.Fatalf("scroll did not wait: casts %+v wait %d", w.scrollCasts, w.entities[0].CastWait)
		}
		moved, before, least := -1, w.entities[0].Mana, w.entities[0].Mana
		for n := 1; n < 400 && moved < 0; n++ {
			Step(w, nil)
			least = min(least, w.entities[0].Mana)
			if w.entities[0].X == target.X && w.entities[0].Y == target.Y {
				moved = n
			}
		}
		if moved < 30 || len(w.scrollCasts) != 0 || len(w.carried[0]) != 1 || least != before {
			t.Fatalf("teleport at %d, casts %+v, pack %+v, mana %d to %d", moved, w.scrollCasts, w.carried[0], before, least)
		}
	})
}

// A waiting scroll whose target's body is gone before it starts returns its
// item.
func TestScrollQueueRefundsWhenTheBodyIsGone(t *testing.T) {
	scrollQueueGames(t, func(t *testing.T, second bool) {
		w := scrollQueueWorld(t, second, 1)
		w.entities[0].CastWait = 200
		Step(w, []Command{UseScroll(1, 1, 2)})
		if scrollQueuedCount(w) != 1 || len(w.carried[0]) != 1 {
			t.Fatalf("scroll did not wait: casts %+v pack %+v", w.scrollCasts, w.carried[0])
		}
		Step(w, []Command{Damage(2, 500)})
		w.entities[1].Decay, w.entities[1].Dwell, w.entities[1].CorpseDecayed = DecayBones, 0, true
		for n := 0; n < 20 && len(w.scrollCasts) != 0; n++ {
			Step(w, nil)
		}
		if len(w.scrollCasts) != 0 || len(w.carried[0]) != 2 || w.carried[0][1].Count != 1 {
			t.Fatalf("item not refunded: casts %+v pack %+v", w.scrollCasts, w.carried[0])
		}
		if w.entities[0].CastWait == 0 {
			t.Fatal("the refund ended the recovery in progress")
		}
	})
}

// A third scroll replaces the waiting one, returns its item and survives a
// native save and load.
func TestScrollQueueThirdReplacesWaitingAndSaves(t *testing.T) {
	scrollQueueGames(t, func(t *testing.T, second bool) {
		w := scrollQueueWorld(t, second, 3)
		a, b := CellPoint{X: 6, Y: 5}, CellPoint{X: 8, Y: 7}
		w.entities[0].CastWait = 200
		stepRead(w, []Command{UseScrollAt(1, 0, a)})
		stepRead(w, []Command{UseScrollAt(1, 0, b)})
		if scrollQueuedCount(w) != 1 || len(w.scrollCasts) != 1 || w.scrollCasts[0].X != b.X || w.scrollCasts[0].Y != b.Y || teleportStack(w) != 2 {
			t.Fatalf("waiting scroll not replaced: casts %+v pack %+v", w.scrollCasts, w.carried[0])
		}
		// Behind a started cast the waiting scroll is held in the scroll
		// pointer, and a third read loses it (AI-1274; the second game's two
		// reads in one wind-up are Unknown in R2-ENGINE-3587 and compose the
		// same way).
		h := scrollQueueWorld(t, second, 3)
		stepRead(h, []Command{UseScrollAt(1, 0, a)})
		stepRead(h, []Command{UseScrollAt(1, 0, b)})
		stepRead(h, []Command{UseScrollAt(1, 0, CellPoint{X: 9, Y: 9})})
		if len(h.scrollCasts) != 2 || teleportStack(h) != 0 {
			t.Fatalf("third read: pack %d, want 0; casts %+v", teleportStack(h), h.scrollCasts)
		}
		if second {
			// The synthetic second-game state has no native form to save.
			return
		}
		form, err := w.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		var loaded World
		if err := loaded.UnmarshalBinary(form); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(loaded.ScrollCasts(), w.ScrollCasts()) || loaded.Hash() != w.Hash() {
			t.Fatalf("queued scroll changed through the save: %+v", loaded.ScrollCasts())
		}
	})
}
