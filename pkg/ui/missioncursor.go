package ui

import "image"

// THE MISSION MAP'S OWN CURSOR SELECTION.
//
// THE THREE ARE TRIED IN THIS ORDER because the decoded routines are:
// AI-CURSOR-190's own routine tests the four screen edges before falling to
// its "normal hover path", and AI-CURSOR-207's block does the same, jumping
// past its own widget test on an edge match. TOWN-613 (Medium) places that
// block at the character panel. The width of our bands is DIV-253's.
// A pointer at both an edge and a unit's own picked rectangle is drawn as the
// edge, never the unit, for that reason.

// missionEdgeBands is the window's own edge-scroll band membership for a
// position: the four flags panIntent adds a pan term for and the four
// missionEdgeArrow names an arrow from. It is ONE function so that the two
// cannot come to describe different bands, which is the shape step already
// uses for the camera itself.
//
// A position outside the window, and a window with no area, are in no band.
// panIntent has always refused both — a pointer that has left the window
// reports a position, and treating it as an edge would pan the map for as long
// as it sat on another window — and the arrow refuses them for the same
// reason.
func missionEdgeBands(x, y, w, h, margin int) (left, right, top, bottom bool) {
	if w <= 0 || h <= 0 || x < 0 || y < 0 || x >= w || y >= h {
		return false, false, false, false
	}
	return x < margin, x >= w-margin, y < margin, y >= h-margin
}

// edgeScrollBands is missionEdgeBands over this tick's pointer position and
// the strip's width in the layout's pixels. A held primary button suppresses
// it, so a tick that pans by drag does not also edge-scroll, and a viewer
// that has never observed a cursor has no position to test. The camera pan
// and the edge arrow both ask this one function, so an arrow shows exactly
// on the ticks the edge-scroll term runs. primaryDown is a parameter because
// panIntent holds the tick's own Input and the cursor path holds the stored
// v.primaryDown. It does not ask whether the camera can still move: at the
// world's edge the arrow still shows, as AI-CURSOR-190's routine tests the
// screen edge and nothing about the camera's limits.
func (v *Viewer) edgeScrollBands(primaryDown bool) (left, right, top, bottom bool) {
	if primaryDown || !v.hasWinCursor || v.onModCorner(v.winCursorX, v.winCursorY) {
		return false, false, false, false
	}
	win := v.place.WindowSize()
	return missionEdgeBands(v.winCursorX, v.winCursorY, win.X, win.Y, v.edgeMargin())
}

// onScreenEdge reports a window position on the originals' own scroll edge: the
// first pixel or the last two (AI-CURSOR-190, R2-ENGINE-5823). A click there
// finds an arrow and gives no armed order; the rest of our wider strip still
// gives it (DIV-253).
func (v *Viewer) onScreenEdge(x, y int) bool {
	win := v.place.WindowSize()
	return win.X > 0 && win.Y > 0 && (x <= 0 || y <= 0 || x >= win.X-2 || y >= win.Y-2)
}

func missionEdgeArrow(left, right, top, bottom bool) (string, bool) {
	switch {
	case left && top:
		return "arrow7", true
	case left && bottom:
		return "arrow5", true
	case left:
		return "arrow6", true
	case right && top:
		return "arrow1", true
	case right && bottom:
		return "arrow3", true
	case right:
		return "arrow2", true
	case top:
		return "arrow0", true
	case bottom:
		return "arrow4", true
	}
	return "", false
}

// The owner-facing minimap is a camera control, independent of armed orders.
func (v *Viewer) minimapModeCursor() (string, bool) {
	if !v.hasCursor {
		return "", false
	}
	return v.minimapActionCursor(v.cursorX, v.cursorY)
}

func (v *Viewer) minimapActionCursor(x, y int) (string, bool) {
	if !v.minimapCaptures(x, y) {
		return "", false
	}
	return "default", true
}

