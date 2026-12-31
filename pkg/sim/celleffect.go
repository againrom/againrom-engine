package sim

import (
	"sort"

	"againrom/pkg/intmath"
)

// AREA EFFECTS STANDING ON CELLS.
//
// An area effect is what a spell whose `Distribution system` column is not 1
// leaves behind when it lands: an object standing on one cell, carrying the
// spell's own id and a remaining lifetime in ticks. The mission script both
// creates one — instant 21, through a script cast (scriptcast.go) — and
// re-times one, through instant 29.
//
// The distribution program expands this anchor into its decoded covered cells.
// A blast applies once, a ring exposes successive stages, and a cloud pulses
// every sixteen ticks. Each hit reuses the ordinary spell application owner;
// Earth Wall instead contributes cell passability while it remains present.
//
// Actor attachments have their own refresh and expiry rules. Here each
// independent area object owns its clock; six cell slots hold only the current
// spell-layer pointers (MAGIC-CLOUDOWNER-155).

// Cells contains only currently owned paint, which may be empty. The scan
// square is independent. Remaining is the raw cloud word: decrement, pulse
// at each new multiple of16 including0, then remove on the next call.
type cellEffect struct {
	Key       uint16
	Spell     uint16
	Remaining uint16
	Caster    EntityID
	HasCaster bool
	Power     uint16
	Mode      uint8
	Phase     uint8
	Direction uint8
	Fine      AimFine
	DamageMin int32
	DamageMax int32
	Cells     []uint16
	Current   *CurrentAreaPayload
}

// Only the unshaped, test-only mode0 predecessor uses the old anchor cap.
const cellEffectSlots = 6

// cellKey is the engine's own 16-bit cell key, computed the engine's own way.
//
// THE ADD IS IN SIXTEEN BITS AND IT IS AN ADD (`TRIG-CELLEFFECT-045`, which
// supersedes `TRIG-EFFECTTIME-034`'s OR): word 0x0c is shifted left by 8 and
// word 0x08 is added. So y is truncated to a word and shifted, leaving
// only its low byte, and x is truncated to a word and ADDED — an x above 255
// therefore carries into the y byte rather than being masked off. Both
// differences are invisible on shipped data, where every authored x is 130 or
// below, and both are what the arm does.
func cellKey(x, y int32) uint16 {
	return uint16(uint16(y)<<8) + uint16(x)
}

// keyCell is cellKey read back: the low byte is x, the high byte is y. It is the
// one place the key is taken apart, so a consumer asking where an effect stands
// and the arm deciding which effects match cannot come to disagree.
func keyCell(k uint16) (x, y int32) { return int32(k & 0xff), int32(k >> 8) }

// CellEffect is one area effect as a consumer sees it: where it stands, which
// spell it is, and how many ticks it has left.
type CellEffect struct {
	X, Y      int32
	Spell     uint16
	Remaining uint16
	Power     uint16
	Mode      uint8
	Phase     uint8
	Caster    EntityID
	HasCaster bool
	Cells     [][2]int32
	// Reach is the spell's radius plus one, 0 for a row the world lacks.
	Reach uint16
}

// ShownCells are the cells the client is told of: those in the square of the
// spell's radius. A wall of radius 1 covers more (MAGIC-OVERLAY-050,
// R2-ENGINE-796).
func (e CellEffect) ShownCells() [][2]int32 {
	r := int32(e.Reach) - 1
	if r < 0 {
		return e.Cells
	}
	var out [][2]int32
	for _, c := range e.Cells {
		if max(c[0]-e.X, e.X-c[0], c[1]-e.Y, e.Y-c[1]) <= r {
			out = append(out, c)
		}
	}
	return out
}

// CellEffects returns a detached view in execution order: retained original
// roots first, then native objects in causal append order. Empty paint stays
// empty; presentation must not infer coverage from an object's anchor.
func (w *World) CellEffects() []CellEffect {
	out := make([]CellEffect, len(w.effects))
	for i, e := range w.effects {
		x, y := keyCell(e.Key)
		out[i] = CellEffect{X: x, Y: y, Spell: e.Spell, Remaining: e.Remaining,
			Power: e.Power, Mode: e.Mode, Phase: e.Phase, Caster: e.Caster, HasCaster: e.HasCaster}
		if rule, ok := w.findSpell(uint32(e.Spell)); ok || e.Current != nil {
			out[i].Reach = uint16(areaRule(e, rule).Radius) + 1
		}
		out[i].Cells = make([][2]int32, len(e.Cells))
		for k, key := range e.Cells {
			cx, cy := keyCell(key)
			out[i].Cells[k] = [2]int32{cx, cy}
		}
	}
	if s := w.savedWorldEffects; s != nil {
		for _, d := range s.Areas {
			if d.Root < 0 || d.Mode != areaModeCloud {
				continue
			}
			e := w.savedSpellEffects[d.Root]
			x, y := keyCell(d.Key)
			view := CellEffect{X: x, Y: y, Spell: d.Spell, Remaining: e.AE4C, Mode: areaModeCloud, Reach: uint16(e.AE48[1]) + 1}
			for _, key := range d.Cells {
				cx, cy := keyCell(key)
				view.Cells = append(view.Cells, [2]int32{cx, cy})
			}
			out = append(out, view)
		}
	}
	out = append(out[len(w.effects):], out[:len(w.effects)]...)
	return out
}

// FireWallCount is the current layer's presence (zero or one), not a stack
// depth. Independent overwritten Fire clocks remain in CellEffects with no
// owned cells (MAGIC-CLOUDOWNER-155).
func (w *World) FireWallCount(x, y int32) int {
	if w.areaLayerPresent(cellKey(x, y), 3) {
		return 1
	}
	return 0
}

// placeCellEffect is the test-only, unshaped mode0 predecessor. Its sorted
// anchor/cap policy is retained explicitly; no production cast uses it.
func (w *World) placeCellEffect(key uint16, spell uint16, life uint16) bool {
	if spell == 0 || life == 0 {
		return false
	}
	if !areaRow(spell).uncapped && w.anchorFull(key) {
		return false
	}
	at := len(w.effects)
	for i, e := range w.effects {
		if e.Mode == 0 && e.Key > key {
			at = i
			break
		}
	}
	w.effects = append(w.effects, cellEffect{})
	copy(w.effects[at+1:], w.effects[at:])
	w.effects[at] = cellEffect{Key: key, Spell: spell, Remaining: life}
	return true
}

