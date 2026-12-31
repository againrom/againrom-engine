package game

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// mapRule is one row of the map report's rule table. Error says whether a
// finding of the rule refuses a save; a rule moves between kinds, or leaves the
// table, by editing its row. Authority names the claims and the code that
// state the rule.
type mapRule struct {
	ID    string
	Error bool
	// Plays says the game still plays such a map: a LOAD of a mod warns, and
	// only the editor, where the map is tried or packed, refuses it.
	Plays     bool
	Authority string
	Meaning   string
	run       func(*mapCheck) []mapHit
}

// ruleOutcome is what a format's game does with the defect a rule finds, where
// that differs from the first game's: Warn lowers an error to a warning; note
// replaces the tail of the finding's text; off is the word of why the defect
// does not arise in the game, which keeps the rule off.
type ruleOutcome struct {
	Warn bool
	note string
	off  string
}

// outcome is the row's outcome of rule id; the zero value is the first game's.
func (c *mapCheck) outcome(id string) ruleOutcome { return rowFor(c.model).outcomes[id] }

// tail is the row's note of rule id, or the word first.
func (c *mapCheck) tail(id, first string) string {
	if o := c.outcome(id); o.note != "" {
		return c.x.word(o.note)
	}
	if first == "" {
		return ""
	}
	return c.x.word(first)
}

func (c *mapCheck) say(id string, args ...any) string {
	return fmt.Sprintf(c.x.word(id), args...)
}

// mapHit is where a rule found its record: Kind and Index address an
// InspectionRecord, an empty Kind the whole map.
type mapHit struct {
	Kind    ui.RecordKind
	Index   int
	Cell    image.Point
	HasCell bool
	Text    string
	// Records are all the records a finding about several speaks of.
	Records []ui.RecordRef
}

// mapRules is the one rule table. The report reads nothing else.
var mapRules = []mapRule{
	{ID: "terrain-planes", Error: true,
		Authority: "TERR-PASS-049, TERR-PASS-050; mapload.OriginalTerrainPlanes",
		Meaning:   "the installed terrain refuses the map: a side outside 8..256 or a terrain pair never initialised",
		run:       (*mapCheck).terrainPlanes},
	{ID: ruleTextsFolder, Error: true,
		Authority: "MISSION-TEXT-005; mod.Mission.ReadTexts",
		Meaning:   "the map's texts folder cannot be read, for instance a file whose name is not a-z, 0-9 and '_' with .txt; the other rules did not run",
		run:       (*mapCheck).stopped},
	{ID: ruleMapDecode, Error: true,
		Authority: "mapedit.New, mapedit.Editor.Map",
		Meaning:   "the editor cannot decode the map; the other rules did not run",
		run:       (*mapCheck).stopped},
	{ID: "mission-build", Error: true,
		Authority: "StartMissionFrom, the mission build",
		Meaning:   "the mission build refuses the map",
		run:       (*mapCheck).missionBuild},
	{ID: "record-outside", Error: true,
		Authority: "ALM-UNIT-040, ALM-OBJ-019, ALM-SACK-065",
		Meaning:   "a unit, structure or ground sack lies outside the map",
		run:       (*mapCheck).recordOutside},
	{ID: "script-reference", Error: true,
		Authority: "ALM-TRIG-046, ALM-TRIG-047; the script compile's unresolved references",
		Meaning:   "the script fails to compile or names a unit, structure, group or player the map does not hold",
		run:       (*mapCheck).scriptReference},
	{ID: "owner-slot", Error: false,
		Authority: "ALM-OWN-039",
		Meaning:   "a structure names an owner slot the roster does not hold",
		run:       (*mapCheck).ownerSlot},
	{ID: "item-code", Error: true,
		Authority: "ALM-SACK-065, ITEM-NAMEPOP-038",
		Meaning:   "a sack or stock item has a code the installed item names do not hold",
		run:       (*mapCheck).itemCode},
	{ID: "structure-kind", Error: true,
		Authority: "ALM-CLS-036, ALM-CLS-053",
		Meaning:   "a structure has a kind the installed structures.reg does not hold",
		run:       (*mapCheck).structureKind},
	{ID: "global-undeclared", Error: true,
		Authority: "DIV-5108; data/globals.toml of the mission's mod",
		Meaning:   "a script node names a global its mod does not declare: it reads 0 and writes nothing",
		run:       (*mapCheck).globalUndeclared},
	{ID: "player-count", Error: true, Plays: true,
		Authority: "mapedit.PlayerLimit; the engine holds no more player slots",
		Meaning:   "the map lists more players than the game has: players past the last one do not work in full",
		run:       (*mapCheck).playerCount},
	{ID: "document-copy", Error: false,
		Authority: "data/documents.toml of the mission mod",
		Meaning:   "a script names a missing register or entry, or adds or reads an entry of a copy",
		run:       (*mapCheck).documentCopy},
	{ID: "doll-value", Error: false,
		Authority: "DIV-6673; pkg/mod/dolls.go DollValue, DollOfValue; data/dolls.toml of the open mod",
		Meaning:   "a change-doll action names a doll the open mod does not have: such a doll draws no figure",
		run:       (*mapCheck).dollValue},
	{ID: "wear-item", Error: false,
		Authority: "DIV-7965, EquipTarget and wearAdmits",
		Meaning:   "the action names an item neither class can wear",
		run:       (*mapCheck).wearItem},
	{ID: "unit-face", Error: false,
		Authority: "ALM-FLAGPATH-109, DLG-FACEBYTE-043; data/dolls.toml of the open mod",
		Meaning:   "a placed person has a face with no doll, neither the game's nor the mod's: he draws no figure",
		run:       (*mapCheck).unitFace},
	{ID: ruleExtendedName, Error: false,
		Authority: "ALM-REQ-055; the .almx name gate",
		Meaning:   "the map carries the extended script record under a name other than .almx: it plays here with the record, and the original game does not run its triggers",
		run:       (*mapCheck).extendedName},
	{ID: "unit-terrain", Error: false,
		Authority: "MOVE-394, UNIT-LOAD-159, R2-ENGINE-1325; mapload.PlacementFates",
		Meaning:   "a unit stands on a cell its movement class cannot enter: the mission does not place it",
		run:       (*mapCheck).unitTerrain},
	{ID: "left-out", Error: false,
		Authority: "UNIT-LOAD-159, AI-1542, R2-ENGINE-1325, R2-ENGINE-2094, ITEM-LOAD-180, ALM-LINK-322, TRIG-263, R2-ENGINE-4292; mapload.PlacementFates, mapload.LeftOutLoot",
		Meaning:   "the game leaves out what the map holds: a unit of an unknown class, on a cell an earlier unit took or above the first row of a multiplayer map, an item of class 0 or 15 or linked to a spell on a cell, the once mark of a trigger with no complete condition, a trigger slot with one empty side or a missing node id, or duplicate script node ids",
		run:       (*mapCheck).leftOut},
	{ID: "unit-owner", Error: false,
		Authority: "AI-476, ALM-OWN-039; mapload.WithdrawBorderPlacements",
		Meaning:   "a unit names an owner slot the roster does not hold: the mission does not place it",
		run:       (*mapCheck).unitOwner},
	{ID: "registry-enemy", Error: false,
		Authority: "DIV-6143; mapload.RegistryNPC, mapload.WithdrawPartyPlacements",
		Meaning:   "a companion stands under a computer owner and no trigger hands him over: he fights as that owner's unit, and a party that holds him keeps him and this placement stays out",
		run:       (*mapCheck).registryEnemy},
	{ID: ui.RulePlayerSight, Error: false,
		Authority: "TERR-FOG-276, ANIM-289; mapload.StructureScanRange, sim.World.StructureSight",
		Meaning:   "buildings of the player have a scan range: he sees the map around them from the start, which the author may intend",
		run:       (*mapCheck).playerSight},
	{ID: "structure-overlap", Error: false,
		Authority: "mapload.StructureCensus; terrain.StructurePlacements",
		Meaning:   "a structure's footprint takes cells an earlier structure took",
		run:       (*mapCheck).structureOverlap},
	{ID: "structure-border", Error: false,
		Authority: "TERR-PLACE-208, ALM-TERR-016; mapload.Playable",
		Meaning:   "a structure's footprint meets the border ring, the closed cells round the map where the editor places no unit or structure",
		run:       (*mapCheck).structureBorder},
	{ID: "sack-unreadable", Error: false,
		Authority: "alm.Map.LinkedLoot",
		Meaning:   "the map has a damaged sack section",
		run:       (*mapCheck).sackUnreadable},
	{ID: "sack-duplicate", Error: false,
		Authority: "ALM-SACK-065",
		Meaning:   "two ground sacks share a cell and the world merges them into one",
		run:       (*mapCheck).sackDuplicate},
	{ID: ui.RuleDropCell, Error: false,
		Authority: "MISSION-DROP-002, TRIG-DROP-013",
		Meaning:   "the map has no start point and the party lands at a random cell, or a drop cell lies outside the map or on a cell the party cannot stand on",
		run:       (*mapCheck).dropCell},
	{ID: "script-cell", Error: false,
		Authority: "ALM-TRIG-046; mapedit.OffGridNodes",
		Meaning:   "a condition or action names a cell outside the map, as a cut of the map can leave it; a drop cell is drop-cell's",
		run:       (*mapCheck).scriptCell},
	{ID: ui.RuleVictory, Error: false,
		Authority: "TRIG-END-009, MISSION-WIN-003, R2-ENGINE-2133",
		Meaning:   "no trigger runs instant 4, the one action that wins a map: nothing wins this map and it is endless",
		run:       (*mapCheck).victory},
	{ID: "stock-link", Error: false,
		Authority: "ALM-ORD-068",
		Meaning:   "a unit's stock link names no owned record, or a stock has no unique placed owner",
		run:       (*mapCheck).stockLink},
	{ID: "mod-message-text", Error: false,
		Authority: "MISSION-TEXT-005, TRIG-MSGLIMIT-050; the mod's texts folder",
		Meaning:   "the script sends a message number that the mod's texts folder gives no event page for, and the install holds none either; or a text file of the folder holds a character this base cannot show, or a line of a names page names nothing",
		run:       (*mapCheck).modMessageText},
	{ID: ruleDialogueFile, Error: false,
		Authority: "DIV-4998; mapload.ScriptReport.Dialogues, readInteractive",
		Meaning:   "a dialogue file is missing or a reply names an action or condition missing from the map script",
		run:       (*mapCheck).dialogueFile},
	{ID: "outside-campaign", Error: false,
		Authority: "R2-ENGINE-5588; the map's text file",
		Meaning:   "a map played outside the campaign sets the state of a sub-objective: the game gives it no briefing and no sub-objective text",
		run:       (*mapCheck).outsideCampaign},
	{ID: ui.RuleVariableCell, Error: false,
		Authority: "TRIG-STORE-002, TRIG-ACTIONWRITE-135, SAV-650, SAV-658, R2-SESSION-265, R2-ENGINE-1451",
		Meaning:   "an action or a once reply writes a variable whose register a check or the game writes too: the variable does not keep its value",
		run:       (*mapCheck).variableCell},
	{ID: "build-action-slot", Error: false,
		Authority: "TRIG-BINDORDER-101, R2-ENGINE-5702",
		Meaning:   "a trigger names an action the game never builds, such as the drop location",
		run:       (*mapCheck).buildActionSlot},
	{ID: "message-overlap", Error: false,
		Authority: "DLG-LIFE-005, TRIG-MSGLIMIT-050",
		Meaning:   "a trigger sends multiple messages while only the first can open",
		run:       (*mapCheck).messageOverlap},
}

