package ui

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"strconv"
	"time"

	"againrom/pkg/render/catmullrom"
)

// InspectionWorldMap is a W page's world map as the game composes it and
// the marks over it. A press on a mark sends the field "choose N", a drop
// "move N X,Y".
type InspectionWorldMap struct {
	Picture *image.RGBA
	Marks   []WorldMapMark
	// Playing is a path preview running in Picture: the window advances it
	// one step each frame (WorldMapStepKey) until the host ends it, and a
	// press on the picture sends the field "press X,Y", the game's own press,
	// and a pointer that moved sends "hover X,Y".
	Playing    bool
	Scrollable bool
}

// WorldMapStepKey is the W field whose set advances a running path preview by
// one frame; WorldMapPlayKey starts the preview or, while it runs, continues
// from its briefing scroll or stops it. WorldMapPlayStop, its value, stops the
// preview in any phase.
const (
	WorldMapStepKey  = "step"
	WorldMapPlayKey  = "play"
	WorldMapPlayStop = "stop"
)

// worldMapPlaying reports that the shown World map page runs a path preview.
func (e *MapEditor) worldMapPlaying() bool {
	f, ok := e.modWorldMapField()
	return ok && f.WorldMap.Playing
}

func (e *MapEditor) scrollWorldMapCard(delta int) bool {
	if delta == 0 || e.prompt.open() || e.dropdownOpen() || e.modConfirm != "" {
		return false
	}
	f, ok := e.modWorldMapField()
	if !ok || !f.WorldMap.Playing || !f.WorldMap.Scrollable {
		return false
	}
	_ = e.modAction(f.Key, "scroll "+strconv.Itoa(delta))
	return true
}

// worldMapPaint is one paint of the game's map; a path preview runs at its
// pace whatever the frame rate of the window.
const worldMapPaint = time.Second / 60

// worldMapStep advances a running path preview by the paints the time since
// its last step holds (at most 6 at once) and shows the page again with its
// focus kept.
func (e *MapEditor) worldMapStep() {
	if !e.worldMapPlaying() {
		e.worldMapStepAt = time.Time{}
		return
	}
	now := time.Now()
	n := 1
	if !e.worldMapStepAt.IsZero() {
		n = min(max(int(now.Sub(e.worldMapStepAt)/worldMapPaint), 0), 6)
	}
	if n == 0 {
		return
	}
	// Keep the remainder of the paint the steps did not use.
	if e.worldMapStepAt.IsZero() || n == 6 {
		e.worldMapStepAt = now
	} else {
		e.worldMapStepAt = e.worldMapStepAt.Add(time.Duration(n) * worldMapPaint)
	}
	if _, err := e.commandSetMapField(mapField{Scope: ModWorldMapScope, Key: WorldMapStepKey, Value: strconv.Itoa(n)}); err == nil {
		e.refreshModFields()
	}
}

