package sim

import "fmt"

// RestoreCurrentPlayerIdentities renames exact IDs without changing dispatch.
func (w *World) RestoreCurrentPlayerIdentities(ids map[uint32]uint32) error {
	players, present := w.CurrentPlayers()
	if !present || len(ids) != len(players) {
		return fmt.Errorf("sim: current Player identity map is incomplete")
	}
	seen := map[uint32]bool{}
	for _, player := range players {
		id := ids[player.ID]
		if id == 0 || seen[id] {
			return fmt.Errorf("sim: current Player identity map is not one to one")
		}
		seen[id] = true
	}
	next := *w
	next.savedGroups = cloneSavedGroups(w.savedGroups)
	current := cloneCurrentPlayers(w.currentPlayers)
	if current != nil {
		for i := range current.Players {
			current.Players[i].ID = ids[current.Players[i].ID]
		}
		for i := range current.Participants {
			current.Participants[i].PlayerID = ids[current.Participants[i].PlayerID]
		}
	}
	next.setCurrentPlayers(current)
	if next.savedGroups.PlayersPresent {
		for i := range next.savedGroups.Players {
			p := &next.savedGroups.Players[i]
			p.ID = ids[p.ID]
		}
		for i := range next.savedGroups.Groups {
			g := &next.savedGroups.Groups[i]
			if g.ContainerID != 0 {
				g.ContainerID = ids[g.ContainerID]
			}
			if g.OwnerID != 0 {
				g.OwnerID = ids[g.OwnerID]
			}
		}
		for i := range next.savedGroups.Formations {
			p := &next.savedGroups.Formations[i]
			p.PlayerID = ids[p.PlayerID]
		}
	}
	// Another Player's Diary follows its Player's identity.
	if len(w.savedDiaries) != 0 {
		next.savedDiaries = cloneSavedDiaries(w.savedDiaries)
	}
	for i := range next.savedDiaries {
		o := &next.savedDiaries[i].Owner
		if o.PlayerID != 0 {
			if o.PlayerID = ids[o.PlayerID]; o.PlayerID == 0 {
				return fmt.Errorf("sim: current Player identity map lacks a Diary owner")
			}
		}
	}
	if err := savedDiaryOwnerFault(next.savedDiaries); err != nil {
		return err
	}
	if err := next.currentPlayersFault(); err != nil {
		return err
	}
	if err := savedGroupsFault(next.savedGroups, next.entities, next.originalDead); err != nil {
		return err
	}
	*w = next
	return nil
}
