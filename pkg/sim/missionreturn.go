package sim

import (
	"fmt"
	"slices"
)

// NormalizeMissionSurvivors enacts PARTY-ENDCULL-026 before the live actor to
// party join is discarded. The original keeps every band actor without a
// health test. A fallen band actor Heal can still raise (health 0 through -9)
// therefore has its death stage cleared and is reset like a living survivor; a
// body at -10 or below is not (PARTY-CULL-004). The halved defence stays until
// the next derive: only the revive doubles it (UNIT-709).
// Effect removal uses the ordinary inverse/derive producer. Pools are restored
// after removal, so temporary maxima cannot leak.
// Inventory, progression, equipment timing and regeneration residues remain.
// The completed World is not resumed after this boundary. placed are actors
// of any owner that are kept under the same rule: the map's companions whose
// records take what they ended with.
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
	raise := func(e *Entity) {
		e.setCurrentHealth(e.MaxHP)
		e.clearDecay()
		if e.HeldOrder.Kind == HeldOrderFrozen {
			e.HeldOrder = HeldOrder{}
		}
	}
	for _, id := range fallen {
		raise(&n.entities[indexOfEntity(n.entities, id)])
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
		if !n.removeAttachedAt(i) {
			return fmt.Errorf("mission return cannot remove attached effect")
		}
	}
	for _, id := range ids {
		i := indexOfEntity(n.entities, id)
		// The end of a timed health effect can take the last health. The cull
		// tests no health and resets every kept actor.
		if e := &n.entities[i]; !e.Alive() {
			raise(e)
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
