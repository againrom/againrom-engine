package sim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"

	"againrom/pkg/itemvalue"
	"againrom/pkg/rules"
	"againrom/pkg/shopstock"
)

// WeaponSpellSource is the persisted provenance tag for Entity's cached
// weapon-spell pair. The numeric values are format 61's wire values.
type WeaponSpellSource uint8

const (
	WeaponSpellNone WeaponSpellSource = iota
	WeaponSpellItem
	WeaponSpellInnate
	WeaponSpellLegacy
)

func (s WeaponSpellSource) valid() bool { return s <= WeaponSpellLegacy }

// SecondaryDamage is the one active item-effect damage triple. Selector is
// the protection school: Fire through Astral are 0 through 4. Effect kinds
// 44..48 replace this whole value in stored effect order; they are not five
// independent components.
type SecondaryDamage struct {
	Base, Spread uint8
	Selector     uint8
}

func secondaryDamageFault(d SecondaryDamage) error {
	if d.Selector >= 5 {
		return fmt.Errorf("secondary-damage selector %d is not defined", d.Selector)
	}
	return nil
}

// ItemEffect is one ordered effect attached to an item instance: the persisted
// Effect value established by ITEM-EFFOBJ-072 and ITEM-EFFSAVE-077.
type ItemEffect = shopstock.Effect

// ItemInstance is one item object. Price is the signed value stored by the
// producer. Kind is the original Item+0x44 byte used by the stackability rule;
// value 3 identifies Potion objects. Effects is always owned by this value's
// container and must be deep-copied at transfer boundaries.
type ItemInstance struct {
	ObjectID SavedObjectID
	Code     uint16
	// Own is the number of the mod's own material the item is made of, 0 for a
	// shipped one (DIV-7503). Code then names the pair of the material's base.
	// Such an item always states its weight and, as equipment, its numbers:
	// the World's code tables hold neither.
	Own     uint16 `json:",omitempty"`
	Kind    uint8
	Effects []ItemEffect
	Price   int32
	// Weight is the signed per-unit Item+0x4a value (ITEM-STACK-003).
	// WeightPresent distinguishes explicit zero from native code-table fallback.
	Weight          int32
	WeightPresent   bool
	SourceEquipment SourceEquipment
	NativeRecord    *NativeItemRecord
	// LoadedWord is the Item's loaded bytes and its own capacity, which the
	// Inn's enchant step reads; a merge keeps the held piece's.
	LoadedWord itemvalue.Bytes `json:",omitempty"`
	// innMarked is the Russian enchant builder's mark of a worn candidate
	// (R2-ENGINE-3890, R2-ENGINE-3891). It is item state: the world byte form,
	// the pack and every bag copy carry it; SAV needs no field because a
	// multiplayer game has no save and load.
	innMarked bool
	// kit names the object to the hand sets of a hero; 0 names none. Every
	// move carries it and a marked item never joins a twin's cell.
	kit uint32
}

// InnMarked reports whether the Russian Inn enchant builder marked the item
// as a worn candidate (R2-ENGINE-3890, R2-ENGINE-3891).
func (i ItemInstance) InnMarked() bool { return i.innMarked }

// WithInnMarked returns i carrying the Russian Inn enchant mark marked.
func (i ItemInstance) WithInnMarked(marked bool) ItemInstance {
	i.innMarked = marked
	return i
}

// NativeItemRecord travels with an unregistered item after its ordinary
// record is observed. Gameplay fields and child values keep their own owners.
type NativeItemRecord struct {
	Class         uint8
	Token         SavedObjectToken
	F45, F46, F47 uint8
	F48           uint16
}

func cloneNativeItemRecord(v *NativeItemRecord) *NativeItemRecord {
	if v == nil {
		return nil
	}
	n := *v
	return &n
}

func nativeItemRecordEqual(a, b *NativeItemRecord) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// PlainItem constructs the form-60 and code-only producer representation.
func PlainItem(code uint16) ItemInstance { return ItemInstance{Code: code} }

