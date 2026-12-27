package mapload

import (
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// SpellGameOf is the game whose spell rules table t was read under; no table
// or no edition is the first game's.
func SpellGameOf(t *Table) rules.SpellGame { return SpellPresentationOf(t).Game }

// SpellPresentationOf is the spell presentation table t was read under.
func SpellPresentationOf(t *Table) *data.SpellPresentation {
	if t != nil && t.Edition != nil {
		return data.SpellPresentationNamed(t.Edition.Spells)
	}
	return data.FirstSpellPresentation()
}

// unitSpellbook constructs the live book and the class spell slots from the
// three authored Spell and Probability cell pairs. The first cell controls
// presence; later cells cannot create a book alone. Each slot is kept only for
// a spell the book holds.
func unitSpellbook(params []int32, t *Table, typeID int32) (uint32, sim.Spellbook, [sim.CreatureSpellSlots]sim.CreatureSpell) {
	var slots [sim.CreatureSpellSlots]sim.CreatureSpell
	const firstSpell = 48
	book := sim.Spellbook{}
	if typeID == 0x47 || typeID == 0x48 { // UNIT-SPELL-007
		book.State = sim.BookPresent
	}
	if len(params) <= firstSpell || params[firstSpell] <= 0 {
		return 0, book, slots
	}
	book.State = sim.BookPresent
	rules, count := SpellRules(t), bookSpellCount(t)
	var known uint32
	for cell := firstSpell; cell < firstSpell+6 && cell < len(params); cell += 2 {
		id := params[cell]
		if id <= 0 {
			continue
		}
		if int(id) > count || int(id) > len(rules) || rules[id-1].ID != uint16(id) {
			continue
		}
		giveBookSpell(&book, &known, rules[id-1])
		if cell+1 < len(params) {
			slots[(cell-firstSpell)/2] = sim.CreatureSpellFor(id, params[cell+1])
		}
	}
	return known, book, slots
}

// insertBookSpell is the one route that gives a spawning actor's book a spell:
// the installed spell row becomes the book's instance and the known mask gains
// the id. An id the game's book cannot hold is dropped.
func insertBookSpell(book *sim.Spellbook, known *uint32, id int32, t *Table) {
	rules, count := SpellRules(t), bookSpellCount(t)
	if id < 1 || int(id) > count || int(id) > len(rules) || rules[id-1].ID != uint16(id) {
		return
	}
	giveBookSpell(book, known, rules[id-1])
}

// bookSpellCount is the highest spell number a book of t's game holds, the
// spells its mods bring counted.
func bookSpellCount(t *Table) int {
	count := sim.BookSpellCount(SpellGameOf(t))
	if t != nil {
		for _, r := range t.Mods.Spells.Rows {
			if n, ok := rules.BroughtSpellNumber(SpellGameOf(t), r.Target); ok && r.Brings() {
				count = max(count, n)
			}
		}
	}
	return count
}

// giveBookSpell puts rule's instance into book and its bit into known. A
// brought spell past the slots has its bit alone, which a native mode keeps.
func giveBookSpell(book *sim.Spellbook, known *uint32, rule sim.SpellRule) {
	if slot := book.Slot(rule.ID); slot != nil {
		*slot = bookSpell(rule)
	} else {
		book.State = sim.BookNativePresent
	}
	*known |= uint32(1) << rule.ID
}

// giveMapSpells gives a placed unit the spells the map's unit spell records
// key to its id (ALM-T9ACTOR-176; a record an item links to is excluded by
// the record selector, ALM-T9CONTROL-175). A book that holds no instances
// and no membership becomes a present book first; a table-backed book keeps
// its state and gains the membership bit.
func (b *spawnBlock) giveMapSpells(m *alm.Map, unitID uint16, t *Table) {
	given := m.UnitSpellRecords(unitID)
	if len(given) == 0 {
		return
	}
	ids := make([]int, 0, len(given))
	for id := range given {
		ids = append(ids, int(id))
	}
	slices.Sort(ids)
	for _, id := range ids {
		switch {
		case b.book.State == sim.BookLegacy && b.knownSpells != 0:
			// Table-backed membership: the bit is the whole entry.
			if id >= 1 && id <= bookSpellCount(t) {
				b.knownSpells |= uint32(1) << uint(id)
			}
			continue
		case !b.book.HasInstances():
			b.book = sim.Spellbook{State: sim.BookPresent}
		}
		insertBookSpell(&b.book, &b.knownSpells, int32(id), t)
	}
}

// CreatureBookRow is one class's fixed book: a spawn of TypeID, and of Face
// when Face is nonzero, inserts Spells after its class cells and then writes
// Skill (general, fire, water, air, earth, astral); -1 leaves a word as it is.
type CreatureBookRow struct {
	TypeID, Face int32
	Spells       []int32
	Skill        [6]int32
	// Opens gives the class a book when its cells give none.
	Opens bool
}

// CreatureBooks is a game's creature book source: a spawn's class cells, then
// the Units row's power and knownSpells cells where the game has them, then
// the first row its class and face match.
type CreatureBooks struct {
	Rows []CreatureBookRow
	// PowerCell, when nonzero, is the Units cell each school skill takes.
	PowerCell int
	// KnownCell, when nonzero, is the Units knownSpells mask cell. A row
	// whose mask is neither 0 nor -1 gets a new book of the mask's spells,
	// and the five cells after the mask are its school skills.
	KnownCell int
}

var (
	// FirstGameCreatureBooks: Dragon by face 1..4 and Daemon (UNIT-SPELL-007;
	// observed in every original save of these classes).
	FirstGameCreatureBooks = &CreatureBooks{Rows: []CreatureBookRow{
		{TypeID: 0x47, Face: 1, Spells: []int32{2, 3, 13}, Skill: [6]int32{-1, 30, -1, 30, -1, -1}},
		{TypeID: 0x47, Face: 2, Spells: []int32{2, 3, 13, 11, 27}, Skill: [6]int32{-1, 50, 60, 50, -1, 20}},
		{TypeID: 0x47, Face: 3, Spells: []int32{2, 8, 11, 14, 27}, Skill: [6]int32{-1, 50, 50, 50, -1, 50}},
		{TypeID: 0x47, Face: 4, Spells: []int32{2, 8, 11, 14, 17, 20}, Skill: [6]int32{-1, 90, 90, 90, 0, -1}},
		{TypeID: 0x48, Face: 0, Spells: []int32{2, 8, 11, 14, 17, 20}, Skill: [6]int32{-1, 99, 99, 99, 20, -1}},
	}}
	// ClassCellBooks: the class cells, then Spell Power at cell 54 and the
	// knownSpells mask at cell 56 with its five school skills (R2-ENGINE-652);
	// no second-game claim states a fixed book.
	ClassCellBooks = &CreatureBooks{PowerCell: 54, KnownCell: 56}
)

// AddCreatureBooks puts rows after those of t's book source.
func (t *Table) AddCreatureBooks(rows []CreatureBookRow) {
	if len(rows) == 0 {
		return
	}
	own := *t.creatureBooks()
	own.Rows = slices.Concat(own.Rows, rows)
	t.CreatureBooks = &own
}

// creatureBooks is t's book source; nil is the first game's.
func (t *Table) creatureBooks() *CreatureBooks {
	if t == nil || t.CreatureBooks == nil {
		return FirstGameCreatureBooks
	}
	return t.CreatureBooks
}

// knownMask is params' knownSpells mask when the game has the cell and the
// mask is neither 0 nor -1: the mask that replaces the book.
func (b *CreatureBooks) knownMask(params []int32) (uint32, bool) {
	if b.KnownCell <= 0 || b.KnownCell >= len(params) || params[b.KnownCell] == 0 || params[b.KnownCell] == -1 {
		return 0, false
	}
	return uint32(params[b.KnownCell]), true
}

// UnitMaskMage reports whether the Units row's knownSpells mask makes its
// creature a mage: the template loader that builds the mask's book also sets
// the mage bit (R2-ENGINE-652). A game whose book source has no mask cell,
// the first, answers false.
func (t *Table) UnitMaskMage(row int) bool {
	units := t.units()
	if units == nil || row < 0 || row >= units.Len() {
		return false
	}
	_, ok := t.creatureBooks().knownMask(units.EntryParams(row))
	return ok
}

func (b *CreatureBooks) rowFor(typeID, face int32) (CreatureBookRow, bool) {
	for _, r := range b.Rows {
		if r.TypeID == typeID && (r.Face == 0 || r.Face == face) {
			return r, true
		}
	}
	return CreatureBookRow{}, false
}

// add applies params' power and mask cells, then inserts the matched row's
// spells into book and writes its skill words. Each spell is the installed
// spell row, as a class cell spell is; a mask may name a spell the book
// cannot hold, and that bit is dropped.
func (b *CreatureBooks) add(typeID, face int32, params []int32, t *Table, known *uint32, book *sim.Spellbook, skill *[data.SkillSlots]int32) {
	count := bookSpellCount(t)
	insert := func(id int32) { insertBookSpell(book, known, id, t) }
	if b.PowerCell > 0 && b.PowerCell < len(params) {
		for i := 1; i < len(skill); i++ {
			skill[i] = params[b.PowerCell]
		}
	}
	if mask, ok := b.knownMask(params); ok {
		*book, *known = sim.Spellbook{State: sim.BookPresent}, 0
		for id := int32(1); int(id) <= count; id++ {
			if mask&(uint32(1)<<uint(id)) != 0 {
				insert(id)
			}
		}
		for i := 1; i < len(skill) && b.KnownCell+i < len(params); i++ {
			skill[i] = params[b.KnownCell+i]
		}
	}
	fixed, ok := b.rowFor(typeID, face)
	if !ok {
		return
	}
	if fixed.Opens {
		book.State = sim.BookPresent
	}
	for _, id := range fixed.Spells {
		insert(id)
	}
	for i, v := range fixed.Skill {
		if v >= 0 && i < len(skill) {
			skill[i] = v
		}
	}
}

func bookSpell(rule sim.SpellRule) sim.BookSpell {
	entry := sim.BookSpell{Range: rule.MaxRange, ManaCost: uint16(rule.ManaCost)}
	if rule.Defensive {
		entry.Defensive = 1
	}
	return entry
}

// spellRules converts pkg/data's own loaded spell rows into pkg/sim's
// stdlib-only SpellRule record. It is sited HERE, in pkg/mapload, because
// pkg/sim may not import pkg/data (the determinism wall, AGENTS.md) and
// pkg/data may not import pkg/sim (the DAG's own other direction) —
// pkg/mapload is the one package this tree has that imports both, so the one
// place a []data.Spell becomes a []sim.SpellRule is here.
//
// ID IS THE SLICE'S OWN POSITION, one-based. data.LoadSpells walks a
// collection's entries 1..n-1 in order and returns one Spell per entry, with
// no id field of its own — the row's id is its own subscript, and that
// subscript is exactly the returned slice's index plus one, which is
// LoadSpells' own doc and not a fact restated here.
//
// EVERY OTHER FIELD IS A STRAIGHT CARRY, narrowed to SpellRule's own width
// where data.Spell carries a wider one — School and MaxRange are int32 in
// pkg/data and uint8 in pkg/sim, the byte form's own width (0127 T4) — on
// sightOf's and reachOf's own precedent (fromalm.go): the narrowing is
// applied here rather than refused, because no shipped spell's School or
// MaxRange approaches 256 and a refusal over that would turn every spell
// this build has ever loaded red for a reason a reader could learn nothing
// from.
func spellRules(spells []data.Spell) []sim.SpellRule {
	out := make([]sim.SpellRule, len(spells))
	for i, sp := range spells {
		out[i] = SpellRuleOf(uint16(i+1), sp)
	}
	return out
}

// SpellRuleOf converts one spell row to its rule under the given id.
func SpellRuleOf(id uint16, sp data.Spell) sim.SpellRule {
	rule := sim.SpellRule{
		ID:           id,
		Delivery:     sp.Delivery,
		EffectSpeed:  sp.EffectSpeed,
		Complication: uint8(sp.Complication),
		ManaCost:     sp.ManaCost,
		School:       uint8(sp.School),
		MaxRange:     uint8(sp.MaxRange),
		DamageMin:    sp.DamageMin,
		DamageMax:    sp.DamageMax,
		TargetsUnit:  sp.TargetsUnit,
		Damaging:     sp.Damaging,
		Defensive:    sp.Defensive,
		Restorative:  sp.Restorative,
		// The two shape columns, carried through unaltered: pkg/data reads them
		// off the row and this function is the one place they cross into pkg/sim.
		Area:            sp.Area,
		Distribution:    sp.Distribution,
		Radius:          sp.Radius,
		AreaDuration:    sp.AreaDuration,
		SpellDuration:   sp.SpellDuration,
		EffectKind:      sim.EffectKind(sp.Effect.Kind),
		EffectMode:      sim.EffectMode(sp.Effect.Mode),
		EffectMagnitude: sp.Effect.Magnitude,
		EffectDuration:  sp.Effect.Duration,
	}
	// Numerical modes store low16(16*N) in both games (MAGIC-397,
	// R2-ENGINE-697).
	if sp.Effect.Mode&(data.SpellEffectDuration|data.SpellEffectContinuous|data.SpellEffectCharges) != 0 {
		rule.EffectDuration = uint16(uint32(sp.Effect.Duration) << 4)
	}
	return rule
}

// SecondGameSpellArms gives each second-game row its arm and classifies its
// damage pair by that arm: the second game's Heal and Drain Life are rows 24
// and 26, not the first game's 6 and 11 (R2-ENGINE-019, R2-ENGINE-024).
func SecondGameSpellArms(rules []sim.SpellRule) {
	sim.AssignSecondGameArms(rules)
	for i := range rules {
		rules[i].Damaging, rules[i].Restorative = data.ClassifySpell(int(rules[i].Arm), rules[i].DamageMin, rules[i].DamageMax)
	}
}

// giveSpellArms gives the rows of t's table their arms: the second game's
// each its own, and a row a mod brings from the other game the arm it runs
// there.
func (t *Table) giveSpellArms(rows []sim.SpellRule) {
	if t.SpellArms != nil {
		t.SpellArms(rows)
	}
	game := SpellGameOf(t)
	sim.AssignBroughtArms(game, rows)
	for i := len(rules.SpellProfile(game)); i < len(rows); i++ {
		rows[i].Damaging, rows[i].Restorative = data.ClassifySpell(int(rows[i].Arm), rows[i].DamageMin, rows[i].DamageMax)
	}
}

// BringSpells is t with the rows of the Spells table that d brings from the
// other game laid past its own, each under its number of the catalog; t itself
// where d brings none. The game's load and the editor's pages read a brought
// spell by this one table.
func (t *Table) BringSpells(d mod.SpellData) *Table {
	if t == nil || t.Spells == nil {
		return t
	}
	game, rows, top := SpellGameOf(t), map[int]data.OverlayRow{}, 0
	for _, r := range d.Rows {
		if n, ok := rules.BroughtSpellNumber(game, r.Target); ok && r.Brings() {
			rows[n] = data.OverlayRow{Name: strings.ReplaceAll(rules.SpellKey(r.Target), "_", " "), Params: r.Table, Strings: []string{r.Effects.Val}}
			top = max(top, n)
		}
	}
	if len(rows) == 0 {
		return t
	}
	for n := len(rules.SpellProfile(game)) + 1; n < top; n++ {
		if _, held := rows[n]; !held && (n >= t.Spells.Len() || t.Spells.EntryName(n) == "") {
			rows[n] = data.OverlayRow{Params: slices.Clone(emptySpellRow[:]), Strings: []string{""}}
		}
	}
	own := *t
	own.Spells, own.Mods.Spells = data.NewRowOverlay(t.Spells, rows), d
	return &own
}

// BroughtSpellName is the name t's mods give the brought spell of number id,
// its catalog name where they give none, and "" for a number none brings.
func (t *Table) BroughtSpellName(id int) (name string) {
	if t == nil {
		return ""
	}
	for _, r := range t.Mods.Spells.Rows {
		if n, ok := rules.BroughtSpellNumber(SpellGameOf(t), r.Target); !ok || n != id || !r.Brings() {
			continue
		}
		if r.Name.Set {
			name = r.Name.Val
		} else if name == "" {
			name = strings.ReplaceAll(rules.SpellKey(r.Target), "_", " ")
		}
	}
	return name
}

// emptySpellRow is a row of the Spells table of a spell that does nothing.
var emptySpellRow = [mod.SpellColumns]int32{8: 1}

// spellsFor is the world's own spell table, resolved off t's Spells
// collection: the one call FromALMWith makes to decide what
// sim.NewStockedSpelledWorld's own last argument is.
func spellsFor(t *Table) []sim.SpellRule {
	return SpellRules(t)
}

// SpellRules exposes the exact installed spell table handed to a World. The
// character-generation preview needs the same rows before a mission world
// exists; keeping the conversion here prevents that presentation path from
// growing a second interpretation of pkg/data's spell columns.
func SpellRules(t *Table) []sim.SpellRule {
	if t == nil {
		return nil
	}
	if t.builtSpellRules != nil {
		return slices.Clone(t.builtSpellRules)
	}
	spells, err := data.LoadSpells(t.spells())
	if err != nil {
		return nil
	}
	maxDamage := int64(mod.SpellMaxDamage)
	if t.SpellArms != nil {
		maxDamage = 255
	}
	applyModSpells(t, spells, t.Mods.Spells, maxDamage)
	rules := spellRules(spells)
	t.giveSpellArms(rules)
	applyModSpellTargets(rules, spells, t.Mods.Spells)
	return rules
}

// SpellIDByToken is the id of the Spells row token names, a Weapon's or a
// Combat's SpellName with its underscores (data.FindByName). An empty token,
// which a weapon with no spell carries, a name of no row and a nil table
// answer false.
func SpellIDByToken(t *Table, token string) (uint16, bool) {
	row := data.FindByName(t.spells(), token)
	return uint16(row), row != data.NotFound
}
