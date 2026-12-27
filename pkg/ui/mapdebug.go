package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/terrain"
	"againrom/pkg/render/text"
)

// MapUnitOrder is one order of a unit as the debug mode of the map shows it.
type MapUnitOrder struct {
	// Order is the order's name, the same in every language.
	Order string
	// Goal is the unit or the building it aims at, Cell the goal's cell.
	Goal    InspectionSubject
	Cell    image.Point
	HasCell bool
	Spell   uint32
	// Sent is an order given that the world has not taken yet.
	Sent bool
}

// MapUnitDebug is what the world holds about one unit beside its MapEntity.
type MapUnitDebug struct {
	// Orders are the running order and the waiting ones as they run.
	Orders []MapUnitOrder
	// Phase and Wait are the last parts of word ids, "" for none; a count of
	// zero is not shown.
	Phase, Wait     string
	Left, WaitCount int
	Programme       string
	// Placed is the group the map put the unit in.
	Script, Group, Placed uint32
	// Cell is the unit's cell for the world, whatever cell its picture walks
	// to. Second is the other one it holds in a step, From the one it leaves.
	Cell, Second, From image.Point
	Held, Stepping     bool
	// Heading is one of eight directions, 0 north and clockwise.
	Heading      int
	Sight, Reach int
}

// MapTriggerArea is the box or the square a condition of a trigger asks about.
type MapTriggerArea struct {
	Trigger int
	// Name is the trigger's title in the font's bytes.
	Name string
	// Cells is empty while the unit the square stands round is dead or away.
	Cells image.Rectangle
	// Told is false where the world's program is not the map's; the rest then
	// says nothing. Once is a trigger that fires one time, Fired one that has
	// fired, or that fired on the last check when it may fire again. Skipped
	// is one that is never checked.
	Told, Once, Fired, Skipped bool
}

// TriggerTitle is a trigger's number, counted from one, and its name.
func TriggerTitle(index int, name string) string { return fmt.Sprintf("T%d %s", index+1, name) }

// MapDebugSource reads the world for the debug mode of the map. It is asked
// only while the mode is on, and again when Stamp or the entities change.
type MapDebugSource interface {
	Stamp() uint64
	// Network reports a session of several players: only the local player's
	// own things are shown there.
	Network() bool
	// Allowed is false in a session whose host does not allow the mode.
	Allowed() bool
	// Undetected are the units on the map that the player's view leaves out
	// because they are invisible to him, none in a session.
	Undetected() []MapEntity
	// Order is unit id's running order and its cell for the world.
	Order(id uint32) (o MapUnitOrder, cell image.Point, ok bool)
	Unit(id uint32) (MapUnitDebug, bool)
	// Areas are the triggers' areas, none in a session. AreaHolds reports
	// whether the condition of the area at place k holds, and told is false
	// where the running program does not check it.
	Areas() []MapTriggerArea
	AreaHolds(k int) (holds, told bool)
	StructureScript(id uint32) (uint32, bool)
	Sack(cell image.Point) (items int, gold int64, ok bool)
}

// mapDebug is the debug mode of the map: the switch and what the last read
// left for the frames until the next one.
type mapDebug struct {
	shown  bool
	source MapDebugSource
	read   bool
	stamp  uint64
	serial uint64
	// units are the viewer's entities, and after them the undetected ones;
	// all holds them where there are any. rows stand beside units.
	units, all []MapEntity
	rows       []mapDebugRow
	labels     map[uint32]*mapDebugLabel
	areas      []MapTriggerArea
	areaLabels []*mapDebugLabel
	legs, dots []pathSegment
	placed     []mapDebugPlace
	focus      mapDebugFocus
	box        *mapDebugBox
	boxHUD     hudPicture[*mapDebugBox]
}

type mapDebugRow struct {
	id    uint32
	order MapUnitOrder
	cell  image.Point
	shown bool
	// text is the label's, written on the first frame that draws it and kept
	// while the row says the same.
	text string
}

// mapDebugLabel is the label of one unit or one area: its size is known from
// its text, its picture is composed when it has found a place.
type mapDebugLabel struct {
	text  string
	font  *text.Font
	size  image.Point
	ink   color.RGBA
	pic   *image.RGBA
	img   *ebiten.Image
	fresh bool
}

