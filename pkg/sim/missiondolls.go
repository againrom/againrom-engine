package sim

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"slices"
)

// MaxMissionDolls bounds the units a World holds a mission doll for.
const MaxMissionDolls = 4096

// MissionDoll is the doll a trigger gave a unit for the rest of its mission
// (DIV-6673). Doll is the doll value a mod names its doll by, never 0: the
// unit with no row keeps its own doll.
type MissionDoll struct {
	Unit EntityID
	Doll int32
}

// setMissionDoll is the change-doll action: unit takes doll, or its own doll
// back for 0. The list is copied, so a World copy that shares it keeps its own.
func (w *World) setMissionDoll(unit EntityID, doll int32) {
	i, found := slices.BinarySearchFunc(w.missionDolls, unit, func(d MissionDoll, id EntityID) int {
		return cmp.Compare(d.Unit, id)
	})
	list := slices.Clone(w.missionDolls)
	switch {
	case doll == 0 && !found:
		return
	case doll == 0:
		list = slices.Delete(list, i, i+1)
	case found:
		list[i].Doll = doll
	case len(list) == MaxMissionDolls:
		return
	default:
		list = slices.Insert(list, i, MissionDoll{Unit: unit, Doll: doll})
	}
	if len(list) == 0 {
		list = nil
	}
	w.missionDolls = list
}

// MissionDollOf is the doll a trigger gave unit id, 0 for its own.
func (w *World) MissionDollOf(id EntityID) int32 {
	if i, found := slices.BinarySearchFunc(w.missionDolls, id, func(d MissionDoll, id EntityID) int { return cmp.Compare(d.Unit, id) }); found {
		return w.missionDolls[i].Doll
	}
	return 0
}

// MissionDolls is a copy of the mission dolls w holds, by unit.
func (w *World) MissionDolls() []MissionDoll { return slices.Clone(w.missionDolls) }

// SeatMissionDolls replaces the mission dolls with list: a SAV LOAD restores
// the dolls its mission gave. A list out of unit order, repeating a unit,
// holding a 0 doll or longer than MaxMissionDolls is refused.
func (w *World) SeatMissionDolls(list []MissionDoll) error {
	if err := validMissionDolls(list); err != nil {
		return err
	}
	if len(list) == 0 {
		list = nil
	}
	w.missionDolls = slices.Clone(list)
	return nil
}

func validMissionDolls(list []MissionDoll) error {
	if len(list) > MaxMissionDolls {
		return fmt.Errorf("%d mission dolls, at most %d", len(list), MaxMissionDolls)
	}
	for i, d := range list {
		if d.Doll == 0 || i > 0 && list[i-1].Unit >= d.Unit {
			return fmt.Errorf("mission doll %d is out of order or empty", i)
		}
	}
	return nil
}

// missionDollFormVersion carries the mission dolls a World holds; a World
// with none writes no form and keeps its bytes.
const missionDollFormVersion byte = 157

func (w *World) appendMissionDolls(b []byte) []byte {
	if len(w.missionDolls) == 0 {
		return b
	}
	ws := beginWrapper(b)
	le := binary.LittleEndian
	for _, d := range w.missionDolls {
		b = le.AppendUint32(b, uint32(d.Unit))
		b = le.AppendUint32(b, uint32(d.Doll))
	}
	return endWrapper(b, ws, missionDollFormVersion)
}

func (w *World) unmarshalMissionDolls(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed mission doll section") }
	env, ok := readWrapper(data, missionDollFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) == 0 || len(s)%8 != 0 || len(s)/8 > MaxMissionDolls {
		return fail()
	}
	le := binary.LittleEndian
	list := make([]MissionDoll, 0, len(s)/8)
	for ; len(s) > 0; s = s[8:] {
		list = append(list, MissionDoll{Unit: EntityID(le.Uint32(s)), Doll: int32(le.Uint32(s[4:]))})
	}
	if validMissionDolls(list) != nil {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	next.missionDolls = list
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
