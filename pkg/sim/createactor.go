package sim

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
)

// ErrNoFreeCell is a creation that found no cell for the actor.
var ErrNoFreeCell = errors.New("sim: created actor found no free cell")

// actorSearch finds the cell a created actor stands on. n is the candidate
// World holding the actor at index i, off the map; a search may draw from n's
// stream, and those draws stay drawn when the creation fails.
type actorSearch func(n *World, i int) (x, y int32, ok bool)

type actorCreationProfile struct {
	// inherited keeps a prepared actor's binding, facing and placement.
	inherited bool
	// transient skips the whole-World check; no cast-tail check replaces it.
	transient       bool
	suppressRewards bool
	// guards: the new Group then takes the guard setter at programme 1
	// (rowGuardSetter); otherwise it keeps its order-none issue.
	guards bool
	// pooled: the creature first takes a finished unit of the reuse list
	// (poolCreation) and stands on that list itself.
	pooled bool
	// A successful reuse restores the taken unit at its old list position.
	reuse     EntityID
	keepsID   bool
	poolOrder []pooledUnit
	// ungrouped: no new Group; the caller puts the actor in its Group.
	ungrouped bool
	// runtimeID is the runtime id the actor takes; 0 takes the allocator's.
	runtimeID uint32
	// level is the level byte a rebuilt member takes from its template
	// when hasLevel; any other actor starts at 1.
	level    uint8
	hasLevel bool
	// held keeps the arrays the running passes hold references into.
	held bool
}

