package sim

import (
	"slices"

	"againrom/pkg/rules"
)

// castForecast is what each attack of a script's list would do, made once and
// only when the script asks. It runs the resolver's own stages with every roll
// at its middle, draws nothing and writes nothing. It has a visit allowance of
// its own beside the list's and answers false where that is not enough.
func (w *World) castForecast(ci int, budget *castBudget, spells []rules.CastSpell) func() ([]rules.CastAttack, bool) {
	var offers []rules.CastAttack
	made := false
	return func() ([]rules.CastAttack, bool) {
		if !made {
			made = true
			held := w.walk.castBudget
			w.walk.castBudget, budget.left = budget, castVisits
			offers = w.attackOffers(ci, spells)
			w.walk.castBudget = held
		}
		if budget.spent() {
			return nil, false
		}
		return offers, true
	}
}

// spellForecast holds what one list's offers read alike.
type spellForecast struct {
	w     *World
	ci    int
	stamp []byte
	// burning are the seen cells of the damaging areas that stand.
	burning map[uint16]bool
	// lost and attached are one offer's: the health taken from each enemy and
	// the bodies an effect already landed on.
	lost              map[int]int64
	attached, friends map[int]bool
	offer             *rules.CastAttack
}

// movedUnit is a unit taken to stand with its aim cell on (x, y).
// movedUnit is a walker where a lead expects him. He is late when the area's
// first strike comes after the step he is in as it lands.
type movedUnit struct {
	ti   int
	x, y int32
	late bool
}

func (w *World) attackOffers(ci int, spells []rules.CastSpell) []rules.CastAttack {
	f := spellForecast{w: w, ci: ci, lost: map[int]int64{}, attached: map[int]bool{}, friends: map[int]bool{}}
	b := w.walk.castBudget
	if b.sight.set == nil {
		set := w.autoCastObservers(ci)
		b.sight.set = &set
	}
	f.stamp = b.sight.set.stamp
	f.burning = f.damagingCells()
	var out []rules.CastAttack
	for _, s := range spells {
		if !s.Attack {
			continue
		}
		rule, power, refusal := w.bookCastRow(w.entities[ci], uint32(s.ID), castAim{})
		if refusal != "" {
			continue
		}
		for _, t := range s.Targets {
			ti := indexOfEntity(w.entities, EntityID(t.ID))
			if ti < 0 || !b.visit(1) {
				continue
			}
			o := rules.CastAttack{Spell: s.ID, Target: t.ID, Cost: s.Cost, Level: s.Level, HP: t.HP}
			if !rule.Area {
				if f.point(&o, ti, rule, power) {
					out = append(out, o)
				}
				continue
			}
			x, y := w.unitAimCell(&w.entities[ti])
			direct := o
			if f.area(&direct, rule, power, x, y, nil) {
				out = append(out, direct)
			}
			moved, ok := w.leadCell(ci, ti, rule, power, f.stamp)
			lx, ly := moved.x, moved.y
			if !ok || lx == x && ly == y || !w.leadLegal(ci, rule, power, &moved) {
				continue
			}
			led := o
			led.Lead, led.X, led.Y = true, lx, ly
			if f.area(&led, rule, power, lx, ly, &moved) {
				out = append(out, led)
			}
		}
		if b.spent() {
			return nil
		}
	}
	return out
}

func (f *spellForecast) begin(o *rules.CastAttack) {
	f.offer = o
	clear(f.lost)
	clear(f.attached)
}

// take counts loss against enemy i, up to the health he has.
func (f *spellForecast) take(i int, loss int64) {
	w := f.w
	caster, t := &w.entities[f.ci], &w.entities[i]
	if loss <= 0 || !w.hostileTo(caster, t) || !w.autoChoiceSees(f.ci, i, &autoChoiceSight{}) {
		return
	}
	room := int64(max(t.HP, 0))
	if t.Undying {
		room = max(int64(t.HP)-int64(undyingHealthFloor), 0)
	}
	had := f.lost[i]
	f.lost[i] = min(had+loss, room)
	f.offer.Damage += f.lost[i] - had
}

func (f *spellForecast) mark(x, y int32) {
	if f.burning[cellKey(x, y)] {
		f.offer.Overlap = true
	}
}

