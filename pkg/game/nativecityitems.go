package game

import (
	"againrom/pkg/savedclass"
	"encoding/binary"
	"math"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// This file closes the item and spellbook remainder of DIV-889.
// city_inventory.go's own reader is this file's byte-shape reference
// (Piece.W52/W6A/W50, A52/A50, S50): SourceEquipment.Attack IS W52, .Defence
// IS W6A/A52/S50 and .OwnKind IS W50/A50 by that type's own doc comment, so
// the shapes agree by construction, not by parallel guesswork.

type nativeCityItemConstruction struct {
	Shape, Material uint8
	F48             uint16
}

// ITEM-PICT-051 and corrected ITEM-SCALE-017 assign C/A to Item+45/+46.
// ITEM-ARMFILL-032 establishes the same uncolumned F48 product for all three
// equipment classes. Match data's scale-table indices and ftol convention;
// a partial table cannot supply a source constructor's missing operand.
func nativeCityItemConstructionFor(code uint16, table *mapload.Table) (nativeCityItemConstruction, error) {
	c := data.ItemCode(code)
	if table == nil || table.Shapes == nil || table.Materials == nil ||
		c.C() >= table.Shapes.Len() || c.A() >= table.Materials.Len() ||
		len(table.Shapes.EntryDoubles(c.C())) < 9 || len(table.Materials.EntryDoubles(c.A())) < 9 {
		return nativeCityItemConstruction{}, originalCityUnsupportedf(
			"native city item code %d has no complete shape/material F48 constructor operands", code)
	}
	v := table.Materials.EntryDoubles(c.A())[8] * table.Shapes.EntryDoubles(c.C())[8]
	if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) < math.MinInt32 || math.Trunc(v) > math.MaxInt32 {
		return nativeCityItemConstruction{}, originalCityUnsupportedf(
			"native city item code %d has an unsupported F48 constructor product", code)
	}
	return nativeCityItemConstruction{Shape: uint8(c.C()), Material: uint8(c.A()), F48: uint16(int32(math.Trunc(v)))}, nil
}

// nativeCityItemObjects writes one record of count units of item through
// cityItemRecord as mission city objects: the Item, then each Effect and the
// owned Spell, to follow base objects. mint is the document's identity
// allocator; every token names owner.
func nativeCityItemObjects(base int, item sim.ItemInstance, count uint32, owner uint32, table *mapload.Table, mint func() uint32) ([]sav.CityObjectData, error) {
	var id sim.SavedObjectID
	row, effects, spell, err := cityItemRecord(sim.StackItem(item, count), table, func() (sim.SavedObjectID, sim.SavedObjectToken, error) {
		id++
		var token sim.SavedObjectToken
		_, err := binary.Decode(nativeCityToken(mint(), owner, 0, 0x21), binary.LittleEndian, &token)
		token.RuntimeID = 0 // no Item or Effect takes an id (SAV-1369)
		return id, token, err
	})
	if err != nil {
		return nil, originalCityUnsupportedf("native city item code %d has unsupported current operands: %v", item.Code, err)
	}
	v := row.Value
	token, _ := binary.Append(nil, binary.LittleEndian, row.Token)
	fields := make([]byte, 12)
	binary.LittleEndian.PutUint16(fields[0:2], v.Code)
	binary.LittleEndian.PutUint16(fields[2:4], uint16(v.Count))
	fields[4], fields[5], fields[6], fields[11] = v.Kind, row.F45, row.F46, row.F47
	binary.LittleEndian.PutUint16(fields[7:9], row.F48)
	binary.LittleEndian.PutUint16(fields[9:11], uint16(v.Weight))
	var derived []byte
	s := v.SourceEquipment
	switch s.Class {
	case sim.SourceWeapon:
		derived = append(append(append(derived, s.Attack[:]...), s.Defence[:]...), s.OwnKind)
	case sim.SourceArmor:
		derived = append(append(derived, s.Defence[:]...), s.OwnKind)
	case sim.SourceShield:
		derived = append(derived, s.Defence[:]...)
	}
	out := []sav.CityObjectData{{Class: savedItemClassName(s.Class), Item: &sav.CityItemData{Token: token, Fields: fields, Derived: derived}}}
	// ITEM-SAVE-014 / ITEM-EFFSAVE-077 place a counted, ordered list of
	// Effect references before the Item fields, outside its Derived tail.
	// Native item effects have state zero (SAV-776).
	for _, effect := range effects {
		effectFields := make([]byte, 7)
		effectFields[0], effectFields[1] = effect.Value.Kind, effect.Value.Mode
		binary.LittleEndian.PutUint32(effectFields[2:6], effect.Value.Operand)
		effectToken, _ := binary.Append(nil, binary.LittleEndian, effect.Token)
		out = append(out, sav.CityObjectData{Class: savedclass.EffectName, Effect: &sav.CityEffectData{Token: effectToken, Fields: effectFields}})
		out[0].Item.Effects = append(out[0].Item.Effects, uint16(base+len(out)))
	}
	if spell != nil {
		spellFields := nativeCitySpellFields(sim.SpellRule{ID: uint16(spell.Value.ID), MaxRange: spell.Value.Range,
			ManaCost: int32(spell.Value.ManaCost)}, spell.This)
		spellFields[2] = spell.Value.Defensive
		out = append(out, sav.CityObjectData{Class: "Spell", Spell: &sav.CitySpellData{Fields: spellFields}})
		out[0].Item.WeaponExtra = uint16(base + len(out))
	}
	return out, nil
}

