package game

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

func TestStructureScriptKeysAcrossEdits(t *testing.T) {
	for _, tc := range []struct {
		word uint16
		key  uint32
	}{
		{32767, 32767},
		{32768, 0xffff8000},
		{65535, 0xffffffff},
	} {
		t.Run(fmt.Sprintf("first/%d", tc.word), func(t *testing.T) {
			o := errorOptions()
			o.Objects[0].Field12 = tc.word
			o.Type7Payload = scriptPayload(
				[]scriptNode{{opcode: 26, id: 1, values: []uint32{tc.key}, tags: []uint32{scriptStructParam}}},
				[]scriptNode{{opcode: 21, id: 1, values: []uint32{tc.key}, tags: []uint32{scriptStructParam}}})
			e := built(t, o, nil, nil)
			if err := e.ExtendScript(); err != nil {
				t.Fatal(err)
			}
			before := e.Bytes()
			if err := e.SetField(mapedit.KindStructure, 0, "identity", 17); err != nil {
				t.Fatal(err)
			}
			m, err := e.Map()
			if err != nil {
				t.Fatal(err)
			}
			sc, err := m.Script()
			if err != nil {
				t.Fatal(err)
			}
			if len(m.Objects) != 1 || len(sc.Actions) != 1 || len(sc.Conditions) != 1 {
				t.Fatal("renumbering changed the record counts")
			}
			if m.Objects[0].Field12 != 17 || sc.Actions[0].Value[0] != 17 || sc.Conditions[0].Value[0] != 17 {
				t.Errorf("renumbered building %d, action %d, condition %d", m.Objects[0].Field12, sc.Actions[0].Value[0], sc.Conditions[0].Value[0])
			}
			if !e.Undo() || !bytes.Equal(e.Bytes(), before) {
				t.Fatal("undo did not restore the building and both script references")
			}
			m, err = e.Map()
			if err != nil {
				t.Fatal(err)
			}
			src := mapDebugSource{mw: &mapWorld{mission: &missionNotices{state: &Mission{Map: m}}}}
			if got, ok := src.StructureScript(0); !ok || got != tc.key {
				t.Errorf("inspection gave %d, found %t, want %d", got, ok, tc.key)
			}
			key, err := goalValue(m, e.Profile(), scriptStructParam, ui.KindStructure, 0)
			if err != nil || key != tc.key {
				t.Fatalf("goal target %d, %v, want %d", key, err, tc.key)
			}
			if err := e.AddArm(mapedit.ArmWinStructure, key); err != nil {
				t.Fatal(err)
			}
			m, err = e.Map()
			if err != nil {
				t.Fatal(err)
			}
			sc, err = m.Script()
			if err != nil || len(sc.Conditions) != 3 || sc.Conditions[1].Type[0] != scriptStructParam || sc.Conditions[1].Value[0] != tc.key {
				t.Fatalf("victory check for %d missing or incorrect, %v", tc.key, err)
			}
			before = e.Bytes()
			if tc.key != uint32(tc.word) {
				if e.AddArm(mapedit.ArmWinStructure, uint32(tc.word)) == nil || !bytes.Equal(e.Bytes(), before) {
					t.Fatal("accepted a zero-extended word or changed the script")
				}
			}
		})

		t.Run(fmt.Sprintf("second/%d", tc.word), func(t *testing.T) {
			raw := secondMissionMapOf(32, 32, secondMissionContent{
				objects:    []alm.Object{{X: 12 << 8, Y: 12 << 8, Kind: 0x46, Field0E: 1, Field12: tc.word}},
				actions:    []alm.ScriptNode{{Opcode: 2, ID: 1}},
				pointers:   []alm.StructureAction{{ID: tc.key, Gate: 1}},
				shopStocks: []alm.ShopStock{{ID: tc.key}},
				casters: []alm.Enchantment{
					{X: 12, Y: 12, A: 4, B: tc.word, C: uint16(tc.key >> 16), SpellRaw: 10},
					{A: 4, B: tc.word, C: uint16(tc.key >> 16), Elements: []alm.EnchantmentElement{{Kind: 17}}},
				},
				extended: &alm.ScriptRecord{Variables: 100},
			})
			e, err := mapedit.New(raw)
			if err != nil {
				t.Fatal(err)
			}
			sack := e.GroundSack(14<<8, 14<<8, 258)
			binary.LittleEndian.PutUint32(sack[alm.LootHeadWide+alm.LootElementMarker:], 2)
			if _, err := e.Place(mapedit.KindLoot, sack); err != nil {
				t.Fatal(err)
			}
			before := e.Bytes()
			if err := deleteObject(e, mapedit.KindStructure, 0); err != nil {
				t.Fatal(err)
			}
			m, err := e.Map()
			if err != nil {
				t.Fatal(err)
			}
			if visits, ok := m.StructureActions(); !ok || len(visits) != 0 || m.Meta.Count11 != [3]uint32{0, 1, 0} {
				t.Errorf("remaining visits %v, counts %v", visits, m.Meta.Count11)
			}
			if len(m.Objects) != 0 || len(m.Enchantments) != 1 || len(m.Enchantments[0].Elements) != 1 || m.Enchantments[0].Elements[0].Kind != 17 {
				t.Errorf("remaining buildings %d, enchantments %+v", len(m.Objects), m.Enchantments)
			}
			loot, err := m.LinkedLoot()
			if err != nil || len(loot.Records) != 1 || len(loot.Records[0].Elements) != 1 || loot.Records[0].Elements[0].TileMarkerIndex != 1 {
				t.Errorf("sack lost its recipe, %v", err)
			}
			if !e.Undo() || !bytes.Equal(e.Bytes(), before) {
				t.Fatal("undo did not restore the building, spell, visit and sack link")
			}
		})
	}
}
