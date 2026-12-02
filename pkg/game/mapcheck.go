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
	"path/filepath"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// mapRule is one row of the map report's rule table. Error says whether a
// finding of the rule refuses a save; a rule moves between kinds, or leaves the
// table, by editing its row. Authority names the claims and the code that
// state the rule.
type mapRule struct {
	ID        string
	Error     bool
	Authority string
	Meaning   string
	// Second says the rule holds on a second-game map; a rule resting on a
	// first-game fact is left off there and the report names it.
	Second bool
	run    func(*mapCheck) []mapHit
}

// ruleOutcome is what a format's game does with the defect a rule finds, where
// that differs from the first game's: Warn lowers an error to a warning; Note
// replaces the tail of the finding's text; Clamp says the game moves a unit in
// the border band to the nearest inner cell.
type ruleOutcome struct {
	Warn  bool
	Note  string
	Clamp bool
}

// outcome is the row's outcome of rule id; the zero value is the first game's.
func (c *mapCheck) outcome(id string) ruleOutcome { return rowFor(c.model).outcomes[id] }

// tail is the row's note of rule id, or first where the row has none.
func (c *mapCheck) tail(id, first string) string {
	if o := c.outcome(id); o.Note != "" {
		return o.Note
	}
	return first
}

// mapHit is where a rule found its record: Kind and Index address an
// InspectionRecord, an empty Kind the whole map.
type mapHit struct {
	Kind    ui.RecordKind
	Index   int
	Cell    image.Point
	HasCell bool
	Text    string
}