// buildActionSlot names each trigger with a slot for a build-time action. A
// trigger of an original program with no first condition is dropped whole.
func (c *mapCheck) buildActionSlot() []mapHit {
	if c.scriptErr != nil {
		return nil
	}
	word := "editor.report.buildslot"
	if c.script.Extended {
		word = "editor.report.buildslot.extended"
	}
	var out []mapHit
	report, _ := c.compiledScript()
	for _, i := range report.BuildActionTriggers {
		out = append(out, mapHit{Kind: ui.KindTrigger, Index: i, Text: c.x.word(word)})
	}
	return out
}

// variableCell names each variable that loses its value to its cell.
func (c *mapCheck) variableCell() []mapHit {
	var out []mapHit
	for _, n := range c.vars.misplaced(c.workspace) {
		cell := c.vars.cells[n]
		text := c.say("editor.check.variable.own", n, cell)
		switch {
		case cell >= variableRoom(c.vars.limits):
			text = c.say("editor.check.variable.past", n, cell)
		case ownerOfCell(c.vars.was, cell) == cellResult:
			text = c.say("editor.check.variable.result", n, cell, cell+1)
		}
		out = append(out, mapHit{Text: text})
	}
	return out
}

// The rules a check raises when it stops before the table runs.
const (
	ruleTextsFolder = "texts-folder"
	ruleMapDecode   = "map-decode"
)

const (
	ruleExtendedName = "extended-name"
	ruleDialogueFile = "dialogue-file"
	ruleSkipped      = "rules-skipped"
)

// mapStop is the error of a check that stopped before the rules ran: Rule is
// the table row that names the cause.
type mapStop struct {
	Rule string
	Err  error
}

func (s *mapStop) Error() string { return s.Err.Error() }
func (s *mapStop) Unwrap() error { return s.Err }

// stopped is the run of the rules a check raises before the table runs.
func (c *mapCheck) stopped() []mapHit { return nil }

func (c *mapCheck) messageOverlap() []mapHit {
	var out []mapHit
	if c.scriptErr != nil {
		return nil
	}
	for i, trigger := range c.script.Triggers {
		if mapload.DropsTrigger(trigger, c.script.Extended) {
			continue
		}
		count := 0
		for _, id := range trigger.Acts {
			index := scriptNodeIndex(c.script.Actions, id)
			if id != 0 && index >= 0 && c.script.Actions[index].Opcode == 2 {
				count++
			}
		}
		if count > 1 {
			out = append(out, mapHit{Kind: ui.KindTrigger, Index: i, Text: c.x.word("editor.message.overlap")})
		}
	}
	return out
}

// mapCheck is one pass of the rule table over one map: the decoded map, the
// installed tables and the derived values several rules read, each made once.
type mapCheck struct {
	x      *MapInspector
	model  *mapedit.Editor
	m      *alm.Map
	source string
	name   string
	pages  *mod.MissionPages

	script    alm.Script
	scriptErr error
	loot      alm.Loot
	lootErr   error

	compiled   *mapload.ScriptReport
	compileErr error
	fates      []mapload.PlacementFate
	terrainRan bool
	terrainErr error

	// globals is what the global rule reads of a mod's mission; nil skips it.
	globals *modMapGlobals
	// dolls are the open mod's dolls the doll rule checks a value against.
	dolls   []mod.Doll
	project *editorWorkspaceState
	// vars are the map's variables with the workspace beside it, nil for none.
	vars         *variableNumbers
	workspace    *editorWorkspaceState
	dialogues    map[string][]byte
	hasDialogues bool
}

// sourceMission is the campaign mission an installed scenario map belongs to,
// and 0 for any other source.
func sourceMission(source string) int {
	src := ui.ParseMapSource(source)
	if src.Kind != ui.SourceScenario || !src.HasNumber || src.Number < 0 {
		return 0
	}
	return src.Number
}

// CheckMap runs the rule table over the map the model now holds and answers the
// findings, errors first, each group in table order and then record order.
func (x *MapInspector) CheckMap(model *mapedit.Editor, source string) ([]ui.InspectionFinding, error) {
	return x.checkMapPages(model, source, x.editorPages(source))
}

