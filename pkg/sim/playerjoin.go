package sim

import (
	"fmt"
	"slices"

	"againrom/pkg/scriptprofile"
)

// SessionWords are the words of a network session's World that its byte form
// leaves out and a tick reads. A player who enters a running map is sent them
// beside the form.
type SessionWords struct {
	// Leaves are the leave marks and Seats the human set, both by slot.
	Leaves [scriptprofile.MaxPlayers]uint32
	Seats  [scriptprofile.MaxPlayers]uint8
	// Levels are the units' level bytes, by unit.
	Levels []uint8
	// SmoothRegen is the host's setting (DIV-4943).
	SmoothRegen bool
	// Dialogues are the raised dialogues, with who answers each.
	Dialogues []RaisedDialogue
	// Entered are the players the next step tells the mission's start.
	Entered []uint32 `json:",omitempty"`
}

// SessionWords are w's.
func (w *World) SessionWords() SessionWords {
	return SessionWords{Leaves: w.leaves, Seats: w.humanSlots, Levels: slices.Clone(w.innMap.Levels), SmoothRegen: w.smoothRegen, Dialogues: w.RaisedDialogues(),
		Entered: slices.Clone(w.scripted.entered)}
}

// RestoreSession makes w the World form and words were taken from. The host's
// World goes through the same call, so both engines go on from one state. What
// w's engine and map gave it stays; the caller sets the party's words anew.
func (w *World) RestoreSession(form []byte, words SessionWords) error {
	for _, seat := range words.Seats {
		if seat > humanSlotSeated {
			return fmt.Errorf("sim: no human seat %d", seat)
		}
	}
	n := *w
	if err := n.UnmarshalBinary(form); err != nil {
		return err
	}
	if !n.validLive(n.liveSettings, true) {
		return fmt.Errorf("sim: invalid running settings")
	}
	n.leaves, n.humanSlots, n.smoothRegen = words.Leaves, words.Seats, words.SmoothRegen
	n.networkSession, n.leaveWriter = w.networkSession, w.leaveWriter
	n.dialogues = slices.Clone(words.Dialogues)
	n.scripted.entered = slices.Clone(words.Entered)
	n.innMap = w.innMap // the map's own, but for the levels
	n.innMap.Levels = slices.Clone(words.Levels)
	n.ResetLoadedAreaCosts()
	*w = n
	return nil
}

// ClearSeat empties slot for a player who enters it: the leave mark, the Diary
// and the Inn quests of the one who left are gone, and his word that he is ready (R2-ENGINE-5992).
// Where the World lists its Players, a slot that has none gets one after them.
func (w *World) ClearSeat(slot uint32) {
	if slot == 0 || slot >= scriptprofile.MaxPlayers {
		return
	}
	if w.PlayerDisconnected(slot) {
		w.leaves[slot] = 0
		return
	}
	if w.PlayerLeft(slot) {
		w.SetAutoCast(slot, 0)
		w.setCommandFormation(slot, formationDefault)
	}
	if c := cloneCurrentPlayers(w.currentPlayers); c != nil && !slices.ContainsFunc(c.Players, func(p SavedGroupPlayer) bool { return p.Slot == slot }) {
		p := SavedGroupPlayer{ID: 1, Slot: slot}
		if n := len(c.Players); n != 0 {
			p.ID = c.Players[n-1].ID + 1
		}
		if c.Players = append(c.Players, p); c.ParticipantsPresent {
			c.Participants = append(c.Participants, PlayerParticipant{PlayerID: p.ID})
		}
		if w.currentPlayers = c; w.savedGroups.PlayersPresent {
			w.savedGroups = cloneSavedGroups(w.savedGroups)
			w.savedGroups.Players = slices.Clone(c.Players)
		}
	}
	w.leaves[slot], w.score.Ready[slot] = 0, false
	w.savedDiaries = slices.DeleteFunc(cloneSavedDiaries(w.savedDiaries), func(d SavedDiary) bool { return d.Owner == SavedDiaryOwner{PlayerID: slot} })
	x := unitLeave{way: seatReplaced, player: slot}
	x.apply(w, leaveStart)
}

// EnterMember searches from (x, y) or the team start (R2-ENGINE-529, R2-ENGINE-6143).
// A replacement uses the standing hero's logical cell even in team play.
func (w *World) EnterMember(member Entity, stock Stock, x, y int32, draws *Draws, keepCell bool) (EntityID, error) {
	member.ID, stock.ID = 0, 0
	held, worn, err := normaliseHoldings([]Entity{member}, []Stock{stock})
	if err != nil {
		return 0, err
	}
	if start, ok := w.TeamStart(member.Owner); ok && !keepCell {
		x, y = start.X, start.Y
	}
	search := func(n *World, i int) (int32, int32, bool) {
		if keepCell && n.placeFree(i, x, y) {
			return x, y, true
		}
		return partySeat{draws.Upto, n.seatClamp, n.seatLow}.cell(x, y, partyRadius(n.entities, i), true,
			func(cx, cy int32) bool { return n.placeFree(i, cx, cy) })
	}
	id, err := w.createActor(member, held[0], worn[0], x, y, search, false)
	if err != nil {
		return 0, err
	}
	if !w.SetPositions(id, PlainPositions(stock.Positions)) {
		return 0, fmt.Errorf("invalid member wear positions")
	}
	if len(stock.Positions) > 0 {
		w.recomputeLoad(indexOfEntity(w.entities, id))
	}
	ids := []EntityID{id}
	w.InsertActorRuntimeIDs(ids)
	w.ConstructActorDiaries(ids)
	w.scripted.entered = append(slices.Clone(w.scripted.entered), member.Owner)
	return id, nil
}