// ValidateWeight checks the optional signed value's canonical representation.
func (i ItemInstance) ValidateWeight() error {
	if err := i.SourceEquipment.Validate(); err != nil {
		return err
	}
	if i.Code == 0 && (i.SourceEquipment.Class != 0 || i.ObjectID != 0) {
		return fmt.Errorf("sim: empty item has source equipment or object identity")
	}
	if i.NativeRecord != nil && (i.Code == 0 || i.ObjectID != 0 || i.NativeRecord.Class > SourceShield || i.NativeRecord.Token.T1C != 0) {
		return fmt.Errorf("sim: native Item record has no unregistered owner: code %04x, id %d, class %d, price word %d", i.Code, i.ObjectID, i.NativeRecord.Class, i.NativeRecord.Token.T1C)
	}
	return itemWeightFault(i.Code, i.WeightPresent, i.Weight)
}

// Clone returns a deep copy. A caller cannot mutate the source through the
// returned Effects slice.
func (i ItemInstance) Clone() ItemInstance {
	i.Effects = append([]ItemEffect(nil), i.Effects...)
	i.NativeRecord = cloneNativeItemRecord(i.NativeRecord)
	return i
}

// Empty reports the fixed-slot sentinel. An empty instance has no residue.
func (i ItemInstance) Empty() bool {
	return i.ObjectID == 0 && i.Code == 0 && i.Own == 0 && i.Kind == 0 && i.Price == 0 && len(i.Effects) == 0 && !i.WeightPresent && i.Weight == 0 && i.SourceEquipment == (SourceEquipment{}) && i.NativeRecord == nil && !i.innMarked
}

// HasEnchantment is the single read-only seam for presentation consumers.
// It deliberately answers only whether the ordered effect list is non-empty;
// stored value alone does not make an item enchanted.
func (i ItemInstance) HasEnchantment() bool { return len(i.Effects) != 0 }

// InnateWeapon reports a weapon the death drop leaves on the body: a source
// weapon whose definition is not suitable to carry.
func (i ItemInstance) InnateWeapon() bool { return i.innateWeapon() }

func (i ItemInstance) innateWeapon() bool {
	return i.SourceEquipment.Class == SourceWeapon && i.SourceEquipment.Definition.Present && i.SourceEquipment.Definition.Suitable == 0
}

// itemEffectsEqual compares the persisted Effect identity in stored order.
func itemEffectsEqual(a, b []ItemEffect) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if a[k] != b[k] {
			return false
		}
	}
	return true
}

// sameRetainedOperands compares two retained operand sets for a merge. Weapon
// W52 bytes 22 and 23, Item +0x68 and +0x69, take no part: the owner decided
// that equipment differing only there is one item to the player. A
// merge keeps the destination's two bytes and deletes the incoming Item with
// its own (ITEM-MERGE-129).
func sameRetainedOperands(a, b SourceEquipment) bool {
	a.Attack[22], a.Attack[23] = 0, 0
	b.Attack[22], b.Attack[23] = 0, 0
	return a == b
}

// ItemEqual is the equality of deals and loaded cells (ITEM-STACK-003,
// ITEM-EFFOBJ-072); two potions agree here in ordered effects and price. A
// pack merge follows UnitMerge: it keeps potions of different effects apart
// too (DIV-369) and reads no price for items that stack.
func ItemEqual(a, b ItemInstance) bool {
	// Deals and loaded cells keep distinct saved weight and equipment operands
	// apart, so no source value is merged away here.
	if a.Code != b.Code || a.Own != b.Own || a.innMarked != b.innMarked || a.WeightPresent != b.WeightPresent || a.Weight != b.Weight || !sameRetainedOperands(a.SourceEquipment, b.SourceEquipment) {
		return false
	}
	if a.Kind == 3 || b.Kind == 3 {
		return a.Kind == 3 && b.Kind == 3 && a.Price == b.Price && itemEffectsEqual(a.Effects, b.Effects)
	}
	aStackable := !a.HasEnchantment()
	bStackable := !b.HasEnchantment()
	if aStackable || bStackable {
		return aStackable && bStackable
	}
	return itemEffectsEqual(a.Effects, b.Effects)
}

