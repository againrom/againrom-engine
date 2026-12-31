package sim

import "againrom/pkg/rules"

// lossCause is what took health. lossEffect is a spell that lowers it with an
// effect of its own, for which the game pays no award.
type lossCause uint8

const (
	lossBlow lossCause = iota
	lossSpell
	lossPoison
	lossEffect
)

var lossWords = [...]string{lossBlow: "blow", lossSpell: "spell", lossPoison: "poison", lossEffect: "spell"}

// healthLoss is one loss of health the scripts still have to hear of. It names
// the units by id: a script that runs before it may move their indexes.
type healthLoss struct {
	attacker, target EntityID
	// struck tells that attacker names a unit.
	struck, felled bool
	cause          lossCause
	spell          uint16
	slot, level    int32
	lost           int64
}

// stepLosses are the losses of the running step in the order they happened, as
// many as the event has calls. over tells that there were more.
type stepLosses struct {
	list []healthLoss
	over bool
}

// noteLoss keeps what unit ti, who stood as before, has just lost to unit ai,
// below 0 for none. Nothing is told here: the act that hurts is half done.
func (w *World) noteLoss(ai, ti int, before *Entity, cause lossCause, spell uint16) {
	if w.rules.Listens(rules.Damage) {
		w.keepLoss(ai, ti, before, cause, spell)
	}
}

func (w *World) keepLoss(ai, ti int, before *Entity, cause lossCause, spell uint16) {
	e, kept := &w.entities[ti], &w.scripted.losses
	lost := int64(before.HP) - int64(e.HP)
	if lost <= 0 || !w.scripted.inStep || !untornActor(before) {
		return
	}
	if len(kept.list) >= int(w.rules.Decision(rules.Damage).Calls) {
		kept.over = true
		return
	}
	l := healthLoss{target: e.ID, felled: before.Alive() && !e.Alive(), cause: cause, spell: spell, lost: lost}
	if ai >= 0 {
		l.attacker, l.struck = w.entities[ai].ID, true
		c := w.lossCredit(ai, ti, cause, spell)
		l.slot, l.level = c.slot, c.level
	}
	kept.list = append(kept.list, l)
}

// lossCredit is the skill of unit ai that a loss of unit ti trains, by the
// award the game itself pays for it.
func (w *World) lossCredit(ai, ti int, cause lossCause, spell uint16) skillCredit {
	named, admitted := int32(0), true
	switch {
	case cause == lossEffect || !w.deedCounts(ai, ti):
		return skillCredit{}
	case cause != lossBlow:
		rule, ok := w.findSpell(uint32(spell))
		if !ok {
			return skillCredit{}
		}
		named, admitted = w.spellSkill(ai, rule)
	}
	c, _ := w.skillCredit(ai, named, ti, admitted, false)
	return c
}

// tellLosses tells the scripts the losses of the step, once no unit acts any
// more. A script changes health without a note, so it adds none.
func (w *World) tellLosses() {
	told := w.scripted.losses
	w.scripted.losses = stepLosses{}
	d := w.rules.Decision(rules.Damage)
	for i := range told.list {
		l := &told.list[i]
		ai, ti := -1, indexOfEntity(w.entities, l.target)
		if l.struck {
			ai = indexOfEntity(w.entities, l.attacker)
		}
		if ai >= 0 && w.entities[ai].OffMap {
			ai = -1
		}
		c, counts := skillCredit{slot: l.slot, level: l.level}, w.deedCounts(ai, ti)
		if ai < 0 {
			c = skillCredit{}
		}
		// Any loss pays experience under the rule of a blow: none for harm to
		// another person's unit.
		e := w.deed(ai, ti, c, false, lossWords[lossBlow])
		if !counts {
			e.Give = func(rules.Recipient, int64, int32) []rules.Gain { return nil }
		}
		e.Cause, e.Damage, e.Felled = lossWords[l.cause], l.lost, l.felled
		if l.cause != lossBlow {
			e.Spell = w.spellWord(int(l.spell))
		}
		w.askRule(rules.Damage, d, e, nil)
	}
	if told.over {
		d.Decide(rules.Event{Tick: w.tick}, true)
	}
}
