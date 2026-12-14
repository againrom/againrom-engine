package ui

import (
	"image"
	"image/color"
	"slices"
	"testing"
	"time"
)

// A list page that exists only here, as data on the first game's Load page:
// a colour ground, a press sound on Cancel, a release sound on Delete and a
// blocked rule. The one paint and the one step read each value: the ground
// fills the screen with no window frame, a Delete with nothing to delete
// draws and takes its press as the blocked rule says, and Cancel requests
// its sound and closes the page.
func TestListPageAddedAsDataPaintsAndStepsThroughTheOnePath(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	ground := color.RGBA{R: 30, G: 60, B: 90, A: 255}
	for _, rule := range []blockedRule{blockedDisabled, blockedInert} {
		a, calls := loadScrollApp(t, 1)
		a.flow.menuFont = gameMenuTestFont()
		a.SetSaveDelete(func(string) bool { return false }, func(string) (func() error, error) { return nil, nil })
		rec := &memberRecorder{}
		a.SetAudio(rec, memberBank{})
		page := firstLoadPage(LoadWindowWords{})
		page.pageGround = pageGround{colour: ground}
		page.pressSounds = map[saveControl]string{saveCancelControl: chrgenMembers[4]}
		page.releaseSounds = map[saveControl]string{saveDeleteControl: chrgenMembers[3]}
		page.blocked = rule
		a.SetSavePages(SavePages{Load: page})
		a.flow.openLoad(a.flow.loadBack)

		buttons := func() (map[image.Rectangle]pushButton, *image.RGBA) {
			t.Helper()
			out := map[image.Rectangle]pushButton{}
			widgetRecord = func(c widgetCall) {
				if b, ok := c.state.(pushButton); ok && c.kind == widgetPushButton {
					out[c.rect] = b
				}
			}
			defer func() { widgetRecord = nil }()
			pix, err := a.composeListPage()
			if err != nil {
				t.Fatal(err)
			}
			return out, pix
		}
		at := func(i int) (image.Rectangle, image.Point) {
			r := a.flow.loadPage().Buttons[i].Rect
			x, y, ok := a.nativeFrameToWindow(r.Min.Add(r.Size().Div(2)))
			if !ok {
				t.Fatalf("button %d at %v is not in the window", i, r)
			}
			return r, image.Pt(x, y)
		}
		drawn, pix := buttons()
		if got := pix.RGBAAt(0, 0); got != ground {
			t.Errorf("rule %d: corner %v, want the page's ground %v", rule, got, ground)
		}
		del, p := at(loadDeleteButton)
		if b, ok := drawn[del]; !ok || b.Disabled != (rule == blockedDisabled) {
			t.Errorf("rule %d: Delete drawn %v disabled %v", rule, ok, b.Disabled)
		}
		a.step(appInput{CursorX: p.X, CursorY: p.Y}, now)
		a.step(appInput{CursorX: p.X, CursorY: p.Y, PrimaryPressed: true}, now)
		drawn, _ = buttons()
		if b := drawn[del]; b.sunk() != (rule == blockedInert) {
			t.Errorf("rule %d: Delete held %+v", rule, b)
		}
		a.step(appInput{CursorX: p.X, CursorY: p.Y, PrimaryReleased: true}, now)
		wantDelete := []string{}
		if rule == blockedInert {
			wantDelete = []string{chrgenMembers[3]}
		}
		if got := rec.members(); !slices.Equal(got, wantDelete) || a.flow.loadUI.confirm || len(calls.prepared) != 0 {
			t.Errorf("rule %d: Delete requested %q asked %v prepared %v, want %q and no question", rule, got, a.flow.loadUI.confirm, calls.prepared, wantDelete)
		}
		_, p = at(loadCancelButton)
		a.step(appInput{CursorX: p.X, CursorY: p.Y}, now)
		a.step(appInput{CursorX: p.X, CursorY: p.Y, PrimaryPressed: true}, now)
		a.step(appInput{CursorX: p.X, CursorY: p.Y, PrimaryReleased: true}, now)
		if got := rec.members(); !slices.Equal(got, append(wantDelete, chrgenMembers[4])) || a.Screen() == ScreenLoad {
			t.Errorf("rule %d: Cancel requested %q, screen %v; want %q and the page closed", rule, got, a.Screen(), chrgenMembers[4])
		}
	}
}
