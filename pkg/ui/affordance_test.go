package ui

import (
	"reflect"
	"testing"
)

func afHeld(x, y int) appInput {
	in := atFrame(x, y)
	in.Viewer.Ctrl = true
	return in
}

// afEmpty is the window position of ground holding no unit, where the modifier
// cases are made so that nothing but the modifier is in the frame.
func afEmpty(v *Viewer) (int, int) { return cellPoint(v, atEmptyCol, atEmptyRow) }

func TestTheModifierIsALevelAndNotAToggle(t *testing.T) {
	a, v, _ := atOnMap(t)
	v.sel = selection{atLoID}
	x, y := afEmpty(v)
	for _, held := range []bool{true, true, false, true} {
		in, want := atFrame(x, y), "move"
		if held {
			in, want = afHeld(x, y), "swarm"
		}
		a.step(in, atAt)
		if got := shownCursor(v); got != want || v.AttackArmed() || v.ctrlLatch != held {
			t.Fatalf("Ctrl %v: pointer %q, armed %v, latch %v, want %q without arming", held, got, v.AttackArmed(), v.ctrlLatch, want)
		}
	}
}

func TestTheModifierSurfaceIsUngated(t *testing.T) {
	t.Run("an empty selection", func(t *testing.T) {
		a, v, _ := atOnMap(t)
		x, y := afEmpty(v)

		atArm(a, v)
		if v.AttackArmed() {
			t.Fatal("premise: the key armed over an empty selection, so this case tests nothing")
		}
		a.step(afHeld(x, y), atAt)
		if !v.ctrlLatch || v.AttackArmed() || shownCursor(v) != "default" {
			t.Error("Ctrl should leave the default pointer with nothing selected")
		}
	})

	t.Run("a selection the local participant does not own", func(t *testing.T) {
		a, v, _ := atOnMap(t)
		x, y := afEmpty(v)
		ents := atEntities()
		for i := range ents {
			ents[i].Owner = atOwner + 1
		}
		v.SetEntities(ents)
		v.SetLocalOwner(atOwner)
		v.sel = selection{atLoID}

		atArm(a, v)
		if v.AttackArmed() {
			t.Fatal("premise: the key armed over a foreign selection, so this case tests nothing")
		}
		a.step(afHeld(x, y), atAt)
		if !v.ctrlLatch || v.AttackArmed() || shownCursor(v) != "default" {
			t.Error("Ctrl should leave the default pointer with a foreign selection")
		}
	})
}

func TestTheModifierIsNotSpentByThePressAndTheKeyStillIs(t *testing.T) {
	t.Run("a press under the held modifier attacks, and a second press attacks again", func(t *testing.T) {
		a, v, s := atOnMap(t)
		v.sel = selection{atLoID, atHiID}
		x, y := cellPoint(v, atFoeCol, atFoeRow)

		afTap := func() {
			down := afHeld(x, y)
			down.PrimaryPressed = true
			down.Viewer.PrimaryDown = true
			a.step(down, atAt)
			up := afHeld(x, y)
			up.PrimaryReleased = true
			a.step(up, atAt)
		}
		afTap()
		a.step(afHeld(x, y), atAt)
		if v.AttackArmed() || shownCursor(v) != "attack" {
			t.Fatal("holding Ctrl after the tap should keep the attack pointer without arming A")
		}
		afTap()

		want := []aimed{{atLoID, atFoeID, 0}, {atHiID, atFoeID, 0}, {atLoID, atFoeID, 0}, {atHiID, atFoeID, 0}}
		if !reflect.DeepEqual(s.attacks, want) {
			t.Errorf("two presses under one held modifier gave %v, want %v", s.attacks, want)
		}
		if len(s.orders) != 0 || len(s.marches) != 0 {
			t.Errorf("unexpected moves %v or marches %v", s.orders, s.marches)
		}
	})

	t.Run("a Ctrl box selects without giving an order", func(t *testing.T) {
		a, v, s := atOnMap(t)
		v.sel = selection{atLoID}
		x0, y0, x1, y1 := cellSpan(v, atHiCol, atHiRow, atHiCol, atHiRow)
		in := afHeld(x0, y0)
		in.PrimaryPressed, in.Viewer.PrimaryDown = true, true
		a.step(in, atAt)
		in = afHeld(x1, y1)
		in.Viewer.PrimaryDown = true
		a.step(in, atAt)
		if got := shownCursor(v); got != "default" {
			t.Fatalf("Ctrl box pointer %q", got)
		}
		in.Viewer.PrimaryDown, in.PrimaryReleased = false, true
		a.step(in, atAt)
		if !reflect.DeepEqual(v.sel, selection{atHiID}) || len(s.orders)+len(s.attacks)+len(s.marches) != 0 || v.AttackArmed() {
			t.Fatalf("Ctrl box: selected %v, moves %v attacks %v marches %v", v.sel, s.orders, s.attacks, s.marches)
		}
	})

	t.Run("the key is still spent by its press", func(t *testing.T) {
		a, v, s := atOnMap(t)
		v.sel = selection{atLoID}
		atArm(a, v)
		atPress(a, v, atFoeCol, atFoeRow)
		if v.AttackArmed() {
			t.Fatal("the key's mode survived the press that consumed it")
		}
		atPress(a, v, atFoeCol, atFoeRow)

		want := []aimed{{atLoID, atFoeID, 0}}
		if !reflect.DeepEqual(s.attacks, want) {
			t.Errorf("attacks = %v, want %v", s.attacks, want)
		}
	})
}