// anchorFull concerns only the unshaped predecessor, never typed clouds.
func (w *World) anchorFull(key uint16) bool {
	n := 0
	for _, e := range w.effects {
		if e.Key == key && e.Mode == 0 {
			n++
		}
	}
	return n >= cellEffectSlots
}

// decayCellEffects visits independent native objects in creation order.
// MAGIC-CLOUDCLOCK-154 includes the final zero pulse and following cleanup.
func (w *World) decayCellEffects(obs *castObs) {
	kept := w.effects[:0]
	for i := range w.effects {
		if w.tickCellEffect(i, obs) {
			kept = append(kept, w.effects[i])
		}
	}
	w.effects = kept
}

func (w *World) tickCellEffect(index int, obs *castObs) bool {
	e := w.effects[index]
	if e.stopped() || e.Mode != areaModeCloud && e.Remaining <= 1 {
		w.effects[index].Cells = nil
		w.clearAreaCells(e)
		return false
	}
	rule, ok := w.findSpell(uint32(e.Spell))
	if e.Mode == areaModeCloud {
		spent, pulse := e.advanceCloud()
		if spent {
			w.effects[index].Cells = nil
			w.clearAreaCells(e)
			return false
		}
		if ok && pulse {
			w.pulseAreaCloud(e, rule)
		}
		w.effects[index] = e
		return true
	}
	e.Remaining--
	if ok && e.Mode == areaModeRing {
		e.Phase++
		phase := int(e.Phase) - int(ringStageDelay(w.spellArm(e.Spell)))
		if phase >= 0 && phase%3 == 0 {
			if w.paintAreaRingStage(&e, rule, phase/3, obs) {
				w.clearAreaCells(e)
				return false
			}
		}
	}
	w.effects[index] = e
	return true
}

func (e cellEffect) stopped() bool { return e.Current != nil && e.Current.Stopped }

// advanceCloud is the one clock of a cloud or wall, live or loaded: spent at a
// zero counter, otherwise one tick down with a pulse every cloudPulseTicks.
func (e *cellEffect) advanceCloud() (spent, pulse bool) {
	if e.Remaining == 0 {
		return true, false
	}
	e.Remaining--
	e.Phase++
	return false, e.Remaining%cloudPulseTicks == 0
}

// areaRule gives the rule the area's own radius when it carries one.
func areaRule(e cellEffect, rule SpellRule) SpellRule {
	if e.Current != nil {
		rule.Radius = e.Current.Radius
	}
	return rule
}

// pulseAreaCloud is one pulse of a cloud or wall.
func (w *World) pulseAreaCloud(e cellEffect, rule SpellRule) {
	rule = areaRule(e, rule)
	w.applyAreaCells(e, rule, w.cloudPulseCells(e.Key, w.spellArm(e.Spell), int32(rule.Radius)))
}

// paintAreaRingStage paints and hits one stage and reports the last stage.
func (w *World) paintAreaRingStage(e *cellEffect, rule SpellRule, stage int, obs *castObs) bool {
	rule = areaRule(*e, rule)
	cells := w.ringStageCells(*e, stage)
	e.Cells = canonicalCells(cells)
	obs.recordPaint(w, *e, cells)
	w.applyAreaCells(*e, rule, cells)
	return stage+1 >= ringStageCount(w.spellArm(e.Spell))
}

// fireAreaBlast is one blast centred on (x, y).
func (w *World) fireAreaBlast(e *cellEffect, rule SpellRule, x, y int32) {
	rule = areaRule(*e, rule)
	cells := w.blastCellsInMap(x, y, int32(rule.Radius))
	e.Cells = canonicalCells(cells)
	w.settleBlastLayers(e, rule)
	w.applyAreaCells(*e, rule, cells)
	if rowIDBursts(e.Spell) {
		w.releaseFireBallBursts(x, y, int32(rule.Radius), w.casterOwner(e.Caster, e.HasCaster))
	}
}

// cloudPulseTicks is the period of a cloud's pulse, in ticks.
const cloudPulseTicks = 16

const (
	areaModeBlast uint8 = iota + 1
	areaModeRing
	areaModeCloud
)

// The three tick modes, as a consumer of CellEffect.Mode names them
// (`MAGIC-AREADRAW-049`). They are exported because the three create three
// DIFFERENT drawables and a client cannot draw a record without knowing which:
// a CLOUD is the retained per-cell overlay and is drawn from the record's own
// cell set; a RING creates one transient object per accepted cell and its
// record must draw nothing at all; a BLAST retains no record.
const (
	AreaModeBlast = areaModeBlast
	AreaModeRing  = areaModeRing
	AreaModeCloud = areaModeCloud
)

// The `Distribution system` column values this build reads. 1 is a point
// effect and is `SpellRule.Area`'s own test; the three below are the area
// programs (`MAGIC-AREACELL-039`, `MAGIC-AREATICK-036`). No other value is
// shipped: the installed table is 18 rows of 1, 5 of 3, 2 of 4 and 3 of 5 on
// both roots.
const (
	distributionDiamond uint8 = 3
	distributionWall    uint8 = 4
	distributionStaged  uint8 = 5
)

// areaModeFor is the per-tick mode selector, and it reads the ROW rather than
// the spell id (`MAGIC-AREATICK-036`).
//
// The builder writes `effect+0x08` three times: the constructor sets 0, the
// duration arm sets 1 when `+0x4c > 0` after `Area Effect Duaration` is loaded,
// and the `Distribution system == 5` arm sets 2. THE DISTRIBUTION ARM RUNS
// SECOND and overwrites both fields, so it wins where a row carries both
// columns — `meteor_storm`'s shipped `Area Effect Duaration = 10` is
// overwritten to 0 and has no effect.
//
// NO SPELL ID ENTERS THIS. On the shipped table the two spellings agree — ids
// 4, 9 and 21 are exactly the `Distribution system = 5` rows, and Fire Ball is
// the one area row with no duration column — but an EDITED row's own columns
// now select its mode, which is what `Distribution` is parsed and serialized
// for. An id switch made both columns dead weight.
func areaModeFor(rule SpellRule) uint8 {
	if rule.Distribution == distributionStaged {
		return areaModeRing
	}
	if rule.AreaDuration > 0 {
		return areaModeCloud
	}
	return areaModeBlast
}