// point is a spell that lands on units: one, or a fan's victims.
func (f *spellForecast) point(o *rules.CastAttack, ti int, rule SpellRule, power int32) bool {
	w := f.w
	f.begin(o)
	victims := []int{ti}
	if spellArmOf(rule.arm()).prismatic {
		// The list's own candidates: a forecast spends no attack notice.
		cands := w.scoreCandidates(f.ci)
		if !w.spellActsOn(w.entities[ti], rule) || !w.walk.castBudget.visit(len(cands)) {
			return !w.walk.castBudget.spent()
		}
		victims = w.prismaticPick(f.ci, ti, rule, power, cands)
	}
	for _, i := range victims {
		loss, told := w.pointLoss(f.ci, i, rule, power)
		if !told {
			return false
		}
		f.take(i, loss)
		if w.sameSide(f.ci, i) {
			o.Friends++
		}
		f.mark(w.entities[i].X, w.entities[i].Y)
	}
	return true
}

// pointLoss is layPoint's health change on unit i, through the payload a flight
// freezes at its release.
func (w *World) pointLoss(ci, i int, rule SpellRule, power int32) (int64, bool) {
	t := w.entities[i]
	if rule.Delivery == 1 && pointEffectNeedsOwner(rule) && t.Owner == 0 {
		return 0, true
	}
	if rule.Delivery != 2 {
		return w.payloadLoss(ci, i, rule, power)
	}
	if !w.reachesUnit(&t) || !w.spellReleasesAt(t, rule) {
		return 0, true
	}
	rule.Delivery = 1
	frozen := w.flightPayload(rule, power, i)
	if frozen == nil {
		return w.payloadLoss(ci, i, rule, power)
	}
	read, ok := readSavedPayload(w, frozen)
	switch {
	case !ok:
		return w.payloadLoss(ci, i, rule, power)
	case read.direct:
		w.applySavedDirectDamage(&rule, frozen, power)
		return w.payloadLoss(ci, i, rule, 0)
	case !w.spellActsOn(t, rule):
		return 0, true
	}
	return w.effectLoss(i, rule, read.kind, read.mag, read.dur, read.mode)
}

// payloadLoss is the health one application of rule takes from unit ti, or
// false where it cannot be told.
func (w *World) payloadLoss(ci, ti int, rule SpellRule, power int32) (int64, bool) {
	if !w.spellActsOn(w.entities[ti], rule) || w.runeStopsCast(ci, rule) {
		return 0, true
	}
	switch payloadOf(rule) {
	case payloadDrain:
		amount, _ := w.drainTaken(ci, ti, rule, power, middleDraw)
		return amount, true
	case payloadDamage:
		base, spread := w.payloadPair(ci, rule, power)
		amount, _ := w.resolvedSpellDamage(ti, base, spread, rule.School, middleDraw)
		return amount, true
	case payloadEffect:
		kind, mag, duration, mode := w.builtEffect(ci, ti, rule, spellArmOf(rule.arm()), power)
		return w.effectLoss(ti, rule, kind, mag, duration, mode)
	}
	return 0, false
}

// effectLoss is the health a built effect takes as it lands: a poison's first
// change and the pulse of the same step. Another change of health is not told.
func (w *World) effectLoss(ti int, rule SpellRule, kind EffectKind, mag int32, duration uint16, mode EffectMode) (int64, bool) {
	if kind == EffectNone {
		return 0, true
	}
	if !areaRow(rule.arm()).poison || mode&EffectContinuous == 0 {
		return 0, kind != EffectHealth
	}
	if !effectIsTimed(mode) {
		return 0, false
	}
	landed := ActiveEffect{Mode: mode, Remaining: duration, Magnitude: w.landingMagnitude(ti, rule, kind, mag)}
	if i, ok := effectIndex(w.attached, w.entities[ti].ID, rule.ID); ok {
		held := w.spellRow().renewal(rule, w.attached[i], landed.Magnitude, duration, mode)
		if !held.restarts {
			return 0, true
		}
		landed.Mode, landed.Magnitude, landed.Remaining = w.attached[i].Mode, held.magnitude, held.duration
	}
	bites := int64(0)
	if !w.spellRow().second(rule).skipsFirstHealth {
		bites++
	}
	if landed.pulsesNow() {
		bites++
	}
	return bites * max(poisonDamage(landed.Magnitude, w.entities[ti].Protection[1]), 0), true
}

