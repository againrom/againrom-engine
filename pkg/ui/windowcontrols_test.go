package ui

import (
	"image"
	"testing"
	"time"
)

// TestWindowsShareTabPressAndEnter: Tab and Shift+Tab walk a window's live
// controls and wrap, Enter runs the focused button, and a press clicks once
// while its release and the keys are silent, in the game's menu, a question
// and the amount window. Only a movement of the pointer gives a control the
// focus: a pointer that rests where a window opens does not, and typing or a
// key of the list gives it back to the line or the list. A press on a line of
// text or a list is silent.
func TestWindowsShareTabPressAndEnter(t *testing.T) {
	question := dialogRun{Dialog: Dialog{Answers: []dialogAnswer{{Label: "a"}, {Label: "b", Disabled: true}, {Label: "c"}}}}
	for i, step := range []struct {
		in   appInput
		want int
	}{{appInput{PaneMode: true}, 2}, {appInput{PaneMode: true}, 0}, {appInput{PaneMode: true, ShiftHeld: true}, 2}} {
		question.press.keys(question.window(), step.in)
		if got := question.press.focused(question.window()); got != step.want {
			t.Fatalf("question step %d: focus %d, want %d", i, got, step.want)
		}
	}
	if got, ok := question.press.enter(question.window(), appInput{Enter: true}); !ok || got != 2 {
		t.Fatalf("Enter ran answer %d, %v; want the focused 2", got, ok)
	}

	asked := 0
	line := windowSpec{Sound: func(int) { asked++ }, Controls: []controlSpec{{ID: 1, Field: true}, {ID: 2}}}
	for id, want := range []int{1: 0, 2: 1} {
		var run windowRun
		run.point(line, appInput{PrimaryPressed: true}, id, id != 0)
		if asked != want || id != 0 && run.focused(line) != id {
			t.Fatalf("a press on control %d asked for %d clicks, focus %d; want %d", id, asked, run.focused(line), want)
		}
	}

	a := latchMenuApp(t)
	rec := &pressSoundRecorder{}
	a.SetAudio(rec, fixedUISoundBank())
	rows, list := a.flow.menuRows(), a.flow.menuList
	live := func(i int) bool { return rows[i].Enabled && !rows[i].Status }
	a.step(appInput{PaneMode: true}, atAt)
	first := list.Selection()
	for range rows {
		a.step(appInput{PaneMode: true}, atAt)
		if !live(list.Selection()) {
			t.Fatalf("Tab stopped on the dead menu row %d", list.Selection())
		}
		if list.Selection() == first {
			break
		}
	}
	if list.Selection() != first {
		t.Fatalf("Tab did not come round to row %d", first)
	}
	wantClicks(t, rec, 0, "Tab in the menu")
	_, quest := gameMenuRowsFor(t, a)
	a.step(appInput{CursorX: quest.X, CursorY: quest.Y, PrimaryPressed: true}, atAt)
	wantClicks(t, rec, 1, "a menu press")
	a.step(appInput{CursorX: quest.X, CursorY: quest.Y, PrimaryReleased: true}, atAt)
	wantClicks(t, rec, 1, "a menu release")
	if a.flow.menuPage != gameMenuQuestObjectivesPage {
		t.Fatalf("the click opened page %v", a.flow.menuPage)
	}
	a.step(appInput{Enter: true}, atAt)
	wantClicks(t, rec, 1, "Enter in Quest Objectives")

	gold, v, g := openPurseEditor(t)
	rec = &pressSoundRecorder{}
	v.soundPlayer, v.soundBank = rec, fixedUISoundBank()
	x, y, err := gold.HeadlessGoldControlPoint("cancel")
	if err != nil {
		t.Fatal(err)
	}
	g.press(x, y, false)
	g.release(x, y)
	wantClicks(t, rec, 1, "a click on the amount window's Cancel")
	if _, open := gold.HeadlessGold(); open {
		t.Fatal("Cancel left the amount window open")
	}

	a = latchMenuApp(t)
	list = a.flow.menuList
	first = list.Selection()
	_, quest = gameMenuRowsFor(t, a)
	a.step(appInput{}, atAt)
	a.step(appInput{Escape: true}, atAt)
	a.step(appInput{CursorX: quest.X, CursorY: quest.Y, Escape: true}, atAt)
	a.step(appInput{CursorX: quest.X, CursorY: quest.Y}, atAt)
	if got := a.flow.menuList; got == nil || got.Selection() != first {
		t.Fatal("a resting pointer took the row of the menu that opened under it")
	}
	a.step(appInput{CursorX: quest.X + 1, CursorY: quest.Y}, atAt)
	if row := a.flow.menuRows()[a.flow.menuList.Selection()]; row.Action != gameMenuQuestObjectives {
		t.Fatalf("a movement over Quest Objectives left the focus on %v", row.Action)
	}

	a.flow.showConnection(connectSettings)
	box := &a.flow.loadUI.connect.run
	cancel := image.Rect(10, 10, 20, 20)
	l := dialogLayout{LinePitch: 1, Answers: []image.Rectangle{image.Rect(0, 0, 5, 5), cancel}}
	for i, step := range []struct {
		in    appInput
		focus int
	}{
		{appInput{CursorX: 30, CursorY: 30}, dialogField},
		{appInput{CursorX: 15, CursorY: 15}, 1},
		{appInput{CursorX: 15, CursorY: 15, Typed: "1"}, dialogField},
	} {
		if _, done := box.step(step.in, image.Pt(step.in.CursorX, step.in.CursorY), true, l, 0); done {
			t.Fatalf("address box step %d closed it", i)
		}
		if got := box.press.focused(box.window()); got != step.focus {
			t.Fatalf("address box step %d: focus %d, want %d", i, got, step.focus)
		}
	}
	if answer, done := box.step(appInput{CursorX: 15, CursorY: 15, Enter: true}, image.Pt(15, 15), true, l, 0); !done || answer != 0 {
		t.Fatalf("Enter after typing answered %d, %v; want Ok", answer, done)
	}

	films := NewApp("films", nil, nil, nil)
	films.Layout(640, 480)
	films.SetCutsceneLibraryLayout(screensCutsceneLayout(t, "rom1"))
	films.SetCutsceneLibrary([]CutsceneEntry{{"a", "A"}, {"b", "B"}}, []string{"a", "b"}, nil, CutsceneLibraryWords{})
	films.openCutsceneLibrary()
	at := midOf(films.cutsceneLayout().Cancel.Rectangle())
	focus := func(in appInput, want int) {
		t.Helper()
		films.stepMedia(in, time.Time{})
		if got := films.media.press.focused(films.movieWindow()); got != want {
			t.Fatalf("film list focus %d, want %d", got, want)
		}
	}
	focus(appInput{}, movieListControl)
	focus(appInput{CursorX: at.X, CursorY: at.Y}, movieCancelButton)
	focus(appInput{CursorX: at.X, CursorY: at.Y, Down: true}, movieListControl)
}
