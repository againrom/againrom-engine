package game

import (
	"fmt"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// overrideKeys are the unit popup's override fields in window order: the
// record's override block, which the spawner stores after the constructor
// (UNIT-PLACE-034), and Againrom's maximum health (DIV-4945) and maximum mana
// (DIV-5150). Health, mana and maximum mana are absent at -1, every other at 0.
var overrideKeys = []string{"hp", "hpmax", "mana", "manamax", "body", "mind", "spirit", "reaction", "defence", "absorption",
	"speed", "sight", "skill.blade", "skill.axe", "skill.bludgeon", "skill.pike", "skill.shooting",
	"protection.fire", "protection.water", "protection.air", "protection.earth", "protection.astral"}

// overrideGroup is the unit popup group key shows under; "" for a key that
// is no override.
func overrideGroup(x *MapInspector, key string) string {
	switch {
	case key == "hp" || key == "hpmax" || key == "mana" || key == "manamax":
		return x.word("editor.unit.group.vitals")
	case key == "body" || key == "mind" || key == "spirit" || key == "reaction":
		return x.word("editor.unit.group.attributes")
	case key == "defence" || key == "absorption":
		return x.word("editor.unit.group.defence")
	case key == "speed" || key == "sight":
		return x.word("editor.unit.group.motion")
	case strings.HasPrefix(key, "skill."):
		return x.word("editor.unit.group.skills")
	case strings.HasPrefix(key, "protection."):
		return x.word("editor.unit.group.protections")
	}
	return ""
}

// overrideAbsent is the value that leaves key's template value standing.
func overrideAbsent(key string) int64 {
	return firstOverrides.absent[key]
}

// overrideTemplate is the value the template actor v holds for key.
func overrideTemplate(v unitValues, key string) (int64, bool) {
	stats := map[string]int32{"hp": v.HP, "hpmax": v.MaxHP, "mana": v.Mana, "manamax": v.MaxMana, "body": v.Body, "mind": v.Mind, "spirit": v.Spirit,
		"reaction": v.Reaction, "defence": v.Defence, "absorption": v.Absorption, "speed": v.Speed, "sight": v.Sight}
	for i, name := range []string{"blade", "axe", "bludgeon", "pike", "shooting"} {
		stats["skill."+name] = v.Skill[i+1]
	}
	for i, name := range []string{"fire", "water", "air", "earth", "astral"} {
		stats["protection."+name] = v.Protection[i]
	}
	n, ok := stats[key]
	return int64(n), ok
}

// overrideName is key's name in the install language.
func (x *MapInspector) overrideName(key string) string {
	switch key {
	case "hp":
		return x.word("editor.unit.override.hp")
	case "hpmax":
		return x.word("editor.unit.override.hpmax")
	case "mana":
		return x.word("editor.unit.override.mana")
	case "manamax":
		return x.word("editor.unit.override.manamax")
	case "body":
		return x.word("editor.unit.override.body")
	case "mind":
		return x.word("editor.unit.override.mind")
	case "spirit":
		return x.word("editor.unit.override.spirit")
	case "reaction":
		return x.word("editor.unit.override.reaction")
	case "defence":
		return x.word("editor.unit.override.defence")
	case "absorption":
		return x.word("editor.unit.override.absorption")
	case "skill.blade":
		return x.word("editor.unit.override.skill.blade")
	case "skill.axe":
		return x.word("editor.unit.override.skill.axe")
	case "skill.bludgeon":
		return x.word("editor.unit.override.skill.bludgeon")
	case "skill.pike":
		return x.word("editor.unit.override.skill.pike")
	case "skill.shooting":
		return x.word("editor.unit.override.skill.shooting")
	case "protection.fire":
		return x.word("editor.unit.override.protection.fire")
	case "protection.water":
		return x.word("editor.unit.override.protection.water")
	case "protection.air":
		return x.word("editor.unit.override.protection.air")
	case "protection.earth":
		return x.word("editor.unit.override.protection.earth")
	case "protection.astral":
		return x.word("editor.unit.override.protection.astral")
	case "speed":
		return x.word("editor.unit.override.speed")
	case "sight":
		return x.word("editor.unit.override.sight")
	case "gear":
		return x.word("editor.unit.override.gear")
	}
	return key
}

// hasTail reports that placement u stores anything after its constructor.
func hasTail(u alm.Unit) bool {
	return u.HasCurrentHP || u.Tail.SkipGear || u.Tail != (alm.UnitTail{Mana: u.Tail.Mana})
}

// gearOffered reports that the Human constructor reads u's flag bit 7: the
// type-key and definition-id arms (ALM-FLAGPATH-109).
func gearOffered(u alm.Unit, t *mapload.Table) bool {
	if t == nil {
		return false
	}
	r := mapload.Resolve(u, t)
	return r.Found() && (r.Arm == mapload.ArmHumansByType || r.Arm == mapload.ArmServerID)
}

// templateSheets are m's placements as their templates spawn them: each
// placement without its override block, at Normal difficulty.
func templateSheets(m *alm.Map, t *mapload.Table) ([]unitSheet, error) {
	bare := *m
	bare.Units = make([]alm.Unit, len(m.Units))
	for i, u := range m.Units {
		bare.Units[i] = u.WithoutTail()
	}
	return unitSheets(&bare, t)
}

// unitTemplateView is placement index's view for the popup's fields; its
// in-game sheet is built on the first field that needs it.
type unitTemplateView struct {
	actualBuilt, actualOK bool
	actual                unitValues
	s                     *mapInspectionEdits
	m                     *alm.Map
	model                 *mapedit.Editor
	index                 int
}

// unitTemplate is the field view of record index of kind k; nil for a
// record that is no unit.
func (s *mapInspectionEdits) unitTemplate(k mapedit.Kind, index int, models ...*mapedit.Editor) *unitTemplateView {
	if k != mapedit.KindUnit {
		return nil
	}
	model := s.model
	if len(models) > 0 {
		model = models[0]
	}
	m, err := model.Map()
	if err != nil || index < 0 || index >= len(m.Units) {
		return nil
	}
	return &unitTemplateView{s: s, m: m, model: model, index: index}
}

type stockPlacement int

const (
	stockHuman stockPlacement = iota
	stockUnavailable
	stockOther
)

var humanStockRefusals = map[stockPlacement]string{
	stockUnavailable: "editor.err.humanplacement",
	stockOther:       "editor.err.humanrows",
}

func (u *unitTemplateView) stockPlacement() stockPlacement {
	if u == nil || u.model == nil || u.s == nil || u.m == nil || u.index < 0 || u.index >= len(u.m.AuthoredUnits) {
		return stockUnavailable
	}
	t := u.s.inspector.table
	r := mapload.Resolve(u.m.AuthoredUnits[u.index], t)
	if !t.ClassPlacementFields() || !r.Found() || r.Arm == mapload.ArmUnits {
		return stockOther
	}
	return stockHuman
}

func (u *unitTemplateView) stock() (int, error) {
	if word := humanStockRefusals[u.stockPlacement()]; word != "" {
		return -1, wordErr(word)
	}
	return u.model.UnitStock(u.index)
}

// unitKeyFields are the unit record's map keys the identity field writes:
// the class and secondary keys, the definition id and the npc flag. On a
// class-key table no other edit writes them.
var unitKeyFields = map[string]bool{"class": true, "tier": true, "definition": true, "npc": true, "npcflag": true}

// label is the unit popup's label for field f. offered is false for a field
// the placement does not take, and for the unit's map keys, which the
// identity field writes.
func (u *unitTemplateView) label(f mapedit.Field) (label string, offered bool) {
	if u == nil {
		return "", true
	}
	if u.s.row().identityKeys[f.Key] {
		return "", false
	}
	x := u.s.inspector
	switch f.Key {
	case "owner":
		return x.word("editor.unit.field.owner"), true
	case "group":
		return x.word("editor.unit.field.group"), true
	case "face":
		return x.word("editor.unit.field.face"), x.table.ClassPlacementFields() && gearOffered(u.m.Units[u.index], x.table)
	case "sex":
		return x.word("editor.unit.field.sex"), x.table.ClassPlacementFields() && gearOffered(u.m.Units[u.index], x.table)
	case "facing":
		return x.word("editor.unit.field.facing"), true
	case "noloot":
		return x.word("editor.unit.field.loot"), true
	}
	if f.Check == mapedit.CheckUnitGear {
		return x.overrideName(f.Key), gearOffered(u.m.Units[u.index], x.table)
	}
	if _, ok := overrideTemplate(unitValues{}, f.Key); !ok {
		return "", true
	}
	return x.overrideName(f.Key), true
}

// gearError refuses flag bit 7 on a placement whose constructor does not
// read it.
func (x *MapInspector) gearError(u alm.Unit) error {
	if gearOffered(u, x.table) {
		return nil
	}
	return wordErr("editor.err.bit7", mapload.Resolve(u, x.table).Arm)
}

// overrideLines are the unit popup's map-override section for placement i
// of model: each present override beside its template value, then how a
// field clears. template is the placement's template sheet.
func (x *MapInspector) overrideLines(model *mapedit.Editor, i int, template unitSheet) []ui.InspectionLine {
	enc := x.inspectionUTF8
	out := []ui.InspectionLine{{Text: enc(x.word("editor.unit.overrides")), Role: "heading"}}
	var set []string
	rows := rowFor(model).overrides
	for _, key := range rows.keys {
		v, err := model.FieldValue(mapedit.KindUnit, i, key)
		if err != nil || v == rows.absent[key] {
			continue
		}
		was, _ := overrideTemplate(template.Values, key)
		set = append(set, fmt.Sprintf(x.word("editor.unit.override.item"), x.overrideName(key), v, was))
	}
	if len(set) == 0 {
		set = append(set, x.word("editor.unit.override.none"))
	}
	out = append(out, ui.InspectionLine{Text: enc(strings.Join(set, ", "))})
	if v, err := model.FieldValue(mapedit.KindUnit, i, "gear"); err == nil && v != 0 {
		out = append(out, ui.InspectionLine{Text: enc(x.word("editor.unit.override.skipped"))})
	}
	out = append(out, ui.InspectionLine{Text: enc(x.word(rows.noteWord))})
	return out
}

// overrideSet is a format's unit override rows: the record fields that
// replace a value of the unit's definition, the value of each that leaves the
// definition's standing, and the word of the closing note.
type overrideSet struct {
	keys     []string
	absent   map[string]int64
	noteWord string
}

// firstOverrides are the first game's rows: the whole override block.
var firstOverrides = &overrideSet{keys: overrideKeys, absent: map[string]int64{"hp": -1, "mana": -1, "manamax": -1}, noteWord: "editor.unit.override.note"}

// secondOverrides are the second game's: the health and maximum health words
// of the type-6 record, each -1 when absent (R2-ENGINE-2153).
var secondOverrides = &overrideSet{keys: []string{"hp", "hpmax"}, absent: map[string]int64{"hp": -1, "hpmax": -1},
	noteWord: "editor.second.unit.override.note"}