// areaRecord is the record a new area over (x, y) starts as, cast from
// (fromX, fromY).
func areaRecord(rule SpellRule, power uint16, caster EntityID, hasCaster bool, mode uint8, fromX, fromY, x, y int32) cellEffect {
	return cellEffect{Key: cellKey(x, y), Spell: rule.ID, Caster: caster, HasCaster: hasCaster, Power: power, Mode: mode,
		Direction: areaDirection(fromX, fromY, x, y)}
}

// blessArea gives a new area its blessed caster's stored pair.
func (w *World) blessArea(e *cellEffect, rule SpellRule) {
	if p := w.blessedCloud(e.Caster, rule, areaPowerWord(e.Power)); p != nil {
		e.Current = &CurrentAreaPayload{Radius: rule.Radius, Payload: *p}
	}
}

// cloudCount is the counter a new cloud or wall starts at.
func (w *World) cloudCount(rule SpellRule, power uint16) uint16 {
	return spellDurationOf(w.spellRow(), w.rules, rule, areaPowerWord(power), durationArea) - 1
}

// areaWait is how many ticks pass from an area's landing to its first strike:
// none for a blast, the delay of a staged program's first stage, and the ticks
// to the first pulse of a cloud's counter.
func (w *World) areaWait(rule SpellRule, power uint16) int32 {
	switch areaModeFor(rule) {
	case areaModeRing:
		return int32(ringStageDelay(rule.arm()))
	case areaModeCloud:
		return (int32(w.cloudCount(rule, power))-1)%cloudPulseTicks + 1
	}
	return 0
}

func (w *World) landArea(rule SpellRule, power uint16, caster EntityID, hasCaster bool, fromX, fromY, x, y int32, obs *castObs) bool {
	return w.landAreaAimed(areaAim{}, rule, power, caster, hasCaster, fromX, fromY, x, y, obs)
}

// areaLandingRefusal is why an area row would refuse to land at (x, y), or ""
// when it would land. It is the CELL form's counterpart of pointEffectRefusal
// (spell.go) and it is read-only in the same sense: no roll, no queue, no
// field, so the same function answers for the admission predicate, for the
// pre-cost gate inside the two cast arms, and for the lawful save instrument.
//
// IT EXISTS BECAUSE ADMISSION AND APPLY MUST AGREE. spec.md states that a
// refusal, a release-time cancellation and an effect that cannot apply spend no
// mana, start no recovery and award no training. castBookAt paid the row's mana
// and THEN returned on landArea's false; castSpell's area arm paid, marked both
// actors and started recovery for a landing that never happened. Fire Sacrifice
// was the worst of the three: its arm sets the caster's health to 1 and its mana
// to 0 before the record is inserted, so a refused landing took everything the
// caster had.
//
// Read-only admission checks the supported program, lifetime and current-cell
// authority before any source resource or existing owner changes.
func (w *World) areaLandingRefusal(rule SpellRule, power uint16, x, y int32) string {
	if !rule.Area {
		return ""
	}
	mode := areaModeFor(rule)
	if mode == areaModeBlast {
		// A blast retains no object but can clear an existing layer. Resolve
		// its current-cell authority before changing that layer or spending.
		return w.areaPaintIssue(rule, x, y)
	}
	if mode == areaModeRing && ringStageCount(rule.arm()) == 0 {
		return "row selects a staged program its spell id has none of"
	}
	if spellDurationOf(w.spellRow(), w.rules, rule, areaPowerWord(power), durationArea) == 0 {
		return "area lifetime is zero"
	}
	if issue := w.areaPaintIssue(rule, x, y); issue != "" {
		return issue
	}
	return ""
}

// landAreaAimed is landArea for a cast aimed at an actor: the area lands on
// the actor's cell and a delayed delivery times itself to the actor's
// position. A book cast and a weapon-borne release reach it on the same terms.
// It pays no cast award (DIV-238): castSpell and castBookAt do.
func (w *World) landAreaAimed(aim areaAim, rule SpellRule, power uint16, caster EntityID, hasCaster bool, fromX, fromY, x, y int32, obs *castObs, prepared ...*AreaSaveState) bool {
	if rule.Delivery == 2 {
		if w.areaLandingRefusal(rule, power, x, y) != "" {
			return false
		}
		w.queueSpellDelivery(spellDelivery{Caster: caster, HasCaster: hasCaster,
			FromX: fromX, FromY: fromY, X: x, Y: y, Rule: rule,
			Power: areaPowerWord(power), AtCell: true, aim: aim})
		return true
	}
	mode := areaModeFor(rule)
	var current *AreaSaveState
	if len(prepared) != 0 {
		current = prepared[0]
		if current != nil {
			mode, rule.Radius = current.Mode, current.Radius
		}
	}
	// Direction and radius are relative to the aimed anchor (MAGIC-RING-048).
	anchorX, anchorY := x, y
	// Refuse before Fire Sacrifice spends its caster or a layer is cleared.
	if r := w.areaLandingRefusal(rule, power, anchorX, anchorY); r != "" && current == nil {
		return false
	}
	e := areaRecord(rule, power, caster, hasCaster, mode, fromX, fromY, anchorX, anchorY)
	e.Fine = w.aimFine(aim, anchorX, anchorY)
	if current != nil {
		e.Direction = current.Direction
		e.Current = &CurrentAreaPayload{Radius: current.Radius, Payload: current.Payload}
	} else if len(prepared) == 0 && hasCaster {
		w.blessArea(&e, rule)
	}
	if areaRow(rule.arm()).sacrifice && hasCaster {
		if ci := indexOfEntity(w.entities, caster); ci >= 0 {
			base, spread := sacrificeDamage(w.entities[ci], power)
			e.DamageMin, e.DamageMax = base, base+spread
			before := w.entities[ci]
			w.entities[ci].setCurrentHealth(1)
			w.reportHealthLoss(before, ci)
			w.entities[ci].setCurrentMana(0)
		}
	} else if areaRow(rule.arm()).sacrifice && !hasCaster && len(prepared) == 0 && w.game.temporaryCasterHealth > 0 {
		// A cast made by no actor; a delivery whose caster is gone passes its
		// prepared state and builds no pair (MAGIC-873).
		base, spread := sacrificeDamage(Entity{HP: w.game.temporaryCasterHealth}, power)
		e.DamageMin, e.DamageMax = base, base+spread
	}
	if mode == areaModeBlast {
		w.fireAreaBlast(&e, rule, x, y)
		return true
	}
	if mode == areaModeRing {
		// An actor inserts after the area pass (MAGIC-463, R2-ENGINE-812).
		// The arm's delay keeps stage zero for the next area update.
		e.Remaining = spellDurationOf(w.spellRow(), w.rules, rule, areaPowerWord(power), durationArea)
		e.Phase = 0
		if ringStageDelay(rule.arm()) == 0 {
			cells := w.ringStageCells(e, 0)
			e.Cells = canonicalCells(cells)
			obs.recordPaint(w, e, cells)
			w.applyAreaCells(e, rule, cells)
		}
		return w.addAreaEffect(e)
	}
	// This paint is the cloud's first run; its count begins in the next one.
	// A cloud stores the raw counter V0, while areaLife reports the V0+1
	// ticks over which the record is observed and removed. areaLandingRefusal
	// has already rejected a wrapped zero life, so the subtraction is defined.
	e.Remaining = w.cloudCount(rule, power)
	if current != nil {
		e.Remaining = current.Remaining
	}
	// THE PAINTED SHAPE IS THE ROW'S `Distribution system` COLUMN
	// (`MAGIC-AREACELL-039`), not its spell id: 4 goes through the two wall
	// tables and 3 through the diamond walk. Both shipped distribution-4 rows
	// are walls — `wall_of_fire` (3) and `wall_of_earth` (19) — and forking on
	// id 19 gave Wall of Fire a 25-cell diamond.
	e.Cells = w.cloudPaintCells(rule, x, y, e.Direction, int32(rule.Radius))
	w.resolveLayerConflicts(&e)
	w.scorchCells(e, rule, e.Cells)
	return w.addAreaEffect(e)
}

