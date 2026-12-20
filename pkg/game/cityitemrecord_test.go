package game

import (
	"encoding/binary"
	"fmt"
	"reflect"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// nativeCityItemObject writes one unit of item, which has no Effect or owned
// Spell, through the mission city save's item step under identity.
func nativeCityItemObject(item sim.ItemInstance, identity, owner uint32, table *mapload.Table) (sav.CityObjectData, error) {
	objects, err := nativeCityItemObjects(0, item, 1, owner, table, func() uint32 { return identity })
	if err != nil {
		return sav.CityObjectData{}, err
	}
	return objects[0], nil
}

// nativeCityItemToken is the head the mission city save writes for an Armor
// record of definition row and price.
func nativeCityItemToken(identity, owner uint32, row byte, price int32) []byte {
	obj, err := nativeCityItemObject(sim.ItemInstance{Code: 0x0201, Price: price, WeightPresent: true,
		SourceEquipment: sim.SourceEquipment{Class: sim.SourceArmor, DefinitionRow: row}}, identity, owner, nil)
	if err != nil {
		panic(err)
	}
	return obj.Item.Token
}

// cityItemView is an Item record without the save's own identities: class,
// head words, fields, class tail, and each Effect's and the owned Spell's
// values.
type cityItemView struct {
	Class              string
	T0C, T0E, T1C      uint32
	Code, Count, Kind  uint32
	F45, F46, F47, F48 uint32
	Weight             uint32
	Derived            string
	Effects            [][4]uint32
	Spell              []uint32
}

func townCityItemViews(t *testing.T, doc *sav.DocumentData) map[uint32]cityItemView {
	t.Helper()
	value := func(r *sav.DocumentRecordData, name string) uint32 {
		v, err := savedStructureValue(r, name)
		if err != nil {
			t.Fatalf("%s record: %v", r.Class, err)
		}
		return v
	}
	raw := func(r *sav.DocumentRecordData, name string, size int) []byte {
		b, err := savedObjectRaw(r, name, size)
		if err != nil {
			t.Fatalf("%s record: %v", r.Class, err)
		}
		return b
	}
	out := map[uint32]cityItemView{}
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if r.Class != "Item" && !equipmentRecordClass(r.Class) {
			continue
		}
		v := cityItemView{Class: r.Class, T0C: value(r, "T0C"), T0E: value(r, "T0E"), T1C: value(r, "T1C"),
			Code: value(r, "F40"), Count: value(r, "F42"), Kind: value(r, "F44"), F45: value(r, "F45"),
			F46: value(r, "F46"), F47: value(r, "F47"), F48: value(r, "F48"), Weight: value(r, "F4A")}
		switch r.Class {
		case "Weapon":
			v.Derived = fmt.Sprintf("%x%x%02x", raw(r, "W52", 24), raw(r, "W6A", 22), value(r, "W50"))
		case "Armor":
			v.Derived = fmt.Sprintf("%x%02x", raw(r, "A52", 22), value(r, "A50"))
		case "Shield":
			v.Derived = fmt.Sprintf("%x", raw(r, "S50", 22))
		}
		refs, _ := savedObjectRefs(r, "Effects")
		for _, ref := range refs {
			e := &doc.Objects[ref-1]
			v.Effects = append(v.Effects, [4]uint32{value(e, "T0E"), value(e, "E3C"), value(e, "E3D"), value(e, "E40")})
		}
		if refs, _ := savedObjectRefs(r, "WeaponSpell"); len(refs) == 1 && refs[0] != 0 {
			s := &doc.Objects[refs[0]-1]
			v.Spell = []uint32{value(s, "S08"), value(s, "S09"), value(s, "S0A"), value(s, "S0C")}
		}
		out[v.Code] = v
	}
	return out
}

