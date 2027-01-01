package sim

import (
	"slices"

	"againrom/pkg/intmath"
	"againrom/pkg/rules"
)

const (
	ruleItemUsed    = rules.ItemUsed
	ruleGearChanged = rules.GearChanged
)

// lossCause is what took health. lossEffect is a spell that lowers it with an
// effect of its own, for which the game pays no award. lossScript is a call of a
// script, and the word for its spell: the scripts are asked about it and told nothing.
type lossCause uint8

const (
	lossBlow lossCause = iota
	lossSpell
	lossPoison
	lossEffect
	lossScript
)

var lossWords = [...]string{lossBlow: "blow", lossSpell: "spell", lossPoison: "poison", lossEffect: "spell", lossScript: "script"}

// harm is health about to be taken: rolled before armour and every resistance,
// amount after them.
type harm struct {
	cause          lossCause
	spell          uint16
	rolled, amount int64
}

// dealt is what the scripts leave of the harm unit ai, below 0 for none, is
// about to do to unit ti. missed: a script turns it into a miss.
func (w *World) dealt(ai, ti int, h harm) (amount int64, missed bool) {
	if w.removedNow(w.entities[ti].ID) {
		return 0, true
	}
	if h.amount <= 0 || !w.rules.Listens(rules.BeforeDamage) {
		return h.amount, false
	}
	amount, missed = w.askHarm(ai, ti, h)
	if w.removedNow(w.entities[ti].ID) {
		return 0, true
	}
	return amount, missed
}

// askHarm asks for each loss noteLoss would tell of, and for that of a script.
func (w *World) askHarm(ai, ti int, h harm) (amount int64, missed bool) {
	t := &w.entities[ti]
	if !w.scripted.inStep || !untornActor(t) || !t.canLoseHealth() {
		return h.amount, false
	}
	d := w.rules.Decision(rules.BeforeDamage)
	cause := h.cause
	if w.scripted.quiet {
		cause = lossScript
	}
	e := rules.Event{Cause: lossWords[cause], Tick: w.tick, NoHero: true, Enemy: ruleUnit(t), Damage: h.amount, Rolled: h.rolled}
	if w.ruleCalls[rules.BeforeDamage] >= d.Calls {
		d.Decide(e, true)
		return h.amount, false
	}
	if h.cause != lossBlow {
		e.Spell = w.spellWord(int(h.spell))
	}
	if ai >= 0 && !w.entities[ai].OffMap {
		e.Hero, e.NoHero = ruleUnit(&w.entities[ai]), false
		e.Side = func() ([]rules.Unit, int32) {
			return w.experienceParty(ai), w.lossCredit(ai, ti, h.cause, h.spell).slot
		}
	}
	return rules.HarmLeft(w.askRule(rules.BeforeDamage, d, e, nil), h.amount)
}

// effectHarm is what the scripts leave of amount, the health the effect of
// spell is about to change in unit ti, who stood at health stood before it.
func (w *World) effectHarm(caster EntityID, ti int, kind EffectKind, amount int32, spell uint16, stood int32) int32 {
	if kind == EffectHealth && amount < 0 && w.removedNow(w.entities[ti].ID) {
		return 0
	}
	if kind != EffectHealth || amount >= 0 || spell == 0 || !w.rules.Listens(rules.BeforeDamage) {
		return amount
	}
	// What a renewal has just given back is no loss.
	back := max(int64(w.entities[ti].HP)-int64(stood), 0)
	loss := -int64(amount) - back
	if loss <= 0 {
		return amount
	}
	left, _ := w.dealt(indexOfEntity(w.entities, caster), ti, harm{lossEffect, spell, loss, loss})
	return intmath.Clamp32(-left - back)
}

// stepFact is one loss of health, or one unit a spell reached, the scripts
// still have to hear of. It names the units by id: a script that runs before it
// may move their indexes.
type stepFact struct {
	attacker, target EntityID
	// struck tells that attacker names a unit.
	struck, felled bool
	cause          lossCause
	spell          uint16
	slot, level    int32
	lost, healed   int64
	// hit tells a reached unit from a loss, stands that the spell left its
	// effect on it, friend that it was no enemy of the attacker.
	hit, stands, friend bool
}