// A saved owned Spell is current state. Only a freshly equipped weapon needs
// ITEM-SPELLMOVE-132's first-kind41 constructor; a carried weapon is unequipped.
// No matching Effect leaves an existing Spell intact, as sourcePrepareWeapon
// does. This edge is distinct from every Effect and spellbook object.
func nativeCityWeaponSpell(item sim.ItemInstance, equipped bool, table *mapload.Table) (sim.SourceItemSpell, error) {
	if item.SourceEquipment.Class != sim.SourceWeapon {
		return sim.SourceItemSpell{}, nil
	}
	if item.SourceEquipment.Spell.Present {
		return item.SourceEquipment.Spell, nil
	}
	if !equipped {
		return sim.SourceItemSpell{}, nil
	}
	for _, effect := range item.Effects {
		if effect.Kind != 41 {
			continue
		}
		id := uint8(shopstock.OperandLow(effect.Operand))
		// A first kind-41 effect with ID zero is an explicit empty
		// attachment. It is preserved as an Effect but creates no owned Spell,
		// matching SourceEquippedItem and the ordinary item reader.
		if id == 0 {
			return sim.SourceItemSpell{}, nil
		}
		rules := mapload.SpellRules(table)
		if int(id) > len(rules) || rules[id-1].ID != uint16(id) {
			return sim.SourceItemSpell{}, originalCityUnsupportedf(
				"native city weapon code %d has no installed Spells row for first kind41 id %d", item.Code, id)
		}
		fields := nativeCitySpellFields(rules[id-1], 0)
		return sim.SourceItemSpell{Present: true, ID: fields[0], Range: fields[1], Defensive: fields[2],
			ManaCost: binary.LittleEndian.Uint16(fields[3:5])}, nil
	}
	return sim.SourceItemSpell{}, nil
}

// nativeCitySpellFields builds the 9-byte Spell fields block, the same shape
// city_inventory.go's WeaponSpell reads (SavedSpell.ID/.Range/.Defensive/
// .ManaCost = fields[0]/[1]/[2]/[3:5]). Bytes 5:9 are this class's own
// identity: unlike every other identity-bearing class, Spell has no Token at
// all (CitySpellData carries only Fields), and city_semantic.go's own
// cityObjectIdentity reads a Spell's identity from exactly this slice
// ("obj.spell.fields[5:9]") rather than from a shared 37-byte head.
// remintCityIdentities refuses any identity-bearing object whose read-back
// identity is zero, so this needs a real, per-object-distinct value the same
// way nativeCityItemToken supplies one for Item/Weapon/Armor/Shield.
func nativeCitySpellFields(rule sim.SpellRule, identity uint32) []byte {
	f := make([]byte, 9)
	f[0] = uint8(rule.ID)
	f[1] = rule.MaxRange
	if rule.Defensive {
		f[2] = 1
	}
	binary.LittleEndian.PutUint32(f[5:9], identity)
	mana := rule.ManaCost
	if mana < 0 {
		mana = 0
	}
	if mana > 0xffff {
		mana = 0xffff
	}
	binary.LittleEndian.PutUint16(f[3:5], uint16(mana))
	return f
}

