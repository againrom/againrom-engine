package game

import (
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// unitOverride is one override field of the unit popup: its key, whose name
// is the word editor.unit.override.<key>, the word editor.unit.group.<group>
// it shows under, and the value the template actor holds for it.
type unitOverride struct {
	key, group string
	template   func(v *unitValues) int32
}

// unitOverrides are the override fields in window order: the record's
// override block, which the spawner stores after the constructor
// (UNIT-PLACE-034), and Againrom's maximum health (DIV-4945) and maximum mana
// (DIV-5150). Health, mana and maximum mana are absent at -1, every other at 0.
var unitOverrides = []unitOverride{
	{"hp", "vitals", func(v *unitValues) int32 { return v.HP }},
	{"hpmax", "vitals", func(v *unitValues) int32 { return v.MaxHP }},
	{"mana", "vitals", func(v *unitValues) int32 { return v.Mana }},
	{"manamax", "vitals", func(v *unitValues) int32 { return v.MaxMana }},
	{"body", "attributes", func(v *unitValues) int32 { return v.Body }},
	{"mind", "attributes", func(v *unitValues) int32 { return v.Mind }},
	{"spirit", "attributes", func(v *unitValues) int32 { return v.Spirit }},
	{"reaction", "attributes", func(v *unitValues) int32 { return v.Reaction }},
	{"defence", "defence", func(v *unitValues) int32 { return v.Defence }},
	{"absorption", "defence", func(v *unitValues) int32 { return v.Absorption }},
	{"speed", "motion", func(v *unitValues) int32 { return v.Speed }},
	{"sight", "motion", func(v *unitValues) int32 { return v.Sight }},
	{"skill.blade", "skills", func(v *unitValues) int32 { return v.Skill[1] }},
	{"skill.axe", "skills", func(v *unitValues) int32 { return v.Skill[2] }},
	{"skill.bludgeon", "skills", func(v *unitValues) int32 { return v.Skill[3] }},
	{"skill.pike", "skills", func(v *unitValues) int32 { return v.Skill[4] }},
	{"skill.shooting", "skills", func(v *unitValues) int32 { return v.Skill[5] }},
	{"protection.fire", "protections", func(v *unitValues) int32 { return v.Protection[0] }},
	{"protection.water", "protections", func(v *unitValues) int32 { return v.Protection[1] }},
	{"protection.air", "protections", func(v *unitValues) int32 { return v.Protection[2] }},
	{"protection.earth", "protections", func(v *unitValues) int32 { return v.Protection[3] }},
	{"protection.astral", "protections", func(v *unitValues) int32 { return v.Protection[4] }},
}

// overrideKeys are the keys of unitOverrides.
var overrideKeys = func() (keys []string) {
	for _, o := range unitOverrides {
		keys = append(keys, o.key)
	}
	return keys
}()

// overrideOf is the override field key names; false for a key of none.
func overrideOf(key string) (unitOverride, bool) {
	i := slices.IndexFunc(unitOverrides, func(o unitOverride) bool { return o.key == key })
	if i < 0 {
		return unitOverride{}, false
	}
	return unitOverrides[i], true
}

// overrideGroup is the unit popup group key shows under; "" for a key that
// is no override.
func overrideGroup(x *MapInspector, key string) string {
	if o, ok := overrideOf(key); ok {
		return x.word("editor.unit.group." + o.group)
	}
	return ""
}

// overrideAbsent is the value that leaves key's template value standing.
func overrideAbsent(key string) int64 {
	return firstOverrides.absent[key]
}

// overrideTemplate is the value the template actor v holds for key.
func overrideTemplate(v unitValues, key string) (int64, bool) {
	o, ok := overrideOf(key)
	if !ok {
		return 0, false
	}
	return int64(o.template(&v)), true
}

// overrideName is key's name in the install language.
func (x *MapInspector) overrideName(key string) string {
	if _, ok := overrideOf(key); ok || key == "gear" {
		return x.word("editor.unit.override." + key)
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
	enc := plainText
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