// mapDebugPlace is a label's place in this frame; a nil label is a dot.
type mapDebugPlace struct {
	label *mapDebugLabel
	rect  image.Rectangle
	ink   color.RGBA
}

// mapDebugFocus is what the box describes: a unit or a building, the sack at
// Cell, or the triggers with an area there, each one's index plus one.
type mapDebugFocus struct {
	Subject  InspectionSubject
	Sack     bool
	Cell     image.Point
	Triggers [mapDebugTriggers]int
}

// mapDebugBox is the box's rows and what they were read for.
type mapDebugBox struct {
	focus  mapDebugFocus
	stamp  uint64
	serial uint64
	area   image.Point
	items  []panelItem
	// sight and reach are the subject's ranges in cells, cell and second the
	// cells it holds.
	sight, reach int
	cell, second image.Point
	held         bool
	compose      hudComposer
}

// SetMapDebugSource sets what the debug mode of the map reads.
func (v *Viewer) SetMapDebugSource(s MapDebugSource) { v.mapDebug.source, v.mapDebug.read = s, false }

// ToggleMapDebug flips the debug mode of the map and reports where it landed.
func (v *Viewer) ToggleMapDebug() bool {
	v.mapDebug.shown, v.mapDebug.read = !v.mapDebug.shown, false
	return v.mapDebug.shown
}

// MapDebugShown reports whether the debug mode of the map is on.
func (v *Viewer) MapDebugShown() bool { return v.mapDebug.shown }

// mapDebugInks tell the kinds of orders apart; an order not named takes the
// last colour.
var (
	mapDebugWalk   = color.RGBA{R: 0xff, G: 0xe0, B: 0x40, A: 0xff}
	mapDebugAttack = color.RGBA{R: 0xff, G: 0x58, B: 0x48, A: 0xff}
	mapDebugCast   = color.RGBA{R: 0x78, G: 0xb0, B: 0xff, A: 0xff}
	mapDebugOther  = color.RGBA{R: 0x80, G: 0xf0, B: 0x98, A: 0xff}
	mapDebugIdle   = color.RGBA{R: 0xe0, G: 0xe0, B: 0xe0, A: 0xff}
	mapDebugInks   = map[string]color.RGBA{"MOVE": mapDebugWalk, "SWARM": mapDebugWalk, "ATTACK": mapDebugAttack,
		"CAST": mapDebugCast, "SCROLL": mapDebugCast, "IDLE": mapDebugIdle}
	mapDebugPlate = color.RGBA{A: 0x98}
)

const (
	mapDebugGoalWidth = 1
	mapDebugMark      = 4
	mapDebugDot       = 5
	mapDebugRingLegs  = 48
	mapDebugHunters   = 6
	mapDebugTriggers  = 3
	mapDebugAreaName  = 24
)

func mapDebugInk(order string, pale bool) color.RGBA {
	ink, ok := mapDebugInks[order]
	if !ok {
		ink = mapDebugOther
	}
	if pale {
		ink = paleInk(ink)
	}
	return ink
}

func paleInk(ink color.RGBA) color.RGBA {
	return color.RGBA{R: ink.R/2 + 0x38, G: ink.G/2 + 0x38, B: ink.B/2 + 0x38, A: 0xff}
}

// ink is the trigger's colour in the editor, pale once a trigger that fires
// one time has fired, and grey where nothing is told or it is never checked.
func (a *MapTriggerArea) ink() color.RGBA {
	switch {
	case !a.Told || a.Skipped:
		return paleInk(mapDebugIdle)
	case a.Once && a.Fired:
		return paleInk(areaInk(a.Trigger))
	}
	return areaInk(a.Trigger)
}

// mapDebugShows reports whether the mode may show a thing of owner.
func (v *Viewer) mapDebugShows(owner uint32) bool {
	return !v.mapDebug.source.Network() || owner == v.localOwner
}

// mapDebugForbidden reports a session whose host does not allow the mode.
func (v *Viewer) mapDebugForbidden() bool {
	s := v.mapDebug.source
	return s != nil && !s.Allowed()
}

