package mapload

import (
	"image"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
)

// A trigger's places on the map: the cells, boxes and distance squares its
// conditions and actions name. X and Y slots are tile coordinates
// (ALM-TRIG-046); check 2 is a box between two corners, inclusive
// (TRIG-CHECKGEOM-130); every distance a check measures is Chebyshev, so a
// radius bounds a square of side 2r+1 (TRIG-DIST-014).

// ScriptAreaShape is how an area is drawn.
type ScriptAreaShape uint8

const (
	AreaCell   ScriptAreaShape = iota // one cell
	AreaBox                           // a box between two corners
	AreaSquare                        // the cells within a Chebyshev radius of a centre
)

// ScriptArea is one place a trigger names. Rect is the cells it covers, Max
// exclusive and clipped to the map; Centre and Radius are a square's.
type ScriptArea struct {
	Trigger   int // index in the script's triggers
	Pair      int // source pair in the trigger
	Condition bool
	Node      int // index in the conditions or the actions
	Opcode    uint32
	Shape     ScriptAreaShape
	Rect      image.Rectangle
	Centre    image.Point
	Radius    int
	// Slots are the node's parameter slots its cells come from: a box's
	// X, Y, X2, Y2, a cell's or a square's centre X, Y in the first two;
	// -1 where none, as for a square around a unit.
	Slots [4]int
	// RadiusNode is the condition whose slot RadiusSlot holds the radius
	// plus RadiusBias; -1 when no parameter holds it.
	RadiusNode, RadiusSlot, RadiusBias int
}

// noSlots marks an area no parameter places.
var noSlots = [4]int{-1, -1, -1, -1}

// ScriptPlaceNote is one node a trigger names, with whether it is drawn and,
// when not, why: the census's row.
type ScriptPlaceNote struct {
	Trigger   int
	Condition bool
	Node      int
	Opcode    uint32
	Drawn     bool
	Reason    string
}

// The reasons a named node draws no area.
const (
	NoPlace       = "names no place"
	UnitNotPlaced = "its unit stands on no map cell (hero ordinal, static name or no placement)"
	OutsideMap    = "its cell lies outside the map"
	ReversedBox   = "its box has a corner above the opposite corner: it never holds"
	PointOnly     = "a distance with no constant to compare: its point is drawn"
	Unresolved    = "its id names no single node"
	WideRadius    = "its radius is missing or outside 0..255"
)

// ScriptAreas are the areas of every trigger of sc on m, and one note per
// node a trigger names.
func ScriptAreas(m *alm.Map, sc alm.Script, ops scriptprofile.Ops, tables ...*Table) ([]ScriptArea, []ScriptPlaceNote) {
	p := placer{m: m, sc: sc, ops: ops, units: ScriptUnits(m, nil, tables...)}
	p.triggers()
	return p.areas, p.notes
}

// ScriptConditionAreas are the boxes and squares of sc's conditions for a map
// that runs. A square round a unit is given for every unit, also for one the
// map places nowhere, and holds no cell until Round puts it at one.
func ScriptConditionAreas(m *alm.Map, sc alm.Script, ops scriptprofile.Ops) []ScriptArea {
	p := placer{m: m, sc: sc, ops: ops, inPlay: true}
	p.triggers()
	return slices.DeleteFunc(p.areas, func(a ScriptArea) bool { return !a.Condition || a.Shape == AreaCell })
}

// RoundUnit reports a square that stands round a unit.
func (a ScriptArea) RoundUnit() bool { return a.Shape == AreaSquare && a.Slots == noSlots }

// Round is the square a round cell c of a map with these bounds.
func (a ScriptArea) Round(c image.Point, bounds image.Rectangle) ScriptArea {
	a.Centre, a.Rect = c, square(c, a.Radius).Intersect(bounds)
	return a
}