// New objects append in causal order. Six is the number of spell layers,
// never a limit on independently ticking clouds (MAGIC-CLOUDOWNER-155).
func (w *World) addAreaEffect(e cellEffect) bool {
	if e.Spell == 0 || e.Remaining == 0 && e.Mode != areaModeCloud {
		return false
	}
	ordered := w.effectOrder != nil || w.savedSpellGraph != nil || len(w.deliveries) > 0
	if ordered {
		w.prepareEffectAppend()
	}
	w.effects = append(w.effects, e)
	if ordered {
		w.noteEffectAppend(WorldEffectRef{Kind: EffectNativeArea, Index: uint32(len(w.effects) - 1)})
	}
	if e.Mode == areaModeCloud {
		for _, key := range e.Cells {
			if w.savedCellPlanes != nil {
				w.createSavedCell(key)
				w.recomputeSavedCell(key)
			}
		}
		w.refreshSavedPlaneBlocks()
	}
	if areaArmBlocks(w.spellArm(e.Spell)) {
		w.setWallCells(e.Cells, true)
	}
	return true
}

func (w *World) clearAreaCells(e cellEffect) {
	if e.Mode != areaModeCloud {
		return
	}
	if areaArmBlocks(w.spellArm(e.Spell)) {
		w.setWallCells(e.Cells, false)
	}
	for _, key := range e.Cells {
		w.recomputeSavedCell(key)
		w.deleteEmptyAreaCell(key)
	}
	w.refreshSavedPlaneBlocks()
}

func (w *World) setWallCells(cells []uint16, set bool) {
	for _, k := range cells {
		x, y := keyCell(k)
		i, ok := cellIndexIn(w.bounds, x, y)
		if !ok {
			continue
		}
		if set {
			w.grid[i] |= blockMagicWall
		} else {
			w.grid[i] &^= blockMagicWall
		}
	}
}

// areaDirection is the one direction byte every area program reads: the
// heading from the caster's cell to the target cell truncated to one of eight
// (MAGIC-AREACELL-039), the same 0..7 index MAGIC-RING-048 reads as Acid
// Stream's orientation. The heading is cellHeading's whole-cell law (AI-446),
// so a cast on the caster's own cell gives 224, index 7.
func areaDirection(fromX, fromY, x, y int32) uint8 {
	return cellHeading(fromX, fromY, x, y) >> 5
}

// savedAreaDirection reads the direction byte of a saved AreaEffect. A SAVE
// stores the direction itself, 0..7 (SAV-1940, R2-ENGINE-792); a larger byte
// is an older engine's direction in the top three bits.
func savedAreaDirection(b byte) uint8 {
	if b > 7 {
		return b >> 5
	}
	return b
}

