package sim

// creatureAim is where a slot-drawn spell is aimed. Each of the 28 spell ids
// has one arm in the original's selector, and the arm fixes the target
// (MAGIC-237, MAGIC-238).
type creatureAim uint8

const (
	creatureAimNone       creatureAim = iota // Fire Sacrifice, Control Spirit: no order
	creatureAimVictim                        // a cast at the engage victim
	creatureAimCaster                        // a cast at the caster itself
	creatureAimVictimCell                    // a cast at the victim's cell
	creatureAimStepCell                      // a cast at the cell one step toward the victim
	creatureAimScanCell                      // a cast at the first open cell around the victim
)

// creatureAimProfile is a game's creature slot-cast aim: the aim of each key,
// what the key is, and the planner's gates around the aim. The zero value is
// the first game's.
type creatureAimProfile struct {
	// aims: the aim of each drawn id, the key itself, with no Spells column
	// read (R2-ENGINE-653). Without it the key is the drawn row's first-game
	// arm, whose aim is its spell-arm row's.
	aims []creatureAim
	// scanBeyond: a scan aim casts only when caster and victim stand more
	// than this many cells apart (R2-ENGINE-651, R2-ENGINE-654).
	scanBeyond int64
	// yieldNests: the offensive choice's Mind yield runs a nested planner
	// level on the same victim before it hands the pass back (R2-ENGINE-3585).
	yieldNests  bool
	absent      absentVictimRule
	scanMasks   [3]byte
	stepOffsets *[8][2]int32
	stepEdge    stepEdgeRule
}

// absentVictimRule selects whether a victim off the map skips the creature
// spell draw.
type absentVictimRule uint8

const (
	absentVictimDraws absentVictimRule = iota
	absentVictimSkips
)

// absentVictimRow holds the skip test of an absentVictimRule.
type absentVictimRow struct {
	skipsDraw func(offMap bool) bool
}

var absentVictimRules = [...]absentVictimRow{
	absentVictimDraws: {skipsDraw: func(bool) bool { return false }},
	absentVictimSkips: {skipsDraw: func(offMap bool) bool { return offMap }},
}

var firstGameCreatureAim = creatureAimProfile{}

var secondGameCreatureAim = creatureAimProfile{aims: secondCreatureAims[:], scanBeyond: 2, yieldNests: true,
	absent: absentVictimSkips, scanMasks: secondMoveKindMasks, stepOffsets: &stepOf, stepEdge: stepPacksKey}

// SecondGameMoveKindMasks are the block masks of the second game's move kinds
// 1, 2 and 3; its creature-aim profile holds this one table.
func SecondGameMoveKindMasks() [3]uint8 { return secondMoveKindMasks }

var secondMoveKindMasks = [3]byte{0x41, 0x44, 0x82}

func (p *creatureAimProfile) byArm() bool { return p.aims == nil }

func (p *creatureAimProfile) aimOf(key uint32) creatureAim {
	switch {
	case p.byArm() && key <= 0xffff:
		return spellArmOf(uint16(key)).creatureAim
	case !p.byArm() && key < uint32(len(p.aims)):
		return p.aims[key]
	}
	return creatureAimNone
}

// creatureAimOf is the first game's aim by arm: seven arms at the victim,
// nine at the caster, eight at the victim's cell, Acid Stream and Teleport
// at the cell next to the caster, and two at nothing. None is aimed at an
// ally.
func creatureAimOf(id uint32) creatureAim { return firstGameCreatureAim.aimOf(id) }

// secondCreatureAims is the second game's 29 cells by id; 22 aims at nothing
// (R2-ENGINE-653).
var secondCreatureAims = [...]creatureAim{
	1: creatureAimVictim, 5: creatureAimVictim, 10: creatureAimVictim, 11: creatureAimVictim, 16: creatureAimVictim,
	18: creatureAimVictim, 26: creatureAimVictim, 28: creatureAimVictim, 29: creatureAimVictim,
	4: creatureAimCaster, 8: creatureAimCaster, 12: creatureAimCaster, 13: creatureAimCaster, 19: creatureAimCaster,
	20: creatureAimCaster, 21: creatureAimCaster, 24: creatureAimCaster, 25: creatureAimCaster, 27: creatureAimCaster,
	2: creatureAimVictimCell, 3: creatureAimVictimCell, 6: creatureAimVictimCell, 7: creatureAimVictimCell,
	14: creatureAimVictimCell, 15: creatureAimVictimCell, 17: creatureAimVictimCell,
	9: creatureAimStepCell, 23: creatureAimScanCell,
}

