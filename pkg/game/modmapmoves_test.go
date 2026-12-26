package game

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/words"
)

func TestModMapNumbersWarnAndKeepMap(t *testing.T) {
	doc, err := alm.NewMap(alm.DefaultNewMap())
	if err != nil {
		t.Fatal(err)
	}
	raw := doc.Write()
	off := true
	d := mod.Data{
		Items: mod.ItemData{
			Rows:    []mod.ItemRow{{Mod: "tower", Key: "mail", Kind: mod.ItemArmour}},
			Changes: []mod.ItemChange{{Mod: "winter", Item: "mail", Off: &off}},
		},
		Missions: mod.MissionData{Missions: []mod.Mission{{Mod: "tower", Map: "maps/fort.alm", MapBytes: bytes.Clone(raw)}}},
	}
	f := itemFront(fixtureItemTable(10, 5, 5))
	got, warnings := f.mapsOfOwnContent(d)
	if !bytes.Equal(got.Missions[0].MapBytes, raw) || len(warnings) != 1 {
		t.Fatalf("want the unchanged map and one warning, got %v", warnings)
	}
	w := warnings[0].(*mod.WordRefusal)
	for _, tc := range []struct{ lang, reason string }{{"en", "disables"}, {"ru", "отключает"}} {
		line := w.Worded(words.For(tc.lang))
		for _, part := range []string{"tower", "maps/fort.alm", "winter", "mail", tc.reason} {
			if !strings.Contains(line, part) {
				t.Errorf("%s warning %q lacks %q", tc.lang, line, part)
			}
		}
	}
}

func TestModMapSceneryFollowsItsPackInBothOrders(t *testing.T) {
	f := &FrontEnd{}
	f.Statics = &terrain.StaticSet{}
	f.Statics.Classes[1] = &terrain.StaticClass{}
	rock := mod.NewObject("rock", "Rock", "rock.png", false)
	pine := mod.NewObject("pine", "Pine", "pine.png", true)
	rock.Mod, pine.Mod = "mountain", "forest"
	for _, format := range []alm.Format{alm.FirstFormat, alm.SecondFormat} {
		base, err := alm.NewMap(alm.DefaultNewMapOf(format))
		if err != nil {
			t.Fatal(err)
		}
		ed, err := mapedit.New(base.Write())
		if err != nil {
			t.Fatal(err)
		}
		for x, code := range []uint16{1, 2} {
			if err := ed.SetCell(mapedit.GridRaw, mapedit.GridOverlay, x, 0, code); err != nil {
				t.Fatal(err)
			}
		}
		raw := ed.Bytes()
		d := mod.Data{Missions: mod.MissionData{Missions: []mod.Mission{{Mod: pine.Mod, Map: "maps/forest.alm", MapBytes: raw}}}}
		for i, rows := range [][]mod.Object{{pine, rock}, {rock, pine}} {
			d.Objects.Objects = rows
			got, warnings := f.mapsOfOwnContent(d)
			doc, m, err := alm.OpenDocumentMap(got.Missions[0].MapBytes, format)
			if err != nil || len(warnings) != 0 {
				t.Fatalf("format %v order %d: %v, %v", format, i, warnings, err)
			}
			want := byte(2 + i)
			if !bytes.Equal(m.Overlay[:3], []byte{1, want, 0}) || !bytes.Equal(raw, ed.Bytes()) {
				t.Fatalf("format %v order %d: overlay %v or source changed", format, i, m.Overlay[:3])
			}
			if used, err := doc.Numbers(); err != nil || len(used.Scenery) != 2 || used.Scenery[int(want)] != int(want) {
				t.Fatalf("scenery numbers %v, %v", used.Scenery, err)
			}
		}
	}
}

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
	binary.LittleEndian.PutUint32(sack[alm.LootHeadWide+alm.LootElementCode:], uint32(itemAlone)|1<<16)
	// One node names the item of the own material, one the material on a pair of the game.
	shipped := uint16(data.ComposeItemCode(data.ModItemMaterial, mod.ItemSlots["body"], data.ModItemShape, 1))
	script := scriptPayload([]scriptNode{{label: "Give", opcode: 1, id: 1, tags: []uint32{alm.ScriptParamItem, alm.ScriptParamItem},
		values: []uint32{alm.ScriptItemValue(itemAlone.Word(), 1), alm.ScriptItemValue(shipped, 1)}}}, nil)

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
		case alm.TypeScript:
			pay = script
			binary.LittleEndian.PutUint32(hdr[alm.RecordPayloadSize:], uint32(len(pay)))
		case alm.TypeLoot:
			pay = sack
			binary.LittleEndian.PutUint32(hdr[alm.RecordPayloadSize:], uint32(len(pay)))
		}
		orig = append(append(orig, hdr...), pay...)
	}
	before := bytes.Clone(orig)

	d := mod.Data{
		Factors: mod.FactorData{Rows: []mod.FactorRow{
			{RowHead: mod.RowHead{Mod: "first"}, Added: "first_ore", Base: "Iron"},
			{RowHead: mod.RowHead{Mod: "second"}, Added: "second_ore", Base: "Iron"},
		}},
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
	got, _ := f.mapsOfOwnContent(d)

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
	if len(loot.Records) != 1 || len(loot.Records[0].Elements) != 1 || loot.Records[0].Elements[0].Code != uint32(itemWhole)|2<<16 {
		t.Fatalf("translated loot = %+v, want item code %#x", loot.Records, uint32(itemWhole)|2<<16)
	}
	nodes, err := m.Script()
	if err != nil {
		t.Fatalf("read translated script: %v", err)
	}
	if want := []uint32{alm.ScriptItemValue(itemWhole.Word(), 2), alm.ScriptItemValue(shipped, 2)}; len(nodes.Actions) != 1 || nodes.Actions[0].Value[0] != want[0] || nodes.Actions[0].Value[1] != want[1] {
		t.Fatalf("translated script items = %+v, want %#x", nodes.Actions, want)
	}
}