// beginMapDebug reads the world for this frame, if it changed, and finds the
// box's subject. It reports false with the mode off. The path strokes, the
// first step of a frame that shows the mode, call it.
func (v *Viewer) beginMapDebug() bool {
	d := &v.mapDebug
	if !d.shown || d.source == nil || v.mapDebugForbidden() {
		d.read = false
		return false
	}
	if stamp := d.source.Stamp(); !d.read || d.stamp != stamp || d.serial != v.entitySerial {
		d.read, d.stamp, d.serial = true, stamp, v.entitySerial
		d.units = v.entities
		if more := d.source.Undetected(); len(more) != 0 {
			d.all = append(append(d.all[:0], v.entities...), more...)
			d.units = d.all
		}
		v.readMapDebugRows()
		d.areas = d.source.Areas()
	}
	d.focus = v.mapDebugSubject()
	return true
}

func (v *Viewer) readMapDebugRows() {
	d := &v.mapDebug
	for i := range d.units {
		if i == len(d.rows) {
			d.rows = append(d.rows, mapDebugRow{})
		}
		e, was := &d.units[i], &d.rows[i]
		row := mapDebugRow{id: e.ID}
		if v.mapDebugShows(e.Owner) {
			row.order, row.cell, row.shown = d.source.Order(e.ID)
			v.hideUnseenGoal(&row.order)
		}
		if was.id == row.id && was.order == row.order && was.cell == row.cell {
			row.text = was.text
		}
		*was = row
	}
	clear(d.rows[len(d.units):])
	d.rows = d.rows[:len(d.units)]
	if len(d.labels) > 2*len(d.units)+16 {
		for _, l := range d.labels {
			dropLayerImage(&l.img)
		}
		clear(d.labels)
		clear(d.placed[:cap(d.placed)])
	}
}

// hideUnseenGoal takes the goal out of o, its number and its cell with it,
// where the local player does not see it in a session of several players. It
// stands before every reader of an order.
func (v *Viewer) hideUnseenGoal(o *MapUnitOrder) {
	if o.Goal.Kind == InspectionNone || !v.mapDebug.source.Network() {
		return
	}
	seen := false
	if o.Goal.Kind == InspectionStructure {
		s, ok := v.structureState(o.Goal)
		c := v.structureInfo[o.Goal.ID]
		seen = ok && c != nil && v.structureSight(s.Owner, c, s.Cell) == FogVisible
	} else if e, ok := v.entityByID(o.Goal.ID); ok {
		seen = v.fogGateEntity(e.Owner, e.Cell.X, e.Cell.Y)
	}
	if !seen {
		o.Goal, o.Cell, o.HasCell = InspectionSubject{}, image.Point{}, false
	}
}

// mapDebugSubject is the object under the pointer: what the pointer picks, a
// unit it cannot pick, a sack, a fallen body, the triggers with an area there.
// With none of them it is the first selected unit.
func (v *Viewer) mapDebugSubject() mapDebugFocus {
	d := &v.mapDebug
	if ref, ok := v.hoveredObject(); ok {
		if ref.Kind == InspectionStructure {
			if s, held := v.structureState(ref); held && v.mapDebugShows(s.Owner) {
				return mapDebugFocus{Subject: ref}
			}
		} else if v.mapDebugRowOf(ref.ID) >= 0 {
			return mapDebugFocus{Subject: ref}
		}
	} else if v.hasCursor && !v.popupOpen() && v.mapSurfaceCaptures(v.cursorX, v.cursorY) && !v.groundSurfaceCaptures(v.cursorX, v.cursorY) {
		if i := v.mapDebugUnderPointer(false); i >= 0 {
			return mapDebugFocus{Subject: InspectionSubject{InspectionUnit, d.units[i].ID}}
		}
		col, row, inside := v.groundCellAt(float64(v.cursorX), float64(v.cursorY))
		at := image.Pt(col, row)
		if inside = inside && !d.source.Network(); inside {
			if _, _, ok := d.source.Sack(at); ok {
				return mapDebugFocus{Sack: true, Cell: at}
			}
		}
		if i := v.mapDebugUnderPointer(true); i >= 0 {
			return mapDebugFocus{Subject: InspectionSubject{InspectionUnit, d.units[i].ID}}
		}
		if f := (mapDebugFocus{Triggers: d.triggersAt(at)}); inside && f != (mapDebugFocus{}) {
			return f
		}
	}
	for _, id := range v.sel {
		if i := v.mapDebugRowOf(id); i >= 0 && d.units[i].Life != LifeDead {
			return mapDebugFocus{Subject: InspectionSubject{InspectionUnit, id}}
		}
	}
	return mapDebugFocus{}
}