// creatureAim is the aim of a drawn id in the world's game. By arm, a row
// takes its arm's aim and an id with no row its own.
func (w *World) creatureAim(id uint32) creatureAim {
	p := &w.game.creatureAim
	if !p.byArm() {
		return p.aimOf(id)
	}
	if rule, ok := w.findSpell(id); ok {
		return p.aimOf(uint32(rule.arm()))
	}
	return p.aimOf(id)
}

// creatureScanCell is the first cell of the 3 by 3 around the victim, rows
// outer and columns inner. The profile selects terrain or P2 mask admission;
// packed cell zero means no cell (R2-ENGINE-654, R2-ENGINE-809).
func (w *World) creatureScanCell(caster, victim Entity) (int32, int32, bool) {
	if (cell{x: caster.X, y: caster.Y}).chebyshevTo(cell{x: victim.X, y: victim.Y}) <= w.game.creatureAim.scanBeyond {
		return 0, 0, false
	}
	for y := victim.Y - 1; y <= victim.Y+1; y++ {
		for x := victim.X - 1; x <= victim.X+1; x++ {
			if w.terrainOpenFootprint(caster, x, y, w.game.creatureAim.scanMasks[caster.Domain]) {
				return x, y, x != 0 || y != 0
			}
		}
	}
	return 0, 0, false
}

// creatureKeepsPick is the planner's pick gate: a pick aimed by the scan is
// dropped at or within the profile's distance, and a pick aimed at a caster
// its arm spares (autoCastArmAdmits) is dropped. The engage follows a drop
// as it follows a draw that selects nothing.
func (w *World) creatureKeepsPick(i int, victim EntityID, id uint32) bool {
	vi := indexOfEntity(w.entities, victim)
	if id == 0 || vi < 0 {
		return id != 0
	}
	c, v := w.entities[i], w.entities[vi]
	switch w.creatureAim(id) {
	case creatureAimScanCell:
		return (cell{x: c.X, y: c.Y}).chebyshevTo(cell{x: v.X, y: v.Y}) > w.game.creatureAim.scanBeyond
	case creatureAimCaster:
		return id > 0xffff || w.autoCastArmAdmits(w.spellArm(uint16(id)), c)
	}
	return true
}

// creatureStepCell is the cell one step from the caster toward the victim,
// along the centre heading. The profile supplies offsets and edge packing;
// the first game adds each component in 8 bits with no clamp (MAGIC-238,
// MAGIC-714), and the second packs the cell into its 16-bit key
// (R2-ENGINE-810).
func (w *World) creatureStepCell(caster, victim Entity) (int32, int32) {
	p := w.game.creatureAim
	offsets := p.stepOffsets
	if offsets == nil {
		offsets = &stepOf
	}
	step := offsets[w.headingBetween(caster, victim)>>5]
	return stepEdges[p.stepEdge](w, caster.X+step[0], caster.Y+step[1])
}

// stepEdgeRule is how the creature step treats a cell past the map edge.
type stepEdgeRule uint8

const (
	stepWrapsBytes stepEdgeRule = iota
	stepPacksKey
)

// stepEdges: the first game adds each component in 8 bits and wraps; the
// second packs the cell into its 16-bit key and reads it back.
var stepEdges = [...]func(w *World, x, y int32) (int32, int32){
	stepWrapsBytes: func(_ *World, x, y int32) (int32, int32) {
		return int32(uint8(x)), int32(uint8(y))
	},
	stepPacksKey: func(_ *World, x, y int32) (int32, int32) { return keyCell(uint16(y<<8 | x)) },
}

// creatureAimOperands resolves a drawn spell's arm against the caster and the
// engage victim: the target actor, or the cell for a cast at a cell.
func (w *World) creatureAimOperands(i int, victim EntityID, id uint32) (target EntityID, x, y int32, atCell, ok bool) {
	caster := w.entities[i]
	vi := indexOfEntity(w.entities, victim)
	if vi < 0 {
		return 0, 0, 0, false, false
	}
	v := w.entities[vi]
	switch w.creatureAim(id) {
	case creatureAimVictim:
		return victim, v.X, v.Y, false, true
	case creatureAimCaster:
		return caster.ID, caster.X, caster.Y, false, true
	case creatureAimVictimCell:
		return 0, v.X, v.Y, true, true
	case creatureAimStepCell:
		x, y = w.creatureStepCell(caster, v)
		return 0, x, y, true, true
	case creatureAimScanCell:
		x, y, ok = w.creatureScanCell(caster, v)
		return 0, x, y, true, ok
	}
	return 0, 0, 0, false, false
}

