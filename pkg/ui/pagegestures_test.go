package ui

import (
	"image"
	"slices"
	"testing"
	"time"
)

// The gestures the first game gives the command panel, the help text, a radio
// group and the character list.
func TestPageGesturesOfTheFirstGame(t *testing.T) {
	t.Run("a right click on the command panel cancels (MENU-543)", func(t *testing.T) {
		v := missionPaneViewer(t)
		bar, ok := v.commandPanelBar()
		if !ok {
			t.Fatal("no command panel")
		}
		at := commandCellRects(bar)[0].Min.Add(image.Pt(4, 4))
		v.sel, v.armed = selection{11, 22}, true
		rightUpAt(v, at.X, at.Y)
		if v.armed || !slices.Equal(v.sel, selection{11, 22}) {
			t.Fatalf("armed %v selection %v, want the Attack cancelled alone", v.armed, v.sel)
		}
		v.rightPanned = true
		if rightUpAt(v, at.X, at.Y); len(v.sel) != 2 {
			t.Fatal("a map drag let go over the panel cleared the selection")
		}
		v.rightPanned = false
		if rightUpAt(v, at.X, at.Y); len(v.sel) != 0 {
			t.Fatalf("selection %v, want none", v.sel)
		}
	})
	t.Run("a button held over the help text scrolls it (MENU-545)", func(t *testing.T) {
		a, v, now := helpScaledApp(t, 0, 0)
		body := v.helpGeo().body
		hold := func(y, ticks int) int {
			wx, wy := helpWindowPoint(t, v, image.Pt(body.Min.X+20, y))
			a.step(helpPressAt(wx, wy), now)
			for range ticks {
				a.step(helpDown(wx, wy), now)
			}
			a.step(appInput{CursorX: wx, CursorY: wy, PrimaryReleased: true}, now)
			first, _ := v.HelpScroll()
			return first
		}
		// The first repeat gives line 0, the next two a line each.
		if got := hold(body.Max.Y-10, chargenRepeatDelayTicks+2*chargenRepeatIntervalTicks); got != 2 {
			t.Fatalf("held in the lower half: line %d, want 2", got)
		}
		if got := hold(body.Min.Y+10, chargenRepeatDelayTicks); got != 1 {
			t.Fatalf("held in the upper half: line %d, want 1", got)
		}
		if !v.HelpOpen() {
			t.Fatal("the held button closed the panel")
		}
	})
	t.Run("a drag from outside picks a radio row (MENU-534)", func(t *testing.T) {
		values := GameOptionValues{}
		var log []optionWrite
		a := optionsApp(t, &values, &log, nil)
		p, ok := a.flow.settingsPage()
		if !ok {
			t.Fatal("no settings page")
		}
		for i, row := range a.flow.menuRows() {
			c := p.at(a, row)
			if c.kind != settingsRadio || c.disabled {
				continue
			}
			to := c.group.RowRect((c.group.Selected + 1) % len(c.group.Labels))
			at := to.Min.Add(image.Pt(4, 4))
			a.HeadlessPointer("press", c.rect.Min.X-3, c.rect.Min.Y-3)
			a.HeadlessPointer("move", at.X, at.Y)
			a.HeadlessPointer("release", at.X, at.Y)
			if got := p.at(a, a.flow.menuRows()[i]).group.Selected; got == c.group.Selected {
				t.Fatalf("the drag left row %d chosen", got)
			}
			return
		}
		t.Fatal("no radio group")
	})
	t.Run("a double click on a character only chooses him (MENU-551, R2-ENGINE-6058)", func(t *testing.T) {
		for name, a := range multiplayerApps(t) {
			a.flow.menuFont = gameMenuTestFont()
			files := fakeCharacterFiles(&characterStoreCalls{rows: []SaveEntry{{Name: "b.chr", Label: "Beta"}, {Name: "a.chr", Label: "Alpha"}}})
			files.Maps = func(string) []MapChoiceItem { return nil }
			files.Enter = func(string, string) (MapOpener, error) { return nil, nil }
			a.SetCharacterFiles(files)
			a.OpenCharacters()
			r := a.pageListBox(a.flow.loadView()).Row(1)
			x, y, ok := a.nativeFrameToWindow(r.Min.Add(image.Pt(10, r.Dy()/2)))
			if !ok {
				t.Fatalf("%s: row %v is outside the window", name, r)
			}
			now := time.Unix(1_700_000_000, 0)
			for range 2 {
				a.step(appInput{CursorX: x, CursorY: y, PrimaryPressed: true}, now)
				a.step(appInput{CursorX: x, CursorY: y, PrimaryReleased: true}, now.Add(time.Millisecond))
				now = now.Add(100 * time.Millisecond)
			}
			if _, open := a.HeadlessConnection(); open || !a.CharacterList() || a.HeadlessListSelection() != 1 {
				t.Errorf("%s: box %v row %d, want the list on row 1", name, open, a.HeadlessListSelection())
			}
		}
	})
}
