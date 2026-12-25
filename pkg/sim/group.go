package sim

import "againrom/pkg/intmath"

// A GROUP ORDER: one order over a set of entities.
//
// Every order this package had before named one entity, and a selection sent to
// one cell was that many separate orders that happened to agree. That is not
// what is being reconstructed: a player order there builds a group out of the
// selection and issues to it, and what the group knows about itself — where its
// members stand relative to one another, and which of them is slowest — is read
// exactly once, at the order, and reaches every member.
//
// So a group order here is a SET OF COMMANDS sharing a tag, gathered inside one
// advance and applied once. The tag is a correlation key for that advance and is
// stored nowhere: no world field, no byte-form field, nothing in the digest. A
// world cannot be asked which groups it holds, because it holds none — what
// survives an order is the per-member state the order wrote, and nothing else.

// clampArea names the cells an ordered cell is brought into: the whole map for
// a Group's commanded cell and a patrol's tail, the playable cells for a
// member's place.
type clampArea uint8

const (
	mapCells clampArea = iota
	playableCells
)

// clamp is (x, y) brought into area of b, per axis independently.
//
// The destination of every member of a group order goes through playableCells,
// on BOTH arms: the routine that issues one member's destination clamps into
// the map's playable rectangle whether or not a formation offset moved it
// (MOVE-216, R2-ENGINE-2311).
func (b Bounds) clamp(x, y int32, area clampArea) (int32, int32) {
	return clampAxis(x, b.Width, area), clampAxis(y, b.Height, area)
}

// clampAxis is one axis of the clamp above. A playable axis is one byte, so a
// sum past either end wraps, and the byte is clamped into 8..extent-9. The map,
// and an extent with no playable cell, which no shipped map has, clamp into
// [0, extent-1], zero when the extent names no cell; an extent wider than a
// byte does not wrap.
func clampAxis(v, extent int32, area clampArea) int32 {
	if area == playableCells && extent >= 17 {
		return clampPlayable(int64(byteAxis(v, extent)), int64(extent))
	}
	if v < 0 || extent <= 0 {
		return 0
	}
	if v > extent-1 {
		return extent - 1
	}
	return v
}

// byteAxis is the low byte of v, which is what an axis of the original holds;
// an extent wider than a byte keeps v whole.
func byteAxis(v, extent int32) int32 {
	if extent > 256 {
		return v
	}
	return int32(uint8(v))
}

// formationSpread is how far a member may stand from its group's centroid, in
// whole cells and by Chebyshev distance, for the group to be in formation. One
// member past it takes the WHOLE GROUP out of formation, which is why the test
// that computes it does not stop at the first member it likes.
//
// It is a compile-time constant in the original too — carried by no shipped
// file, so lifting it changes no file's bytes — and it lives on the AI manager
// rather than on the world, which is a distinction with nothing here to hang it
// from. What it means is measurable: two members four cells apart are in
// formation and five cells apart are not.
const formationSpread = 2

// groupSpeedInit is the running minimum's starting value in the original's own
// per-member loop, and it is a BOUND rather than a sentinel: a group all of
// whose members are faster than it keeps it, so no group term can exceed 249.
//
// It is a customisation limit and it is written here rather than smoothed away.
// The shipped speed column runs 8 to 35, sixteen times inside it.
const groupSpeedInit = 250

// groupOrder applies the one order that begins at cmds[first], and marks every
// command it consumed.
//
// MEMBERSHIP is every command of this kind in cmds carrying the same tag, in
// slice order, resolved to the entities the world still holds that are ALIVE,
// each counted once. An unlisted first unit ends the order and any other unit
// that takes none is skipped (orderMembers); a duplicate naming is taken once
// so that it moves neither the centroid's divisor nor the minimum.
//
// The ORDERED CELL is the first command's, and no other member's coordinates are
// read. A group order carries one destination — the cell the player clicked —
// and where each member goes from there is this file's business, not the
// caller's; reading each command's own cell would let a caller hand in an order
// no click could produce and get a formation computed against it.
//
// THE WRITE IS commandGroup, taking every member out of whatever group it
// stood in and putting all of them into ONE fresh command group, then the
// kind's own issuer over the same members and the same cell.
//
// What the kind decides is only the WRITE at the foot: which order byte the
// fresh group is held at, whether the formation distribution runs, whether the
// members' posts are anchored, and whether they are handed to the actor layer
// instead of being decided for.
//
// MEMBERSHIP IS BY KIND AND TAG TOGETHER. A stance press and a move press in
// one advance carry their own tags already, but a tag is a small counter and
// the kinds are what keep two orders of different sorts from ever merging on
// one.
func (w *World) groupOrder(cmds []Command, first int, runs *orderRuns) {
	kind, tag := cmds[first].Kind, cmds[first].Group

	// No unit state or effect drops a member: a fighting, casting or petrified
	// one is still addressed, and the centroid, the formation and the rate below
	// are computed over the set the player addressed (AI-1017, R2-ENGINE-2310).
	members, ok := w.orderMembers(cmds, first, runs, func(c Command) bool {
		return c.Kind == kind && c.Group == tag
	})
	if !ok {
		return
	}
	if kind == KindGroupRetreat {
		w.commandRetreat(members)
		return
	}
	ordered := cell{x: cmds[first].X, y: cmds[first].Y}
	if kind == KindGroupStance && !w.stanceAdmitted(ordered.x) {
		return
	}
	if kind == KindGroupDefend {
		w.commandDefend(members, EntityID(uint32(ordered.x)))
		return
	}
	for _, i := range members {
		w.cancelScroll(i)
		w.dropCastApproach(i)
	}
	switch kind {
	case KindGroupMoveTo:
		w.commandGroup(members, orderMove, ordered)
		w.walkAtStateOne(members)
		w.issueGroupDestination(members, ordered)
	case KindGroupSwarmTo:
		w.commandGroup(members, orderSwarm2, ordered)
		w.walkAtStateOne(members)
		w.issueGroupDestination(members, ordered)
	case KindGroupStance:
		w.commandStance(members, ordered.x)
	case KindGroupPatrolTo:
		w.commandPatrol(members, ordered)
	}
}

