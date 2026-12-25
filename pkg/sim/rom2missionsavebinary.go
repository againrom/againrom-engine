package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
	"sort"
)

const rom2MissionSaveFormVersion byte = 149

const (
	rom2SaveFlagSession byte = 1 << 0
	rom2SaveFlagCells   byte = 1 << 1
	rom2SaveFlagChain   byte = 1 << 2
	rom2SaveFlagCommand byte = 1 << 3
	rom2SaveFlagPlayers byte = 1 << 4
	rom2SaveFlagItems   byte = 1 << 5
	// rom2SaveFlagWait lists the entities whose CastWait is wrappedRecovery,
	// which the entity record's wait byte holds as 0.
	rom2SaveFlagWait byte = 1 << 6
	// rom2SaveFlagCapacity lists the Items that hold their own capacity.
	rom2SaveFlagCapacity byte = 1 << 7
)

// wrappedWaits is the ascending entity indices whose CastWait is
// wrappedRecovery.
func (w *World) wrappedWaits() []uint32 {
	var out []uint32
	for i, e := range w.entities {
		if _, wrapped := waitByte(e); wrapped {
			out = append(out, uint32(i))
		}
	}
	return out
}

const (
	rom2CellMaskBuilding  byte = 1 << 0
	rom2CellMaskFootprint byte = 1 << 1
	rom2CellMaskEmbedded  byte = 1 << 2
)

func (r SavedCellRecord) hasROM2Extra() bool {
	return r.UnresolvedBuilding != 0 || r.HasFootprints || r.HasEmbeddedKey
}

func (w *World) appendROM2MissionSave(b []byte) []byte {
	var flags byte
	if w.sessionExtras != (SessionExtras{}) {
		flags |= rom2SaveFlagSession
	}
	var extraCells int
	for _, r := range w.savedCellRecords {
		if r.hasROM2Extra() {
			extraCells++
		}
	}
	if extraCells > 0 {
		flags |= rom2SaveFlagCells
	}
	if len(w.cellChain) > 0 {
		flags |= rom2SaveFlagChain
	}
	if len(w.savedCommands) > 0 {
		flags |= rom2SaveFlagCommand
	}
	if len(w.savedPlayerTables) > 0 {
		flags |= rom2SaveFlagPlayers
	}
	items, capacities := w.loadedItemRows()
	if len(items) > 0 {
		flags |= rom2SaveFlagItems
	}
	if len(capacities) > 0 {
		flags |= rom2SaveFlagCapacity
	}
	waits := w.wrappedWaits()
	if len(waits) > 0 {
		flags |= rom2SaveFlagWait
	}
	if flags == 0 {
		return b
	}
	ws := beginWrapper(b)
	b = append(b, flags)
	if flags&rom2SaveFlagSession != 0 {
		ex := w.sessionExtras
		b = binary.LittleEndian.AppendUint32(b, ex.DiplomacyOwner)
		b = append(b, ex.FlagA48, ex.FlagA49)
		b = binary.LittleEndian.AppendUint32(b, ex.Counter)
		b = binary.LittleEndian.AppendUint32(b, ex.OutcomeMid)
	}
	if flags&rom2SaveFlagCells != 0 {
		b = binary.LittleEndian.AppendUint32(b, uint32(extraCells))
		for _, r := range w.savedCellRecords {
			if !r.hasROM2Extra() {
				continue
			}
			var mask byte
			if r.UnresolvedBuilding != 0 {
				mask |= rom2CellMaskBuilding
			}
			if r.HasFootprints {
				mask |= rom2CellMaskFootprint
			}
			if r.HasEmbeddedKey {
				mask |= rom2CellMaskEmbedded
			}
			b = binary.LittleEndian.AppendUint16(b, r.Cell)
			b = append(b, mask)
			if mask&rom2CellMaskBuilding != 0 {
				b = binary.LittleEndian.AppendUint32(b, r.UnresolvedBuilding)
			}
			if mask&rom2CellMaskFootprint != 0 {
				b = appendSavedCellActorSlot(b, r.FootGround)
				b = appendSavedCellActorSlot(b, r.FootAir)
			}
			if mask&rom2CellMaskEmbedded != 0 {
				b = binary.LittleEndian.AppendUint16(b, r.EmbeddedKey)
			}
		}
	}
	if flags&rom2SaveFlagChain != 0 {
		b = binary.LittleEndian.AppendUint32(b, uint32(len(w.cellChain)))
		for _, k := range w.cellChain {
			b = binary.LittleEndian.AppendUint16(b, k)
		}
	}
	if flags&rom2SaveFlagCommand != 0 {
		b = appendSavedCommands(b, w.savedCommands)
	}
	if flags&rom2SaveFlagPlayers != 0 {
		b = appendSavedPlayerTables(b, w.savedPlayerTables)
	}
	if flags&rom2SaveFlagItems != 0 {
		b = appendLoadedItemRows(b, items)
	}
	if flags&rom2SaveFlagWait != 0 {
		b = binary.LittleEndian.AppendUint32(b, uint32(len(waits)))
		for _, i := range waits {
			b = binary.LittleEndian.AppendUint32(b, i)
		}
	}
	if flags&rom2SaveFlagCapacity != 0 {
		b = appendLoadedItemRows(b, capacities)
	}
	return endWrapper(b, ws, rom2MissionSaveFormVersion)
}

