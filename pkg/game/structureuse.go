package game

import (
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

func (mw *mapWorld) useStructure(entity, structure uint32) {
	mw.pending = append(mw.pending, sim.UseStructure(sim.EntityID(entity), sim.StructureID(structure)))
}

func (mw *mapWorld) restoreStructureUseMetadata(table *mapload.Table) {
	if sources, _, present := mw.world.SavedStructures(); present {
		fresh := mw.world.Structures()
		for i := range fresh {
			for _, source := range sources {
				if source.ID == fresh[i].ID {
					mapload.StructureUseMetadata(&fresh[i], uint16(source.Kind), table)
					break
				}
			}
		}
		mw.world.RestoreStructureUseMetadata(fresh)
	}
	if mw.mission != nil && mw.mission.state != nil {
		transformWorldCarriers(carrierLoad{w: mw.world, m: mw.mission.state.Map, table: table})
	}
}

// restorePointerSlots gives a loaded Pointer the action slot of its record in
// saved (R2-ENGINE-5284). An older form holds none: the map placement of the
// same ID, kind and cell derives it, and one the map does not place is
// PointerUnnamed. Without saved, a World of a saved roster has its slots.
func restorePointerSlots(w *sim.World, m *alm.Map, table *mapload.Table, saved map[sim.StructureID]int32) {
	if _, _, loaded := w.SavedStructures(); loaded && saved == nil {
		return
	}
	placed := mapload.Structures(m, table)
	fresh := w.Structures()
	for i, s := range fresh {
		id := int(s.ID)
		if !sim.PointerKind(s.Kind) {
			continue
		}
		if slot, held := saved[s.ID]; held {
			fresh[i].UseAmount = slot
		} else if id < len(placed) && placed[id].Kind == s.Kind && placed[id].Col == s.Col && placed[id].Row == s.Row {
			fresh[i].UseAmount = placed[id].UseAmount
		} else if s.UseAmount == 0 {
			fresh[i].UseAmount = sim.PointerUnnamed
		}
	}
	w.RestoreStructureUseMetadata(fresh)
}