// isGroupKind reports whether a command kind is one of the four the group
// arm takes. It is a function and not a set literal at the call site so that
// the four kinds and the switch at groupOrder's foot are read together: a
// kind admitted here with no arm there would consume its commands and change
// nothing, which is a silent drop rather than an unimplemented order.
func isGroupKind(kind uint8) bool {
	switch kind {
	case KindGroupMoveTo, KindGroupSwarmTo, KindGroupStance, KindGroupPatrolTo, KindGroupDefend, KindGroupRetreat:
		return true
	}
	return false
}

// stanceAdmitted reports a stance order this World's game has: Guard and Stand
// Ground in both games, L's order in the second.
func (w *World) stanceAdmitted(order int32) bool {
	return order == OrderGuard || order == OrderStandGround || order == OrderSupport && w.game.orders.supportOrder
}

func (w *World) commandStance(members []int, order int32) {
	if !w.stanceAdmitted(order) {
		return
	}
	defer func() {
		for _, i := range members {
			w.syncSavedPost(i)
		}
	}()
	w.commandGroup(members, uint8(order), cell{})
	for _, mi := range members {
		w.latchPost(mi)
	}
	switch order {
	case OrderGuard:
		// The player's Guard and the script's are one setter: a walk ends
		// with the step under way (AI-831, R2-ENGINE-2191).
		w.standScriptedMembers(members, scriptDwell)
	case OrderStandGround:
		w.commandStandGround(members)
	case OrderSupport:
		w.commandSupport(members)
	}
}

func (w *World) commandPatrol(members []int, ordered cell) {
	w.commandSavedGroup(members, 0, ordered)
	w.setSavedPatrol(members, ordered)
}

// issueGroupDestination is the distribution itself, lifted out of groupOrder
// so the player's own group move and the script's Move and Swarm 2 setters
// share one body rather than three drifting copies of it: the formation gate
// on the members' spread about their centroid, each member offset by its own
// displacement from it when in formation and sent to the bare cell when not,
// the rate term from the slowest member on the formation arm alone, every
// destination clamped into the map and every fight ended.
//
// It writes NO group order: the law's own scenario command has nothing here
// to allocate and the player path leaves the placed group's order untouched
// on the same grounds (D-3), so a caller that wants one written writes it
// itself, beside the call — which is what the script's two setters do.
//
// An order with no member does nothing at all, and needs no guard beyond the
// loops below running zero times: the centroid is never asked for, because
// the divisor it would need is the member count.
func (w *World) issueGroupDestination(members []int, ordered cell) {
	var g *SavedGroup
	if members != nil && w.hasSavedFormations() {
		// The ordinary-command prologue has already created this exact Group.
		g = w.savedFormationGroup(members)
	}
	w.issueSavedGroupDestination(g, members, ordered)
}

