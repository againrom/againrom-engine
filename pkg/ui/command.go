package ui

import (
	"image"
	"math"
	"slices"
)

// SetSpellTakesBody sets the question a cast pick asks of a spell id: whether
// the pick may name a body. The simulation's spell table answers it.
func (v *Viewer) SetSpellTakesBody(takes func(id uint32) bool) { v.spellTakesBody = takes }

func (v *Viewer) spellNamesBody(id uint32) bool {
	return v.spellTakesBody != nil && v.spellTakesBody(id)
}

// itemLift is how far the cursor travels with the primary button held, in
// frame pixels, before the pressed item is lifted. The mission's pack and
// figure and the shop's grids and figure read the one value: the first move
// lifts, and neither original compares a distance (MENU-460, TOWN-774,
// SHOP-204, R2-ENGINE-5671).
//
// It is measured as a PATH LENGTH, not as the distance from the press to the
// release: a press that wanders out and back is a drag.
const itemLift = 1

// shiftClickTravel is the travel under which a Shift click on a shop pack cell
// (DIV-047) stays a click, though the first pixel lifted the item.
const shiftClickTravel = 4

// marqueeSlop is the width or height a box on the map must exceed; at or under
// it a release is a click: screenW*10/640 (AI-INPUT-121). It is measured in the
// mission frame and not in the window, which scales that frame (DIV-249), so a
// movement of the hand means the same at every window size. The outline and the
// cursor do not read it (ANIM-388), and itemLift is for items alone.
func (v *Viewer) marqueeSlop() int {
	if s := v.frameW * 10 / 640; s > 1 {
		return s
	}
	return 1
}

// gestureBox is the box from the press to (x, y), grown as GrazingBox says.
func (v *Viewer) gestureBox(x, y int) image.Rectangle {
	box := image.Rect(v.pressX, v.pressY, x, y)
	if v.missionScreen.GrazingBox && (box.Dx() == 0 || box.Dy() == 0) {
		box = image.Rectangle{Min: box.Min.Sub(image.Pt(1, 1)), Max: box.Max.Add(image.Pt(1, 1))}
	}
	return box
}

// marqueeBeyond reports whether the box to (x, y) is over marqueeSlop wide or
// high, which makes the gesture a box (`AI-INPUT-121`). The way the pointer
// took does not count.
func (v *Viewer) marqueeBeyond(x, y int) bool {
	slop, box := v.marqueeSlop(), v.gestureBox(x, y)
	return box.Dx() > slop || box.Dy() > slop
}

// finishMarquee ends the held selection rectangle with its corner at (x, y).
func (v *Viewer) finishMarquee(x, y int) {
	var added []uint32
	box := v.gestureBox(x, y)
	if v.shiftLatch {
		v.shiftStructures(box, nil)
	}
	v.sel, added, _, _ = decide(v.sel, v.entities, v.groundCellAt, v.entityPickRect, v.localOwner, gesture{
		walk:  v.unitWalk,
		boxed: true, graze: v.missionScreen.GrazingBox, shift: v.shiftLatch, x: box.Max.X, y: box.Max.Y, px: box.Min.X, py: box.Min.Y,
	})
	v.endSelection(added, v.shiftLatch, true)
	v.spendArmedBox(v.shiftLatch, added)
	v.held, v.boxSpent = false, true
}

// spendArmedOrder ends the order that waited for a click once a release has
// used it. A spell chosen in the book takes the pointer back.
func (v *Viewer) spendArmedOrder() {
	ruled := v.armed || v.aimed != commandNone
	v.armed, v.aimed = false, commandNone
	if ruled {
		v.resumeBookCast()
	}
}

// spendArmedBox ends the waiting order after a box, which selects and never
// gives it. A box without Shift that took no unit leaves it waiting (AI-1829,
// R2-ENGINE-6853).
func (v *Viewer) spendArmedBox(shift bool, added []uint32) {
	if !shift && len(added) == 0 {
		return
	}
	v.spendArmedOrder()
	if v.spellArmed && !v.spellNeedsBook {
		v.dropCastKeyArm()
	}
	if v.scrollDropped(true) {
		v.clearScrollCast()
	}
}

// endSelection is what a click and a box do after they selected. Units selected
// without Shift take the place of the structures a LOAD selected. Alt with one
// unit selected selects its whole stored group, and the view stays: by a plain
// click in both games (AI-SELECT-122), with GrazingBox by a box and with Shift
// too (R2-ENGINE-6922).
func (v *Viewer) endSelection(added []uint32, shift, boxed bool) {
	if !shift {
		v.noteSelected(added)
		if len(added) > 0 {
			if v.missionScreen.ShiftStructures {
				v.selStructure = InspectionSubject{}
			}
			v.loadedStructures = nil
		}
	}
	if !v.altLatch || len(added) != 1 || len(presentSelected(v.sel, v.entities)) != 1 ||
		(shift || boxed) && !v.missionScreen.GrazingBox {
		return
	}
	if n := v.groupOf(added[0]); n >= 0 {
		v.recallGroup(n, shift)
	}
}

// selection is the front-end's whole memory of which units are selected:
// entity ids, ascending, REPLACED WHOLE by a tap or a release and by nothing
// else.
//
// ABSENCE IS THE LENGTH, never a sentinel id and no longer a bool beside
// one. No id value is reserved to mean "none", so this package cannot
// CONSTRUCT an id — every one it holds was minted on the far side of the
// seam and arrived in a MapEntity — and the zero value, a nil slice, is
// "nothing selected", which is what a fresh Viewer holds and what a clear
// restores. The element width is uint32, the id's own, so the value crosses
// losslessly both ways where an int would admit values no id can hold; and
// being a builtin it names no simulation type, which is what leaves this
// package able to say WHICH entities without being able to say what an
// entity is.
//
// IT IS ASCENDING BY CONSTRUCTION AND NOTHING SORTS IT. The snapshot arrives in
// ascending id — SetEntities' own contract, and the world's own order behind it
// — so a walk of it keeping the covered units comes out sorted, and a tap
// yields a slice of one. That is what leaves the emission order the set's own
// rather than a step taken to obtain it, which is a step that can be forgotten
// where a walk cannot.
//
// A Go map was rejected for the same property: Go randomises range order per
// process, so the order commands left in would be per-process — which is exactly
// why the shipped commanded-set on the far side of the seam is read by key and
// never ranged.
type selection []uint32

// order is one thing a frame decided to issue: which entity, and —
// depending on its kind — the cell to move it to or the entity to attack.
// No new value type crosses out of this package for it and no simulation
// type is named here either.
//
// IT CARRIES A KIND, AND THE SEAM STILL DOES NOT. Two functions leave this
// package, one per kind, and that division is deliberate; this type is one
// level below them, and it is one type rather than two so that a frame's
// emission is ONE walk. Ascending id is then a property of that walk rather
// than of two lists kept in step, and the two kinds are exclusive per frame
// — a consuming press issues attacks or moves and never both — so a
// second list would be empty on every frame the first was not.
//
// The unused half is the ZERO VALUE and is never read: a move leaves victim at
// zero and an attack leaves x and y at zero, and the reader branches on attack
// before it touches either.
//
// It is only ever meaningful beside the bool decide returns with it. The zero
// value is not "move entity 0 to (0,0)": it is what accompanies a false, and a
// caller reads the bool first.
type order struct {
	kind orderKind

	entity uint32
	x, y   int

	// victim is the entity attacked. A move names no victim and an attack
	// names no cell.
	victim uint32

	spell uint32
	// cell distinguishes an empty-ground cast from an entity-targeted cast.
	cell bool
}

// commandNone, commandPatrol and commandSwarm name the AIMED standing orders
// the player can arm.
//
// ONE BYTE AND NOT TWO BOOLS.
//
// The two CELL-FREE orders are not here, because they are not armed at all:
// they act on the selection the instant their key is pressed, so they have no
// state to hold between frames.
const (
	commandNone uint8 = iota
	commandPatrol
	commandSwarm

	// commandMove is the command panel's own Move cell (docs/story/1001_1100/1028-command-
	// panel; `AI-PANEL-053`'s armed-mode table entry 2, one of the original's
	// two "always arm" buttons alongside Attack). Unlike commandPatrol and
	// commandSwarm it names no distinct order of its own: `decide` resolves
	// it to a plain move — command 0 — at the order boundary below, so
	// nothing outside this package, and nothing in pkg/game's own seams,
	// ever learns a third command byte exists. It exists only so the panel
	// can hold a Move arm the SAME way it holds Patrol and March, through
	// `armCommand`, with its own cell to show selected while it is up.
	commandMove
	commandDefend
)

// dragNone, dragFromPack and dragFromDoll name the drag machine's own
// origin (1005, "the interactive doll"; Viewer.dragCandKind's own field
// comment): round 1's two sources, and the zero value that means neither.
const (
	dragNone uint8 = iota
	dragFromPack
	dragFromDoll
)

