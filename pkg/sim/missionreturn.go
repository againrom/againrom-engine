package sim

import (
	"fmt"
	"slices"
)

// NormalizeMissionSurvivors resets the party and placed companions before
// discarding the World (PARTY-ENDCULL-026). Only bodies at 0 through -9 HP
// can still be raised by Heal and rejoin the party (PARTY-CULL-004).
// ROM1 keeps half defence (UNIT-709). ROM2 derives the hero again
// (R2-ENGINE-7618), as the end of an effect does in both (UNIT-709). The
// inverse removes each effect before the pools refill.
// Inventory, progression, equipment timers and regeneration residues remain.
func (w *World) NormalizeMissionSurvivors(owner uint32, placed ...EntityID) error {
	ids := w.BoundarySurvivors(owner)
	var fallen []EntityID
	for i := range w.entities {
		e := w.entities[i]
		if e.Owner == owner && InPersistBand(e.TypeID) && e.Restorable() {
			fallen = insertAscending(fallen, e.ID)
		}
	}
	for _, id := range placed {
		i := indexOfEntity(w.entities, id)
		switch {
		case i < 0 || slices.Contains(ids, id) || slices.Contains(fallen, id):
		case w.entities[i].Alive():
			ids = insertAscending(ids, id)
		case w.entities[i].Restorable():
			fallen = insertAscending(fallen, id)
		}
	}
	if len(ids) == 0 && len(fallen) == 0 {
		return nil
	}
	// An unsupported inverse must not publish half a return. The existing
	// source transaction owns entities, attached effects, routes and registries.
	n := w.sourceMutationCopy(0)
	// Removal can enter the ordinary death/action cleanup before admission
	// rejects that actor. Those owners must also stay inside the candidate.
	n.bookCasts = append([]bookCast(nil), w.bookCasts...)
	n.casts = append([]scriptCast(nil), w.casts...)
	n.structureUses = append([]StructureUse(nil), w.structureUses...)
	for i := range n.carried {
		n.carried[i] = cloneStacks(w.carried[i])
	}
	raise := func(i int) {
		e := &n.entities[i]
		before := e.HP
		e.setCurrentHealth(e.MaxHP)
		if n.game.deriveFallenOnReturn && (e.Humanoid || e.ActorLoad.Source.Class == 2 || InPersistBand(e.TypeID)) {
			n.restoreAfterHealthGain(i, before)
		}
		e.clearDecay()
		if e.HeldOrder.Kind == HeldOrderFrozen {
			e.HeldOrder = HeldOrder{}
		}
	}
	for _, id := range fallen {
		raise(indexOfEntity(n.entities, id))
		ids = insertAscending(ids, id)
	}
	// A living survivor still under the dying mark poison left loses it with
	// nothing doubled (UNIT-709).
	for _, id := range ids {
		if e := &n.entities[indexOfEntity(n.entities, id)]; e.Alive() && e.Decay != DecayNone {
			e.clearDecay()
		}
	}
	keep := make(map[EntityID]bool, len(ids))
	for _, id := range ids {
		keep[id] = true
	}
	for i := 0; i < len(n.attached); {
		if !keep[n.attached[i].Target] {
			i++
			continue
		}
		id, derives := n.attached[i].Target, n.attached[i].Mode&EffectContinuous == 0 && n.attached[i].Kind != EffectNone
		// Once per body, and before the removal, which may end a map's values.
		if at := slices.Index(fallen, id); derives && at >= 0 {
			fallen = slices.Delete(fallen, at, at+1)
			if e := &n.entities[indexOfEntity(n.entities, id)]; e.nativeHumanoid() && !n.game.deriveFallenOnReturn {
				e.setCurrentDefence(doubledDefence(e.Defence))
			}
		}
		if !n.removeAttachedAt(i) {
			return fmt.Errorf("mission return cannot remove attached effect")
		}
	}
	for _, id := range ids {
		i := indexOfEntity(n.entities, id)
		// The end of a timed health effect can take the last health. The cull
		// tests no health and resets every kept actor.
		if e := &n.entities[i]; !e.Alive() {
			raise(i)
		}
		if !n.returnScroll(i) {
			return fmt.Errorf("mission return cannot cancel actor %d scroll", id)
		}
	}
	for _, id := range ids {
		i := indexOfEntity(n.entities, id)
		e := &n.entities[i]
		if !e.Alive() {
			return fmt.Errorf("mission return action cleanup felled actor %d", id)
		}
		e.setCurrentHealth(e.MaxHP)
		e.setCurrentMana(e.MaxMana)
		e.clearTurn()
		e.clearTransit()
		e.clearGroupSpeed()
		e.clearAttack()
		e.clearPatrol()
		e.clearEscort()
		e.clearTarget()
		e.CommandGroup = 0
		// The cull leaves the action-run end the mission set (SAV-1353).
		e.SpellFX, e.SpellFXSpell = 0, 0
		e.MapUnitID = 0
		n.routes[i] = nil
		n.clearActorCast(i)
		n.cancelStructureUse(id)
	}
	*w = n
	return nil
}