// createActor is the one runtime builder of an actor and its group: the cheat
// summon and the second game's Summon spell both reach it. It gives template
// the next entity id, binds a source actor to a generated source key, adds its
// holdings, places it on the cell search finds, and puts it alone in a new
// group: under the Player container of owner's actor standing at the anchor
// in a saved-group World, as a new command group in a native one. Nothing
// changes when it fails, except that keepDraws keeps the draws the candidate
// took: a cast that drew its placement has drawn it.
func (w *World) createActor(template Entity, pack []ItemStack, worn [EquipSlots]ItemInstance, anchorX, anchorY int32, search actorSearch, keepDraws bool, profiles ...actorCreationProfile) (EntityID, error) {
	p := actorCreationProfile{}
	if len(profiles) != 0 {
		p = profiles[0]
	}
	id, available := w.NextEntityID()
	if p.reuse != 0 || p.keepsID {
		id, available = p.reuse, true
	}
	if !available || id >= 1<<28 {
		return 0, fmt.Errorf("sim: actor creation identity space exhausted")
	}
	template.ID = id
	person := template.SourceBinding.TokenRow
	template.victimKinds, template.deadRank, template.AreaHitCount = victimKindList{}, 0, 0
	template.CellMoveWord, template.blessPrepared, template.teleportPrepared, template.HandedOver = 0, 0, 0, false
	if p.suppressRewards {
		template.SuppressRewards = true
	}
	if !p.inherited {
		template.ActorLoad.Source.HasOwner = template.Owner != 0 && template.ActorLoad.Source.Class != 0
		if template.ActorState == 0 {
			template.ActorState = actorStateGuard
		}
		template.OffMap = true
		template.dropWalk()
		template.clearAttack()
		template.SourceBinding.ArchiveIndex = 0
		template.SourceBinding.GroupIndex, template.SourceBinding.GroupSelector, template.SourceBinding.GroupOwnerKey = 0, 0, 0
		template.SourceBinding.GroupOwnerSlot, template.SourceBinding.GroupOwnerResolved = 0, false
		if template.ActorLoad.Source.Class != 0 {
			template.SourceBinding.Class = GeneratedUnitBinding
			if template.Humanoid {
				template.SourceBinding.Class = GeneratedHumanBinding
			}
			key := uint32(0x50000000) + uint32(id)*16
			for w.cheatActorKeyUsed(key) {
				key += 16
				if key == 0 {
					return 0, fmt.Errorf("sim: actor creation source key space exhausted")
				}
			}
			template.SourceBinding.Identity = key
		} else {
			template.SourceBinding = SourceBinding{}
		}
	}
	var units uint64
	for _, stack := range pack {
		units += uint64(stack.Count)
		if stack.Count > 65535 || units > MaxOriginalHoldingValues {
			return 0, fmt.Errorf("sim: created actor holdings exceed bounded quantity")
		}
	}
	if !w.cheatHoldingCapacity(pack, &worn, false) {
		return 0, fmt.Errorf("sim: created actor holdings exceed bounded item/effect values")
	}
	held, equipped, err := normaliseHoldings([]Entity{template}, []Stock{{ID: id, OrderedStacks: pack, ItemInstances: expandItems(pack), EquippedItems: worn}})
	if err != nil {
		return 0, err
	}
	// A mark is a number of the World it was given in: a new actor's things
	// have none.
	for k := range held[0] {
		held[0][k].kit = 0
	}
	for slot := range equipped[0] {
		equipped[0][slot].kit = 0
	}
	n := w.sourceMutationCopy(0)
	template.SourceBinding.RuntimeID = p.runtimeID
	if p.runtimeID == 0 && (p.inherited || template.ActorLoad.Source.Class != 0) {
		template.SourceBinding.RuntimeID = n.allocateRuntimeID()
	}
	n.actorTraversal = append([]EntityID(nil), w.actorTraversal...)
	n.casts = append([]scriptCast(nil), w.casts...)
	// A reused id keeps the unit's place in id order.
	i, _ := slices.BinarySearchFunc(n.entities, id, func(e Entity, id EntityID) int { return cmp.Compare(e.ID, id) })
	n.entities = slices.Insert(n.entities, i, template)
	if template.Humanoid && template.MapUnitID == 0 && person != 0 {
		n.SetPersonRows(map[EntityID]uint16{id: person})
	}
	if !p.inherited {
		n.constructFacing(&n.entities[i])
	}
	n.constructMover(n.entities[i])
	n.routes = slices.Insert(n.routes, i, nil)
	n.carried = slices.Insert(n.carried, i, held[0])
	n.equipment = slices.Insert(n.equipment, i, equipped[0])
	px, py, found := search(&n, i)
	if !found || !p.inherited && !n.placeAt(i, px, py) {
		w.keepCandidateDraws(&n, keepDraws)
		return 0, ErrNoFreeCell
	}
	if p.inherited {
		n.appendActorTraversal(id)
	}
	n.entities[i].PostX, n.entities[i].PostY = px, py
	if !p.inherited && template.ActorLoad.Source.Class != 0 && !n.deriveSource(i) {
		w.keepCandidateDraws(&n, keepDraws)
		return 0, fmt.Errorf("sim: created source actor cannot derive owned state")
	}
	if !p.ungrouped {
		container := w.cheatSummonContainer(template.Owner, anchorX, anchorY)
		if !n.newSavedCommandGroup([]int{i}, rowCommandIssue, groupValues{commanded: cell{x: px, y: py}}, true, container, false) {
			w.keepCandidateDraws(&n, keepDraws)
			return 0, fmt.Errorf("sim: created actor saved group identity space exhausted")
		}
		if p.guards {
			setGroupWords(&n, n.savedGroupFor(id), []int{i}, rowGuardSetter, groupValues{order: orderGuard})
		}
		n.syncSavedActorCommand(i)
	}
	if !p.transient {
		if _, err := n.MarshalBinary(); err != nil {
			w.keepCandidateDraws(&n, keepDraws)
			return 0, err
		}
	}
	level := uint8(1)
	if p.hasLevel {
		level = p.level
	}
	n.setInnLevel(id, level)
	if p.poolOrder != nil {
		n.reuse = slices.Clone(p.poolOrder)
		for i := range n.reuse {
			if n.reuse[i].id == id {
				n.reuse[i].humanoid = template.Humanoid
			}
		}
	} else if p.pooled {
		n.joinReuseList(id, template.Humanoid)
	}
	if p.held {
		w.publishHeld(n)
	} else {
		*w = n
	}
	return id, nil
}

func (w *World) keepCandidateDraws(n *World, keep bool) {
	if keep {
		w.rng = n.rng
	}
}

// nearestFreeCell is the cheat summon's search: the free cell nearest the
// anchor by squared distance, the first in row order on a tie.
func nearestFreeCell(x, y int32) actorSearch {
	return func(n *World, i int) (int32, int32, bool) {
		return n.nearestPlacement(i, x, y, false)
	}
}

func (n *World) nearestPlacement(i int, x, y int32, relocating bool) (int32, int32, bool) {
	s := tickRouteScratch(n)
	defer releaseRouteScratch(s)
	best := int64(1<<63 - 1)
	px, py := int32(0), int32(0)
	for cy := int32(0); cy < n.bounds.Height; cy++ {
		for cx := int32(0); cx < n.bounds.Width; cx++ {
			dx, dy := int64(cx-x), int64(cy-y)
			distance := dx*dx + dy*dy
			if distance < best && (!relocating || !n.entities[i].holdsDestination(cx, cy)) && n.placementOpenOn(s, i, cx, cy) {
				best, px, py = distance, cx, cy
			}
		}
	}
	return px, py, best != int64(1<<63-1)
}
