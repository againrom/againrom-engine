package mapload

import (
	"fmt"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

type itemOrder uint8

const (
	shownFirst itemOrder = iota
	shownLast
	rowsOnly
)

func CheatItem(name string, t *Table) (sim.ItemInstance, bool) {
	return readItem(name, t, shownFirst, nil)
}

// ItemByModName tries the install's displayed names last.
func ItemByModName(name string, t *Table) (sim.ItemInstance, bool) {
	return readItem(name, t, shownLast, nil)
}

// ItemByWord keeps scripts independent of the display language.
func ItemByWord(word string, t *Table) (sim.ItemInstance, bool) {
	return readItem(word, t, rowsOnly, nil)
}

// ModItemCell translates a shown alias for the row's typed equipment cells.
func ModItemCell(name string, t *Table) string {
	readItem(name, t, shownLast, &name)
	return name
}

func readItem(name string, t *Table, order itemOrder, cell *string) (sim.ItemInstance, bool) {
	item, ok := itemBeforeMasks(name, t, order, cell)
	if !ok || t.HeldPairMissing(CodeOf(item)) {
		return sim.ItemInstance{}, false
	}
	return item, true
}

func itemBeforeMasks(name string, t *Table, order itemOrder, cell *string) (sim.ItemInstance, bool) {
	if t == nil || name == "" || len(name) > 4096 {
		return sim.ItemInstance{}, false
	}
	shown := func(name string) (data.ItemCode, bool) {
		code, ok := ShippedItemCode(t, t.installText(name))
		_, face := t.Mods.Things.Faced(code)
		return code, ok && !face
	}
	c := itemHead(name, t, order)
	if c.face != 0 && c.err == nil {
		return SourceConstructedItem(c.item(c.code, t), t), true
	}
	if row := MagicItemRowByName(t, name); row != 0 {
		return ItemInstanceFromCode(uint16(0x0e00|row), t), true
	}
	if order == shownFirst {
		if code, ok := shown(name); ok {
			return SourceConstructedItem(MakeItem(code, t), t), true
		}
	}
	bad := c.err != nil || c.rejected != 0
	if !bad {
		if item, ok := c.fromRows(t); ok || order != shownLast {
			return item, ok
		}
	}
	if order != shownLast {
		return sim.ItemInstance{}, false
	}
	// A shown name as written may end in a blank or hold a brace.
	code, ok := shown(name)
	tail, effects := "", 0
	if !ok && !bad {
		code, ok = shown(c.head)
		tail, effects = name[len(c.head):], len(c.effects)
	}
	if !ok {
		return sim.ItemInstance{}, false
	}
	if code.Family().Equipment() && (cell != nil || effects != 0) {
		if full := FullItemName(t, code); full != "" {
			if cell != nil {
				*cell = full + tail
			}
			if effects != 0 {
				c.head = full
				return c.fromRows(t)
			}
		}
	}
	if effects != 0 {
		return sim.ItemInstance{}, false
	}
	return SourceConstructedItem(MakeItem(code, t), t), true
}

type cheatDefinition struct {
	data.Collection
	row int
}

func (c cheatDefinition) EntryName(row int) string {
	if row != c.row {
		return ""
	}
	return c.Collection.EntryName(row)
}

// CheatActor is CheatCreature's actor, bag and twelve worn places.
func CheatActor(name string, hero bool, t *Table, diff Difficulty) (sim.Entity, []sim.ItemStack, [sim.EquipSlots]sim.ItemInstance, error) {
	c, err := CheatCreature(name, hero, t, diff)
	return c.Actor, c.Pack, c.Worn, err
}

// CreatureOfRow is the creature of Units row, whatever other row has its name.
func CreatureOfRow(row int, t *Table, diff Difficulty) (sim.SpellCreature, error) {
	if t == nil || t.Units == nil || row <= 0 || row >= t.Units.Len() {
		return sim.SpellCreature{}, fmt.Errorf("creature row %d is unavailable", row)
	}
	local := *t
	local.Units = cheatDefinition{t.Units, row}
	return CheatCreature(t.Units.EntryName(row), false, &local, diff)
}

// CheatCreature builds the actor a summon names: the creature of that name, else
// the person. hero builds the person as a hero, which leaves with the party at
// the mission's end (UNIT-741); it changes no creature.
func CheatCreature(name string, hero bool, t *Table, diff Difficulty) (sim.SpellCreature, error) {
	var none sim.SpellCreature
	var worn [sim.EquipSlots]sim.ItemInstance
	if t == nil || name == "" || len(name) > 4096 {
		return none, fmt.Errorf("actor name is unavailable")
	}
	m, local := scratchMap(40, t)
	local.heroMode = hero
	row, placement, err := t.unitKeys().cheatPlacement(name, t, local, alm.Unit{X: 12<<8 | 128, Y: 12<<8 | 128})
	if err != nil {
		return none, err
	}
	m.Units = []alm.Unit{placement}
	w, roster, err := FromALMRoster(m, local, diff)
	if err != nil {
		return none, err
	}
	e, found := w.Entity(0)
	r := Resolve(placement, local)
	if !found || r.Index != local.heroTemplate(Resolution{Arm: r.Arm, Index: row}).Index {
		return none, fmt.Errorf("actor definition did not construct its exact row")
	}
	pack, _ := w.CarriedStacks(e.ID)
	worn, _ = w.EquippedItems(e.ID)
	positions := w.Positions(e.ID)
	var derive []humanBasis
	if e.Humanoid {
		derive = []humanBasis{{
			Body:       e.NativeBasis.Body,
			Fighter:    e.NativeClass.Fighter,
			Base:       data.ReadHumanAttack(e.NativeBasis.Base[:]),
			Modifier:   SourceHumanState(sim.SourceActor{Modifier: e.NativeBasis.Modifier}, 0).Modifier,
			Resistance: e.NativeBasis.Defence[16],
		}}
	}
	initial := e.NativeBasis
	e, _, err = ConstructActorBasis(e, roster[e.ID], &placement, local, 1, 1, nil, 0, derive...)
	if err != nil {
		return none, err
	}
	if initial.BasePresent {
		e.ActorLoad.Source.Base = initial.Base
	}
	if initial.ModifierPresent {
		e.ActorLoad.Source.Modifier = initial.Modifier
	}
	e = ConstructActorLoad(e, worn, pack, positions...)
	// A legacy book with no spell is no book, as the source flag states, so
	// SAVE writes none and LOAD reads the flag back clear.
	if e.Book.State == sim.BookLegacy && !e.Book.WirePresent(e.KnownSpells) {
		e.Book.State = sim.BookAbsent
	}
	if local.rowless {
		e.SourceBinding.TokenRow = 0
	}
	e.NativeClass = sim.NativeClass{}
	e.NativeTraining = sim.NativeTraining{}
	if member, ok := SummonedHero(name, t); local.heroMode && e.Humanoid && ok && e.SourceBinding.Class != 0 {
		// Constructor mode 1 keeps the sex bit out of the face byte: the type
		// word carries it (HERO-252, UNIT-698).
		e.SourceBinding.Face = uint8(member.FigureFace)
	}
	return sim.SpellCreature{Name: name, Actor: e, Pack: pack, Worn: worn, Positions: positions}, nil
}

// heroNameLists are the names of the women and the men a template name
// beginning with Hero makes, by the number it ends in.
type heroNameLists struct {
	female, male []string
	// rowSex: the Humans row's sex stands, whatever the name's suffix says.
	rowSex bool
}

// firstGameHeroNames: the first game's name tables are not carried, and its
// row states the sex (UNIT-313, HERO-163).
var firstGameHeroNames = heroNameLists{rowSex: true}

// secondGameHeroNames are the second game's (R2-ENGINE-6323).
var secondGameHeroNames = heroNameLists{
	female: []string{"", "Lady Moro", "Reniesta", "Scilla", "Red Hat", "Alice", "Khisanth"},
	male:   []string{"", "Biker", "Vasya", "Duke Killer", "Samuil", "Danath", "Legolas", "Fat Sam", "Ragnar", "Sir Gerald"},
}

// HeroPerson is the person a typed template name beginning with Hero makes:
// the Humans row he is built from, his own name and his sex.
type HeroPerson struct {
	Row, Name string
	Female    bool
	RowSex    bool
}

// HeroPersonOf reads Hero_<row>.<letter><number>: the letter f and the lack of
// a point make a woman, another letter a man, and the number picks the name. A
// number past the list and the lack of a point leave the name Unknown.
func HeroPersonOf(name string, t *Table) (HeroPerson, bool) {
	names := t.unitKeys().heroNames()
	base, end, point := strings.Cut(name, ".")
	row, hero := heroTail(base)
	if names == nil || !hero {
		return HeroPerson{}, false
	}
	p := HeroPerson{Row: row, Name: "Unknown", Female: !point || strings.HasPrefix(end, "f"), RowSex: names.rowSex}
	if point {
		list := names.male
		if p.Female {
			list = names.female
		}
		if n, _ := strconv.Atoi(end[min(1, len(end)):]); n >= 0 && n < len(list) {
			p.Name = list[n]
		}
	}
	return p, true
}

// bareRows is a Humans collection whose rows wear nothing: the rows a first-game
// name beginning with Hero builds (UNIT-313).
type bareRows struct{ data.Collection }

func (bareRows) EntryStrings(int) []string { return nil }

// rowlessHero is rows with a hero built under the typed name when no row is
// named row, and his index: a woman unless the typed suffix says otherwise
// (HERO-163).
func rowlessHero(rows data.Collection, typed, row string) (data.Collection, int) {
	_, suffix, point := strings.Cut(typed, ".")
	female := !point || strings.HasPrefix(suffix, "f")
	return data.RowlessHuman(rows, row, sim.HeroTypeID(false, female), female)
}

// SummonedHero is the roster member of the Humans row name built as a player
// character; the caller keys it to the actor it creates. He is a mage when his
// row gives him mana, whatever its type (UNIT-741). A name no row holds is the
// rowless hero in the first game.
func SummonedHero(name string, t *Table) (PartyMember, bool) {
	if t == nil || t.Humans == nil {
		return PartyMember{}, false
	}
	typed := name
	person, named := HeroPersonOf(name, t)
	if named {
		name = person.Row
	}
	row := data.FindHumanByName(t.Humans, name)
	if names := t.unitKeys().heroNames(); names != nil && names.rowSex {
		local := *t
		if named {
			local.Humans = bareRows{t.Humans}
		}
		if row == data.NotFound {
			local.Humans, row = rowlessHero(t.Humans, typed, name)
		}
		t = &local
	}
	if row == data.NotFound {
		return PartyMember{}, false
	}
	p, ok := rosterTemplate(alm.Unit{}, t, 0, row)
	d, err := data.NewHumanDef(t.Humans.EntryName(row), t.Humans.EntryParams(row))
	if !ok || err != nil {
		return PartyMember{}, false
	}
	// His sex is the number the constructor adds to his class (UNIT-741), not
	// the bit of the face byte a placed person gets.
	dir, _ := data.FigureFor(d.TypeID, d.Face, d.Gender)
	p.Mage = p.Profile.ManaColumn
	female := dir.Female()
	if named {
		p.Name = person.Name
		if !person.RowSex {
			female = person.Female
		}
	}
	p.FigureDir = string(data.FigureDirFor(p.Mage, female))
	return p, true
}

// declareSpellCreatures builds, by CheatActor, every actor a second-game
// Summon can create: each SummonCreatureNames row at levels 1 to 4
// (R2-ENGINE-455). A first-game table declares none; a row the table lacks is
// left out, and a Summon that rolls it creates nothing.
func declareSpellCreatures(w *sim.World, t *Table, diff Difficulty) {
	if w == nil || t == nil || t.SpellArms == nil {
		return
	}
	var out []sim.SpellCreature
	var names []string
	for k := range sim.SummonCreatureNames {
		for level := int32(1); level <= 4; level++ {
			names = append(names, sim.SummonCreatureName((level-1)*25, int32(k)+1))
		}
	}
	names = append(names, sim.RaisedCreatureNames()...)
	for _, name := range names {
		if c, err := CheatCreature(name, false, t, diff); err == nil {
			out = append(out, c)
		}
	}
	w.DeclareSpellCreatures(out)
}

// cheatPlacement keys a placement to the creature row named name by its class
// and face, else to the human row named name as a composed npc. local sees
// only that row. A name beginning with Hero builds its row as a hero with
// nothing worn (UNIT-313); a hero no row names is the constructor's defaults
// with nothing worn (HERO-163, UNIT-741).
func (classKeys) cheatPlacement(name string, t, local *Table, placement alm.Unit) (int, alm.Unit, error) {
	row := data.FindByName(t.Units, name)
	if row != data.NotFound {
		def, err := data.NewUnitDef(name, t.Units.EntryParams(row))
		if err != nil {
			return data.NotFound, placement, fmt.Errorf("actor definition is unavailable")
		}
		if def.TypeID == 0 {
			row = data.NotFound
		} else {
			if def.TypeID < unitsKeyFloor || def.TypeID > 255 || def.Face < 0 || def.Face > 255 {
				return data.NotFound, placement, fmt.Errorf("actor definition is unavailable")
			}
			local.Units = cheatDefinition{Collection: t.Units, row: row}
			placement.ClassID, placement.ClassSubID = int16(def.TypeID), uint16(def.Face)
		}
	}
	if row == data.NotFound {
		typed := name
		if person, ok := HeroPersonOf(name, t); ok {
			name = person.Row
			local.heroMode, local.Humans = true, bareRows{t.Humans}
		}
		row = data.FindHumanByName(t.Humans, name)
		if row == data.NotFound {
			if !local.heroMode {
				return row, placement, fmt.Errorf("actor name is unknown")
			}
			local.rowless = true
			local.Humans, row = rowlessHero(t.Humans, typed, name)
		}
		local.NPC = nil
		local.composedNPC = map[int32]int{1: row}
		placement.ClassID, placement.ClassSubID, placement.Flags = 1, 1, 1
	}
	return row, placement, nil
}

// cheatPlacement keys a placement to the creature row named name, else the
// human row: the placement resolves a row by its server id (R2-ENGINE-301
// tries a creature by name, then a human). local sees only that row, so the
// server id cannot reach another row carrying the same id. A name beginning
// with Hero builds its row as a hero with nothing worn (R2-ENGINE-6323,
// UNIT-313).
func (serverKeys) cheatPlacement(name string, t, local *Table, placement alm.Unit) (int, alm.Unit, error) {
	if row := data.FindByName(t.Units, name); row != data.NotFound {
		if id, ok := data.UnitServerID(t.Units.EntryParams(row)); ok && id > 0 {
			local.Units = cheatDefinition{Collection: t.Units, row: row}
			placement.ServerID = uint32(id)
			if d, err := data.NewUnitDef(name, t.Units.EntryParams(row)); err == nil && d.TypeID >= unitsKeyFloor && d.TypeID <= 255 {
				placement.ClassID = int16(d.TypeID)
			}
			return row, placement, nil
		}
	}
	if person, ok := HeroPersonOf(name, t); ok {
		name = person.Row
		local.heroMode, local.heroFemale, placement.Tail.SkipGear = true, &person.Female, true
	}
	if row := data.FindHumanByName(t.Humans, name); row != data.NotFound {
		if id, ok := data.HumanServerID(t.Humans.EntryParams(row)); ok && id > 0 {
			local.Humans = cheatDefinition{Collection: t.Humans, row: row}
			placement.ServerID, placement.Flags = uint32(id), rom2PersonFlag
			return row, placement, nil
		}
	}
	return data.NotFound, placement, fmt.Errorf("actor name is unknown")
}