// stepFacts are the facts of the running step in the order they happened, as
// many of each kind as its event has calls. The over words tell of more.
type stepFacts struct {
	list                           []stepFact
	used                           []itemUse
	gear                           []heroGear
	losses, hits                   int
	lossesOver, hitsOver, usedOver bool
	// area is the mode of the area pass that runs, 0 for none. Its hits stand
	// from tail on, behind all its losses.
	area    uint8
	tail    int
	running spellRun
}

// itemUse records what a unit spent and how much health it gained.
type itemUse struct {
	unit   EntityID
	word   string
	healed int64
}

func (w *World) noteItemUsed(i int, item *ItemInstance, healed int64) {
	if !w.scripted.inStep || w.scripted.words == nil || !w.rules.Listens(ruleItemUsed) {
		return
	}
	f := &w.scripted.facts
	if len(f.used) >= int(w.rules.Decision(ruleItemUsed).Calls) {
		f.usedOver = true
		return
	}
	spent := *item
	f.used = append(f.used, itemUse{w.entities[i].ID, w.scripted.words.ItemWord(&spent), healed})
}

// heroGear holds a hero's worn pieces in slot order at the start of the step.
type heroGear struct {
	id     EntityID
	pieces []gearPiece
}

type gearPiece struct {
	slot    int
	word    string
	effects []ItemEffect
}

func (p gearPiece) same(other gearPiece) bool {
	return p.word == other.word && itemEffectsEqual(p.effects, other.effects)
}

func (w *World) gearPiece(slot int, item *ItemInstance) gearPiece {
	return gearPiece{slot, w.scripted.words.ItemWord(item), item.Effects}
}

func (w *World) gearAt(i, slot int) gearPiece {
	item := w.wornItem(i, slot)
	return w.gearPiece(slot, &item)
}

func (w *World) wornGear(i int) (pieces []gearPiece) {
	v := w.viewOf(i)
	for place, item := range Worn(v.worn, v.places...) {
		if !bareHand(item) {
			pieces = append(pieces, w.gearAt(i, place+1))
		}
	}
	return pieces
}

func (w *World) keepGear() {
	if !w.rules.Listens(ruleGearChanged) || w.scripted.words == nil {
		return
	}
	f := &w.scripted.facts
	for _, id := range w.liveMainHeroes() {
		if i := w.standingOnMap(id); i >= 0 {
			f.gear = append(f.gear, heroGear{id, w.wornGear(i)})
		}
	}
}

// Update the original piece where it began the step. A newly equipped
// replacement still counts as a change even if a script enchants it.
func (w *World) renewGear(i, slot int, was *ItemInstance) {
	for k := range w.scripted.facts.gear {
		g := &w.scripted.facts.gear[k]
		if g.id != w.entities[i].ID {
			continue
		}
		old := w.gearPiece(slot, was)
		at := -1
		for j, p := range g.pieces {
			if !p.same(old) {
				continue
			}
			if p.slot == slot {
				at = j
				break
			}
			if at < 0 {
				at = j
			}
		}
		if at >= 0 {
			item := w.wornItem(i, slot)
			g.pieces[at] = w.gearPiece(g.pieces[at].slot, &item)
		}
		return
	}
}

// Pair equal pieces in place first, then pair moves one for one. The
// remaining pieces on either side are still in place order.
func gearChanges(before, now []gearPiece) (putOn, takenOff []string) {
	var stayed, moved [lastWornSlot + 1]bool
	j := 0
	for _, old := range before {
		for j < len(now) && now[j].slot < old.slot {
			j++
		}
		if j < len(now) && now[j].slot == old.slot {
			stayed[old.slot] = old.same(now[j])
		}
	}
	for _, old := range before {
		if stayed[old.slot] {
			continue
		}
		at := slices.IndexFunc(now, func(p gearPiece) bool {
			return !stayed[p.slot] && !moved[p.slot] && old.same(p)
		})
		if at < 0 {
			takenOff = append(takenOff, old.word)
		} else {
			moved[now[at].slot] = true
		}
	}
	for _, p := range now {
		if !stayed[p.slot] && !moved[p.slot] {
			putOn = append(putOn, p.word)
		}
	}
	return putOn, takenOff
}

// spellRun is the one application of a spell that runs, kept for on_spell_hit.
type spellRun struct {
	on, struck       bool
	attacker, target EntityID
	spell            uint16
	took, gave       int64
	// stands and laid: the effect is on the target, and was not before.
	stands, laid bool
}

// add counts health the running application took, below 0 for health it gave.
func (r *spellRun) add(lost int64) {
	if !r.on {
		return
	}
	r.took += max(lost, 0)
	r.gave -= min(lost, 0)
}

