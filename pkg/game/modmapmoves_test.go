package game

import (
	"bytes"
	"encoding/binary"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
)

func TestModMapMovesTranslatesOwnBuildingAndItem(t *testing.T) {
	tab := fixtureItemTable(10, 5, 5)
	f := itemFront(tab)
	f.Structures = &terrain.StructureSet{}
	f.Structures.Classes[64] = &terrain.StructureClass{ID: 64, Name: "Base"}

	firstItem := testRow("first_mail", "body", "Soft Mail")
	firstItem.Mod = "first"
	secondItem := testRow("second_mail", "body", "Soft Mail")
	secondItem.Mod = "second"

	firstStruct := mod.NewStructure("first_tower", "First tower", "a.png", 1, 1)
	firstStruct.Mod = "first"
	secondStruct := mod.NewStructure("second_tower", "Second tower", "b.png", 1, 1)
	secondStruct.Mod = "second"

	structIDs, err := modClassIDs(firstFreeStructureID(f.Structures, tab.Buildings), 2, structureClassKind.noun, structureClassKind.behaviour)
	if err != nil {
		t.Fatal(err)
	}
	structAlone, structWhole := structIDs[0], structIDs[1]
	itemAlone := data.ComposeItemCode(data.ModItemMaterial, mod.ItemSlots["body"], data.ModItemShape, tab.Armors.Len())
	itemWhole := data.ComposeItemCode(data.ModItemMaterial, mod.ItemSlots["body"], data.ModItemShape, tab.Armors.Len()+1)

	base, err := alm.NewMap(alm.DefaultNewMap())
	if err != nil {
		t.Fatal(err)
	}
	obj := make([]byte, alm.ObjectSize)
	binary.LittleEndian.PutUint32(obj[alm.ObjectX:], 2<<8)
	binary.LittleEndian.PutUint32(obj[alm.ObjectY:], 2<<8)
	binary.LittleEndian.PutUint32(obj[alm.ObjectKind:], uint32(structAlone))

	sack := make([]byte, alm.LootHeadWide+alm.LootElementSize)
	binary.LittleEndian.PutUint32(sack[alm.LootCount:], 1)
	binary.LittleEndian.PutUint32(sack[alm.LootX:], 3<<8)
	binary.LittleEndian.PutUint32(sack[alm.LootY:], 3<<8)
	binary.LittleEndian.PutUint32(sack[alm.LootHeadWide+alm.LootElementCode:], uint32(itemAlone))

	raw := base.Write()
	orig := append([]byte(nil), raw[:alm.FileHeaderSize]...)
	// Each record keeps its header; a replaced payload also sets its size.
	at := alm.FileHeaderSize
	for i, id := range base.RecordTypeIDs() {
		pay := base.RecordPayload(i)
		hdr := bytes.Clone(raw[at : at+alm.RecordHeaderSize])
		at += alm.RecordHeaderSize + len(pay)
		switch id {
		case alm.TypeMeta:
			binary.LittleEndian.PutUint32(pay[alm.MetaObjectCount:], 1)
			binary.LittleEndian.PutUint32(pay[alm.MetaLootCount:], 1)
		case alm.TypeObjects:
			pay = obj
			binary.LittleEndian.PutUint32(hdr[alm.RecordPayloadSize:], uint32(len(pay)))
		case alm.TypeLoot:
			pay = sack
			binary.LittleEndian.PutUint32(hdr[alm.RecordPayloadSize:], uint32(len(pay)))
		}
		orig = append(append(orig, hdr...), pay...)
	}
	before := bytes.Clone(orig)

	d := mod.Data{
		Items: mod.ItemData{
			Mods: []string{"first", "second"},
			Rows: []mod.ItemRow{firstItem, secondItem},
		},
		Structures: mod.StructureData{
			Structures: []mod.Structure{firstStruct, secondStruct},
		},
		Missions: mod.MissionData{
			Missions: []mod.Mission{{Mod: "second", Key: "m", Number: 21, Map: "maps/m.alm", MapBytes: orig}},
		},
	}

	if _, err := f.setModItems(d.Items); err != nil {
		t.Fatal(err)
	}
	got := f.mapsOfOwnContent(d)

	if !bytes.Equal(orig, before) {
		t.Fatal("original map bytes were mutated")
	}
	if !bytes.Equal(d.Missions.Missions[0].MapBytes, before) {
		t.Fatal("input mission map bytes were mutated")
	}
	m, err := alm.Open(got.Missions[0].MapBytes)
	if err != nil {
		t.Fatalf("open translated map: %v", err)
	}
	if len(m.Objects) != 1 || m.Objects[0].Kind != uint32(structWhole) {
		t.Fatalf("translated objects = %+v, want kind %d", m.Objects, structWhole)
	}
	loot, err := m.Loot()
	if err != nil {
		t.Fatalf("read translated loot: %v", err)
	}
	if len(loot.Records) != 1 || len(loot.Records[0].Elements) != 1 || loot.Records[0].Elements[0].ItemCode() != uint16(itemWhole) {
		t.Fatalf("translated loot = %+v, want item code %#04x", loot.Records, uint16(itemWhole))
	}
}