func missionCityItemViews(objects []sav.CityObjectData) map[uint32]cityItemView {
	u16 := func(b []byte) uint32 { return uint32(binary.LittleEndian.Uint16(b)) }
	out := map[uint32]cityItemView{}
	for _, obj := range objects {
		it := obj.Item
		if it == nil {
			continue
		}
		f := it.Fields
		v := cityItemView{Class: obj.Class, T0C: uint32(it.Token[16]), T0E: u16(it.Token[17:19]),
			T1C: binary.LittleEndian.Uint32(it.Token[25:29]), Code: u16(f[0:2]), Count: u16(f[2:4]),
			Kind: uint32(f[4]), F45: uint32(f[5]), F46: uint32(f[6]), F47: uint32(f[11]), F48: u16(f[7:9]),
			Weight: u16(f[9:11]), Derived: fmt.Sprintf("%x", it.Derived)}
		for _, ref := range it.Effects {
			e := objects[ref-1].Effect
			v.Effects = append(v.Effects, [4]uint32{u16(e.Token[17:19]), uint32(e.Fields[0]), uint32(e.Fields[1]),
				binary.LittleEndian.Uint32(e.Fields[2:6])})
		}
		if it.WeaponExtra != 0 {
			s := objects[it.WeaponExtra-1].Spell.Fields
			v.Spell = []uint32{uint32(s[0]), uint32(s[1]), uint32(s[2]), u16(s[3:5])}
		}
		out[v.Code] = v
	}
	return out
}

// The town save and the mission city save write each Item through one
// record step: an equipment Item without shape/material operands writes
// zero constructor fields, a plain Item without a weight writes 1, an
// equipment Item without a weight or with unsupported retained Effect state
// and an equipment code without a class write as the town save writes them,
// and Effect and owned Spell records carry the same values.
func TestCityItemRecordIsOneForTownAndMissionSaves(t *testing.T) {
	member := mapload.PartyMember{ID: "hero", CarriedItems: []sim.ItemInstance{
		{Code: 0x9167, Kind: 2, Price: 40, Weight: -9, WeightPresent: true, Effects: []sim.ItemEffect{{Kind: 41, Operand: 25}},
			SourceEquipment: sim.SourceEquipment{Class: sim.SourceWeapon, DefinitionRow: 7, OwnKind: 4,
				Attack: [24]byte{11, 0, 14: 3}, Defence: [22]byte{6},
				Spell: sim.SourceItemSpell{Present: true, ID: 25, Range: 33, Defensive: 7, ManaCost: 0xfffd}}},
		{Code: 0x0e14, Kind: 5, Price: 60, Effects: []sim.ItemEffect{{Kind: 42, Mode: 1, Operand: 8}}},
		{Code: 0x0201, Kind: 1, SourceEquipment: sim.SourceEquipment{Class: sim.SourceArmor, Defence: [22]byte{3}, EffectsUnsupported: true}},
		{Code: 0x9168, Kind: 2},
	}}
	p, err := newCityObjectProjection(nil, []mapload.PartyMember{member}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b := &generatedDocumentBuilder{nextKey: 0x51000000}
	if err := p.emit(b, &currentActionData{}); err != nil {
		t.Fatalf("town save: %v", err)
	}
	var unit sav.CityUnitData
	seq := 0
	objects, err := nativeCityAttachItems(nil, &unit, member, nil, 0x30, &seq)
	if err != nil {
		t.Fatalf("mission city save: %v", err)
	}
	town, mission := townCityItemViews(t, &b.doc), missionCityItemViews(objects)
	if len(town) != len(member.CarriedItems) || !reflect.DeepEqual(town, mission) {
		t.Fatalf("town records\n%+v\nmission records\n%+v", town, mission)
	}
	weapon, plain, armor, unclassed := town[0x9167], town[0x0e14], town[0x0201], town[0x9168]
	if weapon.F45|weapon.F46|weapon.F48 != 0 || weapon.T0C != 7 || weapon.Effects[0][0] != 0x21 ||
		!reflect.DeepEqual(weapon.Spell, []uint32{25, 33, 7, 0xfffd}) {
		t.Fatalf("weapon without constructor operands: %+v", weapon)
	}
	if plain.Weight != 1 || plain.Class != "Item" || plain.Effects[0] != [4]uint32{0x21, 42, 1, 8} {
		t.Fatalf("weightless plain Item: %+v", plain)
	}
	if armor.Class != "Armor" || armor.Weight != 0 || armor.T0C != 1 {
		t.Fatalf("weightless Armor with unsupported Effect state: %+v", armor)
	}
	if unclassed.Class != "Item" || unclassed.Weight != 1 || unclassed.T0C != 0 {
		t.Fatalf("equipment code without a class: %+v", unclassed)
	}
}
