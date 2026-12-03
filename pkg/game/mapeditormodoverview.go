package game

import (
	"fmt"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// ModStatus is W's status for the mod the editor works in: open state,
// refusal and packed lines ("the game will not load the mod"), and check
// warnings that open their page. It is empty with no mod open.
func (s *mapInspectionEdits) ModStatus() ui.ModStatus {
	x := s.inspector
	m := x.mod
	if m == nil {
		return ui.ModStatus{}
	}
	st := ui.ModStatus{Open: true, ID: m.id, Packed: m.packed}
	if err := x.modReadOnly(); err != nil {
		st.Issues = append(st.Issues, err.Error())
	}
	if refusal := x.modContextRefusal(); refusal != "" {
		st.Issues = append(st.Issues, refusal)
	}
	if m.refusal != "" {
		st.Issues = append(st.Issues, x.word("editor.mod.overview.refused")+" "+m.refusal)
	}
	graphWarnings := map[string]bool{}
	if len(m.report.Warnings) != 0 && s.campaignLocked() == nil {
		_, _, _ = m.description().WithMissions(nil).ListedWithOffers(x.missionAnswer(), func(_ mod.Mission, line string) {
			graphWarnings[line] = true
		})
	}
	for _, w := range m.report.Warnings {
		if graphWarnings[w] {
			continue
		}
		page, onPage := warningPage(w)
		line := w
		if onPage {
			line = fmt.Sprintf(x.word("editor.mod.overview.warn"), x.word(modPageTab[page]))
		}
		st.Warnings = append(st.Warnings, ui.ModStatusLine{Text: line, Page: page})
	}
	return st
}

// modPageTab is the tab word of each page a status warning opens.
var modPageTab = map[string]string{
	ui.ModMissionsPage:    "editor.mod.missions",
	ui.ModTerrainScope:    "editor.mod.terrain",
	ui.ModCharactersScope: "editor.mod.characters",
	ui.ModItemsScope:      "editor.mod.items",
	ui.ModSpellsScope:     "editor.mod.spells",
	ui.ModTownsScope:      "editor.mod.towns",
	ui.ModBodiesScope:     "editor.mod.bodies",
	ui.ModCompanionsScope: "editor.mod.companions",
	ui.ModScreensScope:    "editor.mod.screens",
	ui.ModSettingsScope:   "editor.mod.settings",
	ui.ModSpeakersScope:   "editor.mod.speakers",
	ui.ModGlobalsScope:    "editor.mod.globals",
}

// warningPage is the page that edits the file a check warning names, and
// whether it names one; a warning that names none of the pages' files opens
// the Missions page and is shown as its own text.
func warningPage(warning string) (string, bool) {
	for _, p := range []struct {
		page  string
		files []string
	}{
		{ui.ModTerrainScope, []string{mod.TerrainFile}},
		{ui.ModCharactersScope, []string{mod.CharactersFile}},
		{ui.ModItemsScope, []string{mod.ItemsFile}},
		{ui.ModSpellsScope, []string{mod.SpellsFile}},
		{ui.ModTownsScope, []string{mod.TownsFile}},
		{ui.ModBodiesScope, append([]string{mod.BodiesFile}, mod.WeaponBodiesFiles...)},
		{ui.ModCompanionsScope, []string{mod.CompanionsFile}},
		{ui.ModScreensScope, []string{mod.ScreensFile}},
		{ui.ModSettingsScope, []string{mod.SettingsName}},
		{ui.ModSpeakersScope, []string{mod.SpeakersFile}},
		{ui.ModGlobalsScope, []string{mod.GlobalsFile}},
	} {
		for _, f := range p.files {
			if strings.Contains(warning, f) {
				return p.page, true
			}
		}
	}
	return ui.ModMissionsPage, false
}
