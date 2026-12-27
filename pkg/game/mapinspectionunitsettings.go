package game

import (
	"againrom/pkg/mapedit"
	"bytes"
	"fmt"
	"maps"
	"reflect"
	"strconv"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

type inspectionUnitViews struct {
	model    *mapedit.Editor
	actual   []unitSheet
	entities []ui.MapEntity
	pictures map[uint32]*ui.InspectionUnitPreview
	// names is the names page the entities were drawn under; kindNames is
	// each unit's name without its authored one.
	names     map[uint16]string
	kindNames map[int]string
	// dolls are the open mod's dolls the pictures were composed with.
	dolls []mod.Doll
	// source is the model bytes the world was built from.
	source   []byte
	world    *mapWorld
	worldMap *alm.Map
}

func (c *inspectionUnitViews) forSource(model *mapedit.Editor) {
	if b := model.Bytes(); !bytes.Equal(c.source, b) {
		c.source, c.world, c.worldMap = b, nil, nil
	}
}

func (s *mapInspectionEdits) unitViewCache() *inspectionUnitViews {
	names := s.ownNames(namedUnit)
	if s.unitViews == nil || s.unitViews.model != s.model || !maps.Equal(s.unitViews.names, names) {
		s.unitViews = &inspectionUnitViews{model: s.model, names: names}
	}
	return s.unitViews
}

func (s *mapInspectionEdits) unitViewSheets() []unitSheet {
	c := s.unitViewCache()
	if c.actual != nil {
		return c.actual
	}
	m, err := s.model.Map()
	if err != nil {
		return nil
	}
	c.actual, _ = unitSheets(m, s.inspector.table)
	return c.actual
}

// unitWorld opens the model's map as the game would and fills c with each
// unit's drawn entity under the names page and its name without it, once for
// each state of the map's bytes.
func (s *mapInspectionEdits) unitWorld(c *inspectionUnitViews) (*mapWorld, *alm.Map, error) {
	c.forSource(s.model)
	if c.world != nil {
		return c.world, c.worldMap, nil
	}
	m, err := s.model.Map()
	if err != nil {
		return nil, nil, err
	}
	v, err := s.inspector.bareViewer(m)
	if err != nil {
		return nil, nil, err
	}
	started, err := startInspection(m, s.inspector.editorNameTable(s.inspector.table), inspectionRow{route: inspectViewed, units: s.inspector.editorUnits(s.inspector.units), viewer: v})
	if err != nil {
		return nil, nil, err
	}
	mw := started.view
	mw.authoredNames[namedUnit] = c.names
	c.entities = mw.projectEntities(drawForEditor)
	// The same builder without the names page is the name an empty field
	// leaves the unit.
	mw.authoredNames, c.kindNames = placedNames{}, make(map[int]string, len(c.entities))
	for _, entity := range c.entities {
		c.kindNames[int(entity.ID)] = mw.shownName(sim.EntityID(entity.ID))
	}
	c.world, c.worldMap = mw, m
	return mw, m, nil
}

// editorNameTable is table with its table-row NPC names decoded to UTF-8: the
// editor draws a placed person's name from them and hands ui UTF-8 only.
func (x *MapInspector) editorNameTable(table *mapload.Table) *mapload.Table {
	if table == nil || len(table.NPCNames) == 0 {
		return table
	}
	copied := *table
	copied.NPCNames = make([]string, len(table.NPCNames))
	for i, name := range table.NPCNames {
		copied.NPCNames[i] = x.fontUTF8(name)
	}
	return &copied
}

// editorUnits is units with each class title decoded to UTF-8: the editor
// draws a unit's class name and hands ui UTF-8 only.
func (x *MapInspector) editorUnits(units *terrain.UnitSet) *terrain.UnitSet {
	if units == nil {
		return nil
	}
	copied := *units
	if units.Classes != nil {
		copied.Classes = make(map[int32]*terrain.UnitClass, len(units.Classes))
		for id, c := range units.Classes {
			if c == nil {
				copied.Classes[id] = nil
				continue
			}
			class := *c
			class.Name = x.fontUTF8(class.Name)
			copied.Classes[id] = &class
		}
	}
	return &copied
}

func (s *mapInspectionEdits) UnitSettings(index int, values []ui.InspectionFieldValue) (_ ui.MapEntity, _ []ui.InspectionField, _ *ui.InspectionUnitPreview, said error) {
	defer s.worded(&said)
	trial := *s
	if len(values) > 0 {
		trial.model = s.model.Clone()
		trial.batch = trial.model
		trial.stage = &workspaceStage{root: s}
		if _, err := trial.SetFields(ui.KindUnit, index, values); err != nil {
			return ui.MapEntity{}, nil, nil, err
		}
		if trial.stage.next != nil {
			trial.workspace = trial.stage.next
		}
		trial.stage = nil
	}
	c := trial.unitViewCache()
	if dolls := trial.inspector.modDollList(trial.workspace); !reflect.DeepEqual(c.dolls, dolls) {
		c.pictures, c.dolls = nil, dolls
	}
	if c.entities != nil {
		if index >= 0 && index < len(c.entities) {
			entity := c.entities[index]
			entity.Knowledge, entity.KnowledgeKnown = 7, true
			if pic, known := c.pictures[entity.ID]; known {
				return entity, trial.Fields(ui.KindUnit, index), pic, nil
			}
		}
	}
	mw, m, err := trial.unitWorld(c)
	if err != nil {
		return ui.MapEntity{}, nil, nil, err
	}
	if c.pictures == nil {
		c.pictures = make(map[uint32]*ui.InspectionUnitPreview)
	}
	for _, entity := range c.entities {
		if int(entity.ID) != index {
			continue
		}
		id := sim.EntityID(entity.ID)
		c.pictures[entity.ID] = nil
		_, face, authored := mapload.AuthoredFace(m.Units[index], s.inspector.table)
		// A face no doll answers has no picture; the card names it.
		if fig, ok := mw.figures[id]; ok && !(authored && trial.faceLost(fig.Dir, face)) {
			r := speakerResolver{src: trial.figureArt(), figure: &fig, equipment: mw.equipmentOf(id), layers: figureLayersFor(mw.activeLayers(id), s.inspector.table),
				npcFaces: speakerFaces(s.inspector.table)}
			speaker := -1
			if id, _ := mapload.Identify(m.Units[index], s.inspector.table); id.Kind == mapload.UnitNamed {
				speaker = int(id.NPC)
			}
			if pic, _, _ := r.SpeakerFace(speaker); pic != nil {
				c.pictures[entity.ID] = &ui.InspectionUnitPreview{Doll: pic}
			}
		}
	}
	if len(values) == 0 {
		s.unitViews = c
	}
	for _, entity := range c.entities {
		if int(entity.ID) == index {
			entity.Knowledge, entity.KnowledgeKnown = 7, true
			return entity, trial.Fields(ui.KindUnit, index), c.pictures[entity.ID], nil
		}
	}
	return ui.MapEntity{}, nil, nil, fmt.Errorf("unit %d has no actor", index)
}

// describe fills the unit popup's view of field row: an identity field's
// meaning; an override field's group, its stored "inherit" value and the
// value the game uses while it inherits; the equipment flag's two choices.
func (u *unitTemplateView) describe(row *ui.InspectionField) {
	if u == nil {
		return
	}
	x := u.s.inspector
	if row.Key == "face" || row.Key == "sex" {
		row.Group = x.word("editor.unit.look")
		row.Meaning = x.word("editor.unit.look.note")
		return
	}
	if row.Key == "gear" {
		row.Group = x.word("editor.unit.group.equipment")
		row.Choices = []ui.InspectionChoice{x.wordChoice(0, "editor.unit.meaning.gear"), x.wordChoice(1, "editor.unit.meaning.skipgear")}
		return
	}
	if row.Key == "facing" {
		row.Meaning = x.word("editor.unit.facing.note")
		return
	}
	if row.Key == "noloot" {
		row.Choices = []ui.InspectionChoice{x.wordChoice(0, "editor.unit.meaning.loot"), x.wordChoice(1, "editor.unit.meaning.noloot")}
		row.Meaning = x.word("editor.unit.loot.note")
		return
	}
	if group := overrideGroup(x, row.Key); group != "" {
		row.Group, row.Inherit, row.Absent = group, true, overrideAbsent(row.Key)
	}
	row.Meaning = u.meaning(row.Key, row.Value)
	if row.Inherit && row.Value == row.Absent && u.actualValues() {
		actual, _ := overrideTemplate(u.actual, row.Key)
		row.Inherited = strconv.FormatInt(actual, 10)
	}
}

// actualValues builds the placement's in-game values once; false when the
// tables cannot build them.
func (u *unitTemplateView) actualValues() bool {
	if !u.actualBuilt {
		u.actualBuilt = true
		if sheets := u.s.unitViewSheets(); u.index < len(sheets) {
			u.actual, u.actualOK = sheets[u.index].Values, true
		}
	}
	return u.actualOK
}

func (u *unitTemplateView) meaning(key string, value int64) string {
	if u == nil {
		return ""
	}
	x := u.s.inspector
	switch key {
	case "owner":
		return fmt.Sprintf(x.word("editor.unit.meaning.owner"), value)
	case "class":
		return fmt.Sprintf(x.word("editor.unit.meaning.classkey"), value)
	case "tier":
		return fmt.Sprintf(x.word("editor.unit.meaning.tier"), value)
	case "definition":
		switch mapload.Resolve(u.m.Units[u.index], x.table).Arm {
		case mapload.ArmUnits:
			return x.word("editor.unit.meaning.unitdefinition")
		case mapload.ArmNPC:
			return fmt.Sprintf(x.word("editor.unit.meaning.npcdefinition"), u.m.Units[u.index].ClassSubID)
		}
		if value == 0 || value == 0xcdcdcdcd {
			return x.word("editor.unit.meaning.class")
		}
		return fmt.Sprintf(x.word("editor.unit.meaning.definition"), value)
	case "group":
		return fmt.Sprintf(x.word("editor.unit.meaning.group"), value)
	}
	if _, ok := overrideTemplate(unitValues{}, key); !ok || x.table == nil || value == overrideAbsent(key) || !u.actualValues() {
		return ""
	}
	// A set value carries a line only where the game does not show it as
	// typed: the derivation can leave another value, and a person holds some
	// values only until a derive.
	actual, _ := overrideTemplate(u.actual, key)
	if actual != value {
		return fmt.Sprintf(x.word("editor.unit.meaning.result"), actual)
	}
	if r := mapload.Resolve(u.m.Units[u.index], x.table); r.Found() && r.Arm != mapload.ArmUnits && endsAtDerive(key) {
		return x.word("editor.unit.meaning.untilrecount")
	}
	return ""
}

// endsAtDerive reports whether a person's next derive replaces the map's value
// of key (UNIT-321).
func endsAtDerive(key string) bool {
	return key == "defence" || key == "absorption" || strings.HasPrefix(key, "skill.") || strings.HasPrefix(key, "protection.")
}

var _ ui.InspectionUnitSettings = (*mapInspectionEdits)(nil)