// mapDebugUnderPointer is the topmost shown unit under the pointer, a fallen
// one or a living one, -1 for none.
func (v *Viewer) mapDebugUnderPointer(fallen bool) int {
	d := &v.mapDebug
	for i := len(d.units) - 1; i >= 0; i-- {
		if !d.rows[i].shown || (d.units[i].Life != LifeAlive) != fallen {
			continue
		}
		if r, in := v.hoverEntityRect(d.units[i]); in && r.nearPixel(v.cursorX, v.cursorY) {
			return i
		}
	}
	return -1
}

// triggersAt are the triggers with an area over cell, the smallest area first.
func (d *mapDebug) triggersAt(cell image.Point) (out [mapDebugTriggers]int) {
	at := image.Rectangle{Min: cell, Max: cell.Add(image.Pt(1, 1))}
	size := func(k int) int { return d.areas[k].Cells.Dx() * d.areas[k].Cells.Dy() }
	for n := range out {
		best := -1
		for k := range d.areas {
			if a := &d.areas[k]; !clearOf(at, a.Cells) && !slices.Contains(out[:n], a.Trigger+1) && (best < 0 || size(k) < size(best)) {
				best = k
			}
		}
		if best < 0 {
			break
		}
		out[n] = d.areas[best].Trigger + 1
	}
	return out
}

// mapDebugRowOf is the place of unit id among the shown rows, -1 for none.
func (v *Viewer) mapDebugRowOf(id uint32) int {
	for i := range v.mapDebug.rows {
		if row := &v.mapDebug.rows[i]; row.id == id && row.shown {
			return i
		}
	}
	return -1
}

// mapDebugSegments are the triggers' areas, the ways of the shown units with a
// mark on the last cell, the lines to their targets, and the ranges and held
// cells of the box's subject.
func (v *Viewer) mapDebugSegments() []pathSegment {
	d := &v.mapDebug
	out := d.legs[:0]
	for k := range d.areas {
		if a := &d.areas[k]; !a.Cells.Empty() {
			out = v.appendCells(out, a.Cells, pathSegment{Ink: a.ink(), Width: 1, Cased: true})
		}
	}
	for i := range d.units {
		e, row := &d.units[i], &d.rows[i]
		if !row.shown || e.Life == LifeDead {
			continue
		}
		ink := mapDebugInk(row.order.Order, !v.fogGateEntity(e.Owner, e.Cell.X, e.Cell.Y))
		style := pathSegment{Ink: ink, Width: PathWidth, Cased: true}
		if n := len(e.Route); n != 0 {
			out = v.appendRoute(out, e, style)
			x, y := v.pathCellCentre(e.Route[n-1])
			out = v.appendLeg(out, x-mapDebugMark, y-mapDebugMark, x+mapDebugMark, y+mapDebugMark, style)
			out = v.appendLeg(out, x-mapDebugMark, y+mapDebugMark, x+mapDebugMark, y-mapDebugMark, style)
		}
		if o := &row.order; o.HasCell && o.Cell != row.cell && (o.Order == "ATTACK" || o.Order == "CAST" || o.Order == "SCROLL") {
			style.Width = mapDebugGoalWidth
			x0, y0 := v.pathCellCentre(row.cell)
			x1, y1 := v.pathCellCentre(o.Cell)
			out = v.appendLeg(out, x0, y0, x1, y1, style)
		}
	}
	d.legs = v.appendFocusMarks(out)
	return d.legs
}

