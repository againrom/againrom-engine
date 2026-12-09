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
	for _, k := range m.Marks {
		label := e.editorHostText(k.Label)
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
			b.Band = editorGold
		}
		if k.Placed {
			b.Area = image.Rect(k.At.X-w/2, k.At.Y-h/2, k.At.X-w/2+w, k.At.Y-h/2+h)
		} else {
			b.Area = image.Rect(aside, y, aside+w, y+h)
			y, widest = y+h+2, max(widest, w)
		}
		c.Boxes = append(c.Boxes, b)
	}
	c.Sheet = image.Pt(aside+widest, max(size.Y, y))
	c.Height = c.Sheet.Y
	return c, []popupDrop{{From: popupCanvasBox, To: popupCanvasGround, Word: "move"}}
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
