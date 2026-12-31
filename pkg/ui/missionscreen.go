package ui

import (
	"image"
	"slices"
)

// MissionScreen is one game's mission screen layout data, read by the one
// mission screen builder; the zero value is the plain first-game layout.
type MissionScreen struct {
	DirectionalRelief, ShiftStructures bool
	ClearMessagesOnEntry               bool
	// CastKeyNeedsClosedBook blocks C and the Cast cell while the book is open
	// (R2-ENGINE-1179, R2-ENGINE-1191).
	CastKeyNeedsClosedBook bool
	// CastArmsUnpicked: Cast is raised with no spell chosen (R2-ENGINE-5941).
	CastArmsUnpicked bool
	// WaterNeedsLighting stops water animation with lighting off (R2-ENGINE-6416).
	WaterNeedsLighting bool
	// NoticeOnScreen centres a mission notice on the whole frame, the 640x480
	// place plus (192,144) at 1024x768 (R2-ENGINE-588), not on the map view.
	NoticeOnScreen bool
	// MinimapLocalRow0 gives the local player's minimap marks row 0 of the
	// owner palettes, the colour number he holds in a session begun by a new
	// game (R2-ENGINE-5673); off, the row of his map colour.
	MinimapLocalRow0 bool
	// Outcome is the game's victory and failure page geometry.
	Outcome OutcomeReport
	// MovieOnScreen centres a movie on the live frame at its 640x480 place
	// plus the centring offset, with black around it.
	MovieOnScreen bool
	// MultiUnitItemCast lets an inventory-selected scroll cast for its own
	// unit even while several units are selected. The second game sends one
	// record a unit (R2-ENGINE-4315); the first sends one for the whole list
	// (MAGIC-886) and shows no pack to choose from (MENU-478).
	MultiUnitItemCast bool
	// AmbientDelay is the wait after a bird or crow before the next scan.
	AmbientDelay AmbientDelay
	// AnimalGroups gives trees, bushes and dead trees calls of their own, by
	// day and by night (R2-ENGINE-6670); off, a map has birds and crows.
	AnimalGroups bool
	// ClampedGold holds the amount of Drop Gold in 0 to the purse
	// (R2-ENGINE-5550); off, it follows the first game's scan (MENU-391).
	ClampedGold bool
	// GoldButtons, when set, are the Drop Gold window's Ok and Cancel
	// rectangles local to its box (R2-ENGINE-7903); zero keeps the first
	// game's 120x32 buttons.
	GoldButtons [2]image.Rectangle
	// UnitInManyGroups lets Ctrl+Shift+digit add a group to a unit
	// (R2-ENGINE-6021); off, a unit holds one group (SAV-1487).
	UnitInManyGroups bool
	// GrazingBox: a box without width or height counts one pixel more on each
	// side, and a box takes a unit once it covers more than ten of its pixels
	// (R2-ENGINE-7420); off, it covers more than half (AI-SELECT-122).
	GrazingBox bool
	// Pointer is what Ctrl and Alt do to the pointer over the map.
	Pointer PointerKeys
	// SharedSightSheet keeps invisible units' soft edges (R2-ENGINE-7617, HERO-FIGURE-062).
	SharedSightSheet bool
	// SelectAllFliers lets the E key take the flying units too (R2-ENGINE-7517);
	// off, it takes the walkers alone (AI-SELECT-122).
	SelectAllFliers bool
}

// PointerKeys are the rules of the mission pointer the games do not
// share. The zero value is the first game's (AI-CURSOR-226): Ctrl leaves the
// attack pointer over a hostile unit, and on the ground Ctrl stands before Alt.
// The second game's Ctrl swarms there and its Alt always wins (R2-ENGINE-5823).
type PointerKeys struct {
	CtrlSwarmsFoe, AltFirst bool
	// BookCastTakesSack: an armed book spell shows pickup over a sack in reach
	// where it shows move elsewhere (R2-ENGINE-5908).
	BookCastTakesSack bool
	// BookCastUsesTown lets the hero enter a building with a spell armed (R2-ENGINE-606).
	BookCastUsesTown bool
	// BookCastSelects: a hostile-only book spell leaves the ordinary pointer
	// over another unit (R2-ENGINE-5941); off, it shows move (AI-1411).
	BookCastSelects bool
}

// AmbientDelay is the wait after a bird or crow: Base ms plus a raw draw of
// 0..32767 over Div. The zero value is the first game's 10000 and 2.
type AmbientDelay struct {
	Base, Div int
}

// UseOwnerMinimapMark gives the local player's minimap marks the row of his map
// colour, the number he holds after a LOAD (R2-ENGINE-5673).
func (v *Viewer) UseOwnerMinimapMark() { v.missionScreen.MinimapLocalRow0 = false }

