package sim

import (
	"math"
)

// KindLeaveSession marks Player for removal from a network session's map.
const KindLeaveSession uint8 = 0x51

// multiplayerChurch is the building kind whose use takes the user's player
// out of a network session, in both games (R2-ENGINE-1913, SESS-248), and
// saves his character in a first-game map played alone (churchSaves).
const multiplayerChurch uint16 = 66

// playerLeft is the leave word of a player already taken out.
const playerLeft uint32 = math.MaxUint32

// LostLine adds this many full ticks to the leave mark (SESSION-388, R2-ENGINE-6142).
const LostLine uint32 = 300

// The low bits hold the first eligible full tick. A return cancels only a lost line.
const returnable uint32 = 1 << 31

// leftUnitHealth is the health word a leaving player's units take as they go
// (R2-SESSION-671).
const leftUnitHealth = -600

// LeaveWriter is called at the pass that takes player out, before his units
// go, with a copy of the world it may change.
type LeaveWriter func(player uint32, w *World)

// SetNetworkSession says whether other engines play this world too: only
// there does a player leave the map. The word and the leave marks are in no
// byte form and no digest; a session's map has no SAVE.
func (w *World) SetNetworkSession(on bool) { w.networkSession = on }

// SetLeaveWriter binds the writer of a leaving player's character.
func (w *World) SetLeaveWriter(write LeaveWriter) { w.leaveWriter = write }

// PlayerLeft reports that player was taken out of the session's map.
func (w *World) PlayerLeft(player uint32) bool {
	return player < uint32(len(w.leaves)) && w.leaves[player] == playerLeft
}

// PlayerLeaving reports that player is to be taken out and still has his units
// on the map.
func (w *World) PlayerLeaving(player uint32) bool {
	return player < uint32(len(w.leaves)) && w.leaves[player] != 0 && w.leaves[player] != playerLeft
}

// PlayerDisconnected reports a leave a return may cancel until the removal pass.
func (w *World) PlayerDisconnected(player uint32) bool {
	return w.PlayerLeaving(player) && w.leaves[player]&returnable != 0
}

func (w *World) presentPlayer(player uint32) bool {
	return w.HumanOwner(player) && !w.PlayerLeft(player) && !w.PlayerDisconnected(player)
}

func (w *World) markLeave(player, wait uint32) {
	if !w.networkSession || !w.HumanOwner(player) {
		return
	}
	if w.leaves[player] != 0 && !(wait == 0 && w.PlayerDisconnected(player)) {
		return
	}
	w.leaves[player] = w.fullTick + 1
	if wait != LostLine {
		return
	}
	w.leaves[player] = (w.leaves[player] + wait) | returnable
	w.freeDialogues(player)
	w.layReadyRunes()
	for i := range w.entities {
		e := &w.entities[i]
		if e.Owner == player && e.Alive() && e.OffMap && w.visitingBuilding(e.ID) {
			w.leaveBuilding(i)
		}
	}
}

// leavePass takes out each player whose mark a later whole tick has passed. It
// runs in the phase-12 block after the world pass (R2-ENGINE-3083, SESS-248);
// the runes' pass alone follows it, and finds the carrier who left gone.
func (w *World) leavePass() {
	for slot := range w.leaves {
		if at := w.leaves[slot]; at == 0 || at == playerLeft || w.fullTick < at&^returnable {
			continue
		}
		player := uint32(slot)
		if w.leaveWriter != nil {
			n := *w
			n.castObservation, n.damageObservation, n.scripted.losses = nil, nil, stepLosses{}
			w.leaveWriter(player, &n)
		}
		w.removePlayer(player)
	}
}

// RemoveDisconnectedPlayer retires a party without writing its character.
// The caller discards the candidate World on failure.
func (w *World) RemoveDisconnectedPlayer(player uint32, hero EntityID) ([]EntityID, bool) {
	i := indexOfEntity(w.entities, hero)
	if !w.PlayerDisconnected(player) || i < 0 || w.entities[i].Owner != player {
		return nil, false
	}
	if terminalRegistryActor(&w.entities[i]) {
		return w.removePlayer(player, i)
	}
	return w.removePlayer(player)
}

func (w *World) removePlayer(player uint32, detached ...int) ([]EntityID, bool) {
	gone, ok := w.removePlayerUnits(player, detached...)
	if w.hasRunes() {
		for team := range w.score.Runes {
			if w.CarriesRune(player, team) {
				w.sendRuneHome(team)
				w.noteRune(RuneAtStart, team, 0)
			}
		}
	}
	w.leaves[player] = playerLeft
	w.freeDialogues(player)
	w.layReadyRunes()
	return gone, ok
}

// Detached corpses stay on the dead list (R2-ENGINE-5905).
// A replacement also retires the detached hero waiting to return.
func (w *World) removePlayerUnits(player uint32, detached ...int) ([]EntityID, bool) {
	x := unitLeave{way: playerLeaves, player: player}
	x.apply(w, leaveStart)
	indices, _ := w.playerUnits(player)
	var gone []EntityID
	for _, i := range indices {
		x.i, x.id = i, w.entities[i].ID
		x.apply(w, leaveActor)
		gone = append(gone, x.id)
	}
	for _, i := range detached {
		gone = append(gone, w.entities[i].ID)
		x.humanoids = append(x.humanoids, w.entities[i].Humanoid)
	}
	return gone, w.remove(gone, &x)
}