func TestFocusLossClearsArmedAttackAndModifiers(t *testing.T) {
	t.Run("the key's mode", func(t *testing.T) {
		a, v, _ := atOnMap(t)
		v.sel = selection{atLoID}
		atArm(a, v)
		if !v.AttackArmed() {
			t.Fatal("premise: the key did not arm")
		}

		x, y := afEmpty(v)
		in := atFrame(x, y)
		in.Unfocused = true
		a.step(in, atAt)
		if v.AttackArmed() {
			t.Error("an unfocused tick left the key's mode up")
		}
	})

	t.Run("a held key on an unfocused release", func(t *testing.T) {
		a, v, s := atOnMap(t)
		v.sel = selection{atLoID}
		x, y := afEmpty(v)
		down := afHeld(x, y)
		down.PrimaryPressed, down.Viewer.PrimaryDown = true, true
		a.step(down, atAt)
		if shownCursor(v) != "swarm" {
			t.Fatal("expected swarm before focus loss")
		}
		lost := afHeld(x, y)
		lost.Unfocused, lost.PrimaryReleased = true, true
		lost.Viewer.Alt, lost.Viewer.Shift = true, true
		a.step(lost, atAt)
		if v.ctrlLatch || v.altLatch || v.shiftLatch || v.AttackArmed() || shownCursor(v) != "move" {
			t.Fatal("unfocused frame kept a modifier or armed attack")
		}
		if len(s.marches) != 0 || len(s.attacks) != 0 || len(s.orders) != 1 {
			t.Fatalf("unfocused release: marches %v attacks %v moves %v", s.marches, s.attacks, s.orders)
		}
		a.step(atFrame(x, y), atAt)
		if v.AttackArmed() || shownCursor(v) != "move" {
			t.Error("the modifier came back with focus")
		}
	})
}

func TestAPopupTakesTheModeAndDoesNotGiveItBack(t *testing.T) {
	for _, armed := range []bool{false, true} {
		f := newPopupFix(t, haltOpts{})
		f.selectA()
		f.a.SetCursorRegistry(mcRegistry())
		in := f.at(popupEmptyCol, popupEmptyRow)
		if armed {
			key := in
			key.Attack = true
			f.frame(key)
		}
		in.Viewer.Ctrl = true
		f.frame(in)
		want := "swarm"
		if armed {
			want = "attack"
		}
		if got := f.a.flow.cursor.CurrentName(); got != want || f.v.AttackArmed() != armed {
			t.Fatalf("before popup: pointer %q, want %q, armed %v", got, want, armed)
		}

		f.open()
		f.frame(in)
		if got := f.a.flow.cursor.CurrentName(); got != want || f.v.ctrlLatch || f.v.AttackArmed() {
			t.Fatalf("first popup frame: pointer %q, want %q, Ctrl %v, attack %v", got, want, f.v.ctrlLatch, f.v.AttackArmed())
		}
		in.PrimaryPressed, in.Viewer.PrimaryDown = true, true
		f.frame(in)
		if got := f.a.flow.cursor.CurrentName(); got != "default" || f.v.ctrlLatch || f.v.AttackArmed() {
			t.Fatalf("second popup frame: pointer %q, want default, Ctrl %v, attack %v", got, f.v.ctrlLatch, f.v.AttackArmed())
		}
		f.v.ClearNotice()
		if f.a.flow.popupOpen() {
			t.Fatal("setup: the notice did not close")
		}
		in.PrimaryPressed, in.Viewer.PrimaryDown, in.PrimaryReleased = false, false, true
		f.frame(in)
		if got := f.a.flow.cursor.CurrentName(); got != "swarm" || !f.v.ctrlLatch || f.v.AttackArmed() {
			t.Fatalf("first map frame: pointer %q, want swarm, Ctrl %v, attack %v", got, f.v.ctrlLatch, f.v.AttackArmed())
		}
		if !f.s.empty() {
			t.Fatal("the popup press issued a map order")
		}
	}
}