// CheckModMap is the rule table over the map bytes of a mission a mod declares,
// with the texts that mission ships. It is the one entry the mod load and the
// editor's report share. A map the editor's model cannot open is one
// mission-build error.
func (x *MapInspector) CheckModMap(m mod.Mission, source string) []ui.InspectionFinding {
	return x.checkModMap(m, source, nil)
}

func (x *MapInspector) checkModMap(m mod.Mission, source string, w *editorWorkspaceState) []ui.InspectionFinding {
	model, err := x.openModel(m.MapBytes)
	if err != nil {
		return []ui.InspectionFinding{{Error: true, Rule: ruleMapDecode, Text: err.Error()}}
	}
	var dolls []mod.Doll
	if x.mod != nil {
		dolls = x.modDollList(w)
	}
	return x.reportChecked(model, source, m.Map, m.HeldPages(), x.modMapGlobals(m, w), dolls, w, m.DialogueFiles, true)
}

// report answers the findings for the map the model holds, a failed check being
// one error of the rule that names where it stopped. The pages' mission row
// names the mod whose globals the global rule reads, as CheckModMap reads them.
func (x *MapInspector) report(model *mapedit.Editor, source string, pages *mod.MissionPages, w *editorWorkspaceState) []ui.InspectionFinding {
	var globals *modMapGlobals
	if pages != nil {
		globals = x.modMapGlobals(pages.Entry, w)
	}
	var dolls []mod.Doll
	if x.mod != nil {
		dolls = x.modDollList(w)
	}
	return x.reportNamed(model, source, "", pages, globals, dolls, w)
}

// reportNamed uses the mission's map name or the name of the file being
// edited; w is the workspace open beside that map, nil for none.
func (x *MapInspector) reportNamed(model *mapedit.Editor, source, name string, pages *mod.MissionPages, globals *modMapGlobals, dolls []mod.Doll, w *editorWorkspaceState) []ui.InspectionFinding {
	return x.reportChecked(model, source, name, pages, globals, dolls, w, nil, false)
}

func (x *MapInspector) reportChecked(model *mapedit.Editor, source, name string, pages *mod.MissionPages, globals *modMapGlobals, dolls []mod.Doll, w *editorWorkspaceState, dialogues map[string][]byte, hasDialogues bool) []ui.InspectionFinding {
	rows, err := x.checkMapWith(model, source, name, pages, globals, dolls, w, dialogues, hasDialogues)
	if err != nil {
		rule := "mission-build"
		if stop := (*mapStop)(nil); errors.As(err, &stop) {
			rule = stop.Rule
		}
		rows = []ui.InspectionFinding{{Error: true, Rule: rule, Text: err.Error()}}
	}
	if rows == nil {
		rows = []ui.InspectionFinding{}
	}
	return rows
}

func (x *MapInspector) checkMapPages(model *mapedit.Editor, source string, pages *mod.MissionPages) ([]ui.InspectionFinding, error) {
	var dolls []mod.Doll
	if x.mod != nil {
		dolls = x.modDollList(nil)
	}
	return x.checkMapWith(model, source, "", pages, nil, dolls, nil, nil, false)
}

func (x *MapInspector) checkMapWith(model *mapedit.Editor, source, name string, pages *mod.MissionPages, globals *modMapGlobals, dolls []mod.Doll, w *editorWorkspaceState, dialogues map[string][]byte, hasDialogues bool) ([]ui.InspectionFinding, error) {
	if pages != nil && pages.Err != nil {
		return nil, &mapStop{Rule: ruleTextsFolder, Err: pages.Err}
	}
	m, err := model.ViewCopy()
	if err != nil {
		return nil, &mapStop{Rule: ruleMapDecode, Err: err}
	}
	// A packaged mission shares the project but has its own map and dialogues.
	project := w
	if hasDialogues {
		w = nil
	}
	c := &mapCheck{x: x, model: model, m: m, source: source, name: name, pages: pages, globals: globals, dolls: dolls, project: project, vars: numbersOf(model, w), workspace: w, dialogues: dialogues, hasDialogues: hasDialogues}
	c.script, c.scriptErr = m.Script()
	c.loot, c.lootErr = m.LinkedLoot()
	var errs, warnings []ui.InspectionFinding
	row := rowFor(model)
	var skipped []string
	for _, rule := range x.ruleTable() {
		if row.reportRules != nil && !row.reportRules[rule.ID] {
			if off := c.outcome(rule.ID).off; off != "" {
				warnings = append(warnings, ui.InspectionFinding{Rule: ruleSkipped, Text: fmt.Sprintf(x.word("editor.report.off"), rule.ID, x.word(off))})
				continue
			}
			skipped = append(skipped, rule.ID)
			continue
		}
		isError := rule.Error && !c.outcome(rule.ID).Warn
		for _, h := range rule.run(c) {
			f := ui.InspectionFinding{Error: isError, Rule: rule.ID, Kind: h.Kind, Index: h.Index, Cell: h.Cell, HasCell: h.HasCell, Text: h.Text, Records: h.Records}
			if isError {
				errs = append(errs, f)
			} else {
				warnings = append(warnings, f)
			}
		}
	}
	if len(skipped) > 0 {
		warnings = append(warnings, ui.InspectionFinding{Rule: ruleSkipped, Text: fmt.Sprintf(x.word("editor.report.skipped"), strings.Join(skipped, ", "))})
	}
	return append(errs, warnings...), nil
}

// ruleTable is the rule table the inspector reports with: mapRules unless the
// inspector was given another.
func (x *MapInspector) ruleTable() []mapRule {
	if x.rules != nil {
		return x.rules
	}
	return mapRules
}

// extendedName: DIV-4603.
func (c *mapCheck) extendedName() []mapHit {
	if !c.m.HasScriptRecord() && !c.m.HasTextsRecord() {
		return nil
	}
	name := c.name
	if name == "" {
		name, _ = mapHostPath(ui.ParseMapSource(c.source), c.x.archives)
	}
	if name == "" || namefold.HostEqual(filepath.Ext(name), extendedMapExt) {
		return nil
	}
	return []mapHit{{Text: c.x.word("editor.message.almxname")}}
}

func (c *mapCheck) width() int  { return c.m.Width }
func (c *mapCheck) height() int { return c.m.Height }

func (c *mapCheck) inside(cell image.Point) bool {
	return c.holds(image.Rectangle{Min: cell, Max: cell.Add(image.Pt(1, 1))})
}

func (c *mapCheck) holds(r image.Rectangle) bool {
	return r.In(image.Rect(0, 0, c.width(), c.height()))
}

func unitCell(u alm.Unit) image.Point { return image.Pt(int(u.X>>8), int(u.Y>>8)) }

// lootCell is the cell the game lays the sack r of m on.
func lootCell(m *alm.Map, r alm.LootRecord) image.Point {
	x, y := m.SackCell(r)
	return image.Pt(int(x), int(y))
}

// lootKind is the inspection kind of type-8 record r.
func lootKind(r alm.LootRecord) ui.RecordKind {
	if r.Ground() {
		return ui.KindSack
	}
	return ui.KindStock
}

// terrainCosts reads the installed terrain cost table; ok is false when the
// install carries none.
func (x *MapInspector) terrainCosts() (costs [11]byte, ok bool, err error) {
	if x == nil || x.archives == nil || x.archives.Containers == nil {
		return costs, false, nil
	}
	registry, ok, err := mapRegistry(x.archives.Containers, terrainCostsAddress)
	return registry.Costs, ok, err
}

func (c *mapCheck) terrainPlanes() []mapHit {
	c.terrainRan = true
	costs, ok, err := c.x.terrainCosts()
	if err == nil && ok {
		_, err = mapload.OriginalTerrainPlanesWith(c.m, costs, c.x.table.ModTerrain())
	}
	c.terrainErr = err
	if err != nil {
		return []mapHit{{Text: err.Error()}}
	}
	return nil
}

