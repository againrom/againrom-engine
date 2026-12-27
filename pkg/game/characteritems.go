package game

import (
	"fmt"
	"math"

	"againrom/pkg/data"
	"againrom/pkg/formats/a2c"
	"againrom/pkg/formats/alch"
	"againrom/pkg/formats/itemrec"
	"againrom/pkg/mapload"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// storedItems is what a character file holds of the hero's items: the
// twelve worn slots, slot 1 first, and the carried stacks.
type storedItems struct {
	worn    [sim.EquipSlots]sim.ItemInstance
	carried []sim.ItemStack
	// at is the pack's insert index an archived hero states.
	at sim.PackIndex
}

// The A +0x2f values: a new file joins with the stored statistics and
// skill (bit 0, R2-SESSION-670, R2-ENGINE-2630); the server's write stores 4
// and the next join loads the file's items (R2-SESSION-514).
const (
	newSecondCharacter     = 5
	writtenSecondCharacter = 4
	joinsFromChoices       = 1
)

// newFirstCharacterFlags is a new first-game file's flags: bit 0 the short
// form, bit 2 Play (HERO-241).
const newFirstCharacterFlags = 5

// maxStoredItems bounds the items D and F may hold together, counting every
// unit of a stack, before the party expands them.
const maxStoredItems = 4096

// storedSpells are the spells section E +0x18 names: bits 1 to 29
// (R2-SESSION-517) and those of the spells a mod brings into t.
func storedSpells(t *mapload.Table) uint32 {
	return uint32(1)<<(sim.BookIDs+1) - 2 | sim.BroughtSpells(mapload.SpellGameOf(t), mapload.SpellRules(t))
}

// partyItems is what member holds: worn instances and folded carried stacks.
func partyItems(member mapload.PartyMember, t *mapload.Table) *storedItems {
	return &storedItems{worn: mapload.MemberItemEquipment(member, t), carried: sim.FoldItems(mapload.MemberCarriedItems(member, t))}
}

// generatedItems is the generator's hero's items for res, the preview hero
// of the second game's Accept (R2-SESSION-672); no party holds nothing.
func (f *FrontEnd) generatedItems(res ui.ChargenResult) *storedItems {
	party := f.generatorParty(res)
	if len(party) == 0 {
		return &storedItems{}
	}
	return partyItems(party[0], f.Table)
}

// generatedFace is the generated hero's face, 1 with no party.
func (f *FrontEnd) generatedFace(res ui.ChargenResult) int {
	if party := f.generatorParty(res); len(party) > 0 {
		return party[0].FigureFace
	}
	return 1
}

// generatedSkillXP is the generator's hero's skill experience, skill 1
// first: each skill's experience at the level the generator trains it to,
// which a new second-game file's E holds (R2-ENGINE-3730, Medium for the
// values).
func (f *FrontEnd) generatedSkillXP(res ui.ChargenResult) [5]uint32 {
	var xp [5]uint32
	party := f.generatorParty(res)
	if len(party) == 0 {
		return xp
	}
	for i := range xp {
		xp[i] = uint32(data.SkillXPFor(party[0].Hero.Skill[data.SkillBlade+int32(i)]))
	}
	return xp
}

// recordEffects is an item's effects as a record holds them.
func recordEffects(effects []sim.ItemEffect) []itemrec.Effect {
	var out []itemrec.Effect
	for _, e := range effects {
		out = append(out, itemrec.Effect{Tag: e.Kind, Value: uint8(shopstock.OperandLow(e.Operand)), Extra: shopstock.RecordExtra(e.Kind, e.Operand)})
	}
	return out
}

// recordItem is the item a record names, built as a fresh item of its word;
// a record's effects replace the word's and reprice it, and a stored price,
// where the game's reader keeps one, replaces the price.
func recordItem(word uint16, effects []itemrec.Effect, price *uint32, t *mapload.Table) sim.ItemInstance {
	if word == 0 {
		return sim.ItemInstance{}
	}
	item := mapload.ItemInstanceFromCode(word, t)
	if len(effects) > 0 {
		item.Effects = nil
		for _, e := range effects {
			item.Effects = append(item.Effects, sim.ItemEffect{Kind: e.Tag, Operand: shopstock.RecordOperand(e.Tag, e.Value, e.Extra)})
		}
		item.Price = mapload.RepriceItemInstance(item, t)
	}
	if price != nil {
		item.Price = int32(*price)
	}
	return mapload.SourceConstructedItem(item, t)
}

// secondRecords are D's twelve records and F's records of items.
func secondRecords(items *storedItems) (worn, bag []byte, err error) {
	rec := func(item sim.ItemInstance, count uint32) (a2c.Item, error) {
		if count > math.MaxUint16 {
			return a2c.Item{}, fmt.Errorf("a stack of %d items does not fit its record", count)
		}
		return a2c.Item{Word: item.Code, Kind: item.Kind, Count: uint16(count), Price: uint32(item.Price), Effects: recordEffects(item.Effects)}, nil
	}
	var d, fs []a2c.Item
	for _, item := range sim.Worn(&items.worn) {
		r, _ := rec(item, 1)
		d = append(d, r)
	}
	for _, s := range items.carried {
		r, err := rec(s.Instance(), s.Count)
		if err != nil {
			return nil, nil, err
		}
		fs = append(fs, r)
	}
	if worn, err = a2c.EncodeItems(d); err == nil {
		bag, err = a2c.EncodeItems(fs)
	}
	return worn, bag, err
}

// lowered are s as the session server's load leaves them.
func (s *storedItems) lowered(t *mapload.Table) *storedItems {
	out := &storedItems{at: s.at}
	for i, item := range sim.Worn(&s.worn) {
		out.worn[i] = mapload.LowerOverCapacity(item, t)
	}
	for _, c := range s.carried {
		out.carried = append(out.carried, sim.StackItem(mapload.LowerOverCapacity(c.Instance(), t), c.Count))
	}
	return out
}

// secondFileItems reads D and F as they stand; a D record past the twelfth and more than
// maxStoredItems items are refused.
func secondFileItems(worn, bag []byte, t *mapload.Table) (*storedItems, error) {
	d, err := a2c.DecodeItems(worn)
	if err != nil {
		return nil, err
	}
	if len(d) > a2c.WornRecords {
		return nil, fmt.Errorf("section D holds %d records, past %d", len(d), a2c.WornRecords)
	}
	out := &storedItems{}
	total := len(d)
	for i, r := range d {
		out.worn[i] = recordItem(r.Word, r.Effects, nil, t)
	}
	if bag == nil {
		return out, nil
	}
	fs, err := a2c.DecodeItems(bag)
	if err != nil {
		return nil, err
	}
	for _, r := range fs {
		if r.Word != 0 && r.Count != 0 {
			if total += int(r.Count); total > maxStoredItems {
				return nil, fmt.Errorf("sections D and F hold more than %d items", maxStoredItems)
			}
			out.carried = append(out.carried, sim.StackItem(recordItem(r.Word, r.Effects, nil, t), uint32(r.Count)))
		}
	}
	return out, nil
}

// firstLong is l with the money, the creation bytes and the worn entries of
// items, each with the base pairs of its word in t, and archive after the
// payload's Player bytes; each occupied slot dword holds 1 (DIV-6999).
func firstLong(l alch.Long, c alch.Character, money uint32, tally sim.PlayerTally, items *storedItems, archive []byte, t *mapload.Table) alch.Long {
	l.Money = money
	l.SetPayload(money, archive)
	l.SetCounts([3]uint32{tally.Monsters, tally.Players, tally.Deaths})
	at := alch.CreationAt
	for _, s := range c.Stats {
		l.Rows[at], l.Rows[at+1], l.Rows[at+2], l.Rows[at+3] = byte(s), byte(s>>8), byte(s>>16), byte(s>>24)
		at += 4
	}
	copy(l.Rows[at:], c.Store90[:])
	for i, item := range sim.Worn(&items.worn) {
		l.Slots[i], l.Items[i] = 0, alch.Item{}
		if item.Code != 0 {
			l.Slots[i], l.Items[i] = 1, alch.NewItem(item.Code, uint32(item.Price), storedBasePairs(itemTemplateCode(t, data.ItemCode(item.Code)), t), recordEffects(item.Effects))
		}
	}
	return l
}

// firstItems are the long form's worn entries, each a count of 1; the
// carried items are in the archive alone (HERO-247).
func firstItems(l alch.Long, t *mapload.Table) (*storedItems, error) {
	out := &storedItems{}
	for i, s := range l.Slots {
		if s == 0 {
			continue
		}
		price, has, effects, err := l.Items[i].Parse()
		if err != nil {
			return nil, err
		}
		var p *uint32
		if has {
			p = &price
		}
		out.worn[i] = recordItem(l.Items[i].Word, effects, p, t)
	}
	return out, nil
}

// skillSlot is the chosen skill as both files store it, the skill slot
// 1..5; skillChoice is the generator's choice a stored slot names, the first
// for any other value.
func skillSlot(res ui.ChargenResult) uint8 {
	return uint8(data.SkillBlade + int32(chargenChoiceIndex(res, chargenChoiceSkill)))
}

func skillChoice(slot uint32) int {
	if slot > uint32(data.SkillGeneral) && slot < uint32(data.SkillSlots) {
		return int(slot) - int(data.SkillBlade)
	}
	return 0
}
