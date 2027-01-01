package modrt

import (
	"errors"
	"fmt"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"

	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

// scriptValue is what the values that ask their source by field share. They
// hold nothing a script can change.
type scriptValue struct{}

func (scriptValue) Freeze()               {}
func (scriptValue) Truth() starlark.Bool  { return true }
func (scriptValue) Hash() (uint32, error) { return 0, errors.New("unhashable script value") }
func (scriptValue) asksByField()          {}

type fieldValue interface {
	starlark.HasAttrs
	asksByField()
}

// shownName is the answer for a shown name in an event: it differs by language
// and would part two machines of one game.
func shownName(source string) error { return shownNameIn(source, "an event") }

func shownNameIn(source, place string) error {
	what, use := "a "+source, "word"
	switch source {
	case "item", "item effect":
		what = "an " + source
	case "choice", "spell":
	case "stat", "skill", "player":
		use = "id"
	default:
		return nil
	}
	return fmt.Errorf("the name of %s differs by language: use %s in %s", what, use, place)
}

func textValue(s string) starlark.Value {
	if s == "" {
		return starlark.None
	}
	return starlark.String(s)
}

// yes is a flag: 1 or 0 in an event, a truth in a window.
func yes(b, page bool) starlark.Value {
	if page {
		return starlark.Bool(b)
	}
	return flagValue(b)
}

var unitNumbers = map[string]rules.UnitField{
	"max_mana": rules.UnitMaxMana, "tier": rules.UnitTier, "owner": rules.UnitOwner, "x": rules.UnitX, "y": rules.UnitY,
	"defence": rules.UnitDefence, "armor": rules.UnitArmor, "speed": rules.UnitSpeed, "sight": rules.UnitSight,
	"experience": rules.UnitExperience,
}

var unitFlags = map[string]rules.UnitField{
	"hired": rules.UnitHired, "summoned": rules.UnitSummoned, "flying": rules.UnitFlying, "mage": rules.UnitMage,
}

var (
	unitNames = []string{"armor", "defence", "effects", "experience", "flying", "hired", "hp", "id", "kind", "mage", "mana", "max_hp", "max_mana",
		"owner", "pack", "sight", "skills", "speed", "state", "stats", "summoned", "tier", "type", "worn", "x", "y"}
	itemNames  = []string{"count", "effects", "kind", "name", "price", "two_handed", "word", "worn", "weight", "capacity", "free", "damage_min", "damage_max", "to_hit", "defence", "armor", "range", "slot", "wearer", "lines"}
	spellNames = []string{"attack", "cost", "id", "level", "name", "range", "school", "targets", "word"}
	bookNames  = []string{"cost", "id", "level", "name", "range", "school", "word"}
	statNames  = []string{"id", "limit", "name", "value"}
	skillNames = []string{"id", "level", "limit", "name", "school_price"}
)

// unitRecord is a unit in a script. In an event its first numbers are those of
// the moment its function began; every other field asks the source when it is
// read, and a list is made once. page is the source of a window, nil in an
// event.
type unitRecord struct {
	scriptValue
	unit   rules.Unit
	from   rules.UnitSource
	page   modui.Units
	made   *unitLists
	lookup bool
}

type unitLists struct {
	stats, skills, worn, pack, effects starlark.Value
}

// unitFields is u as from has it now.
func unitFields(from rules.UnitSource, u rules.Unit) *unitRecord {
	if from == nil {
		from = noUnits{}
	}
	if now, ok := from.Unit(u.ID); ok {
		u = now
	}
	return &unitRecord{unit: u, from: from}
}

func unitFromValue(v starlark.Value) (rules.Unit, bool) {
	u, ok := v.(*unitRecord)
	if !ok {
		return rules.Unit{}, false
	}
	return u.now(), true
}

func (u *unitRecord) String() string { return fmt.Sprintf("<unit %d>", u.unit.ID) }
func (*unitRecord) Type() string     { return "unit" }

func (*unitRecord) AttrNames() []string { return unitNames }

// Only a party entry starts with just an ID.
func (u *unitRecord) now() rules.Unit {
	if u.lookup {
		if now, ok := u.page.Unit(u.unit.ID); ok {
			return now
		}
	}
	return u.unit
}

func (u *unitRecord) Attr(name string) (starlark.Value, error) {
	switch name {
	case "id":
		return starlark.MakeUint64(uint64(u.unit.ID)), nil
	case "state":
		return stateOf(u.from, u.unit.ID, true), nil
	case "hp":
		return starlark.MakeInt64(int64(u.now().HP)), nil
	case "max_hp":
		return starlark.MakeInt64(int64(u.now().MaxHP)), nil
	case "mana":
		return starlark.MakeInt64(int64(u.now().Mana)), nil
	}
	if field, ok := unitNumbers[name]; ok {
		return starlark.MakeInt64(u.from.Number(u.unit.ID, field)), nil
	}
	if field, ok := unitFlags[name]; ok {
		return yes(u.from.Number(u.unit.ID, field) != 0, u.page != nil), nil
	}
	switch name {
	case "kind", "type":
		kind, typ := u.from.Family(u.unit.ID)
		if name == "type" {
			kind = typ
		}
		return textValue(kind), nil
	case "stats", "skills", "worn", "pack", "effects":
		return u.list(name), nil
	}
	return nil, nil
}

func (u *unitRecord) list(name string) starlark.Value {
	if u.made == nil {
		u.made = &unitLists{}
	}
	m := u.made
	switch name {
	case "stats", "skills":
		if m.stats == nil {
			m.stats, m.skills = u.ratings()
		}
		if name == "stats" {
			return m.stats
		}
		return m.skills
	case "worn":
		if m.worn == nil {
			m.worn = u.items(true)
		}
		return m.worn
	case "pack":
		if m.pack == nil {
			m.pack = u.items(false)
		}
		return m.pack
	}
	if m.effects == nil {
		rows := u.from.Effects(u.unit.ID)
		out := make(starlark.Tuple, len(rows))
		for i, e := range rows {
			out[i] = &effectValue{word: e.Word, field: "seconds", value: starlark.MakeInt64(int64(e.Seconds))}
		}
		m.effects = out
	}
	return m.effects
}

func (u *unitRecord) ratings() (starlark.Value, starlark.Value) {
	all := u.from.Ratings(u.unit.ID)
	if !all.Known {
		return starlark.Tuple{}, starlark.Tuple{}
	}
	rows := func(ratings []rules.Rating, skill bool) starlark.Tuple {
		out, made := make(starlark.Tuple, len(ratings)), make([]ratingValue, len(ratings))
		for i := range ratings {
			made[i] = ratingValue{row: ratings[i], skill: skill, page: u.page}
			out[i] = &made[i]
		}
		return out
	}
	return rows(all.Stats[:], false), rows(all.Skills[:], true)
}

func (u *unitRecord) items(worn bool) starlark.Value {
	n := u.from.Items(u.unit.ID, worn)
	out, made := make(starlark.Tuple, n), make([]itemValue, n)
	for i := range made {
		made[i] = itemValue{from: u.from, page: u.page, ref: rules.ItemRef{Unit: u.unit.ID, Worn: worn, At: i}}
		out[i] = &made[i]
	}
	return out
}

// ratingValue is a statistic or a skill of a hero.
type ratingValue struct {
	scriptValue
	row   rules.Rating
	skill bool
	page  modui.Units
}

func (v *ratingValue) String() string { return "<" + v.Type() + " " + v.row.ID + ">" }

func (v *ratingValue) Type() string {
	if v.skill {
		return "skill"
	}
	return "stat"
}

func (v *ratingValue) AttrNames() []string {
	if v.skill {
		return skillNames
	}
	return statNames
}

func (v *ratingValue) Attr(name string) (starlark.Value, error) {
	switch {
	case name == "id":
		return starlark.String(v.row.ID), nil
	case name == "name":
		if err := unnamed(v.page, v.Type()); err != nil {
			return nil, err
		}
		return starlark.String(v.row.Name), nil
	case name == "limit":
		return starlark.MakeInt64(int64(v.row.Limit)), nil
	case name == "level" && v.skill, name == "value" && !v.skill:
		return starlark.MakeInt64(int64(v.row.Value)), nil
	case name == "school_price" && v.skill:
		return starlark.MakeInt64(int64(v.row.Price)), nil
	}
	return nil, nil
}

// itemValue is one thing a unit wears or carries. cell is set for an entry of
// v.items, which has its count and place from there; the purse and a cell of no
// held thing have no more than that.
type itemValue struct {
	scriptValue
	from    rules.UnitSource
	page    modui.Units
	ref     rules.ItemRef
	cell    *modui.Cell
	effects starlark.Value
	facts   *rules.ItemFacts
}

func cellValues(page modui.Units, unit uint32, cells []modui.Cell) starlark.Tuple {
	out, made := make(starlark.Tuple, len(cells)), make([]itemValue, len(cells))
	for i := range cells {
		c := &cells[i]
		made[i] = itemValue{from: page, page: page, cell: c, ref: rules.ItemRef{Unit: unit, Worn: c.Slot != 0, Cell: max(c.Slot, c.Pack)}}
		if made[i].ref.Cell == 0 {
			made[i].from = noUnits{}
		}
		out[i] = &made[i]
	}
	return out
}

func bookValues(page modui.Units, unit uint32, cells []modui.Cell) starlark.Tuple {
	out, made := make(starlark.Tuple, len(cells)), make([]spellValue, len(cells))
	for i := range cells {
		made[i] = spellValue{page: page, unit: unit, cell: &cells[i]}
		out[i] = &made[i]
	}
	return out
}

// cellOf is the picture of the thing v for ui.item.
func (c *pageContext) cellOf(v *itemValue) (*modui.Cell, error) {
	if v.cell != nil {
		return v.cell, nil
	}
	if (v.ref.Word != "" || v.ref.Change.Effect != 0) && v.page != nil {
		cell := v.page.ItemCell(v.ref)
		if v.ref.Change.Effect != 0 {
			cell.Slot = int(v.numbers().Place)
		}
		v.cell = &cell
		return v.cell, nil
	}
	if !c.hero || v.ref.Unit != c.unit {
		return nil, errors.New("item: only the things of v.hero have a picture, not those of another unit")
	}
	if at := v.numbers(); c.gear != nil {
		for i := range c.gear.Items {
			cell := &c.gear.Items[i]
			if !cell.Purse && max(cell.Slot, cell.Pack) != 0 && cell.Slot == int(at.Place) && cell.Pack == int(at.Cell) {
				return cell, nil
			}
		}
	}
	return nil, errors.New("item: this thing has no picture")
}

func (v *itemValue) numbers() rules.ItemFacts {
	if v.facts == nil {
		facts := v.from.Item(v.ref)
		v.facts = &facts
	}
	return *v.facts
}

func (*itemValue) String() string      { return "<item>" }
func (*itemValue) Type() string        { return "item" }
func (*itemValue) AttrNames() []string { return itemNames }

func (v *itemValue) Attr(name string) (starlark.Value, error) {
	if name == "name" || name == "lines" {
		if err := unnamed(v.page, v.Type()); err != nil {
			if name == "lines" {
				err = errors.New(strings.Replace(err.Error(), "the name of an item differs", "item lines differ", 1))
			}
			return nil, err
		}
	}
	if c := v.cell; c != nil {
		switch name {
		case "count":
			if c.Purse {
				return starlark.MakeInt64(c.Balance), nil
			}
			return starlark.MakeUint64(uint64(max(c.Count, 1))), nil
		case "worn":
			return starlark.MakeInt(c.Slot), nil
		case "name":
			return starlark.String(c.Name), nil
		}
	}
	switch name {
	case "name":
		return starlark.String(v.page.ItemName(v.ref)), nil
	case "lines":
		lines := v.page.ItemLines(v.ref, v.cell)
		out := make(starlark.Tuple, len(lines))
		for i, line := range lines {
			out[i] = starlark.String(line)
		}
		return out, nil
	case "word":
		return textValue(v.from.ItemWord(v.ref)), nil
	case "count":
		return starlark.MakeInt64(v.numbers().Count), nil
	case "worn":
		return starlark.MakeInt64(int64(v.numbers().Place)), nil
	case "price", "weight", "capacity", "free", "damage_min", "damage_max", "to_hit", "defence", "armor", "range", "slot", "wearer":
		f := v.numbers()
		var n int64
		switch name {
		case "slot":
			return textValue(f.Slot), nil
		case "wearer":
			return textValue(f.Wearer), nil
		case "price":
			n = f.Price
		case "weight":
			n = f.Weight
		case "capacity":
			n = f.Capacity
		case "free":
			n = f.Free
		case "damage_min":
			n = f.DamageMin
		case "damage_max":
			n = f.DamageMax
		case "to_hit":
			n = f.ToHit
		case "defence":
			n = f.Defence
		case "armor":
			n = f.Armor
		case "range":
			n = f.Range
		}
		return starlark.MakeInt64(n), nil
	case "kind", "two_handed":
		kind, both := v.from.ItemKind(v.ref)
		if name == "kind" {
			if kind == "" && v.cell != nil {
				kind = "other"
			}
			return textValue(kind), nil
		}
		return yes(both, v.page != nil), nil
	case "effects":
		if v.effects == nil {
			rows := v.from.ItemEffects(v.ref)
			out := make(starlark.Tuple, len(rows))
			for i, e := range rows {
				value := starlark.Value(starlark.MakeInt64(e.Number))
				if e.Text != "" {
					value = starlark.String(e.Text)
				}
				out[i] = &effectValue{word: e.Word, field: "value", value: value, kind: e.Kind, page: v.page}
			}
			v.effects = out
		}
		return v.effects, nil
	}
	return nil, nil
}

// effectValue is an effect: at work on a unit it has seconds, in an item a
// value.
type effectValue struct {
	scriptValue
	word, field string
	value       starlark.Value
	kind        uint8
	page        modui.Units
}

func (v *effectValue) String() string { return "<effect " + v.word + ">" }
func (*effectValue) Type() string     { return "effect" }
func (v *effectValue) AttrNames() []string {
	if v.field == "value" {
		return []string{"word", "name", "value"}
	}
	return []string{v.field, "word"}
}

func (v *effectValue) Attr(name string) (starlark.Value, error) {
	switch name {
	case "word":
		return textValue(v.word), nil
	case v.field:
		return v.value, nil
	case "name":
		if v.field == "value" {
			if err := unnamed(v.page, "item effect"); err != nil {
				return nil, err
			}
			c := rules.ItemChoice{Axis: "effect", Word: v.word, Place: int(v.kind)}
			return starlark.String(v.page.ChoiceName(c)), nil
		}
	}
	return nil, nil
}

// spellValue is one spell on_cast offers or, with a cell, one of v.book.
type spellValue struct {
	scriptValue
	from    rules.UnitSource
	spell   *rules.CastSpell
	targets starlark.Value
	page    modui.Units
	unit    uint32
	cell    *modui.Cell
}

func (v *spellValue) String() string {
	if v.cell != nil {
		return "<spell>"
	}
	return fmt.Sprintf("<spell %d>", v.spell.ID)
}
func (*spellValue) Type() string { return "spell" }

func (v *spellValue) AttrNames() []string {
	if v.cell != nil {
		return bookNames
	}
	return spellNames
}

func (v *spellValue) bookAttr(name string) (starlark.Value, error) {
	switch name {
	case "id":
		return starlark.MakeInt(v.cell.ID), nil
	case "name":
		if err := unnamed(v.page, v.Type()); err != nil {
			return nil, err
		}
		return starlark.String(v.cell.Name), nil
	}
	s := v.page.Spell(v.unit, v.cell.ID)
	switch name {
	case "word":
		return textValue(s.Word), nil
	case "cost":
		return starlark.MakeInt64(int64(s.Cost)), nil
	case "school":
		return starlark.MakeInt64(int64(s.School)), nil
	case "level":
		return starlark.MakeInt64(int64(s.Level)), nil
	case "range":
		return starlark.MakeInt64(int64(s.Range)), nil
	}
	return nil, nil
}

func (v *spellValue) Attr(name string) (starlark.Value, error) {
	if v.cell != nil {
		return v.bookAttr(name)
	}
	s := v.spell
	switch name {
	case "name":
		return nil, shownName(v.Type())
	case "id":
		return starlark.MakeInt(int(s.ID)), nil
	case "cost":
		return starlark.MakeInt64(int64(s.Cost)), nil
	case "school":
		return starlark.MakeInt(int(s.School)), nil
	case "level":
		return starlark.MakeInt64(int64(s.Level)), nil
	case "attack":
		return flagValue(s.Attack), nil
	case "word":
		return textValue(s.Word), nil
	case "range":
		return starlark.MakeInt64(int64(s.Range)), nil
	case "targets":
		if v.targets == nil {
			out := make(starlark.Tuple, len(s.Targets))
			for i, t := range s.Targets {
				out[i] = unitFields(v.from, t)
			}
			v.targets = out
		}
		return v.targets, nil
	}
	return nil, nil
}

// countSteps is what a question about a pack costs at any size of it.
const countSteps = 16

// packCall is count_item and has_room, the questions about a unit and a word.
func packCall(t *starlark.Thread, b *starlark.Builtin, a starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	call := b.Name()
	if len(a) != 2 || len(kw) != 0 {
		return nil, fmt.Errorf("%s needs a unit and the word of an item", call)
	}
	u, ok := a[0].(*unitRecord)
	if !ok {
		return nil, fmt.Errorf("%s: expected a unit", call)
	}
	word, ok := starlark.AsString(a[1])
	if !ok {
		return nil, fmt.Errorf("%s: expected the word of an item", call)
	}
	if err := charge(t, countSteps, 0); err != nil {
		return nil, err
	}
	var answer starlark.Value
	var known bool
	if call == "has_room" {
		var fits bool
		fits, known = u.from.HasRoom(u.unit.ID, word)
		answer = starlark.Bool(fits)
	} else {
		var n int64
		n, known = u.from.CountItem(u.unit.ID, word)
		answer = starlark.MakeInt64(n)
	}
	if !known {
		return nil, fmt.Errorf("%s: no item is called %q", call, word)
	}
	return answer, nil
}

// noUnits is the source of a unit that nothing answers for.
type noUnits struct{}

func (n noUnits) Open() rules.UnitSource                                  { return n }
func (noUnits) Seconds() uint64                                           { return 0 }
func (noUnits) Live(uint32, int32) (int32, bool)                          { return 0, false }
func (noUnits) Close()                                                    {}
func (noUnits) Unit(uint32) (rules.Unit, bool)                            { return rules.Unit{}, false }
func (noUnits) Number(uint32, rules.UnitField) int64                      { return 0 }
func (noUnits) Family(uint32) (kind, typ string)                          { return "", "" }
func (noUnits) Ratings(uint32) rules.Ratings                              { return rules.Ratings{} }
func (noUnits) Effects(uint32) []rules.UnitEffect                         { return nil }
func (noUnits) Catalogue() rules.ItemCatalogue                            { return nil }
func (noUnits) Items(uint32, bool) int                                    { return 0 }
func (noUnits) Item(rules.ItemRef) rules.ItemFacts                        { return rules.ItemFacts{} }
func (noUnits) ItemWord(rules.ItemRef) string                             { return "" }
func (noUnits) ItemKind(rules.ItemRef) (string, bool)                     { return "", false }
func (noUnits) ItemEffects(rules.ItemRef) []rules.ItemEffect              { return nil }
func (noUnits) CountItem(uint32, string) (int64, bool)                    { return 0, true }
func (noUnits) HasRoom(uint32, string) (fits, known bool)                 { return false, true }
func (noUnits) Cell(rules.CellAsk) (rules.CellState, error)               { return rules.CellState{}, rules.ErrNoMap }
func (noUnits) UnitsNear(rules.UnitsAsk) ([]uint32, error)                { return nil, rules.ErrNoMap }
func (noUnits) Players() ([]rules.Player, error)                          { return nil, rules.ErrNoMap }
func (noUnits) Relation(int64, int64) (rules.Relation, error)             { return 0, rules.ErrNoMap }
func (noUnits) EnchantChoices(rules.ItemRef, uint8) []rules.EnchantChoice { return nil }

func (noUnits) Party() []uint32                               { return nil }
func (noUnits) Member(uint32) string                          { return "" }
func (noUnits) ItemCell(rules.ItemRef) modui.Cell             { return modui.Cell{} }
func (noUnits) ItemLines(rules.ItemRef, *modui.Cell) []string { return nil }
func (noUnits) ChoiceName(c rules.ItemChoice) string          { return c.Word }
func (noUnits) ItemName(rules.ItemRef) string                 { return "" }
func (noUnits) PlayerName(uint32) string                      { return "" }
func (noUnits) Spell(uint32, int) rules.BookSpell             { return rules.BookSpell{} }

// sampleUnits stands for the source of a page shown without a game: the
// editor's picture of a window.
type sampleUnits struct {
	noUnits
	s *modui.Snapshot
}

func (p sampleUnits) Open() rules.UnitSource { return p }

func (p sampleUnits) Live(id uint32, field int32) (int32, bool) {
	if field >= 0 && int(field) < len(p.s.Live) {
		return p.s.Live[field], true
	}
	return 0, false
}

func (p sampleUnits) Member(id uint32) string {
	if p.s.HasHero && p.s.Hero.ID == id {
		return p.s.Member
	}
	return ""
}

func (p sampleUnits) Unit(id uint32) (rules.Unit, bool) {
	return p.s.Hero, p.s.HasHero && p.s.Hero.ID == id
}

// Cell tells of no cell: the editor shows a page without its map.
func (p sampleUnits) Cell(rules.CellAsk) (rules.CellState, error) {
	return rules.CellState{Hidden: true}, nil
}

// UnitsNear is nobody: the editor shows a page without its map.
func (p sampleUnits) UnitsNear(rules.UnitsAsk) ([]uint32, error) { return nil, nil }

// Players is the one player of a page shown without its map, by the number its
// hero has as owner.
func (p sampleUnits) Players() ([]rules.Player, error) {
	return []rules.Player{{Human: true, Playing: true}}, nil
}

func (p sampleUnits) Relation(from, to int64) (rules.Relation, error) {
	if from == to {
		return rules.RelationAlly, nil
	}
	return rules.RelationNeutral, nil
}

func (p sampleUnits) Number(_ uint32, field rules.UnitField) int64 {
	if field == rules.UnitMage && p.s.Mage {
		return 1
	}
	return 0
}

func (p sampleUnits) Ratings(uint32) rules.Ratings {
	return rules.Rules{}.HeroRatings(p.s.Mage, [4]int32{}, [4]int32{}, [6]int32{})
}

func (p sampleUnits) Party() []uint32 {
	if p.s.HasHero {
		return []uint32{p.s.Hero.ID}
	}
	return nil
}

// viewValue is v and p.view. The party and the hero's things are made when the
// script first reads them.
type viewValue struct {
	scriptValue
	fields             *starlarkstruct.Struct
	units              modui.Units
	from               rules.UnitSource
	unit               uint32
	gear               *modui.Gear
	party, items, book starlark.Value
	pressView          *viewValue
}

var noList = starlark.Tuple{}

func newView(view *modui.View, units modui.Units, place string, settings, local starlark.Value, memory ...boundSetting) *viewValue {
	v := &viewValue{units: units, from: withMemory(units, memory)}
	var hero starlark.Value = starlark.None
	if view.HasHero {
		v.unit, v.gear = view.Hero.ID, view.Gear
		hero = &unitRecord{unit: view.Hero, from: v.from, page: units}
	}
	next := make(starlark.Tuple, len(view.Next))
	for i, n := range view.Next {
		next[i] = starlark.MakeInt64(int64(n))
	}
	v.fields = record(starlark.StringDict{"stage": starlark.MakeInt64(int64(view.Stage)), "next": next, "state": starlark.None, "time": starlark.None, "gold": starlark.MakeInt64(view.Gold), "place": starlark.String(place), "hero": hero, "mission": starlark.MakeInt64(int64(view.Mission)),
		"kills": starlark.MakeUint64(uint64(view.Kills)), "settings": settings, "local": local, "party": noList, "items": noList, "book": noList})
	v.fields.Freeze()
	return v
}

func (v *viewValue) press(act *action, id string, index int) *viewValue {
	var pos starlark.Value = starlark.None
	if index >= 0 {
		pos = starlark.MakeInt(index)
	}
	hero, _ := v.fields.Attr("hero")
	mission, _ := v.fields.Attr("mission")
	act.fields = starlark.StringDict{"hero": hero, "view": v, "id": starlark.String(id), "index": pos}
	return &viewValue{pressView: v, fields: record(starlark.StringDict{"hero": hero, "view": v, "id": starlark.String(id), "index": pos, "party": noList, "mission": mission, "state": starlark.None, "time": starlark.None})}
}

func (v *viewValue) String() string      { return v.fields.String() }
func (v *viewValue) Type() string        { return v.fields.Type() }
func (v *viewValue) AttrNames() []string { return v.fields.AttrNames() }

func (v *viewValue) Attr(name string) (starlark.Value, error) {
	switch name {
	case "time", "state", "party":
		if v.pressView != nil {
			return v.pressView.Attr(name)
		}
		if name == "time" {
			return starlark.MakeUint64(v.units.Seconds()), nil
		}
		if name == "state" {
			return stateOf(v.from, 0, false), nil
		}
		if v.party == nil {
			ids := v.units.Party()
			out := make(starlark.Tuple, len(ids))
			for i, id := range ids {
				out[i] = &unitRecord{unit: rules.Unit{ID: id}, from: v.from, page: v.units, lookup: true}
			}
			v.party = out
		}
		return v.party, nil
	case "items":
		if v.items == nil && v.gear != nil {
			v.items = cellValues(v.units, v.unit, v.gear.Items)
		}
		if v.items != nil {
			return v.items, nil
		}
	case "book":
		if v.book == nil && v.gear != nil {
			v.book = bookValues(v.units, v.unit, v.gear.Book)
		}
		if v.book != nil {
			return v.book, nil
		}
	}
	return v.fields.Attr(name)
}