func (c *mapCheck) missionBuild() []mapHit {
	if c.x == nil || c.x.table == nil {
		return nil
	}
	if !c.terrainRan {
		c.terrainPlanes()
	}
	if c.terrainErr != nil {
		return nil // reported by terrain-planes
	}
	// A copy: the build is free to change the map it is given.
	m, err := c.model.ViewCopy()
	if err != nil {
		return []mapHit{{Text: err.Error()}}
	}
	if _, err := startInspection(m, c.x.table, inspectionRow{route: inspectCheck, mission: sourceMission(c.source), source: c.source}); err != nil {
		return []mapHit{{Text: err.Error()}}
	}
	return nil
}

// structureFootprint is the rectangle a structure's footprint covers, at least
// one cell on each side.
func structureFootprint(st sim.Structure) image.Rectangle {
	return image.Rect(int(st.Col), int(st.Row), int(st.Col)+max(1, int(st.Width)), int(st.Row)+max(1, int(st.Height)))
}

func (c *mapCheck) recordOutside() []mapHit {
	var out []mapHit
	for i, u := range c.m.Units {
		if cell := unitCell(u); !c.inside(cell) {
			out = append(out, mapHit{Kind: ui.KindUnit, Index: i, Cell: cell, HasCell: true,
				Text: c.say("editor.check.outside.unit", cell.X, cell.Y, c.width(), c.height())})
		}
	}
	for i, st := range mapload.Structures(c.m, c.x.table) {
		anchor := image.Pt(c.m.Objects[i].Cell())
		r := structureFootprint(st)
		switch {
		case !c.inside(anchor):
			out = append(out, mapHit{Kind: ui.KindStructure, Index: i, Cell: anchor, HasCell: true,
				Text: c.say("editor.check.outside.structure", anchor.X, anchor.Y, c.width(), c.height())})
		case !c.holds(r):
			out = append(out, mapHit{Kind: ui.KindStructure, Index: i, Cell: anchor, HasCell: true,
				Text: c.say("editor.check.outside.footprint", r.Min.X, r.Min.Y, r.Dx(), r.Dy(), c.width(), c.height())})
		}
	}
	for i, r := range c.loot.Records {
		if !r.Ground() {
			continue
		}
		if cell := lootCell(c.m, r); !c.inside(cell) {
			out = append(out, mapHit{Kind: ui.KindSack, Index: i, Cell: cell, HasCell: true,
				Text: c.say("editor.check.outside.sack", cell.X, cell.Y, c.width(), c.height())})
		}
	}
	return out
}

// structureBorder names each structure inside the map whose footprint meets
// the border ring; one outside the map is recordOutside's.
func (c *mapCheck) structureBorder() []mapHit {
	play := mapload.Playable(c.m)
	var out []mapHit
	for i, st := range mapload.Structures(c.m, c.x.table) {
		r := structureFootprint(st)
		if !c.holds(r) {
			continue
		}
		if a := admissionFor(c.model, ui.KindStructure, admitCheck); a.edge > 0 {
			if a.verdict(c.m, r.Min) == cellOpen && a.verdict(c.m, r.Max.Sub(image.Pt(1, 1))) == cellOpen {
				continue
			}
		} else if r.In(play) {
			continue
		}
		anchor := image.Pt(c.m.Objects[i].Cell())
		out = append(out, mapHit{Kind: ui.KindStructure, Index: i, Cell: anchor, HasCell: true,
			Text: c.say("editor.check.border.footprint", r.Min.X, r.Min.Y, r.Dx(), r.Dy(), c.playableText(play), c.tail("structure-border", ""))})
	}
	return out
}

// scriptNodeIndex is the index of the first node of nodes whose identity is id.
func scriptNodeIndex(nodes []alm.ScriptNode, id uint32) int {
	for i, n := range nodes {
		if n.ID == id {
			return i
		}
	}
	return -1
}

const (
	scriptGroupParam = mapload.ScriptGroup
	scriptHeroBand   = mapload.ScriptHeroBandLow
	scriptHeroTop    = mapload.ScriptNameBandLow - 1
)

func (c *mapCheck) compiledScript() (*mapload.ScriptReport, error) {
	if c.compiled == nil {
		refs := campaignScriptRefs(c.m, c.x.table, nil, sourceMission(c.source))
		refs.Records = true
		_, report, err := tableFiles(c.x.table).scriptCompiler.Compile(c.m, refs)
		c.compiled, c.compileErr = &report, err
	}
	return c.compiled, c.compileErr
}

func (c *mapCheck) scriptReference() []mapHit {
	if c.scriptErr != nil {
		return nil
	}
	report, err := c.compiledScript()
	var out []mapHit
	if err != nil {
		out = append(out, mapHit{Text: err.Error()})
	}
	for _, u := range report.MapReferences(c.m, c.script, c.model.Profile(), err) {
		if u.Kind == mapload.ScriptRefUnit && mapload.ScriptHeroValue(c.x.table, u.Value) {
			continue
		}
		kind, nodes := ui.ScriptNodeKind(u.Condition), c.script.Actions
		if u.Condition {
			nodes = c.script.Conditions
		}
		i := scriptNodeIndex(nodes, u.NodeID)
		if i < 0 {
			continue
		}
		h := mapHit{Kind: kind, Index: i}
		tail := c.tail("script-reference", "")
		switch u.Kind {
		case mapload.ScriptRefPlayer:
			h.Text = c.say("editor.check.ref.player.param", c.nodeKind(kind), u.NodeID, u.Opcode, u.PlayerParameter, u.Value, tail)
		case mapload.ScriptRefGroup:
			h.Text = c.say("editor.check.ref.group.empty", c.nodeKind(kind), u.NodeID, u.Opcode, u.Value, tail)
		default:
			h.Text = c.say("editor.check.ref.missing", c.nodeKind(kind), u.NodeID, u.Opcode, c.x.word("editor.check.ref."+u.Kind.String()), u.Value, tail)
		}
		out = append(out, h)
	}
	return out
}

func (c *mapCheck) documentCopy() []mapHit {
	if c.scriptErr != nil {
		return nil
	}
	var owner string
	if c.pages != nil {
		owner = c.pages.Entry.Mod
	}
	copyOnly := owner == ""
	if copyOnly {
		if c.x.mod == nil {
			return nil
		}
		owner = c.x.mod.id
	}
	var documents mod.DocumentData
	loaded := false
	var out []mapHit
	for _, side := range []struct {
		nodes     []alm.ScriptNode
		op        uint32
		condition bool
		slot      int
		entry     bool
	}{
		{c.script.Actions, scriptprofile.AddEntryOp, false, 0, true},
		{c.script.Actions, scriptprofile.GiveFolderOp, false, 1, false},
		{c.script.Conditions, scriptprofile.EntryReadOp, true, 0, true},
		{c.script.Conditions, scriptprofile.RegisterOpenedOp, true, 0, false},
	} {
		for i, n := range side.nodes {
			if n.Opcode != side.op {
				continue
			}
			slots := scriptprofile.SlotTypes(c.model.Profile(), side.condition, n.Opcode, n.Type)
			if !plainScriptID(slots[side.slot]) || side.slot == 1 && slots[0] != mapload.ScriptUnit {
				continue
			}
			if !loaded {
				if c.x.mod != nil && c.x.mod.id == owner {
					documents, loaded = c.x.modRegisterList(c.project)
				} else if c.x.table != nil {
					documents = c.x.table.Mods.Documents
					set := c.x.table.Mods.Set
					loaded = slices.ContainsFunc(set.Mods, func(e mod.SetEntry) bool { return e.ID == owner })
				}
				if !loaded {
					return nil
				}
			}
			id := int32(n.Value[side.slot])
			register, ok := documents.Register(owner, id)
			if copyOnly && (!ok || register.Source == "") {
				continue
			}
			hit := mapHit{Kind: ui.ScriptNodeKind(side.condition), Index: i}
			switch {
			case !ok:
				hit.Text = c.say("editor.check.register.missing", c.nodeKind(hit.Kind), n.ID, id)
			case !side.entry:
				continue
			case register.Source != "" && side.condition:
				hit.Text = c.say("editor.check.copyread", n.ID, id)
			case register.Source != "":
				hit.Text = c.say("editor.check.copyadd", n.ID, id)
			default:
				entry := int32(n.Value[1])
				if _, ok := register.Entry(entry); ok || !plainScriptID(slots[1]) {
					continue
				}
				hit.Text = c.say("editor.check.entry.missing", c.nodeKind(hit.Kind), n.ID, id, entry)
			}
			out = append(out, hit)
		}
	}
	return out
}