// AI-CURSOR-052
func (v *Viewer) missionHoverCursor() (string, bool) {
	if !v.hasCursor {
		return "", false
	}
	// REPLACEMENT (1), THE MARQUEE (`AI-CURSOR-230`): a live marquee gives
	// `default` over the ordinary pointer and over an armed mode's. A cast
	// chosen in the book keeps its own pointer.
	if v.marqueeLive() && !v.castFromBook() {
		return "default", true
	}
	// REPLACEMENTS (2) AND (3), the map view's children 2 and 3.
	// groundSurfaceCaptures is that set, already written for the ground drop
	// and already the five boxes this build draws over the map.
	if !v.gameAreaAt(v.cursorX, v.cursorY) {
		return "default", true
	}
	// REPLACEMENTS (4) AND (5), the held-item cursor and `backpack`, are the
	// drag's own: dragItemPresent draws the item and putBackAt names the other.
	if name, ok := v.armedMissionCursorAt(v.cursorX, v.cursorY); ok {
		return name, true
	}
	mask, hit, hasHit := v.hoverMask(v.cursorX, v.cursorY)
	present := presentSelected(v.sel, v.entities)
	return hoverCursorName(present, v.selectionSummary(), mask, hit, hasHit,
		v.ctrlLatch, v.altLatch, v.missionScreen.Pointer), true
}

// gestureCursorAt is the cursor a MAP CLICK at this frame position was made
// under, and it is what turns that click into an order (`AI-CLICK-050`, story
// 1034). It is the same cascade missionHoverCursor runs, at a caller-supplied
// point and without the drawn cursor's own three concerns.
//
// IT DOES NOT TEST hasCursor. The hover cursor answers "what picture is on
// screen", and there is no picture with no pointer; a click is delivered with
// its own coordinates whether or not a hover tick preceded it, which is exactly
// the headless case -- a scenario delivers a press and a release with no move
// between them, and the arm it takes must be the one a played frame takes.
//
// IT DOES NOT APPLY THE MARQUEE OR CHILD-WIDGET REPLACEMENTS. Both give
// `default`, which has no arm, and both are already handled before any cursor
// is read: a marquee release goes to the rectangle form inside `decide` without
// consulting the cursor at all, and every child widget this build draws over
// the map swallows its own press earlier in `command`.
//
// The armed-mode table comes first, as it does in missionHoverCursor and for
// the same reason: an armed mode replaces the whole hover cascade
// (`AI-PANEL-053`'s eight-entry table, indexed by the mode).
func (v *Viewer) gestureCursorAt(x, y int) string {
	// A CLICK THAT IS NOT ON THE MAP SURFACE HAS NO ARM AT ALL, and that
	// includes no selection: in what is being reconstructed the map view's own
	// window handler is the only route to this dispatch, so a click outside it
	// never reaches the routine. Here the four HUD boxes swallow their own
	// presses earlier in command, and this is what answers for the letterbox
	// and for the right strip's own margins. groundCellAt already refuses a
	// cell off the surface (overlay.go); this is the same refusal
	// applied to the SELECTION half, which topAt does not gate.
	if !v.mapSurfaceCaptures(x, y) {
		return ""
	}
	if name, ok := v.armedMissionCursorAt(x, y); ok {
		return name
	}
	mask, hit, hasHit := v.hoverMask(x, y)
	present := presentSelected(v.sel, v.entities)
	return hoverCursorName(present, v.selectionSummary(), mask, hit, hasHit,
		v.ctrlLatch, v.altLatch, v.missionScreen.Pointer)
}

func (v *Viewer) armedMissionCursorAt(x, y int) (string, bool) {
	mode := v.missionMode()
	if mode == modeCast {
		return v.castCursorAt(x, y)
	}
	return missionModeCursor(mode)
}

// putBackCursor is the slot shown for a held item that a release would return
// to the hero under it.
const putBackCursor = "backpack"