// SetRefusedText sets the characters a sum of gold does not take.
func (v *Viewer) SetRefusedText(s string) { v.refusedText = s }

// SetShadowTheta holds the shadows at one sun angle whatever the hour; their
// depth and the light of the ground still follow the day.
func (v *Viewer) SetShadowTheta(theta float64) { v.shadowTheta = &theta }

func (v *Viewer) SetBookCastUsesTown(on bool) {
	v.missionScreen.Pointer.BookCastUsesTown = on
}

func (v *Viewer) SetDirectionalRelief(on bool) {
	if v.sun.DirectionalRelief != on {
		v.sun.DirectionalRelief = on
		v.rebuildRelief()
	}
}

// SetMissionScreen adopts the game's mission screen layout data.
func (v *Viewer) SetMissionScreen(s MissionScreen) {
	v.hover.valid = false
	v.missionScreen = s
	v.SetDirectionalRelief(s.DirectionalRelief)
	v.noticeLayouts[NoticeSuccess] = s.Outcome.Success.onto(v.noticeLayouts[NoticeSuccess], AuthoredSuccessLayout())
	v.noticeLayouts[NoticeFailure] = s.Outcome.Failure.onto(v.noticeLayouts[NoticeFailure], AuthoredFailureLayout())
	v.refreshOutcomeScroll()
	v.noticeSerial++
	v.noticeHUD.pic = nil
	v.syncMapViewport()
}

// viewportSize is the map view at the live frame: the frame minus the
// right column, MissionPanelW wide in both games; the art's 16-pixel seam
// overlaps the map. A frame narrower than the column has no viewport and
// yields a zero width rather than a negative one.
func (v *Viewer) viewportSize() image.Point {
	return image.Pt(max(0, v.frameW-MissionPanelW), v.frameH)
}

// SelectUnit makes the one selectable entity id, owned by the local
// participant, the whole selection, as a plain click on it would without its
// voice reply. It reports false and leaves the selection alone for any other
// id.
func (v *Viewer) SelectUnit(id uint32) bool {
	for _, e := range v.entities {
		if e.ID != id || !selectableEntity(e) || v.localOwner != 0 && e.Owner != v.localOwner {
			continue
		}
		v.SelectAlone(id)
		return true
	}
	return false
}

// SelectAlone makes id the whole selection, a unit still inside a building too:
// he is marked as soon as he stands on the map.
func (v *Viewer) SelectAlone(id uint32) { v.sel, v.loadedStructures = selection{id}, nil }

// SelectShown selects the unit a map Shop's page shows: alone, or, with an
// order armed, beside the units selected before, and the order is cancelled
// (R2-ENGINE-6442, TOWN-827).
func (v *Viewer) SelectShown(id uint32) {
	v.cancelMapCommand()
	if !slices.Contains(v.sel, id) {
		v.sel = append(slices.Clone(v.sel), id)
	}
}

// KeepSelected leaves a selection that holds id as it stands and else makes id
// the whole of it: he took the place of a unit that fell under the page.
func (v *Viewer) KeepSelected(id uint32) {
	if !slices.Contains(v.sel, id) {
		v.SelectAlone(id)
	}
}

// HoldMinimapContent keeps a newly opened mission's minimap to its
// background and view outline until the open notice closes, or until
// ReleaseMinimapContent finds none open. Both originals show the opening
// dialogue over a minimap with nothing explored on it and fill it after the
// dialogue closes, in their first-mission captures.
func (v *Viewer) HoldMinimapContent() { v.minimapHeld = true }

// DimMinimapContent paints a loaded mission's minimap as its first picture:
// the explored cells at half strength, the cells in sight among them, and no
// object (MENU-508). MapStepped ends it; the picture stands until its next
// repaint.
func (v *Viewer) DimMinimapContent() { v.minimapDim = true }

// MapStepped tells the minimap that the map has run a step, which brings the
// cells in sight.
func (v *Viewer) MapStepped() {
	if v != nil {
		v.minimapDim = false
	}
}

// ReleaseMinimapContent ends a hold when no notice is open.
func (v *Viewer) ReleaseMinimapContent() {
	if !v.noticeOpen {
		v.minimapHeld = false
	}
}

// noticeArea is where a mission notice is centred: the frame for a game whose
// notices stand on the screen, the map view otherwise.
func (v *Viewer) noticeArea() image.Point {
	if v.missionScreen.NoticeOnScreen && !v.editorView {
		return image.Pt(v.frameW, v.frameH)
	}
	return v.noticeViewportSize()
}