// readWrappedWaits gives each listed entity that may wait, its wait byte 0,
// the wait wrappedRecovery; the list is nonempty and ascending.
func readWrappedWaits(entities []Entity, s []byte, at int) ([]Entity, int, bool) {
	if at+4 > len(s) {
		return nil, 0, false
	}
	n := uint64(binary.LittleEndian.Uint32(s[at:]))
	at += 4
	if n == 0 || n > uint64(len(entities)) || uint64(len(s)-at) < 4*n {
		return nil, 0, false
	}
	out := slices.Clone(entities)
	prior := int64(-1)
	for range n {
		i := int64(binary.LittleEndian.Uint32(s[at:]))
		at += 4
		if i <= prior || i >= int64(len(out)) || !out[i].Alive() && !out[i].HealthOnly() {
			return nil, 0, false
		}
		// The base form wrote the low byte, so a listed wait reads 0 there.
		if b, _ := waitByte(out[i]); b != 0 {
			return nil, 0, false
		}
		prior = i
		out[i].CastWait = wrappedRecovery
	}
	return out, at, true
}

func appendSavedCellActorSlot(b []byte, slot SavedCellActorSlot) []byte {
	b = binary.LittleEndian.AppendUint32(b, slot.Key)
	if slot.Bound {
		b = binary.LittleEndian.AppendUint32(b, uint32(slot.Entity))
		b = append(b, 1)
	} else {
		b = binary.LittleEndian.AppendUint32(b, 0)
		b = append(b, 0)
	}
	return b
}

func decodeSavedCellActorSlot(s []byte) (SavedCellActorSlot, bool) {
	if len(s) < 9 || s[8] > 1 {
		return SavedCellActorSlot{}, false
	}
	slot := SavedCellActorSlot{
		Key:    binary.LittleEndian.Uint32(s[0:4]),
		Entity: EntityID(binary.LittleEndian.Uint32(s[4:8])),
		Bound:  s[8] == 1,
	}
	if !slot.Bound && slot.Entity != 0 {
		return SavedCellActorSlot{}, false
	}
	return slot, true
}