// canonicalCells is a cell list in the byte form's own order: ascending key,
// each key once.
//
// A STAGED EFFECT'S VISIT ORDER IS SIGNIFICANT AT APPLICATION AND NOT IN THE
// RECORD. `MAGIC-RING-048` has a ring paint one cell and walk that cell's
// occupant slots before it produces the next, and applyAreaCells is handed the
// generator's own list in that order. What the record keeps afterwards is the
// SET of painted cells: the layer overlap test, the passability restore and the
// client's draw all read it without order.
//
// The byte form refuses a cell list that is not strictly ascending
// (castbinary.go), which is what makes a decoded list a set rather than a
// sequence two different worlds could spell two ways. Storing the visit order
// instead made a save taken while Fire Sacrifice or Acid Stream stood
// unloadable: MarshalBinary wrote it and UnmarshalBinary refused it.
func canonicalCells(cells []uint16) []uint16 {
	if len(cells) == 0 {
		return nil
	}
	out := append([]uint16(nil), cells...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	k := 0
	for i := range out {
		if i > 0 && out[i] == out[k-1] {
			continue
		}
		out[k] = out[i]
		k++
	}
	return out[:k]
}

func (w *World) cellsWhere(points [][2]int32) []uint16 {
	out := make([]uint16, 0, len(points))
	seen := map[uint16]bool{}
	for _, p := range points {
		if _, ok := cellIndexIn(w.bounds, p[0], p[1]); !ok {
			continue
		}
		k := cellKey(p[0], p[1])
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (w *World) diamondCells(cx, cy, r int32) []uint16 {
	var p [][2]int32
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			if intmath.Abs(dx)+intmath.Abs(dy) <= r+1 {
				p = append(p, [2]int32{cx + dx, cy + dy})
			}
		}
	}
	return w.cellsWhere(p)
}

// blastCells preserves the x-outer/y-inner visit order and independently
// byte-truncated accessor coordinates (UNIT-AREAVISIT-071). Unlike a ring it
// has no inset gate, and unlike a painted cell set it must not sort or dedup.
func blastCells(cx, cy, r int32) []uint16 {
	var cells []uint16
	for dx := -r; dx <= r; dx++ {
		for dy := -r; dy <= r; dy++ {
			cells = append(cells, cellKey(int32(uint8(cx+dx)), int32(uint8(cy+dy))))
		}
	}
	return cells
}

func (w *World) blastCellsInMap(cx, cy, r int32) []uint16 {
	if 2*r+1 <= 256 {
		return blastCells(cx, cy, r)
	}
	x0, x1 := max(0, cx-r), min(cx+r, min(w.bounds.Width, 256)-1)
	y0, y1 := max(0, cy-r), min(cy+r, min(w.bounds.Height, 256)-1)
	if x1 < x0 || y1 < y0 {
		return nil
	}
	cells := make([]uint16, 0, int(x1-x0+1)*int(y1-y0+1))
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			cells = append(cells, cellKey(x, y))
		}
	}
	return cells
}

// ringStageCells is the three ring programs' exact cell producer. Unlike the
// static cloud and wall helpers, order is significant here: an accepted cell is
// painted and its occupant slots are applied before the next offset is read.
func (w *World) ringStageCells(e cellEffect, stage int) []uint16 {
	var offsets [][2]int32
	if a, _ := areaArmOf(w.spellArm(e.Spell)); a.stage != nil {
		offsets = a.stage(w, e, stage)
	}
	return w.ringCellsAtOffsets(e, offsets)
}

func (w *World) ringCellsAtOffsets(e cellEffect, offsets [][2]int32) []uint16 {
	cx, cy := keyCell(e.Key)
	out := make([]uint16, 0, len(offsets))
	for _, d := range offsets {
		// The coordinate arithmetic is byte arithmetic before the inset test.
		x, y := int32(uint8(cx+d[0])), int32(uint8(cy+d[1]))
		if x < 8 || y < 8 || x > w.bounds.Width-9 || y > w.bounds.Height-9 {
			continue
		}
		out = append(out, cellKey(x, y))
	}
	return out
}

var (
	wallTableA = [10][2]int32{{-2, 1}, {-1, 1}, {0, 1}, {1, 1}, {2, 1}, {-2, 0}, {-1, 0}, {0, 0}, {1, 0}, {2, 0}}
	wallTableB = [9][2]int32{{-2, 2}, {-1, 1}, {0, 0}, {1, -1}, {2, -2}, {-1, 2}, {0, 1}, {1, 0}, {2, -1}}
)

var wallDirs = [8]struct {
	diagonal     bool
	swap         bool
	signX, signY int32
}{
	0: {false, false, 1, -1}, //
	1: {true, false, 1, -1},  //
	2: {false, true, 1, 1},   //
	3: {true, false, 1, 1},   //
	4: {false, false, -1, 1}, //
	5: {true, false, -1, 1},  //
	6: {false, true, -1, 1},  //
	7: {true, false, -1, -1}, //
}

func (w *World) wallCells(cx, cy int32, d uint8) []uint16 {
	s := wallDirs[d&7]
	table := wallTableA[:]
	if s.diagonal {
		table = wallTableB[:]
	}
	p := make([][2]int32, 0, len(table))
	for _, o := range table {
		dx, dy := o[0], o[1]
		if s.swap {
			dx, dy = dy, dx
		}
		p = append(p, [2]int32{cx + s.signX*dx, cy + s.signY*dy})
	}
	return w.cellsWhere(p)
}

// skipOccupiedGround drops cells carrying a ground or ghost footprint
// (MAGIC-WALLEARTH-042, TERR-CELLREC-146, TERR-FOOTPRINT-147).
func (w *World) skipOccupiedGround(cells []uint16) []uint16 {
	out := cells[:0]
	for _, k := range cells {
		x, y := keyCell(k)
		if ground, _ := w.cellLayerOccupants(x, y); len(ground) == 0 {
			out = append(out, k)
		}
	}
	return out
}

// cloudCellBlockedByStructure reports a structure tile with plane bit 0x04 set (MAGIC-489, R2-ENGINE-793).
func (w *World) cloudCellBlockedByStructure(key uint16) bool {
	i, ok := w.structureSlots[key]
	if !ok || i < 0 {
		return false
	}
	if w.savedCellPlanes != nil {
		return w.savedCellPlanes.Static[key]&4 != 0
	}
	b := w.structures[i]
	return b.Blocking&footprintBit(b, key) != 0
}

func (w *World) skipBlockedStructures(cells []uint16) []uint16 {
	out := cells[:0]
	for _, k := range cells {
		if !w.cloudCellBlockedByStructure(k) {
			out = append(out, k)
		}
	}
	return out
}

// cloudPaintCells is the shared cloud-layer cell painter (MAGIC-489, R2-ENGINE-793).
func (w *World) cloudPaintCells(rule SpellRule, x, y int32, dir uint8, radius int32) []uint16 {
	var cells []uint16
	if rule.Distribution == distributionWall {
		cells = w.wallCells(x, y, dir)
		if areaArmBlocks(rule.arm()) {
			cells = w.skipOccupiedGround(cells)
		}
	} else {
		cells = w.diamondCells(x, y, radius)
	}
	return w.skipBlockedStructures(cells)
}