// putBackAt is replacement (5) of AI-CURSOR-230: an item is held, exactly one
// player character of the local player is selected, the pointer's map cell is
// within 2 of its own and a ground unit is under the pointer.
func (v *Viewer) putBackAt(x, y int) bool {
	if !v.dragActive || v.popupOpen() || !v.hasCursor || !v.gameAreaAt(x, y) {
		return false
	}
	present := presentSelected(v.sel, v.entities)
	if len(present) != 1 || !present[0].PlayerCharacter || present[0].Owner != v.localOwner {
		return false
	}
	col, row, inside := v.groundCellAt(float64(x), float64(y))
	if !inside || max(col-present[0].Cell.X, present[0].Cell.X-col) > 2 || max(row-present[0].Cell.Y, present[0].Cell.Y-row) > 2 {
		return false
	}
	mask, _, _ := v.hoverMask(x, y)
	return mask&hoverMaskUnit != 0
}

// putBackShown reports the held item's picture replaced by putBackCursor.
func (v *Viewer) putBackShown() bool {
	return v.dragActive && v.cursorMgr != nil && v.cursorMgr.CurrentName() == putBackCursor
}

// mapCursorName is the mission map's own cursor for this tick, outside attack
// mode and a held item: the minimap's cursor first (DIV-260, DIV-320), then
// `default` over the open pack or book (AI-CURSOR-230, R2-ENGINE-7616), then
// the edge arrows (AI-CURSOR-190, AI-CURSOR-207), then the hover cursor, else `default`. It
// reads this tick's pointer position, the one mapCursorPresent draws at. A
// popup answers `default`: the map takes no input under it.
func (v *Viewer) mapCursorName() string {
	if v.popupOpen() {
		return "default"
	}
	if name, ok := v.minimapModeCursor(); ok {
		return name
	}
	if bar, _, ok := v.packBarShown(); v.hasCursor &&
		(ok && image.Pt(v.cursorX, v.cursorY).In(bar) || v.spellbookCaptures(v.cursorX, v.cursorY)) {
		return "default"
	}
	if name, ok := missionEdgeArrow(v.edgeScrollBands(v.primaryDown)); ok {
		return name
	}
	if name, ok := v.missionHoverCursor(); ok {
		return name
	}
	return "default"
}

// mapCursorPresent is B5's other half of the picture: what to draw for the
// mission map's own cursor, and where its hotspot lands, outside attack mode
// (attackPointerPresent owns that picture) and outside a held item
// (dragItemPresent owns that one). It is the shared manager's current
// picture — the name mapCursorName picked on the last tick step ran, through
// advanceCursorManager — at the cursor position, 1:1 in mission-frame pixels:
// App.Draw scales the frame as a whole afterwards, exactly as it does for
// every other screen (DIV-249), and the hotspot is subtracted before that
// scale, in the same frame space attackPointerPresent uses.
//
// THE FOURTH EXCLUSION IS BY PROVENANCE, NOT BY NAME. A guard here used to
// refuse to draw whenever CurrentName() == "attack", on the theory that only
// the attackShown branch of advanceCursorManager could have put the manager
// in that state. The theory was false: hoverHostilityCursor (B3) legitimately
// names "attack" on an unmodified hostile hover, and that name reaches the
// manager through this same function's default branch. The guard then
// refused to draw a legitimate hostile-hover selection, leaving the system
// arrow over the enemy unit (adversarial pass 2, F1).
//
// cursorAttackFromMode is what the guard reads instead, and it is exactly the
// state this exclusion exists for: the ONE tick advanceCursorManager runs
// behind the mode (its own header) leaves the manager holding the PREVIOUS
// tick's attackShown() write on the tick the mode comes down, and nothing
// must be drawn on that one tick either (TestTheSystemPointerIsHiddenExactly
// -WhenThisBuildDrawsOne). hoverHostilityCursor's own "attack" never sets the
// flag, so it is never excluded here.
func (v *Viewer) mapCursorPresent() (*image.RGBA, image.Point, bool) {
	if v.attackShown() || v.dragActive && !v.putBackShown() || !v.hasCursor || v.cursorMgr == nil {
		return nil, image.Point{}, false
	}
	if v.cursorAttackFromMode {
		return nil, image.Point{}, false
	}
	pic, hot, ok := v.cursorMgr.Current()
	if !ok {
		return nil, image.Point{}, false
	}
	return pic, image.Pt(v.cursorX-hot.X, v.cursorY-hot.Y), true
}
