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

// AdmitHumans gives each human seated above the map's roster the relations of
// the roster's Self entry at slot self, both ways with slots 2 to 15; Self
// gives it sight, and two seats are at 0 both ways (R2-ENGINE-5555,
// R2-ENGINE-2073). A roster with no Self, self 0, admits with none. The
// Russian server's deathmatch copies nothing: a seat and a computer Player
// start hostile both ways (R2-ENGINE-4443, R2-ENGINE-4442).
func (w *World) AdmitHumans(self uint32, seats []uint32) {
	joins := w.build.SessionRounds && w.build.SessionMap && w.build.GameType == GameDeathmatch
	for _, seat := range seats {
		for slot := uint32(1); joins && slot <= 16; slot++ {
			if !slices.Contains(seats, slot) {
				w.relations.Set(slot, seat, relationHostile)
				w.relations.Set(seat, slot, relationHostile)
			}
		}
		if self != 0 && !joins {
			for slot := uint32(2); slot <= 15; slot++ {
				w.relations.Set(slot, seat, w.relations.Byte(slot, self))
				w.relations.Set(seat, slot, w.relations.Byte(self, slot))
			}
			w.relations.Set(self, seat, relationLocked|relationVision)
		}
		for _, other := range seats {
			w.relations.Set(seat, other, 0)
		}
		w.relations.Set(seat, seat, relationLocked|relationVision)
	}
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
		w.savedGroups, w.currentPlayers = next.constructedGroups(w.savedGroups.native), n
		w.syncHumanSlots()
		return nil
	}
	if groups, available := w.SavedGroupPlayers(); available && !slices.Equal(groups, players) {
		return fmt.Errorf("sim: current Player identities differ from command containers")
	}
	w.currentPlayers = n
	w.syncHumanSlots()
	return nil
}

// RestoreCurrentPlayerRegistryAbsent preserves older continuation absence.
// Independent identities and values disappear; command containers remain.
func (w *World) RestoreCurrentPlayerRegistryAbsent() {
	w.currentPlayers = nil
	w.syncHumanSlots()
}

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
	n := &currentPlayerState{Players: players}
	n.Participants, n.ParticipantsPresent = slices.Clone(rows), present
	if err := currentPlayersFault(n); err != nil {
		return err
	}
	w.currentPlayers = n
	w.syncHumanSlots()
	return nil
}

func (w *World) SetPlayerParticipant(id, value uint32) error {
	if w.currentPlayers != nil && w.currentPlayers.ParticipantsPresent {
		for i, row := range w.currentPlayers.Participants {
			if row.PlayerID == id {
				n := cloneCurrentPlayers(w.currentPlayers)
				n.Participants[i].Value = value
				w.currentPlayers = n
				w.syncHumanSlots()
				return nil
			}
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
