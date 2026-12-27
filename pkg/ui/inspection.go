package ui

import (
	"fmt"
	"image"
	"math"

	"againrom/pkg/render/terrain"
)

// InspectionPanel reports the same subject the mission card composes.
func (v *Viewer) InspectionPanel() (PanelSubject, bool) { return v.panelSubject() }

// InspectionPoint finds a currently exposed pixel for a headless pointer drive.
// It never moves the camera, reveals fog, changes selection or injects a subject.
func (v *Viewer) InspectionPoint(ref InspectionSubject) (int, int, error) {
	var rects []screenRect
	best, point, found := math.Inf(1), image.Point{}, false
	for _, entry := range v.hoverRegistrations() {
		if entry.hit.subject == ref {
			rects = append(rects, entry.hit.rect)
		}
	}
	for _, r := range rects {
		for y := max(0, int(math.Floor(r.Y))); y <= min(v.frameH-1, int(math.Ceil(r.Y+r.H))); y++ {
			for x := max(0, int(math.Floor(r.X))); x <= min(v.frameW-1, int(math.Ceil(r.X+r.W))); x++ {
				if !v.mapSurfaceCaptures(x, y) || v.groundSurfaceCaptures(x, y) {
					continue
				}
				if got, ok := v.hoverAt(x, y); !ok || got != ref {
					continue
				}
				wx, wy, err := v.frameToWindow(image.Pt(x, y), "inspection point")
				if err != nil {
					continue
				}
				win := v.place.WindowSize()
				if v.inEdgeMargin(wx, wy, win) {
					continue
				}
				// Downscaling can map adjacent frame pixels to the same window
				// pixel. Validate the delivered coordinate, not the source one.
				fx, fy := v.windowToFrame(wx, wy)
				if _, blocked := TipPanelEventAt(v.MissionTip(), image.Pt(fx, fy), false); blocked {
					continue
				}
				if _, blocked := TipPanelEventAt(v.MissionTip(), image.Pt(fx, fy), true); blocked {
					continue
				}
				if got, ok := v.hoverAt(fx, fy); ok && got == ref {
					dx, dy := float64(fx)-r.X-r.W/2, float64(fy)-r.Y-r.H/2
					if distance := dx*dx + dy*dy; distance < best {
						best, point, found = distance, image.Pt(wx, wy), true
					}
				}
			}
		}
	}
	if found {
		return point.X, point.Y, nil
	}
	return 0, 0, fmt.Errorf("inspection %d:%d has no exposed pixel in the current view", ref.Kind, ref.ID)
}

// InspectionSubject tags object identity where unit and structure IDs overlap.
// Entity and structure numbers overlap, including structure zero.
type InspectionKind uint8

const (
	InspectionNone InspectionKind = iota
	InspectionUnit
	InspectionStructure
)

type InspectionSubject struct {
	Kind InspectionKind
	ID   uint32
}

// SetUnitInspectionPictureSource supplies read-only live equipment/portrait art.
// It does not replace InventorySubject or expose an equipment slot mask.
func (v *Viewer) SetUnitInspectionPictureSource(source func(uint32) *image.RGBA) {
	v.unitInspectionPicture = source
}

// Inspection returns the hovered subject, or the visible selected primary.
// Hover switching and selected fallback are owner-directed, not an
// inference from AI-CURSOR-231's capability-mask decode.
func (v *Viewer) Inspection() (InspectionSubject, bool) {
	if ref, ok := v.hoverInspection(); ok {
		return ref, true
	}
	present := v.visiblePanelSelection(presentSelected(v.sel, v.entities))
	if len(present) == 0 {
		return InspectionSubject{}, false
	}
	return InspectionSubject{Kind: InspectionUnit, ID: v.unitWalk.primary(present).ID}, true
}

func (v *Viewer) visiblePanelSelection(present []MapEntity) []MapEntity {
	// Do not copy or reorder the real selection. A hidden primary makes the
	// panel empty; it must not expose newly changed stats through the fallback.
	if len(present) > 0 {
		e := v.unitWalk.primary(present)
		if !v.fogGateEntity(e.Owner, e.Cell.X, e.Cell.Y) {
			return nil
		}
	}
	return present
}