// appendFocusMarks appends the ring of sight, the square of the blow and the
// cells held by a unit in a step or larger than one, or a building's cells.
func (v *Viewer) appendFocusMarks(out []pathSegment) []pathSegment {
	ref := v.mapDebug.focus.Subject
	thin := pathSegment{Ink: mapDebugIdle, Width: 1, Cased: true}
	switch ref.Kind {
	case InspectionStructure:
		if s, ok := v.structureState(ref); ok {
			out = v.appendCells(out, image.Rectangle{Min: s.Cell, Max: s.Cell.Add(s.Size)}, thin)
		}
	case InspectionUnit:
		i := v.mapDebugRowOf(ref.ID)
		if i < 0 || v.mapDebug.units[i].Life == LifeDead {
			return out
		}
		box := v.mapDebugBox()
		side := max(v.mapDebug.units[i].TokenSize, 1)
		held := image.Rect(0, 0, side, side)
		if side > 1 || box.held {
			out = v.appendCells(out, held.Add(box.cell), thin)
		}
		if box.held {
			out = v.appendCells(out, held.Add(box.second), thin)
		}
		cell := v.cellScreenSide()
		x, y := v.pathCellCentre(box.cell)
		x, y = x+float64(side-1)*cell/2, y+float64(side-1)*cell/2
		if r := float64(box.reach) + float64(side)/2; box.reach > 0 {
			thin.Ink = mapDebugAttack
			out = v.appendRing(out, x, y, r*cell*math.Sqrt2, 4, thin)
		}
		if box.sight > 0 {
			thin.Ink = mapDebugCast
			out = v.appendRing(out, x, y, float64(box.sight)*cell, mapDebugRingLegs, thin)
		}
	}
	return out
}

// appendRing appends a closed ring of n legs round x, y; four legs are an
// upright square.
func (v *Viewer) appendRing(out []pathSegment, x, y, radius float64, n int, style pathSegment) []pathSegment {
	at := func(k int) (float64, float64) {
		sin, cos := math.Sincos(2 * math.Pi * (float64(k) + 0.5) / float64(n))
		return x + radius*cos, y + radius*sin
	}
	x0, y0 := at(0)
	for k := 1; k <= n; k++ {
		x1, y1 := at(k)
		out = v.appendLeg(out, x0, y0, x1, y1, style)
		x0, y0 = x1, y1
	}
	return out
}

// appendCells appends the outline of the cells r covers.
func (v *Viewer) appendCells(out []pathSegment, r image.Rectangle, style pathSegment) []pathSegment {
	v.cellOutline(r, func(x0, y0, x1, y1 float64) { out = v.appendLeg(out, x0, y0, x1, y1, style) })
	return out
}

// placeMapDebug places the labels under their units: the box's subject first,
// then the others while no placed one is in the way; the rest leave a dot. The
// labels of the triggers' areas take what room is left and leave none.
func (v *Viewer) placeMapDebug() []mapDebugPlace {
	d := &v.mapDebug
	clear(d.placed)
	d.placed = d.placed[:0]
	if !d.shown || !d.read || len(d.rows) != len(d.units) {
		return nil
	}
	f := v.unitLabelFont()
	first := -1
	if d.focus.Subject.Kind == InspectionUnit {
		if first = v.mapDebugRowOf(d.focus.Subject.ID); first >= 0 {
			v.placeMapDebugLabel(f, first)
		}
	}
	for i := range d.units {
		if i != first {
			v.placeMapDebugLabel(f, i)
		}
	}
	if len(d.areas) != 0 {
		panel := v.mapDebugBoxRect()
		for k := range d.areas {
			v.placeMapAreaLabel(f, k, panel)
		}
	}
	return d.placed
}