// nativeCityMemberSpells resolves member's KnownSpells bitmask against the
// installed Spells table through mapload.SpellRules, the same conversion
// chargen's own preview and the mission spell table both already use
// (pkg/mapload/spell.go). Bit N of KnownSpells names spell id N
// (spellbooks.go's savedSpellMembership: "mask |= 1 << spell.ID"), and id N
// is rules[N-1] (SpellRules' own one-based id, spellRules' own doc). ok is
// false only when a known bit names an id the installed table does not
// reach — every other outcome, including no known spells at all, is fine.
func nativeCityMemberSpells(member mapload.PartyMember, table *mapload.Table) ([]sim.SpellRule, bool) {
	if member.KnownSpells == 0 {
		return nil, true
	}
	rules := mapload.SpellRules(table)
	var out []sim.SpellRule
	for bit := uint(1); bit <= sim.BookWireSlots; bit++ {
		if member.KnownSpells&(uint32(1)<<bit) == 0 {
			continue
		}
		idx := int(bit) - 1
		if idx < 0 || idx >= len(rules) {
			return nil, false
		}
		out = append(out, rules[idx])
	}
	return out, true
}

// nativeCityEmptyContainerIndex is the insertion index of a constructor-built
// container, which an empty one still holds when it is saved (SAV-1472,
// SAV-670).
const nativeCityEmptyContainerIndex = 10000

// nativeCityAttachItems fills unit's equipment, container and spellbook
// fields from member's live worn/carried items and known spells, minting a
// fresh CityObjectData per item and per spell and appending each to objects.
// seq is a per-document counter so every minted identity stays distinct;
// (*CityProvenance).Marshal reassigns every identity before the bytes are
// final (remintCityIdentities), so these only need internal consistency, the
// same contract nativeCityIdentity's own doc states.
func nativeCityAttachItems(objects []sav.CityObjectData, unit *sav.CityUnitData, member mapload.PartyMember, table *mapload.Table, owner uint32, seq *int) ([]sav.CityObjectData, error) {
	// A retained source basis, an ordered pack without a current-load
	// snapshot and an invalid snapshot are written from the current items;
	// their source field and edge registry is not carried (DIV-6680).
	if member.Carry != nil && (member.Carry.OrderedStacks != nil || member.Carry.LiveLoad != nil) {
		// A member who played a mission carries the pack contents and worn
		// weight the simulation wrote at the return boundary.
		load := member.Carry.LiveLoad
		if load != nil && load.Validate() != nil {
			load = nil
		}
		return nativeCityAttachItemsConstruct(objects, unit, member, table, owner, seq, load, member.Carry.OrderedStacks, true)
	}
	return nativeCityAttachItemsConstruct(objects, unit, member, table, owner, seq, nil, nil, false)
}