// scriptCell warns of a script node with a cell off the map. A drop cell is
// dropCell's.
func (c *mapCheck) scriptCell() []mapHit {
	if c.scriptErr != nil {
		return nil
	}
	nodes, err := c.model.OffGridNodes()
	if err != nil {
		return nil
	}
	var out []mapHit
	for _, off := range nodes {
		kind, held := ui.KindAction, c.script.Actions
		if off.Kind == mapedit.KindCondition {
			kind, held = ui.KindCondition, c.script.Conditions
		}
		if off.Index >= len(held) || kind == ui.KindAction && held[off.Index].Opcode == dropActionOpcode {
			continue
		}
		n, cell := held[off.Index], image.Pt(off.Cell.X, off.Cell.Y)
		out = append(out, mapHit{Kind: kind, Index: off.Index, Cell: cell, HasCell: true,
			Text: c.say("editor.check.scriptcell", c.nodeKind(kind), n.ID, n.Opcode, cell.X, cell.Y, c.width(), c.height())})
	}
	return out
}

// unitFace warns of a placed person whose face byte names a doll neither the
// game nor the mod has.
func (c *mapCheck) unitFace() []mapHit {
	if c.x == nil || c.x.table == nil || c.x.archives == nil || c.x.archives.Containers == nil {
		return nil
	}
	held := map[int32]bool{}
	for _, r := range c.dolls {
		held[mod.DollValue(r.Figure, r.Face)] = true
	}
	lost := map[int32]bool{}
	var out []mapHit
	for i, u := range c.m.Units {
		dir, face, ok := mapload.AuthoredFace(u, c.x.table)
		if !ok {
			continue
		}
		v := mod.DollValue(string(dir), int32(face))
		if held[v] {
			continue
		}
		missing, known := lost[v]
		if !known {
			missing = c.x.gameFigure(dir, face) == nil
			lost[v] = missing
		}
		if missing {
			out = append(out, mapHit{Kind: ui.KindUnit, Index: i, Cell: unitCell(u), HasCell: true, Text: c.say("editor.check.face", face, dir)})
		}
	}
	return out
}

// dollValue warns of a change-doll action whose doll value no doll of the open
// mod carries; 0 resets to the unit's own doll.
func (c *mapCheck) dollValue() []mapHit {
	if c.x == nil || c.x.mod == nil || c.scriptErr != nil {
		return nil
	}
	held := map[int32]bool{}
	for _, r := range c.dolls {
		held[mod.DollValue(r.Figure, r.Face)] = true
	}
	values := map[uint32]int32{}
	for _, n := range c.script.Actions {
		if n.Opcode != scriptprofile.MissionDollOp || scriptKindIn(c.model.Profile(), false, n.Opcode, n.Type, 1) != ui.ScriptDollParameter {
			continue
		}
		if v := int32(n.Value[1]); v != 0 && !held[v] {
			values[n.ID] = v
		}
	}
	return c.actionWarnings(values, func(v int32, node bool) string {
		if node {
			return c.say("editor.check.dollnode", v)
		}
		return c.say("editor.check.doll", v)
	})
}

func (c *mapCheck) wearItem() []mapHit {
	if c.scriptErr != nil || c.x == nil || c.x.table == nil {
		return nil
	}
	table := c.x.table
	rule := wearRule(table)
	values := map[uint32]int32{}
	for _, n := range c.script.Actions {
		if n.Opcode != scriptprofile.WearOp || n.Type[1] != mapload.ScriptItem {
			continue
		}
		code := mapload.ScriptItemCode(n.Value[1])
		if code == 0 || c.x.checkItem(int64(code)) != nil {
			continue
		}
		item := mapload.MakeItem(code, table)
		if rule(false, item).Slot == 0 && rule(true, item).Slot == 0 {
			values[n.ID] = int32(n.Value[1])
		}
	}
	return c.actionWarnings(values, func(v int32, _ bool) string {
		code := mapload.ScriptItemCode(uint32(v))
		name := c.x.fontUTF8(mapload.ItemDisplayName(table, editorItemSubject(table, code)))
		return c.say("editor.check.wear", name)
	})
}

func (c *mapCheck) actionWarnings(values map[uint32]int32, text func(int32, bool) string) []mapHit {
	if len(values) == 0 {
		return nil
	}
	var out []mapHit
	used := map[uint32]bool{}
	for i, t := range c.script.Triggers {
		var seen []int32
		for _, id := range t.Acts {
			if id == 0 {
				continue
			}
			v, ok := values[id]
			if !ok {
				continue
			}
			used[id] = true
			if slices.Contains(seen, v) {
				continue
			}
			seen = append(seen, v)
			out = append(out, mapHit{Kind: ui.KindTrigger, Index: i, Text: text(v, false)})
		}
	}
	for i, n := range c.script.Actions {
		if v, ok := values[n.ID]; ok && !used[n.ID] {
			out = append(out, mapHit{Kind: ui.KindAction, Index: i, Text: text(v, true)})
		}
	}
	return out
}

// rosterSlotError is why owner is not a slot of the map's roster, or nil. A map
// without a type-5 record plays with one synthesised side (ALM-REQ-056).
func rosterSlotError(m *alm.Map, owner uint32) error {
	if !mapload.HasRosterSlot(m, owner) {
		return wordErr("editor.err.roster", owner, mapload.RosterSlots(m))
	}
	return nil
}

// playerCount names the first player row past the limit.
func (c *mapCheck) playerCount() []mapHit {
	n := len(c.m.Groups)
	if n <= mapedit.PlayerLimit {
		return nil
	}
	return []mapHit{{Kind: ui.KindPlayer, Index: mapedit.PlayerLimit, Text: c.say("editor.check.players", n, mapedit.PlayerLimit)}}
}

func (c *mapCheck) unitOwner() []mapHit {
	var out []mapHit
	for i, u := range c.m.Units {
		if err := rosterSlotError(c.m, u.Owner); err != nil {
			out = append(out, mapHit{Kind: ui.KindUnit, Index: i, Cell: unitCell(u), HasCell: true, Text: c.say("editor.check.owner.unit", c.x.inLanguage(err).Error(), strings.ReplaceAll(c.tail("unit-owner", "editor.check.note.unitowner.default"), "{unit}", fmt.Sprint(u.UnitID)))})
		}
	}
	return out
}

// registryEnemy notes each companion placement under a computer owner the
// map does not hand to the player: the game places him as that owner's unit.
func (c *mapCheck) registryEnemy() []mapHit {
	if c.x == nil || c.x.table == nil {
		return nil
	}
	handed := mapHandoversAt(c.m, c.x.table, sourceMission(c.source))
	var out []mapHit
	for i, u := range c.m.Units {
		npc, ok := mapload.RegistryNPC(u, c.x.table)
		if !ok || u.Owner == sim.SelfSlot || rosterSlotError(c.m, u.Owner) != nil || slices.Contains(handed, npc) {
			continue
		}
		out = append(out, mapHit{Kind: ui.KindUnit, Index: i, Cell: unitCell(u), HasCell: true, Text: c.say("editor.check.registryenemy", npc, u.Owner)})
	}
	return out
}