// WorldMapMark is a mark: its mission, or its town where Number is 0, and At,
// its point when Placed. A Fixed mark takes no drag.
type WorldMapMark struct {
	Number        int
	Town          int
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

// worldMapScaled keeps the map picture drawn at one frame, so the page's
// every composition reuses it; a new frame drops it. A new source of the same
// size and frame (a path preview composes one each paint) redraws only the
// rectangle its pixels changed in, over the kept picture.
type worldMapScaled struct {
	src    *image.RGBA
	rect   image.Rectangle
	image  *image.RGBA
	last   *image.RGBA     // a copy of src's pixels as drawn
	built  int             // how many times the picture was scaled whole
	gen    uint64          // bumped each time the scaled picture's pixels change
	opaque bool            // every pixel of src has full alpha
	dirty  image.Rectangle // the picture's pixels changed by the last get
}

// get is src drawn at rect, scaled once per rect and then patched.
func (w *worldMapScaled) get(src *image.RGBA, rect image.Rectangle) *image.RGBA {
	w.dirty = image.Rectangle{}
	if w.image != nil && w.src == src && w.rect == rect {
		return w.image
	}
	size := rect.Size()
	if w.image != nil && w.rect == rect && w.last != nil && w.last.Rect == src.Rect {
		if w.dirty = w.patch(src); !w.dirty.Empty() {
			w.gen++
		}
		w.src = src
		return w.image
	}
	picture := image.NewRGBA(rect)
	w.image = picture
	if size == src.Bounds().Size() {
		draw.Draw(picture, rect, src, src.Bounds().Min, draw.Src)
	} else {
		catmullrom.Resample(picture, src, float64(size.X)/float64(src.Bounds().Dx()), float64(rect.Min.X), float64(rect.Min.Y))
	}
	w.src, w.rect, w.last = src, rect, cloneRGBA(src)
	w.built++
	w.gen++
	w.opaque = opaquePicture(src)
	w.dirty = rect
	return picture
}

// opaquePicture reports that every pixel of p has full alpha.
func opaquePicture(p *image.RGBA) bool {
	for i := 3; i < len(p.Pix); i += 4 {
		if p.Pix[i] != 255 {
			return false
		}
	}
	return true
}

// patch redraws the part of the picture src changed, with the kernel's reach
// around it, exactly as a whole redraw would, and answers the rectangle of
// the picture it redrew; empty when no pixel changed.
func (w *worldMapScaled) patch(src *image.RGBA) image.Rectangle {
	r := src.Rect
	var d image.Rectangle
	stride := r.Dx() * 4
	for y := 0; y < r.Dy(); y++ {
		row, old := src.Pix[y*src.Stride:y*src.Stride+stride], w.last.Pix[y*w.last.Stride:y*w.last.Stride+stride]
		if string(row) == string(old) {
			continue
		}
		lo, hi := 0, stride/4-1
		for string(row[lo*4:lo*4+4]) == string(old[lo*4:lo*4+4]) {
			lo++
		}
		for string(row[hi*4:hi*4+4]) == string(old[hi*4:hi*4+4]) {
			hi--
		}
		for i := 3; i < len(row); i += 4 {
			if row[i] != 255 {
				w.opaque = false
				break
			}
		}
		d = d.Union(image.Rect(r.Min.X+lo, r.Min.Y+y, r.Min.X+hi+1, r.Min.Y+y+1))
		copy(w.last.Pix[y*w.last.Stride:y*w.last.Stride+stride], row)
	}
	if d.Empty() {
		return image.Rectangle{}
	}
	s := float64(w.rect.Dx()) / float64(r.Dx())
	if w.rect.Size() == r.Size() {
		at := d.Add(w.rect.Min.Sub(r.Min))
		draw.Draw(w.image, at, src, d.Min, draw.Src)
		return at
	}
	// A source pixel reaches the destination pixels within two source pixels.
	reach := image.Rect(
		int(math.Floor(float64(w.rect.Min.X)+float64(d.Min.X-r.Min.X-2)*s)),
		int(math.Floor(float64(w.rect.Min.Y)+float64(d.Min.Y-r.Min.Y-2)*s)),
		int(math.Ceil(float64(w.rect.Min.X)+float64(d.Max.X-r.Min.X+2)*s)),
		int(math.Ceil(float64(w.rect.Min.Y)+float64(d.Max.Y-r.Min.Y+2)*s))).Intersect(w.rect)
	catmullrom.Resample(w.image.SubImage(reach).(*image.RGBA), src, s, float64(w.rect.Min.X), float64(w.rect.Min.Y))
	return reach
}

// cloneRGBA is a copy of p with its own pixels.
func cloneRGBA(p *image.RGBA) *image.RGBA {
	c := *p
	c.Pix = append([]uint8(nil), p.Pix...)
	return &c
}

// worldMapSize is the size of the map the game composes.
var worldMapSize = image.Pt(640, 480)

// worldMapFrame is where the map picture stands on the canvas's sheet: Rect,
// of the aspect of Orig, the map's own size. It is the one place that turns a
// map point into a sheet point (Sheet, for drawing a mark) and a sheet point
// into a map point (World, for a press or a drop), so a mark is drawn and
// hit at the same place at any size.
type worldMapFrame struct {
	Orig image.Point
	Rect image.Rectangle
}

// worldMapFit is the frame of a picture of size orig in a sheet of size room:
// the largest size of the picture's aspect the room holds, centred.
func worldMapFit(orig, room image.Point) worldMapFrame {
	scale := math.Min(float64(room.X)/float64(orig.X), float64(room.Y)/float64(orig.Y))
	if room.X <= 0 || room.Y <= 0 || scale <= 0 {
		return worldMapFrame{orig, image.Rectangle{Max: orig}}
	}
	size := image.Pt(max(1, int(math.Round(float64(orig.X)*scale))), max(1, int(math.Round(float64(orig.Y)*scale))))
	at := room.Sub(size).Div(2)
	return worldMapFrame{orig, image.Rectangle{Min: at, Max: at.Add(size)}}
}

// local is the point p of the map as a point of the picture as drawn.
func (w worldMapFrame) local(p image.Point) image.Point {
	return image.Pt(int(math.Round(float64(p.X)*float64(w.Rect.Dx())/float64(w.Orig.X))), int(math.Round(float64(p.Y)*float64(w.Rect.Dy())/float64(w.Orig.Y))))
}

// Sheet is the sheet point of the map point p.
func (w worldMapFrame) Sheet(p image.Point) image.Point { return w.Rect.Min.Add(w.local(p)) }

// World is the map point at sheet point p; a point off the picture reads
// off the map, which the game clamps.
func (w worldMapFrame) World(p image.Point) image.Point {
	at := p.Sub(w.Rect.Min)
	return image.Pt(int(math.Round(float64(at.X)*float64(w.Orig.X)/float64(w.Rect.Dx()))), int(math.Round(float64(at.Y)*float64(w.Orig.Y)/float64(w.Rect.Dy()))))
}

// worldMapFrameOf is the frame the canvas of spec s shows field f's map in:
// the picture's place on the sheet; a map without a picture stands at its own
// size in the sheet's corner.
func worldMapFrameOf(s popupSpec, f InspectionField) worldMapFrame {
	orig := worldMapSize
	if f.WorldMap.Picture != nil {
		orig = f.WorldMap.Picture.Bounds().Size()
	}
	if s.Canvas == nil || s.Canvas.Picture == nil {
		return worldMapFrame{orig, image.Rectangle{Max: orig}}
	}
	return worldMapFrame{orig, s.Canvas.Picture.Rect}
}

// modWorldMap is m as a canvas and its drop rule, the picture at the largest
// size of its aspect that fits room, centred: each placed mark a dot and a
// label on a dark plate beside it, inside the map, carried onto the map's
// ground. A mark without a point has a box that holds nothing. A canvas made
// without paint only measures the map: it keeps the picture unscaled.
func (e *MapEditor) modWorldMap(m *InspectionWorldMap, room image.Point, paint bool) (*popupCanvas, []popupDrop) {
	size := worldMapSize
	if m.Picture != nil {
		size = m.Picture.Bounds().Size()
	}
	frame := worldMapFit(size, room)
	if m.Picture == nil {
		frame = worldMapFrame{size, image.Rectangle{Max: size}}
	}
	size = frame.Rect.Size()
	picture := m.Picture
	if m.Picture != nil && paint {
		picture = e.worldMapScaled.get(m.Picture, frame.Rect)
	}
	body := e.bodyFont()
	line := fontHeight(body, 15)
	c := &popupCanvas{Picture: picture, At: e.graphAt, Scrolls: true, Beside: true, Aside: worldMapAside}
	if m.Picture != nil && paint {
		c.PictureKey = e.worldMapScaled.gen
		c.PictureDirty = e.worldMapScaled.dirty
		c.Opaque = e.worldMapScaled.opaque
	}
	// Every placed point holds a dot no label covers. The chosen mark's label
	// is set first; each other label stands on the first side of its dot
	// (right, left, above, below) that lies on no dot or label, else steps down
	// from its right side until it does, so each can be read and pressed.
	var taken []image.Rectangle
	for _, k := range m.Marks {
		if k.Placed {
			taken = append(taken, worldMapDot(frame.local(k.At)).Inset(-1))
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
		w := 3 * line
		if body != nil {
			w = body.Advance(label)
		}
		w, h := min(w+2*canvasBoxPad, size.X), line+2*canvasBoxPad
		b := canvasBox{Lines: []string{label}, Tip: k.Tip, Fixed: k.Fixed, Inert: k.Number == 0 && k.Fixed}
		if k.Number == 0 {
			b.Fill, b.Edge = editorPanel, editorGold
		}
		if k.Chosen {
			b.Band = editorWarning
		}
		if k.Placed {
			b.Area = worldMapLabel(frame.local(k.At), image.Pt(w, h), size, taken)
			taken = append(taken, b.Area)
			b.Area = b.Area.Add(frame.Rect.Min)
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
		c.Boxes = append(c.Boxes, canvasBox{Area: worldMapDot(frame.Sheet(k.At)), Inert: true, Fill: fill, Edge: editorPanel})
	}
	c.Sheet = size
	if m.Picture != nil {
		c.Sheet = room
	}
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

// worldMapPointUnder is the map point under window point p and the sheet cell
// p is on; ok reports p on the canvas of layout l and on the picture of frame.
// A press and a moved pointer take this one answer.
func worldMapPointUnder(frame worldMapFrame, l popupLayout, p image.Point) (world image.Point, cell image.Rectangle, ok bool) {
	at := p.Sub(l.Canvas.Min.Sub(l.CanvasAt))
	cell = image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))}
	ok = !l.Canvas.Intersect(image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))}).Empty() && !frame.Rect.Intersect(cell).Empty()
	return frame.World(at), cell, ok
}

