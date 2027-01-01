package ui

import (
	"testing"
	"time"
)

func TestClosingTheWindowTellsAHeroNotStored(t *testing.T) {
	c := newCoverFix(t, 0)
	c.a.flow.menuFont = gameMenuTestFont()
	c.a.flow.loadUI.session = func(string) { c.a.flow.setScreen(ScreenLoad) }
	c.v.SetGameMenuContext(func() GameMenuContext { return GameMenuContext{Exit: GameMenuExitLeavesMap} })
	c.a.flow.advance = func(actions ...NoticeAction) (NoticeDest, string, MapOpener) {
		if len(actions) == 1 && actions[0] == NoticeLeave {
			c.v.SetUnstored("the disk is full")
		}
		return NoticeToMenu, "", nil
	}
	if c.a.step(appInput{Close: true}, time.Now()) || c.a.flow.loadUI.mismatch == nil {
		t.Fatal("the program ended without telling that the hero is not stored")
	}
	if !c.a.step(appInput{Close: true}, time.Now()) {
		t.Fatal("a second close did not end the program")
	}
}

func TestRightButtonHeldThroughTheMenuKeepsTheSelection(t *testing.T) {
	f := newPopupFix(t, haltOpts{})
	f.selectA()
	f.frame(haltNeutral())
	in := f.at(popupBCol, popupBRow)
	in.SecondaryPressed, in.Viewer.SecondaryDown = true, true
	f.frame(in)
	in.SecondaryPressed = false
	in.Viewer.CursorX += 40
	in.CursorX += 40
	f.frame(in)
	esc := in
	esc.Escape = true
	f.frame(esc)
	f.frame(in)
	f.frame(esc)
	f.frame(in)
	in.Viewer.SecondaryDown, in.SecondaryReleased = false, true
	f.frame(in)
	if got := f.v.marked(); len(got) != 1 || got[0] != popupAID {
		t.Fatal("selected after the release", got)
	}
}
