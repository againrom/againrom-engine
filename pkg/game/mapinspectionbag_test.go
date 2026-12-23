package game

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/ui"
)

func TestUnitBagSavedLines(t *testing.T) {
	first := func(t *testing.T) *mapInspectionEdits {
		_, s, _ := nativeInventoryEditor(t)
		for _, v := range []ui.InspectionFieldValue{{Key: "wear1", Value: 0x102}, {Key: "wearrecipe1", Value: -1}, {Key: "wearrecipe1.addeffect", Value: 17}} {
			if _, err := s.SetField(ui.KindUnit, 0, v.Key, v.Value); err != nil {
				t.Fatal(err)
			}
		}
		return s
	}
	second := func(t *testing.T) *mapInspectionEdits {
		raw, _ := secondCellRecordsMap()
		p := secondPayloads(raw)
		unit, stock := p(alm.TypeUnits), p(alm.TypeLoot)
		le := binary.LittleEndian
		le.PutUint32(raw[unit+alm.SecondUnitSack:], 1)
		le.PutUint32(raw[stock+alm.LootOwner:], uint32(le.Uint16(raw[unit+alm.SecondUnitTag:])))
		item := stock + alm.LootHeadWide
		le.PutUint16(raw[item+alm.LootElementField04:], 7)
		le.PutUint32(raw[item+alm.LootElementMarker:], 4)
		d, err := secondTestInspector(t).inspect(raw, "second.alm")
		if err != nil {
			t.Fatal(err)
		}
		return d.Edits.(*mapInspectionEdits)
	}
	for _, tc := range []struct {
		name        string
		host        func(*testing.T) *mapInspectionEdits
		replacement int64
		recipe      bool
		want        string
	}{
		{"first", first, 0x101, true, "ad11a2fc6e46a79a3d834df071619fc620669cfb8ccf2e6ad1032638ce328617"},
		{"second", second, 0x104, false, "839fb7d87ddbb38e3043e8e3b281e8107d8965fa95c6bfb489df5a1a92b9733d"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.host(t)
			hash := sha256.New()
			set := func(key string, value int64) {
				t.Helper()
				if _, err := s.SetField(ui.KindUnit, 0, key, value); err != nil {
					t.Fatalf("%s = %d: %v", key, value, err)
				}
			}
			read := func(code int64) {
				t.Helper()
				raw := mustSaveBytes(t, s)
				hash.Write(raw)
				d, err := s.inspector.inspect(raw, "bag.alm")
				if err != nil {
					t.Fatal(err)
				}
				fields := map[string]int64{}
				for _, f := range d.Edits.(*mapInspectionEdits).Fields(ui.KindUnit, 0) {
					if strings.HasPrefix(f.Key, "carry") {
						fields[f.Key] = f.Value
					}
				}
				_, marked := fields["carry1"]
				_, listed := fields["carry2"]
				_, recipe := fields["carryrecipe2"]
				if marked == tc.recipe || listed != (code != 0) || fields["carry2"] != code || recipe != (tc.recipe && listed) {
					t.Fatalf("reopened bag after setting code %#x: %v", code, fields)
				}
				if tc.recipe && listed && fields["carryrecipe2.low1"] != 9 {
					t.Fatalf("reopened recipe fields: %v", fields)
				}
				if !tc.recipe {
					view, err := alm.OpenFormat(raw, alm.SecondFormat)
					if err != nil {
						t.Fatal(err)
					}
					loot, err := view.Loot()
					if err != nil {
						t.Fatal(err)
					}
					item := loot.Records[0].Elements[0]
					if item.ItemCode() != uint16(tc.replacement) || item.Field04 != 7 || item.TileMarkerIndex != 4 ||
						len(view.Enchantments) != 4 || len(view.Enchantments[3].Elements) != 1 || view.Enchantments[3].Elements[0] != (alm.EnchantmentElement{Kind: 6, Low: 10}) {
						t.Fatalf("reopened marked item or linked recipe changed: %+v, %+v", item, view.Enchantments)
					}
				}
			}
			set("carryadd", 0x102)
			if tc.recipe {
				set("carryrecipe2", -1)
				set("carryrecipe2.addeffect", 17)
				set("carryrecipe2.low1", 9)
			} else {
				set("carry1", tc.replacement)
				before := s.model.Bytes()
				for _, v := range []ui.InspectionFieldValue{{Key: "carry1", Value: -1}, {Key: "carryrecipe1", Value: -1}, {Key: "carryrecipe1.low1", Value: 9}} {
					if _, err := s.SetField(ui.KindUnit, 0, v.Key, v.Value); err == nil || !bytes.Equal(before, s.model.Bytes()) {
						t.Fatalf("unsupported edit changed a marked item: %v, %v", v, err)
					}
				}
			}
			read(0x102)
			set("carry2", tc.replacement)
			read(tc.replacement)
			set("carry2", 0)
			read(0)
			if got := fmt.Sprintf("%x", hash.Sum(nil)); got != tc.want {
				t.Errorf("SHA-256 of the added, changed and removed lines' saved maps: %s", got)
			}
		})
	}
}
