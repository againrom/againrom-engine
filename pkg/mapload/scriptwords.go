package mapload

import (
	"encoding/binary"
	"slices"
	"strconv"
	"strings"
	"sync"

	"againrom/pkg/data"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// scriptWords are the words of a World's units and items for its scripts,
// read from its tables and never from a shown name, so that machines of
// different languages agree. What it made of an item it keeps.
type scriptWords struct {
	table         *Table
	diff          Difficulty
	catalogueOnce sync.Once
	catalogue     itemCatalogue
	// items holds itemWords by itemKey, named an item by its word.
	items, named, offers sync.Map
	// creatures holds a sim.SpellCreature by the row it is built from, asked
	// the same by the rules.UnitName a script wrote.
	creatures, asked sync.Map
	bookOnce         sync.Once
	book             []uint16
}

// BookRows is the spell at each place of the book under the table's mods.
func (s *scriptWords) BookRows() []uint16 {
	s.bookOnce.Do(func() { s.book = SpellGameProfileOf(s.table).BookRows() })
	return s.book
}

type itemWords struct {
	word, kind string
	twoHanded  bool
}

// NewScriptWords is the words of t, its units of the normal difficulty.
func NewScriptWords(t *Table) sim.ScriptWords { return &scriptWords{table: t, diff: DifficultyNormal} }

func (s *scriptWords) Family(row int, person bool) (kind, typ string, tier int32) {
	if person {
		return personKind, personType(s.table, row), 0
	}
	return unitFamily(s.table, row)
}

func (s *scriptWords) ItemWord(item *sim.ItemInstance) string { return s.of(item).word }

func (s *scriptWords) ItemKind(item *sim.ItemInstance) (string, bool) {
	w := s.of(item)
	return w.kind, w.twoHanded
}

func (s *scriptWords) Named(word string) (sim.ItemInstance, bool) {
	if item, ok := s.named.Load(word); ok {
		return item.(sim.ItemInstance), true
	}
	item, ok := ItemByWord(word, s.table)
	if !ok {
		return sim.ItemInstance{}, false
	}
	if s.ItemWord(&item) == "" {
		item = sim.ItemInstance{}
	}
	s.named.Store(word, item)
	return item, true
}

// itemKey is what an item's words depend on.
func itemKey(item *sim.ItemInstance) string {
	b := make([]byte, 0, 64)
	b = binary.LittleEndian.AppendUint32(b, uint32(CodeOf(*item)))
	b = append(b, item.Kind)
	for _, e := range item.Effects {
		b = binary.LittleEndian.AppendUint32(append(b, e.Kind, e.Mode), e.Operand)
	}
	return string(b)
}

func (s *scriptWords) of(item *sim.ItemInstance) itemWords {
	key := itemKey(item)
	if held, ok := s.items.Load(key); ok {
		return held.(itemWords)
	}
	code := CodeOf(*item)
	w := itemWords{word: ItemWord(item, s.table), kind: itemKindWord(item, s.table)}
	if w.kind == "weapon" {
		slot, ok := EquipTarget(code, s.table)
		w.twoHanded = ok && TwoHanded(slot, code, s.table)
	}
	s.items.Store(key, w)
	return w
}

// Same reports that item is what named is: a thing of a mod or a piece with the
// same effects, or a carried item of the same row whatever its effects are.
func (s *scriptWords) Same(item, named *sim.ItemInstance) bool { return sameItem(item, named, s.table) }

func sameItem(item, named *sim.ItemInstance, t *Table) bool {
	code := CodeOf(*item)
	if code != CodeOf(*named) {
		return false
	}
	if slices.Equal(item.Effects, named.Effects) {
		return true
	}
	if code.Family() != data.ItemCarried {
		return false
	}
	_, itemThing := t.Mods.Things.of(code, item.Effects)
	_, namedThing := t.Mods.Things.of(code, named.Effects)
	return !itemThing && !namedThing
}

// ItemWord is the name ItemByWord reads as item, the same in every language:
// the key of a mod's thing, the row name of a carried item, or the name of a
// piece as the game's rows write it, with the effects of its own in braces. It
// is empty for an item no such name gives back.
func ItemWord(item *sim.ItemInstance, t *Table) string {
	if t == nil || item.Empty() {
		return ""
	}
	for _, word := range rowItemWords(item, t) {
		if read, ok := ItemByWord(word, t); ok && sameItem(item, &read, t) {
			return word
		}
	}
	return ""
}

// effectsCell writes the effects of a piece as ParseItemCell reads them. It is
// false for an effect with a mode or a value the cell has no plain form for.
func effectsCell(effects []sim.ItemEffect, t *Table) (string, bool) {
	cells := make([]string, len(effects))
	for i, e := range effects {
		row := sim.WornEffectOf(e.Kind)
		if row.Word == "" || e.Mode != 0 {
			return "", false
		}
		low, value := shopstock.OperandLow(e.Operand), ""
		switch {
		case row.Scalar():
			value = strconv.Itoa(int(int32(e.Operand)))
		case e.Kind == sim.ItemEffectCast:
			spell, _ := shopstock.CastSpell(low)
			value = spellToken(t, spell) + ":" + strconv.Itoa(int(e.Operand>>16))
		case e.Kind == sim.ItemEffectTeach:
			value = spellToken(t, low)
		default:
			base := int(shopstock.OperandBase(e.Operand))
			value = strconv.Itoa(base) + "-" + strconv.Itoa(base+int(shopstock.OperandSpread(e.Operand)))
		}
		cells[i] = row.Word + "=" + value
	}
	return "{" + strings.Join(cells, ",") + "}", true
}

// spellToken is the name SpellIDByToken reads as spell id.
func spellToken(t *Table, id uint16) string {
	if rows := t.spells(); rows != nil && int(id) < rows.Len() {
		return rows.EntryName(int(id))
	}
	return ""
}

var gearKindWords = [...]string{data.ItemWeapon: "weapon", data.ItemShield: "shield", data.ItemArmour: "armor"}
var carriedKindWords = [...]string{0: "other", 3: "potion", 4: "scroll", 5: "book"}

func KnownItemKind(word string) bool {
	return word != "" && (slices.Contains(gearKindWords[:], word) || slices.Contains(carriedKindWords[:], word))
}

func itemKindWord(item *sim.ItemInstance, t *Table) string {
	if family := CodeOf(*item).Family(); int(family) < len(gearKindWords) && gearKindWords[family] != "" {
		return gearKindWords[family]
	}
	kind := item.Kind
	if kind == 0 {
		kind = shopstock.MagicItemKind(carriedRowName(t, CodeOf(*item)))
	}
	if int(kind) < len(carriedKindWords) && carriedKindWords[kind] != "" {
		return carriedKindWords[kind]
	}
	return carriedKindWords[0]
}
