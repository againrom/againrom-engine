package ui

import (
	"image"
	"image/color"
)

// MissionScreen is one game's mission screen layout data, read by the one
// mission screen builder; the zero value is the plain first-game layout.
type MissionScreen struct {
	// ColumnW is the column body's width. Both games use MissionPanelW;
	// the art's 16-pixel seam overlaps the map. Column art and bottom rows
	// keep their own placement.
	ColumnW int
	// NoticeOnScreen centres a mission notice on the whole frame, the 640x480
	// place plus (192,144) at 1024x768 (R2-ENGINE-588), not on the map view.
	NoticeOnScreen bool
	// StructureSightByColumn picks a structure by its last explored footprint
	// column (structurePickGate); off, its anchor cell decides.
	StructureSightByColumn bool
	// MinimapLocal is the local player's mark colour on both minimaps; zero
	// keeps minimapLocalColor on the symbolic one and the owner's shade on the
	// installed one.
	MinimapLocal color.RGBA
	// Outcome is the game's victory and failure page geometry.
	Outcome OutcomeReport
	// MovieOnScreen centres a movie on the live frame at its 640x480 place
	// plus the centring offset, with black around it.
	MovieOnScreen bool
	// ShroudEdge is how a shroud quad is shaded (shroudUniforms).
	ShroudEdge ShroudEdge
	// MultiUnitItemCast lets an inventory-selected scroll cast for its own
	// unit even while several units are selected (R2-ENGINE-4315).
	MultiUnitItemCast bool
	// AmbientDelay is the wait after a bird or crow before the next scan.
	AmbientDelay AmbientDelay
	// InstalledGold is the first game's Drop Gold (MENU-321): its installed
	// labels and hints, and a dialog that keeps the caret, the selection and
	// the focus of its last use.
	InstalledGold bool
	// HeldItemToFront is the first game's rule that a pack drag ended by a
	// change of subject puts the held item in the pack's front cell.
	HeldItemToFront bool
	// EnterClosesDocuments makes Enter the documents panel's OK (MENU-434).
	EnterClosesDocuments bool
	// OwnerRampNumerals draws a damage figure in font 2 and the struck
	// unit's owner colour, starting off by the unit class's TileSize
	// (ANIM-329). Off keeps the authored colours and a scale of one.
	OwnerRampNumerals bool
	// TipOutlivesMission keeps an open mission tip box through a change of
	// map, until the main menu or the town (SESS-309), and the rest of
	// missionCarry into the next mission.
	TipOutlivesMission bool
	// EffectBoundaryAlways draws spell and shot pictures with their
	// boundary sheet kept with Smoothing off (R2-ENGINE-5554); off, they
	// need the option (REG-PROJ-087).
	EffectBoundaryAlways bool
}

// AmbientDelay is the wait after a bird or crow: Base ms plus a raw draw of
// 0..32767 over Div. The zero value is the first game's 10000 and 2.
type AmbientDelay struct {
	Base, Div int
}

// ShroudEdge is the shading of one shroud quad.
type ShroudEdge uint8

const (
	// ShroudEdgeRamp shades each pixel by its level's span ramp through the
	// shroud table (TERR-FOG-084).
	ShroudEdgeRamp ShroudEdge = iota
	// ShroudEdgeGradient darkens each channel by the quad's corner levels
	// over 16, interpolated across its two triangles; no claim of the second
	// game states its shroud pass.
	ShroudEdgeGradient
)

// UseOwnerMinimapMark gives the local player's minimap marks the shade of its
// map colour in place of the game's own local colour (R2-ENGINE-5673).
func (v *Viewer) UseOwnerMinimapMark() { v.missionScreen.MinimapLocal = color.RGBA{} }

// SetMissionScreen adopts the game's mission screen layout data.
func (v *Viewer) SetMissionScreen(s MissionScreen) {
	v.hover.valid = false
	v.missionScreen = s
	v.noticeLayouts[NoticeSuccess] = s.Outcome.Success.onto(v.noticeLayouts[NoticeSuccess], AuthoredSuccessLayout())
	v.noticeLayouts[NoticeFailure] = s.Outcome.Failure.onto(v.noticeLayouts[NoticeFailure], AuthoredFailureLayout())
	v.noticeSerial++
	v.noticePic = nil
	v.syncMapViewport()
}

// columnW is the right column's width the map view stops at.
func (v *Viewer) columnW() int {
	if v.missionScreen.ColumnW > 0 {
		return v.missionScreen.ColumnW
	}
	return MissionPanelW
}

// viewportSize is the map view at the live frame: the frame minus the
// game's right column. A frame narrower than the column has no viewport and
// yields a zero width rather than a negative one.
func (v *Viewer) viewportSize() image.Point {
	return image.Pt(max(0, v.frameW-v.columnW()), v.frameH)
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
		v.sel = selection{id}
		return true
	}
	return false
}

// HoldMinimapContent keeps a newly opened mission's minimap to its
// background and view outline until the open notice closes, or until
// ReleaseMinimapContent finds none open. Both originals show the opening
// dialogue over a minimap with nothing explored on it and fill it after the
// dialogue closes, in their first-mission captures (DIV-2998).
func (v *Viewer) HoldMinimapContent() { v.minimapHeld = true }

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