// noteLoss keeps what unit ti, who stood as before, has just lost to unit ai,
// below 0 for none. Nothing is told here: the act that hurts is half done.
func (w *World) noteLoss(ai, ti int, before *Entity, cause lossCause, spell uint16) {
	if cause == lossScript {
		return
	}
	w.scripted.facts.running.add(int64(before.HP) - int64(w.entities[ti].HP))
	if w.rules.Listens(rules.Damage) && !w.scripted.quiet {
		w.keepLoss(ai, ti, before, cause, spell)
	}
}

func (w *World) keepLoss(ai, ti int, before *Entity, cause lossCause, spell uint16) {
	e, kept := &w.entities[ti], &w.scripted.facts
	lost := int64(before.HP) - int64(e.HP)
	if lost <= 0 || !w.scripted.inStep || !untornActor(before) {
		return
	}
	if kept.losses >= int(w.rules.Decision(rules.Damage).Calls) {
		kept.lossesOver = true
		return
	}
	l := stepFact{target: e.ID, felled: before.Alive() && !e.Alive(), cause: cause, spell: spell, lost: lost}
	if ai >= 0 {
		l.attacker, l.struck = w.entities[ai].ID, true
		c := w.lossCredit(ai, ti, cause, spell)
		l.slot, l.level = c.slot, c.level
	}
	at := len(kept.list)
	if kept.area != 0 {
		at = kept.tail
		kept.tail++
	}
	kept.list = slices.Insert(kept.list, at, l)
	kept.losses++
}

// lossCredit is the skill of unit ai that a loss of unit ti trains, by the
// award the game itself pays for it.
func (w *World) lossCredit(ai, ti int, cause lossCause, spell uint16) skillCredit {
	if cause == lossEffect || cause == lossScript || w.scripted.quiet || !w.deedCounts(ai, ti) {
		return skillCredit{}
	}
	if cause != lossBlow {
		return w.schoolCredit(ai, ti, spell)
	}
	c, _ := w.skillCredit(ai, 0, ti, true, false)
	return c
}

// schoolCredit is the skill spell trains in unit ai against unit ti, below 0
// for no opponent.
func (w *World) schoolCredit(ai, ti int, spell uint16) skillCredit {
	rule, ok := w.findSpell(uint32(spell))
	if !ok {
		return skillCredit{}
	}
	named, admitted := w.spellSkill(ai, rule)
	c, _ := w.skillCredit(ai, named, ti, admitted, false)
	return c
}

// beginSpell opens the application of rule by unit ci, below 0 for none, to
// unit ti. A spell that moves or makes a unit reaches none.
func (w *World) beginSpell(ci, ti int, rule SpellRule) {
	if !w.rules.Listens(rules.SpellHit) || !w.scripted.inStep || w.scripted.quiet {
		return
	}
	switch payloadOf(rule) {
	case payloadTeleport, payloadRaise, payloadSummon:
		return
	}
	r := spellRun{on: true, target: w.entities[ti].ID, spell: rule.ID}
	if ci >= 0 && ci < len(w.entities) {
		r.attacker, r.struck = w.entities[ci].ID, true
	}
	w.scripted.facts.running = r
}

// endSpell closes the running application and keeps its hit. The pass of an
// area is one hit for each unit. A cloud or wall that stays hits with an effect
// it has newly laid alone; what it takes is a loss.
func (w *World) endSpell(applied bool) {
	f := &w.scripted.facts
	r := f.running
	if !r.on {
		return
	}
	f.running = spellRun{}
	if !applied || f.area == areaModeCloud && !r.laid {
		return
	}
	if f.area != 0 {
		for i := f.tail; i < len(f.list); i++ {
			if h := &f.list[i]; h.target == r.target {
				h.lost, h.healed, h.stands = h.lost+r.took, h.healed+r.gave, r.stands
				return
			}
		}
	}
	if f.hits >= int(w.rules.Decision(rules.SpellHit).Calls) {
		f.hitsOver = true
		return
	}
	h := stepFact{hit: true, attacker: r.attacker, struck: r.struck, target: r.target, spell: r.spell,
		lost: r.took, healed: r.gave, stands: r.stands}
	ai, ti := -1, indexOfEntity(w.entities, r.target)
	if r.struck {
		ai = indexOfEntity(w.entities, r.attacker)
	}
	var c skillCredit
	// A player's relation to himself can turn hostile; his own unit stays a friend.
	h.friend = ai >= 0 && ti >= 0 && (w.entities[ai].Owner == w.entities[ti].Owner || !w.hostileTo(&w.entities[ai], &w.entities[ti]))
	if !h.friend {
		c = w.lossCredit(ai, ti, lossSpell, r.spell)
	} else if w.deedActs(ai) {
		c = w.schoolCredit(ai, -1, r.spell)
	}
	h.slot, h.level = c.slot, c.level
	f.list = append(f.list, h)
	f.hits++
}

