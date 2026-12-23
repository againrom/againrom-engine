package sim

import "fmt"

// RestoreCurrentContinuation validates policy, actor values and actions as one
// detached LOAD transaction. A failed field or binding leaves the World intact.
func (w *World) RestoreCurrentContinuation(policy *CurrentWorldPolicy, values map[EntityID]ActorValues, actions ActionContinuations, objects map[SavedObjectID]SavedObjectID, terminalMotions ...CurrentTerminalMotion) error {
	next := *w
	loaded := next.savedMotion
	// The orders the document import installed; a policy without the Group
	// carrier replaces the registry before the actions are restored.
	_, orders, _ := next.SavedGroups()
	if policy != nil {
		if err := next.restoreCurrentPolicy(*policy); err != nil {
			return err
		}
	}
	if values != nil {
		if err := next.restoreActorValues(values); err != nil {
			return err
		}
		if err := restoreAttachedEffectWidths(&next, values); err != nil {
			return err
		}
		next.syncConstructedMemberArchives()
	}
	if err := next.restoreActions(actions, objects, orders); err != nil {
		return err
	}
	if err := next.restoreCurrentTerminalMotions(terminalMotions); err != nil {
		return err
	}
	if policy != nil && !policy.MotionCarrier {
		// The actors' owners, speed words and motion are restored now.
		next.adoptMovers(loaded)
	}
	if policy != nil && policy.EntityIDFloor != nil {
		if *policy.EntityIDFloor > entityIDLimit {
			return fmt.Errorf("sim: current actor identity floor exceeds namespace")
		}
		next.entityIDFloor = max(next.entityIDFloor, *policy.EntityIDFloor)
		next.reserveAbsentEntityIDs(next.ActorIdentityReferences())
	}
	if values != nil {
		for i := range next.entities {
			e := &next.entities[i]
			if e.CorpseDecayed && !values[e.ID].CorpseDecayed && e.legacySpentCorpse() {
				next.finishLegacyTeardown(i)
			}
			// An older save's registry holds a native pack's length here; the
			// actor's own index is the current one, and the next SAVE writes it.
			if c := next.savedObjects.container(next.savedPackOwner(i)); c != nil && c.Present && e.Alive() && !e.ActorLoad.Present {
				c.InsertIndex = next.savedPackIndex(i)
			}
		}
	}
	*w = next
	return nil
}