// AreaCondition is an area's condition in the program a World runs: its
// trigger, the comparison it stands in and the unit it names first. Checked is
// false where the program has not the condition's check, as for a hero who is
// not in the party; only Trigger is then told.
type AreaCondition struct {
	Trigger sim.ScriptTrigger
	Checked bool
	Pair    sim.ScriptPair
	Unit    sim.EntityID
	HasUnit bool
}

// ConditionOf finds area a of sc in a running program. The program may come
// from a save of another map: false where the trigger or the comparison is not
// the map's.
func ConditionOf(a ScriptArea, sc alm.Script, triggers []sim.ScriptTrigger, checks []sim.ScriptCheck) (AreaCondition, bool) {
	at := slices.IndexFunc(triggers, func(t sim.ScriptTrigger) bool { return int(t.Latch) == a.Trigger })
	if at < 0 {
		return AreaCondition{}, false
	}
	is := func(id uint32, k int32) bool {
		i := UniqueScriptNode(sc.Conditions, id)
		if i < 0 || k < 0 || int(k) >= len(checks) || checks[k].Op != int32(sc.Conditions[i].Opcode) {
			return false
		}
		want := plainParams(sc.Conditions[i])
		if sc.Conditions[i].Opcode == ScriptConstant {
			want = [10]int32{int32(sc.Conditions[i].Value[0])}
		}
		return checks[k].Args == want
	}
	id := sc.Conditions[a.Node].ID
	pairs := triggers[at].ConditionPairs()
	if a.Pair < 0 || a.Pair >= len(pairs) {
		return AreaCondition{}, false
	}
	p := pairs[a.Pair]
	left, right, cmp := sc.Triggers[a.Trigger].Pair(a.Pair)
	if left != id && right != id || !p.Used || p.Cmp != int32(cmp) {
		return AreaCondition{}, false
	}
	if !is(left, p.Left) || !is(right, p.Right) {
		return AreaCondition{Trigger: triggers[at]}, true
	}
	c := checks[p.Left]
	if left != id {
		c = checks[p.Right]
	}
	return AreaCondition{Trigger: triggers[at], Checked: true, Pair: p, Unit: c.Unit, HasUnit: c.HasUnit}, true
}

// triggers places every node the triggers name.
func (p *placer) triggers() {
	for t, tr := range p.sc.Triggers {
		seen := map[uint32]int{}
		for k := range tr.Pairs() {
			left, right, cmp := tr.Pair(k)
			for side, id := range []uint32{left, right} {
				other := right
				if side == 1 {
					other = left
				}
				if id == 0 || side == 1 && left == right {
					continue
				}
				at, repeated := seen[id]
				if repeated {
					op, _ := scriptprofile.OpRow(p.ops, true, p.notes[at].Opcode)
					if op.Shape != scriptprofile.ShapeDistance && op.Shape != scriptprofile.ShapeUnitSquare {
						continue
					}
				}
				note := p.node(t, true, id, comparison{pair: k, other: other, code: cmp, left: side == 0})
				if !repeated {
					seen[id] = len(p.notes)
					p.notes = append(p.notes, note)
				} else if note.Reason == "" {
					p.notes[at] = note
				}
			}
		}
		actions := map[uint32]bool{}
		for _, id := range tr.Acts {
			if id == 0 || actions[id] {
				continue
			}
			actions[id] = true
			p.notes = append(p.notes, p.node(t, false, id, comparison{}))
		}
	}
}

type placer struct {
	m     *alm.Map
	ops   scriptprofile.Ops
	sc    alm.Script
	units map[uint16]sim.EntityID // the unit each number binds, as in play
	// inPlay gives a square round a unit without asking where the map puts it.
	inPlay bool
	areas  []ScriptArea
	notes  []ScriptPlaceNote
}

// comparison is the other side of the pair a condition stands in: its
// condition id, the comparison code and whether the condition is the left.
type comparison struct {
	pair        int
	other, code uint32
	left        bool
}

