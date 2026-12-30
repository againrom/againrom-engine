package sim

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
)

// SavedCommandLen is the width of a loaded second-game Unit command.
const SavedCommandLen = 184

// savedCommandSlots is the number of a command's reference slots.
const savedCommandSlots = 7

// SavedCommand is a loaded second-game Unit command: the bytes of the block,
// and the actor or own-book spell each resolved reference slot names.
// Ordered marks an order reset since the LOAD, Posted a stored post, Body a
// command a dead-list record held.
type SavedCommand struct {
	Entity  EntityID
	Bytes   []byte
	Refs    []SavedCommandRef `json:",omitempty"`
	Ordered bool              `json:",omitempty"`
	Posted  bool              `json:",omitempty"`
	Body    bool              `json:",omitempty"`
}

// SavedCommandRef is reference slot Slot's actor, or with a Spell the
// number of that spell in the actor's own book.
type SavedCommandRef struct {
	Slot   uint8
	Entity EntityID `json:",omitempty"`
	Spell  uint16   `json:",omitempty"`
}

func validSavedCommands(rows []SavedCommand) error {
	for i, r := range rows {
		if i > 0 && r.Entity <= rows[i-1].Entity || len(r.Bytes) != SavedCommandLen || len(r.Refs) > savedCommandSlots {
			return fmt.Errorf("sim: loaded command row %d is malformed", i)
		}
		for j, ref := range r.Refs {
			if ref.Slot >= savedCommandSlots || j > 0 && ref.Slot <= r.Refs[j-1].Slot || ref.Entity != 0 && ref.Spell != 0 {
				return fmt.Errorf("sim: loaded command row %d has a malformed reference", i)
			}
		}
	}
	return nil
}

func cloneSavedCommands(rows []SavedCommand) []SavedCommand {
	out := slices.Clone(rows)
	for i := range out {
		out[i].Bytes, out[i].Refs = slices.Clone(out[i].Bytes), slices.Clone(out[i].Refs)
	}
	return out
}

// ImportSavedCommands replaces the loaded commands.
func (w *World) ImportSavedCommands(rows []SavedCommand) error {
	rows = cloneSavedCommands(rows)
	slices.SortFunc(rows, savedCommandOrder)
	if err := validSavedCommands(rows); err != nil {
		return err
	}
	for _, r := range rows {
		if indexOfEntity(w.entities, r.Entity) < 0 && !w.holdsOriginalBody(r.Entity) {
			return fmt.Errorf("sim: loaded command names an actor the World does not hold")
		}
	}
	w.savedCommands = rows
	return nil
}

// SavedCommands is the loaded commands, by entity.
func (w *World) SavedCommands() []SavedCommand { return cloneSavedCommands(w.savedCommands) }

// CommandRange is the range byte an order reset stores for an actor
// (R2-ENGINE-1106).
func (w *World) CommandRange(id EntityID) (uint8, bool) {
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return 0, false
	}
	return uint8(w.attackRange(i)), true
}

func (w *World) holdsOriginalBody(id EntityID) bool {
	return slices.ContainsFunc(w.originalDead, func(r originalDeadRecord) bool { return r.ID == id })
}

func savedCommandOrder(a, b SavedCommand) int { return int(int64(a.Entity) - int64(b.Entity)) }

func (w *World) noteSavedCommand(id EntityID, ordered, posted bool) {
	at, ok := slices.BinarySearchFunc(w.savedCommands, SavedCommand{Entity: id}, savedCommandOrder)
	if !ok {
		return
	}
	r := w.savedCommands[at]
	if ordered = ordered || r.Ordered; ordered == r.Ordered && (posted || r.Posted) == r.Posted {
		return
	}
	r.Ordered, r.Posted = ordered, posted || r.Posted
	w.savedCommands = slices.Clone(w.savedCommands)
	w.savedCommands[at] = r
}

// noteCommandOrder marks a loaded command's order as replaced.
func (w *World) noteCommandOrder(id EntityID) { w.noteSavedCommand(id, true, false) }

// releaseLoadedCasts resets each loaded command of a retained cast, prepared
// byte 8 or 9, whose cast has ended: an idle unit holds 0 there
// (R2-ENGINE-5934). A SAVE would give the byte back, and LOAD the cast.
func (w *World) releaseLoadedCasts() {
	for _, r := range w.savedCommands {
		if r.Ordered || r.Body || r.Bytes[8] != CastOrderKind(false) && r.Bytes[8] != CastOrderKind(true) {
			continue
		}
		i := indexOfEntity(w.entities, r.Entity)
		if i < 0 || w.entities[i].PendingOrder.Kind != PendingNone {
			continue
		}
		if s := w.orderStateAt(i); s.book == castNone && s.scroll == scrollNone {
			w.noteCommandOrder(r.Entity)
		}
	}
}