// mapRules is the one rule table. The report reads nothing else.
var mapRules = []mapRule{
	{ID: "terrain-planes", Error: true, Second: true,
		Authority: "TERR-PASS-049, TERR-PASS-050; mapload.OriginalTerrainPlanes",
		Meaning:   "the installed terrain refuses the map: a side outside 8..256 or a terrain pair never initialised",
		run:       (*mapCheck).terrainPlanes},
	{ID: ruleTextsFolder, Error: true, Second: true,
		Authority: "MISSION-TEXT-005; mod.Mission.ReadTexts",
		Meaning:   "the map's texts folder cannot be read, for instance a file whose name is not a-z, 0-9 and '_' with .txt; the other rules did not run",
		run:       (*mapCheck).stopped},
	{ID: ruleMapDecode, Error: true, Second: true,
		Authority: "mapedit.New, mapedit.Editor.Map",
		Meaning:   "the editor cannot decode the map; the other rules did not run",
		run:       (*mapCheck).stopped},
	{ID: "mission-build", Error: true, Second: true,
		Authority: "StartMissionFrom, the mission build",
		Meaning:   "the mission build refuses the map",
		run:       (*mapCheck).missionBuild},
	{ID: "record-outside", Error: true, Second: true,
		Authority: "ALM-UNIT-040, ALM-OBJ-019, ALM-SACK-065",
		Meaning:   "a unit, structure or ground sack lies outside the map",
		run:       (*mapCheck).recordOutside},
	{ID: "script-reference", Error: true, Second: true,
		Authority: "ALM-TRIG-046, ALM-TRIG-047; the script compile's unresolved references",
		Meaning:   "a script names a unit, structure, group or player the map does not hold",
		run:       (*mapCheck).scriptReference},
	{ID: "owner-slot", Error: true, Second: true,
		Authority: "ALM-OWN-039",
		Meaning:   "a structure names an owner slot the roster does not hold",
		run:       (*mapCheck).ownerSlot},
	{ID: "item-code", Error: true, Second: true,
		Authority: "ALM-SACK-065, ITEM-NAMEPOP-038",
		Meaning:   "a sack or stock item has a code the installed item names do not hold",
		run:       (*mapCheck).itemCode},
	{ID: "structure-kind", Error: true, Second: true,
		Authority: "ALM-CLS-036, ALM-CLS-053",
		Meaning:   "a structure has a kind the installed structures.reg does not hold",
		run:       (*mapCheck).structureKind},
	{ID: "global-undeclared", Error: true, Second: true,
		Authority: "DIV-5108; data/globals.toml of the mission's mod",
		Meaning:   "a script node names a global its mod does not declare: it reads 0 and writes nothing",
		run:       (*mapCheck).globalUndeclared},
	{ID: ruleExtendedName, Error: false,
		Authority: "ALM-REQ-055; the .almx name gate",
		Meaning:   "the map carries the extended script record under a name other than .almx: it plays here with the record, and the original game does not run its triggers",
		run:       (*mapCheck).extendedName},
	{ID: "unit-terrain", Error: false, Second: true,
		Authority: "mapload.Passability; the unit's movement domain",
		Meaning:   "a unit stands on a cell its movement class cannot enter",
		run:       (*mapCheck).unitTerrain},
	{ID: "unit-owner", Error: false, Second: true,
		Authority: "AI-476, ALM-OWN-039; mapload.WithdrawBorderPlacements",
		Meaning:   "a unit names an owner slot the roster does not hold: the mission does not place it",
		run:       (*mapCheck).unitOwner},
	{ID: "structure-overlap", Error: false, Second: true,
		Authority: "mapload.StructureCensus; terrain.StructurePlacements",
		Meaning:   "a structure's footprint takes cells an earlier structure took",
		run:       (*mapCheck).structureOverlap},
	{ID: "structure-border", Error: false, Second: true,
		Authority: "TERR-PLACE-208, ALM-TERR-016; mapload.Playable",
		Meaning:   "a structure's footprint meets the border ring, the closed cells round the map where the editor places no unit or structure",
		run:       (*mapCheck).structureBorder},
	{ID: "sack-duplicate", Error: false,
		Authority: "ALM-SACK-065",
		Meaning:   "two ground sacks share a cell and the world merges them into one",
		run:       (*mapCheck).sackDuplicate},
	{ID: ui.RuleDropCell, Error: false,
		Authority: "MISSION-DROP-002, TRIG-DROP-013",
		Meaning:   "the map has no start point and the party lands at a random cell, or a drop cell lies outside the map or on a cell the party cannot stand on",
		run:       (*mapCheck).dropCell},
	{ID: ui.RuleVictory, Error: false, Second: true,
		Authority: "TRIG-END-009, MISSION-WIN-003, R2-ENGINE-2133",
		Meaning:   "no trigger runs instant 4, the one action that wins a map: nothing wins this map and it is endless",
		run:       (*mapCheck).victory},
	{ID: "stock-link", Error: false, Second: true,
		Authority: "ALM-ORD-068",
		Meaning:   "a unit's stock link names no owned record, or a stock has no unique placed owner",
		run:       (*mapCheck).stockLink},
	{ID: "mod-message-text", Error: false,
		Authority: "MISSION-TEXT-005, TRIG-MSGLIMIT-050; the mod's texts folder",
		Meaning:   "the script sends a message number that the mod's texts folder gives no event page for, and the install holds none either; or a text file of the folder holds a character this base cannot show",
		run:       (*mapCheck).modMessageText},
	{ID: "message-overlap", Error: false,
		Authority: "DLG-LIFE-005, TRIG-MSGLIMIT-050",
		Meaning:   "a trigger sends multiple messages while only the first can open",
		run:       (*mapCheck).messageOverlap},
}

// The rules a check raises when it stops before the table runs.
const (
	ruleTextsFolder = "texts-folder"
	ruleMapDecode   = "map-decode"
)

const (
	ruleExtendedName = "extended-name"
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

	plane      []byte
	terrainRan bool
	terrainErr error
	world      *sim.World
	worldRan   bool

	// globals is what the global rule reads of a mod's mission; nil skips it.
	globals *modMapGlobals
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
	model, err := mapedit.New(m.MapBytes)
	if err != nil {
		return []ui.InspectionFinding{{Error: true, Rule: ruleMapDecode, Text: err.Error()}}
	}
	return x.reportNamed(model, source, m.Map, m.HeldPages(), x.modMapGlobals(m))
}

// report answers the findings for the map the model holds, a failed check being
// one error of the rule that names where it stopped. The pages' mission row
// names the mod whose globals the global rule reads, as CheckModMap reads them.
func (x *MapInspector) report(model *mapedit.Editor, source string, pages *mod.MissionPages) []ui.InspectionFinding {
	var globals *modMapGlobals
	if pages != nil {
		globals = x.modMapGlobals(pages.Entry)
	}
	return x.reportNamed(model, source, "", pages, globals)
}