func (v *Viewer) placeMapDebugLabel(f *text.Font, i int) {
	d, e := &v.mapDebug, &v.mapDebug.units[i]
	row := &d.rows[i]
	if !row.shown || e.Life == LifeDead {
		return
	}
	foot, in := terrain.CellFootprint(e.Cell.X, e.Cell.Y, v.grid.Width, v.grid.Height, terrain.CellSize)
	if !in {
		return
	}
	under := image.Pt(foot.Min.X+foot.Dx()/2, foot.Max.Y+max(e.TokenSize-1, 0)*foot.Dy()/2).Add(v.entityShift(*e))
	r, vis := v.placeArm(e.Cell, image.Rectangle{Min: under, Max: under.Add(image.Pt(1, 1))})
	if !vis {
		return
	}
	at := image.Pt(int(r.X), int(r.Y))
	ink := mapDebugInk(row.order.Order, !v.fogGateEntity(e.Owner, e.Cell.X, e.Cell.Y))
	if row.text == "" {
		row.text = mapDebugText(row)
	}
	l := d.labels[e.ID]
	if l == nil {
		if d.labels == nil {
			d.labels = map[uint32]*mapDebugLabel{}
		}
		l = &mapDebugLabel{}
		d.labels[e.ID] = l
	}
	l.measure(f, row.text)
	if v.placeLabel(l, image.Rectangle{Max: l.size}.Add(at.Sub(image.Pt(l.size.X/2, 0))), ink) {
		return
	}
	d.placed = append(d.placed, mapDebugPlace{rect: image.Rect(0, 0, mapDebugDot, mapDebugDot).Add(at.Sub(image.Pt(mapDebugDot/2, mapDebugDot))), ink: ink})
}

// placeMapAreaLabel puts the label of area k into the first of its four
// corners with room in the view beside panel.
func (v *Viewer) placeMapAreaLabel(f *text.Font, k int, panel image.Rectangle) {
	d, a := &v.mapDebug, &v.mapDebug.areas[k]
	if a.Cells.Empty() {
		return
	}
	for len(d.areaLabels) <= k {
		d.areaLabels = append(d.areaLabels, &mapDebugLabel{})
	}
	l := d.areaLabels[k]
	l.measure(f, a.Name[:min(len(a.Name), mapDebugAreaName)])
	view := image.Rect(0, 0, v.cam.ViewW, v.cam.ViewH)
	for corner := range 4 {
		c, off := a.Cells.Min, image.Pt(2, 2)
		if corner&1 != 0 {
			c.X, off.X = a.Cells.Max.X, -2-l.size.X
		}
		if corner&2 != 0 {
			c.Y, off.Y = a.Cells.Max.Y, -2-l.size.Y
		}
		x, y := v.cellScreenCorner(c.X, c.Y)
		if box := (image.Rectangle{Max: l.size}).Add(image.Pt(int(x), int(y)).Add(off)); clearIn(view, box, panel) && v.placeLabel(l, box, a.ink()) {
			return
		}
	}
}

// placeLabel puts l at box and reports true, unless it has no text or a placed
// one is in the way. Its glyphs stay in the picture: a crowd's would cost the
// text overlay more than the whole mode.
func (v *Viewer) placeLabel(l *mapDebugLabel, box image.Rectangle, ink color.RGBA) bool {
	d := &v.mapDebug
	if box.Empty() {
		return false
	}
	for k := range d.placed {
		if !clearOf(box, d.placed[k].rect) {
			return false
		}
	}
	if l.pic == nil || l.ink != ink {
		l.pic, l.ink, l.fresh = v.composeMapDebugLabel(l.font, l.text, ink), ink, true
	}
	if l.pic == nil {
		return false
	}
	d.placed = append(d.placed, mapDebugPlace{label: l, rect: box, ink: ink})
	return true
}

// measure gives l its text and its size, which is its picture's.
func (l *mapDebugLabel) measure(f *text.Font, line string) {
	if l.text == line && l.font == f {
		return
	}
	l.text, l.font, l.pic, l.size = line, f, nil, image.Point{}
	if f == nil {
		return
	}
	if w, h := f.Measure(line); w > 0 && h > 0 {
		l.size = image.Pt(w+3, h+3) // the shadow and the plate's rim
	}
}

func (v *Viewer) composeMapDebugLabel(f *text.Font, line string, ink color.RGBA) (pic *image.RGBA) {
	text.RecordStream(func() {
		face := v.composeOverUnit(f, []string{line}, 0, ink, color.RGBA{A: 0xff}, 1, nil)
		if face == nil {
			return
		}
		pic = image.NewRGBA(face.Rect.Inset(-1).Add(image.Pt(1, 1)))
		draw.Draw(pic, pic.Rect, image.NewUniform(mapDebugPlate), image.Point{}, draw.Src)
		draw.Draw(pic, face.Rect.Add(image.Pt(1, 1)), face, image.Point{}, draw.Over)
	})
	return pic
}