// worldMapClick is a press on the map's ground at p in layout l of spec s: on
// another mission's dot it chooses that mission; elsewhere on the picture it
// sends field f the move of the chosen mission's point there. While a path
// preview runs the press is the preview's.
func (e *MapEditor) worldMapClick(s popupSpec, l popupLayout, f InspectionField, p image.Point) {
	frame := worldMapFrameOf(s, f)
	world, cell, ok := worldMapPointUnder(frame, l, p)
	if !ok {
		return
	}
	if f.WorldMap.Playing {
		_ = e.modAction(f.Key, fmt.Sprintf("press %d,%d", world.X, world.Y))
		return
	}
	chosen := WorldMapMark{}
	for _, k := range f.WorldMap.Marks {
		switch {
		case k.Number == 0:
		case k.Chosen:
			chosen = k
		case k.Placed && !worldMapDot(frame.Sheet(k.At)).Inset(-2).Intersect(cell).Empty():
			_ = e.modAction(f.Key, fmt.Sprintf("choose %d", k.Number))
			return
		}
	}
	if chosen.Number > 0 {
		_ = e.modAction(f.Key, fmt.Sprintf("move %d %d,%d", chosen.Number, world.X, world.Y))
	}
}

// worldMapPointer sends a running path preview the map point under a pointer
// that moved, one off the map for a pointer outside the picture.
func (e *MapEditor) worldMapPointer(p image.Point) {
	f, has := e.modWorldMapField()
	s, _, ok := e.objectSpec()
	if !has || !ok || !f.WorldMap.Playing || s.Canvas == nil {
		return
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	frame := worldMapFrameOf(s, f)
	world, _, on := worldMapPointUnder(frame, l, p)
	if !on {
		world = image.Pt(-1, -1)
	}
	if world != e.worldMapHoverAt {
		e.worldMapHoverAt = world
		_ = e.modAction(f.Key, fmt.Sprintf("hover %d,%d", world.X, world.Y))
	}
}

// worldMapDrop sends field f the move of carry c's mark to the map point
// under the pointer; a town's mark says town.
func (e *MapEditor) worldMapDrop(s popupSpec, f InspectionField, c popupCarry) {
	if c.index < 0 || c.index >= len(f.WorldMap.Marks) {
		return
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	at := c.at.Sub(l.Canvas.Min.Sub(l.CanvasAt))
	world := worldMapFrameOf(s, f).World(at)
	k := f.WorldMap.Marks[c.index]
	if k.Number == 0 {
		_ = e.modAction(f.Key, fmt.Sprintf("move town %d %d,%d", k.Town, world.X, world.Y))
		return
	}
	_ = e.modAction(f.Key, fmt.Sprintf("move %d %d,%d", k.Number, world.X, world.Y))
}

// PopupWorldMapPoint is the window point where the shown World map page draws
// map point p; false while the page shows no map.
func (e *MapEditor) PopupWorldMapPoint(p image.Point) (image.Point, bool) {
	s, _, ok := e.objectSpec()
	f, has := e.modWorldMapField()
	if !ok || !has || s.Canvas == nil {
		return image.Point{}, false
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	return worldMapFrameOf(s, f).Sheet(p).Add(l.Canvas.Min.Sub(l.CanvasAt)), true
}

// worldMapAside is the width of the column the page's rows keep beside the
// map, which takes the rest of the window.
const worldMapAside = 420

// modWorldMapRoom is the room the first pass gives a map of size orig in a
// popup wide across: the first column's width and the height of that width's
// picture, no more than the window leaves.
func (e *MapEditor) modWorldMapRoom(wide int, orig image.Point) image.Point {
	across := max(1, wide-worldMapAside-popupPad-widgetSpriteSize-2)
	return image.Pt(across, min(across*orig.Y/orig.X, max(240, e.modWindowSize().Y-120)))
}

// modWorldMapFit is the room the map gets in the laid-out window s: the first
// column's width and the window's whole height but for the chrome around the
// column, so the map reaches the panel's bottom or its column's side. The map
// keeps its proportions inside the room, and a press on it reads through the
// same scale.
func (e *MapEditor) modWorldMapFit(s popupSpec, f InspectionField, wide int, orig image.Point) image.Point {
	tall := e.modWindowSize().Y
	probe := unsizedSpec(s)
	// The probe's column is shorter than the window, so the window does not
	// clamp the popup and the layout's height less the column is the chrome.
	probe.Canvas, _ = e.modWorldMap(f.WorldMap, image.Pt(wide, tall*3/4), false)
	rest := layoutPopup(probe, e.font, e.bodyFont()).Rect.Dy() - probe.Canvas.height()
	return image.Pt(wide, max(1, tall-rest-popupPad))
}