func nativeCityAttachItemsConstruct(objects []sav.CityObjectData, unit *sav.CityUnitData, member mapload.PartyMember, table *mapload.Table, owner uint32, seq *int, current *sim.ActorLoadSnapshot, ordered []sim.ItemStack, currentBook bool) ([]sav.CityObjectData, error) {
	mint := func() uint32 {
		*seq++
		return nativeCityIdentity(4096 + *seq)
	}
	appendItem := func(item sim.ItemInstance, equipped bool, count uint32) (uint16, error) {
		if count == 0 || count > 65535 {
			return 0, originalCityUnsupportedf("native city item count is outside uint16")
		}
		// This path writes current native state, not a retained source document.
		// ObjectID belongs to the in-memory graph that supplied the item and has
		// no saved field/edge registry here. Preserve current values and effects,
		// but let this producer mint the SAV identity instead of treating the
		// runtime handle as an imported object.
		item = item.Clone()
		item.ObjectID = 0
		spell, err := nativeCityWeaponSpell(item, equipped, table)
		if err != nil {
			return 0, err
		}
		extra := 1
		if spell.Present {
			extra++
		}
		if len(objects) > 65535-extra || len(item.Effects) > 65535-extra-len(objects) {
			return 0, originalCityUnsupportedf("native city item effects exceed the object reference range")
		}
		item.SourceEquipment.Spell = spell
		written, err := nativeCityItemObjects(len(objects), item, count, owner, table, mint)
		if err != nil {
			return 0, err
		}
		objects = append(objects, written...)
		ref := uint16(len(objects) - len(written) + 1)
		return ref, nil
	}
	unit.Equipment = make([]uint16, 13)
	for i, item := range mapload.MemberItemEquipment(member, table) {
		if item.Code == 0 {
			continue
		}
		item = mapload.SourceConstructedItem(item, table)
		ref, err := appendItem(item, true, 1)
		if err != nil {
			return nil, err
		}
		switch i + 1 {
		case 1:
			unit.Reference74 = ref
		case 2:
			unit.Reference78 = ref
		default:
			unit.Equipment[i] = ref
		}
	}

	carried := ordered
	if current == nil && ordered == nil {
		carried = sim.FoldItems(mapload.MemberCarriedItems(member, table))
	}
	// DIV-895
	unit.ContainerFlag = 1
	var totalWeight int32
	for _, stack := range carried {
		item := stack.Instance()
		if item.Code == 0 {
			continue
		}
		item = mapload.SourceConstructedItem(item, table)
		// A stack is written in records of at most the count field's width;
		// an empty stack writes none.
		for left := stack.Count; left > 0; {
			count := min(left, 65535)
			left -= count
			ref, err := appendItem(item, false, count)
			if err != nil {
				return nil, err
			}
			unit.Container = append(unit.Container, ref)
			totalWeight += int32(int16(binary.LittleEndian.Uint16(objects[ref-1].Item.Fields[9:11]))) * int32(count)
		}
	}
	// A container holding nothing keeps the constructor's insertion index; one
	// that received items on this path has no source index to carry.
	unit.ContainerTails = [2]uint32{0, uint32(totalWeight)}
	if len(unit.Container) == 0 {
		unit.ContainerTails[0] = nativeCityEmptyContainerIndex
	}
	// A load snapshot that disagrees with the ordered contents is stale; the
	// container keeps the total of the written contents (DIV-6680).
	if current != nil && totalWeight == current.Inventory.Accumulator && (current.Inventory.ContainerPresent || len(carried) == 0) {
		unit.ContainerFlag = 0
		if current.Inventory.ContainerPresent {
			unit.ContainerFlag = 1
		}
		unit.ContainerTails = [2]uint32{current.Inventory.InsertIndex, uint32(current.Inventory.Accumulator)}
	}

	// A current book that does not validate still writes its known slots; an
	// unlearned slot's parameters have no record (DIV-6688).
	if currentBook && member.Book.State != sim.BookLegacy {
		if !member.Book.HasInstances() {
			return objects, nil
		}
		unit.SpellbookFlag = 1
		for i, slot := range member.Book.Slots {
			if member.KnownSpells&(uint32(1)<<uint(i+1)) == 0 {
				continue
			}
			for len(unit.Spells) <= i {
				unit.Spells = append(unit.Spells, 0)
			}
			fields := make([]byte, 9)
			fields[0], fields[1], fields[2] = byte(i+1), slot.Range, slot.Defensive
			binary.LittleEndian.PutUint16(fields[3:5], slot.ManaCost)
			binary.LittleEndian.PutUint32(fields[5:9], mint())
			objects = append(objects, sav.CityObjectData{Class: "Spell", Spell: &sav.CitySpellData{Fields: fields}})
			unit.Spells[i] = uint16(len(objects))
		}
		unit.SpellbookCount = uint32(len(unit.Spells)) + 1
		return objects, nil
	}
	rules, ok := nativeCityMemberSpells(member, table)
	if !ok {
		return nil, originalCityUnsupportedf(
			"native city save has no installed Spells row to bind %s's known spell", member.Name)
	}
	if len(rules) > 0 || member.SpellbookRestored && member.SpellbookPresent {
		if len(objects) > 65535-len(rules) {
			return nil, originalCityUnsupportedf("native city spellbook exceeds the object reference range")
		}
		unit.SpellbookFlag = 1
		// city.go's own reader (cityCharacterDescriptor) requires slot N to
		// hold spell ID N exactly ("int(id) != slot+1" refuses otherwise):
		// this is a POSITIONAL array indexed by id-1, not a compacted list in
		// bit order, so a spellbook with IDs {1,6,12,...} needs five empty
		// (zero-reference, ref(0)==nil, skipped) slots between id 1 and id 6.
		widest := 0
		for _, rule := range rules {
			if int(rule.ID) > widest {
				widest = int(rule.ID)
			}
		}
		unit.Spells = make([]uint16, widest)
		for _, rule := range rules {
			objects = append(objects, sav.CityObjectData{Class: "Spell", Spell: &sav.CitySpellData{Fields: nativeCitySpellFields(rule, mint())}})
			unit.Spells[rule.ID-1] = uint16(len(objects))
		}
		unit.SpellbookCount = uint32(len(unit.Spells)) + 1
	}
	return objects, nil
}