// playerSight notes, in one row at the first of them, the buildings that open
// the fog for the player.
func (c *mapCheck) playerSight() []mapHit {
	if c.x == nil || c.x.table == nil {
		return nil
	}
	h := mapHit{Kind: ui.KindStructure, HasCell: true}
	for i, o := range c.m.Objects {
		if o.Field0E&0xffff != sim.SelfSlot || mapload.StructureScanRange(c.x.table, byte(o.LoadKind())) == 0 {
			continue
		}
		if len(h.Records) == 0 {
			h.Index, h.Cell = i, image.Pt(o.Cell())
		}
		h.Records = append(h.Records, ui.RecordRef{Kind: ui.KindStructure, Index: i})
	}
	if len(h.Records) == 0 {
		return nil
	}
	h.Text = c.say("editor.check.playersight", len(h.Records), h.Cell.X, h.Cell.Y)
	return []mapHit{h}
}

func (c *mapCheck) ownerSlot() []mapHit {
	var out []mapHit
	for i, o := range c.m.Objects {
		if err := rosterSlotError(c.m, o.Field0E&0xffff); err != nil {
			out = append(out, mapHit{Kind: ui.KindStructure, Index: i, Cell: image.Pt(o.Cell()), HasCell: true, Text: c.say("editor.check.owner.structure", c.x.inLanguage(err).Error(), c.tail("owner-slot", ""))})
		}
	}
	return out
}

func (c *mapCheck) itemCode() []mapHit {
	if c.x.table == nil {
		return nil
	}
	var out []mapHit
	for i, r := range c.loot.Records {
		for n, e := range r.Elements {
			if err := c.x.checkItem(int64(e.Code)); err != nil {
				h := mapHit{Kind: lootKind(r), Index: i, Text: c.say("editor.check.item.element", n, err)}
				if r.Ground() {
					h.Cell, h.HasCell = lootCell(c.m, r), true
				}
				out = append(out, h)
			}
		}
	}
	return out
}

func (c *mapCheck) structureKind() []mapHit {
	if !c.x.hasStructureTable() {
		return nil
	}
	var out []mapHit
	for i, o := range c.m.Objects {
		if err := c.x.checkStructureKind(int64(byte(o.LoadKind()))); err != nil {
			out = append(out, mapHit{Kind: ui.KindStructure, Index: i, Cell: image.Pt(o.Cell()), HasCell: true, Text: err.Error()})
		}
	}
	return out
}

// unitTerrain names each unit whose seat refuses it: its own cell, or the
// nearest inner one of a unit in the border ring.
func (c *mapCheck) unitTerrain() []mapHit {
	if c.x.table == nil {
		return nil
	}
	var out []mapHit
	for i, fate := range c.unitFates() {
		if fate.Refusal != mapload.RefusedGround {
			continue
		}
		cell := unitCell(c.m.Units[i])
		hit := mapHit{Kind: ui.KindUnit, Index: i, Cell: cell, HasCell: true, Text: c.say("editor.check.unit.blocked", cell.X, cell.Y)}
		if seat := mapload.SeatCell(c.m, cell); seat != cell {
			hit.Text = c.say("editor.check.unit.blocked.ring", cell.X, cell.Y, seat.X, seat.Y)
		}
		out = append(out, hit)
	}
	return out
}

// unitFates is what the game does with each unit of the map, worked out once.
func (c *mapCheck) unitFates() []mapload.PlacementFate {
	if c.fates == nil {
		c.fates = mapload.PlacementFates(c.m, c.x.table)
	}
	return c.fates
}

// leftOut notes what the game leaves out of the map and no other rule names.
func (c *mapCheck) leftOut() []mapHit {
	var out []mapHit
	for i, fate := range c.unitFates() {
		cell := unitCell(c.m.Units[i])
		hit := mapHit{Kind: ui.KindUnit, Index: i, Cell: cell, HasCell: true}
		switch fate.Refusal {
		case mapload.RefusedClass:
			hit.Text = c.x.word("editor.check.leftout.class")
		case mapload.RefusedTaken:
			hit.Text = c.say("editor.check.leftout.taken", cell.X, cell.Y, fate.By)
		case mapload.RefusedRow:
			hit.Text = c.say("editor.check.leftout.row", cell.X, cell.Y)
		default:
			continue
		}
		out = append(out, hit)
	}
	for i, r := range c.loot.Records {
		for n, e := range r.Elements {
			why := mapload.LeftOutLoot(e, c.m)
			if why == nil {
				continue
			}
			hit := mapHit{Kind: lootKind(r), Index: i, Text: c.say("editor.check.leftout.item", n)}
			if why.Record != 0 {
				hit.Text = c.say("editor.check.leftout.link", n, why.Record-1)
			}
			if r.Ground() {
				hit.Cell, hit.HasCell = lootCell(c.m, r), true
			}
			out = append(out, hit)
		}
	}
	if c.scriptErr == nil {
		report, _ := c.compiledScript()
		for _, i := range report.LostOnce {
			out = append(out, mapHit{Kind: ui.KindTrigger, Index: i, Text: c.x.word("editor.check.leftout.once")})
		}
		for _, issue := range report.SlotIssues {
			name := triggerIssueLabel(c.script.Triggers, issue.Trigger)
			var word string
			switch issue.Kind {
			case mapload.ScriptSlotHalfLeft:
				word = "editor.check.leftout.halfleft"
				if issue.Slot == 0 {
					word = "editor.check.leftout.halfleft.drop"
				}
			case mapload.ScriptSlotHalfRight:
				word = "editor.check.leftout.halfright"
			case mapload.ScriptSlotMissingCondition:
				word = "editor.check.leftout.misscond"
				if c.script.Extended {
					word = "editor.check.leftout.misscond.extended"
				}
			case mapload.ScriptSlotMissingAction:
				word = "editor.check.leftout.missact"
				if c.script.Extended {
					word = "editor.check.leftout.missact.extended"
				}
			}
			out = append(out, mapHit{Kind: ui.KindTrigger, Index: issue.Trigger, Text: c.say(word, name, issue.Slot+1)})
		}
		if report.DuplicateIDs > 0 {
			out = append(out, mapHit{Text: c.say("editor.check.leftout.dupid", report.DuplicateIDs)})
		}
	}
	return out
}

func triggerIssueLabel(triggers []alm.ScriptTrigger, i int) string {
	if i >= 0 && i < len(triggers) {
		if name := strings.TrimSpace(triggers[i].Name); name != "" {
			return name
		}
	}
	return fmt.Sprintf("#%d", i+1)
}

func hostDialogueFolder(source string, a *Archives) (map[string][]byte, bool) {
	if source == "" {
		return nil, false
	}
	src := ui.ParseMapSource(source)
	if src.Kind == ui.SourceLoose && (a == nil || a.Root == "") {
		return nil, false
	}
	p, ok := mapHostPath(src, a)
	if !ok || p == "" {
		return nil, false
	}
	at := mod.MissionPlace{Map: p}.Dialogs()
	dir, folder := filepath.Dir(at), filepath.Base(at)
	if _, err := os.Stat(dir); err != nil {
		return nil, false
	}
	if _, err := os.Stat(p); err != nil {
		if _, derr := os.Stat(at); derr != nil && !filepath.IsAbs(p) {
			return nil, false
		}
	}
	files, err := mod.DialogueFolder(dir, folder, nil, "", folder, 0)
	if err != nil {
		return nil, false
	}
	return files, true
}

func (c *mapCheck) dialogueFiles() (map[string][]byte, bool) {
	if c.workspace != nil {
		return c.workspace.Dialogues, true
	}
	if c.hasDialogues {
		return c.dialogues, true
	}
	var a *Archives
	if c.x != nil {
		a = c.x.archives
	}
	return hostDialogueFolder(c.source, a)
}