func (w *World) unmarshalROM2MissionSave(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed second-game mission save section") }
	env, ok := readWrapper(data, rom2MissionSaveFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) < 1 {
		return fail()
	}
	flags := s[0]
	if flags == 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	at := 1
	if flags&rom2SaveFlagSession != 0 {
		if at+14 > len(s) {
			return fail()
		}
		ex := SessionExtras{
			DiplomacyOwner: binary.LittleEndian.Uint32(s[at : at+4]),
			FlagA48:        s[at+4],
			FlagA49:        s[at+5],
			Counter:        binary.LittleEndian.Uint32(s[at+6 : at+10]),
			OutcomeMid:     binary.LittleEndian.Uint32(s[at+10 : at+14]),
		}
		if ex == (SessionExtras{}) {
			return fail()
		}
		next.sessionExtras = ex
		at += 14
	}
	if flags&rom2SaveFlagCells != 0 {
		if at+4 > len(s) {
			return fail()
		}
		n := binary.LittleEndian.Uint32(s[at : at+4])
		at += 4
		if n == 0 || int(n) > len(next.savedCellRecords) {
			return fail()
		}
		records := slices.Clone(next.savedCellRecords)
		var prev uint16
		for k := range n {
			if at+3 > len(s) {
				return fail()
			}
			cell := binary.LittleEndian.Uint16(s[at : at+2])
			mask := s[at+2]
			at += 3
			if mask == 0 || mask&^(rom2CellMaskBuilding|rom2CellMaskFootprint|rom2CellMaskEmbedded) != 0 {
				return fail()
			}
			if k > 0 && cell <= prev {
				return fail()
			}
			prev = cell
			idx := sort.Search(len(records), func(i int) bool { return records[i].Cell >= cell })
			if idx == len(records) || records[idx].Cell != cell {
				return fail()
			}
			if mask&rom2CellMaskBuilding != 0 {
				if at+4 > len(s) {
					return fail()
				}
				v := binary.LittleEndian.Uint32(s[at : at+4])
				at += 4
				if v == 0 {
					return fail()
				}
				records[idx].UnresolvedBuilding = v
			}
			if mask&rom2CellMaskFootprint != 0 {
				if at+18 > len(s) {
					return fail()
				}
				fg, ok1 := decodeSavedCellActorSlot(s[at : at+9])
				fa, ok2 := decodeSavedCellActorSlot(s[at+9 : at+18])
				if !ok1 || !ok2 {
					return fail()
				}
				records[idx].HasFootprints = true
				records[idx].FootGround, records[idx].FootAir = fg, fa
				at += 18
			}
			if mask&rom2CellMaskEmbedded != 0 {
				if at+2 > len(s) {
					return fail()
				}
				records[idx].HasEmbeddedKey = true
				records[idx].EmbeddedKey = binary.LittleEndian.Uint16(s[at : at+2])
				at += 2
			}
		}
		next.savedCellRecords = records
	}
	if flags&rom2SaveFlagChain != 0 {
		if at+4 > len(s) {
			return fail()
		}
		n := binary.LittleEndian.Uint32(s[at : at+4])
		at += 4
		if n == 0 || n > 65536 || int64(n)*2 > int64(len(s)-at) {
			return fail()
		}
		chain := make([]uint16, n)
		seen := make(map[uint16]bool, n)
		for i := range n {
			k := binary.LittleEndian.Uint16(s[at : at+2])
			at += 2
			if seen[k] {
				return fail()
			}
			seen[k] = true
			chain[i] = k
		}
		next.cellChain = chain
	}
	if flags&rom2SaveFlagCommand != 0 {
		rows, rest, ok := decodeSavedCommands(s[at:])
		if !ok {
			return fail()
		}
		next.savedCommands, at = rows, len(s)-len(rest)
	}
	if flags&rom2SaveFlagPlayers != 0 {
		rows, rest, ok := decodeSavedPlayerTables(s[at:])
		if !ok {
			return fail()
		}
		next.savedPlayerTables, at = rows, len(s)-len(rest)
	}
	if flags&rom2SaveFlagItems != 0 {
		rest, ok := next.readLoadedItemRows(s[at:], false)
		if !ok {
			return fail()
		}
		at = len(s) - len(rest)
	}
	if flags&rom2SaveFlagWait != 0 {
		ok := false
		if next.entities, at, ok = readWrappedWaits(next.entities, s, at); !ok {
			return fail()
		}
	}
	if flags&rom2SaveFlagCapacity != 0 {
		rest, ok := next.readLoadedItemRows(s[at:], true)
		if !ok {
			return fail()
		}
		at = len(s) - len(rest)
	}
	if at != len(s) || !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
