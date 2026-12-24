package sav

import (
	"encoding/binary"
	"fmt"
)

// TownActorState is the part of an actor record a town document carries from
// the last mission or from the actor's constructor (SAV-1353): the state word
// +0x50, the byte +0x136, the action-run end +0x138, the byte +0x6c, the
// Mover with its two word lists, the Order with its word ring, the Token
// Position and the bytes no evidence names.
type TownActorState struct {
	State    uint32
	Done     uint8
	Deadline uint32
	Timer    uint8
	// Mover is the 180-byte Mover record, nil when the record holds none.
	Mover                     []byte
	StaticRoute, DynamicRoute []uint16
	// Order is the 148-byte Order record, nil when the record holds none.
	Order     []byte
	OrderRing []uint16
	// Command is the second game's 184-byte command, nil in the first game's.
	Command []byte
	// Position is the 12-byte Token Position (SAV-1393).
	Position []byte
	// Fields are the record's fields that hold bytes no evidence names, each
	// as its record bytes.
	Fields map[string][]byte
}

func townActorState(r *Record) (TownActorState, error) {
	s := TownActorState{Done: uint8(r.value("U136")), Deadline: r.value("U138"), Timer: uint8(r.value("U6C")),
		Position: append([]byte(nil), r.Raw["Block12"]...), Fields: map[string][]byte{}}
	for _, name := range []string{"T08", "T1C", "SpellsHeader"} {
		s.Fields[name] = binary.LittleEndian.AppendUint32(nil, r.value(name))
	}
	for _, name := range []string{"UA6", "UBE", "U114", "UD4"} {
		s.Fields[name] = append([]byte(nil), r.Raw[name]...)
	}
	if raw := r.Raw["U50"]; len(raw) == 4 {
		s.State = u32(raw, 0)
	} else if len(raw) != 0 {
		return TownActorState{}, fmt.Errorf("sav: the %s at %d has a %d-byte state word", r.Class, r.Off, len(raw))
	}
	if raw := r.Raw["U154"]; len(raw) == 180 {
		s.Mover = append([]byte(nil), raw...)
	} else if len(raw) != 0 {
		return TownActorState{}, fmt.Errorf("sav: the %s at %d has a %d-byte Mover", r.Class, r.Off, len(raw))
	}
	if raw := r.Raw["U158"]; len(raw) == 148 {
		s.Order = append([]byte(nil), raw...)
	} else if len(raw) != 0 {
		return TownActorState{}, fmt.Errorf("sav: the %s at %d has a %d-byte Order", r.Class, r.Off, len(raw))
	}
	s.Command = append([]byte(nil), r.Raw[secondCreatureSpells.block]...)
	for _, list := range []struct {
		name   string
		target *[]uint16
	}{{"U15C", &s.StaticRoute}, {"U178", &s.DynamicRoute}, {"U158_90", &s.OrderRing}} {
		raw := r.Raw[list.name]
		if len(raw) != 2*r.Counts[list.name] {
			return TownActorState{}, fmt.Errorf("sav: the %s at %d has an incomplete %s list: raw %d count %d", r.Class, r.Off, list.name, len(raw), r.Counts[list.name])
		}
		for i := 0; i < len(raw); i += 2 {
			*list.target = append(*list.target, u16(raw, i))
		}
	}
	return s, nil
}
