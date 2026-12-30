package game

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

type modStatusKey struct {
	mod        *editorMod
	workspace  *editorWorkspaceState
	project    *editorModDocument
	model      *mapedit.Editor
	image      *byte
	imageLen   int
	archives   *Archives
	containers *vfs.FS
	table      *mapload.Table
	language   string
}

type modStatusKeep struct {
	held   bool
	key    modStatusKey
	value  ui.ModStatus
	logs   []string // each warning of value as its check logs it
	builds int
}

func (s *mapInspectionEdits) modStatusKey() modStatusKey {
	x := s.inspector
	k := modStatusKey{mod: x.mod, workspace: s.workspace, model: s.model, imageLen: len(s.workspaceImage),
		archives: x.archives, table: x.table, language: x.pageLanguage()}
	if s.workspace != nil {
		k.project = s.workspace.Project
	}
	if len(s.workspaceImage) > 0 {
		k.image = &s.workspaceImage[0]
	}
	if x.archives != nil {
		k.containers = x.archives.Containers
	}
	return k
}

// statusShown is a copy of the kept status with the warnings about the map
// whose settings show marked: they name its file or the number of its mission.
func (s *mapInspectionEdits) statusShown() ui.ModStatus {
	st := s.statusKeep.value
	st.Issues = slices.Clone(st.Issues)
	st.Warnings = slices.Clone(st.Warnings)
	st.Missions = slices.Clone(st.Missions)
	d := s.project0()
	row, file := s.pageMap(d)
	var names []string
	if file != "" {
		names = append(names, regexp.QuoteMeta(file))
	}
	if row >= 0 {
		names = append(names, "mission "+strconv.Itoa(d.Missions[row].Number))
	}
	if len(st.Warnings) == 0 || len(names) == 0 {
		return st
	}
	about := regexp.MustCompile(`(?i)\b(?:` + strings.Join(names, "|") + `)\b`)
	for i := range st.Warnings {
		st.Warnings[i].Here = about.MatchString(s.statusKeep.logs[i])
	}
	return st
}

// ModStatus reports the open mod, load errors, mission routes and check
// findings. It is empty with no mod open.
func (s *mapInspectionEdits) ModStatus() ui.ModStatus {
	x := s.inspector
	m := x.mod
	if m == nil {
		s.statusKeep.held = false
		return ui.ModStatus{}
	}
	key := s.modStatusKey()
	if s.statusKeep.held && s.statusKeep.key == key {
		return s.statusShown()
	}
	st := ui.ModStatus{Open: true, ID: m.id, Packed: m.packed}
	if refusal := x.modContextRefusal(); refusal != "" {
		st.Issues = append(st.Issues, refusal)
	}
	if m.refusal != "" {
		st.Issues = append(st.Issues, x.word("editor.mod.overview.refused")+" "+x.modRefusal(m.refusal, m.refusalCause))
	}
	var logs []string
	for _, name := range m.kept {
		st.Warnings = append(st.Warnings, ui.ModStatusLine{Text: fmt.Sprintf(x.word("editor.mod.kept"), name)})
		logs = append(logs, name)
	}
	graphWarnings := map[string]bool{}
	if len(m.report.warnings) != 0 && s.campaignLocked() == nil {
		_, _, _ = m.description().WithMissions(nil).ListedWithOffers(x.missionAnswer(), func(_ mod.Mission, line string) {
			graphWarnings[line] = true
		})
	}
	checked := s.checkWarnings()
	for _, w := range checked.lines {
		if graphWarnings[w.Error()] {
			continue
		}
		st.Warnings, logs = append(st.Warnings, s.modWarningLine(w)), append(logs, w.Error())
	}
	if checked.err != nil {
		st.Issues = append(st.Issues, x.modRefusal(checked.err.Error(), checked.err))
	} else if checked.flow != nil {
		st.Missions = checked.flow.missionChecks(x.word)
		for _, line := range st.Missions {
			switch line.Level {
			case "warning":
				st.Warnings = append(st.Warnings, ui.ModStatusLine{Page: ui.ModMissionsPage, Text: line.Text})
				logs = append(logs, "mission "+strconv.Itoa(line.Number))
			case "error":
				st.Issues = append(st.Issues, line.Text)
			}
		}
	}
	s.statusKeep = modStatusKeep{held: true, key: key, value: st, logs: logs, builds: s.statusKeep.builds + 1}
	return s.statusShown()
}

