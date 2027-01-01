package sim

import (
	"cmp"
	"slices"

	"againrom/pkg/rules"
)

// ruleCasting is the event of a main mage's automatic cast.
const (
	ruleCasting     = rules.Casting
	ruleWalkCasting = rules.WalkCasting
)

func (w *World) castingMage() (EntityID, bool) {
	if w.rules.Decision(ruleCasting).Decide == nil {
		return 0, false
	}
	ids := slices.DeleteFunc(w.liveMainHeroes(), func(id EntityID) bool {
		e := &w.entities[indexOfEntity(w.entities, id)]
		return e.OffMap || !skillMage(*e) || !isMage(*e)
	})
	if len(ids) == 0 {
		return 0, false
	}
	return ids[w.tick%uint64(len(ids))], true
}

// castBudget bounds one script's list and holds what it reads once: nothing
// moves while the list is made.
type castBudget struct {
	left  int
	sight autoChoiceSight
	// near are the units some listed spell reaches, in entity order.
	near []int
	// at lists the bodies on each cell, in entity order.
	at     map[cell][]int
	foes   []int
	scored bool
}

func (b *castBudget) visit(n int) bool {
	if b == nil {
		return true
	}
	if n > b.left {
		b.left = -1
		return false
	}
	b.left -= n
	return true
}

func (b *castBudget) spent() bool { return b != nil && b.left < 0 }

// bodiesAt lists the units an area check of a script's list asks of c; without
// a budget every unit is asked.
func (b *castBudget) bodiesAt(w *World, c cell) ([]int, bool) {
	if b == nil {
		return nil, false
	}
	if b.at == nil {
		b.at = map[cell][]int{}
		if b.visit(len(w.entities)) {
			for i := range w.entities {
				if cellRecordHolds(&w.entities[i]) {
					w.listBody(b.at, i, func(cell) bool { return true })
				}
			}
		}
	}
	bodies := b.at[c]
	b.visit(1 + len(bodies))
	return bodies, true
}

// choiceCount and choiceAt are the units an automatic choice reads: every
// unit, or the near ones of a script's list.
func (w *World) choiceCount() int {
	if b := w.walk.castBudget; b != nil {
		return len(b.near)
	}
	return len(w.entities)
}

func (w *World) choiceAt(n int) int {
	if b := w.walk.castBudget; b != nil {
		return b.near[n]
	}
	return n
}

const castTargetLimit = 20

// castVisits bounds the units and cells one list reads, and as many again one
// forecast of it.
const castVisits = 16384

type castOffer struct {
	ti       int
	distance int64
}

type castOffers struct {
	rows  [SpellIDLimit]rules.CastSpell
	rules [SpellIDLimit]SpellRule
	found [SpellIDLimit][]castOffer
}

func (o *castOffers) add(w *World, ci, ti int, rule SpellRule) {
	if rule.ID >= SpellIDLimit || !w.walk.castBudget.visit(1) {
		return
	}
	t := &w.entities[ti]
	if o.rows[rule.ID].ID == 0 || rule.Restorative && !rule.Damaging && len(o.found[rule.ID]) > 0 ||
		!spellTargetable(*t, rule) || w.castBeginRefusal(ci, uint32(rule.ID), castAim{target: t.ID}, false) != "" {
		return
	}
	o.found[rule.ID] = append(o.found[rule.ID], castOffer{ti, cellOf(&w.entities[ci]).chebyshevTo(cellOf(t))})
}

// targets are the nearest units found for row id that its area check admits.
func (o *castOffers) targets(w *World, ci, id int) []rules.Unit {
	found, rule := o.found[id], o.rules[id]
	if len(found) == 0 {
		return nil
	}
	slices.SortFunc(found, func(a, b castOffer) int {
		return cmp.Or(cmp.Compare(a.distance, b.distance), cmp.Compare(a.ti, b.ti))
	})
	scores := func(EntityID) bool { return true }
	if row := w.spellRow().second(rule); row.scoreRadius > 0 {
		scores = w.areaScorer(ci, row)
	}
	var units []rules.Unit
	for _, f := range slices.Compact(found) {
		if t := &w.entities[f.ti]; !w.unsafeArea(ci, f.ti, rule) && scores(t.ID) {
			units = append(units, ruleUnit(t))
		}
		if len(units) == castTargetLimit || w.walk.castBudget.spent() {
			break
		}
	}
	return units
}

func supportChoice(rule SpellRule) bool {
	arm := spellArmOf(rule.arm())
	return !arm.summon && !goesAtFoes(rule) && !arm.controlSpirit
}