// reportNamed is report with the mission's map name; empty skips extended-name.
func (x *MapInspector) reportNamed(model *mapedit.Editor, source, name string, pages *mod.MissionPages, globals *modMapGlobals) []ui.InspectionFinding {
	rows, err := x.checkNamedMap(model, source, name, pages, globals)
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
	return x.checkNamedMap(model, source, "", pages, nil)
}

func (x *MapInspector) checkNamedMap(model *mapedit.Editor, source, name string, pages *mod.MissionPages, globals *modMapGlobals) ([]ui.InspectionFinding, error) {
	if pages != nil && pages.Err != nil {
		return nil, &mapStop{Rule: ruleTextsFolder, Err: pages.Err}
	}
	m, err := model.ViewCopy()
	if err != nil {
		return nil, &mapStop{Rule: ruleMapDecode, Err: err}
	}
	c := &mapCheck{x: x, model: model, m: m, source: source, name: name, pages: pages, globals: globals}
	c.script, c.scriptErr = m.Script()
	c.loot, c.lootErr = m.Loot()
	var errs, warnings []ui.InspectionFinding
	row := rowFor(model)
	var skipped []string
	for _, rule := range x.ruleTable() {
		if !row.holdsRule(rule) {
			skipped = append(skipped, rule.ID)
			continue
		}
		isError := rule.Error && !c.outcome(rule.ID).Warn
		for _, h := range rule.run(c) {
			f := ui.InspectionFinding{Error: isError, Rule: rule.ID, Kind: h.Kind, Index: h.Index, Cell: h.Cell, HasCell: h.HasCell, Text: h.Text}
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
	if c.name == "" || !c.m.HasScriptRecord() && !c.m.HasTextsRecord() || namefold.HostEqual(filepath.Ext(c.name), extendedMapExt) {
		return nil
	}
	return []mapHit{{Text: c.x.word("editor.message.almxname")}}
}

func (c *mapCheck) width() int  { return c.m.Width }
func (c *mapCheck) height() int { return c.m.Height }

func (c *mapCheck) inside(cell image.Point) bool {
	return cell.In(image.Rect(0, 0, c.width(), c.height()))
}

func unitCell(u alm.Unit) image.Point { return image.Pt(int(u.X>>8), int(u.Y>>8)) }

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
	registry, ok, err := mapRegistry(x.archives.Containers, filesOf(x.archives.Game()).planeCosts)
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
	if _, err := StartMissionFrom(m, c.source, sourceMission(c.source), c.x.table, mapload.DifficultyNormal, nil); err != nil {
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
				Text: fmt.Sprintf("the unit stands at cell %d,%d, outside the %dx%d map", cell.X, cell.Y, c.width(), c.height())})
		}
	}
	for i, st := range mapload.Structures(c.m, c.x.table) {
		anchor := image.Pt(int(c.m.Objects[i].X>>8), int(c.m.Objects[i].Y>>8))
		r := structureFootprint(st)
		switch {
		case !c.inside(anchor):
			out = append(out, mapHit{Kind: ui.KindStructure, Index: i, Cell: anchor, HasCell: true,
				Text: fmt.Sprintf("the structure stands at cell %d,%d, outside the %dx%d map", anchor.X, anchor.Y, c.width(), c.height())})
		case !r.In(image.Rect(0, 0, c.width(), c.height())):
			out = append(out, mapHit{Kind: ui.KindStructure, Index: i, Cell: anchor, HasCell: true,
				Text: fmt.Sprintf("the structure's footprint %d,%d %dx%d leaves the %dx%d map", r.Min.X, r.Min.Y, r.Dx(), r.Dy(), c.width(), c.height())})
		}
	}
	for i, r := range c.loot.Records {
		if !r.Ground() {
			continue
		}
		if cell := image.Pt(int(r.CellX()), int(r.CellY())); !c.inside(cell) {
			out = append(out, mapHit{Kind: ui.KindSack, Index: i, Cell: cell, HasCell: true,
				Text: fmt.Sprintf("the sack lies at cell %d,%d, outside the %dx%d map", cell.X, cell.Y, c.width(), c.height())})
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
		if !r.In(image.Rect(0, 0, c.width(), c.height())) {
			continue
		}
		if a := admissionFor(c.model, ui.KindStructure, admitCheck); a.edge > 0 {
			if a.verdict(c.m, r.Min) == cellOpen && a.verdict(c.m, r.Max.Sub(image.Pt(1, 1))) == cellOpen {
				continue
			}
		} else if r.In(play) {
			continue
		}
		anchor := image.Pt(int(c.m.Objects[i].X>>8), int(c.m.Objects[i].Y>>8))
		out = append(out, mapHit{Kind: ui.KindStructure, Index: i, Cell: anchor, HasCell: true,
			Text: fmt.Sprintf("the structure's footprint %d,%d %dx%d meets the border ring; the playable area is %s%s", r.Min.X, r.Min.Y, r.Dx(), r.Dy(), ui.PlayableText(play), c.tail("structure-border", ""))})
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

// scriptGroupParam is the parameter type code of a Target_Group value, and
// scriptHeroBand to scriptHeroTop the Target_Unit values that name the party
// and no placed unit. A value above the band names a static unit this engine
// does not resolve, so the check names it as it names a missing placement.
const (
	scriptGroupParam = 2
	scriptHeroBand   = 10001
	scriptHeroTop    = 11000
)

func (c *mapCheck) scriptReference() []mapHit {
	if c.scriptErr != nil {
		return nil
	}
	var out []mapHit
	_, report, err := tableFiles(c.x.table).compileScript(c.m, campaignScriptRefs(c.m, c.x.table, nil, sourceMission(c.source)))
	if err == nil {
		for _, u := range report.Unresolved {
			if u.Kind == mapload.ScriptRefUnit && u.Value >= scriptHeroBand && u.Value <= scriptHeroTop {
				continue // the party, which no placement holds
			}
			kind, nodes := ui.ScriptNodeKind(u.Condition), c.script.Actions
			if u.Condition {
				nodes = c.script.Conditions
			}
			i := scriptNodeIndex(nodes, u.NodeID)
			if i < 0 {
				continue
			}
			out = append(out, mapHit{Kind: kind, Index: i,
				Text: fmt.Sprintf("%s %d (opcode %#x) names %s %d, which the map does not hold%s", strings.ToLower(kind.String()), u.NodeID, u.Opcode, u.Kind, u.Value, c.tail("script-reference", ""))})
		}
	}
	groups := map[uint32]bool{}
	for _, u := range c.m.Units {
		groups[u.GroupID] = true
	}
	for _, family := range []struct {
		kind  ui.RecordKind
		nodes []alm.ScriptNode
	}{{ui.KindAction, c.script.Actions}, {ui.KindCondition, c.script.Conditions}} {
		for i, n := range family.nodes {
			for p, tag := range n.Type {
				if tag == 3 && !mapload.LateReference(c.model.Profile(), uint32(tag), n.Value[p]) && rosterSlotError(c.m, n.Value[p]) != nil {
					out = append(out, mapHit{Kind: family.kind, Index: i,
						Text: fmt.Sprintf("%s %d (opcode %#x) parameter %d names player %d, which the map does not hold%s", strings.ToLower(family.kind.String()), n.ID, n.Opcode, p, n.Value[p], c.tail("script-reference", ""))})
				}
				// A reserved value names a set of the party or a player, not a unit group.
				if tag == scriptGroupParam && n.Value[p] != 0 && !groups[n.Value[p]] && !c.model.Profile().ReservedGroup(n.Value[p]) && !mapload.LateReference(c.model.Profile(), uint32(tag), n.Value[p]) {
					out = append(out, mapHit{Kind: family.kind, Index: i,
						Text: fmt.Sprintf("%s %d (opcode %#x) names group %d, which no unit holds%s", strings.ToLower(family.kind.String()), n.ID, n.Opcode, n.Value[p], c.tail("script-reference", ""))})
				}
			}
		}
	}
	return out
}

// rosterSlotError is why owner is not a slot of the map's roster, or nil. A map
// without a type-5 record plays with one synthesised side (ALM-REQ-056).
func rosterSlotError(m *alm.Map, owner uint32) error {
	slots := mapload.RosterSlots(m)
	if owner < 1 || int(owner) > slots {
		return fmt.Errorf("owner slot %d is not in the map's roster of %d", owner, slots)
	}
	return nil
}

func (c *mapCheck) unitOwner() []mapHit {
	var out []mapHit
	for i, u := range c.m.Units {
		if err := rosterSlotError(c.m, u.Owner); err != nil {
			out = append(out, mapHit{Kind: ui.KindUnit, Index: i, Cell: unitCell(u), HasCell: true, Text: "the unit's " + err.Error() + strings.ReplaceAll(c.tail("unit-owner", "; the mission does not place it"), "{unit}", fmt.Sprint(u.UnitID))})
		}
	}
	return out
}

func (c *mapCheck) ownerSlot() []mapHit {
	var out []mapHit
	for i, o := range c.m.Objects {
		if err := rosterSlotError(c.m, o.Field0E&0xffff); err != nil {
			out = append(out, mapHit{Kind: ui.KindStructure, Index: i, Cell: image.Pt(int(o.X>>8), int(o.Y>>8)), HasCell: true, Text: "the structure's " + err.Error() + c.tail("owner-slot", "")})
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
			if err := c.x.checkItem(int64(e.ItemCode())); err != nil {
				h := mapHit{Kind: lootKind(r), Index: i, Text: fmt.Sprintf("element %d: %v", n, err)}
				if r.Ground() {
					h.Cell, h.HasCell = image.Pt(int(r.CellX()), int(r.CellY())), true
				}
				out = append(out, h)
			}
		}
	}
	return out
}

func (c *mapCheck) structureKind() []mapHit {
	row := rowFor(c.model)
	if !row.hasKindTable(c.x) {
		return nil
	}
	var out []mapHit
	for i, o := range c.m.Objects {
		if err := row.checkStructureKind(c.x, int64(byte(o.Kind))); err != nil {
			out = append(out, mapHit{Kind: ui.KindStructure, Index: i, Cell: image.Pt(int(o.X>>8), int(o.Y>>8)), HasCell: true, Text: err.Error()})
		}
	}
	return out
}

// builtWorld is the world the mission build makes from the map alone, made once.
func (c *mapCheck) builtWorld() *sim.World {
	if !c.worldRan {
		c.worldRan = true
		if w, err := mapload.FromALMWith(c.m, c.x.table, mapload.DifficultyNormal); err == nil {
			c.world = w
		}
	}
	return c.world
}

func (c *mapCheck) unitTerrain() []mapHit {
	if c.x.table == nil || len(c.m.Units) == 0 {
		return nil
	}
	w := c.builtWorld()
	if w == nil {
		return nil
	}
	if c.plane == nil {
		c.plane = mapload.Passability(c.m)
	}
	ents := w.Entities()
	var out []mapHit
	for i, u := range c.m.Units {
		cell := unitCell(u)
		if i >= len(ents) || !c.inside(cell) || len(c.plane) != c.width()*c.height() {
			continue
		}
		// A unit in the band is tested at the nearest inner cell where the
		// game moves it.
		tested, moved := cell, false
		if play := mapload.Playable(c.m); c.outcome("unit-terrain").Clamp && !play.Empty() && admissionFor(c.model, ui.KindUnit, admitCheck).verdict(c.m, cell) == cellInRing {
			tested, moved = image.Pt(min(max(cell.X, play.Min.X), play.Max.X-1), min(max(cell.Y, play.Min.Y), play.Max.Y-1)), true
		}
		if ents[i].Domain.BlockedBy(c.plane[tested.Y*c.width()+tested.X]) {
			if moved {
				out = append(out, mapHit{Kind: ui.KindUnit, Index: i, Cell: cell, HasCell: true,
					Text: fmt.Sprintf(c.outcome("unit-terrain").Note, cell.X, cell.Y, tested.X, tested.Y)})
				continue
			}
			text := fmt.Sprintf("the unit stands on cell %d,%d, which its movement class cannot enter", cell.X, cell.Y)
			if admissionOf(ui.KindUnit, admitCheck).verdict(c.m, cell) == cellInRing {
				text += "; the cell is in the border ring, and the game removes a unit placed there when the mission loads"
			}
			out = append(out, mapHit{Kind: ui.KindUnit, Index: i, Cell: cell, HasCell: true, Text: text})
		}
	}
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
			out = append(out, mapHit{Kind: ui.KindStructure, Index: i, Cell: image.Pt(int(o.X>>8), int(o.Y>>8)), HasCell: true,
				Text: fmt.Sprintf("the structure's footprint takes %d cells an earlier structure took%s", refused-prev, c.tail("structure-overlap", ""))})
		}
		prev = refused
	}
	return out
}