func (c *mapCheck) dialogueFile() []mapHit {
	if c.scriptErr != nil || !c.script.Extended {
		return nil
	}
	held, ok := c.dialogueFiles()
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	var out []mapHit
	for i, a := range c.script.Actions {
		if !a.InteractiveMessage() || seen[a.Label] {
			continue
		}
		seen[a.Label] = true
		if held[a.Label] == nil {
			out = append(out, mapHit{Kind: ui.KindAction, Index: i, Text: c.say("editor.check.dialogue.nofile", a.Label)})
		}
	}
	if len(held) == 0 {
		return out
	}
	report, err := c.compiledScript()
	if err != nil {
		return out
	}
	type reference struct {
		file string
		node int
		kind ui.RecordKind
		id   uint32
	}
	missing := map[reference]bool{}
	scriptNodeUsers(alm.Script{}, parsedDialogues(held), func(p scriptPlace, conds, acts []uint32) {
		check := func(kind ui.RecordKind, ids []uint32, lookup map[uint32]int32, omitted []uint32) {
			for _, id := range ids {
				ref := reference{p.File, p.Node, kind, id}
				if _, ok := lookup[id]; ok || missing[ref] || slices.Contains(omitted, id) {
					continue
				}
				missing[ref] = true
				out = append(out, mapHit{Text: c.say("editor.check.dialogue.node", p.File, p.Node, c.nodeKind(kind), id)})
			}
		}
		check(ui.KindAction, acts, report.ActionOf, report.OmittedActions)
		check(ui.KindCondition, conds, report.CheckOf, report.OmittedChecks)
	})
	return out
}

func (c *mapCheck) structureOverlap() []mapHit {
	if c.x.table == nil || len(c.m.Objects) < 2 {
		return nil
	}
	if mapload.StructureCensus(c.m, c.x.table).Refused == 0 {
		return nil
	}
	// A structure overlaps when the census of the map cut after it counts more
	// refused cells than the map cut before it.
	var out []mapHit
	cut := *c.m
	prev := 0
	for i := range c.m.Objects {
		cut.Objects = c.m.Objects[:i+1]
		refused := mapload.StructureCensus(&cut, c.x.table).Refused
		if refused > prev {
			o := c.m.Objects[i]
			out = append(out, mapHit{Kind: ui.KindStructure, Index: i, Cell: image.Pt(o.Cell()), HasCell: true,
				Text: c.say("editor.check.structure.overlap", refused-prev, c.tail("structure-overlap", ""))})
		}
		prev = refused
	}
	return out
}

func (c *mapCheck) sackUnreadable() []mapHit {
	if c.lootErr != nil {
		return []mapHit{{Text: c.x.word("editor.check.sack.unreadable")}}
	}
	return nil
}

func (c *mapCheck) sackDuplicate() []mapHit {
	seen := map[image.Point]int{}
	var out []mapHit
	for i, r := range c.loot.Records {
		if !r.Ground() {
			continue
		}
		cell := lootCell(c.m, r)
		if !c.inside(cell) {
			continue
		}
		if first, ok := seen[cell]; ok {
			out = append(out, mapHit{Kind: ui.KindSack, Index: i, Cell: cell, HasCell: true,
				Text: c.say("editor.check.sack.shared", cell.X, cell.Y, first) + c.tail("sack-duplicate", "")})
			continue
		}
		seen[cell] = i
	}
	return out
}

// dropCell is the drop-cell findings, each ending in the row's note of where
// the party's start list comes from.
func (c *mapCheck) dropCell() []mapHit {
	out := c.dropHits()
	for i := range out {
		out[i].Text += c.tail("drop-cell", "")
	}
	return out
}

func (c *mapCheck) dropHits() []mapHit {
	r := mapload.CheckDrops(c.m, c.x.table)
	var out []mapHit
	var text string
	switch {
	case r.Count == 0:
		text = c.say("editor.check.drop.nostart", r.Low, r.High)
		if r.Lost > 0 {
			text += c.say("editor.check.drop.nostart.lost", r.Lost, r.Total, c.width(), c.height())
		}
	case r.Lost > 0 && r.Fallbacks < r.Count:
		text = c.say("editor.check.drop.zero", r.Fallbacks, r.Count, r.Low, r.High, r.Lost, r.Total, c.width(), c.height())
	case r.Lost > 0:
		text = c.say("editor.check.drop.unusable", r.Low, r.High, r.Lost, r.Total, c.width(), c.height())
	}
	if text != "" {
		out = append(out, mapHit{Text: text})
	}
	for _, issue := range r.Issues {
		cell := image.Pt(int(issue.X), int(issue.Y))
		if issue.Outside {
			text = c.say("editor.check.drop.outside", cell.X, cell.Y, c.width(), c.height())
		} else {
			text = c.say("editor.check.drop.blocked", cell.X, cell.Y)
		}
		out = append(out, mapHit{Kind: ui.KindAction, Index: issue.Action, Cell: cell, HasCell: true, Text: text})
	}
	return out
}

const dropActionOpcode = mapload.ScriptDropOpcode

// stockOwnerRef is one record that can own a stock: its id and the finding
// that points at it.
type stockOwnerRef struct {
	id  uint32
	hit mapHit
}

type stockCheck struct {
	firstID                            uint32
	leastOwners, mostOwners, mostPrior int
	note                               string
}

func (c *mapCheck) nodeKind(kind ui.RecordKind) string {
	if kind == ui.KindCondition {
		return c.x.word("editor.check.kind.condition")
	}
	return c.x.word("editor.check.kind.action")
}

func (c *mapCheck) playableText(r image.Rectangle) string {
	if r.Empty() {
		return c.x.word("editor.check.playable.none")
	}
	return ui.PlayableText(r)
}

func (c *mapCheck) stockLink() []mapHit {
	row := rowFor(c.model)
	owners := map[ui.RecordKind][]stockOwnerRef{}
	for i, u := range c.m.Units {
		owners[ui.KindUnit] = append(owners[ui.KindUnit], stockOwnerRef{id: uint32(u.UnitID),
			hit: mapHit{Kind: ui.KindUnit, Index: i, Cell: unitCell(u), HasCell: true}})
	}
	for i, o := range c.m.Objects {
		if alm.IsShopKind(uint32(byte(o.LoadKind()))) {
			owners[ui.KindStructure] = append(owners[ui.KindStructure], stockOwnerRef{id: alm.ShopStockID(o.Field12),
				hit: mapHit{Kind: ui.KindStructure, Index: i}})
		}
	}
	entries := map[ui.RecordKind][]int64{}
	// The owners the file states, against which the links are checked.
	stated, _ := c.m.Loot()
	for _, r := range stated.Records {
		entries[ui.KindStock] = append(entries[ui.KindStock], int64(r.Owner))
	}
	stocks, _ := c.m.ShopStocks()
	for _, s := range stocks {
		entries[ui.KindShopStock] = append(entries[ui.KindShopStock], int64(int32(s.ID)))
	}

	ids := entries[row.stockKind]
	counts := map[uint32]int{}
	var out []mapHit
	for _, o := range owners[row.stockOwner] {
		counts[o.id]++
		for _, offset := range c.model.StockLinks(editKinds[o.hit.Kind]) {
			rec, err := c.model.Record(editKinds[o.hit.Kind], o.hit.Index)
			if err != nil || len(rec) < offset+4 {
				continue
			}
			link := int(binary.LittleEndian.Uint32(rec[offset:]))
			hit := o.hit
			switch {
			case link == 0:
				continue
			case link > len(ids):
				hit.Text = c.say("editor.check.stock.nolink", link, len(ids))
			case uint32(ids[link-1]) != o.id:
				hit.Text = c.say("editor.check.stock.otherlink",
					link, link-1, ids[link-1], o.id)
			default:
				continue
			}
			out = append(out, hit)
		}
	}
	prior := map[uint32]int{}
	for i, display := range ids {
		id := uint32(display)
		for _, rule := range row.stockChecks {
			count := counts[id]
			if id >= rule.firstID && (count < rule.leastOwners || count > rule.mostOwners || prior[id] > rule.mostPrior) {
				out = append(out, mapHit{Kind: row.stockKind, Index: i, Text: c.say(rule.note, display, count)})
				break
			}
		}
		prior[id]++
	}
	return out
}