func (w *World) castOptions(ci int, kind rules.EventKind) []rules.CastSpell {
	walking := kind == ruleWalkCasting
	caster := w.entities[ci]
	var offers castOffers
	var power [SpellIDLimit]int32
	var reach int64
	for id := uint16(1); id < SpellIDLimit; id++ {
		if !knowsSpell(caster, uint32(id)) {
			continue
		}
		rule, p, refusal := w.bookCastRow(caster, uint32(id), castAim{})
		if refusal != "" || !CastsUnbidden(rule) || !bookAffords(caster, rule) || walking && !supportChoice(rule) {
			continue
		}
		s := &offers.rows[id]
		var level int32
		if rule.School < skillSlots {
			level = caster.Skill[rule.School]
		}
		row, cells := bookSpellAt(w.SpellGame(), w.rules, rule, level, p)
		*s = rules.CastSpell{ID: id, Word: row.Word, Cost: row.Cost, School: rule.School, Level: level, Range: row.Range, Attack: attacksFoes(rule)}
		offers.rules[id], power[id] = rule, p
		reach = max(reach, cells)
	}
	if b := w.walk.castBudget; b != nil && b.visit(len(w.entities)) {
		for i := range w.entities {
			if w.withinCastReach(&caster, &w.entities[i], reach, reachChoice) {
				b.near = append(b.near, i)
			}
		}
	}
	support := false
	for id, rule := range offers.rules {
		if offers.rows[id].ID == 0 {
			continue
		}
		if !supportChoice(rule) {
			w.autoBookTarget(ci, rule, power[id], &offers)
		} else {
			support = true
		}
	}
	if support && w.AutoCast(caster.Owner).Level() != 0 && w.supportAllowed(ci) {
		w.visitSupport(ci, &offers)
	}
	if support && walking {
		for _, rule := range w.autoCastOrderAt(ci, true) {
			if rule.ID >= SpellIDLimit || offers.rows[rule.ID].ID == 0 {
				continue
			}
			target, ok := w.autoCastTarget(ci, rule)
			if !ok {
				continue
			}
			if _, standing := effectIndex(w.attached, target, rule.ID); standing && !rule.Restorative {
				continue
			}
			offers.add(w, ci, indexOfEntity(w.entities, target), rule)
		}
	}
	var spells []rules.CastSpell
	for id, row := range offers.rows {
		if row.Targets = offers.targets(w, ci, id); len(row.Targets) != 0 {
			spells = append(spells, row)
		}
	}
	if w.walk.castBudget.spent() {
		return nil
	}
	return spells
}

// restHealWaits reports a mage his player ordered onto no victim whose support
// has a heal to give, where the idle heal is a step of support (healArmIdles).
func (w *World) restHealWaits(ci int, spells []rules.CastSpell) bool {
	if healArmIdles[w.game.healArm] || w.holdsOrderedVictim(w.entities[ci]) {
		return false
	}
	heal := w.spellIDOfArm(autoCastRoleArm(autoCastHealer))
	return slices.ContainsFunc(spells, func(s rules.CastSpell) bool { return s.ID == heal })
}

// scriptBarred reports what keeps a script from acting for unit i: a command,
// a retreat, a building in use or a computer's control.
func (w *World) scriptBarred(i int, walking bool) bool {
	e := &w.entities[i]
	return !walking && underCommand(*e) || e.ActorState == actorStateRetreat || w.usingStructure(e.ID) || w.computerControlledUnit(*e)
}

func (w *World) finishingStep(i int) bool {
	e := &w.entities[i]
	return e.Transit == 1 && (!e.Stride.Present || e.Stride.StepX != 0 || e.Stride.StepY != 0) || w.savedStepActive(e.ID)
}

func (w *World) walkCastMoment(i int) bool {
	e := &w.entities[i]
	if m := w.motionFor(e.ID); m != nil && m.Current && !m.Position.centred() {
		return false
	}
	return e.HasTarget && (e.X != e.TargetX || e.Y != e.TargetY) && !e.HasAttackTarget &&
		!e.HasEscortTarget && e.PendingOrder.Kind == PendingNone && w.autoCastReady(i) &&
		w.rom2ActivityMask().actorActive(e)
}

func (w *World) castByRule(ci int, kind rules.EventKind) bool {
	e := &w.entities[ci]
	walking := kind == ruleWalkCasting
	if !w.liveMainHero(e) || !skillMage(*e) || w.autoCastBars(ci) || e.ActorState == actorStateSupport || w.scriptBarred(ci, walking) {
		return false
	}
	d := w.rules.Decision(kind)
	if walking && w.ruleCalls[kind] >= d.Calls {
		return false
	}
	budget := castBudget{left: castVisits}
	w.walk.castBudget = &budget
	event := rules.Event{By: new(int), Tick: w.tick, Hero: ruleUnit(e), Spells: w.castOptions(ci, kind)}
	w.walk.castBudget = nil
	if len(event.Spells) != 0 {
		if !walking {
			event.Attacks = w.castForecast(ci, &budget, event.Spells)
		}
		event.HealCost = w.reserveHealCost(ci)
	}
	reject := func(reason string) bool {
		if d.Reject != nil {
			d.Reject(event, reason)
		}
		return false
	}
	if budget.spent() {
		return reject("cast visit limit")
	}
	if len(event.Spells) == 0 || !walking && w.restHealWaits(ci, event.Spells) {
		return false
	}
	return w.askRule(kind, d, event, func(answer int64, change rules.Change) bool {
		if answer == 0 {
			w.applyRuleChange(e.ID, change)
			return true
		}
		spell, target, led := rules.SplitCast(answer)
		if !led || walking {
			if _, _, listed := event.CastChoice(answer); !listed {
				return reject("expected a listed spell and target")
			}
			if !w.startUnbidden(ci, Cast(e.ID, EntityID(target), SpellID(spell)), w.castOrder) {
				return false
			}
		} else {
			offers, ok := event.Attacks()
			if !ok {
				return reject("cast visit limit")
			}
			at := slices.IndexFunc(offers, func(o rules.CastAttack) bool { return o.Lead && o.Spell == spell && o.Target == target })
			if at < 0 {
				return reject("expected an offered lead")
			}
			if !w.castOrder(ci, CastAt(e.ID, SpellID(spell), CellPoint{X: offers[at].X, Y: offers[at].Y})) {
				return false
			}
		}
		w.applyRuleChange(EntityID(event.Hero.ID), change)
		if d.Trace != nil {
			d.Trace(event, answer, 0)
		}
		return true
	}) != 0
}