// gesture is one frame's button edges, cursor and press point, as decide
// receives them.
//
// The edges are already classified, and the classification is the impure
// half's: tap is a primary RELEASE the slop accumulator judged a tap rather
// than a drag; boxed is one it judged a drag, on a press the viewer latched
// as a selection rectangle; and right is the secondary button's PRESS EDGE.
// The right button has no level and no anchor anywhere in this package, so
// no drag gesture for it is representable at all.
//
// tap and boxed are EXCLUSIVE by that classification: one release is judged
// once, against one accumulator, so there is no frame on which both are true and
// no state in which a release is neither judged nor discarded.
//
// held is whether a primary press is still in progress as this frame is
// resolved.
//
// x, y is this frame's cursor and px, py the point the current gesture's
// button went down at. One cursor position serves every edge, because they
// are edges of the SAME frame and a frame has one cursor; the press point is
// the viewer's, stored where the gesture began. There is no extent here: it
// arrives inside the camera, so decide takes no second one to disagree with
// it. armed is whether an attack was armed as this frame began. It is STATE
// and not an edge, exactly as held is, and it is read across for held's own
// reason: "what does a secondary press do" is a question about state, and
// asking it inside the one pure function keeps the whole answer there.
//
// The arming KEY is not here. Raising the flag is not a gesture — it reads the
// selection and the local participant and writes nothing else — so it is decided
// beside this function rather than inside it, and what arrives here is only the
// flag's value.
//
// spell is the book's selection as this frame began: state read from the
// viewer, used only under the cast cursor.
type gesture struct {
	walk *selectionWalk
	hit  InspectionSubject
	// The structure target admitted from the shared hover hit.
	structure InspectionSubject
	tap       bool
	boxed     bool
	// held is whether the primary button is still down as this gesture is
	// resolved. THERE IS NO `right` FIELD any more: the secondary button orders
	// nothing at all, so no pure decision reads it.
	held      bool
	spell     uint32
	pointCast bool
	unitCast  bool
	bodySpell bool // the spell's pick may name a body
	x, y      int
	px, py    int
	// graze is MissionScreen.GrazingBox. wide is a tap whose box is as wide or
	// high as the limit: where it selects, it selects by the box (AI-INPUT-121,
	// R2-ENGINE-7420).
	graze, wide bool
	box         image.Rectangle

	// cursor IS WHAT DECIDES THE ORDER, and it replaces this struct's own
	// `armed` and `command` fields (`AI-CLICK-050`: a map click is turned into
	// an order by the CURSOR it was made under, not by what it hit). The armed
	// mode selects a cursor through the eight-entry table (`AI-PANEL-053`), the
	// hover cascade selects one when no mode is armed (`AI-CURSOR-226`), and
	// this one string carries either into the dispatch.
	//
	// IT IS STATE AND NOT AN EDGE, exactly as `armed` and `command` were: the
	// name was chosen by the cursor cascade on the tick `step` ran, and what
	// arrives here is that name's value.
	cursor string

	// shift is the Shift latch as this frame's gesture is resolved
	// (`AI-KEYMOD-059`, `AI-SELECT-122`). It is the SELECTION routine's own
	// modifier and reaches nothing else: `AI-CURSOR-226` establishes that
	// Shift changes no cursor on an ordinary hover, so it cannot change which
	// order a click makes.
	shift bool
}

// presentSelected is every selected id the CURRENT SNAPSHOT still holds AND
// still holds selectable, with the entry it holds it as, in the SELECTION'S
// OWN ORDER — which is ascending id, since nothing ever puts an id into
// the set out of order.
//
// ONE PREDICATE SERVES BOTH READERS.
//
// A TERMINAL DEAD ENTRY IS SKIPPED, NOT DROPPED. A downed one and a finishable
// -1..-9 body are kept: they can still be clicked and marked even though the
// simulation refuses their move order. The explicit Selectable bit widens only
// that corpse band and does not turn terminal bodies into candidates.
//
// It walks the selection and looks each id up, rather than walking the
// snapshot and keeping what the selection holds.
func presentSelected(cur selection, ents []MapEntity) []MapEntity {
	var out []MapEntity
	for _, id := range cur {
		for _, e := range ents {
			if e.ID != id {
				continue
			}
			if selectableEntity(e) {
				out = append(out, e)
			}
			break
		}
	}
	return out
}

// selectableEntity is the one selection-population predicate shared by taps,
// boxes, marks and emitted orders. Life keeps its rendering meaning; Selectable
// is only the owner-authored exception for a finishable fallen body (DIV-488).
func selectableEntity(e MapEntity) bool { return e.Life != LifeDead || e.Selectable }

// marked is the ids the two debug keys act on this frame: exactly the units
// presentSelected keeps, in the selection's own ascending order.
//
// IT IS THE SAME FILTER THE MARKS AND THE ORDERS READ, called rather than
// copied, so "one command per marked unit" is the same set the frame drew a rim
// around — one test and three readers. It returns IDS and not entries, because
// what a blow names is an entity and nothing else about it.
//
// It reads and writes nothing: the stored selection is untouched, which is what
// keeps a key press from being a fifth way to replace it.
func (v *Viewer) marked() []uint32 {
	present := presentSelected(v.sel, v.entities)
	if len(present) == 0 {
		return nil
	}
	ids := make([]uint32, 0, len(present))
	for _, e := range present {
		ids = append(ids, e.ID)
	}
	return ids
}

// topAt is the minimum-ID selectable footprint hit, retained for selection
// instruments. Live map taps consume the shared hover hit instead.
func topAt(ents []MapEntity, at func(MapEntity) (screenRect, bool), x, y float64) (uint32, bool) {
	var best uint32
	hit := false
	for _, e := range picked(ents, at, x, y, x, y) {
		if !hit || e.ID < best {
			best, hit = e.ID, true
		}
	}
	return best, hit
}

func gestureVictim(ents []MapEntity, hit InspectionSubject, allowCorpse bool) (uint32, bool) {
	if hit.Kind != InspectionUnit {
		return 0, false
	}
	for _, e := range ents {
		if e.ID == hit.ID {
			return e.ID, !e.Untargetable || allowCorpse
		}
	}
	return 0, false
}

// canArmAttack is the whole of what decides whether an attack may be armed
// over this selection and this local participant.
//
// TWO CLAUSES, AND NEITHER IS ABOUT A UNIT'S CLASS. There must be a unit to
// order — the same filter the orders, the marks and the blow keys read, so "a
// selection that can be ordered to attack" and "a selection an order is emitted
// for" cannot come apart — and the first unit in the client walk must
// be owned by the local participant.
//
// The class half is absent on purpose. The clause that once said a capability
// mask over the selected units gates this was retracted when the routine behind
// it was read: it tests no unit class anywhere and compares two player values.
// A control greyed out by class would be reproducing a rule the game does not
// have, which is the harder failure to notice of the two.
//
// A LOCAL PARTICIPANT OF ZERO IS NONE ESTABLISHED and compares against nothing,
// so the gate reduces to its first clause. That is this build's state rather
// than a permanent shape: nothing here performs a session join, and which roster
// slot a participant holds is that path's answer and not the map's. The day one
// exists it pushes a nonzero value and this comparison becomes live with no
// other change anywhere.
func (v *Viewer) canArmAttack() bool {
	present := presentSelected(v.sel, v.entities)
	return len(present) != 0 && localOwns(v.localOwner, v.unitWalk.primary(present).Owner)
}

// meets reports whether this half-open screen rectangle shares a point with
// the CLOSED rectangle [x0,x1] x [y0,y1] a gesture spans.
//
// THE TWO SHAPES ARE DELIBERATELY DIFFERENT. A placed rectangle is
// half-open, because it tiles: adjacent cells share an edge and a pixel on
// it belongs to exactly one of them. A gesture is closed, because it is a
// path the cursor travelled and its far corner is a pixel the user pointed
// at. Put together, a gesture of NO extent — a press and a release at one
// point — is the single point, so the tap below is the box above with both
// corners equal and NOT a second rule that has to be kept in step with it.
//
// Every comparison is stated POSITIVELY, for ScreenToCell's own reason: every
// comparison against a NaN is false, so a non-finite gesture or a non-finite
// placement meets nothing rather than slipping past a negated test.
//
// THE EXTENT IS TESTED FIRST, and that guard is not decoration. The half-open
// reading is only correct for a rectangle with area: at W == 0 the interval
// [X, X) is empty and yet x0 < X && x1 >= X can still hold, so an empty target
// would be hittable; at W < 0 the rectangle is inverted and would be hit by a
// gesture strictly to its LEFT. Both are reachable, because placeArm scales its
// extent by the camera's RAW Zoom field while taking its position through the
// camera's clamped one — a viewer whose Zoom was assigned directly, or left at
// the zero value, produces a finite position with a zero extent. That was
// harmless while such a rectangle was only drawn; it is not harmless now that it
// is a hit target.
func (r screenRect) meets(x0, y0, x1, y1 float64) bool {
	if !(r.W > 0) || !(r.H > 0) {
		return false
	}
	return x0 < r.X+r.W && x1 >= r.X && y0 < r.Y+r.H && y1 >= r.Y
}

// coveredMoreThanHalf reports whether the closed gesture rectangle [x0,x1] x
// [y0,y1] covers STRICTLY MORE THAN HALF of this placed rectangle's own
// area. It is `AI-SELECT-122`'s rectangle test.
//
// EQUALITY FAILS. The decoded test is a signed greater-than against half the
// object's own extent, so a rectangle covering exactly half of a unit does NOT
// take it. That is why the comparison below is doubled rather than divided:
// `2*inter > area` is the same test with no rounding and no halving of an odd
// extent, and it keeps the boundary case decidable in float arithmetic.
//
// IT IS A SECOND TEST AND NOT A REPLACEMENT FOR meets. picked answers which
// entries the gesture touches at all, which is the population; this answers
// which of those the plain rectangle form takes. A one-pixel gesture meets a
// unit and covers far less than half of it, so a marquee of nearly no extent
// takes nothing -- which is correct, because a gesture that small is a TAP and
// never reaches the rectangle form at all.
//
// A rectangle with no extent covers nothing, on meets' own reason: the
// half-open reading is only correct for a rectangle with area, and an inverted
// one would otherwise be "covered" by a gesture beside it.
func (r screenRect) coveredMoreThanHalf(x0, y0, x1, y1 float64) bool {
	return 2*r.covered(x0, y0, x1, y1) > r.W*r.H
}

