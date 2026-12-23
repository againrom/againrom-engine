package sim

import (
	"fmt"
	"slices"

	"againrom/pkg/scriptprofile"
)

// humanSlot values in World.humanSlots. Unknown is the zero value, which
// answers the single-player set: SelfSlot is a human owner and every other
// slot is not.
const (
	humanSlotUnknown uint8 = iota
	humanSlotHuman
	humanSlotComputer
	// humanSlotSeated is a human player a network start seated where the
	// Player table marks none; a later sync keeps it.
	humanSlotSeated
)

// SeatHuman makes slot a human player's for a network start, whatever the
// map's Player table says of it. Like the rest of the human set it is not
// in the byte form or the digest; both peers seat the same slots. A seat
// away from SelfSlot ends SelfSlot's implicit single-player human role.
func (w *World) SeatHuman(slot uint32) {
	if slot == 0 || slot >= scriptprofile.MaxPlayers {
		return
	}
	w.humanSlots[slot] = humanSlotSeated
	if slot != SelfSlot && w.humanSlots[SelfSlot] == humanSlotHuman {
		w.humanSlots[SelfSlot] = humanSlotComputer // a sync that ran before the seat set it
	}
}

// RosterMarks are the slots of the map Players a seat's relations come from, 0
// for one the map does not hold.
type RosterMarks struct{ Self, Red, Blue uint32 }

// HumanSeat is one human seated above the map's roster. Blue is his side in
// team play: the original reads it from the record that admits him
// (R2-ENGINE-5902), false being side 0.
type HumanSeat struct {
	Slot uint32
	Blue bool
}

// relationAllied is an ally who shares his sight.
const relationAllied = relationLocked | relationVision

// AdmitHumans gives each seat the relations of the roster's Self entry, both
// ways with slots 2 to 15, and Self's alliance (R2-ENGINE-5555,
// R2-ENGINE-2073, R2-ENGINE-5902). Under the Russian server's rules a roster
// with no Self leaves a deathmatch seat and a computer hostile
// (R2-ENGINE-4442), and in team play side 0 is allied with Red and hostile to
// Blue, side 1 the reverse (R2-ENGINE-4864). The players of present are in the
// session already and keep every relation but those to the new seats.
func (w *World) AdmitHumans(roster RosterMarks, seats []HumanSeat, present ...HumanSeat) {
	mode := GameCooperative
	if w.build.SessionRounds && w.build.SessionMap {
		mode = w.build.GameType
	}
	both := func(a, b uint32, relation byte) {
		w.relations.Set(a, b, relation)
		w.relations.Set(b, a, relation)
	}
	for _, s := range seats {
		seat := s.Slot
		for slot := uint32(1); roster.Self == 0 && mode == GameDeathmatch && slot <= 16; slot++ {
			both(slot, seat, relationHostile)
		}
		if roster.Self != 0 {
			for slot := uint32(2); slot <= 15; slot++ {
				w.relations.Set(slot, seat, w.relations.Byte(slot, roster.Self))
				w.relations.Set(seat, slot, w.relations.Byte(roster.Self, slot))
			}
			w.relations.Set(roster.Self, seat, relationAllied)
		}
		if mode == GameTeamplay && roster.Red != 0 && roster.Blue != 0 {
			ally, foe := roster.Red, roster.Blue
			if s.Blue {
				ally, foe = foe, ally
			}
			both(ally, seat, relationAllied)
			both(foe, seat, relationHostile)
		}
	}
	for _, a := range seats {
		for _, b := range slices.Concat(seats, present) {
			both(a.Slot, b.Slot, seatRelation(mode, a, b))
		}
	}
}

// seatRelation is the relation of two seats: 0 in cooperative play, hostile in
// deathmatch and arena, and in team play allied on one side and hostile across
// (R2-ENGINE-5902). A seat is his own ally.
func seatRelation(mode GameType, a, b HumanSeat) byte {
	switch {
	case a.Slot == b.Slot, mode == GameTeamplay && a.Blue == b.Blue:
		return relationAllied
	case mode == GameCooperative:
		return 0
	}
	return relationHostile
}

// seatedAwayFromSelf reports whether a start seated a human off SelfSlot.
func (w *World) seatedAwayFromSelf() bool {
	for slot := uint32(1); slot < scriptprofile.MaxPlayers; slot++ {
		if slot != SelfSlot && w.humanSlots[slot] == humanSlotSeated {
			return true
		}
	}
	return false
}

