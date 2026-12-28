package ui

import "slices"

// missionCarry is what the mission screen keeps through a change of map. It is
// never saved. The tip is read in both games (SESS-309, R2-ENGINE-5753), the
// panels in both (SESS-308, R2-ENGINE-670), messages in the first (SESS-247).
type missionCarry struct {
	// tip is the open mission tip; a LOAD keeps it too (SESS-309).
	tip     string
	tipOpen bool
	// next marks a mission that was won: into the next one the pack strip and
	// the spell book go over as well (SESS-308).
	next       bool
	pack, book bool
	messages   messageList
}

// carryOut reads the carry off the screen being left.
func (v *Viewer) carryOut(next bool) missionCarry {
	c := missionCarry{tip: v.mtip.text, tipOpen: v.mtip.open, next: next, pack: v.hudShown(hudPanelPack), book: v.hudShown(hudPanelBook)}
	if next && !v.messages.network {
		c.messages = v.messages
		c.messages.lines = slices.Clone(v.messages.lines)
	}
	return c
}

// carryIn puts the carry on the screen being entered. A tip the new mission
// already shows stays.
func (v *Viewer) carryIn(c missionCarry) {
	if c.tipOpen && !v.mtip.open {
		v.ShowMissionTip(c.tip)
	}
	if m := &v.messages; !v.missionScreen.ClearMessagesOnEntry && !m.network && len(c.messages.lines) > 0 {
		m.lines = append(c.messages.lines, m.lines...)
		m.stamp, m.elapsed, m.clock = c.messages.stamp, c.messages.elapsed, c.messages.clock
		m.trim(v.messageRoom())
		m.serial++
	}
	if !c.next {
		return
	}
	v.SetMissionPanels(c.pack, c.book)
}

func (v *Viewer) SetMissionPanels(pack, book bool) {
	v.SetPackShown(pack)
	v.SetSpellBookShown(book)
}

// showHeroFigure turns the hero panel back to the figure: a new game, the page
// of a new hero and the list of network characters open with it (TOWN-351,
// MENU-168, MENU-169). The viewer of the map before may still hold the face.
func (f *flow) showHeroFigure() {
	f.dollHidden = false
	if f.viewer != nil {
		f.viewer.hudHidden[hudPanelDoll] = false
	}
}

// dropCarry ends the carry on screen s. The passage over the world map, which
// the town screen draws, leads from mission to mission and keeps it. The town
// keeps tips and messages. Its own view holds the panel switches (R2-ENGINE-670).
func (f *flow) dropCarry(s Screen) {
	switch s {
	case ScreenMap:
		return
	case ScreenTown:
		if _, passage := townWorldMapScreen(f.town); passage {
			return
		}
	case ScreenGameMenu, ScreenLoad, ScreenSave, ScreenMod, ScreenDocuments, ScreenCutscene:
	default:
		f.kept = missionCarry{}
		return
	}
	f.kept = missionCarry{tip: f.kept.tip, tipOpen: f.kept.tipOpen, messages: f.kept.messages}
}
