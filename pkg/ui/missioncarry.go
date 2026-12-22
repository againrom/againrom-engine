package ui

import "slices"

// missionCarry is what the mission screen keeps through a change of map, in a
// game whose TipOutlivesMission is set. It is never saved.
type missionCarry struct {
	// tip is the open mission tip; a LOAD keeps it too (SESS-309).
	tip string
	// next marks a mission that was won: into the next one the pack strip, the
	// spell book and the selected party members go over as well (SESS-308).
	next       bool
	pack, book bool
	party      []string
}

// carryOut reads the carry off the screen being left.
func (v *Viewer) carryOut(next bool) missionCarry {
	c := missionCarry{tip: v.mtip.text, next: next, pack: v.hudShown(hudPanelPack), book: v.hudShown(hudPanelBook)}
	for _, e := range presentSelected(v.sel, v.entities) {
		if e.PartyID != "" {
			c.party = append(c.party, e.PartyID)
		}
	}
	return c
}

// carryIn puts the carry on the screen being entered. A tip the new mission
// already shows stays, and a member who did not come along is not selected.
func (v *Viewer) carryIn(c missionCarry) {
	if !v.missionScreen.TipOutlivesMission {
		return
	}
	if c.tip != "" && v.mtip.text == "" {
		v.ShowMissionTip(c.tip)
	}
	if !c.next {
		return
	}
	v.SetPackShown(c.pack)
	v.SetSpellBookShown(c.book)
	v.sel = nil
	for _, e := range v.entities {
		if slices.Contains(c.party, e.PartyID) && selectableEntity(e) && localOwns(v.localOwner, e.Owner) {
			v.sel = append(v.sel, e.ID)
		}
	}
	slices.Sort(v.sel)
}

// dropCarry ends the carry on screen s. The passage over the world map, which
// the town screen draws, leads from mission to mission and keeps it; the town
// itself does not.
func (f *flow) dropCarry(s Screen) {
	if s == ScreenMap {
		return
	}
	if _, passage := townWorldMapScreen(f.town); passage && s == ScreenTown {
		return
	}
	f.kept = missionCarry{}
}