// CanMergeItemValues is the scalar retention predicate of game's containers.
// Node identity and child lifetime belong to the caller's explicit graph.
func CanMergeItemValues(a, b ItemInstance, game rules.SpellGame) bool {
	return SameUnit(a, b, MergeUnit(game))
}

func nativeItemMergeEqual(a, b *NativeItemRecord) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	x, y := *a, *b
	x.Token.Identity, y.Token.Identity = 0, 0
	x.Token.RuntimeID, y.Token.RuntimeID = 0, 0
	return x == y
}

// JoinForm is incoming written in held's stored form, and whether that
// rewrite loses nothing. ITEM-STACK-003 compares neither the per-unit weight
// nor the definition blocks, and ITEM-MERGE-129 keeps the destination with its
// own weight. A value that is plain, or exactly what construct makes of its
// code, holds no saved operand, so it may take the form of a held item of the
// same constructed kind. The caller compares held with the rewritten value.
// construct fills a plain value's blocks and weight.
func JoinForm(held, incoming ItemInstance, construct func(ItemInstance) ItemInstance) (ItemInstance, bool) {
	if incoming.WeightPresent == held.WeightPresent && incoming.Weight == held.Weight && sameRetainedOperands(incoming.SourceEquipment, held.SourceEquipment) {
		return incoming, true
	}
	plain := incoming.Clone()
	plain.Weight, plain.WeightPresent, plain.SourceEquipment = 0, false, SourceEquipment{}
	built := construct(plain.Clone())
	if (incoming.WeightPresent || incoming.SourceEquipment.Class != 0) && (!ItemEqual(built, incoming) || built.Kind != incoming.Kind) {
		return incoming, false
	}
	if built.Kind != held.Kind {
		return incoming, false
	}
	plain.Weight, plain.WeightPresent, plain.SourceEquipment, plain.Kind = held.Weight, held.WeightPresent, held.SourceEquipment, held.Kind
	return plain, true
}

// EffectiveJoin is incoming written in held's stored form, and whether the two
// are one item to merging: equal under CanMergeItemValues once each plain
// value is read as the operands construct writes for its code. Unlike
// JoinForm it never lets a plain value stand for operands its constructor
// does not write, so items whose operands differ stay apart.
// The merge keeps the destination (ITEM-MERGE-129).
func EffectiveJoin(held, incoming ItemInstance, game rules.SpellGame, construct func(ItemInstance) ItemInstance) (ItemInstance, bool) {
	effective := func(v ItemInstance) ItemInstance {
		if v.WeightPresent || v.SourceEquipment.Class != 0 {
			return v
		}
		return construct(v.Clone())
	}
	if !CanMergeItemValues(effective(held), effective(incoming), game) {
		return incoming, false
	}
	v := incoming.Clone()
	v.Weight, v.WeightPresent, v.SourceEquipment, v.Kind = held.Weight, held.WeightPresent, held.SourceEquipment, held.Kind
	return v, CanMergeItemValues(held, v, game)
}

// CastSpell returns the first ordered kind-41 effect as spell id and signed
// power: the id is the operand's low byte, the power its signed high word
// (ITEM-CASTLINK-076).
func (i ItemInstance) CastSpell() (uint16, int32, bool) {
	spell, power, _, ok := i.castSpell()
	return spell, power, ok
}

// CastsOnStruck reports whether the item's spell goes on the struck unit
// without its area (DIV-7054).
func (i ItemInstance) CastsOnStruck() bool {
	_, _, onStruck, _ := i.castSpell()
	return onStruck
}

