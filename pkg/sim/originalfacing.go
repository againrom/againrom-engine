package sim

import "fmt"

// OriginalActorFacing names the saved mover's current direction. Incoming
// desired direction, route and turn progress remain outside this import.
type OriginalActorFacing struct {
	ID     EntityID
	Facing uint8
}

// ImportOriginalActorFacings runs before the newly built mission is published.
// The idle native desired direction follows current facing so a later new
// order starts its turn from the restored direction, without resuming an
// invented incoming turn. Both bytes already belong to the native hash/save.
func (w *World) ImportOriginalActorFacings(batch []OriginalActorFacing) error {
	at, err := joinActors(w, "original facing", batch, func(f OriginalActorFacing) EntityID { return f.ID })
	if err != nil {
		return err
	}
	for i, saved := range batch {
		if e := &w.entities[at[i]]; !e.livingOrDying() || e.TurnRemaining != 0 {
			return fmt.Errorf("original facing: entity %d is not an on-map living non-turning actor", saved.ID)
		}
	}
	for i, saved := range batch {
		e := &w.entities[at[i]]
		e.Facing, e.DesiredFacing = saved.Facing, saved.Facing
	}
	return nil
}