// checkWarnings are the check's warnings for the mission rows the project
// holds: the open run's while the rows are as their file has them, else the
// run of the fork the rows build, kept until the rows change again. A draft
// the check cannot build keeps the open run's.
func (s *mapInspectionEdits) checkWarnings() modWarned {
	m := s.inspector.mod
	run := modWarned{lines: m.report.warnings, flow: m.flow}
	if s.workspace == nil || s.workspace.Project == nil || m.loaded == nil {
		return run
	}
	d := s.workspace.Project
	rows, err := writeHeld(mod.MissionsFile, d.Source, d.data())
	if err != nil {
		run.err = err
		return run
	}
	towns, changed, err := d.townsDraft()
	if err != nil || !changed && bytes.Equal(rows, d.Source) {
		run.err = err
		return run
	}
	key := string(rows) + "\n" + string(towns)
	if m.warned.key == key {
		return m.warned
	}
	run.key = key
	f, report, err := s.missionFork(s.workspace)
	run.err = err
	if err == nil && f != nil {
		run.lines, run.flow = report.warnings, forkFlow(f)
	}
	m.warned = run
	return run
}

// modPageTab is the tab word of each page a status warning opens.
var modPageTab = map[string]string{
	ui.ModMissionsPage:     "editor.modlist.maps",
	ui.ModTerrainScope:     "editor.mod.terrain",
	ui.ModCharactersScope:  "editor.mod.characters",
	ui.ModAdjustmentsScope: "editor.mod.adjustments",
	ui.ModItemsScope:       "editor.mod.items",
	ui.ModPositionsScope:   "editor.mod.positions",
	ui.ModSpellsScope:      "editor.mod.spells",
	ui.ModTownsScope:       "editor.mod.towns",
	ui.ModBodiesScope:      "editor.mod.bodies",
	ui.ModCompanionsScope:  "editor.mod.companions",
	ui.ModScreensScope:     "editor.mod.screens",
	ui.ModSettingsScope:    "editor.mod.settings",
	ui.ModSpeakersScope:    "editor.mod.speakers",
	ui.ModCreaturesScope:   "editor.mod.creatures",
	ui.ModStructuresScope:  "editor.mod.structures",
	ui.ModObjectsScope:     "editor.bar.objects",
	ui.ModGlobalsScope:     "editor.mod.globals",
	ui.ModDocumentsScope:   "editor.mod.documents",
	ui.ModDollsScope:       "editor.mod.dolls",
	ui.ModScriptsScope:     "editor.mod.scripts",
}

// warningPage is the page that edits the file a check warning names, and
// whether it names one; a warning that names none of the pages' files opens
// the Maps page and is shown as its own text.
func warningPage(warning string) (string, bool) {
	if mod.ScriptPath(warning) || strings.Contains(warning, mod.StateName) {
		return ui.ModScriptsScope, true
	}
	for _, p := range []struct {
		page  string
		files []string
	}{
		{ui.ModTerrainScope, []string{mod.TerrainFile}},
		{ui.ModCharactersScope, []string{mod.CharactersFile, mod.CompanionsFile}},
		{ui.ModItemsScope, []string{mod.ItemsFile, mod.FactorsFile}},
		{ui.ModSpellsScope, []string{mod.SpellsFile}},
		{ui.ModTownsScope, []string{mod.TownsFile}},
		{ui.ModBodiesScope, append([]string{mod.BodiesFile}, mod.WeaponBodiesFiles...)},
		{ui.ModScreensScope, []string{mod.ScreensFile}},
		{ui.ModSettingsScope, []string{mod.SettingsName}},
		{ui.ModSpeakersScope, []string{mod.SpeakersFile}},
		{ui.ModCreaturesScope, []string{mod.CreaturesFile}},
		{ui.ModStructuresScope, []string{mod.StructuresFile}},
		{ui.ModObjectsScope, []string{mod.ObjectsFile}},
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