func (c *mapCheck) sackDuplicate() []mapHit {
	seen := map[image.Point]int{}
	var out []mapHit
	for i, r := range c.loot.Records {
		if !r.Ground() {
			continue
		}
		cell := image.Pt(int(r.CellX()), int(r.CellY()))
		if !c.inside(cell) {
			continue
		}
		if first, ok := seen[cell]; ok {
			out = append(out, mapHit{Kind: ui.KindSack, Index: i, Cell: cell, HasCell: true,
				Text: fmt.Sprintf("the sack shares cell %d,%d with sack %d; the world merges them into one", cell.X, cell.Y, first)})
			continue
		}
		seen[cell] = i
	}
	return out
}

func (c *mapCheck) dropCell() []mapHit {
	cells := mapload.DropCells(c.m)
	if c.plane == nil {
		c.plane = mapload.Passability(c.m)
	}
	out := c.fallbackDrop(cells)
	if len(cells) == 0 {
		return out
	}
	var nodes []int
	for i, n := range c.script.Actions {
		if n.Opcode == dropActionOpcode {
			nodes = append(nodes, i)
		}
	}
	for k, d := range cells {
		cell := image.Pt(int(d.X), int(d.Y))
		text := ""
		switch {
		case !c.inside(cell):
			text = fmt.Sprintf("the drop cell %d,%d lies outside the %dx%d map", cell.X, cell.Y, c.width(), c.height())
		case len(c.plane) == c.width()*c.height() && sim.DomainGround.BlockedBy(c.plane[cell.Y*c.width()+cell.X]):
			text = fmt.Sprintf("the drop cell %d,%d is a cell the party cannot stand on", cell.X, cell.Y)
		default:
			continue
		}
		h := mapHit{Kind: ui.KindAction, Index: -1, Cell: cell, HasCell: true, Text: text}
		if len(nodes) == len(cells) {
			h.Index = nodes[k]
		} else {
			h.Kind = ""
		}
		out = append(out, h)
	}
	return out
}