func UniqueScriptNode(nodes []alm.ScriptNode, id uint32) int {
	at := -1
	for i, n := range nodes {
		if n.ID == id {
			if at >= 0 {
				return -1
			}
			at = i
		}
	}
	return at
}

func (p *placer) node(t int, condition bool, id uint32, c comparison) ScriptPlaceNote {
	nodes := p.sc.Actions
	if condition {
		nodes = p.sc.Conditions
	}
	i := UniqueScriptNode(nodes, id)
	note := ScriptPlaceNote{Trigger: t, Condition: condition, Node: i}
	if i < 0 {
		note.Reason = Unresolved
		return note
	}
	n := nodes[i]
	note.Opcode = n.Opcode
	add := func(shape ScriptAreaShape, r image.Rectangle, centre image.Point, radius int, slots [4]int, rad radiusSource) {
		p.areas = append(p.areas, ScriptArea{Trigger: t, Pair: c.pair, Condition: condition, Node: i, Opcode: n.Opcode, Shape: shape,
			Rect: r.Intersect(image.Rect(0, 0, p.m.Width, p.m.Height)), Centre: centre, Radius: radius,
			Slots: slots, RadiusNode: rad.node, RadiusSlot: rad.slot, RadiusBias: rad.bias})
		note.Drawn = true
	}
	cells, at := scriptCells(n), scriptCellSlots(n)
	cellSlots := func(k int) [4]int { return [4]int{at[k], at[k] + 1, -1, -1} }
	reason := NoPlace
	op, _ := scriptprofile.OpRow(p.ops, condition, n.Opcode)
	switch {
	case op.Shape == scriptprofile.ShapeBox && len(cells) == 2:
		a, b := cells[0], cells[1]
		if a.X > b.X || a.Y > b.Y {
			reason = ReversedBox
			break
		}
		if !p.inside(a) && !p.inside(b) {
			reason = OutsideMap
			break
		}
		add(AreaBox, image.Rectangle{Min: a, Max: b.Add(image.Pt(1, 1))}, a, 0, [4]int{at[0], at[0] + 1, at[1], at[1] + 1}, noRadius)
	case op.Shape == scriptprofile.ShapeSquare && len(cells) == 1:
		r, ok := scriptPlain(n, 0)
		slot := scriptPlainSlot(n, 0)
		if !ok || r > 255 {
			reason = WideRadius
			break
		}
		if !p.inside(cells[0]) {
			reason = OutsideMap
			break
		}
		add(AreaSquare, square(cells[0], int(r)), cells[0], int(r), cellSlots(0), radiusSource{node: i, slot: slot})
	case op.Shape == scriptprofile.ShapeUnitSquare:
		reason = p.unitSquare(n, c, add)
	case op.Shape == scriptprofile.ShapeDistance && len(cells) == 1:
		if !p.inside(cells[0]) {
			reason = OutsideMap
			break
		}
		if r, rad, ok := p.radius(c); ok {
			add(AreaSquare, square(cells[0], r), cells[0], r, cellSlots(0), rad)
		} else {
			add(AreaCell, square(cells[0], 0), cells[0], 0, cellSlots(0), noRadius)
			reason = PointOnly
		}
	default:
		reason = OutsideMap
		for k, cl := range cells {
			if p.inside(cl) {
				add(AreaCell, square(cl, 0), cl, 0, cellSlots(k), noRadius)
			}
		}
		if len(cells) == 0 {
			reason = NoPlace
		}
	}
	if !note.Drawn || reason == PointOnly {
		note.Reason = reason
	}
	return note
}