// creatureEngageCast is the spell arm of the engage routine for a creature
// whose class carries a spellbook. The draw runs on every pass, whether or not
// the creature's own cast is pending (AI-376). A draw that selects a spell
// replaces the creature's order with a cast aimed by the spell's arm and kept
// armed (MAGIC-240); a draw that selects none lets the ordinary engage replace
// it. A cast out of range walks toward the victim and stays armed until it is
// in range (MAGIC-239), and one drawn during a loaded strike waits for the
// strike to end; a cast the engine refuses for any other reason leaves
// the pass to the ordinary engage (DIV-1725). The profile's gates stop it in
// the second game's order (R2-ENGINE-655). The result reports whether the
// selection took the pass.
func (w *World) creatureEngageCast(i int, victim EntityID) bool {
	e := w.entities[i]
	if e.Owner == 0 || w.suppressedAcquirer(e) || !e.Alive() {
		return false
	}
	if !e.hasCreatureSpells() {
		return w.mageEngageCast(i, victim)
	}
	id, drew := w.creatureSlotDraw(i, victim)
	if !drew {
		return true
	}
	w.engageDrew = append(w.engageDrew, e.ID)
	r := castRequest{issuer: castCreature, caster: i, spell: id, aim: castAim{victim: victim}}
	if w.castOwned(r) {
		return false
	}
	if id == 0 {
		w.dropCastApproach(i)
		return w.mageEngageCast(i, victim)
	}
	if !knowsSpell(e, id) || w.creatureAim(id) == creatureAimNone {
		return true
	}
	target, x, y, atCell, ok := w.creatureAimOperands(i, victim, id)
	if !ok {
		// A scan with no cell ends the call with no attack (R2-ENGINE-655).
		return indexOfEntity(w.entities, victim) >= 0
	}
	w.dropCastApproach(i)
	r.aim = castAim{target: target, x: x, y: y, atCell: atCell, victim: victim}
	refusal := w.castRefusal(r, false)
	if refusal == "" {
		return w.startEngageCast(i, victim, target, x, y, atCell, id)
	}
	if w.castStrikeWaits(r, refusal) {
		return w.armCreatureCast(i, victim, target, x, y, atCell, id)
	}
	if !isRangeRefusal(refusal) || w.castRefusal(r, true) != "" {
		return false
	}
	return w.armCreatureCast(i, victim, target, x, y, atCell, id)
}

// creatureSlotDraw is the slot half of a planner level: no draw for a victim
// the profile skips, else every slot drawn and the kept pick, or 0.
func (w *World) creatureSlotDraw(i int, victim EntityID) (uint32, bool) {
	if vi := indexOfEntity(w.entities, victim); vi >= 0 && absentVictimRules[w.game.creatureAim.absent].skipsDraw(w.entities[vi].OffMap) {
		return 0, false
	}
	id := w.creatureSpellPick(w.entities[i])
	if !w.creatureKeepsPick(i, victim, id) {
		id = 0
	}
	return id, true
}

// plannerLevelDraws is a nested level of the planner creatureEngageCast is:
// its slot draw and, with no pick, the offensive choice's draws on the same
// victim. It stores no order; the level that called it stores its own over
// whatever this level prepared (R2-ENGINE-3585).
func (w *World) plannerLevelDraws(i int, victim EntityID) {
	if w.entities[i].hasCreatureSpells() {
		if id, drew := w.creatureSlotDraw(i, victim); !drew || id != 0 {
			return
		}
	}
	w.offensiveChoice(i, victim)
}

// crossingDefersCast reports a caster still crossing into a cell: both games'
// executors run a step in progress to the next cell centre before they read
// the cast order (AI-350, AI-352, MAGIC-239, R2-ENGINE-546, R2-ENGINE-560).
func (w *World) crossingDefersCast(i int) bool {
	return w.entities[i].Transit > 0
}

