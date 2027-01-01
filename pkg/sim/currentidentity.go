package sim

import (
	"cmp"
	"fmt"
	"slices"
)

// DetachedProjectileTarget marks a shot with no matching unit.
const DetachedProjectileTarget = EntityID(entityIDLimit - 1)

// ActorIdentityReferences includes live, retired and absent endpoints. Source
// archive keys, structure IDs and optional fields without presence are excluded.
func (w *World) ActorIdentityReferences() []EntityID {
	var ids []EntityID
	w.actorIdentityFields(func(id *EntityID) { ids = append(ids, *id) })
	slices.Sort(ids)
	return slices.Compact(ids)
}

// RestoreActorIdentities moves every typed reference together before LOAD is
// adopted. Numeric actor order is execution order, including future actions.
func (w *World) RestoreActorIdentities(ids map[EntityID]EntityID, floor *uint64) error {
	refs := w.ActorIdentityReferences()
	used := map[EntityID]bool{}
	for _, old := range refs {
		id, ok := ids[old]
		if !ok || used[id] {
			return fmt.Errorf("sim: incomplete or aliased current actor identities")
		}
		used[id] = true
	}
	if floor != nil && *floor > entityIDLimit {
		return fmt.Errorf("sim: current actor identity floor exceeds namespace")
	}
	n, err := w.formCopy()
	if err != nil {
		return err
	}
	n.actorTraversal = append([]EntityID{}, n.actorTraversalIDs()...)
	n.actorIdentityFields(func(id *EntityID) { *id = ids[*id] })
	sortSavedDiaries(n.savedDiaries)
	struck := n.struck
	n.struck = nil
	for _, v := range struck {
		to, known := ids[v.Actor]
		if v.Kind == AttackTargetUnit {
			target, ok := ids[v.Target]
			v.Target, known = target, known && ok
		}
		if known {
			n.noteStruck(to, v.StruckVictim)
		}
	}
	n.remapHeldSpells(ids)
	if len(n.positions) > 0 {
		moved := make(map[EntityID][]Position, len(n.positions))
		for id, list := range n.positions {
			moved[ids[id]] = list
		}
		n.positions = moved
	}
	n.sortRemovedNativeBases()
	for i, body := range n.deadBodies {
		n.deadBodies[i] = formedBody(body)
	}
	slices.SortFunc(n.deadBodies, func(a, b DeadBody) int { return cmp.Compare(a.ID, b.ID) })
	order := make([]int, len(n.entities))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return cmp.Compare(n.entities[a].ID, n.entities[b].ID) })
	entities, routes := slices.Clone(n.entities), slices.Clone(n.routes)
	carried, equipment := slices.Clone(n.carried), slices.Clone(n.equipment)
	for i, from := range order {
		n.entities[i], n.routes[i] = entities[from], routes[from]
		n.carried[i], n.equipment[i] = carried[from], equipment[from]
	}
	slices.SortFunc(n.bookCasts, func(a, b bookCast) int { return cmp.Compare(a.Caster, b.Caster) })
	slices.SortStableFunc(n.scrollCasts, scrollOrder)
	slices.SortFunc(n.structureUses, func(a, b StructureUse) int { return cmp.Compare(a.Entity, b.Entity) })
	slices.SortStableFunc(n.attached, attachedOrder)
	slices.SortFunc(n.savedCommands, savedCommandOrder)
	slices.SortFunc(n.movers, func(a, b moverRecord) int { return cmp.Compare(a.Entity, b.Entity) })
	if n.savedMotion != nil {
		slices.SortFunc(n.savedMotion.Motions, func(a, b SavedActorMotion) int { return cmp.Compare(a.Entity, b.Entity) })
	}
	if floor != nil {
		n.entityIDFloor = *floor
	}
	var resolved []EntityID
	for _, id := range ids {
		resolved = append(resolved, id)
	}
	n.reserveAbsentEntityIDs(resolved)
	return w.commitForm(n)
}

// Extant actors and retained dead bodies already bound NextEntityID. Only
// endpoints without such a body need an extra persistent reservation here.
func (w *World) reserveAbsentEntityIDs(ids []EntityID) {
	present := make(map[EntityID]bool, len(w.entities)+len(w.originalDead))
	for _, e := range w.entities {
		present[e.ID] = true
	}
	for _, d := range w.originalDead {
		present[d.ID] = true
	}
	for _, d := range w.currentTerminalActors {
		present[d.ID] = true
	}
	for _, id := range ids {
		if !present[id] {
			w.ReserveEntityIDs([]EntityID{id})
		}
	}
}