// CastChance is the per cent chance, 1 to 99, that a blow casts the item's
// spell; 0 when every blow that may cast it does (DIV-7156).
func (i ItemInstance) CastChance() int {
	for _, e := range i.Effects {
		if e.Kind == shopstock.CastKind {
			return shopstock.CastChance(shopstock.OperandLow(e.Operand))
		}
	}
	return 0
}

// CastMarked reports an item whose spell the original's files have no form
// for: a struck cast or one with a chance.
func (i ItemInstance) CastMarked() bool { return i.CastsOnStruck() || i.CastChance() != 0 }

func (i ItemInstance) castSpell() (spell uint16, power int32, onStruck, ok bool) {
	for _, e := range i.Effects {
		if e.Kind == 41 {
			spell, onStruck = shopstock.CastSpell(shopstock.OperandLow(e.Operand))
			return spell, shopstock.OperandPower(e.Operand), onStruck, true
		}
	}
	return 0, 0, false, false
}

func weaponPairPresent(e Entity) bool {
	return e.WeaponSpell != 0 || e.WeaponSpellLevel != 0
}

func normaliseWeaponSources(entities []Entity, equipment [][EquipSlots]ItemInstance) error {
	for i := range entities {
		spell, power, itemCast := equipment[i][slotWeapon].CastSpell()
		e := &entities[i]
		switch {
		case itemCast && !weaponPairPresent(*e) && e.WeaponSpellSource == WeaponSpellNone:
			e.WeaponSpell, e.WeaponSpellLevel, e.WeaponSpellSource = spell, power, WeaponSpellItem
		case itemCast && e.WeaponSpellSource == WeaponSpellNone:
			if e.WeaponSpell != spell || e.WeaponSpellLevel != power {
				return fmt.Errorf("entity %d weapon spell pair disagrees with its equipped item", e.ID)
			}
			e.WeaponSpellSource = WeaponSpellItem
		case weaponPairPresent(*e) && e.WeaponSpellSource == WeaponSpellNone:
			e.WeaponSpellSource = WeaponSpellLegacy
		}
		if err := validateWeaponSource(*e, equipment[i][slotWeapon]); err != nil {
			return fmt.Errorf("entity %d: %w", e.ID, err)
		}
	}
	return nil
}

func validateWeaponSource(e Entity, weapon ItemInstance) error {
	spell, power, itemCast := weapon.CastSpell()
	if !e.WeaponSpellSource.valid() {
		return fmt.Errorf("weapon-spell source %d is not defined", e.WeaponSpellSource)
	}
	switch e.WeaponSpellSource {
	case WeaponSpellNone:
		if weaponPairPresent(e) || itemCast {
			return fmt.Errorf("weapon-spell source None retains a spell")
		}
	case WeaponSpellItem:
		if !itemCast || e.WeaponSpell != spell || e.WeaponSpellLevel != power {
			return fmt.Errorf("weapon-spell source Item does not match the equipped item")
		}
	case WeaponSpellInnate, WeaponSpellLegacy:
		if !weaponPairPresent(e) {
			return fmt.Errorf("weapon-spell source %d has a zero pair", e.WeaponSpellSource)
		}
		if itemCast {
			return fmt.Errorf("weapon-spell source %d conflicts with an equipped item spell", e.WeaponSpellSource)
		}
	}
	return nil
}

func syncWeaponItem(e *Entity, weapon ItemInstance) {
	if spell, power, ok := weapon.CastSpell(); ok {
		e.WeaponSpell = spell
		e.WeaponSpellLevel = power
		e.WeaponSpellSource = WeaponSpellItem
	} else if e.WeaponSpellSource == WeaponSpellItem {
		e.WeaponSpell = 0
		e.WeaponSpellLevel = 0
		e.WeaponSpellSource = WeaponSpellNone
	}
}

