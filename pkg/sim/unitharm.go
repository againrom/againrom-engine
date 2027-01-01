package sim

import "math"

// hurt is the tail of the harm of a spell and of a script: the scripts are
// asked, unit ti loses the health, and it falls with none left. ai is who does
// it, below 0 for nobody. It returns the health taken.
func (w *World) hurt(ai, ti int, h harm) int64 {
	amount, _ := w.dealt(ai, ti, h)
	target := &w.entities[ti]
	before := *target
	target.loseHealth(amount)
	taken := int64(before.HP) - int64(target.HP)
	w.noteLoss(ai, ti, &before, h.cause, h.spell)
	w.reportHealthLoss(before, ti)
	// A harm that fells its victim leaves the same residue a blow does:
	// clearFelled is the one rule for that.
	w.clearFelled(ti)
	return taken
}

// DealDamage takes health from a unit as the harm of h.By, or of nobody: then
// a death is credited to who struck the unit last. One left without health
// falls at his own next place in the walk, as after a health write of the map's
// script, so what runs now still finds him whole. A refusal is its plain word
// and changes nothing.
func (a eventAct) DealDamage(unit eventTarget, h scriptHarm) (taken int64, refused string, err error) {
	w, ti, ai := a.w, a.harmed(unit), -1
	if ti < 0 || h.Sourced && a.player != 0 && a.standing(h.By) < 0 {
		return 0, "unit", nil
	}
	if h.Sourced && !w.removedNow(EntityID(h.By.ID)) {
		ai = indexOfEntity(w.entities, EntityID(h.By.ID))
	}
	amount := protectedHarm(&w.entities[ti], h.Kind, h.Amount)
	a.begin()
	w.keepUnitView(ti)
	waits := w.walk.waits
	w.walk.waits = true
	taken = w.hurt(ai, ti, harm{cause: lossScript, rolled: h.Amount, amount: amount})
	w.walk.waits = waits
	// The question about the harm has cleared the mark of begin.
	w.scripted.acted = true
	target := &w.entities[ti]
	if !target.Alive() {
		w.scripted.felled++
	}
	if taken > 0 && ai >= 0 {
		w.resolveDamageAttribution(ai, ti, 0)
	} else if taken > 0 && h.Sourced {
		target.clearKillCredit()
	}
	return taken, "", nil
}

// harmed is the index of a unit a script may hurt, or -1: a living one on the
// map, also one who cannot die and has no health left.
func (a eventAct) harmed(to eventTarget) int {
	w := a.w
	i := indexOfEntity(w.entities, EntityID(to.ID))
	if i < 0 || to.Party || w.entities[i].OffMap || !w.entities[i].InLife(LifeLiving) {
		return -1
	}
	if !a.touches(&w.entities[i]) {
		return -1
	}
	return i
}

// touches reports a unit a script may harm or cast at: in an event any, in a
// press his own and those of the computer players he is shown.
func (a eventAct) touches(e *Entity) bool {
	if a.player == 0 || e.Owner == a.player {
		return true
	}
	u, ok := a.Units().(*ScriptUnits)
	return ok && !a.w.HumanOwner(e.Owner) && u.shows(e)
}

// protectedHarm is what the protection of e from kind, a skill of a fighter or
// a school, leaves of amount. Without a kind nothing protects.
func protectedHarm(e *Entity, kind eventField, amount int64) int64 {
	switch {
	case kind.Slot < 1 || kind.Slot > len(e.Protection):
	case kind.Mage:
		amount = ResistedSpellDamage(amount, int16(e.Protection[kind.Slot-1]))
	default:
		amount = resistPhysicalDamage(amount, e.Resistance[kind.Slot-1])
	}
	return min(max(amount, 0), math.MaxInt16)
}
