package sav

import (
	"encoding/binary"
	"slices"
	"strconv"
)

// ObjectGroups is the count of numbered unit groups a state store can hold
// beside the selection: the int arrays Group0 to Group9 of /Objects, each
// present only when it has a unit (SAV-1437, R2-SESSION-577).
const ObjectGroups = 10

const objectsDirectory = "Objects"

func objectGroupName(n int) string { return "Group" + strconv.Itoa(n) }

// ObjectGroupPath is the leaf of numbered group n.
func ObjectGroupPath(n int) string { return "/" + objectsDirectory + "/" + objectGroupName(n) }

// SetObjectGroup writes the runtime IDs of numbered group n. A group without
// a unit has no leaf.
func SetObjectGroup(state *DocumentStateData, n int, ids []uint32) {
	if len(ids) == 0 {
		removeStateRecord(state, ObjectGroupPath(n))
		return
	}
	data := make([]byte, 0, 4*len(ids))
	for _, id := range ids {
		data = binary.LittleEndian.AppendUint32(data, id)
	}
	storeStateRecord(state, CityStateRecordData{Path: ObjectGroupPath(n), Value: CityStateValueData{Kind: 6, Bytes: data}})
}

// SpeedPath is the leaf of the game's speed.
const SpeedPath = "/GameOptions/Speed"

// OptionalLeaves are the leaves of the common shape a store may lack: a LOAD
// of either game then keeps the value held before it (SAV-1485,
// R2-ENGINE-1402, R2-ENGINE-4602).
var OptionalLeaves = []string{
	"/GameOptions/Wimpy", "/GameOptions/ShowHP", "/GameOptions/FlyingHP", "/GameOptions/Formation",
	SpeedPath, "/GameOptions/ShowTimeFlow", "/SpellBook/Pressed", "/View/X", "/View/Y",
}

// commonStateShape is the shape a town and a mission store share, with the
// numbered groups state holds, in name order, and without the optional leaves
// state lacks.
func commonStateShape(state *cityState) ([]stateDirectory, error) {
	shape := slices.Clone(cityStateShape)
	if state == nil {
		return shape, nil
	}
	at := slices.IndexFunc(shape, func(d stateDirectory) bool { return d.directory == objectsDirectory })
	lookup := state.leafIndex()
	var children []stateLeaf
	for n := range ObjectGroups {
		if _, present, err := lookup.read(ObjectGroupPath(n)); err != nil {
			return nil, err
		} else if present {
			children = append(children, stateLeaf{objectGroupName(n), 6})
		}
	}
	shape[at].children = append(children, shape[at].children...)
	for _, path := range OptionalLeaves {
		if _, present, err := lookup.read(path); err != nil {
			return nil, err
		} else if !present {
			root, name := splitStatePath(path)
			at := slices.IndexFunc(shape, func(d stateDirectory) bool { return d.directory == root })
			shape[at].children = slices.DeleteFunc(slices.Clone(shape[at].children), func(l stateLeaf) bool { return l.name == name })
		}
	}
	return shape, nil
}
