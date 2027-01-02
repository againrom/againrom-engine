package main

import (
	"errors"
	"image"
	"slices"
	"testing"
	"time"

	basepkg "againrom/pkg/base"
	"againrom/pkg/launch"
)

// click is a whole press of the mouse button at p.
func (a *app) click(p image.Point) {
	a.press(p)
	a.release(p)
}

// enter is a whole press of Enter.
func (a *app) enter() {
	a.keyDown(byEnter)
	a.keyUp(byEnter)
}

// itemOf is the first item that does act.
func itemOf(t *testing.T, a *app, act action) item {
	t.Helper()
	for _, it := range a.layout() {
		if it.act == act {
			return it
		}
	}
	t.Fatalf("view %d has nothing that does %+v", a.view, act)
	return item{}
}

// A held item goes down and clicks, rises when the pointer leaves and goes down
// on return; its action runs once, on release over it, by mouse or by key.
func TestPressRunsOnReleaseOverTheItem(t *testing.T) {
	r, a := frontApp(t, basepkg.Games()...)
	clicks := 0
	a.deps.click = func(_ string, volume int, play bool) {
		if play && volume > 0 {
			clicks++
		}
	}
	logo := action{aFrontGame, 0}
	on := itemOf(t, a, logo).rect
	over, away := on.Min.Add(on.Size().Div(2)), image.Pt(1, 1)

	a.point(over)
	field := action{aFocus, int(fFolder0)}
	if a.shapeAt(over) != shapeHand || a.shapeAt(away) != shapeArrow {
		t.Error("no hand over an action, or one beside it")
	}
	a.press(over)
	a.point(away)
	if left := a.poseOf(itemOf(t, a, logo)); left != poseRest {
		t.Errorf("left: pose %d", left)
	}
	a.point(over)
	if back := a.poseOf(itemOf(t, a, logo)); back != posePressed || len(r.fakes.started) != 0 {
		t.Errorf("back: pose %d, started %v", back, r.fakes.started)
	}
	a.point(away)
	a.release(away)
	if len(r.fakes.started) != 0 || a.held.by != byNothing {
		t.Fatalf("release elsewhere: started %v, held %+v", r.fakes.started, a.held)
	}
	a.point(over)
	a.press(over)
	a.release(over)
	a.release(over)
	if len(r.fakes.started) != 1 {
		t.Fatalf("release over: started %v", r.fakes.started)
	}

	a.launched(false)
	a.press(over)
	a.wheel(1)
	a.release(over)
	a.press(over)
	a.setFocused(true)
	a.setFocused(false)
	a.release(over)
	if len(r.fakes.started) != 1 {
		t.Errorf("after the wheel and a lost focus: started %v", r.fakes.started)
	}

	a.point(away)
	for !slices.Contains([]action{logo}, a.front.hot) {
		a.step(1)
	}
	a.keyDown(bySpace)
	if held := a.poseOf(itemOf(t, a, logo)); held != posePressed || len(r.fakes.started) != 1 {
		t.Errorf("Space down: pose %d, started %v", held, r.fakes.started)
	}
	a.keyUp(byEnter)
	a.keyUp(bySpace)
	a.keyUp(bySpace)
	if len(r.fakes.started) != 2 {
		t.Errorf("Space up: started %v", r.fakes.started)
	}
	// Five presses went down above: one click for each.
	if clicks != 5 {
		t.Errorf("%d clicks of five presses", clicks)
	}
	a.launched(false)
	a.s.Sound = launch.SoundOff
	a.press(over)
	a.release(over)
	if clicks != 5 {
		t.Errorf("a click with the sound off: %d", clicks)
	}

	a.setView(viewSettings)
	box := itemOf(t, a, field).rect
	if a.shapeAt(box.Min.Add(box.Size().Div(2))) != shapeCaret {
		t.Error("no text caret over a field")
	}
}

// A grey choice neither lights nor goes down, and Tab passes it.
func TestGreyItemTakesNoPress(t *testing.T) {
	_, a := frontApp(t)
	mods := action{kind: aFrontMods}
	it := itemOf(t, a, mods)
	over := it.rect.Min.Add(it.rect.Size().Div(2))
	said := a.status

	a.point(over)
	a.press(over)
	if a.held.by != byNothing || a.front.hot != (action{}) || a.poseOf(it) != poseRest || a.shapeAt(over) != shapeArrow {
		t.Errorf("grey: held %+v, hot %+v, pose %d", a.held, a.front.hot, a.poseOf(it))
	}
	a.release(over)
	if a.view != viewFront || a.status != said {
		t.Errorf("grey: view %d, %q", a.view, a.status)
	}
	if slices.Contains(a.choices(), mods) {
		t.Errorf("Tab reaches a grey choice: %v", a.choices())
	}
}

// Fast presses on any button that starts a program give one start: the buttons
// stand grey in their own words, a line in the corner of every page says so, and
// they come back after the wait, or at once when the program ended with an error.
func TestFastPressesGiveOneStart(t *testing.T) {
	r, a := frontApp(t, basepkg.Games()...)
	clock := time.Unix(0, 0)
	a.deps.now = func() time.Time { return clock }
	var checks []func()
	a.deps.async = func(f func()) { checks = append(checks, f) }
	logo, other, editor := action{aFrontGame, 0}, action{aFrontGame, 1}, action{kind: aFrontEditor}
	hammer := func(want int, when string) {
		t.Helper()
		for range 20 {
			for _, act := range []action{logo, other, editor, {kind: aStartMission}} {
				if it := itemOf(t, a, logo); act.kind != aStartMission && !it.off {
					t.Fatalf("%s: a button can be pressed", when)
				}
				a.apply(act)
				a.heat(act)
				a.keyDown(byEnter)
				a.keyUp(byEnter)
			}
		}
		if len(r.fakes.started) != want {
			t.Fatalf("%s: started %d, want %d", when, len(r.fakes.started), want)
		}
		for _, v := range []viewKind{viewMissions, viewMods, viewFront} {
			if a.show(v); !containsText(a, a.t(cStarting)) || v == viewFront && !containsText(a, a.t(cFrontEditor)) {
				t.Fatalf("%s: page %d shows %q", when, v, texts(a))
			}
		}
	}
	ready := func(when string) {
		t.Helper()
		a.poll()
		if itemOf(t, a, logo).off || itemOf(t, a, editor).off || containsText(a, a.t(cStarting)) {
			t.Fatalf("%s: the buttons wait: %q", when, texts(a))
		}
	}
	clickOn(t, a, logo)
	hammer(1, "after the game")
	clock = clock.Add(launchWait)
	ready("after the wait")

	r.fakes.failLine = "againrom: no picture"
	clickOn(t, a, logo)
	a.poll()
	if a.message() == nil {
		t.Fatal("no message of the failed start")
	}
	a.escape()
	ready("after a failed start")
	r.fakes.failLine, r.fakes.startErr = "", errors.New("boom")
	clickOn(t, a, other)
	a.escape()
	ready("after a program that is not there")

	r.fakes.started, r.fakes.startErr = nil, nil
	clickOn(t, a, editor)
	hammer(0, "while the editor checks")
	if len(checks) != 1 {
		t.Fatalf("%d checks run", len(checks))
	}
	checks[0]()
	a.poll()
	hammer(1, "after the editor")
}