// startEngageCast begins an engage-drawn cast that admission accepts. A caster
// whose crossing defers the cast arms it instead and walks the crossing out;
// stepBookCasts starts the armed cast at the cell centre.
func (w *World) startEngageCast(i int, victim, target EntityID, x, y int32, atCell bool, id uint32) bool {
	if w.crossingDefersCast(i) {
		return w.armCreatureCast(i, victim, target, x, y, atCell, id)
	}
	w.standForCreatureCast(i)
	if atCell {
		return w.beginBookSpellAtMode(i, x, y, id, true)
	}
	return w.beginBookSpellMode(i, target, id, true)
}

// standForCreatureCast ends the creature's walk and its attack order with the
// order's queued victim: the cast order replaces them, and the creature casts
// in place.
func (w *World) standForCreatureCast(i int) {
	if w.KeepsQueuedVictim() {
		w.entities[i].clearPendingAttack()
	}
	w.entities[i].clearActiveAttack()
	w.clearOrder(i)
}

// armCreatureCast stores a retained cast order the creature cannot yet fire
// and sends the creature toward its victim.
func (w *World) armCreatureCast(i int, victim, target EntityID, x, y int32, atCell bool, id uint32) bool {
	c := bookCast{Caster: w.entities[i].ID, Target: target, Spell: uint16(id), X: x, Y: y,
		AtCell: atCell, Retained: true}
	return w.armCastApproach(i, &c, victim, true) && w.queueBookCast(c)
}

// dropCastApproach ends an armed approach: another order replaced it.
func (w *World) dropCastApproach(i int) {
	if s := w.orderStateAt(i); s.approaching() {
		w.bookCasts = append(w.bookCasts[:s.bookAt], w.bookCasts[s.bookAt+1:]...)
	}
}

// castApproachPursues reports which order carries a caster's armed cast. A
// computer caster holds an attack order on its victim, and so does a human
// participant's creature on its own class-slot cast; the human participant's
// book order holds a walk. Either walks as castApproachEntry says.
func (w *World) castApproachPursues(e Entity) bool {
	return w.computerControlledUnit(e) || e.hasCreatureSpells() && e.HasAttackTarget
}

// armCastApproach is the one builder of an armed approach (the original's
// pending kind 8 or 9 whose reach gate failed, MAGIC-340, MAGIC-569). A
// pursuing caster keeps its victim beside the cast (DIV-5847). It points the
// caster's walk into reach and reports whether the cast stays armed. victim
// is the unit a pursuing caster walks toward; pursue picks the pursuit over
// the walk to the cell.
func (w *World) armCastApproach(i int, c *bookCast, victim EntityID, pursue bool) bool {
	e := w.entities[i]
	if !c.Retained {
		return false
	}
	if pursue {
		// A cast drawn during a strike leaves the strike its victim (AI-762).
		if held, kind, ok := w.orderVictim(e); !(ok && kind == AttackTargetUnit && held == victim) &&
			!w.attachAttack(i, victim, AttackTargetUnit, w.KeepsQueuedVictim() && !e.atLoadTurn()) {
			return false
		}
		// The cast's pending kind replaces the attack's, so neither an
		// acquisition turn nor an idled pick holds the approach (MAGIC-569).
		w.setOrderRow(i, QueuedWalks)
		// The step then walks to the cell with a full search (MAGIC-538).
		if a := w.entities[i]; w.game.castApproach.armEndsOtherWalk && c.AtCell && a.HasTarget && (a.TargetX != c.X || a.TargetY != c.Y) {
			w.clearOrder(i)
		}
	} else {
		w.attachMoveOrder(i, c.X, c.Y, false)
	}
	c.Phase, c.Remaining, c.Progress, c.Complete = bookApproach, 0, 0, false
	c.installFlight()
	return true
}

// rearmCastApproach turns a retained cast refused for range at a later
// admission back into an approach. Only a pursuing caster holds such a cast.
func (w *World) rearmCastApproach(i int, c *bookCast, refusal string) bool {
	victim, ok := w.approachVictim(i, *c)
	return ok && isRangeRefusal(refusal) && w.castApproachPursues(w.entities[i]) && w.armCastApproach(i, c, victim, true)
}

