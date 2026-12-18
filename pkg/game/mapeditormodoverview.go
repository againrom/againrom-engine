package game

import (
	"bytes"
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
	if refusal := x.modContextRefusal(); refusal != "" {
		st.Issues = append(st.Issues, refusal)
	}
	if m.refusal != "" {
		st.Issues = append(st.Issues, x.word("editor.mod.overview.refused")+" "+x.modRefusal(m.refusal, m.refusalCause))
	}
	graphWarnings := map[string]bool{}
	if len(m.report.warnings) != 0 && s.campaignLocked() == nil {
		_, _, _ = m.description().WithMissions(nil).ListedWithOffers(x.missionAnswer(), func(_ mod.Mission, line string) {
			graphWarnings[line] = true
		})
	}
	for _, w := range s.checkWarnings() {
		if graphWarnings[w.Error()] {
			continue
		}
		st.Warnings = append(st.Warnings, s.modWarningLine(w))
	}
	return st
}

// checkWarnings are the check's warnings for the mission rows the project
// holds: the open run's while the rows are as their file has them, else the
// run of the fork the rows build, kept until the rows change again. A draft
// the check cannot build keeps the open run's.
func (s *mapInspectionEdits) checkWarnings() mod.Warnings {
	m := s.inspector.mod
	if s.workspace == nil || s.workspace.Project == nil || m.loaded == nil {
		return m.report.warnings
	}
	d := s.workspace.Project
	rows, err := writeHeld(mod.MissionsFile, d.Source, d.data())
	if err != nil || bytes.Equal(rows, d.Source) {
		return m.report.warnings
	}
	towns, _, _ := d.townsDraft()
	key := string(rows) + "\n" + string(towns)
	if m.warned.key == key {
		return m.warned.lines
	}
	lines := m.report.warnings
	if _, report, err := s.missionFork(s.workspace); err == nil {
		lines = report.warnings
	}
	m.warned = modWarned{key: key, lines: lines}
	return lines
}

// modPageTab is the tab word of each page a status warning opens.
var modPageTab = map[string]string{
	ui.ModMissionsPage:     "editor.mod.missions",
	ui.ModTerrainScope:     "editor.mod.terrain",
	ui.ModCharactersScope:  "editor.mod.characters",
	ui.ModAdjustmentsScope: "editor.mod.adjustments",
	ui.ModItemsScope:       "editor.mod.items",
	ui.ModSpellsScope:      "editor.mod.spells",
	ui.ModTownsScope:       "editor.mod.towns",
	ui.ModBodiesScope:      "editor.mod.bodies",
	ui.ModCompanionsScope:  "editor.mod.companions",
	ui.ModScreensScope:     "editor.mod.screens",
	ui.ModSettingsScope:    "editor.mod.settings",
	ui.ModSpeakersScope:    "editor.mod.speakers",
	ui.ModStructuresScope:  "editor.mod.structures",
	ui.ModGlobalsScope:     "editor.mod.globals",
	ui.ModDocumentsScope:   "editor.mod.documents",
	ui.ModDollsScope:       "editor.mod.dolls",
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
		{ui.ModStructuresScope, []string{mod.StructuresFile}},
		{ui.ModGlobalsScope, []string{mod.GlobalsFile}},
		{ui.ModDocumentsScope, []string{mod.DocumentsFile}},
		{ui.ModDollsScope, []string{mod.DollsFile}},
	} {
		for _, f := range p.files {
			if strings.Contains(warning, f) {
				return p.page, true
			}
		}
	}
	return ui.ModMissionsPage, false
}