// blastHasPositiveSpread gates blast conflict removal (MAGIC-490,
// R2-ENGINE-2231) and the scorch of a blast and of a lasting area.
func (w *World) blastHasPositiveSpread(e cellEffect, rule SpellRule) bool {
	if e.Current != nil {
		p := &e.Current.Payload
		return p.IsDirectDamage() && p.DirectDamage[20] > 0
	}
	if !rule.Damaging {
		return false
	}
	_, spread := w.spellRow().damageUnder(w.rules, rule, areaPowerWord(e.Power))
	return spread > 0
}

// cellLayerOccupants is the actor each layer's slot of cell (x, y) holds:
// ground and ghost together, the flyer alone, at most one each
// (TERR-CELLREC-146). Where bodies overlap, which only a World built from a
// file can hold, the slot names its holder; a cell without a taken slot holds
// the first body in entity order, the order the start enters them
// (MOVE-088). The structure and sack slots are no entity layer.
//
// MOVE-REFRESH-012, MOVE-AREA-038
func (w *World) cellLayerOccupants(x, y int32) (ground, air []int) {
	held := [2]int{-1, -1}
	if x >= 0 && x < 256 && y >= 0 && y < 256 {
		if c := w.motionCell(uint16(y)<<8 | uint16(x)); c != nil {
			for layer, slot := range []SavedActorSlot{c.Ground, c.Air} {
				if slot.Bound && w.currentMotionSlot(slot) {
					held[layer] = indexOfEntity(w.entities, slot.Entity)
				}
			}
		}
	}
	bound := [2]bool{held[0] >= 0, held[1] >= 0}
	bodies, listed := w.walk.castBudget.bodiesAt(w, cell{x: x, y: y})
	count := len(w.entities)
	if listed {
		count = len(bodies)
	}
	for i := range count {
		if listed {
			i = bodies[i]
		}
		e := &w.entities[i]
		if !entityCoversCell(e, x, y) || !w.enteredCell(i, x, y) || !cellRecordHolds(e) {
			continue
		}
		if m := w.motionFor(e.ID); m != nil && m.Current {
			continue
		}
		layer := e.Domain.layer()
		if held[layer] < 0 {
			held[layer] = i
		} else if !bound[layer] && w.slotHolds(e, x, y) {
			held[layer], bound[layer] = i, true
		}
	}
	if held[0] >= 0 {
		ground = []int{held[0]}
	}
	if held[1] >= 0 {
		air = []int{held[1]}
	}
	return ground, air
}

// cellRecordHolds reports whether e stands in a cell record's actor slot.
//
// It is counted()'s answer (route.go): an off-map actor holds no ground at all,
// and a body holds its slot while it dwells or remains restorative-targetable,
// exactly as the route plane does.
//
// Whether the original clears an actor's slot on death is not decoded. What is
// decoded is that the slot holds an actor and that the removal clears it; this
// build ties terminal removal to Dwell and keeps a restorable body's slot until
// revival or the finished-body floor.
func cellRecordHolds(e *Entity) bool {
	return counted(e)
}

func containsKey(a []uint16, k uint16) bool {
	for _, candidate := range a {
		if candidate == k {
			return true
		}
	}
	return false
}

func (w *World) resolveLayerConflicts(e *cellEffect) {
	arm := w.spellArm(e.Spell)
	if !areaArmClearsLayers(arm) {
		return
	}
	if under, ok := areaArmYieldsTo(arm); ok {
		kept := e.Cells[:0]
		for _, key := range e.Cells {
			if !w.areaLayerPresent(key, under) {
				kept = append(kept, key)
			}
		}
		e.Cells = kept
	}
	var cancelled []uint16
	if opp := areaRow(arm).cancels; opp != 0 {
		for _, key := range e.Cells {
			if w.areaLayerPresent(key, opp) {
				cancelled = append(cancelled, key)
			}
		}
	}
	for i := range w.effects {
		old := &w.effects[i]
		if old.Mode != areaModeCloud || !areaLayerConflict(arm, w.spellArm(old.Spell)) {
			continue
		}
		kept := old.Cells[:0]
		for _, key := range old.Cells {
			if !containsKey(e.Cells, key) {
				kept = append(kept, key)
			}
		}
		old.Cells = kept // the independent clock survives even when this is empty
	}
	for _, key := range e.Cells {
		for layer, spell := range areaLayerSpells {
			if areaLayerConflict(arm, spell) {
				w.clearSavedAreaLayer(key, layer)
			}
		}
	}
	if len(cancelled) != 0 {
		kept := e.Cells[:0]
		for _, key := range e.Cells {
			if !containsKey(cancelled, key) {
				kept = append(kept, key)
			}
		}
		e.Cells = kept
		if w.savedCellPlanes != nil {
			w.recomputeLayerCells(cancelled)
		}
	}
}

// settleBlastLayers removes the layer conflicts of a blast that deals a
// positive spread, for the live landing and the saved continuation alike.
func (w *World) settleBlastLayers(e *cellEffect, rule SpellRule) {
	if !w.blastHasPositiveSpread(*e, rule) {
		return
	}
	w.resolveLayerConflicts(e)
	w.recomputeLayerCells(e.Cells)
}

func (w *World) recomputeLayerCells(keys []uint16) {
	for _, key := range keys {
		w.recomputeSavedCell(key)
		w.deleteEmptyAreaCell(key)
	}
	w.refreshSavedPlaneBlocks()
}

// sacrificeDamage is Fire Sacrifice's pair from the caster's signed HP and
// mana: base min(sum, 255), spread min(min(sum+power, 512)-base, 255),
// with no lower clamp, each kept as its low byte (MAGIC-302).
func sacrificeDamage(caster Entity, power uint16) (int32, int32) {
	total := int64(caster.HP) + int64(caster.Mana)
	base := min(255, total)
	spread := min(255, min(512, total+int64(power))-base)
	return int32(uint8(base)), int32(uint8(spread))
}