// covered is the area of this rectangle inside [x0,x1] x [y0,y1], 0 for none.
func (r screenRect) covered(x0, y0, x1, y1 float64) float64 {
	if !(r.W > 0) || !(r.H > 0) {
		return 0
	}
	ix0, ix1 := math.Max(r.X, x0), math.Min(r.X+r.W, x1)
	iy0, iy1 := math.Max(r.Y, y0), math.Min(r.Y+r.H, y1)
	iw, ih := ix1-ix0, iy1-iy0
	if !(iw > 0) || !(ih > 0) {
		return 0
	}
	return iw * ih
}

// spanned normalises two opposite corners into a closed rectangle, low end
// first, so orientation-independence is ONE EXPRESSION'S PROPERTY and no
// caller has to order the points it hands over: a drag right-to-left or
// bottom-to-top yields exactly what its corner-swapped twin yields.
//
// A non-finite corner is left where it was — the comparison that would swap it
// is false — and meets then answers false for it, so nothing downstream has to
// look at it twice.
func spanned(ax, ay, bx, by float64) (x0, y0, x1, y1 float64) {
	if bx < ax {
		ax, bx = bx, ax
	}
	if by < ay {
		ay, by = by, ay
	}
	return ax, ay, bx, by
}

// picked is every unit the closed screen rectangle [x0,x1] x [y0,y1]
// catches: one walk of the snapshot IN ITS OWN ORDER, keeping the entries
// whose placed rectangle the gesture meets.
//
// IT IS THE WHOLE HIT TEST, AND BOTH BRANCHES BELOW CALL IT. That is what makes
// 0030 C-1's claim — a click and a one-cell box cannot answer differently about
// the very same pixels — a property of there being one function rather than a
// sentence asserted beside two. It was asserted and untested until 0058, and the
// two had in fact come apart: the box resolved a cell RANGE and the tap a single
// cell, both through the flat lattice, while every glyph on the map took the
// terrain's own height.
//
// at is the placement — an entity to the rectangle it is drawn on. Taking it as
// a parameter is what keeps this pure and reachable with no window and no
// camera: a synthetic placement can be handed to it directly.
//
// A TERMINAL DEAD ENTRY IS NOT A CANDIDATE, and the test is at the hit rather
// than after it: a tap on one is a miss, like empty ground. Downed entries and
// finishable dead entries carrying Selectable are taken. Their orders go
// nowhere because the simulation refuses movement for every not-alive actor;
// that remains the world's business, not the picker's. An entity with no
// placement — off the map, or outside the view — is caught by nothing.
//
// The walk is the snapshot's own order, which is ascending id, so a caller
// keeping the ids gets them ascending by construction and nothing sorts
// them.
func picked(ents []MapEntity, at func(MapEntity) (screenRect, bool), x0, y0, x1, y1 float64) []MapEntity {
	var out []MapEntity
	for _, e := range ents {
		if !selectableEntity(e) {
			continue
		}
		r, ok := at(e)
		if !ok {
			continue
		}
		if !r.meets(x0, y0, x1, y1) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// decide turns one frame's input into the next selection and the orders to
// issue. It is pure: it reads the selection, the entity snapshot, the two
// placements and the frame's edges.
//
// at places an entity on the rectangle it is drawn on; groundAt names the map
// cell under a point and answers 0, 0, false outside the map, so its cell is
// read only when inside is true.
//
// The body is one chain, box, tap, order, nothing: a release and a press in
// one frame give the release alone. A tap on two rectangles takes the lower
// id. Every selected unit still in the snapshot gets one order, in ascending
// id. The second result is the units a selection form added.
func decide(cur selection, ents []MapEntity, groundAt func(x, y float64) (col, row int, inside bool), at func(MapEntity) (screenRect, bool), localOwner uint32, g gesture) (selection, []uint32, []order, bool) {
	present := presentSelected(cur, ents)

	if g.boxed {
		x0, y0, x1, y1 := spanned(float64(g.px), float64(g.py), float64(g.x), float64(g.y))
		next, added := g.walk.rectangleSelection(cur, present, ents, at, localOwner, x0, y0, x1, y1, g.shift, g.graze)
		return next, added, nil, false
	}

	if !g.tap {
		return cur, nil, nil, false
	}

	pick := func() (selection, []uint32) {
		if b := g.box; g.wide {
			return g.walk.rectangleSelection(cur, present, ents, at, localOwner,
				float64(b.Min.X), float64(b.Min.Y), float64(b.Max.X), float64(b.Max.Y), g.shift, g.graze)
		}
		return g.walk.clickSelection(cur, present, ents, localOwner, g.hit, g.shift)
	}
	if len(present) == 0 {
		next, added := pick()
		return next, added, nil, false
	}

	kind := cursorOrderKind(g.cursor)
	// Only the cast cursor carries the spell (AI-CLICK-050).
	if kind != orderKindCast {
		g.spell, g.pointCast, g.unitCast, g.bodySpell = 0, false, false, false
	}
	if kind == orderKindCast {
		present = bookCasters(present, g.spell)
		if len(present) == 0 {
			return cur, nil, nil, false
		}
	}
	switch kind {
	case orderKindNone:
		// A cursor with no arm falls out of the dispatch chain and does
		// nothing at all, which is the original's own shape: `default`, the
		// eight edge arrows and the five minimap cursors have no arm.
		return cur, nil, nil, false
	case orderKindSelect:
		next, added := pick()
		return next, added, nil, false
	case orderKindPickup:
		// PICKUP IS ONE ORDER AND NOT ONE PER SELECTED UNIT. Its own cursor
		// gate requires exactly one selected object (`AI-CURSOR-242`), so the
		// walk below would emit exactly one in any case, and `AI-CLICK-050`
		// gives the arm one opcode, `0x21`.
		//
		// THE EXTENT TEST IS THE SAME ONE EVERY CELL-NAMING ARM BELOW USES, and
		// a press outside what groundAt resolves orders nothing, exactly as
		// there.
		col, row, inside := groundAt(float64(g.x), float64(g.y))
		if !inside {
			return cur, nil, nil, false
		}
		return cur, nil, []order{{kind: orderKindPickup, entity: present[0].ID, x: col, y: row}}, true
	case orderKindTown:
		if g.structure.Kind != InspectionStructure || !townGate(present, hoverMaskStructure|hoverMaskStructureCell) {
			return cur, nil, nil, false
		}
		return cur, nil, []order{{kind: orderKindTown, entity: present[0].ID, victim: g.structure.ID}}, true
	}

	// THE ATTACK ARM IS THE ONLY ONE THAT PRODUCES TWO DIFFERENT ORDERS
	// (`AI-CLICK-050`): `0x19` at a qualifying target and `0x16`, a plain move
	// to the cell, otherwise. NO OWNERSHIP AND NO DIPLOMACY IS READ HERE, in
	// either direction, because the click-time test in what is being
	// reconstructed is a runtime-class test and no diplomacy runs at click
	// time at all.
	if kind == orderKindAttack || kind == orderKindCast && !g.pointCast || kind == orderKindDefend {
		if kind == orderKindAttack && g.structure.Kind == InspectionStructure {
			orders := make([]order, 0, len(present))
			for _, e := range present {
				orders = append(orders, order{kind: kind, entity: e.ID, victim: g.structure.ID, cell: true})
			}
			return cur, nil, orders, true
		}
		allowCorpse := kind == orderKindCast && g.bodySpell
		if victim, hit := gestureVictim(ents, g.hit, allowCorpse); hit {
			orders := make([]order, 0, len(present))
			for _, e := range present {
				orders = append(orders, order{kind: kind, entity: e.ID, victim: victim, spell: g.spell})
			}
			return cur, nil, orders, true
		}
		// A `cast` press that named no unit is the EMPTY-GROUND cast and
		// falls through to the cell walk below, which sets `cell`, except
		// first-game unit-table entries emit no order without a hit (AI-1306).
		// An `attack` press that named no unit becomes a plain move, which is
		// `AI-CLICK-050`'s own second arm for that cursor.
		if kind == orderKindAttack {
			kind = orderKindMove
		}
		if kind == orderKindDefend || kind == orderKindCast && g.unitCast && g.hit.Kind == InspectionNone {
			return cur, nil, nil, false
		}
	}

	// EVERY REMAINING ARM NAMES A CELL, so one extent test serves all of them.
	// Outside what groundAt resolves the press orders nothing at all, which is
	// what keeps a click past the edge from walking a unit off the map.
	col, row, inside := groundAt(float64(g.x), float64(g.y))
	if !inside {
		return cur, nil, nil, false
	}
	orders := make([]order, 0, len(present))
	for _, e := range present {
		o := order{kind: kind, entity: e.ID, x: col, y: row}
		if kind == orderKindCast {
			// `cast` is `0x25`/`0x1e` at a unit and `0x1f`/`0x26` at a
			// cell (`AI-CLICK-050`), and this build carries the distinction
			// on ONE seam through `MapAttack`'s own `cell` flag. The unit
			// half is the arm above; reaching here means that arm found no
			// unit, so this is the cell half.
			o.spell, o.cell = g.spell, true
		}
		orders = append(orders, o)
	}
	return cur, nil, orders, true
}

// clickSelection returns the next selection and the unit the click added or
// selected again. A Shift click that toggles its unit off adds none.
func (walk *selectionWalk) clickSelection(cur selection, present []MapEntity, ents []MapEntity, localOwner uint32, subject InspectionSubject, shift bool) (selection, []uint32) {
	best, hit := subject.ID, false
	for _, e := range ents {
		if subject.Kind == InspectionUnit && e.ID == best && selectableEntity(e) {
			hit = true
			break
		}
	}
	if !shift {
		if !hit {
			return nil, nil
		}
		return selection{best}, []uint32{best}
	}
	if !hit {
		return cur, nil
	}
	if !ownedCandidate(ents, best, localOwner) {
		return cur, nil
	}
	if walk.summary(present, localOwner)&selSummaryForeign != 0 {
		return cur, nil
	}
	if slices.Contains(cur, best) {
		return toggled(cur, best), nil
	}
	return toggled(cur, best), []uint32{best}
}

// rectangleSelection returns the next selection and the qualified units it
// holds: every one for a plain rectangle, those toggled on for Shift.
func (walk *selectionWalk) rectangleSelection(cur selection, present []MapEntity, ents []MapEntity, at func(MapEntity) (screenRect, bool), localOwner uint32, x0, y0, x1, y1 float64, shift, graze bool) (selection, []uint32) {
	var qualified []uint32
	for _, e := range picked(ents, at, x0, y0, x1, y1) {
		if !ownedCandidate(ents, e.ID, localOwner) {
			continue
		}
		r, ok := at(e)
		if !ok || graze && !(r.covered(x0, y0, x1, y1) > 10) || !graze && !r.coveredMoreThanHalf(x0, y0, x1, y1) {
			continue
		}
		qualified = append(qualified, e.ID)
	}
	if len(qualified) == 0 {
		return cur, nil
	}
	if !shift {
		return selection(qualified), qualified
	}
	if walk.summary(present, localOwner)&selSummaryForeign != 0 {
		return cur, nil
	}
	next := cur
	var added []uint32
	for _, id := range qualified {
		if !slices.Contains(next, id) {
			added = append(added, id)
		}
		next = toggled(next, id)
	}
	return next, added
}

// A minimap press or drag centres the camera and never issues a unit order.
func (v *Viewer) minimapAction(x, y int) []order {
	if _, ok := v.minimapActionCursor(x, y); ok {
		v.CenterOnMinimapPixel(x, y)
	}
	return nil
}

// topEntityAtCell is the last entity of the snapshot standing on this cell, or
// false when none does. LAST rather than first, which is entityDraws' own
// paint order read as a hit order: the snapshot is drawn in list order, so the
// last one on a cell is the one on top of it.
//
// IT IS FOG-GATED, on hoverMask's own terms: an enemy standing in the dark is
// not a target the minimap can name, because the widget does not draw him
// either (minimapMarks is gated). Without the gate, `AI-MINIMAP-124`'s own
// "attack emits 0x19 on any non-zero cell object id and otherwise 0x1a" would
// let a player pick an unseen enemy off a blank corner of the overview and
// learn he is there from which order came out.
func (v *Viewer) topEntityAtCell(cell image.Point) (uint32, bool) {
	var id uint32
	var found bool
	for _, e := range v.entities {
		if e.Cell != cell || e.Untargetable || !v.fogGateEntity(e.Owner, cell.X, cell.Y) {
			continue
		}
		id, found = e.ID, true
	}
	return id, found
}

// ownedCandidate reports whether the entity with this id is owned by the local
// participant. A local participant of zero is none established and every
// candidate is owned, which is canArmAttack's own reading of the same field.
func ownedCandidate(ents []MapEntity, id uint32, localOwner uint32) bool {
	if localOwner == 0 {
		return true
	}
	for _, e := range ents {
		if e.ID == id {
			return localOwns(localOwner, e.Owner)
		}
	}
	return false
}

func localOwns(localOwner, owner uint32) bool { return localOwner == 0 || owner == localOwner }

// LocalOwns is ownedCandidate's test for a unit of this owner, for the
// front-end's views of a unit's own state.
func (v *Viewer) LocalOwns(owner uint32) bool { return localOwns(v.localOwner, owner) }

// keepOwnedSelection holds a selection of several units to the units a
// rectangle, a Shift click and a group assignment qualify. A unit that changed
// owner while selected leaves it; a selection left with no owned unit keeps
// its primary, as a plain click on a foreign unit does (DIV-4312). A body past
// its fall leaves it, so a hero who returns is not selected (R2-ENGINE-5909).
func (walk *selectionWalk) keepOwnedSelection(cur selection, ents []MapEntity, localOwner uint32) selection {
	if len(cur) != 0 {
		cur = slices.DeleteFunc(slices.Clone(cur), func(id uint32) bool {
			i := slices.IndexFunc(ents, func(e MapEntity) bool { return e.ID == id })
			return i >= 0 && ents[i].CorpseStage >= 2 && !selectableEntity(ents[i])
		})
	}
	present := presentSelected(cur, ents)
	if len(present) < 2 || localOwner == 0 {
		return cur
	}
	kept := make(selection, 0, len(cur))
	for _, id := range cur {
		if i := slices.IndexFunc(present, func(e MapEntity) bool { return e.ID == id }); i < 0 || localOwns(localOwner, present[i].Owner) {
			kept = append(kept, id)
		}
	}
	if len(presentSelected(kept, ents)) == 0 {
		return selection{walk.primary(present).ID}
	}
	return kept
}

// Keep the index for an unchanged selection. The viewer replaces the
// entities each tick, so only their ids can be retained.
type selectionWalk struct {
	order func([]uint32) []uint32
	ids   []uint32
	index int
}

// SetSelectionWalk binds the mission's client map order. The callback
// returns a permutation and keeps the supplied ids in their original order.
// Binding a new mission discards the previous primary.
func (v *Viewer) SetSelectionWalk(order func([]uint32) []uint32) {
	v.unitWalk = &selectionWalk{order: order}
}

func (walk *selectionWalk) primary(present []MapEntity) *MapEntity {
	if walk == nil || walk.order == nil || len(present) == 1 {
		return &present[0]
	}
	same := len(walk.ids) == len(present)
	for i := 0; same && i < len(present); i++ {
		same = walk.ids[i] == present[i].ID
	}
	if !same {
		walk.ids = walk.ids[:0]
		for i := range present {
			walk.ids = append(walk.ids, present[i].ID)
		}
		walk.index = 0
		if ordered := walk.order(walk.ids); len(ordered) != 0 {
			walk.index = max(0, slices.Index(walk.ids, ordered[0]))
		}
	}
	return &present[walk.index]
}

// toggled adds an id to the selection or removes it. A new id goes before the
// first larger one. A present id is removed wherever it stands: SelectShown
// appends, so the set is not always ascending.
func toggled(cur selection, id uint32) selection {
	if i := slices.Index(cur, id); i >= 0 {
		if len(cur) == 1 {
			return nil
		}
		return slices.Concat(cur[:i], cur[i+1:])
	}
	i := slices.IndexFunc(cur, func(have uint32) bool { return have > id })
	if i < 0 {
		i = len(cur)
	}
	return slices.Insert(slices.Clone(cur), i, id)
}

// dropOffMapCell is the ground drop's own off-map sentinel (1005 round 2,
// `ITEM-DROP-008`): a release point groundCellAt cannot place on a drawn
// tile still names a cell, one far outside any real map on both axes, so
// `pkg/sim`'s own Chebyshev window (drop.go) falls back to the dropper's
// own position exactly as it does for any other out-of-window request —
// ITEM-DROP-008's own "never refused", carried through a release this
// package cannot place on the ground at all.
const dropOffMapCell int32 = 1 << 20

// dropCellAt turns a release point into the (x, y) pair raiseGroundDrop
// carries into a sim.Command: groundCellAt's own cell when the point falls
// on a drawn tile, dropOffMapCell on both axes otherwise.
func (v *Viewer) dropCellAt(x, y int) (int32, int32) {
	if ref, ok := v.hoverAt(x, y); ok && ref.Kind == InspectionUnit {
		// An off-map aim lands at the holder's own cell (MENU-772).
		if e, found := v.entityByID(ref.ID); found && e.DropsAtHolder {
			return dropOffMapCell, dropOffMapCell
		}
	}
	col, row, inside := v.groundCellAt(float64(x), float64(y))
	if !inside {
		return dropOffMapCell, dropOffMapCell
	}
	return int32(col), int32(row)
}

// command is the impure shell around decide: it turns this frame's raw
// button edges into a gesture, stores the selection decide returns, and
// hands the order back to its caller.
//
// IT IS UNEXPORTED, and that is the mechanism rather than a convention:
// cmd/mapview is another package and cannot call it, so the standalone
// viewer gaining no selection, no order and no highlight is Go's export
// rule.
//
// The press edge sets held and zeroes the accumulator. Both are needed beside
// dragIntent's own anchor branch and neither alone suffices: the anchor never
// runs for a press and a release inside ONE frame, and the press edge never
// fires for a button already held when the map opened. held is what makes a
// release with no press nothing at all rather than a tap at wherever the cursor
// happens to be (0028 AC-2).
//
// The slop is read at the release, so this must run after the frame's camera
// step: that tick's delta has to be in the accumulator before the release is
// judged.
//
// ONE RELEASE IS JUDGED ONCE. Under the slop it is a tap; over it, it is a
// box exactly when the viewer latched this press as one, and otherwise it is
// the pan that has already happened and nothing more. The latch and the
// press point are both read from the viewer here rather than recomputed:
// dragIntent wrote them where the gesture began, which is the only tick on
// which the modifier was consulted.
func (v *Viewer) command(in appInput) ([]order, bool) {
	// A press with gold already in the hand starts nothing: its release is
	// the drag's own (MENU-485).
	if v.goldInHand() && in.PrimaryPressed {
		in.PrimaryPressed, in.PrimaryDouble, v.invGrab = false, false, true
	}
	defer v.syncMapViewport()
	packCell, wornCell := v.invClickCell, v.invWornClickCell
	if in.PrimaryPressed || in.SecondaryPressed {
		v.invClickCell, v.invWornClickCell = 0, 0
	}
	// THE SECOND OF THE THREE DOORS (1026 B4). in.CursorX/CursorY arrive in
	// WINDOW pixels and every hit test below this line reads them as FRAME
	// pixels: the doll, the worn box, the pack bar and its arrows, the
	// spellbook, the minimap, the unit panel, the control panel, the ground
	// surface and the drop cell. None of them changed for this story, and that
	// is the point of mapping here rather than in each of them.
	onEdge := v.onScreenEdge(in.CursorX, in.CursorY)
	in.CursorX, in.CursorY = v.windowToFrame(in.CursorX, in.CursorY)

	// A rectangle already finished keeps its press: the primary button does
	// nothing more until it goes down anew.
	if in.PrimaryPressed {
		v.boxSpent = false
	}
	if v.boxSpent {
		in.Viewer.PrimaryDown, in.PrimaryReleased, in.PrimaryDouble = false, false, false
	}

	// THE INVENTORY'S OWN BOXES SWALLOW THEIR OWN BUTTONS, and it is the FIRST
	// statement here so that nothing below can have already run for a press
	// one of them took (hotfix: the window is drawn over the world and the
	// click fell through it — a press on the figure selected whatever stood
	// under the window and a left click walked the party there). Since 0140
	// there are two of them, the doll box and the pack bar, and
	// inventoryCaptures answers for both as one surface.
	//
	// TWO TESTS, ONE SWALLOW. The latch beside it is for the DRAG: a gesture
	// that began on the window stays the window's until the button comes up, so
	// pulling the cursor off the frame mid-press cannot resume selecting or
	// panning halfway through.
	//
	// v.held IS STILL CLEARED ON A SWALLOWED RELEASE, and it must be: leaving
	// it raised would make the NEXT release anywhere on the map read as the tap
	// of a press that was never delivered.
	// THE COMMAND PANEL TAKES ITS PRESS FIRST OF ALL (0140, owner: "under the
	// map add a UI control panel"; docs/story/1001_1100/1028-command-panel, which put the
	// original's own decoded panel in this same slot). It is asked before the
	// inventory's own boxes for the same reason it is PAINTED after them
	// (viewer.go's Draw): it is the one surface down here that can bring any
	// of the others back, so wherever two of them ever came to overlap, this
	// one must keep the pixel.
	//
	// LEFT DOWN ACTS, A DOUBLE-CLICK ALIASES IT AND A LEFT-DRAG RE-ENTERS IT
	// ON EVERY DELIVERED MOVE (contract B2, `MENU-COMBAT-019`'s own mouse
	// edges). Every press edge already fires independently — a double-click's
	// second press is just another PrimaryPressed — so no separate double-
	// click bookkeeping is needed the way the inventory's own boxes need one.
	// cmdDragCell is the drag's own "last cell resolved", reset whenever the
	// button is not held, so a held drag re-fires exactly once per NEW cell
	// or margin entered, not once per frame it sits still (DIV-7443).
	//
	// RIGHT UP CANCELS; THE OTHER RIGHT EDGES ARE NO-OPS (contract B2).
	// SecondaryReleased entered appInput with this panel (readAppInput,
	// app.go). The general map gesture in `decide` still reads no secondary
	// edge at all; command handles cancellation after decide, so no
	// right-button ordering path is added.
	//
	// THE MISSION CHARACTER PANE OWNS EVERY SECONDARY EDGE (`TOWN-344`,
	// High). Its right-down handler does nothing, while right-up posts the map
	// view's ordinary 0x405 cancel without consulting a coordinate inside the
	// pane. This stands before every other HUD surface because ownership from a
	// pane down edge survives the cursor leaving: no later surface may consume
	// that gesture's SECONDARY release first. Primary input remains independent:
	// holding right must not disable a corner's left click or strand an inventory
	// drag whose left button comes up on the same frame.
	paneHere := v.panelCaptures(in.CursorX, in.CursorY)
	if !in.Viewer.SecondaryDown && !in.SecondaryReleased {
		// A lost release edge must not strand ownership forever. The ordinary
		// release frame is retained by SecondaryReleased and clears below.
		v.paneSecondaryGrab = false
	}
	if in.SecondaryPressed && paneHere {
		v.paneSecondaryGrab = true
	}
	paneOwnsSecondary := v.paneSecondaryGrab || (paneHere &&
		(in.Viewer.SecondaryDown || in.SecondaryPressed || in.SecondaryReleased))
	if paneOwnsSecondary {
		if in.SecondaryReleased {
			// A release delivered over the pane posts 0x405 even when the
			// gesture first moved on the map. Unlike the map widget's own
			// right-up path, this handler has no marked-drag gate.
			if paneHere {
				v.cancelMapCommand()
			}
			v.paneSecondaryGrab = false
		}
		// Ownership suppresses only the secondary route. appInput is a value,
		// so clearing its three secondary facts here leaves the physical input
		// snapshot intact for step while preventing the command panel,
		// spellbook, minimap and map handlers below from seeing a pane-owned
		// edge or level. The primary facts deliberately continue through those
		// same existing routes, including every release cleanup.
		in.Viewer.SecondaryDown = false
		in.SecondaryPressed = false
		in.SecondaryReleased = false
	}
	if v.minimapGrab {
		if !in.PrimaryPressed && (in.Viewer.PrimaryDown || in.PrimaryReleased) {
			return v.continueMinimap(in)
		}
		v.minimapGrab, v.held = false, false
	}
	// A marquee belongs to the map where its press was accepted. HUD hover
	// must neither consume its release nor press a command while crossing it.
	if v.held && v.boxing && v.marqueeBeyond(in.CursorX, in.CursorY) &&
		(in.Viewer.PrimaryDown || in.PrimaryReleased) {
		if in.PrimaryReleased {
			v.finishMarquee(in.CursorX, in.CursorY)
		}
		if in.SecondaryReleased && !v.rightPanned {
			v.cancelMapCommand()
		}
		return nil, false
	}
	// The mission tip popup takes the presses on its own controls and the
	// release over its list (MENU-137); the rest of its body passes through.
	if v.missionTipGesture(image.Pt(in.CursorX, in.CursorY), in.PrimaryPressed, in.PrimaryReleased) {
		if in.PrimaryReleased {
			v.held, v.invGrab = false, false
			v.endDrag()
		}
		return nil, false
	}
	if v.commandPanelCaptures(in.CursorX, in.CursorY) {
		cell, cellOK := v.commandCellAt(in.CursorX, in.CursorY)
		at := int(cell)
		if !cellOK {
			at = cmdDragMargin
		}
		if in.PrimaryPressed || in.Viewer.PrimaryDown && at != v.cmdDragCell {
			v.pressCommandPanelCell(cell, cellOK)
			v.cmdDragCell = at
		}
		if !in.Viewer.PrimaryDown {
			v.cmdDragCell = -1
		}
		if in.SecondaryReleased && !v.rightPanned {
			// The panel sends the map its cancel (MENU-543). A drag begun on
			// the map belongs to the map, which marks it and cancels nothing.
			v.cancelMapCommand()
		}
		if in.PrimaryReleased {
			v.held = false
			// AN ARMED INVENTORY DRAG IS CANCELLED HERE TOO, not only v.held
			// (counterexample 5, round-2 adversarial review, carried over unchanged
			// by this story): this branch RETURNS before the inventory's own
			// swallowed block below, which otherwise ends the drag. Left standing, a
			// release inside this slot left the state exactly as armed as it was
			// mid-press — invGrab true, dragActive true — so swallowed :=
			// v.invGrab || ... stayed true on every later frame regardless of where
			// the cursor went, and the NEXT primary release anywhere off the
			// inventory reached the drag-release switch with a stale origin and
			// resolved it as a ground drop at THAT unrelated release's own cell — a
			// cell the player never aimed this drag at. Cancelling here,
			// unconditionally, matches "released anywhere else... raises neither
			// request... the item returns to its origin": this slot is exactly such
			// an "anywhere else", a HUD surface the inventory's own boxes do not
			// claim.
			v.endDrag()
			v.invGrab = false
		}
		return nil, false
	}

	// THE CHARACTER PANE'S SIX CORNERS, BEFORE THE INVENTORY'S OWN BOXES. Two
	// of them are the controls that bring the pack bar and the spellbook back,
	// and all six sit on a surface the map must never see a press through, so
	// this arm swallows the gesture whether or not a corner acts on it.
	//
	// A CORNER ANSWERS A SINGLE CLICK; THE FIGURE ANSWERS A DOUBLE CLICK AND A
	// DRAG (`TOWN-349`, `TOWN-350`). A second press on a marked
	// slot raises the one take-off request before any corner latch, so neither
	// the second press nor its release presses the corner again. A single click
	// on a marked slot outside a corner raises nothing; a press over a shared
	// pixel still falls through to the inventory for the figure's drag.
	//
	// TOWN-348
	if !v.dragActive && in.PrimaryPressed && in.PrimaryDouble && v.oneSelected() {
		if slot, ok := dollSlotAt(v.dollHover(), image.Pt(in.CursorX, in.CursorY)); ok {
			if !v.weaponHeld(slot) {
				v.invDollUnequipRequest = slot + 1
			}
			v.paneCornerGrab = false
			v.endDrag()
			return nil, false
		}
	}
	if in.PrimaryReleased && v.dragActive {
		// A drag that armed from an overlapping pixel ends in the inventory's
		// own drop resolution below, and this latch must not survive it.
		v.paneCornerGrab = false
	}
	if !v.dragActive {
		corners := v.characterPaneCornerAt(in.CursorX, in.CursorY)
		if len(corners) > 0 {
			if in.PrimaryPressed {
				v.paneCornerGrab = true
			}
			if in.PrimaryReleased && v.paneCornerGrab {
				v.pressCharacterPaneCorner(in.CursorX, in.CursorY)
				v.paneCornerGrab = false
				v.held = false
				v.invGrab = false
				v.endDrag()
				return nil, false
			}
			if in.PrimaryReleased {
				v.paneCornerGrab = false
			}
			if _, onSlot := dollSlotAt(v.dollHover(), image.Pt(in.CursorX, in.CursorY)); !onSlot {
				return nil, false
			}
			// The pixel is both a corner and a marked equipment slot. A single
			// click is the corner; only a drag off it can be the slot's own
			// gesture, so the press goes on to the inventory.
		} else if in.PrimaryReleased {
			v.paneCornerGrab = false
		}
	}

	if in.PrimaryPressed && v.inventoryCaptures(in.CursorX, in.CursorY) {
		v.invGrab = true
	}
	swallowed := v.invGrab || v.inventoryCaptures(in.CursorX, in.CursorY)
	if in.PrimaryReleased {
		v.invGrab = false
	}
	if swallowed {
		if in.PrimaryPressed {
			v.dragCandKind = dragNone
			v.invEquipTap = false
			if delta, ok := v.packArrowAt(in.CursorX, in.CursorY); ok {
				v.ScrollPack(delta)
			} else if cell, ok := v.inventoryPackCellAt(in.CursorX, in.CursorY); ok {
				v.invEquipTap = in.PrimaryDouble && cell+1 == packCell
				v.invClickCell = cell + 1
				// THE DRAG MACHINE'S FIRST SOURCE (1005 spec, "sources in round
				// 1: a pack-bar cell, and a slot on the doll"): every press on a
				// pack cell is a candidate drag origin, ALONGSIDE the double-
				// click bookkeeping above and not instead of it — a press that
				// never crosses itemLift stays that bookkeeping's own tap, and
				// one that does is armed below into a drag, which a released
				// double-click has already finished being.
				v.dragCandKind, v.dragCandIdx = dragFromPack, cell
			} else if slot, ok := dollSlotAt(v.wornHover(), image.Pt(in.CursorX, in.CursorY)); ok {
				if in.PrimaryDouble && slot+1 == wornCell {
					v.invUnequipRequest = slot + 1
				}
				v.invWornClickCell = slot + 1
				// THE WORN BOX IS NOT A DRAG SOURCE IN ROUND 1 (contract "out of
				// scope": a worn-box drag would need the compositor's own icons
				// to move, which is a different mechanism from the mask this
				// story builds) — dragCandKind stays dragNone from the reset
				// above.
			} else if slot, ok := dollSlotAt(v.dollHover(), image.Pt(in.CursorX, in.CursorY)); ok && v.oneSelected() {
				// The drag machine's second source: a press on the figure's own
				// slot pixels, while exactly one unit is selected (TOWN-774,
				// R2-ENGINE-5671).
				v.dragCandKind, v.dragCandIdx = dragFromDoll, slot
			}

		}

		// THE DRAG ARM: the first move with the button held takes the item, for the
		// pressed cell (MENU-460, TOWN-774); a weapon may refuse (TOWN-350).
		striking := v.dragCandKind == dragFromDoll && v.weaponHeld(v.dragCandIdx) ||
			v.dragCandKind == dragFromPack && v.packHandHeld(v.dragCandIdx)
		if v.dragCandKind != dragNone && !v.dragActive && v.dragMoved >= itemLift && !v.candidateFixed() && !striking {
			v.dragActive = true
			v.dragWhole = in.ShiftHeld || in.Viewer.Shift
			switch v.dragCandKind {
			case dragFromPack:
				if v.dragCandIdx >= 0 && v.dragCandIdx < len(v.invSubject.Pack) {
					v.dragIcon = v.invSubject.Pack[v.dragCandIdx]
				}
				// A drag of the purse reserves its share in the preview.
				v.armGoldDrag(v.dragCandIdx, in.ShiftHeld || in.Viewer.Shift)
			case dragFromDoll:
				if v.dragCandIdx >= 0 && v.dragCandIdx < len(v.invSubject.Slots) {
					v.dragIcon = v.invSubject.Slots[v.dragCandIdx]
				} else {
					v.dragIcon = wornIcon(v.invSubject.Extra, v.dragCandIdx)
				}
			}
		}

		if in.PrimaryReleased {
			if lead, ok := v.SelectedUnit(); v.dragActive && ok && lead != v.invSubject.ID {
				v.held = false
				return nil, false
			}
			// A release back on the pack cell the press began on is a tremor of
			// its double click, not a drag. A worn item let go on the figure, on
			// its own slot or another, stays worn by owner ruling (TOWN-774,
			// R2-ENGINE-5671).
			originSame := false
			if v.dragCandKind == dragFromPack {
				cell, ok := v.inventoryPackCellAt(in.CursorX, in.CursorY)
				originSame = ok && cell == v.dragCandIdx
			}
			switch {
			case originSame && v.invEquipTap:
				v.packCellTap(v.dragCandIdx)
			case v.dragActive:
				// THE DRAG MACHINE'S RELEASE (1005 spec): a pack origin released
				// over the doll box raises the SAME one-shot request a double-
				// click on that pack cell already would (invEquipRequest), so
				// equipFromPack (pkg/game) processes it through the identical
				// path, wear rule included, with no second copy of enqueueEquip's
				// own rule. A doll origin released over the pack bar raises
				// invDollUnequipRequest, drained by the one new function this
				// story adds (pkg/game's unequipFromDoll) beside equipFromPack
				// and unequipFromWorn. A RELEASE ANYWHERE ELSE — back onto the
				// same box, or off both boxes entirely, including over the
				// running map — RAISES NEITHER: nothing was ever removed from
				// the pack array or the world's own equipment to begin with,
				// since a drag is view state alone (spec: "the world is never
				// mid-drag"), so returning the item to where it came from costs
				// no statement here at all — the next frame's ordinary
				// presentation already shows it there.
				p := image.Pt(in.CursorX, in.CursorY)
				switch v.dragCandKind {
				case dragFromPack:
					if v.isPurseCell(v.dragCandIdx) {
						// THE PURSE IS NOT AN ITEM: a release on the ground
						// spends the held share as a gold request, and a
						// release anywhere else returns it to the preview.
						onGround := v.mapSurfaceCaptures(in.CursorX, in.CursorY) &&
							!v.groundSurfaceCaptures(in.CursorX, in.CursorY)
						var drop GoldDrop
						if onGround {
							drop, onGround = v.goldDropAt(in.CursorX, in.CursorY)
						}
						v.releaseGoldDrag(onGround, drop)
						break
					}
					box, onPane := v.heldItemBox()
					target, inPack := v.packDropIndexAt(in.CursorX, in.CursorY)
					switch {
					case inPack && target != v.dragCandIdx:
						v.invPackMove.owner = v.invSubject.ID
						v.invPackMove.source, v.invPackMove.target = v.dragCandIdx, target
						v.invPackMove.whole, v.invPackMove.pending = v.dragWhole, true
					case onPane && p.In(box) && v.oneSelected():
						v.invEquipRequest = v.dragCandIdx + 1
					case v.mapSurfaceCaptures(in.CursorX, in.CursorY) &&
						!v.groundSurfaceCaptures(in.CursorX, in.CursorY) && v.oneSelected():
						// THE GROUND DROP (1005 round 2, `ITEM-DROP-008`):
						// a release outside every inventory box AND
						// every other HUD surface — groundSurfaceCaptures' own
						// single question — during a mission (this whole
						// function is the mission map's own gesture pipeline;
						// no other screen runs it). worn is false: the origin
						// is a pack ELEMENT, dragCandIdx's own CarriedStacks
						// ordering.
						//
						// `!v.inventoryCaptures(...)` ALONE, THE CHECK THIS REPLACED (round-2
						// adversarial review, tenth pass, unproven observation measured true):
						// a release over the spellbook strip, the minimap or the unit panel
						// during an armed drag reached this arm with inventoryCaptures
						// answering false for it — none of those three is one of
						// inventoryCaptures' own three boxes — and planted a sack at
						// whatever world cell the drawn map showed underneath that HUD chrome.
						dx, dy := v.dropCellAt(in.CursorX, in.CursorY)
						v.raiseGroundDrop(false, v.dragCandIdx, dx, dy)
						v.invDropWhole = v.dragWhole
					}
					// A release back inside the doll box itself but not on the
					// figure — the box's own frame or background — or anywhere
					// else groundSurfaceCaptures still claims, raises neither
					// request: the item returns to its origin exactly as before
					// this story's ground drop existed.
				case dragFromDoll:
					// The book gives a worn item to the pack as the pack bar does
					// (TOWN-774, R2-ENGINE-5670).
					bar, _, inBar := v.packBar()
					switch {
					case inBar && p.In(bar), v.spellbookCaptures(in.CursorX, in.CursorY):
						v.invDollUnequipRequest = v.dragCandIdx + 1
						if place, pointed := v.packInsertIndexAt(in.CursorX, in.CursorY); pointed && p.In(bar) {
							v.invDollUnequipPlace = place + 1
						}
					case v.mapSurfaceCaptures(in.CursorX, in.CursorY) &&
						!v.groundSurfaceCaptures(in.CursorX, in.CursorY) && v.oneSelected():
						// worn is true: the origin is equipment slot
						// dragCandIdx (zero-based, dollHover's own
						// numbering). groundSurfaceCaptures, not
						// inventoryCaptures alone — same fix, same reason, as
						// the pack-origin arm above.
						dx, dy := v.dropCellAt(in.CursorX, in.CursorY)
						v.raiseGroundDrop(true, v.dragCandIdx, dx, dy)
					}
				}
			case v.dragCandKind == dragFromPack && v.invEquipTap:
				// A MATCHING SECOND PRESS BECOMES AN EQUIP ONLY HERE, on
				// release, once it is known not to be a drag (1005 round-2
				// fourth adversarial review). App's map arm advances the world
				// before command every frame. Raising invEquipRequest on the
				// press let that advance remove and reindex the pack before a
				// held second press crossed itemLift; the active drag then kept
				// the old integer and acted again on its new occupant. The
				// release is still required to land on the same pack element,
				// on the doll tap's own match-at-release rule.
				if cell, ok := v.inventoryPackCellAt(in.CursorX, in.CursorY); ok && cell == v.dragCandIdx {
					v.packCellTap(cell)
				}
			}
			v.endDrag()
			v.held = false
		}
		return nil, false
	}

	// The spell book takes its own clicks and hovers, as the inventory does. A
	// press picks or clears its cell, a held button acts on each cell it enters
	// (bookDrag). A release here lowers v.held, or the next one on the map
	// would read as a tap.
	if v.spellbookCaptures(in.CursorX, in.CursorY) {
		v.bookDrag(in)
		if in.SecondaryPressed {
			if idx, ok := v.spellbookEntryAt(in.CursorX, in.CursorY); ok {
				v.toggleAutocastAt(idx, in.Viewer.Ctrl)
			}
		}
		if in.PrimaryPressed {
			if idx, ok := v.spellbookEntryAt(in.CursorX, in.CursorY); ok {
				if entry := v.spellbook[idx]; entry.ItemCast != nil && in.PrimaryDouble && entry.SelfCastable {
					v.clearScrollCast()
					v.readBookScrolls(presentSelected(v.sel, v.entities), entry.Scrolls)
					v.held = false
				} else if scroll := entry.ItemCast; scroll != nil {
					v.pressBookScroll(v.spellbook[idx].ID, *scroll, false)
				} else {
					if v.spellbook[idx].Unavailable {
						return nil, false
					}
					// A SECOND CLICK ON THE SAME ONE CLEARS IT; any other press on the strip
					// — a different row, or the first press since a unit change already
					// cleared it — selects the row it named.
					v.clearArmedCast()
					if entry := v.spellbook[idx]; in.PrimaryDouble && entry.SelfCastable {
						// A double-click casts a self-castable spell on each selected
						// holder, through the order the cast cursor's press makes. A
						// carried scroll of the spell is read instead, for no mana
						// (R2-ENGINE-5803).
						var orders []order
						present := presentSelected(v.sel, v.entities)
						read := v.readBookScrolls(present, entry.Scrolls)
						for _, e := range bookCasters(present, entry.ID) {
							if read[e.ID] {
								continue
							}
							orders = append(orders, order{kind: orderKindCast, entity: e.ID, victim: e.ID, spell: entry.ID})
						}
						v.selectedSpell = 0
						v.held = false
						return orders, len(orders) != 0
					}
					if id := v.spellbook[idx].ID; v.selectedSpell == id {
						v.selectedSpell = 0
					} else {
						v.selectedSpell = id
						v.armBookSpell()
						// The panel's own Cast cell reflects this selection
						// (commandpanel.go's pressCommandPanelCell); armAttack's
						// own reason for clearing the hidden overlay here too.
						v.cmdOverlayHidden = false
					}
				}
			}
		}
		if in.PrimaryReleased {
			v.held = false
		}
		return nil, false
	}

	// The minimap takes the press and centres the view. It comes after the
	// inventory window and the spellbook, which may be drawn over it. A press on
	// it raises minimapGrab until the release: the action runs on the press and
	// on each move, and the gesture never becomes a box-select. A cursor outside
	// the picture centres nothing. v.held is cleared on the swallowed release,
	// or the next release on the map would read as a tap.
	if in.PrimaryPressed && v.minimapCaptures(in.CursorX, in.CursorY) {
		v.minimapGrab = true
		v.minimapActX, v.minimapActY = in.CursorX, in.CursorY
		ords := v.minimapAction(in.CursorX, in.CursorY)
		return ords, len(ords) > 0
	}
	if v.minimapCaptures(in.CursorX, in.CursorY) {
		return v.continueMinimap(in)
	}

	// THE UNIT PANEL SWALLOWS ITS OWN PRESSES TOO (0140). It is the last of the
	// four boxes to be asked, because it is the only one drawn UNDER the other
	// three in the paint order and so must lose the pixel wherever two overlap.
	// panelCaptures' own doc carries why it exists and what it deliberately
	// does not do.
	if v.panelCaptures(in.CursorX, in.CursorY) {
		if in.PrimaryReleased {
			v.held = false
		}
		return nil, false
	}

	if in.PrimaryPressed {
		v.held = true
		v.pressView = image.Pt(v.cam.ViewW, v.cam.ViewH)
		v.pressX, v.pressY = in.CursorX, in.CursorY
		v.dragMoved = 0
		v.dragWinPath.begin(v.winCursorX, v.winCursorY)
	}

	// THE LEFT BUTTON IS THE ONE THAT ACTS, AND IT ACTS ON THE RELEASE
	// (`AI-INPUT-121`). Until this story the map's two buttons were the other
	// way round here: the SECONDARY press issued every order and the primary
	// only ever selected. The decoded physical contract is
	// inactive-down-to-start, active-up-to-act -- left down starts the marquee
	// and stores the origin, left up ends it and is what the handler runs on --
	// so a press that never comes up orders nothing, and the release is the
	// only edge below that can produce an order.
	//
	// THE CURSOR IS TAKEN AT THE RELEASE POINT, not from the viewer's stored
	// hover name (`AI-CLICK-050`: a map click becomes an order by the CURSOR it
	// was made under). Resolving it here from this frame's own coordinates is
	// what keeps a headless drive -- which delivers a press and a release with
	// no hover tick between them -- deciding the same arm a played frame does.
	v.hoverAt(in.CursorX, in.CursorY)
	g := gesture{
		cursor:    v.gestureCursorAt(in.CursorX, in.CursorY),
		hit:       v.hover.hit.subject,
		spell:     v.selectedSpell,
		pointCast: v.bookTargetsPoint(v.selectedSpell),
		unitCast:  v.bookTargetsUnit(v.selectedSpell),
		bodySpell: v.spellNamesBody(v.selectedSpell),
		shift:     v.shiftLatch,
		graze:     v.missionScreen.GrazingBox,
		x:         in.CursorX, y: in.CursorY, px: v.pressX, py: v.pressY,
	}
	if in.PrimaryReleased {
		// finishMarquee has taken a box before this.
		if !v.marqueeBeyond(in.CursorX, in.CursorY) {
			g.tap = v.held
			slop := v.marqueeSlop()
			g.box = v.gestureBox(in.CursorX, in.CursorY)
			g.wide = g.box.Dx() == slop || g.box.Dy() == slop
		}
		v.held = false
	}
	// Read AFTER the release has been accounted for, so the frame a press ends
	// on is not itself "a press in progress".
	g.held = v.held
	// On the edge the click sends nothing and puts the armed order out
	// (R2-ENGINE-1190); a spell chosen in the open book stays.
	if g.tap && onEdge && v.missionMode() != modeNone {
		if v.castOnce && v.spellArmed {
			v.endCastOnce()
		}
		v.spendArmedBox(true, nil)
		return nil, false
	}
	castMoved := g.tap && g.cursor == "move" && v.missionMode() == modeCast && !v.castSightAt(g.x, g.y)
	if g.tap && v.itemCast != nil && g.cursor == "cast" {
		v.releaseItemCast(g.x, g.y)
		return nil, false
	}
	// A click under any other cursor drops a scroll from the pack; one picked in
	// the open book stays, as a spell does (R2-ENGINE-1190).
	if g.tap && v.scrollDropped(true) {
		v.clearScrollCast()
	}

	// Physical structure orders use the hover hit, never the selected fallback.
	if g.tap && g.cursor == "attack" {
		if ref, hit := v.hoverAt(g.x, g.y); hit && ref.Kind == InspectionStructure {
			if s, exists := v.structureState(ref); exists && s.MaxHealth != 0 && int16(s.Health) > 0 {
				g.structure = ref
			}
		}
	}
	if g.tap && g.cursor == "town" {
		if ref, hit := v.hoverAt(g.x, g.y); hit && v.usableStructure(ref) {
			g.structure = ref
		}
	}
	hadUnits := len(presentSelected(v.sel, v.entities)) > 0
	g.walk = v.unitWalk
	selecting := g.tap && (!hadUnits || g.cursor == "select")
	structureHit := selecting && !g.wide && g.hit.Kind == InspectionStructure && v.missionScreen.ShiftStructures
	if selecting && g.shift {
		if g.wide {
			v.shiftStructures(g.box, nil)
		} else if structureHit {
			v.shiftStructures(g.box, &v.hover.hit)
		}
	}
	sel, added, ords, ok := decide(v.sel, v.entities, v.groundCellAt, v.entityPickRect, v.localOwner, g)
	if !structureHit {
		v.sel = sel
	}
	v.endSelection(added, g.shift, g.wide)
	// A plain click that selected no unit selects the structure under it when
	// the class allows (MISSION-065); one that missed everything clears it.
	if selecting && !g.wide && !g.shift && !ok && !structureHit {
		v.selStructure, v.loadedStructures = InspectionSubject{}, nil
		if ref, hit := v.hoverAt(g.x, g.y); hit && !v.missionScreen.ShiftStructures && len(sel) == 0 && v.selectableStructure(ref) {
			v.selStructure = ref
		}
	}

	// A tap spends the arm after decide has read it, whatever it produced: an
	// arm left up by a misfire would turn the next click into an attack.
	if g.tap {
		v.spendArmedOrder()
	}
	// A book spell stays armed for repeated casts; scrolls go through releaseItemCast.
	if ok && len(ords) > 0 && ords[0].spell != 0 {
		if v.castOnce && v.spellArmed {
			v.endCastOnce()
		} else {
			v.armSpell()
		}
	} else if g.tap && g.cursor == "cast" && v.castOnce && v.spellArmed {
		// A click under the cast cursor that issued no cast is the C hook's
		// miscast: the hook is spent like a cast.
		v.endCastOnce()
	}
	// The move a cast arm becomes outside sight clears a key-armed Cast when
	// units are selected; a book-chosen spell stays (AI-1286).
	if castMoved && hadUnits && v.spellArmed && !v.spellNeedsBook {
		v.dropCastKeyArm()
	}

	// THE RIGHT BUTTON CANCELS AND NEVER ORDERS (`AI-INPUT-127`): right up
	// releases capture, a MARKED DRAG performs no cancel, and a click cancels
	// an armed mode or deselects all when no mode is armed. rightPanned is the
	// mark; rightDragIntent in viewer.go raises it and step clears it.
	//
	// THE ORDER OF THE TWO CLAUSES IS THE CLAIM'S OWN and it is not a
	// preference: an armed mode absorbs the cancel, so a player who armed by
	// mistake gets the mode back down without losing the selection he armed it
	// for, and only a right click with nothing armed clears the selection.
	if in.SecondaryReleased && !v.rightPanned {
		v.cancelMapCommand()
	}
	return ords, ok
}

// cancelMapCommand is message 0x405's whole front-end effect
// (`AI-CURSOR-177`, `AI-INPUT-127`). An armed attack, aimed order or selected
// spell absorbs the cancel and leaves the selected units in place; with no
// such mode, the same cancel clears the selection. Both the ordinary map
// right-click and the mission character pane's right-up call this helper, so
// the pane cannot grow a second interpretation of the map message it posts.
func (v *Viewer) cancelMapCommand() {
	if !v.CancelArmed() {
		v.sel, v.loadedStructures = nil, nil
		v.selStructure = InspectionSubject{}
	}
}

// CancelArmed is that command's first half, which a map Inn's opening does too
// (R2-ENGINE-6853). It answers whether an order was armed.
func (v *Viewer) CancelArmed() bool {
	if !v.armed && v.aimed == commandNone && !v.spellCancelable() && v.itemCast == nil {
		return false
	}
	if v.armed || v.aimed != commandNone {
		v.makeWayForOrder()
		v.resumeBookCast()
		return true
	}
	// An armed Cast closes the spell popup whoever opened it (`AI-CURSOR-177`).
	if v.spellArmed && v.hudShown(hudPanelBook) {
		v.toggleHudPanel(hudPanelBook)
	}
	v.dropArmedOrder()
	return true
}

// dropArmedOrder lowers whatever waits for a click on the map: attack, aimed
// order, book spell, scroll and the one-shot Cast. The command panel shows the
// live mode again. Every way out of an armed order, and every order that
// replaces one, goes through it.
func (v *Viewer) dropArmedOrder() {
	v.clearAttackMode()
	v.aimed, v.selectedSpell, v.castOnce = commandNone, 0, false
	v.clearArmedCast()
	v.cmdOverlayHidden = false
}

// makeWayForOrder is dropArmedOrder for an order that takes the place of what
// waited: the spell chosen in the book stays chosen, and a Cast raised by C
// closes the book it opened (AI-1284).
func (v *Viewer) makeWayForOrder() {
	if v.castOnce && v.spellArmed {
		v.endCastOnce()
	}
	chosen := v.selectedSpell
	v.dropArmedOrder()
	v.selectedSpell = chosen
}

// resumeBookCast gives the pointer back to the spell chosen in the book when
// the order that ruled one click is gone. It casts while the book is shown.
func (v *Viewer) resumeBookCast() {
	if v.selectedSpell != 0 {
		v.dropCastKeyArm()
	}
}

// endArmedMode is what Guard and Stand Ground do to the mode that waits for a
// click: no order waits after them (AI-CURSOR-178, R2-ENGINE-1190). A spell
// chosen in an open book stays (DIV-2265).
func (v *Viewer) endArmedMode() {
	if v.armed || v.aimed != commandNone || v.spellCancelable() || v.itemCast != nil {
		v.makeWayForOrder()
		v.resumeBookCast()
	}
}

// spellCancelable: a one-shot Cast arm the right click absorbs (DIV-2265).
func (v *Viewer) spellCancelable() bool {
	return v.spellArmed && !v.spellNeedsBook
}

// armAttack is the arming key's whole effect: it raises the attack mode over a
// selection that may attack. A second press leaves it up (AI-PANEL-123,
// R2-ENGINE-1179); the right click and the next click on the map lower it.
//
// It is UNEXPORTED, which is the mechanism rather than a convention:
// cmd/mapview is another package and cannot call it, so the standalone
// viewer gaining no attack mode is Go's export rule.
func (v *Viewer) armAttack() {
	// A press on the panel's margin hides the lit cell; any press of the order
	// shows it again.
	v.cmdOverlayHidden = false
	if v.armed || !v.canArmAttack() {
		return
	}
	v.makeWayForOrder()
	v.armed = true
}

// armCommand is the aimed-order keys' whole effect: it raises the named order
// and lowers every other armed mode. Pressing the armed order's own key again
// leaves it armed, as armAttack's does; another order's replaces it.
//
// No mode rises with no selection, a foreign primary or a structure
// (AI-PANEL-060, MENU-054, MENU-270, R2-ENGINE-1178), armAttack's own test.
func (v *Viewer) armCommand(command uint8) {
	if !v.commandPanelActive() {
		return
	}
	v.makeWayForOrder()
	v.aimed = command
}

// aimedOrder is which aimed order is armed, and it is the one question every
// reader asks — the readout's row and the gesture alike.
func (v *Viewer) aimedOrder() uint8 { return v.aimed }

// setAttackHeld adopts this tick's modifier level.
//
// IT ASSIGNS RATHER THAN LATCHES, which is the whole of "it is a level": a tick
// with the modifier up lowers the mode with no press and no second key, and the
// next tick with it down raises it again. Nothing is remembered between ticks
// except by the modifier still being held.
//
// It is UNGATED — no selection, no owner, no class — because the surface it
// reconstructs consults none of them. The gate lives on armAttack, which is the
// other surface, and this function deliberately does not call it.
//
// It is unexported for armAttack's own reason: cmd/mapview is another package
// and cannot reach it, so the standalone viewer gaining no attack mode is Go's
// export rule rather than a rule someone keeps.
func (v *Viewer) setAttackHeld(held bool) { v.attackHeld = held }

// clearAttackMode lowers BOTH writers at once.
//
// It exists because the two events that take the mode away — the window losing
// focus and a popup standing over the map — take it away whole, and a caller
// that lowered one of the two would leave a mode up that the player has no way
// to see the reason for. One function, two assignments, and no caller has to
// know there are two fields.
func (v *Viewer) clearAttackMode() {
	ruled := v.armed
	v.armed, v.attackHeld = false, false
	if ruled {
		v.resumeBookCast()
	}
}

// attackMode is whether an attack is armed, by EITHER surface, and it is the
// one question every reader asks.
//
// Two writers and one predicate is what keeps the press, the pointer, the marker
// and the readout from being able to disagree about which mode is up. The
// difference between the surfaces is entirely in how each field comes to be set
// — a gated toggle spent by a press, and an ungated level held by a key — and
// nothing downstream of this line can tell which one raised it.
func (v *Viewer) attackMode() bool { return v.armed || v.attackHeld }

// SetLocalOwner adopts which roster slot the local participant holds: the other
// half of the arming gate's comparison. Zero is none established, and the gate
// is then open.
func (v *Viewer) SetLocalOwner(owner uint32) { v.localOwner = owner; v.hover.valid = false }

// SetSharedSight pushes the question of whether an owner shares his sight with
// the local participant. Nil shares none.
func (v *Viewer) SetSharedSight(fn func(owner uint32) bool) { v.sightShared = fn }

// LocalOwner is the slot last pushed.
func (v *Viewer) LocalOwner() uint32 { return v.localOwner }

// AttackArmed reports whether an attack is armed, mirroring EntityMarkers'
// shape and reason: the state is observable without opening a window, and a
// front-end that silently armed nothing is otherwise indistinguishable from one
// that armed.
//
// It answers the PREDICATE and not the key's field, so an observer outside
// this package sees the one mode the press, the pointer and the marker all
// read, and cannot come to believe there are two.
func (v *Viewer) AttackArmed() bool { return v.attackMode() }

func (v *Viewer) continueMinimap(in appInput) ([]order, bool) {
	var ords []order
	// Only held moves repeat. A new position on left-up is not a drag
	// and must not replace the last protected actor (AI-MINIMAP-124).
	if v.minimapGrab && in.Viewer.PrimaryDown && (in.CursorX != v.minimapActX || in.CursorY != v.minimapActY) {
		v.minimapActX, v.minimapActY = in.CursorX, in.CursorY
		ords = v.minimapAction(in.CursorX, in.CursorY)
	}
	// THE RIGHT BUTTON CENTRES THE CAMERA HERE and does not pan by delta
	// (`AI-MINIMAP-124`); `step`'s own right-drag branch drops its delta
	// over this widget for the same reason. It runs BELOW the left arm
	// above, which is the claim's own both-buttons rule: with
	// `MK_LBUTTON|MK_RBUTTON` the handler tests the left bit first,
	// executes the left action and returns, so no right-camera pan occurs.
	if in.Viewer.SecondaryDown && len(ords) == 0 && !v.minimapGrab {
		v.CenterOnMinimapPixel(in.CursorX, in.CursorY)
	}
	if in.PrimaryReleased {
		// Left up only clears a special cursor (`AI-MINIMAP-124`); it
		// issues nothing and it is not a click here.
		v.minimapGrab = false
		v.held = false
	}
	return ords, len(ords) > 0
}
