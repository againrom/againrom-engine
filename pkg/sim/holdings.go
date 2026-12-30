package sim

import (
	"slices"
	"strconv"

	"againrom/pkg/rules"
	"againrom/pkg/shopstock"
)

// Holdings are the things one unit wears and carries as scripts read them, on
// a map and in a town.
type Holdings struct {
	Worn   *[EquipSlots]ItemInstance
	Places []Position
	Pack   []ItemStack
	Single func(int, ItemInstance) bool
	// Start is the starting weapon a hero's figure holds before it is a thing
	// of his. Only its cell in a window names it.
	Start  func() *ItemInstance
	Words  ScriptWords
	Spells rules.SpellGame
}

// WatchHoldings keeps one detached copy for a page, including empty cells.
func (u *ScriptUnits) WatchHoldings(id uint32) func(*ScriptUnits) bool {
	v, ok := u.view(id)
	if !ok {
		return func(*ScriptUnits) bool { return true }
	}
	hero := u.w.permanentHero(v.e)
	worn, extra, pack := cloneEquipment(*v.worn), ClonePositions(v.places), cloneStacks(v.pack)
	return func(now *ScriptUnits) bool {
		n, ok := now.view(id)
		if !ok || now.w.permanentHero(n.e) != hero {
			return true
		}
		same := func(a, b ItemInstance) bool {
			return StackStateEqual(ItemStack{ItemInstance: a}, ItemStack{ItemInstance: b})
		}
		return !slices.EqualFunc(worn[:], n.worn[:], same) ||
			!slices.EqualFunc(extra, n.places, func(a, b Position) bool { return a.Slot == b.Slot && same(a.Item, b.Item) }) ||
			!slices.EqualFunc(pack, n.pack, StackStateEqual)
	}
}

// Items is how many things are worn or in the pack.
func (h Holdings) Items(worn bool) (n int) {
	if !worn {
		for i := range h.Pack {
			if !h.Pack[i].Empty() {
				n++
			}
		}
		return n
	}
	if h.Worn != nil {
		for slot := range h.Worn {
			if !h.Worn[slot].Empty() {
				n++
			}
		}
	}
	return n + len(h.Places)
}

func (h Holdings) find(ref rules.ItemRef) (item *ItemInstance, facts rules.ItemFacts) {
	if ref.Word != "" {
		if h.Words == nil {
			return nil, facts
		}
		named, ok := h.Words.Named(ref.Word)
		if !ok || named.Empty() {
			return nil, facts
		}
		return &named, rules.ItemFacts{Count: 1, Price: int64(named.Price)}
	}
	at, cell := ref.At, ref.Cell
	if !ref.Worn {
		for i := max(cell-1, 0); i < len(h.Pack); i++ {
			if cell > 0 && cell != i+1 {
				break
			}
			if h.Pack[i].Empty() {
				continue
			}
			if cell == i+1 || cell == 0 && at == 0 {
				item = &h.Pack[i].ItemInstance
				return item, rules.ItemFacts{Count: int64(max(h.Pack[i].Count, 1)), Price: int64(item.Price), Cell: int32(i + 1)}
			}
			at--
		}
		return nil, facts
	}
	worn := func(item *ItemInstance, place int) (*ItemInstance, rules.ItemFacts) {
		if ref.Change.Effect != 0 {
			if h.Words == nil || h.Single != nil && !h.Single(place, *item) {
				return nil, facts
			}
			made, _ := h.Words.Enchant(*item, ref.Change)
			if made.Empty() {
				return nil, facts
			}
			item = &made
		}
		return item, rules.ItemFacts{Count: 1, Price: int64(item.Price), Place: int32(place)}
	}
	if h.Worn != nil {
		for slot := range h.Worn {
			if h.Worn[slot].Empty() {
				continue
			}
			if cell == slot+1 || cell == 0 && at == 0 {
				return worn(&h.Worn[slot], slot+1)
			}
			at--
		}
	}
	for i := range h.Places {
		if cell == h.Places[i].Slot || cell == 0 && at == i {
			return worn(&h.Places[i].Item, h.Places[i].Slot)
		}
	}
	if cell == 1 && h.Start != nil {
		if start := h.Start(); start != nil {
			return worn(start, 1)
		}
	}
	return nil, facts
}

// Thing is a copy of the thing ref names, empty for none.
func (h Holdings) Thing(ref rules.ItemRef) ItemInstance {
	if item, _ := h.find(ref); item != nil {
		return item.Clone()
	}
	return ItemInstance{}
}

func (h Holdings) Item(ref rules.ItemRef) rules.ItemFacts {
	item, facts := h.find(ref)
	if item != nil && h.Words != nil {
		h.Words.ItemDetails(item, &facts)
	}
	return facts
}

func (h Holdings) ItemWord(ref rules.ItemRef) string {
	item, _ := h.find(ref)
	if item == nil || h.Words == nil {
		return ""
	}
	return h.Words.ItemWord(item)
}

func (h Holdings) ItemKind(ref rules.ItemRef) (string, bool) {
	item, _ := h.find(ref)
	if item == nil || h.Words == nil {
		return "", false
	}
	return h.Words.ItemKind(item)
}

func (h Holdings) EnchantChoices(ref rules.ItemRef, replace uint8) []rules.EnchantChoice {
	item, facts := h.find(ref)
	if item == nil || facts.Place == 0 || h.Words == nil || h.Single != nil && !h.Single(int(facts.Place), *item) {
		return nil
	}
	_, choices := h.Words.Enchant(*item, rules.Enchantment{Replace: replace})
	return choices
}

func (h Holdings) ItemEffects(ref rules.ItemRef) []rules.ItemEffect {
	item, _ := h.find(ref)
	if item == nil || len(item.Effects) == 0 {
		return nil
	}
	out := make([]rules.ItemEffect, 0, len(item.Effects))
	for _, effect := range item.Effects {
		row := WornEffectOf(effect.Kind)
		if row.Word == "" {
			continue
		}
		e := rules.ItemEffect{Kind: effect.Kind, Word: row.Word}
		switch {
		case row.Field == WornCast:
			spell, _ := shopstock.CastSpell(shopstock.OperandLow(effect.Operand))
			e.Text = spellWordOf(h.Spells, int(spell))
		case row.Field == WornTeach:
			e.Text = spellWordOf(h.Spells, int(shopstock.OperandLow(effect.Operand)))
		case row.Field == WornElement || row.BaseOnly:
			low := int(shopstock.OperandBase(effect.Operand))
			e.Text = strconv.Itoa(low) + "-" + strconv.Itoa(low+int(shopstock.OperandSpread(effect.Operand)))
		default:
			e.Number = int64(ItemEffectScalar(effect))
		}
		out = append(out, e)
	}
	return out
}

// CountItem is how many things called word are worn and in the pack. It is
// false for a word that names no item.
func (h Holdings) CountItem(word string) (int64, bool) {
	if h.Words == nil {
		return 0, true
	}
	named, known := h.Words.Named(word)
	if !known || named.Empty() {
		return 0, known
	}
	var n int64
	for i := range h.Pack {
		if h.Words.Same(&h.Pack[i].ItemInstance, &named) {
			n += int64(max(h.Pack[i].Count, 1))
		}
	}
	if h.Worn != nil {
		for slot := range h.Worn {
			if h.Words.Same(&h.Worn[slot], &named) {
				n++
			}
		}
	}
	for i := range h.Places {
		if h.Words.Same(&h.Places[i].Item, &named) {
			n++
		}
	}
	return n, true
}