// applyAreaCells lands an area on its cells: the fresh rule's own effect, or
// the effect an area carries from a save or a delivery in place of it.
func (w *World) applyAreaCells(e cellEffect, rule SpellRule, cells []uint16) {
	land, ok := w.areaPayloadOf(e, rule)
	if !ok {
		return
	}
	e, rule = land.e, land.rule
	attaches := land.kept.kind != EffectNone
	if !attaches {
		w.scorchCells(e, rule, cells)
	}
	power := land.power
	ci := -1
	if e.HasCaster {
		ci = indexOfEntity(w.entities, e.Caster)
	}
	facts := &w.scripted.facts
	facts.area, facts.tail = e.Mode, len(facts.list)
	w.walkAreaBodies(e.Mode, ci, rule, attaches, cells, w.cellLayerOccupants, func(i int) {
		applied := false
		if attaches {
			if applied = w.applyKeptEffect(ci, i, rule, land.kept); applied {
				w.areaAttribution(ci, i, rule)
			}
		} else {
			adjusted, p := w.areaBodyRule(rule, w.entities[i].TokenSize, power)
			applied = w.ordinaryAreaEffect(ci, i, adjusted, p)
		}
		if !applied {
			return
		}
		w.markSpellEffect(i, rule.ID)
		// NO CAST AWARD IS PAID HERE (DIV-238): castSpell and castBookAt
		// pay the cast's own single award.
		if areaHitCountsAsBlow(rule) && ci >= 0 {
			w.answerAreaBlow(ci, i)
		}
	}, func(x, y int32) {
		if !attaches && e.Mode != areaModeCloud && !areaRow(rule.arm()).inert && rule.Damaging {
			w.applyStructureSpellAt(x, y, rule, power)
		}
	})
	w.scripted.facts.area = 0
}

// areaLanding is what an area puts on its bodies: its own rule's effect, or the
// effect it carries from a save or a delivery in place of it.
type areaLanding struct {
	e     cellEffect
	rule  SpellRule
	kept  savedPayload
	power int32
}

func (w *World) areaPayloadOf(e cellEffect, rule SpellRule) (areaLanding, bool) {
	var kept savedPayload
	if e.Current != nil {
		stored, ok := &e.Current.Payload, false
		if kept, ok = readSavedPayload(w, stored); !ok || areaRow(w.spellArm(e.Spell)).inert {
			return areaLanding{}, false
		}
		id := uint32(stored.E0C)
		if kept.direct {
			id = uint32(e.Spell)
		}
		if rule, ok = w.findSpell(id); !ok {
			return areaLanding{}, false
		}
		if kept.direct {
			w.applySavedDirectDamage(&rule, stored, areaPowerWord(e.Power))
			// The stored pair is whole: no power and no other pair joins it.
			e.Current, e.Power, e.DamageMin, e.DamageMax = nil, 0, 0, 0
		}
	}
	power := areaPowerWord(e.Power)
	if e.DamageMin != 0 || e.DamageMax != 0 {
		rule.DamageMin, rule.DamageMax, rule.Damaging = e.DamageMin, e.DamageMax, true
		// Fire Sacrifice's stored pair is the constructed damage object,
		// already derived from HP/mana/power, not a spell-table column pair.
		power = 0
	}
	return areaLanding{e: e, rule: rule, kept: kept, power: power}, true
}

// areaBodyRule is the rule and power one covered cell applies to a body of side
// tokenSize.
func (w *World) areaBodyRule(rule SpellRule, tokenSize uint8, power int32) (SpellRule, int32) {
	if !areaRow(rule.arm()).footprint {
		return rule, power
	}
	// MAGIC-FIREDIV-047 divides the copied base and spread bytes
	// independently by the actor footprint area. Reconstruct the
	// endpoint only afterwards, so their remainders cannot carry.
	// Each covered cell still performs one ordinary application.
	side := max(int64(tokenSize), 1)
	adjusted := rule
	base, spread := w.spellRow().damageUnder(w.rules, rule, power)
	adjusted.pairFixed, adjusted.fixedBlessWhole = true, w.spellRow().blessWhole(w.rules, rule, power)
	adjusted.DamageMin = int32(base / (side * side))
	adjusted.DamageMax = adjusted.DamageMin + int32(spread/(side*side))
	return adjusted, 0
}

// walkAreaBodies strikes each body the area admits on cells, in the order it
// does, and closes each cell with after.
func (w *World) walkAreaBodies(mode uint8, ci int, rule SpellRule, attaches bool, cells []uint16,
	occupants func(x, y int32) (ground, air []int), strike func(i int), after func(x, y int32)) {
	// Cell order is observable: every ring program paints one cell and walks
	// that cell's occupant slots before producing the next.
	for _, k := range cells {
		x, y := keyCell(k)
		// WHICH LAYERS ARE READ DIFFERS BY MODE (`MAGIC-AREACELL-039`): the
		// cloud pulse reads only `+0x4` (`L05435`), while ring (`L05436`,
		// `L05437`, `L05438`) and blast (`L05439`, `L05440`,
		// `L05441`) read all three in `+0x4`, `+0x8`, `+0xc` order. The third
		// is the registered structure slot; clouds stop after the ground slot.
		ground, air := occupants(x, y)
		groups := [...][]int{ground, air}
		read := len(groups)
		if mode == areaModeCloud {
			read = 1
		}
		for _, group := range groups[:read] {
			for _, i := range group {
				a := w.entities[i]
				if !w.spellActsOn(a, rule) || !w.areaHitAllowed(ci, rule, a) {
					continue
				}
				if !attaches && areaArmBlocks(rule.arm()) {
					continue
				}
				// No walker-level object deduplication. Damage objects apply on
				// each reference; ordinary effects keep attachEffect's own timed
				// replacement/refresh rules (MAGIC-AREAAPPLY-038, UNIT-AREADIRECT-072).
				strike(i)
			}
		}
		after(x, y)
	}
}

// applyStructureSpellAt walks the structure slot after ground and air, and
// applies one Building direct-damage call per current reference. Building's
// spell-2 size divisor is one, not its rectangle (UNIT-AREAHP-073).
func (w *World) applyStructureSpellAt(x, y int32, rule SpellRule, power int32) bool {
	i, ok := w.structureSlots[cellKey(x, y)]
	if !ok {
		return false
	}
	w.applyStructureSpell(&w.structures[i], rule, power)
	w.endFallenStructureAttacks(i)
	return true
}

