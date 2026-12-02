package sim

import "fmt"

type NativeClass struct {
	Present bool
	Fighter bool
}

// skillMage reports whether e carries the actor+0x4c mage bit (bit 4), reading
// explicit class state before falling back to a positive mana maximum.
func skillMage(e Entity) bool {
	if e.ActorLoad.Source.Class == 2 {
		return !e.ActorLoad.Source.Fighter
	}
	if e.ActorLoad.Source.Class == 1 && e.SourceBinding.Class != 0 {
		return e.SourceBinding.ClassFlags&4 != 0
	}
	if e.NativeClass.Present {
		return !e.NativeClass.Fighter
	}
	if e.NativeBasis.ScalarIsKnown(ScalarU4C) {
		return e.NativeBasis.Scalars[ScalarU4C]&4 != 0
	}
	return isMage(e)
}

func (w *World) SetNativeClass(id EntityID, class NativeClass) bool {
	i := indexOfEntity(w.entities, id)
	if i < 0 || w.entities[i].ActorLoad.Source.Class != 0 || class.Present && !w.entities[i].Humanoid || !class.Present && class.Fighter {
		return false
	}
	w.entities[i].NativeClass = class
	return true
}

func (w *World) nativeClassFault() error {
	for _, e := range w.entities {
		if !e.NativeClass.Present && e.NativeClass.Fighter || e.NativeClass.Present && (e.ActorLoad.Source.Class != 0 || !e.Humanoid) {
			return fmt.Errorf("sim: invalid native class for actor %d", e.ID)
		}
	}
	return nil
}