// area is what an area laid on (x, y) does at its first impact: a blast, the
// first stage of a staged program, or a cloud's first pulse.
func (f *spellForecast) area(o *rules.CastAttack, rule SpellRule, power int32, x, y int32, moved *movedUnit) bool {
	w := f.w
	if w.areaLandingRefusal(rule, uint16(power), x, y) != "" {
		return false
	}
	f.begin(o)
	caster := w.entities[f.ci]
	e := areaRecord(rule, uint16(power), caster.ID, true, areaModeFor(rule), caster.X, caster.Y, x, y)
	w.blessArea(&e, rule)
	shape := areaRule(e, rule)
	var cells []uint16
	switch e.Mode {
	case areaModeBlast:
		cells = w.blastCellsInMap(x, y, int32(shape.Radius))
	case areaModeRing:
		if ringStageDraws(shape.arm()) {
			return false
		}
		cells = w.ringStageCells(e, 0)
	default:
		paint := w.cloudPaintCells(shape, x, y, e.Direction, int32(shape.Radius))
		cells = w.cloudPulseCellsWithPaint(e.Key, shape.arm(), int32(shape.Radius), paint)
	}
	// A walker goes round a wall, or an area one cell about its centre, that
	// stands before it strikes him.
	if moved != nil && moved.late && (rule.Distribution == distributionWall || rule.Radius < 2) {
		return false
	}
	for _, k := range cells {
		f.mark(keyCell(k))
	}
	// A staged program reaches further than its first stage; any other shape's
	// own bodies are those the walk below strikes.
	clear(f.friends)
	if e.Mode == areaModeRing {
		w.ownBodiesIn(f.ci, x, y, rule, func(i int) { f.friends[i] = true })
		o.Friends = int32(len(f.friends))
	}
	land, ok := w.areaPayloadOf(e, shape)
	if !ok {
		return true
	}
	rule = land.rule
	attaches, told := land.kept.kind != EffectNone, true
	w.walkAreaBodies(land.e.Mode, f.ci, rule, attaches, cells, w.occupantsWith(moved), func(i int) {
		if e.Mode != areaModeRing && !f.friends[i] && w.sameSide(f.ci, i) {
			f.friends[i] = true
			o.Friends++
		}
		var loss int64
		known, effect := true, attaches
		if attaches {
			kept := land.kept
			loss, known = w.effectLoss(i, rule, kept.kind, kept.mag, kept.dur, kept.mode)
		} else {
			adjusted, p := w.areaBodyRule(rule, w.entities[i].TokenSize, land.power)
			effect = payloadOf(adjusted) == payloadEffect
			loss, known = w.payloadLoss(f.ci, i, adjusted, p)
		}
		told = told && known
		// A second cell renews a standing effect and changes no health.
		if effect && f.attached[i] {
			return
		}
		f.attached[i] = effect
		f.take(i, loss)
	}, func(int32, int32) {})
	return told
}

// occupantsWith is cellLayerOccupants with moved standing where it is led to.
func (w *World) occupantsWith(moved *movedUnit) func(x, y int32) (ground, air []int) {
	if moved == nil {
		return w.cellLayerOccupants
	}
	return func(x, y int32) (ground, air []int) {
		ground, air = w.cellLayerOccupants(x, y)
		other := func(i int) bool { return i == moved.ti }
		groups := [2][]int{slices.DeleteFunc(ground, other), slices.DeleteFunc(air, other)}
		t := &w.entities[moved.ti]
		ax, ay := w.unitAimCell(t)
		left, top, side := moved.x-(ax-t.X), moved.y-(ay-t.Y), footprintSide(t.TokenSize)
		if x >= left && x < left+side && y >= top && y < top+side {
			layer := t.Domain.layer()
			groups[layer] = append(groups[layer], moved.ti)
		}
		return groups[0], groups[1]
	}
}

// walking reports a unit seen to walk: inside a step, or between two steps of a
// walk that has not reached its cell.
func (e *Entity) walking() bool {
	s := e.Stride
	return e.stepping() || s.Present && e.HasTarget && e.X == s.ToX && e.Y == s.ToY && (e.X != e.TargetX || e.Y != e.TargetY)
}