// fallbackDrop (DIV-3212) answers the finding for a map whose drop cells give the party no
// cell, or only some (the start picks one at random): the start then draws one cell from the fallback square on each axis
// (MISSION-DROP-002), and the finding counts the cells of that square the party
// cannot stand on, outside the map or blocked. A map with no drop cell at all
// has no start point and is always named.
func (c *mapCheck) fallbackDrop(cells []mapload.Cell) []mapHit {
	zero := 0
	for _, d := range cells {
		if d.X == 0 || d.Y == 0 {
			zero++
		}
	}
	if zero == 0 && len(cells) > 0 {
		return nil
	}
	low, high := mapload.FallbackDropRange()
	lost, total := 0, 0
	for y := low; y <= high; y++ {
		for x := low; x <= high; x++ {
			total++
			cell := image.Pt(int(x), int(y))
			if !c.inside(cell) || len(c.plane) == c.width()*c.height() && sim.DomainGround.BlockedBy(c.plane[cell.Y*c.width()+cell.X]) {
				lost++
			}
		}
	}
	if len(cells) == 0 {
		text := fmt.Sprintf("the map has no start point: the party lands on a random cell of %d to %d on each axis", low, high)
		if lost > 0 {
			text += fmt.Sprintf(", and %d of its %d cells are outside the %dx%d map or blocked", lost, total, c.width(), c.height())
		}
		return []mapHit{{Text: text}}
	}
	if lost == 0 {
		return nil
	}
	if zero > 0 && zero < len(cells) {
		return []mapHit{{Text: fmt.Sprintf("%d of the map's %d drop cells have a zero coordinate; the start picks one drop cell at random, and such a pick sends the party to a random cell of %d to %d on each axis: %d of its %d cells are outside the %dx%d map or blocked",
			zero, len(cells), low, high, lost, total, c.width(), c.height())}}
	}
	return []mapHit{{Text: fmt.Sprintf("no drop cell of the map is usable, and the party lands on a random cell of %d to %d on each axis: %d of its %d cells are outside the %dx%d map or blocked",
		low, high, lost, total, c.width(), c.height())}}
}

