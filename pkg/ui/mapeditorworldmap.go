package ui

import (
	"fmt"
	"image"
)

// InspectionWorldMap is a W page's world map as the game composes it and
// the marks over it. A press on a mark sends the field "choose N", a drop
// "move N X,Y".
type InspectionWorldMap struct {
	Picture *image.RGBA
	Marks   []WorldMapMark
}

// WorldMapMark is a mark: its mission (0 for a town) and At, its point when
// Placed. A Fixed mark takes no drag.
type WorldMapMark struct {
	Number        int
	Label, Tip    string
	At            image.Point
	Placed, Fixed bool
	Chosen        bool
	// Name is the chosen mission's title, shown after its number in its mark.
	Name string
}

// worldMapAside is the room between the map and the column of the marks
// without a point.
const worldMapAside = 12

// modWorldMapField is the shown page's field with a world map; false for
// none.
func (e *MapEditor) modWorldMapField() (InspectionField, bool) {
	for _, f := range e.obj.fields {
		if f.WorldMap != nil {
			return f, true
		}
	}
	return InspectionField{}, false
}

// modWorldMap is m as a canvas and its drop rule: each mark a box centred on
// its point, or stacked right of the map, carried onto the map's ground.
func (e *MapEditor) modWorldMap(m *InspectionWorldMap) (*popupCanvas, []popupDrop) {
	size := image.Pt(640, 480)
	if m.Picture != nil {
		size = m.Picture.Bounds().Size()
	}
	body := e.bodyFont()
	line := fontHeight(body, 15)
	c := &popupCanvas{Picture: m.Picture}
	aside, y, widest := size.X+worldMapAside, 0, 0
	// The chosen mark keeps its point; every other mark that would lie on a
	// mark already placed steps down until it lies on none, so each can be
	// read and pressed.
	var taken []image.Rectangle
	order := make([]int, 0, len(m.Marks))
	for i, k := range m.Marks {
		if k.Chosen {
			order = append(order, i)
		}
	}
	for i, k := range m.Marks {
		if !k.Chosen {
			order = append(order, i)
		}
	}
	c.Boxes = make([]canvasBox, len(m.Marks))
	for _, i := range order {
		k := m.Marks[i]
		label := k.Label
		if k.Chosen && k.Name != "" {
			label += " " + k.Name
		}
		label = e.editorHostText(label)
		w := 3 * line
		if body != nil {
			w = body.Advance(label)
		}
		w, h := w+2*canvasBoxPad, line+2*canvasBoxPad
		b := canvasBox{Lines: []string{label}, Tip: e.editorHostText(k.Tip), Fixed: k.Fixed, Inert: k.Number == 0}
		if b.Inert {
			b.Fill, b.Edge = editorPanel, editorGold
		}
		if k.Chosen {
			b.Band = editorWarning
		}
		if k.Placed {
			// A long mark keeps inside the map's edge; its point stays under it.
			left, top := max(0, min(k.At.X-w/2, size.X-w)), max(0, min(k.At.Y-h/2, size.Y-h))
			b.Area = image.Rect(left, top, left+w, top+h)
			if !k.Chosen {
				b.Area = worldMapClear(b.Area, taken, size.Y)
			}
			taken = append(taken, b.Area)
		} else {
			b.Area = image.Rect(aside, y, aside+w, y+h)
			y, widest = y+h+2, max(widest, w)
		}
		c.Boxes[i] = b
	}
	c.Sheet = image.Pt(aside+widest, max(size.Y, y))
	c.Height = c.Sheet.Y
	return c, []popupDrop{{From: popupCanvasBox, To: popupCanvasGround, Word: "move"}}
}

// worldMapClear is r moved down, a mark's height and a pixel at a time, until
// it lies on none of taken; it stays where it is when no place below, to the
// map's bottom edge, is free.
func worldMapClear(r image.Rectangle, taken []image.Rectangle, bottom int) image.Rectangle {
	lies := func(at image.Rectangle) bool {
		for _, t := range taken {
			if !at.Intersect(t).Empty() {
				return true
			}
		}
		return false
	}
	step := image.Pt(0, r.Dy()+1)
	for at := r; at.Max.Y <= bottom; at = at.Add(step) {
		if !lies(at) {
			return at
		}
	}
	return r
}

// worldMapDrop sends field f the move of carry c's mark to the map point
// under the pointer.
func (e *MapEditor) worldMapDrop(s popupSpec, f InspectionField, c popupCarry) {
	if c.index < 0 || c.index >= len(f.WorldMap.Marks) {
		return
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	at := c.at.Sub(l.Canvas.Min.Sub(l.CanvasAt))
	_ = e.modAction(f.Key, fmt.Sprintf("move %d %d,%d", f.WorldMap.Marks[c.index].Number, at.X, at.Y))
}