// leadCell is where the walk ti shows puts its aim cell when a cast at a cell
// lands: the wind-up, then the flight to that cell, along the stride's own
// positions, stopping at a destination in sight and before any cell out of it.
func (w *World) leadCell(ci, ti int, rule SpellRule, power int32, stamp []byte) (movedUnit, bool) {
	t := w.entities[ti]
	if !t.walking() || t.TransitTotal == 0 {
		return movedUnit{}, false
	}
	caster := w.entities[ci]
	x, y := w.unitAimCell(&t)
	// Each round times the cast to the cell the last one led to.
	moved := movedUnit{ti: ti, x: x, y: y}
	for range leadRounds {
		h, _ := w.castAimHeading(ci, 0, true, x, y)
		ticks := turnTicks(caster, h) + int32(castWindupTicks(caster))
		if rule.Delivery == 2 {
			ticks += int32(w.spellDeliveryRemaining(spellDelivery{Caster: caster.ID, HasCaster: true,
				FromX: caster.X, FromY: caster.Y, X: x, Y: y, Rule: rule, AtCell: true}))
		}
		wait := int32(0)
		if rule.Area {
			wait = w.areaWait(rule, uint16(power))
		}
		landed, _, _ := w.walkAhead(&t, ticks, stamp)
		// A lasting area first strikes before the walk of its tick.
		s, elapsed, total := w.walkAhead(&t, ticks+max(wait-1, 0), stamp)
		nx, ny := s.FromX, s.FromY
		if off := wideOffset(t.TokenSize); off != 0 {
			fx, fy := s.finePoint(elapsed, total)
			nx, ny = (fx+off)>>8, (fy+off)>>8
		} else if s.committed(elapsed, total) {
			nx, ny = s.ToX, s.ToY
		}
		moved.x, moved.y = nx, ny
		moved.late = wait > 0 && (nx != landed.FromX || ny != landed.FromY) && (nx != landed.ToX || ny != landed.ToY)
		if nx == x && ny == y {
			break
		}
		x, y = nx, ny
	}
	return moved, true
}

const leadRounds = 6

// walkAhead is the stride walking unit t is in after ticks more steps, the one
// it shows repeated cell by cell, and how far into it he is.
func (w *World) walkAhead(t *Entity, ticks int32, stamp []byte) (NativeStride, int32, int32) {
	s := t.Stride
	total := int32(t.TransitTotal)
	elapsed := total - int32(t.Transit) + ticks
	dx, dy := s.ToX-s.FromX, s.ToY-s.FromY
	for range elapsed / total {
		next := cell{x: s.ToX + dx, y: s.ToY + dy}
		if t.HasTarget && s.ToX == t.TargetX && s.ToY == t.TargetY || !w.sightShows(stamp, next) {
			return s, total, total
		}
		s.FromX, s.FromY, s.ToX, s.ToY = s.ToX, s.ToY, next.x, next.y
	}
	return s, elapsed % total, total
}

// leadLegal reports a led cell the book admits, the area lands on, no body of
// the caster's own side forbids and, where the game scores the square around a
// target, scores for the cast.
func (w *World) leadLegal(ci int, rule SpellRule, power int32, moved *movedUnit) bool {
	x, y := moved.x, moved.y
	if w.castBeginRefusal(ci, uint32(rule.ID), castAim{x: x, y: y, atCell: true}, false) != "" ||
		w.areaLandingRefusal(rule, uint16(power), x, y) != "" || w.unsafeAreaAt(ci, x, y, rule) {
		return false
	}
	radius := w.spellRow().second(rule).scoreRadius
	return radius == 0 || w.scoreSquare(ci, x, y, radius, w.occupantsWith(moved)) > 0
}

// damagingCells are the cells in sight where a damaging area stands.
func (f *spellForecast) damagingCells() map[uint16]bool {
	w := f.w
	out := map[uint16]bool{}
	for _, e := range w.CellEffects() {
		rule, ok := w.findSpell(uint32(e.Spell))
		if !ok || !rule.Damaging && !areaRow(rule.arm()).poison || !w.walk.castBudget.visit(len(e.Cells)) {
			continue
		}
		for _, c := range e.Cells {
			if w.sightShows(f.stamp, cell{x: c[0], y: c[1]}) {
				out[cellKey(c[0], c[1])] = true
			}
		}
	}
	return out
}

// reserveHealCost is the least mana a heal of the mage's automatic choice
// costs, with or without a patient; 0 where the book or the player's settings
// leave him none.
func (w *World) reserveHealCost(ci int) int32 {
	caster := w.entities[ci]
	if !healArmIdles[w.game.healArm] && w.AutoCast(caster.Owner)&autoCastTiers[0].bit == 0 {
		return 0
	}
	var least int32
	for id := uint16(1); id < SpellIDLimit; id++ {
		if !knowsSpell(caster, uint32(id)) {
			continue
		}
		rule, _, refusal := w.bookCastRow(caster, uint32(id), castAim{})
		if refusal != "" || !rule.Restorative || rule.Damaging || !CastsUnbidden(rule) {
			continue
		}
		if least == 0 || rule.ManaCost < least {
			least = rule.ManaCost
		}
	}
	return least
}