func (w *World) issueSavedGroupDestination(g *SavedGroup, members []int, ordered cell) {
	defer func() {
		for _, i := range members {
			w.syncSavedDestination(i)
		}
	}()
	if len(members) == 0 {
		return
	}
	cx, cy := w.groupCentroid(members, subCellMean)

	// ONE FLAG, COMPUTED ONCE, read at exactly two places below. It is the whole
	// of why the distribution and the rate term are one story: they are two
	// effects of one decision, and a build that computed either without the
	// other would have a behaviour the thing being reconstructed does not.
	//
	// AI-FORMOWNER-314 follows Group+44, even when its members were stamped
	// with the enclosing Player. Null/unknown ownership has no fallback.
	mode := w.FormationMode(w.entities[members[0]].Owner)
	if w.hasSavedFormations() {
		var found bool
		mode, found = w.savedGroupFormation(g)
		if !found {
			return
		}
	}
	if held := w.savedGroupFor(w.entities[members[0]].ID); held != nil && mode != 0 {
		setGroupWords(w, held, members, rowFormationCentre, groupValues{})
	}
	formation := w.modeInFormation(mode, members, cx, cy)

	var term uint8
	if formation {
		term = groupMinSpeed(w.entities, members)
	}

	for _, i := range members {
		e := &w.entities[i]
		if escortState(e.ActorState) {
			w.clearEscort(i)
		}
		// EVERY GROUP ORDER ALLOCATES A FRESH GROUP, whose rate term is zero
		// until the formation arm sets one. So the zeroing is unconditional and
		// stands before the arms rather than inside the one that does not set a
		// term — an order that leaves the group out of formation leaves every
		// member with no term, which is the same statement.
		e.clearGroupSpeed()
		// AND IT ENDS THE FIGHT THIS MEMBER WAS IN BETWEEN CYCLES, by the rule the
		// plain move arm follows: walking and attacking are one state, so a member
		// sent somewhere holds a destination and no victim, except behind a loaded
		// cycle (MOVE-FORM-036, MOVE-GATE-035; DIV-1563).
		e.clearAttackBetweenCycles()

		x, y := ordered.x, ordered.y
		if formation {
			// THE DISTRIBUTION: the ordered cell offset by this member's own
			// displacement from the centroid, so the shape the player selected
			// is the shape that is sent.
			//
			// The sum is one byte, so its sign extension never shows: the clamp
			// below reads its low byte alone (MOVE-216, R2-ENGINE-2311).
			x += formationOffset(e.X - cx)
			y += formationOffset(e.Y - cy)
			o := w.ensureSavedOrder(i)
			o.setFormationOffset(e.X-cx, e.Y-cy)
			w.noteCommandOffset(e.ID, o.Raw[0x24:0x28])
			e.GroupSpeed = term
			if g := w.savedGroupFor(e.ID); g != nil {
				// A formation order writes its Group's rate byte (MOVE-GATE-035).
				setGroupWords(w, g, nil, rowSpeed, groupValues{speed: term})
			}
		}
		tx, ty := w.bounds.clamp(x, y, playableCells)
		if !e.Alive() {
			// Only the order of a fallen member takes the cell (scriptOrdered).
			o := w.ensureSavedOrder(i)
			o.setDestination(packedCell(tx, ty))
			o.Raw[8] = 1
			continue
		}
		// Same rule and same reason as the plain move writer in step.go
		// (R3-C1, round3-review.md): a stored route must end at the
		// entity's target or be empty, and this write can move the target
		// without the walk rebuilding the route on this tick for a member a
		// book cast owns or one still paying transit. Drop the stale route
		// here rather than leave a mismatch the byte form refuses.
		if !e.HasTarget || tx != e.TargetX || ty != e.TargetY {
			w.routes[i] = nil
		}
		w.cancelTurnForTargetChange(i, tx, ty)
		e.TargetX, e.TargetY = tx, ty
		e.HasTarget = true
	}
}

func (w *World) commandFloor() uint32 {
	floor := uint32(1)
	if w.script == nil {
		return floor
	}
	for _, c := range w.script.checks {
		if c.HasGroup {
			if above := commandFloorAbove(c.Group); above > floor {
				floor = above
			}
		}
	}
	for _, in := range w.script.instants {
		if in.HasGroup {
			if above := commandFloorAbove(in.Group); above > floor {
				floor = above
			}
		}
	}
	return floor
}

func commandFloorAbove(group uint32) uint32 {
	if group == ^uint32(0) {
		return group
	}
	return group + 1
}

func (w *World) commandGroup(members []int, order uint8, ordered cell) {
	for _, i := range members {
		w.cancelStructureUse(w.entities[i].ID)
		w.noteActorMotionOrder(w.entities[i].ID)
	}
	w.commandSavedGroup(members, order, ordered)
}

// formationOffset is one axis of a member's displacement from its group's
// centroid as the order carries it: stored as a 16-bit field and read back as a
// byte. The consumer adds it in one byte, so its extension is never visible.
func formationOffset(delta int32) int32 { return int32(int8(int16(delta))) }

// centroidRule names which of the original's centre bodies groupCentroid
// runs: the guard issue's sub-cell mean, live Guard's whole-cell mean, or the
// stance setter's fine mean.
type centroidRule uint8