// mapDebugText is a unit's label: the order, its goal, the unit's cell and the
// goal's.
func mapDebugText(row *mapDebugRow) string {
	o := &row.order
	b := append(make([]byte, 0, 48), o.Order...)
	if o.Goal.Kind != InspectionNone {
		b = strconv.AppendUint(append(b, " #"...), uint64(o.Goal.ID), 10)
	}
	b = appendCell(append(b, ' '), row.cell)
	if o.HasCell {
		b = appendCell(append(b, " -> "...), o.Cell)
	}
	return string(b)
}

func appendCell(b []byte, c image.Point) []byte {
	b = append(strconv.AppendInt(b, int64(c.X), 10), ',')
	return strconv.AppendInt(b, int64(c.Y), 10)
}

func cellText(c image.Point) string { return string(appendCell(nil, c)) }

// mapDebugWord is the mode's word id in the font's bytes.
func (v *Viewer) mapDebugWord(id string) string {
	return v.EngineBytes(v.words.Engine.Text("mapdebug." + id))
}

func (v *Viewer) layerMapDebug(screen *ebiten.Image, _ *windowPass) {
	placed := v.placeMapDebug()
	if len(placed) == 0 {
		return
	}
	windowMarks{v, screen, nil}.strokes(v.mapDebugDots(placed))
	for i := range placed {
		if l := placed[i].label; l != nil {
			v.drawHUDLayer(screen, hudLayer{img: &l.img, fresh: &l.fresh}, l.pic, placed[i].rect.Min)
		}
	}
}

func (v *Viewer) cpuMapDebug(f *cpuPass) error {
	placed := v.placeMapDebug()
	cpuCanvas{f.canvas}.strokes(v.mapDebugDots(placed))
	for _, p := range placed {
		if p.label != nil {
			f.over(p.label.pic, p.rect.Min, true)
		}
	}
	return nil
}

// mapDebugDots are the dots among placed, each a leg as wide as long.
func (v *Viewer) mapDebugDots(placed []mapDebugPlace) []pathSegment {
	out := v.mapDebug.dots[:0]
	for i := range placed {
		if p := &placed[i]; p.label == nil {
			y := float64(p.rect.Min.Y) + mapDebugDot/2.0
			out = append(out, pathSegment{X0: float64(p.rect.Min.X), Y0: y, X1: float64(p.rect.Max.X), Y1: y, Ink: p.ink, Width: mapDebugDot, Cased: true})
		}
	}
	v.mapDebug.dots = out
	return out
}

// mapDebugLayout is the debug readout's look in the free corner, under the
// frame rate.
var mapDebugLayout = func() PanelLayout {
	l := AuthoredReadoutLayout()
	l.Corner, l.Margin, l.Rows, l.Gap = PanelTopRight, image.Pt(8, fpsBoxHeight+8), nil, 5
	return l
}()

func (v *Viewer) mapDebugBoxPresent() (*image.RGBA, image.Point, bool) {
	r := v.mapDebugBoxRect()
	if r.Empty() {
		return nil, image.Point{}, false
	}
	box := v.mapDebugBox()
	return v.mapDebug.boxHUD.present(box, box.compose), r.Min, true
}

// mapDebugBoxRect is the box's place in the view, empty for none.
func (v *Viewer) mapDebugBoxRect() image.Rectangle {
	d := &v.mapDebug
	if !d.shown || !d.read || v.unitLabelFont() == nil || len(d.rows) != len(d.units) || d.focus == (mapDebugFocus{}) {
		return image.Rectangle{}
	}
	box := v.mapDebugBox()
	if len(box.items) == 0 {
		return image.Rectangle{}
	}
	pic := d.boxHUD.refresh(box, box.compose)
	if pic == nil {
		return image.Rectangle{}
	}
	at := panelOrigin(mapDebugLayout, box.area, pic.Rect.Size())
	if r := v.trafficRect(); !clearOf(pic.Rect.Add(at), r) {
		at.Y = r.Max.Y + mapDebugLayout.Margin.X
	}
	return pic.Rect.Add(at)
}