func (v *Viewer) hoverInspection() (InspectionSubject, bool) {
	if v.primaryDown || v.secondaryDown || v.dragging || v.rightDragging || v.middleDragging || v.held {
		return InspectionSubject{}, false
	}
	return v.hoveredObject()
}

// hoveredObject is the object under the pointer on the open map. Only a held
// item hides it, not a held button (MENU-207); a popup stands the map view.
func (v *Viewer) hoveredObject() (InspectionSubject, bool) {
	if !v.hasCursor || v.popupOpen() || v.invGrab || v.dragCandKind != dragNone || v.dragActive ||
		!v.mapSurfaceCaptures(v.cursorX, v.cursorY) || v.groundSurfaceCaptures(v.cursorX, v.cursorY) {
		return InspectionSubject{}, false
	}
	if v.hasWinCursor {
		win := v.place.WindowSize()
		if !image.Pt(v.winCursorX, v.winCursorY).In(image.Rectangle{Max: win}) {
			return InspectionSubject{}, false
		}
	}
	return v.hoverAt(v.cursorX, v.cursorY)
}

func (v *Viewer) inspectionPanel(ref InspectionSubject) (PanelSubject, bool) {
	switch ref.Kind {
	case InspectionUnit:
		for _, e := range v.entities {
			if e.ID == ref.ID && v.fogGateEntity(e.Owner, e.Cell.X, e.Cell.Y) {
				s := v.panelSubjectFromPresent([]MapEntity{e})
				s.Selected = 0
				return s, true
			}
		}
	case InspectionStructure:
		c := v.structureInfo[ref.ID]
		if c == nil {
			break
		}
		if s, ok := v.structureState(ref); ok {
			if !c.NoHover && (s.MaxHealth != 0 || c.Inspectable || v.usableStructure(ref)) {
				hp, maximum := int(int16(s.Health)), int(s.MaxHealth)
				if maximum == 0 {
					hp, maximum = 1000, 1000
					if s.SignAtZeroHealth {
						hp = 0
					}
				}
				return PanelSubject{Kind: InspectionStructure, ID: s.ID, ClassID: c.ID, Name: structureCardName(v.words, c, s.Name),
					HP: hp, MaxHP: maximum, Cell: s.Cell,
					DetailLevel: 7, DetailSet: true, Words: v.words}, true
			}
		}
	}
	return PanelSubject{}, false
}

func (v *Viewer) inspectionFigure(ref InspectionSubject) *image.RGBA {
	if ref.Kind == InspectionStructure {
		if c := v.structureInfo[ref.ID]; c != nil {
			return c.Portrait
		}
	}
	if ref.Kind == InspectionUnit && v.unitInspectionPicture != nil {
		return v.unitInspectionPicture(ref.ID)
	}
	return nil
}

func (v *Viewer) refreshHoverLighting() {
	if v.hasCursor {
		v.hoverAt(v.cursorX, v.cursorY)
	}
}

// hoverSpriteFactor selects shading zero for the stored hovered unit.
// Dynamic lighting has no part in it (AI-770, R2-ENGINE-7568).
func (v *Viewer) hoverSpriteFactor(id uint32) (float32, bool) {
	if v.unshaded {
		return 1, false
	}
	if v.pinnedHover.set {
		ref, ok := v.pinnedHover.ref, v.pinnedHover.ok
		return 1, ok && ref.Kind == InspectionUnit && ref.ID == id
	}
	ref, ok := v.hoverInspection()
	return 1, ok && ref.Kind == InspectionUnit && ref.ID == id
}

// structureCardName is the structure's own name when it has one, else the
// installed building name for the class when the install states one, and the
// registry's own name text otherwise.
func structureCardName(words Words, c *terrain.StructureClass, own string) string {
	if own != "" {
		return own
	}
	return BuildingDisplayName(&words, int(c.ID), c.Name)
}

// BuildingDisplayName is the building text line of structure class id, and
// own when the install states none.
func BuildingDisplayName(words *Words, id int, own string) string {
	if words != nil && id > 0 && id < len(words.BuildingNames) && words.BuildingNames[id] != "" {
		return words.BuildingNames[id]
	}
	return own
}
