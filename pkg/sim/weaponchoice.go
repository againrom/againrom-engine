package sim

import (
	"slices"

	"againrom/pkg/rules"
)

// HandCombat projects a fighter's combat block with both hands changed.
type HandCombat func(Entity, [EquipSlots]ItemInstance) (CombatBlock, bool)

// SetHandCombat binds the same item derivation used after the step.
func (w *World) SetHandCombat(f HandCombat) { w.handCombat = f }

type weaponTurn struct {
	orders  []EntityID
	choices map[EntityID]weaponChoice
}

// A zero entry reserves manual changes. Asked records a call about enemy,
// and waiting keeps the deferred victim until the next step.
type weaponChoice struct {
	asked, waiting  bool
	enemy, deferred EntityID
}

func (t *weaponTurn) skipped(id EntityID) bool {
	_, ok := t.choices[id]
	return ok
}

func (w *World) beginWeaponTurn(cmds []Command) {
	t := &weaponTurn{choices: make(map[EntityID]weaponChoice)}
	for _, c := range cmds {
		switch c.Kind {
		case KindAttack:
			if i := w.listedUnit(c); i >= 0 && w.liveMainHero(&w.entities[i]) && !slices.Contains(t.orders, c.Entity) {
				if _, ok := w.handRow(c.Entity); !ok {
					continue
				}
				t.orders = append(t.orders, c.Entity)
			}
		case KindHandSet:
			if w.MayHandSet(c) {
				t.choices[c.Entity] = weaponChoice{}
			}
		case KindEquip, KindUnequip, KindDropWorn:
			t.choices[c.Entity] = weaponChoice{}
		}
	}
	w.weaponTurn = t
}

func (w *World) weaponFighter(i int) bool {
	t := w.weaponTurn
	if t == nil {
		return false
	}
	e := &w.entities[i]
	_, ok := w.handRow(e.ID)
	return ok && !t.skipped(e.ID) && !slices.Contains(t.orders, e.ID) &&
		w.liveMainHero(e) && !skillMage(*e) && !e.OffMap && e.InLife(LifeStanding) &&
		!w.computerControlledUnit(*e) && !w.PlayerLeft(e.Owner) && w.rom2ActivityMask().actorActive(e)
}

func (w *World) weaponEnemy(i, ti int, sight *autoChoiceSight) bool {
	t := &w.entities[ti]
	return i != ti && t.Alive() && t.OrdinaryTargetable() && w.standingFoe(w.entities[i].Owner, t) &&
		!w.invisibleToActor(i, ti) && w.choiceSightSees(i, ti, sight)
}

func (w *World) mayDrawWeapon(i int) bool {
	return w.entities[i].atLoadTurn() && !w.stoneCursed(i) && !w.castHolds(i, waitCastAction) &&
		!w.windsUpSpell(i)
}

type weaponRanking struct {
	options [2]weaponOption
	sight   autoChoiceSight
}

type weaponOption struct {
	refused bool
	set     rules.HandSet
	item    ItemInstance
	combat  CombatBlock
}

func (w *World) weaponOptions(i int) [2]weaponOption {
	e := w.entities[i]
	var options [2]weaponOption
	for k, v := range w.HandSets(e.ID) {
		o := &options[k]
		o.item = v.Weapon
		o.set = v.facts()
		if !v.Ready {
			continue
		}
		if v.Worn {
			o.set.Reach = int32(w.attackRange(i))
			o.item = w.equipment[i][slotWeapon]
			continue
		}
		if w.handCombat != nil {
			items := w.equipment[i]
			items[0], items[1] = v.Weapon, v.Shield
			if c, ok := w.handCombat(e, items); ok {
				o.combat = c
				o.set.Reach = int32(c.Reach)
			}
		}
	}
	return options
}

func (w *World) weaponAllowed(i, ti int, item ItemInstance, reach int32) bool {
	return reach > 0 && w.candidateCostWithin(i, ti, orderNone, reach) != scoreSeed &&
		(!w.game.blow.flyerRefusal || !refusesFlyerWeapon(w.entities[i], w.entities[ti], item))
}

func (w *World) heldWeapon(i, ti int) rules.HandSet {
	h := &w.equipment[i]
	r := int32(w.attackRange(i))
	return rules.HandSet{Ready: true, Worn: true, Weapon: h[0].Code, Shield: h[1].Code, Reach: r,
		Allowed: w.weaponAllowed(i, ti, h[0], r)}
}