// dropActionOpcode is the script action whose first two values are a drop cell.
const dropActionOpcode = 0x10002

// stockOwnerRef is one record that can own a stock: its id and the finding
// that points at it.
type stockOwnerRef struct {
	id  uint32
	hit mapHit
}

// stockLink is the one check of how a stock reaches its owner, read from the
// format's row: the owner kind, the stock kind and, when the owner carries a
// 1-based link word, where it sits. A linked owner is checked by its link and
// each stock by the count of owners that carry its id; an unlinked owner is
// found by id, and a stock entry that no owner carries, or that repeats an
// earlier entry's id, is the game's ignored entry (R2-ENGINE-2110).
func (c *mapCheck) stockLink() []mapHit {
	row := rowFor(c.model)
	var owners []stockOwnerRef
	var entries []uint32
	if row.stockOwner == ui.KindUnit {
		for i, u := range c.m.Units {
			owners = append(owners, stockOwnerRef{id: uint32(u.UnitID),
				hit: mapHit{Kind: ui.KindUnit, Index: i, Cell: unitCell(u), HasCell: true}})
		}
		for _, r := range c.loot.Records {
			entries = append(entries, r.Owner)
		}
	} else {
		for _, o := range c.m.Objects {
			if alm.IsShopKind(uint32(byte(o.Kind))) {
				owners = append(owners, stockOwnerRef{id: alm.ShopStockID(o.Field12)})
			}
		}
		stocks, _ := c.m.ShopStocks()
		for _, s := range stocks {
			entries = append(entries, s.ID)
		}
	}
	counts := make(map[uint32]int, len(owners))
	for _, o := range owners {
		counts[o.id]++
	}
	var out []mapHit
	if row.stockLinkAt > 0 {
		for i, o := range owners {
			rec, err := c.model.Record(mapedit.KindUnit, i)
			if err != nil || len(rec) < row.stockLinkAt+4 {
				continue
			}
			link := int(binary.LittleEndian.Uint32(rec[row.stockLinkAt:]))
			if link == 0 {
				continue
			}
			hit := o.hit
			switch {
			case link > len(c.loot.Records):
				hit.Text = fmt.Sprintf("the unit's stock link %d names no type-8 record of the %d the map holds", link, len(c.loot.Records))
			case c.loot.Records[link-1].Owner != o.id:
				hit.Text = fmt.Sprintf("the unit's stock link %d names type-8 record %d, which belongs to unit id %d and not to this unit (id %d)",
					link, link-1, c.loot.Records[link-1].Owner, o.id)
			default:
				continue
			}
			out = append(out, hit)
		}
	}
	seen := map[uint32]bool{}
	for i, id := range entries {
		text := ""
		switch {
		case row.stockLinkAt > 0:
			if id != 0 && counts[id] != 1 {
				text = fmt.Sprintf("stock owner unit id %d resolves to %d placed units; its inventory has no unique actor", id, counts[id])
			}
		case counts[id] == 0:
			text = fmt.Sprintf("the stock entry names id %d, which no Shop carries; the game ignores the entry and the file keeps it", int32(id))
		case seen[id]:
			text = fmt.Sprintf("the stock entry repeats the id %d of an earlier entry; the game reads the first entry only", int32(id))
		}
		seen[id] = true
		if text != "" {
			out = append(out, mapHit{Kind: row.stockKind, Index: i, Text: text})
		}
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
	rows := s.inspector.report(s.model, s.source, s.currentPages())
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
	b, _ := json.Marshal([]any{s.workspaceImage, p.Files(), tree, fmt.Sprint(p.Err), fmt.Sprint(err)})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

// gate stops an action on a map whose report holds an error. A save passes
// forSave: it is stopped with a question the user may answer with AllowErrors,
// and passes once that is given. The package and the test play pass false:
// the mod loader refuses such a map, so they stay refused and say why.
func (s *mapInspectionEdits) gate(forSave bool) error {
	rows := s.Report()
	if errs, _ := ui.CountFindings(rows); errs > 0 {
		if forSave {
			if s.errorsAllowed {
				return nil
			}
			return &ui.ReportRefusal{Findings: rows, Ask: true}
		}
		return s.loaderRefusal(rows)
	}
	return nil
}

// loaderRefusal is the refusal of an action the game's mod loader would not
// start for a map whose rules report an error.
func (s *mapInspectionEdits) loaderRefusal(rows []ui.InspectionFinding) *ui.ReportRefusal {
	return &ui.ReportRefusal{Findings: rows, Why: words.For(s.inspector.pageLanguage()).Text("editor.package.refused")}
}

// AllowErrors lets the next save write a map the report holds errors for.
func (s *mapInspectionEdits) AllowErrors() { s.errorsAllowed = true }

// SaveNote is what the last save did not write, in the language of the pages.
func (s *mapInspectionEdits) SaveNote() string { return s.saveNote }

// modMessageText reports messages whose page source has no eventNN.txt.
// The reserved number 255 is the lost-mission panel and takes no page.
func (c *mapCheck) modMessageText() []mapHit {
	if c.pages == nil {
		return nil
	}
	return append(c.modMissingPages(c.pages), c.modDroppedCharacters(c.pages)...)
}

// modDroppedCharacters names, once per file, a character of a UTF-8 file in the
// entry's texts folder that the running base cannot show after the plain-form
// table of the mod text encoder.
func (c *mapCheck) modDroppedCharacters(p *mod.MissionPages) []mapHit {
	if c.x.archives == nil || c.x.archives.Containers == nil {
		return nil
	}
	selector := LanguageSelector(c.x.archives.Containers)
	names := make([]string, 0, len(p.Pages))
	for name := range p.Pages {
		names = append(names, name)
	}
	slices.Sort(names)
	// A row with no texts folder holds its pages beside its map.
	folder := cmp.Or(p.Entry.Texts, mod.MissionPlace{Map: p.Entry.Map}.Pages(""))
	var out []mapHit
	for _, name := range names {
		if r, dropped := ModTextDropped(p.Pages[name].Bytes, selector); dropped {
			out = append(out, mapHit{Text: fmt.Sprintf("mod %q: %s/%s holds the character %q (U+%04X), which this base cannot show; it is dropped from the page", p.ID, folder, name, r, r)})
		}
	}
	return out
}

// modMissingPages is the message-number half of the rule.
func (c *mapCheck) modMissingPages(p *mod.MissionPages) []mapHit {
	if c.scriptErr != nil {
		return nil
	}
	_, report, err := tableFiles(c.x.table).compileScript(c.m, campaignScriptRefs(c.m, c.x.table, nil, sourceMission(c.source)))
	if err != nil {
		return nil
	}
	seen := map[int32]bool{}
	var out []mapHit
	for _, r := range report.Raises {
		if _, interactive := mapload.InteractiveIndex(r.Event); interactive || r.Event <= 0 || r.Event == ReservedMessageNumber || seen[r.Event] {
			continue
		}
		seen[r.Event] = true
		name := fmt.Sprintf("event%02d.txt", r.Event)
		if _, ok := p.Pages[name]; ok {
			continue
		}
		if p.Entry.Kind == mod.MissionReplace && c.x.archives != nil && c.x.archives.Containers != nil {
			if _, shipped := ReadEventText(c.x.archives.Containers, p.Entry.Number, int(r.Event)); shipped {
				continue
			}
		}
		format := words.For(c.x.pageLanguage()).Text("editor.pages.missing")
		if p.Entry.Mod != "" {
			format = words.For(c.x.pageLanguage()).Text("editor.pages.missing-mod")
		}
		out = append(out, mapHit{Text: fmt.Sprintf(format, r.Event, p.ID, name)})
	}
	return out
}
