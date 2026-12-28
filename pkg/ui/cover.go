package ui

import (
	"math/bits"
	"time"
)

// CoverKind names a screen shown over a running mission: the campaign
// documents panel and the town's Shop page. One row of coverRows describes
// each, and every raise, open and close goes through the record below.
type CoverKind uint8

const (
	// CoverDocuments is the campaign documents panel.
	CoverDocuments CoverKind = iota
	// CoverShop is the town's page opened by a Shop or Inn use.
	CoverShop
	coverKinds
)

// coverRow is what one screen over the mission is: its screen, whether the map
// is held under it (stepped at the held cadence) or stands, how it is built and
// how it is released, and whether the seam, not the player, ends it.
type coverRow struct {
	shows Screen
	// holdsMap says the map is stepped under the screen like the in-game menu
	// steps it. Without it the map takes no tick.
	holdsMap func(f *flow) bool
	// build prepares the screen and reports whether it may show.
	build func(f *flow) bool
	// release drops what build made.
	release func(f *flow)
	// clearsMsgOnClose says the close clears the flow message; the open
	// always does.
	clearsMsgOnClose bool
	// shown, when set, is how a close is found: the flow polls it and closes
	// once it turns false. A row without it is closed by its own OK or Escape.
	shown func(f *flow) bool
}

var coverRows = [coverKinds]coverRow{
	CoverDocuments: {
		shows:    ScreenDocuments,
		holdsMap: func(*flow) bool { return true },
		build: func(f *flow) bool {
			f.docRegister = 0
			if f.viewer != nil {
				f.docRegister, f.viewer.docRegister = f.viewer.docRegister, 0
			}
			if f.docSrc == nil {
				return false
			}
			pages := registerPages(f.docSrc, f.docRegister)
			if len(pages) == 0 {
				return false
			}
			f.docPanel = newDocumentPanel(f.docArt, f.docFont, pages)
			f.setDocUp(true)
			return true
		},
		release: func(f *flow) {
			if r, ok := f.docSrc.(RegisterSource); ok && f.docRegister != 0 && f.docPanel != nil {
				r.RegisterClosed(f.docRegister, f.docPanel.seenEntries())
			}
			f.docPanel = nil
			f.setDocUp(false)
		},
		clearsMsgOnClose: true,
	},
	CoverShop: {
		shows: ScreenTown,
		// A session's map runs on under the page (SESS-SCREEN-003, TOWN-373).
		holdsMap: func(f *flow) bool { return !f.viewer.mapHold().shop },
		build: func(f *flow) bool {
			s, ok := f.town.(MissionShopScreen)
			if f.screen != ScreenMap || !ok || !s.OpenMissionShop() {
				return false
			}
			f.refreshTown()
			return true
		},
		release: func(f *flow) {
			if s, ok := f.town.(MissionShopScreen); ok && s.MissionShopOpen() {
				s.CloseMissionShop()
				f.refreshTown()
			}
		},
		shown: func(f *flow) bool { return missionShopOpen(f.town) },
	},
}

// coverShown is the screen over the mission now showing, if any, and the
// screen its close returns to.
type coverShown struct {
	kind CoverKind
	back Screen
	up   bool
}

// openCover shows the row's screen over back. It refuses when the row's build
// does, and the player stays where he was.
func (f *flow) openCover(kind CoverKind, back Screen) bool {
	row := &coverRows[kind]
	if !row.build(f) {
		return false
	}
	f.cover = coverShown{kind: kind, back: back, up: true}
	f.setScreen(row.shows)
	f.clearMessage()
	return true
}

// closeCover drops the showing screen and returns to its back screen.
func (f *flow) closeCover() {
	row := &coverRows[f.cover.kind]
	if f.screen == ScreenMod && f.modUI.back == row.shows {
		f.modUI.list = nil
		f.closeModScreen()
	}
	row.release(f)
	f.cover.up = false
	if f.screen == row.shows {
		f.setScreen(f.cover.back)
	}
	if row.clearsMsgOnClose {
		f.clearMessage()
	}
}

// settleCover closes a showing screen whose seam has ended it.
func (f *flow) settleCover() {
	row := &coverRows[f.cover.kind]
	if !f.cover.up || row.shown == nil || row.shown(f) {
		return
	}
	f.closeCover()
}

// coverHoldsMap reports a screen over the mission that holds the map under
// it, over back.
func (f *flow) coverHoldsMap(back Screen) bool {
	row := &coverRows[f.cover.kind]
	return f.cover.up && (f.screen == row.shows || f.screen == ScreenMod && f.modUI.back == row.shows) && f.cover.back == back && row.holdsMap(f)
}

// holdMapUnderCover steps the map under the showing screen when its row says so.
func (a *App) holdMapUnderCover(in appInput, now time.Time) {
	f := a.flow
	if !f.coverHoldsMap(ScreenMap) {
		return
	}
	a.runMapUnder(in, now)
}

func (a *App) runMapUnder(in appInput, now time.Time) {
	f := a.flow
	if f.popupOpen() {
		a.holdMapUnder(ScreenMap, in, now)
		return
	}
	// The page takes the pointer and the keys; the map only runs.
	f.stepCadence(false, false, false, false, false)
	if f.tick != nil {
		f.tick()
	}
	if f.viewer != nil {
		f.viewer.stepUnderPage(now)
	}
}

// RaiseCover asks the front end to show the row's screen over the mission. A
// standing request of the same kind is overwritten, never queued.
func (v *Viewer) RaiseCover(kind CoverKind) {
	if v != nil && kind < coverKinds {
		v.coverRequests |= 1 << kind
	}
}

// ChooseDocumentRegister names the register the next documents request
// opens: 0 is the stock register, any other a mod register's folder. The
// panel's build takes it and leaves 0.
func (v *Viewer) ChooseDocumentRegister(register int32) {
	if v != nil {
		v.docRegister = register
	}
}

func (v *Viewer) CoverRaised(kind CoverKind) bool {
	return v != nil && kind < coverKinds && v.coverRequests&(1<<kind) != 0
}

// TakeCoverRequest reads the lowest-numbered standing request and clears it in
// the same statement.
func (v *Viewer) TakeCoverRequest() (CoverKind, bool) {
	if v == nil || v.coverRequests == 0 {
		return 0, false
	}
	kind := CoverKind(bits.TrailingZeros8(v.coverRequests))
	v.coverRequests &^= 1 << kind
	return kind, true
}