func (w *World) canWaitForWeapon(i, ti int) bool {
	if w.targetVetoed(i, ti) {
		for _, o := range w.weaponOptions(i) {
			if w.weaponAllowed(i, ti, o.item, o.set.Reach) {
				return true
			}
		}
	}
	return false
}

func (w *World) weaponForAttack(i, ti int, queue bool) bool {
	if c := w.weaponTurn.choices[w.entities[i].ID]; c.waiting && c.deferred == w.entities[ti].ID {
		return true
	}
	if !w.weaponFighter(i) {
		return false
	}
	ready := w.mayDrawWeapon(i)
	if !ready && !queue || !w.weaponEnemy(i, ti, &autoChoiceSight{}) {
		return false
	}
	if !ready {
		return w.canWaitForWeapon(i, ti)
	}
	w.askWeapon(i, ti, w.weaponOptions(i), "attack")
	return false
}

func (w *World) attackVeto(i, ti int, queue bool) bool {
	if t := w.weaponTurn; t != nil {
		if w.weaponForAttack(i, ti, queue) {
			return false
		}
		id, target := w.entities[i].ID, w.entities[ti].ID
		if c := t.choices[id]; queue && c.asked && c.enemy != target &&
			w.weaponEnemy(i, ti, &autoChoiceSight{}) && w.canWaitForWeapon(i, ti) {
			c.waiting, c.deferred = true, target
			t.choices[id] = c
			return false
		}
	}
	return w.targetVetoed(i, ti)
}

func (w *World) askWeapon(i, ti int, options [2]weaponOption, phase string) bool {
	ti, casting := w.weaponSight(i, ti)
	if ti < 0 {
		return false
	}
	d := w.rules.Decision(ruleWeapon)
	id := w.entities[i].ID
	if t := w.weaponTurn; t != nil {
		t.choices[id] = weaponChoice{asked: true, enemy: w.entities[ti].ID}
	}
	event := rules.Event{By: new(int), Tick: w.tick, Hero: ruleUnit(&w.entities[i]), Enemy: ruleUnit(&w.entities[ti]),
		Distance: int32(w.targetEdgeDistance(w.entities[i], w.entities[ti])), Casting: casting,
		WeaponPhase: phase, Held: w.heldWeapon(i, ti), ByHand: w.handMarks(id).hold != 0}
	offer := func() {
		for k, o := range options {
			o.set.Allowed = w.weaponAllowed(i, ti, o.item, o.set.Reach)
			event.Sets[k] = o.set
		}
	}
	offer()
	return w.askRule(ruleWeapon, d, event, func(answer int64, change rules.Change) bool {
		if w.scripted.acted {
			refused := [2]bool{options[0].refused, options[1].refused}
			options = w.weaponOptions(i)
			for k := range options {
				options[k].refused = refused[k]
			}
			offer()
		}
		named := phase == "attack"
		if !named || answer == 0 {
			w.applyRuleChange(id, change)
		}
		if answer == 0 {
			return true
		}
		if answer < 1 || answer > 2 || !event.Sets[answer-1].Ready {
			if d.Reject != nil {
				d.Reject(event, "set is not ready")
			}
			return false
		}
		var check func(*World) bool
		if named {
			if !event.Sets[answer-1].Allowed || options[answer-1].refused {
				if d.Reject != nil {
					d.Reject(event, "set cannot hit this enemy")
				}
				return false
			}
			check = func(n *World) bool {
				if n.entities[i].ActorLoad.Source.Class == 0 && !n.SetCombat(id, options[answer-1].combat) {
					return false
				}
				held := n.heldWeapon(i, ti)
				return held.Allowed && held.Reach == event.Sets[answer-1].Reach
			}
		}
		taken, falls := w.takeHandSet(i, int(answer)-1, true, check)
		if falls && d.Reject != nil {
			d.Reject(event, "the change would put the hero down")
		}
		if taken {
			if !event.Sets[answer-1].Worn {
				w.setHandHold(id, 0)
			}
			if named {
				w.applyRuleChange(id, change)
			}
			if d.Trace != nil {
				d.Trace(event, answer, 0)
			}
		}
		return taken
	}) != 0
}
