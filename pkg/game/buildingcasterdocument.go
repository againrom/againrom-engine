package game

import (
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// virtualCasterRecords builds the records of the world's caster list for the
// second game's list after the Sacks (R2-ENGINE-1011): the Token head holds the
// building's location and the owner's Player key, the reach byte and the
// six-byte block hold the rest. The Token's other words have no source in the
// world and are written zero (DIV-4718).
func virtualCasterRecords(w *sim.World, doc *sav.DocumentData) ([]sav.DocumentRecordData, error) {
	list := w.BuildingCasters()
	if len(list) == 0 || doc.World == nil {
		return nil, nil
	}
	used := make(map[uint32]bool, len(doc.Objects))
	for _, object := range doc.Objects {
		for _, v := range object.Values {
			if v.Name == "Identity" || v.Name == "This" {
				used[v.Value] = true
			}
		}
	}
	key := uint32(virtualCasterKeyBase)
	records := make([]sav.DocumentRecordData, 0, len(list))
	for _, c := range list {
		for used[key] {
			key++
		}
		used[key] = true
		r := mustNewRecord("VirtualCaster")
		mustSetValue(&r, "Identity", key)
		mustSetValue(&r, "VC3C", uint32(c.Reach))
		mustSetRaw(&r, "Block12", constructedPositionBlock(int32(c.Cell&0xff), int32(c.Cell>>8), doc.World.TerrainIdentity))
		mustSetRaw(&r, "VC40", []byte{c.Spell, c.Power, c.X, c.Y, byte(c.Tail), byte(c.Tail >> 8)})
		for _, object := range doc.Players {
			player := &doc.Objects[object-1]
			slot, err := savedStructureValue(player, "Slot")
			if err != nil {
				return nil, err
			}
			if slot != c.Owner {
				continue
			}
			reference, err := savedStructureValue(player, "This")
			if err != nil {
				return nil, err
			}
			mustSetValue(&r, "Reference", reference)
			break
		}
		records = append(records, r)
	}
	return records, nil
}

// unownedBuildingCasters is the caster list of w where file, the records of its
// SAVE, cannot state it: a record names the owner by his Player, and an owner
// without one is lost, as is the cap on a power.
func unownedBuildingCasters(w *sim.World, file *sav.DocumentData) []sim.BuildingCaster {
	list := w.BuildingCasters()
	if len(list) == 0 || !w.SavesBuildingCasters() {
		return nil
	}
	players := map[uint32]bool{}
	for i := range file.Objects {
		if file.Objects[i].Class != "Player" {
			continue
		}
		if slot, err := savedStructureValue(&file.Objects[i], "Slot"); err == nil {
			players[slot] = true
		}
	}
	for _, c := range list {
		if !players[c.Owner] || c.Capped {
			return list
		}
	}
	return nil
}

// virtualCasterKeyBase opens the identity range the caster records take; no
// other generated record writes this high byte.
const virtualCasterKeyBase = 0x5f000000

// applyOriginalBuildingCasters replaces the world's caster list with the saved
// one. A game that saves no list has none after a LOAD (UNIT-615). In the
// second game the list is the one the engine's own document says it carried,
// else that of rows, the leaf of a file read by its records, else the file's
// records, else the map's for the buildings still standing: an original file
// where the list is empty, and every save this engine wrote before it carried
// the list (DIV-4718). In a file with rows an empty list says that no tower is
// left. A file's caster whose reference names no Player takes the owner of the
// map's caster on its cell word.
func applyOriginalBuildingCasters(ms *Mission, a *currentActionData, rows *currentMissionRows, casters []sav.VirtualCaster) {
	if ms == nil || ms.Map == nil || ms.World == nil {
		return
	}
	if !ms.World.SavesBuildingCasters() {
		ms.World.DeclareBuildingCasters(nil)
		return
	}
	if a != nil && a.BuildingCastersWritten {
		ms.World.DeclareBuildingCasters(a.BuildingCasters)
		return
	}
	if rows != nil && (len(casters) == 0 || len(rows.Casters) != 0) {
		ms.World.DeclareBuildingCasters(rows.Casters)
		return
	}
	fromMap := mapload.BuildingCasters(ms.Map, ms.World)
	if len(casters) == 0 {
		ms.World.DeclareBuildingCasters(fromMap)
		return
	}
	owners := make(map[uint16]uint32, len(fromMap))
	for _, c := range fromMap {
		owners[c.Cell] = c.Owner
	}
	list := make([]sim.BuildingCaster, len(casters))
	for i, c := range casters {
		owner := c.OwnerSlot
		if !c.OwnerKnown {
			owner = owners[c.Cell]
		}
		list[i] = sim.BuildingCaster{X: c.X, Y: c.Y, Spell: c.Spell, Power: c.Power, Reach: c.Reach, Owner: owner, Cell: c.Cell, Tail: c.Tail}
	}
	ms.World.DeclareBuildingCasters(list)
}