// tellFacts tells the scripts the facts of the step, once no unit acts any
// more. A script changes health without a note, so it adds none.
func (w *World) tellFacts() {
	told := w.scripted.facts
	if len(told.list)+len(told.used)+len(told.gear) == 0 && !told.lossesOver && !told.hitsOver && !told.usedOver {
		return
	}
	w.scripted.facts = stepFacts{gear: told.gear}
	damage, hit := w.rules.Decision(rules.Damage), w.rules.Decision(rules.SpellHit)
	for i := range told.list {
		if l := &told.list[i]; w.removedNow(l.target) {
			continue
		} else if l.hit {
			w.askRule(rules.SpellHit, hit, w.factEvent(l), nil)
		} else {
			w.askRule(rules.Damage, damage, w.factEvent(l), nil)
		}
	}
	if told.lossesOver {
		damage.Decide(rules.Event{Tick: w.tick}, true)
	}
	if told.hitsOver {
		hit.Decide(rules.Event{Tick: w.tick}, true)
	}
	used := w.rules.Decision(ruleItemUsed)
	for _, u := range told.used {
		i := indexOfEntity(w.entities, u.unit)
		if i < 0 || w.entities[i].OffMap || w.removedNow(u.unit) {
			continue
		}
		e := rules.Event{Tick: w.tick, Hero: ruleUnit(&w.entities[i]), NoEnemy: true, Item: u.word, Healed: u.healed}
		w.askRule(ruleItemUsed, used, e, nil)
	}
	if told.usedOver {
		used.Decide(rules.Event{Tick: w.tick}, true)
	}
	w.tellGear()
	w.scripted.facts = stepFacts{}
}

func (w *World) tellGear() {
	f := &w.scripted.facts
	gear := w.rules.Decision(ruleGearChanged)
	for len(f.gear) != 0 {
		g := f.gear[0]
		f.gear = f.gear[1:]
		i := w.standingOnMap(g.id)
		if i < 0 || !w.permanentHero(&w.entities[i]) {
			continue
		}
		putOn, takenOff := gearChanges(g.pieces, w.wornGear(i))
		if len(putOn)+len(takenOff) == 0 {
			continue
		}
		if w.ruleCalls[ruleGearChanged] >= gear.Calls {
			gear.Decide(rules.Event{Tick: w.tick}, true)
			break
		}
		e := rules.Event{Tick: w.tick, Hero: ruleUnit(&w.entities[i]), NoEnemy: true, PutOn: putOn, TakenOff: takenOff}
		w.askRule(ruleGearChanged, gear, e, nil)
	}
}

func (w *World) factEvent(l *stepFact) rules.Event {
	ai, ti := -1, indexOfEntity(w.entities, l.target)
	if l.struck {
		ai = indexOfEntity(w.entities, l.attacker)
	}
	if ai >= 0 && w.entities[ai].OffMap {
		ai = -1
	}
	var c skillCredit
	if ai >= 0 {
		c = skillCredit{slot: l.slot, level: l.level}
	}
	// Each fact pays experience under the rule of a blow: none for harm to
	// another person's unit. On a friend no opponent stands in the way.
	e := w.deed(ai, ti, c, false, lossWords[lossBlow])
	if l.friend && w.deedActs(ai) {
		paid := e
		e.Give = func(to rules.Recipient, n int64, slot int32) []rules.Gain {
			return w.giveExperience(paid, ai, -1, to, n, slot)
		}
	} else if l.friend || !w.deedCounts(ai, ti) {
		e.Give = func(rules.Recipient, int64, int32) []rules.Gain { return nil }
	}
	e.Cause, e.Damage, e.Healed, e.Felled = lossWords[l.cause], l.lost, l.healed, l.felled
	if l.hit || l.cause != lossBlow {
		e.Spell = w.spellWord(int(l.spell))
	}
	if l.stands {
		e.Effect = e.Spell
	}
	return e
}