type PlayerParticipant struct {
	PlayerID, Value uint32
}

type currentPlayerState struct {
	Players             []SavedGroupPlayer
	Participants        []PlayerParticipant
	ParticipantsPresent bool
}

func cloneCurrentPlayers(s *currentPlayerState) *currentPlayerState {
	if s == nil {
		return nil
	}
	n := *s
	n.Players, n.Participants = slices.Clone(s.Players), slices.Clone(s.Participants)
	return &n
}

// setCurrentPlayers is the one writer of the current Player table: the
// human-owner set follows it. The caller has validated n; nil is no table.
func (w *World) setCurrentPlayers(n *currentPlayerState) {
	w.currentPlayers = n
	w.syncHumanSlots()
}

// CurrentPlayers is independent of command/container provenance and selection.
func (w *World) CurrentPlayers() ([]SavedGroupPlayer, bool) {
	if w.currentPlayers != nil {
		return slices.Clone(w.currentPlayers.Players), true
	}
	return w.SavedGroupPlayers()
}

func (w *World) RestoreCurrentPlayers(players []SavedGroupPlayer, rows []PlayerParticipant, present bool) error {
	n := &currentPlayerState{Players: slices.Clone(players), Participants: slices.Clone(rows), ParticipantsPresent: present}
	if err := currentPlayersFault(n); err != nil {
		return err
	}
	if w.savedGroups != nil && w.savedGroups.fresh { // Decode installs Players before constructing an omitted registry.
		// A constructed registry takes its Player containers from the
		// current Players.
		next := *w
		next.currentPlayers = n
		w.savedGroups = next.constructedGroups(w.savedGroups.native)
		w.setCurrentPlayers(n)
		return nil
	}
	if groups, available := w.SavedGroupPlayers(); available && !slices.Equal(groups, players) {
		return fmt.Errorf("sim: current Player identities differ from command containers")
	}
	w.setCurrentPlayers(n)
	return nil
}

// RestoreCurrentPlayerRegistryAbsent preserves older continuation absence.
// Independent identities and values disappear; command containers remain.
func (w *World) RestoreCurrentPlayerRegistryAbsent() { w.setCurrentPlayers(nil) }

func (w *World) currentPlayersFault() error {
	if err := currentPlayersFault(w.currentPlayers); err != nil {
		return err
	}
	if w.currentPlayers != nil {
		if groups, present := w.SavedGroupPlayers(); present && !slices.Equal(groups, w.currentPlayers.Players) {
			return fmt.Errorf("sim: current Player identities differ from command containers")
		}
	}
	return nil
}

func (w *World) PlayerParticipants() ([]PlayerParticipant, bool) {
	if w.currentPlayers == nil || !w.currentPlayers.ParticipantsPresent {
		return nil, false
	}
	return slices.Clone(w.currentPlayers.Participants), true
}

// The player-unit test. Owner slot 0 is the neutral side, neither a player's
// nor a computer's: both predicates answer false for it, and a rule that
// counts a neutral unit with one side asks "not the other side's".
func (w *World) playerControlledUnit(e Entity) bool { return w.playerControlledSlot(e.Owner) }

func (w *World) computerControlledUnit(e Entity) bool {
	owned, human := w.slotControl(e.Owner)
	return owned && !human
}

func (w *World) playerControlledSlot(slot uint32) bool {
	owned, human := w.slotControl(slot)
	return owned && human
}

// HumanOwner reports whether owner is a human player slot of this world. The
// set is held by the world and is not saved or hashed; a world whose set has
// not been derived holds the single-player set, SelfSlot alone, unless a
// network start seated a human away from SelfSlot.
func (w *World) HumanOwner(owner uint32) bool {
	if owner == 0 || owner >= scriptprofile.MaxPlayers {
		return false
	}
	switch w.humanSlots[owner] {
	case humanSlotHuman, humanSlotSeated:
		return true
	case humanSlotComputer:
		return false
	default:
		return owner == SelfSlot && !w.seatedAwayFromSelf()
	}
}

// HumanOwners returns the world's human player roster slots in ascending order,
// without the players who left the session.
func (w *World) HumanOwners() []uint32 {
	var out []uint32
	for slot := uint32(1); slot < scriptprofile.MaxPlayers; slot++ {
		if w.HumanOwner(slot) && !w.PlayerLeft(slot) {
			out = append(out, slot)
		}
	}
	return out
}