// applyEquipmentItemState performs the state-0 consumers that are not part of
// a derived-sheet recompute. HealthMax and ManaMax still travel through
// pkg/data; their matching current-pool arms move here at the same equipment
// boundary. teachSpell is equip-only: removing the item never unlearns it.
func applyEquipmentItemState(e *Entity, removed, added ItemInstance, table []SpellRule, observation ...*damageObservation) {
	before := *e
	mage := isMage(*e)
	health, mana := itemPoolDelta(added, mage)
	oldHealth, oldMana := itemPoolDelta(removed, mage)
	e.setCurrentHealth(e.HP + health - oldHealth)
	// Only the direct health arm can wound. A removed maximum-health lift that
	// clamps the current health is a smaller pool, not a blow.
	if len(observation) != 0 && itemDirectHealthDelta(added) < itemDirectHealthDelta(removed) {
		observation[0].loss(before, *e, false)
	}
	next := e.Mana + mana - oldMana
	if next > e.MaxMana {
		next = max(e.MaxMana, e.Mana)
	}
	e.setCurrentMana(next)
	if mage {
		learnItemSpells(e, added, table)
	}
}

// itemDirectHealthDelta is the item's health-arm total, kind 6 alone.
func itemDirectHealthDelta(item ItemInstance) (health int32) {
	for _, effect := range item.Effects {
		if effect.Kind == 6 {
			health += ItemEffectScalar(effect)
		}
	}
	return health
}

func learnItemSpells(e *Entity, item ItemInstance, table []SpellRule) {
	for _, effect := range item.Effects {
		if effect.Kind != 42 {
			continue
		}
		spell := shopstock.OperandLow(effect.Operand)
		LearnBookSpell(e, spell, table)
	}
}

func itemPoolDelta(item ItemInstance, mage bool) (health, mana int32) {
	for _, effect := range item.Effects {
		scalar := ItemEffectScalar(effect)
		switch effect.Kind {
		case 6, 7:
			health += scalar
		case 9, 10:
			if mage {
				mana += scalar
			}
		}
	}
	return health, mana
}

// damageRangeKind is the effect `damage=a-b`: a and b-a, one byte each.
const damageRangeKind = 43

// ItemEffectScalar is the number an item's effect adds to its field. A damage
// range adds its first number alone (R2-ENGINE-6000, ITEM-EFFSYM-148).
func ItemEffectScalar(effect ItemEffect) int32 {
	if effect.Kind == damageRangeKind {
		return int32(shopstock.OperandBase(effect.Operand))
	}
	if effect.Mode == 0 || effect.Mode == 8 {
		return int32(effect.Operand)
	}
	return int32(int16(shopstock.OperandLow(effect.Operand)))
}

// ItemStack is one container cell: an item and how many of it the cell
// holds. The item's fields read through the embedded ItemInstance, so a new
// item field is one field on ItemInstance.
type ItemStack struct {
	ItemInstance
	Count uint32
}

// MarshalJSON writes the cell as one object with Count between Price and
// Weight, the order the World bytes and their hash have always carried. The
// item's own fields come from ItemInstance's reflected form; no field list
// is written here.
func (s ItemStack) MarshalJSON() ([]byte, error) {
	item, err := json.Marshal(s.ItemInstance)
	if err != nil {
		return nil, err
	}
	at := bytes.Index(item, []byte(`,"Weight":`))
	if at < 0 {
		return nil, fmt.Errorf("sim: item form has no Weight member")
	}
	out := make([]byte, 0, len(item)+20)
	out = append(out, item[:at]...)
	out = append(out, `,"Count":`...)
	out = strconv.AppendUint(out, uint64(s.Count), 10)
	return append(out, item[at:]...), nil
}

// StackItem constructs a container cell holding a copy of item.
func StackItem(item ItemInstance, count uint32) ItemStack {
	return ItemStack{ItemInstance: item.Clone(), Count: count}
}

// PlainStack is the compatibility constructor for code-only producers.
func PlainStack(code uint16, count uint32) ItemStack {
	return StackItem(PlainItem(code), count)
}

