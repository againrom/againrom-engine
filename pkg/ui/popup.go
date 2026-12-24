package ui

// A POPUP is a box the map screen draws over the map and holds the player in
// until it is dismissed, and this file holds the ONE ANSWER the whole
// front-end asks about one.
//
// Four things are a function of it and each reads it here: the dim's
// composition, the viewer's camera, the viewer's ambient animation clock, and
// the map arm's own gate over every input a popup takes. Nothing else in this
// package tests for a notice in order to decide any of them.
//
// THE POINT OF THE FILE IS THAT THERE IS ONE ANSWER AND NOT FOUR. The
// product's author has ruled that the in-game menu, when this tree gains
// one, is a second popup and must behave identically. A second popup
// therefore inherits the whole of 0077 by making popupOpen answer true while
// it is up — one more disjunct in one method — and by nothing else.
//
// A LATER POPUP OWNED BY THE FLOW rather than drawn by the viewer must still
// raise THIS answer rather than gain its own beside it. The viewer is where the
// dim, the camera and the clock live, and it is also cmd/mapview's type, so a
// predicate rooted on the flow would be one three of the four readers could not
// reach.

// popupOpen reports whether a popup is standing over this viewer's map.
//
// The standalone developer viewer never sets a font's notice, so this is
// constantly false there and every reader takes the path it took before 0077.
//
// THE SECOND DISJUNCT IS THE IN-GAME MENU, and it is the second popup this
// file was written for. The flow raises menuUp when Escape opens the panel
// and lowers it when the panel closes; nothing else in this package reads
// that field. The dim, the camera pin, the ambient clock and the map arm's
// input gate then all move with it, because all four read here.
func (v *Viewer) popupOpen() bool { return v.NoticeOpen() || v.menuUp || v.docUp }

// popupOpen reports whether a popup is standing over the front-end's open map
// screen. It is the viewer's answer plus the screen test, so it is false on
// every other screen and for a front-end holding no viewer at all.
//
// A popup takes every map-screen input but its own three on every map. Whether
// it also stops the steps is mapHold's answer.
//
// It is a method over noticeOpen rather than a second predicate beside it: the
// rule belongs to "a popup is open" and not to a popup KIND, so the dialogue,
// the outcome and any kind added later are covered by there being no kind test
// here at all.
func (f *flow) popupOpen() bool {
	if f.screen == ScreenSave || f.screen == ScreenMod && f.modUI.back == ScreenGameMenu {
		return f.menuBack == ScreenMap && f.viewer != nil && f.viewer.popupOpen()
	}
	if f.mapShowing() {
		return f.viewer != nil && f.viewer.popupOpen()
	}
	return f.coverHoldsMap(ScreenMap) && f.viewer != nil && f.viewer.popupOpen()
}

// mapHold is what stops the steps of one kind of map while its player has it:
// a window over the map (popupOpen), his own pause (the key and the speed
// slider's stop), and the Shop or Inn page.
type mapHold struct{ window, pause, shop bool }

// The one table of holds. The original's idle gate tests the open panels only
// in a campaign's mode, where the branch runs no pacer arm at all (DLG-STOP-012,
// SESS-IDLE-019, R2-ENGINE-5011), and the pause key arms only there (TEXT-094,
// R2-ENGINE-1181), whatever the number of players (SESSION-363). A session map
// one player opened for himself keeps the window and the pause here (DIV-7232).
var (
	campaignHold = mapHold{window: true, pause: true, shop: true}
	aloneHold    = mapHold{window: true, pause: true}
	networkHold  = mapHold{}
)

// mapHold is the row of the map under v.
func (v *Viewer) mapHold() mapHold {
	switch {
	case v != nil && v.netPoll != nil:
		return networkHold
	case v.readGameMenuContext().Session():
		return aloneHold
	}
	return campaignHold
}

// windowHolds reports whether a window stands over v's map and stops it.
func (v *Viewer) windowHolds() bool { return v.popupOpen() && v.mapHold().window }

// windowHolds is the viewer's answer on the front-end's open map screen.
func (f *flow) windowHolds() bool { return f.popupOpen() && f.viewer.mapHold().window }

// mapShowing reports the mission surface, including windows hosted over it.
//
// THE TEST WIDENED RATHER THAN THE POPUP ANSWER SPLITTING. Until 0158 the menu
// replaced the surface behind it, so "the menu is up" and "the map is showing"
// were exclusive; a popup over a map is neither, and a screen test that still
// read ScreenMap alone would have left the dim, the camera and the world's own
// stop all reading false on every frame the panel stood on.
func (f *flow) mapShowing() bool {
	switch f.menuPlacement().underlay.shows(f.screen) {
	case ScreenMap:
		return true
	case ScreenGameMenu:
		return f.menuBack == ScreenMap
	}
	return false
}