// Report answers the findings for the map as it now stands, errors first. The
// last answer is kept while the map bytes stay the same.
func (s *mapInspectionEdits) Report() []ui.InspectionFinding {
	b := s.model.Bytes()
	stamp := s.textsStamp()
	if s.reported != nil && bytes.Equal(s.reportedFor, b) && s.reportedTexts == stamp {
		return s.reported
	}
	rows := s.inspector.report(s.model, s.source, s.currentPages(), s.workspace)
	if packs := s.mapPacks(); packs != nil && packs.note != "" {
		rows = append(rows, ui.InspectionFinding{Rule: "map-packs", Text: packs.note})
	}
	s.reported, s.reportedFor, s.reportedTexts = rows, append([]byte(nil), b...), stamp
	return rows
}

// textsStamp includes workspace and disk pages in the report cache key.
// The stamp is kept while the editor's own state is unchanged, for at most a
// second, so a page file changed on disk shows within that second.
func (s *mapInspectionEdits) textsStamp() string {
	now := s.stampNow()
	if s.stamp.fresh(s, now) {
		return s.stamp.value
	}
	value := s.hashTexts()
	s.stamp.keep(s, now, value)
	return value
}

func (s *mapInspectionEdits) hashTexts() string {
	p := s.currentPages()
	tree := map[string][]byte{}
	var err error
	if source, ok := mapHostPath(ui.ParseMapSource(s.source), s.inspector.archives); ok {
		err = readPageTree(filepath.Dir(source), filepath.Base(mapTextFolder(source)), tree, true, s.inspector.pageLanguage())
	}
	var dialogues map[string][]byte
	if s.workspace == nil {
		dialogues, _ = hostDialogueFolder(s.source, s.inspector.archives)
	}
	b, _ := json.Marshal([]any{s.source, s.workspaceImage, p.Files(), tree, dialogues, fmt.Sprint(p.Err), fmt.Sprint(err)})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

// gate refuses a package or a test play of a map whose report holds an error:
// the game's mod loader refuses such a map. A save asks and refuses nothing.
func (s *mapInspectionEdits) gate() error {
	if rows := s.Report(); hasError(rows) {
		return s.loaderRefusal(rows)
	}
	return nil
}

// noteProblem adds what err refuses to rows, each finding once: the report's
// findings when err carries them, else one error in the editor's words.
func (s *mapInspectionEdits) noteProblem(rows []ui.InspectionFinding, err error) []ui.InspectionFinding {
	if err == nil {
		return rows
	}
	found := []ui.InspectionFinding{{Error: true, Rule: "mission-build", Text: s.inspector.inLanguage(err).Error()}}
	if r := (*ui.ReportRefusal)(nil); errors.As(err, &r) {
		found = r.Findings
	}
	for _, f := range found {
		if !slices.ContainsFunc(rows, f.Same) {
			rows = append(rows, f)
		}
	}
	return rows
}

// SaveProblems is what the game would refuse of the files the last save
// wrote.
func (s *mapInspectionEdits) SaveProblems() []ui.InspectionFinding { return s.saveProblems }

// loaderRefusal is the refusal of an action the game's mod loader would not
// start for a map whose rules report an error.
func (s *mapInspectionEdits) loaderRefusal(rows []ui.InspectionFinding) *ui.ReportRefusal {
	return &ui.ReportRefusal{Findings: rows, Why: words.For(s.inspector.menuLanguage()).Text("editor.package.refused")}
}

// SaveNote is what the last save did not write, in the language of the pages.
func (s *mapInspectionEdits) SaveNote() string { return s.saveNote }

// modMessageText reports messages whose page source has no eventNN.txt.
// The reserved number 255 is the lost-mission panel and takes no page.
func (c *mapCheck) modMessageText() []mapHit {
	if c.pages == nil {
		return nil
	}
	return slices.Concat(c.modMissingPages(c.pages), c.modDroppedCharacters(c.pages), c.badNameLines(c.pages))
}

// outsideCampaign names each action node that sets a sub-objective's state
// on a map played outside the campaign, where the game reads quest.txt,
// which holds no briefing and no sub-objective (R2-ENGINE-5588).
func (c *mapCheck) outsideCampaign() []mapHit {
	if c.scriptErr != nil || !c.x.outsideCampaign(c.source, rowFor(c.model).messages) {
		return nil
	}
	var out []mapHit
	for i, n := range c.script.Actions {
		if n.Opcode == scriptprofile.ObjectiveOp {
			out = append(out, mapHit{Kind: ui.KindAction, Index: i, Text: c.x.word("editor.check.outsidecampaign")})
		}
	}
	return out
}

// pageFolder is the folder of the pages: a row with no texts folder holds
// them beside its map.
func pageFolder(p *mod.MissionPages) string {
	return cmp.Or(p.Entry.Texts, mod.MissionPlace{Map: p.Entry.Map}.Pages(""))
}

// modDroppedCharacters names, once per file, a character of a UTF-8 file in the
// entry's texts folder that the running base cannot show after the plain-form
// table of the mod text encoder.
func (c *mapCheck) modDroppedCharacters(p *mod.MissionPages) []mapHit {
	if c.x.archives == nil || c.x.archives.Containers == nil {
		return nil
	}
	selector := c.x.textSelector()
	names := make([]string, 0, len(p.Pages))
	for name := range p.Pages {
		names = append(names, name)
	}
	slices.Sort(names)
	folder := pageFolder(p)
	var out []mapHit
	for _, name := range names {
		if r, dropped := ModTextDropped(p.Pages[name].Bytes, selector); dropped {
			out = append(out, mapHit{Text: c.say("editor.check.mod.dropped", p.ID, folder, name, r, r)})
		}
	}
	return out
}

// modMissingPages is the message-number half of the rule.
func (c *mapCheck) modMissingPages(p *mod.MissionPages) []mapHit {
	if c.scriptErr != nil {
		return nil
	}
	_, report, err := tableFiles(c.x.table).scriptCompiler.Compile(c.m, campaignScriptRefs(c.m, c.x.table, nil, sourceMission(c.source)))
	if err != nil {
		return nil
	}
	st := rowFor(c.model).messages
	held := func(name string) bool { _, ok := p.Pages[name]; return ok }
	if st.files != nil {
		text, ok := c.sectionText(p, st)
		if !ok {
			return nil
		}
		held = func(name string) bool { _, ok := eventSection(string(text), name); return ok }
	}
	// The map's own page serves a message whatever the game's own store is.
	paged := func(event int32) bool {
		a := eventTextSource.at(p.Entry.Number, int(event))
		_, ok := p.Pages[path.Base(a.path)]
		return st.files != nil && ok
	}
	seen := map[int32]bool{}
	var out []mapHit
	for _, r := range report.Raises {
		if _, interactive := mapload.InteractiveIndex(r.Event); interactive || r.Event <= 0 || r.Event == ReservedMessageNumber || slices.Contains(st.reserved, uint32(r.Event)) || seen[r.Event] {
			continue
		}
		seen[r.Event] = true
		name := fmt.Sprintf(st.message, r.Event)
		if held(name) || paged(r.Event) {
			continue
		}
		if st.files == nil && p.Entry.Kind == mod.MissionReplace && c.x.archives != nil && c.x.archives.Containers != nil {
			if _, shipped := ReadEventText(c.x.archives.Containers, p.Entry.Number, int(r.Event)); shipped {
				continue
			}
		}
		format := words.For(c.x.menuLanguage()).Text("editor.pages.missing")
		if p.Entry.Mod != "" {
			format = words.For(c.x.menuLanguage()).Text("editor.pages.missing-mod")
		}
		out = append(out, mapHit{Text: fmt.Sprintf(format, r.Event, p.ID, name) + c.tail("mod-message-text", "")})
	}
	return out
}

// sectionText is a section store's text file: held, mod or install.
func (c *mapCheck) sectionText(p *mod.MissionPages, st messageStore) ([]byte, bool) {
	a := c.x.eventTextAddress(c.source, st)
	if page, ok := p.Pages[a.path]; ok {
		return page.Bytes, true
	}
	b, err := c.x.eventTextFile(a, c.source)
	return b, err == nil
}
