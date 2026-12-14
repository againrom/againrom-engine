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
	// Playing is a path preview running in Picture: the window advances it
	// one step each frame (WorldMapStepKey) until the host ends it.
	Playing bool
}

// WorldMapStepKey is the W field whose set advances a running path preview by
// one frame; WorldMapPlayKey starts the preview or, while it runs, stops it.
const (
	WorldMapStepKey = "step"
	WorldMapPlayKey = "play"
)

// worldMapPlaying reports that the shown World map page runs a path preview.
func (e *MapEditor) worldMapPlaying() bool {
	f, ok := e.modWorldMapField()
	return ok && f.WorldMap.Playing
}

// worldMapStep advances a running path preview by one frame and shows the
// page again with its focus kept.
func (e *MapEditor) worldMapStep() {
	if !e.worldMapPlaying() {
		return
	}
	if _, err := e.commandSetMapField(mapField{Scope: ModWorldMapScope, Key: WorldMapStepKey}); err == nil {
		e.refreshModFields()
	}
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

// modWorldMap is m as a canvas and its drop rule: each placed mark a dot and
// a label on a dark plate beside it, inside the map, carried onto the map's
// ground. A mark without a point has a box that holds nothing.
func (e *MapEditor) modWorldMap(m *InspectionWorldMap) (*popupCanvas, []popupDrop) {
	size := image.Pt(640, 480)
	if m.Picture != nil {
		size = m.Picture.Bounds().Size()
	}
	body := e.bodyFont()
	line := fontHeight(body, 15)
	c := &popupCanvas{Picture: m.Picture, At: e.graphAt, Beside: true}
	// Every placed point holds a dot no label covers. The chosen mark's label
	// is set first; each other label stands on the first side of its dot
	// (right, left, above, below) that lies on no dot or label, else steps down
	// from its right side until it does, so each can be read and pressed.
	var taken []image.Rectangle
	for _, k := range m.Marks {
		if k.Placed {
			taken = append(taken, worldMapDot(k.At).Inset(-1))
		}
	}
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
		w, h := min(w+2*canvasBoxPad, size.X), line+2*canvasBoxPad
		b := canvasBox{Lines: []string{label}, Tip: e.editorHostText(k.Tip), Fixed: k.Fixed, Inert: k.Number == 0}
		if b.Inert {
			b.Fill, b.Edge = editorPanel, editorGold
		}
		if k.Chosen {
			b.Band = editorWarning
		}
		if k.Placed {
			b.Area = worldMapLabel(k.At, image.Pt(w, h), size, taken)
			taken = append(taken, b.Area)
			c.Areas = append(c.Areas, canvasArea{Area: b.Area, Fill: editorPanel, Edge: editorPanel})
		} else {
			b.Inert, b.Empty = true, true
		}
		c.Boxes[i] = b
	}
	// The dots follow the labels, so no label hides one; they take no press.
	for _, k := range m.Marks {
		if !k.Placed {
			continue
		}
		fill := editorGold
		if k.Chosen {
			fill = editorWarning
		}
		c.Boxes = append(c.Boxes, canvasBox{Area: worldMapDot(k.At), Inert: true, Fill: fill, Edge: editorPanel})
	}
	c.Sheet = size
	c.Height = c.Sheet.Y
	return c, []popupDrop{{From: popupCanvasBox, To: popupCanvasGround, Word: "move"}}
}

// worldMapDotSize is the side of the dot that shows a mark's point.
const worldMapDotSize = 7

// worldMapDot is the dot on point at.
func worldMapDot(at image.Point) image.Rectangle {
	return image.Rect(at.X-worldMapDotSize/2, at.Y-worldMapDotSize/2, at.X+worldMapDotSize/2+1, at.Y+worldMapDotSize/2+1)
}

// worldMapLabel is the place of a label of size beside point at in a map of
// size bounds: the first of its right, left, above and below that keeps
// inside the map and lies on none of taken; else its lower side moved down
// (worldMapClear).
func worldMapLabel(at, size, bounds image.Point, taken []image.Rectangle) image.Rectangle {
	gap := worldMapDotSize/2 + 3
	near := func(r image.Rectangle) image.Rectangle {
		left, top := max(0, min(r.Min.X, bounds.X-size.X)), max(0, min(r.Min.Y, bounds.Y-size.Y))
		return image.Rect(left, top, left+size.X, top+size.Y)
	}
	sides := []image.Rectangle{
		image.Rectangle{Min: image.Pt(at.X+gap, at.Y-size.Y/2)},
		image.Rectangle{Min: image.Pt(at.X-gap-size.X, at.Y-size.Y/2)},
		image.Rectangle{Min: image.Pt(at.X-size.X/2, at.Y-gap-size.Y)},
		image.Rectangle{Min: image.Pt(at.X-size.X/2, at.Y+gap)},
	}
	free := func(r image.Rectangle) bool {
		for _, t := range taken {
			if !r.Intersect(t).Empty() {
				return false
			}
		}
		return true
	}
	for _, s := range sides {
		// A side the edge pushes back over the dot is no side.
		if r := near(image.Rectangle{Min: s.Min, Max: s.Min.Add(size)}); free(r) {
			return r
		}
	}
	return worldMapClear(near(image.Rectangle{Min: sides[3].Min, Max: sides[3].Min.Add(size)}), taken, bounds.Y)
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

// worldMapClick is a press on the map's ground at p in layout l: on another
// mission's dot it chooses that mission; elsewhere on the picture it sends
// field f the move of the chosen mission's point there. A chosen mission the
// install's map places, or none, takes no point.
func (e *MapEditor) worldMapClick(l popupLayout, f InspectionField, p image.Point) {
	picture := image.Rect(0, 0, 640, 480)
	if f.WorldMap.Picture != nil {
		picture = f.WorldMap.Picture.Bounds()
	}
	at := p.Sub(l.Canvas.Min.Sub(l.CanvasAt))
	cell := image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))}
	if l.Canvas.Intersect(image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))}).Empty() || picture.Intersect(cell).Empty() {
		return
	}
	chosen := WorldMapMark{}
	for _, k := range f.WorldMap.Marks {
		switch {
		case k.Number == 0:
		case k.Chosen:
			chosen = k
		case k.Placed && !worldMapDot(k.At).Inset(-2).Intersect(cell).Empty():
			_ = e.modAction(f.Key, fmt.Sprintf("choose %d", k.Number))
			return
		}
	}
	if chosen.Number > 0 && !chosen.Fixed {
		_ = e.modAction(f.Key, fmt.Sprintf("move %d %d,%d", chosen.Number, at.X, at.Y))
	}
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
