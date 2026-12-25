package ui

import (
	"fmt"
	"image"
	"math"
)

// popupSide is the place beside the map's subject a window was given when it
// opened: the edges of the map area it holds to, or the column it stands at.
type popupSide struct {
	right, bottom bool
	x             int // the left edge of a window that holds to neither side
}

// corner is where a window of size held to side s stands in room.
func (s popupSide) corner(size image.Point, room image.Rectangle) image.Point {
	at := image.Pt(s.x, room.Min.Y)
	if s.right {
		at.X = room.Max.X - size.X
	}
	if s.bottom {
		at.Y = room.Max.Y - size.Y
	}
	return image.Pt(max(room.Min.X, min(at.X, room.Max.X-size.X)), max(room.Min.Y, at.Y))
}

// popupOnMap reports that popup id's window works on the map shown under it:
// a palette or a record's window. The pages of the mod, the lists of maps and
// the start page are about no place of the map.
func (e *MapEditor) popupOnMap(id editorPopupID) bool {
	if e.doc == nil || e.catalog || e.windowRules().scope != nil {
		return false
	}
	return id == popList || id == popObject
}

// popupAbout names what popup id's window shows and gives the part of the
// screen its subject takes, one cell wider on every side; a window about no
// place of the map has an empty one.
func (e *MapEditor) popupAbout(id editorPopupID) (string, image.Rectangle) {
	if id == popList {
		return e.listKind(), image.Rectangle{}
	}
	if e.selected < 0 || e.selected >= len(e.doc.Records) {
		return fmt.Sprint(e.messagePage), image.Rectangle{}
	}
	r := e.doc.Records[e.selected]
	about := fmt.Sprint(e.messagePage, r.Kind, r.Index)
	if !r.Spatial || e.messagePage != 0 {
		return about, image.Rectangle{}
	}
	return about, e.cellsOnScreen(image.Rectangle{Min: r.Cell, Max: r.Cell.Add(r.Size)})
}

// cellsOnScreen is the screen rectangle around cells and one cell about them.
func (e *MapEditor) cellsOnScreen(cells image.Rectangle) image.Rectangle {
	if cells.Empty() {
		cells.Max = cells.Min.Add(image.Pt(1, 1))
	}
	v := e.doc.Viewer
	var out image.Rectangle
	for _, c := range []image.Point{{cells.Min.X - 1, cells.Min.Y - 1}, {cells.Max.X, cells.Min.Y - 1}, {cells.Min.X - 1, cells.Max.Y}, cells.Max} {
		for _, q := range v.cellSpace().vertices(v.cam, c.X, c.Y) {
			p := image.Pt(int(q.DstX), int(q.DstY))
			out = out.Union(image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))})
		}
	}
	return out
}

// otherWindow is the rectangle of the list window beside the object window,
// and the other way round, empty when that one does not stand over the map.
func (e *MapEditor) otherWindow(id editorPopupID) image.Rectangle {
	if id == popObject {
		if e.listKind() == "" || e.listDocked() {
			return image.Rectangle{}
		}
		s, ok := e.listSpec()
		if !ok {
			return image.Rectangle{}
		}
		return layoutPopup(s, e.font, e.bodyFont()).Rect
	}
	if k := &e.windows.kept[popObject]; k.held && k.ok && e.places[popObject].shown {
		return layoutPopup(k.spec, e.font, e.bodyFont()).Rect
	}
	return image.Rectangle{}
}

// besideCorner is where popup id's window of spec s stands over the map while
// nobody dragged or sized it: at the side of the map area that leaves its
// subject and the other window free. A palette takes the left side first and
// a record's window the right one. The place is chosen when the window opens
// or turns to another subject that it would hide, so a scroll of the map does
// not move it. A window too wide to leave a side free has none.
func (e *MapEditor) besideCorner(id editorPopupID, s *popupSpec) (image.Point, bool) {
	p := &e.places[id]
	if !e.popupOnMap(id) || p.placed {
		return image.Point{}, false
	}
	room := e.mapArea()
	probe := *s
	probe.At = e.popupBounds().Min
	size := layoutPopup(probe, e.font, e.bodyFont()).Rect.Size()
	if 3*size.X > 2*room.Dx() {
		return image.Point{}, false
	}
	about, subject := e.popupAbout(id)
	if !p.open || p.about != about {
		sides := []popupSide{{x: room.Min.X}, {right: true}, {x: room.Min.X, bottom: true}, {right: true, bottom: true}}
		other := e.otherWindow(id)
		if id == popObject {
			sides = []popupSide{{right: true}, {x: room.Min.X}, {right: true, bottom: true}, {x: room.Min.X, bottom: true}}
			if !other.Empty() {
				sides = append(sides, popupSide{x: other.Max.X}, popupSide{x: other.Min.X - size.X})
			}
		}
		if p.open {
			sides = append([]popupSide{p.side}, sides...)
		}
		p.side, p.about = freeSide(sides, size, room, subject, other), about
	}
	return p.side.corner(size, room), true
}

// freeSide is the first of sides where a window of size hides least: of its
// subject before anything else, then of the other window.
func freeSide(sides []popupSide, size image.Point, room, subject, other image.Rectangle) popupSide {
	area := func(r image.Rectangle) int { return r.Dx() * r.Dy() }
	best, least := sides[0], math.MaxInt
	for _, s := range sides {
		at := s.corner(size, room)
		r := image.Rectangle{Min: at, Max: at.Add(size)}
		if hides := 1000*area(r.Intersect(subject)) + area(r.Intersect(other)); hides < least {
			best, least = s, hides
		}
	}
	return best
}

// popupShown puts popup id's window in front when it opens.
func (e *MapEditor) popupShown(id editorPopupID) {
	about := ""
	if id == popList {
		about = e.listKind()
	}
	if p := &e.places[id]; !p.shown || p.front != about {
		p.shown, p.front = true, about
		e.raisePopup(id)
	}
}