// approachVictim is the unit a retained cast that went out of range walks
// toward, and whether it has one.
func (w *World) approachVictim(i int, c bookCast) (EntityID, bool) {
	if !c.AtCell {
		return c.Target, true
	}
	victim, kind, ok := w.orderVictim(w.entities[i])
	return victim, ok && kind == AttackTargetUnit
}

// startApproachedCast begins the wind-up of an armed cast that is now in
// range, facing its target as admission does. A walking caster stands, as the
// install stands the member (MAGIC-340).
func (w *World) startApproachedCast(i int, c *bookCast) {
	e := w.entities[i]
	pursues := w.castApproachPursues(e)
	_, kind, held := w.orderVictim(e)
	retained := c.Retained && pursues && held && kind == AttackTargetUnit
	w.standForCreatureCast(i)
	if !pursues {
		w.standCaster(i)
	}
	caster := w.entities[i]
	rule, _ := w.bookSpell(caster, uint32(c.Spell))
	c.Phase, c.Remaining, c.Progress, c.Complete = bookCharging, castWindupTicks(caster), 0, false
	c.installFlight()
	c.Retained = retained
	w.turnToCastAim(i, c.Target, c.AtCell, c.X, c.Y)
	w.chargeBookCast(i, rule)
}

// approachTargetGone reports an armed unit cast whose target left the map
// (script removal keeps the body off map): the approach ends unpaid
// (DIV-3682).
func (w *World) approachTargetGone(c bookCast) bool {
	ti := indexOfEntity(w.entities, c.Target)
	return !c.AtCell && ti >= 0 && w.entities[ti].OffMap
}

// castApproachWay is how an armed cast approach walks: a cast at a unit
// through the pursuit entry for its target, a cast at a cell (atCell) with
// the walk to its cell.
type castApproachWay struct {
	entry  pursuitEntry
	atCell bool
	cell   cell
}

// castApproachRow is a profile's cast approach (MAGIC-538, MOVE-219). A cast
// at a unit enters the pursuit (unitPursuit) or keeps a walking caster's move
// order on the target's cell; a cast at a cell is walked to it (cellWalk) or
// left to the caster's order; arming ends a pursuer's walk elsewhere
// (armEndsOtherWalk, DIV-5847).
type castApproachRow struct{ unitPursuit, cellWalk, armEndsOtherWalk bool }

var firstGameCastApproach = castApproachRow{unitPursuit: true, cellWalk: true, armEndsOtherWalk: true}

// castApproachEntry is how actor e walks its armed cast approach; ok is false
// without one or a target on the map.
func (w *World) castApproachEntry(e *Entity) (castApproachWay, bool) {
	if len(w.bookCasts) == 0 {
		return castApproachWay{}, false
	}
	s := w.orderState(e)
	if !s.approaching() {
		return castApproachWay{}, false
	}
	row, c := w.game.castApproach, w.bookCasts[s.bookAt]
	if c.AtCell {
		if !row.cellWalk {
			return castApproachWay{}, false
		}
		return castApproachWay{atCell: true, cell: cell{x: c.X, y: c.Y}}, true
	}
	ti := indexOfEntity(w.entities, c.Target)
	if !row.unitPursuit || ti < 0 || c.Target == e.ID || w.entities[ti].OffMap {
		return castApproachWay{}, false
	}
	return castApproachWay{entry: pursuitEntry{target: ti, cast: true}}, true
}

// walkApproach re-aims a walking caster's move order at its unit target's
// cell where the row has no pursuit entry.
func (w *World) walkApproach(i int, c *bookCast) {
	if c.AtCell || w.game.castApproach.unitPursuit || w.castApproachPursues(w.entities[i]) {
		return
	}
	ti := indexOfEntity(w.entities, c.Target)
	if ti < 0 {
		return
	}
	if t := w.entities[ti]; t.X != c.X || t.Y != c.Y {
		c.X, c.Y = t.X, t.Y
		w.attachMoveOrder(i, t.X, t.Y, false)
	}
}

// victimAimOperands aims a cast at the victim itself, as the full-book draw
// does for every id (AI-554).
func (w *World) victimAimOperands(_ int, victim EntityID, _ uint32) (EntityID, int32, int32, bool, bool) {
	vi := indexOfEntity(w.entities, victim)
	if vi < 0 {
		return 0, 0, 0, false, false
	}
	return victim, w.entities[vi].X, w.entities[vi].Y, false, true
}