func (w *World) actorIdentityFields(ref func(*EntityID)) {
	optional := func(id *EntityID, present bool) {
		if present {
			ref(id)
		}
	}
	for i := range w.actorTraversal {
		ref(&w.actorTraversal[i])
	}
	for i := range w.entities {
		e := &w.entities[i]
		ref(&e.ID)
		optional(&e.KillCreditSource, e.HasKillCredit)
		optional(&e.AttackTarget, e.HasAttackTarget && e.AttackTargetKind == AttackTargetUnit)
		optional(&e.PendingAttackTarget, e.HasPendingAttackTarget && e.PendingAttackTargetKind == AttackTargetUnit)
		optional(&e.Pursuit.Victim, e.Pursuit.Held)
		optional(&e.PendingOrder.Target, e.PendingOrder.Kind == PendingActorCast)
		optional(&e.EscortTarget, e.HasEscortTarget)
		optional(&e.HeldOrder.Target, e.HeldOrder.Kind == HeldOrderBody)
	}
	if w.script != nil {
		for i := range w.script.checks {
			c := &w.script.checks[i]
			optional(&c.Unit, c.HasUnit)
			optional(&c.Unit2, c.HasUnit2)
		}
		for i := range w.script.instants {
			in := &w.script.instants[i]
			optional(&in.Unit, in.HasUnit)
			optional(&in.Unit2, in.HasUnit2)
		}
	}
	for i := range w.bookCasts {
		c := &w.bookCasts[i]
		ref(&c.Caster)
		optional(&c.Target, !c.AtCell)
	}
	for i := range w.scrollCasts {
		c := &w.scrollCasts[i]
		ref(&c.Caster)
		optional(&c.Target, !c.AtCell)
	}
	for i := range w.casts {
		c := &w.casts[i]
		optional(&c.Target, c.AtUnit)
		optional(&c.Source, c.HasSource)
	}
	for i := range w.deliveries {
		d := &w.deliveries[i]
		optional(&d.Caster, d.HasCaster)
		optional(&d.Target, !d.AtCell && d.TargetKind == AttackTargetUnit)
	}
	for i := range w.effects {
		e := &w.effects[i]
		optional(&e.Caster, e.HasCaster)
	}
	for i := range w.attached {
		e := &w.attached[i]
		ref(&e.Target)
		optional(&e.Caster, e.HasCaster)
	}
	for i := range w.structureUses {
		ref(&w.structureUses[i].Entity)
	}
	for i := range w.originalDead {
		ref(&w.originalDead[i].ID)
	}
	for i := range w.currentTerminalActors {
		ref(&w.currentTerminalActors[i].ID)
	}
	for i := range w.removedNativeBases {
		ref(&w.removedNativeBases[i].ID)
	}
	for i := range w.reuse {
		ref(&w.reuse[i].id)
	}
	for i := range w.deadBodies {
		ref(&w.deadBodies[i].ID)
		if body := w.deadBodies[i].Body; body != nil {
			ref(&body.ID)
		}
	}
	for i := range w.savedGroups.Groups {
		for j := range w.savedGroups.Groups[i].Members {
			m := &w.savedGroups.Groups[i].Members[j]
			optional(&m.Entity, m.Bound)
		}
	}
	for i := range w.savedGroups.Orders {
		o := &w.savedGroups.Orders[i]
		ref(&o.Entity)
		optional(&o.EscortTarget, o.EscortBound)
		optional(&o.FallenTarget, o.FallenSlot == fallenVictim || o.FallenSlot == fallenSubject)
		optional(&o.Strike.Attacker, o.Strike.Attacker != 0)
	}
	for i := range w.movers {
		ref(&w.movers[i].Entity)
	}
	if w.savedMotion != nil {
		for i := range w.savedMotion.Motions {
			ref(&w.savedMotion.Motions[i].Entity)
		}
	}
	for i := range w.savedCommands {
		r := &w.savedCommands[i]
		ref(&r.Entity)
		for j := range r.Refs {
			optional(&r.Refs[j].Entity, r.Refs[j].Spell == 0)
		}
	}
	for i := range w.cellRecords {
		c := &w.cellRecords[i]
		optional(&c.Ground.Entity, c.Ground.Bound)
		optional(&c.Air.Entity, c.Air.Bound)
	}
	for i := range w.savedCellRecords {
		c := &w.savedCellRecords[i]
		optional(&c.Ground.Entity, c.Ground.Bound)
		optional(&c.Air.Entity, c.Air.Bound)
		optional(&c.FootGround.Entity, c.FootGround.Bound)
		optional(&c.FootAir.Entity, c.FootAir.Bound)
	}
	if w.savedObjects != nil {
		owner := func(o *SavedObjectOwner) {
			optional(&o.Entity, o.Kind == SavedOwnerActorPack || o.Kind == SavedOwnerActorWorn)
		}
		for i := range w.savedObjects.ItemRoots {
			owner(&w.savedObjects.ItemRoots[i].Owner)
		}
		slices.SortFunc(w.savedObjects.ItemRoots, savedRootCompare)
		for i := range w.savedObjects.Containers {
			owner(&w.savedObjects.Containers[i].Owner)
		}
		for i := range w.savedObjects.BookRoots {
			ref(&w.savedObjects.BookRoots[i].Entity)
		}
		slices.SortFunc(w.savedObjects.BookRoots, func(a, b SavedBookRoot) int {
			if a.Entity < b.Entity {
				return -1
			}
			if a.Entity > b.Entity {
				return 1
			}
			return 0
		})
	}
	for i := range w.savedDiaries {
		o := &w.savedDiaries[i].Owner
		optional(&o.Actor, o.IsActor())
	}
	if w.savedWorldEffects != nil {
		for i := range w.savedWorldEffects.Projectiles {
			p := &w.savedWorldEffects.Projectiles[i]
			optional(&p.Target, p.HasTarget && !p.TargetStructure && p.Target != DetachedProjectileTarget)
		}
	}
	if w.savedSpellGraph != nil {
		for i := range w.savedSpellGraph.Nodes {
			n := &w.savedSpellGraph.Nodes[i]
			optional(&n.Target, n.HasTarget)
			optional(&n.Caster, n.HasCaster)
		}
	}
}