func (w *World) applyStructureSpell(s *Structure, rule SpellRule, power int32) {
	base, spread := w.spellRow().damageUnder(w.rules, rule, power)
	// A zero spread suppresses the base; a positive spread rolls then loses five.
	damage := int32(0)
	if s.MaxHealth != 0 && spread > 0 {
		damage = max(int32(base)+w.uniform(int32(spread))-5, 0)
	}
	w.removeBuildingCastersOn(s, damage)
	// Do not refuse HP zero: retained aliases still reach the resolver on
	// later visits.
	s.Field42 = uint16(max(0, intmath.Add32(int32(int16(s.Field42)), -damage)))
}

// answerAreaBlow is a blow row's answer on victim ti from caster ci (an index,
// or below zero for a caster the world no longer holds), live and in the
// saved replay. The blow hook runs alone: turn flag, remembered cell and
// diplomacy flip, and no order; a pursuit of the caster comes only from a
// later group pass that finds it a candidate (AI-707, MAGIC-LIGHTDARK-044).
// The second game's hook tests no owner or relation and writes no target, so
// it answers the same for every victim, whatever its owner (R2-ENGINE-985,
// R2-ENGINE-987); a side with no owner runs no hook (flipOnBlow).
// In the Russian build's one-map session a computer caster's area damage on a
// player's unit returns at once (R2-ENGINE-5611).
func (w *World) answerAreaBlow(ci, ti int) {
	if w.quietSessionBlow(ci, ti) {
		return
	}
	w.flipOnBlow(ci, ti, blowArea)
}

func (w *World) areaHitAllowed(ci int, rule SpellRule, target Entity) bool {
	if rule.AreaHits == AreaHitsAll || ci < 0 || ci >= len(w.entities) {
		return true
	}
	caster := w.entities[ci]
	if target.ID == caster.ID || target.Owner != 0 && target.Owner == caster.Owner {
		return false
	}
	return rule.AreaHits != AreaHitsHostile || w.hostileTo(&caster, &target)
}

func entityCoversCell(e *Entity, x, y int32) bool {
	side := footprintSide(e.TokenSize)
	return x >= e.X && y >= e.Y && x < e.X+side && y < e.Y+side
}

// applyPrismaticItem is Prismatic Spray's own arm (MAGIC-SING-019 (g)). Both
// delivery arms apply prismaticVictims' list and answer each victim's cell in
// that order, read before the apply: the drawing tier stamps one figure per
// entry (MAGIC-SPRAY-136). The secondaries pass the caster group's filters;
// the primary bypasses them and passes only the shared target gate, so a body
// above -10 takes its ray (DIV-072).
func (w *World) applyPrismaticItem(ci, ti int, rule SpellRule, power int32, itemCast bool) []CastVictim {
	rule.itemCast = itemCast
	if rule.Delivery == 2 {
		return w.preparePrismatic(ci, ti, rule, power, itemCast)
	}
	if ti < 0 || ti >= len(w.entities) || !w.spellActsOn(w.entities[ti], rule) {
		return nil
	}
	var victims []CastVictim
	for _, id := range w.victimIDs(w.prismaticVictims(ci, ti, rule, power)) {
		i := indexOfEntity(w.entities, id)
		if i < 0 || !w.spellActsOn(w.entities[i], rule) {
			continue
		}
		victims = append(victims, CastVictim{ID: id, X: w.entities[i].X, Y: w.entities[i].Y})
		if w.layPoint(ci, i, rule, power) {
			w.markSpellEffect(i, rule.ID)
			if ci >= 0 && !itemCast {
				w.awardBookCast(ci, rule.ID)
			}
		}
	}
	return victims
}

func (w *World) victimIDs(indices []int) []EntityID {
	ids := make([]EntityID, len(indices))
	for k, i := range indices {
		ids[k] = w.entities[i].ID
	}
	return ids
}

// setCellEffectTime is instant 29's whole arm.
//
// It addresses the six current cell layers. A matching current owner receives
// the new lifetime; overwritten independent objects at that anchor do not.
// A covered cell need not be the owner's anchor. The legacy unshaped mode0
// retains its old anchor-only behavior. Every match on the cell is retimed: the
// arm walks all six slots (TRIG-CELLEFFECT-045, R2-ENGINE-4296).
//
// THE COMPARISON IS AGAINST THE FULL 32-BIT PARAMETER (`TRIG-CELLEFFECT-045`,
// superseding `TRIG-EFFECTTIME-034`'s `(u8)p2`): the arm zero-extends the
// effect's own id BYTE into a register and compares it with the whole dword. An
// authored id of 256 or more therefore matches nothing, where a byte-truncated
// comparison would predict a match. Every shipped node authors 3 or 19.
//
// A DURATION OF ZERO IS WRITTEN AS THE ORIGINAL WRITES IT and is not refused
// here: the store is a word write with no test in front of it. The effect is
// then removed by the next decay pass, which is what an authored 0 asks for. No
// shipped node authors zero — the shipped values are 1, 30000 and 60000.
//
// IT SENDS NOTHING. `TRIG-CELLEFFECT-045` reads the whole 24-instruction body
// and finds no packet helper: instant 29 is invisible until the effect's own
// tick changes what is drawn. This build has nothing to send, so that property
// costs it nothing to keep.
func (w *World) setCellEffectTime(x, y, spell, duration int32) {
	key := cellKey(x, y)
	life := uint16(duration)
	for i := len(w.effects) - 1; i >= 0; i-- {
		e := &w.effects[i]
		if int32(e.Spell) != spell {
			continue
		}
		if e.Mode == 0 && e.Key == key {
			e.Remaining = life
			continue
		} // legacy anchor-only records
		if e.Mode == areaModeCloud && containsKey(e.Cells, key) {
			e.Remaining = life
		}
	}

	if retained := w.savedWorldEffects; retained != nil {
		changed := false
		for _, d := range retained.Areas {
			if d.Root >= 0 && d.Mode == areaModeCloud && int32(d.Spell) == spell && containsKey(d.Cells, key) {
				w.savedSpellEffects[d.Root].AE4C = life
				changed = true
			}
		}
		if changed {
			w.captureSavedGraphAreas()
		}
	}
	// An effect written to zero is removed on the next decay pass rather than
	// here, so the arm leaves the same state whatever order its writes happen
	// in. Nothing between here and that pass reads an area effect at all.
}

// areaPowerWord reads an area's stored power word as signed.
func areaPowerWord(p uint16) int32 { return int32(int16(p)) }