// Clone returns a deep copy of the stack and its item instance.
func (s ItemStack) Clone() ItemStack {
	s.ItemInstance = s.ItemInstance.Clone()
	return s
}

// Instance returns a copy of the item this cell holds.
func (s ItemStack) Instance() ItemInstance {
	return s.ItemInstance.Clone()
}

// StackStateEqual compares the complete persisted cell, including the stored
// price which ItemEqual deliberately ignores outside Potion stacking.
func StackStateEqual(a, b ItemStack) bool {
	x, y := a.ItemInstance, b.ItemInstance
	return a.Count == b.Count && x.ObjectID == y.ObjectID && x.Code == y.Code && x.Own == y.Own && x.Kind == y.Kind && x.Price == y.Price &&
		x.Weight == y.Weight && x.WeightPresent == y.WeightPresent && x.SourceEquipment == y.SourceEquipment && itemEffectsEqual(x.Effects, y.Effects) && nativeItemRecordEqual(x.NativeRecord, y.NativeRecord) && x.innMarked == y.innMarked && x.kit == y.kit
}

func cloneItems(in []ItemInstance) []ItemInstance {
	if len(in) == 0 {
		return nil
	}
	out := make([]ItemInstance, len(in))
	for k := range in {
		out[k] = in[k].Clone()
	}
	return out
}

func cloneStacks(in []ItemStack) []ItemStack {
	if len(in) == 0 {
		return nil
	}
	out := make([]ItemStack, len(in))
	for k := range in {
		out[k] = in[k].Clone()
	}
	return out
}

func cloneEquipment(in [EquipSlots]ItemInstance) [EquipSlots]ItemInstance {
	var out [EquipSlots]ItemInstance
	for k := range Worn(&in) {
		out[k] = in[k].Clone()
	}
	return out
}

func plainItems(codes []uint16) []ItemInstance {
	if len(codes) == 0 {
		return nil
	}
	out := make([]ItemInstance, 0, len(codes))
	for _, code := range codes {
		if code != 0 {
			out = append(out, PlainItem(code))
		}
	}
	return out
}

func rawPlainItems(codes []uint16) []ItemInstance {
	out := make([]ItemInstance, len(codes))
	for k, code := range codes {
		out[k] = PlainItem(code)
	}
	return out
}

func itemCodes(items []ItemInstance) []uint16 {
	if len(items) == 0 {
		return nil
	}
	out := make([]uint16, len(items))
	for k := range items {
		out[k] = items[k].Code
	}
	return out
}

func plainEquipment(codes [EquipSlots]uint16) [EquipSlots]ItemInstance {
	var out [EquipSlots]ItemInstance
	for k, code := range Worn(&codes) {
		if code != 0 {
			out[k] = PlainItem(code)
		}
	}
	return out
}

func equipmentCodes(items [EquipSlots]ItemInstance) [EquipSlots]uint16 {
	var out [EquipSlots]uint16
	for k := range Worn(&items) {
		out[k] = items[k].Code
	}
	return out
}

func equipmentItemsEmpty(items [EquipSlots]ItemInstance) bool {
	for _, item := range Worn(&items) {
		if !item.Empty() {
			return false
		}
	}
	return true
}

func itemHasMetadata(item ItemInstance) bool {
	return item.ObjectID != 0 || item.Kind != 0 || item.Price != 0 || len(item.Effects) != 0 || item.WeightPresent || item.Weight != 0 || item.SourceEquipment != (SourceEquipment{}) || item.NativeRecord != nil || item.innMarked
}

func itemsHaveMetadata(items []ItemInstance) bool {
	for _, item := range items {
		if itemHasMetadata(item) {
			return true
		}
	}
	return false
}

func equipmentHasMetadata(items [EquipSlots]ItemInstance) bool {
	for _, item := range Worn(&items) {
		if itemHasMetadata(item) {
			return true
		}
	}
	return false
}
