package sim

import (
	"fmt"
	"slices"
	"sort"

	"againrom/pkg/scriptprofile"
)

// CompleteSackPickup records a successful gameplay pickup for completion on the
// next Step. The pickup (sackpickup.go) calls it after TakeSack and the quest
// documents' move. TakeSack itself remains a pure inventory transfer.
//
// AI-356 separates completion state from any still-running physical body.
func (w *World) CompleteSackPickup(id EntityID) bool {
	i := indexOfEntity(w.entities, id)
	if i < 0 || !w.entities[i].Alive() || w.entities[i].OffMap || w.entities[i].Owner >= w.players() {
		return false
	}
	w.cancelScroll(i)
	w.commandGroup([]int{i}, orderNone, cell{})
	w.clearOrder(i)
	e := &w.entities[i]
	admitted := e.PendingOrder.RowAdmitted
	if e.SourceBinding.GroupIndex != 0 && e.SourceBinding.GroupSelector != 0 {
		if g := w.savedGroupFor(id); g != nil && g.Authored {
			e.SourceBinding.GroupSelector = g.Selector
		}
	}
	e.releaseBetweenCycles(PendingPickupComplete)
	if admitted && e.PendingOrder.Kind == PendingPickupComplete {
		e.PendingOrder.RowAdmitted = true
	}
	if e.PendingOrder.Kind == PendingNone {
		e.Retreat = RetreatContinuation{}
	}
	e.clearGroupSpeed()
	if !w.castHolds(i, waitCastAction) {
		e.clearTurn()
	}
	e.ActorState = actorStatePickupComplete
	w.latchPost(i) // the completion stores the post at the own cell (AI-645)
	w.syncSavedOrderState(i)
	w.syncSavedPost(i)
	w.syncCurrentActorOrder(i)
	w.normaliseSavedTargetOrders()
	return true
}

// cancelSackPickup ends a pickup or collect order the settle cannot finish.
func (w *World) cancelSackPickup(id EntityID) {
	if i := indexOfEntity(w.entities, id); i >= 0 {
		if k := w.entities[i].PendingOrder.Kind; k == PendingPickup || k == PendingCollect {
			w.entities[i].PendingOrder = PendingOrder{}
		}
	}
}

// stepPickupCompletions is actor order progress, not the phase-6 AI decision.
// It runs after that decision: completing on phase 6 cannot acquire a target
// retroactively on the same pass. An off-map actor keeps its pending order,
// just as takeOffMap preserves movement, attack and escort orders. An actor
// whose pickup the order's arm completed on this Step completes on the next.
func (w *World) stepPickupCompletions(pickedUp []EntityID) {
	for i := range w.entities {
		e := &w.entities[i]
		if e.ActorState != actorStatePickupComplete || !e.Alive() || slices.Contains(pickedUp, e.ID) {
			continue
		}
		if e.PendingOrder.Kind == PendingPickupComplete {
			continue
		}
		// Script orders can change an existing command group without going
		// through commandGroup. That replacement wins as player orders do.
		if e.Owner != 0 {
			g := w.savedGroupFor(e.ID)
			if g == nil || g.AI[0x20] != orderNone {
				e.ActorState = actorStateGuard
				w.syncSavedOrderState(i)
				continue
			}
		}
		if e.OffMap {
			continue
		}
		e.ActorState = actorStateAcquire
		w.syncSavedOrderState(i)
	}
}

// syncSavedOrderState writes the actor's state into its registry order, the
// record the Group dispatch reads (savedActorDispatch).
func (w *World) syncSavedOrderState(i int) {
	if o := w.savedOrder(w.entities[i].ID); o != nil {
		o.State = uint32(w.entities[i].ActorState)
	}
}

func pickupCompletionGroupsFault(ents []Entity, groups []groupAI, saved *savedGroupState) error {
	for _, e := range ents {
		if e.ActorState != actorStatePickupComplete || e.Owner == 0 {
			continue
		}
		// SAVED GROUPS HOLD THE OWN GROUP RECORD THIS ENTITY'S WRITE
		// LANDED ON (1113): decode-time saved Group state is already split
		// out of data before this runs (UnmarshalBinary's own splitSavedGroups),
		// so a continued-from-original save is checked against the SAME
		// record commandSavedGroup wrote, not against w.groups, which a
		// saved-Group world's own commandGroup reroute never populates.
		if saved != nil {
			g := savedGroupForIn(saved, e.ID)
			if e.Owner >= scriptprofile.MaxPlayers || e.CommandGroup == 0 || g == nil || g.AI[0x20] != orderNone {
				return fmt.Errorf("sim: entity %d pickup completion requires group order zero", e.ID)
			}
			continue
		}
		id := effectiveGroup(&e)
		i := sort.Search(len(groups), func(i int) bool {
			return groups[i].owner > e.Owner || groups[i].owner == e.Owner && groups[i].group >= id
		})
		if e.Owner >= scriptprofile.MaxPlayers || e.CommandGroup == 0 || i == len(groups) || groups[i].owner != e.Owner || groups[i].group != id || groups[i].order != orderNone {
			return fmt.Errorf("sim: entity %d pickup completion requires group order zero", e.ID)
		}
	}
	return nil
}