// noteCommandOffsets writes the members' new formation offsets into their
// loaded commands too. A SAVE keeps the loaded pair where the current order
// holds zero, so without this a zero the order stored would not be saved.
func (w *World) noteCommandOffsets(members []int) {
	if len(w.savedCommands) == 0 {
		return
	}
	copied := false
	for _, i := range members {
		id := w.entities[i].ID
		at, ok := slices.BinarySearchFunc(w.savedCommands, SavedCommand{Entity: id}, savedCommandOrder)
		if !ok {
			continue
		}
		pair, row := w.savedOrder(id).Raw[0x24:0x28], w.savedCommands[at].Bytes
		if bytes.Equal(row[0x24:0x28], pair) {
			continue
		}
		if !copied {
			w.savedCommands, copied = slices.Clone(w.savedCommands), true
		}
		row = slices.Clone(row)
		copy(row[0x24:0x28], pair)
		w.savedCommands[at].Bytes = row
	}
}

// latchPost makes actor i's post its own cell.
func (w *World) latchPost(i int) {
	e := &w.entities[i]
	e.PostX, e.PostY = e.X, e.Y
	w.noteSavedCommand(e.ID, false, true)
}

// dropSavedCommand forgets a removed actor's command and each slot's hold on
// it; the slot keeps the loaded key (R2-ENGINE-2392).
func (w *World) dropSavedCommand(id EntityID) {
	if len(w.savedCommands) == 0 {
		return
	}
	rows := cloneSavedCommands(w.savedCommands)
	rows = slices.DeleteFunc(rows, func(r SavedCommand) bool { return r.Entity == id })
	for i := range rows {
		rows[i].Refs = slices.DeleteFunc(rows[i].Refs, func(ref SavedCommandRef) bool { return ref.Spell == 0 && ref.Entity == id })
	}
	w.savedCommands = rows
}

const (
	savedCommandOrdered byte = 1 << iota
	savedCommandPosted
	savedCommandBody
)

func appendSavedCommands(b []byte, rows []SavedCommand) []byte {
	b = binary.LittleEndian.AppendUint32(b, uint32(len(rows)))
	for _, r := range rows {
		var flags byte
		if r.Ordered {
			flags |= savedCommandOrdered
		}
		if r.Posted {
			flags |= savedCommandPosted
		}
		if r.Body {
			flags |= savedCommandBody
		}
		b = binary.LittleEndian.AppendUint32(b, uint32(r.Entity))
		b = append(append(b, flags, byte(len(r.Refs))), r.Bytes...)
		for _, ref := range r.Refs {
			b = append(b, ref.Slot)
			b = binary.LittleEndian.AppendUint32(b, uint32(ref.Entity))
			b = binary.LittleEndian.AppendUint16(b, ref.Spell)
		}
	}
	return b
}

// decodeSavedCommands reads rows from s and answers the bytes past them.
func decodeSavedCommands(s []byte) ([]SavedCommand, []byte, bool) {
	const fixed, refLen = 6 + SavedCommandLen, 7
	if len(s) < 4 {
		return nil, nil, false
	}
	n := binary.LittleEndian.Uint32(s)
	s = s[4:]
	if n == 0 || uint64(n)*fixed > uint64(len(s)) {
		return nil, nil, false
	}
	rows := make([]SavedCommand, 0, n)
	for range n {
		if len(s) < fixed || s[4]&^(savedCommandOrdered|savedCommandPosted|savedCommandBody) != 0 || int(s[5]) > savedCommandSlots || len(s) < fixed+refLen*int(s[5]) {
			return nil, nil, false
		}
		r := SavedCommand{Entity: EntityID(binary.LittleEndian.Uint32(s)), Bytes: slices.Clone(s[6:fixed]),
			Ordered: s[4]&savedCommandOrdered != 0, Posted: s[4]&savedCommandPosted != 0, Body: s[4]&savedCommandBody != 0}
		refs := s[5]
		s = s[fixed:]
		for range refs {
			r.Refs = append(r.Refs, SavedCommandRef{Slot: s[0], Entity: EntityID(binary.LittleEndian.Uint32(s[1:])), Spell: binary.LittleEndian.Uint16(s[5:])})
			s = s[refLen:]
		}
		rows = append(rows, r)
	}
	return rows, s, validSavedCommands(rows) == nil
}
