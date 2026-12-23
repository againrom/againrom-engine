package ui

// missionCarry is what the mission screen keeps through a change of map. It is
// never saved. The tip is read in both games (SESS-309, R2-ENGINE-5753), the
// rest in the first (SESS-308).
type missionCarry struct {
	// tip is the open mission tip; a LOAD keeps it too (SESS-309).
	tip     string
	tipOpen bool
	// next marks a mission that was won: into the next one the pack strip and
	// the spell book go over as well (SESS-308). The selection is the mission
	// entry's: the map's end leaves the hero alone selected (UNIT-685).
	next       bool
	pack, book bool
}

// carryOut reads the carry off the screen being left.
func (v *Viewer) carryOut(next bool) missionCarry {
	return missionCarry{tip: v.mtip.text, tipOpen: v.mtip.open, next: next, pack: v.hudShown(hudPanelPack), book: v.hudShown(hudPanelBook)}
}

// carryIn puts the carry on the screen being entered. A tip the new mission
// already shows stays.
func (v *Viewer) carryIn(c missionCarry) {
	if c.tipOpen && !v.mtip.open {
		v.ShowMissionTip(c.tip)
	}
	if !c.next {
		return
	}
	v.SetPackShown(c.pack)
	v.SetSpellBookShown(c.book)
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
