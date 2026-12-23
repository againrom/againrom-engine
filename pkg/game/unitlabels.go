package game

import (
	"slices"
	"strings"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// unitLabels are the labels over the map's units. On a map whose entry
// labels heroes, every human player's hero carries its shown name over its
// clan in blue; a character file's name field holds the name, a vertical bar
// and the clan (DIV-6200). Each living unit an open Inn quest of the local
// player names carries main rows Goal over quests, blue for a unit to escort
// and pink for one to kill (DIV-6538). A hero keeps its own label.
func (mw *mapWorld) unitLabels() []ui.UnitLabel {
	if mw.mission == nil || mw.world == nil {
		return nil
	}
	var out []ui.UnitLabel
	add := func(l ui.UnitLabel) {
		if !slices.ContainsFunc(out, func(o ui.UnitLabel) bool { return o.ID == l.ID }) {
			out = append(out, l)
		}
	}
	if mw.mission.heroLabels {
		for _, id := range mapload.MainHeroIDs(mw.mission.party, mw.mission.ids) {
			name, clan, _ := strings.Cut(mw.shownName(id), ui.ClanSeparator)
			add(ui.UnitLabel{ID: uint32(id), Name: name, Clan: clan, Ink: ui.UnitLabelBlue})
		}
	}
	words := mw.drawnNameWords()
	if words == nil {
		return out
	}
	selector := mw.view.TextSelector()
	goal := ui.UpperGameText(mainWord(words, mainSlotQuestGoal, false), selector)
	quests := ui.UpperGameText(mainWord(words, mainSlotQuestGoal+1, false), selector)
	for _, o := range (sim.BuildingVisit{}).InnOpenQuests(mw.world, mw.localSlot) {
		ink := ui.UnitLabelPink
		if card, _ := sim.InnCardOf(o.Kind); card.Escorted {
			ink = ui.UnitLabelBlue
		}
		for _, id := range (sim.BuildingVisit{}).InnTargets(mw.world, o) {
			add(ui.UnitLabel{ID: uint32(id), Name: goal, Clan: quests, Ink: ink})
		}
	}
	return out
}