const (
	subCellMean centroidRule = iota
	wholeCells
	fineSubCells
)

// centre is the cell a Group's geometry stores for the mean groupCentroid
// answered under r: the fine mean's whole cells, else each axis's low byte.
func (r centroidRule) centre(x, y int32) cell {
	if r == fineSubCells {
		return cell{x: int32(uint16(x) >> 8), y: int32(uint16(y) >> 8)}
	}
	return cell{x: int32(uint8(x)), y: int32(uint8(y))}
}

// groupCentroid is the group's centre cell, per axis, over the members named.
//
// It is computed in sub-cell units over each member's own drawn point, so a
// member between two cells adds its fraction and a resting one its cell's
// centre (MOVE-217, R2-ENGINE-2312). The sum is divided by the count's low
// byte, zero for a zero byte, and shifted to whole cells. Both divisions floor,
// which is the original's unsigned divide over every position it can hold.
//
// wholeCells is live Guard's own body instead (AI-739): it sums the members'
// cell bytes with no fraction, in 16 bits, and divides by the count's low byte.
// The caller tests that byte for zero first. fineSubCells is the stance
// setter's (AI-450): the same sub-cell mean, kept as a 16-bit word.
func groupCentroid(ents []Entity, members []int, rule centroidRule) (int32, int32) {
	return (&World{entities: ents}).groupCentroid(members, rule)
}

func (w *World) groupCentroid(members []int, rule centroidRule) (int32, int32) {
	ents, count := w.entities, len(members)
	if rule == wholeCells {
		var sx, sy uint16
		for _, i := range members {
			sx += uint16(ents[i].X)
			sy += uint16(ents[i].Y)
		}
		n := uint16(uint8(count))
		return int32(sx / n), int32(sy / n)
	}
	var sx, sy int64
	for _, i := range members {
		x, y := w.savedProjectileTargetPoint(ents[i])
		sx, sy = sx+int64(x), sy+int64(y)
	}
	n := int64(uint8(count))
	if n == 0 {
		return 0, 0
	}
	if rule == fineSubCells {
		return int32(uint16(sx / n)), int32(uint16(sy / n))
	}
	return int32(floorDiv(floorDiv(sx, n), subCell)), int32(floorDiv(floorDiv(sy, n), subCell))
}

// floorDiv is a/b rounded toward negative infinity, for a positive b. Go's own
// division truncates toward zero, and the two differ exactly where a is
// negative — which is where the centroid's own arithmetic would otherwise stop
// agreeing with an unsigned shift.
func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && a < 0 {
		q--
	}
	return q
}

// inFormation reports whether the group is in formation: no member standing
// further from the centroid than formationSpread, by Chebyshev distance in whole
// cells.
//
// ONE MEMBER OVER THE LINE TAKES THE WHOLE GROUP OUT, which is why the answer is
// a property of the group and not of each member — a straggler does not walk to
// the ordered cell while its companions keep their shape; nobody keeps their
// shape.
//
// The differences are taken in int64: two members at opposite ends of the
// coordinate range are a difference no int32 holds, and a wrap there would read
// as a tight formation.
func inFormation(ents []Entity, members []int, cx, cy int32) bool {
	for _, i := range members {
		dx, dy := intmath.Abs(int64(ents[i].X)-int64(cx)), intmath.Abs(int64(ents[i].Y)-int64(cy))
		if dx > dy {
			dy = dx
		}
		if dy > formationSpread {
			return false
		}
	}
	return true
}

// groupMinSpeed is the rate term a formation order stores: the minimum over the
// members of the speed each would move at alone (aloneSpeed, which carries its
// own overload penalty), in the original's own widths.
//
// The loop is written out rather than replaced by a plain minimum because the
// two narrowings are real and are customisation limits, not noise. The running
// value is a BYTE starting at groupSpeedInit, and each comparison is against
// that byte zero-extended; the member's speed is compared as a SIGNED 16-BIT
// value — the width of the class field it comes from — and stored as that
// value's LOW BYTE. So a group of members all faster than groupSpeedInit keeps
// it, and a class speed past a byte folds onto its low half. Both are far
// outside the shipped speed column and both are reachable by customising it.
func groupMinSpeed(ents []Entity, members []int) uint8 {
	min := uint8(groupSpeedInit)
	for _, i := range members {
		if speed := int16(aloneSpeed(ents[i])); speed < int16(min) {
			min = uint8(speed)
		}
	}
	return min
}

// containsIndex reports whether is holds i. It is a scan and not a set, because
// a group is the units a player has selected: the walk costs nothing at that
// size, and a map here would put Go's randomised iteration order on a path that
// touches a world.
func containsIndex(is []int, i int) bool {
	for _, k := range is {
		if k == i {
			return true
		}
	}
	return false
}