// unitSquare draws check 6's distance as a square around its first unit's
// placement, the radius its constant comparison gives.
func (p *placer) unitSquare(n alm.ScriptNode, c comparison, add func(ScriptAreaShape, image.Rectangle, image.Point, int, [4]int, radiusSource)) string {
	var id uint32
	found := false
	for s, tag := range n.Type {
		if tag == ScriptUnit {
			id, found = n.Value[s], true
			break
		}
	}
	var at image.Point
	if !p.inPlay {
		word, placed := placedUnit(id)
		unit, ok := p.units[word]
		if !found || !placed || !ok {
			return UnitNotPlaced
		}
		u := p.m.Units[unit]
		at = image.Pt(int(u.X>>8), int(u.Y>>8))
	}
	if !p.inside(at) {
		return OutsideMap
	}
	r, _, ok := p.radius(c)
	if !ok {
		add(AreaCell, square(at, 0), at, 0, noSlots, noRadius)
		return PointOnly
	}
	add(AreaSquare, square(at, r), at, r, noSlots, noRadius)
	return ""
}

// radiusSource is the condition slot that holds a square's radius plus bias.
type radiusSource struct{ node, slot, bias int }

var noRadius = radiusSource{node: -1, slot: -1}

// radius is the distance a pair compares its condition with when the other
// side is a constant (TRIG-COND-003): the outline of the cells within that
// distance, false when the comparison leaves none; and the constant's slot.
func (p *placer) radius(c comparison) (int, radiusSource, bool) {
	i := UniqueScriptNode(p.sc.Conditions, c.other)
	if c.other == 0 || i < 0 || p.sc.Conditions[i].Opcode != ScriptConstant {
		return 0, noRadius, false
	}
	bias := 0
	v := int64(int32(p.sc.Conditions[i].Value[0]))
	code := c.code
	if !c.left { // constant OP distance reads distance OP' constant
		code = [6]uint32{0, 1, 3, 2, 5, 4}[min(code, 5)]
		if c.code > 5 {
			code = c.code
		}
	}
	switch code {
	case 3, 4: // < v, >= v: the cells at distance up to v-1
		v--
		bias = 1
	case 0, 1, 2, 5: // ==, !=, > v, <= v: the cells at distance up to v
	default:
		return 0, noRadius, false
	}
	if v < 0 || v > 255 {
		return 0, noRadius, false
	}
	return int(v), radiusSource{node: i, slot: 0, bias: bias}, true
}

func (p *placer) inside(c image.Point) bool {
	return c.In(image.Rect(0, 0, p.m.Width, p.m.Height))
}

func square(c image.Point, r int) image.Rectangle {
	return image.Rect(c.X-r, c.Y-r, c.X+r+1, c.Y+r+1)
}

// scriptCells are the node's cells: each X slot followed by a Y slot. A slot
// is signed, for a cut of the map can leave a cell before its first one.
func scriptCells(n alm.ScriptNode) []image.Point {
	var out []image.Point
	for s := 0; s+1 < len(n.Type); s++ {
		if n.Type[s] == ScriptX && n.Type[s+1] == ScriptY {
			out = append(out, image.Pt(int(int32(n.Value[s])), int(int32(n.Value[s+1]))))
			s++
		}
	}
	return out
}

// scriptCellSlots are the X slots of the node's cells, in scriptCells' order.
func scriptCellSlots(n alm.ScriptNode) []int {
	var out []int
	for s := 0; s+1 < len(n.Type); s++ {
		if n.Type[s] == ScriptX && n.Type[s+1] == ScriptY {
			out = append(out, s)
			s++
		}
	}
	return out
}

// scriptPlainSlot is the slot of the node's k-th int slot, -1 for none.
func scriptPlainSlot(n alm.ScriptNode, k int) int {
	for s, tag := range n.Type {
		if tag == ScriptInt || tag == ScriptConst {
			if k == 0 {
				return s
			}
			k--
		}
	}
	return -1
}

// scriptPlain is the node's plain parameter k past its cells: the k-th int
// slot.
func scriptPlain(n alm.ScriptNode, k int) (uint32, bool) {
	for s, tag := range n.Type {
		if tag == ScriptInt || tag == ScriptConst {
			if k == 0 {
				return n.Value[s], true
			}
			k--
		}
	}
	return 0, false
}