// syncHumanSlots rebuilds the human-owner set from the current Player
// participant words. SelfSlot is always in the set, and an absent table or an
// unlisted or ambiguous slot adds no other human owner (DIV-1569).
func (w *World) syncHumanSlots() {
	offSelf := w.seatedAwayFromSelf()
	for slot := uint32(1); slot < scriptprofile.MaxPlayers; slot++ {
		if w.humanSlots[slot] == humanSlotSeated {
			continue
		}
		if slot == SelfSlot && !offSelf {
			w.humanSlots[slot] = humanSlotHuman
		} else {
			w.humanSlots[slot] = humanSlotComputer
		}
	}
	s := w.currentPlayers
	if s == nil || !s.ParticipantsPresent || len(s.Players) != len(s.Participants) {
		return
	}
	var counts [scriptprofile.MaxPlayers]uint32
	for _, p := range s.Players {
		if p.Slot < scriptprofile.MaxPlayers {
			counts[p.Slot]++
		}
	}
	for i, p := range s.Players {
		if p.Slot == 0 || p.Slot >= scriptprofile.MaxPlayers || counts[p.Slot] != 1 {
			continue
		}
		if p.Slot == SelfSlot || w.humanSlots[p.Slot] == humanSlotSeated {
			continue
		}
		if s.Participants[i].Value == 0 {
			w.humanSlots[p.Slot] = humanSlotHuman
		}
	}
}

// MOVE-TERM-003, AI-ROUTE-045, ALM-140: test the complete control word.
// A missing or ambiguous owner retains the legacy slot policy (DIV-1569).
func (w *World) slotControl(slot uint32) (owned, human bool) {
	if slot == 0 {
		return false, false
	}
	if slot < scriptprofile.MaxPlayers && w.humanSlots[slot] == humanSlotSeated {
		return true, true
	}
	if s := w.currentPlayers; s != nil && s.ParticipantsPresent {
		at := -1
		for i, p := range s.Players {
			if p.Slot == slot {
				if at >= 0 {
					return true, w.HumanOwner(slot)
				}
				at = i
			}
		}
		if at >= 0 {
			return true, s.Participants[at].Value == 0
		}
	}
	return true, w.HumanOwner(slot)
}

// RestorePlayerParticipants replaces the complete exact-ID carrier atomically.
// Absence is independent of a present zero word and never selects a Player.
func (w *World) RestorePlayerParticipants(rows []PlayerParticipant, present bool) error {
	players, available := w.CurrentPlayers()
	if !available {
		return fmt.Errorf("sim: Participant requires exact current Player identities")
	}
	n := &currentPlayerState{Players: players, Participants: slices.Clone(rows), ParticipantsPresent: present}
	if err := currentPlayersFault(n); err != nil {
		return err
	}
	w.setCurrentPlayers(n)
	return nil
}

func (w *World) SetPlayerParticipant(id, value uint32) error {
	rows, _ := w.PlayerParticipants()
	for i := range rows {
		if rows[i].PlayerID == id {
			rows[i].Value = value
			return w.RestorePlayerParticipants(rows, true)
		}
	}
	return fmt.Errorf("sim: Participant lacks exact current Player %d", id)
}

func currentPlayersFault(s *currentPlayerState) error {
	if s == nil {
		return nil
	}
	if len(s.Players) > savedGroupPlayerLimit {
		return fmt.Errorf("sim: current Player population exceeds bound")
	}
	for i, player := range s.Players {
		if player.ID == 0 || i > 0 && s.Players[i-1].ID >= player.ID {
			return fmt.Errorf("sim: current Player identities are not strictly ordered")
		}
	}
	if !s.ParticipantsPresent {
		if len(s.Participants) != 0 {
			return fmt.Errorf("sim: absent Participant carrier has values")
		}
		return nil
	}
	if len(s.Participants) != len(s.Players) {
		return fmt.Errorf("sim: Participant carrier does not cover current Players")
	}
	for i, row := range s.Participants {
		if row.PlayerID == 0 || row.PlayerID != s.Players[i].ID {
			return fmt.Errorf("sim: Participant lacks exact ordered Player identity")
		}
	}
	return nil
}
