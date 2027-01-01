package game

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/witness"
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
	// second requires first, and the two alone load second first: the numbers
	// second's records name are still those.
	d.Missions.Requires = mod.Precedence{"second": {"first"}}
	d.Missions.OwnOrder = map[string][]string{"second": {"second", "first"}}
	if own, _ := f.mapsOfOwnContent(d); !bytes.Equal(own.Missions[0].MapBytes, got.Missions[0].MapBytes) {
		t.Fatal("the set's own order did not translate the map")
	}
	if n := f.modMapMoves(d, tab.Mods.ItemCodes)["second"].Materials[1]; n != 2 {
		t.Fatalf("second_ore moves from 1 to %d, want 2", n)
	}
}

func writeObjectMod(t *testing.T, dir, id, key string, after, requires []string) {
	t.Helper()
	manifest := fmt.Sprintf("id = %q\ntitle = %q\nversion = \"1.0\"\napplies-to = [\"rom1\"]\n", id, id)
	list := func(ids []string) string {
		quoted := make([]string, len(ids))
		for i, s := range ids {
			quoted[i] = fmt.Sprintf("%q", s)
		}
		return strings.Join(quoted, ", ")
	}
	if len(after) > 0 {
		manifest += fmt.Sprintf("load-after = [%s]\n", list(after))
	}
	if len(requires) > 0 {
		manifest += fmt.Sprintf("requires = [%s]\n", list(requires))
	}
	writeModText(t, filepath.Join(dir, id), "mod.toml", manifest)
	if key == "" {
		return
	}
	name := strings.ToUpper(key[:1]) + key[1:]
	writeModText(t, filepath.Join(dir, id), "data/objects.toml",
		fmt.Sprintf("[[object]]\nkey = %q\nname = %q\npicture = \"assets/objects/p.png\"\n", key, name))
	pic := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			pic.SetRGBA(x, y, color.RGBA{R: 20, G: 160, B: 60, A: 255})
		}
	}
	writeFileAll(t, filepath.Join(dir, id, "assets/objects/p.png"), witness.Bytes(t, pic))
}

func TestModMapKeepsItsObjectsUnderAnotherModsLoadOrder(t *testing.T) {
	dir := t.TempDir()
	writeObjectMod(t, dir, "forest", "pine", []string{"weather"}, nil)
	writeObjectMod(t, dir, "mountain", "rock", nil, nil)
	writeObjectMod(t, dir, "weather", "", nil, nil)
	writeObjectMod(t, dir, "island", "", nil, []string{"forest", "mountain"})
	// A switched-off mission row gives modrt the mission data whose requires and
	// own load order it fills.
	writeModText(t, filepath.Join(dir, "island"), "data/missions.toml", "[[mission]]\nnumber = 21\noff = true\n")

	f := &FrontEnd{}
	f.Statics = &terrain.StaticSet{}
	f.Statics.Classes[1] = &terrain.StaticClass{}

	alone := runTownModsFor(t, "rom1-en", dir, "island", "forest", "mountain")
	ids := mod.ObjectIDs(alone.Data.Objects)
	pine, okPine := ids["pine"]
	rock, okRock := ids["rock"]
	if !okPine || !okRock {
		t.Fatalf("loaded object keys = %v, want pine and rock", ids)
	}
	base, err := alm.NewMap(alm.DefaultNewMap())
	if err != nil {
		t.Fatal(err)
	}
	ed, err := mapedit.New(base.Write())
	if err != nil {
		t.Fatal(err)
	}
	for x, ord := range []int{pine, rock} {
		if err := ed.SetCell(mapedit.GridRaw, mapedit.GridOverlay, x, 0, uint16(2+ord)); err != nil {
			t.Fatal(err)
		}
	}
	raw := ed.Bytes()
	alone.Data.Missions.Missions = []mod.Mission{{Mod: "island", Map: "maps/a.alm", MapBytes: bytes.Clone(raw)}}
	got, warnings := f.mapsOfOwnContent(alone.Data)
	if len(warnings) != 0 || len(got.Missions) != 1 || !bytes.Equal(got.Missions[0].MapBytes, raw) {
		t.Fatalf("alone: warnings %v, map bytes %v", warnings, !bytes.Equal(got.Missions[0].MapBytes, raw))
	}

	all := runTownModsFor(t, "rom1-en", dir, "island", "forest", "mountain", "weather")
	whole := mod.ObjectIDs(all.Data.Objects)
	all.Data.Missions.Missions = []mod.Mission{{Mod: "island", Map: "maps/a.alm", MapBytes: bytes.Clone(raw)}}
	gotAll, warningsAll := f.mapsOfOwnContent(all.Data)
	if len(warningsAll) != 0 || len(gotAll.Missions) != 1 {
		t.Fatalf("whole set: warnings %v", warningsAll)
	}
	_, m, err := alm.OpenDocumentMap(gotAll.Missions[0].MapBytes, alm.FirstFormat)
	if err != nil {
		t.Fatal(err)
	}
	wantPine, wantRock := byte(2+whole["pine"]), byte(2+whole["rock"])
	if wantPine == byte(2+pine) || wantRock == byte(2+rock) {
		t.Fatalf("weather did not reorder the object classes: alone %v, whole %v", ids, whole)
	}
	if !bytes.Equal(m.Overlay[:2], []byte{wantPine, wantRock}) {
		t.Fatalf("overlay cells = %v, want pine %d and rock %d", m.Overlay[:2], wantPine, wantRock)
	}
}
