package sim

import (
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/scriptprofile"
)

// unpaidOwnerFormVersion wraps only Worlds that hold an unpaid owner.
const unpaidOwnerFormVersion byte = 168

// selfMarkClear is the part of a diplomacy byte that keeps an owner's units
// out of the map build's Self mark: bits 0..2 (R2-ENGINE-535).
const selfMarkClear = 7

// MarkSelfDiplomacy is the map build's Self loop, marking what the profile's
// selfMarkRule names (R2-ENGINE-535, R2-ENGINE-4044). runs is
// Session +0x74, the map's type-0 dword 0x84 above 1; self is the first
// Player whose name is exactly Self, 0 for none.
func (w *World) MarkSelfDiplomacy(runs bool, self uint32) {
	if !runs || self == 0 {
		return
	}
	selfMarks[w.game.selfMark](w, self)
}

// selfMarkRule is which units the map build's Self loop marks.
type selfMarkRule uint8

const (
	selfMarkPlayers selfMarkRule = iota
	selfMarkComputerUnits
)

// selfMarks: the first game marks the computer players themselves (UNIT-675).
// The second marks every unit of a
// computer owner (owner +0x2c not 0, read as the participant word the type-10
// pass also reads) whose diplomacy byte toward self has bits 0..2 clear, with
// the reward mark Summon and Animate Dead also store.
var selfMarks = [...]func(w *World, self uint32){
	selfMarkPlayers:       (*World).markSelfPlayers,
	selfMarkComputerUnits: (*World).markComputerSelf,
}

// markSelfPlayers marks only a player the World holds: a slot nobody holds has
// no relation to read.
func (w *World) markSelfPlayers(self uint32) {
	players, known := w.CurrentPlayers()
	for slot := uint32(1); slot < w.players(); slot++ {
		if known && !slices.ContainsFunc(players, func(p SavedGroupPlayer) bool { return p.Slot == slot }) {
			continue
		}
		if owned, human := w.slotControl(slot); owned && !human && w.relations.Byte(slot, self)&selfMarkClear == 0 {
			w.unpaidOwners[slot] = true
		}
	}
}

func (w *World) markComputerSelf(self uint32) {
	for i := range w.entities {
		e := &w.entities[i]
		if owned, human := w.slotControl(e.Owner); !owned || human || w.relations.Byte(e.Owner, self)&selfMarkClear != 0 {
			continue
		}
		e.SuppressRewards = true
	}
}

// ownerPaysNothing reports a victim of a player the first game's map build
// marked: the kill and blow awards end there, and the cast award does not ask
// (UNIT-675).
func (w *World) ownerPaysNothing(victim Entity) bool {
	return victim.Owner < scriptprofile.MaxPlayers && w.unpaidOwners[victim.Owner]
}

func (w *World) appendUnpaidOwners(b []byte) []byte {
	ws := beginWrapper(b)
	for slot, unpaid := range w.unpaidOwners {
		if unpaid {
			b = binary.LittleEndian.AppendUint32(b, uint32(slot))
		}
	}
	if len(b) == ws.at {
		return b
	}
	return endWrapper(b, ws, unpaidOwnerFormVersion)
}

func (w *World) unmarshalUnpaidOwners(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed unpaid owner section") }
	env, ok := readWrapper(data, unpaidOwnerFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) == 0 || len(s)%4 != 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	for at := 0; at < len(s); at += 4 {
		slot := binary.LittleEndian.Uint32(s[at:])
		if slot >= scriptprofile.MaxPlayers {
			return fail()
		}
		next.unpaidOwners[slot] = true
	}
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	next.markAllSpeedSlowed()
	*w = next
	return nil
}
