package game

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

func TestEditRowAuthoredStructureAndRecordFields(t *testing.T) {
	firstBytes, first := openRecords(t)
	for _, tc := range []struct {
		name            string
		x               *MapInspector
		raw             []byte
		kind, owner     int64
		fields, written string
	}{
		{"first", first.Document().Edits.(*mapInspectionEdits).inspector, firstBytes, 5, 1,
			"f2818db68ef779a6df1449f08900ebc127f61a2a1b5ca711e8fe03d7fa1ec8a0", "50f95494165d1827ed62760bdfef5121b424cb8a7544ac1ac3b0f416ed3767c3"},
		// The second game includes the authored facing after field20.
		{"second", secondTestInspector(t), secondFixtureMap(), 34, 2,
			"528a3d8c4660bcbcbb7496a6b0ec05dca50f88397d4cc12891db0d1b197676fb", "d1b0f6a6deedc97a990b3781281e994732fc380036af2e660f9f0ab45e1053d4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := tc.x.inspect(tc.raw, "records.alm")
			if err != nil {
				t.Fatal(err)
			}
			s := d.Edits.(*mapInspectionEdits)
			before := recordByKind(t, d, ui.KindUnit, 0).Key
			next, err := s.AddRecord(ui.InspectionNewRecord{Kind: ui.KindStructure, Cell: image.Pt(20, 20), HasCell: true,
				Values: []ui.InspectionFieldValue{{Key: "kind", Value: tc.kind}, {Key: "owner", Value: tc.owner}}})
			if err != nil {
				t.Fatal(err)
			}
			added := recordByKind(t, next, ui.KindStructure, next.AddedRecord.Index)
			if added.Player != int(tc.owner) || before == 0 || recordByKind(t, next, ui.KindUnit, 0).Key != before {
				t.Fatalf("new structure owner %d, unit key %d", added.Player, before)
			}
			fields := sha256.New()
			for _, kind := range []ui.RecordKind{ui.KindUnit, ui.KindStructure, ui.KindPlayer} {
				r := recordByKind(t, next, kind, 0)
				fmt.Fprintf(fields, "%q %q %q %q\n", kind, r.Name, r.Hover, r.Details)
				for _, f := range s.Fields(kind, 0) {
					if kind == ui.KindStructure && f.Key == placedNameField {
						// TestEditorStructureNameInBothViewsAndGames holds this row.
						continue
					}
					fmt.Fprintf(fields, "%q %q %q %d %q\n", f.Key, f.Label, f.Section, f.Value, f.TextValue)
				}
			}
			if got := fmt.Sprintf("%x", fields.Sum(nil)); got != tc.fields {
				t.Errorf("record fields %s, want %s", got, tc.fields)
			}
			if got := fmt.Sprintf("%x", sha256.Sum256(next.SourceBytes)); got != tc.written {
				t.Errorf("written map %s, want %s", got, tc.written)
			}
			if _, err := s.Undo(); err != nil || !bytes.Equal(s.model.Bytes(), tc.raw) {
				t.Fatalf("undo did not restore the authored map: %v", err)
			}
		})
	}
}

func TestEditRowSpeakerLabelsFollowTheOpenMap(t *testing.T) {
	x := heroLabelInspector(t, base.Profile{Language: "english"}, 0)
	for _, tc := range []struct {
		format alm.Format
		raw    []byte
		word   string
	}{
		{alm.FirstFormat, heroLoseMap(t), "editor.message.role.23"},
		{alm.SecondFormat, secondFixtureMap(), "editor.message.role.24"},
	} {
		original := editRows[tc.format]
		row := *original
		row.heroRoles = []heroRole{{ID: 22, Word: tc.word}}
		editRows[tc.format] = &row
		t.Cleanup(func() { editRows[tc.format] = original })
		d, err := x.inspect(tc.raw, "roles.alm")
		if err != nil {
			t.Fatal(err)
		}
		want := plainText(x.word(tc.word))
		if d.HeroRoles[2] != want {
			t.Errorf("role %q, want %q", d.HeroRoles[2], want)
		}
		found := false
		for _, target := range d.Script.Targets[mapload.ScriptUnit] {
			if target.Value == 10002 {
				found = strings.HasSuffix(target.Name, want)
			}
		}
		if !found || !bytes.Equal(tc.raw, d.SourceBytes) {
			t.Fatal("role target or source bytes differ")
		}
	}
}

func TestEditRowTestMissionUsesTheCampaignCandidate(t *testing.T) {
	first := newTestPlayFixture(t).x
	second := secondTestInspector(t)
	raw := secondFixtureMap()
	for _, n := range []int{3, 10} {
		addr, _ := MissionMap(n)
		second.archives.Containers.Overlay(addr, func() ([]byte, error) { return raw, nil })
	}
	ten, _ := MissionMap(10)
	for _, tc := range []struct {
		x            *MapInspector
		raw          []byte
		source, kind string
		number       int
	}{
		{first, heroLoseMap(t), ten, mod.MissionGuest, 21},
		{second, raw, ten, mod.MissionReplace, 10},
		{second, raw, "loose.alm", mod.MissionReplace, 3},
	} {
		model, err := mapedit.New(tc.raw)
		if err != nil {
			t.Fatal(err)
		}
		host := mapInspectionEdits{inspector: tc.x, model: model}
		if err := host.TestPlayRefusal(); err != nil {
			t.Fatal(err)
		}
		m, err := tc.x.testMissionOf(host.row(), tc.source)
		if err != nil || m.Kind != tc.kind || m.Number != tc.number || !bytes.Equal(model.Bytes(), tc.raw) {
			t.Fatalf("mission %s %d, want %s %d: %v", m.Kind, m.Number, tc.kind, tc.number, err)
		}
	}
	model, err := mapedit.New(heroLoseMap(t))
	if err != nil {
		t.Fatal(err)
	}
	host := mapInspectionEdits{inspector: second, model: model}
	if err := host.TestPlayRefusal(); err == nil || !strings.Contains(err.Error(), "no guest missions") {
		t.Fatalf("guest in second campaign: %v", err)
	}
}

func TestEditRowStructureTableChecksAndLabels(t *testing.T) {
	firstBytes, first := openRecords(t)
	firstX := first.Document().Edits.(*mapInspectionEdits).inspector
	secondX := secondTestInspector(t)
	for _, tc := range []struct {
		name      string
		x         *MapInspector
		raw       []byte
		wantName  string
		badKind   uint32
		wantFound bool
	}{
		{"first", firstX, firstBytes, "", 77, true},
		{"second", secondX, secondFixtureMap(), "Shop (catalog row 34)", 77, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := tc.x.inspect(tc.raw, "structures.alm")
			if err != nil {
				t.Fatal(err)
			}
			s := d.Edits.(*mapInspectionEdits)
			st := recordByKind(t, d, ui.KindStructure, 0)
			if st.Name != tc.wantName || !bytes.Equal(d.SourceBytes, tc.raw) {
				t.Fatalf("structure 0 name %q, want %q", st.Name, tc.wantName)
			}
			if rows := ofRule(findings(t, tc.x, s.model, "structures.alm"), "structure-kind"); len(rows) != 0 {
				t.Fatalf("valid map reported structure-kind findings: %+v", rows)
			}
			if err := tc.x.checkStructureKind(int64(tc.badKind)); err == nil {
				t.Fatalf("kind %d was not refused", tc.badKind)
			}
			bad := slices.Clone(tc.raw)
			if tc.name == "first" {
				m, err := mapedit.New(bad)
				if err != nil {
					t.Fatal(err)
				}
				if err := m.SetField(mapedit.KindStructure, 0, "kind", int64(tc.badKind)); err != nil {
					t.Fatal(err)
				}
				bad = m.Bytes()
			} else {
				at := secondPayloads(bad)
				binary.LittleEndian.PutUint32(bad[at(alm.TypeObjects)+alm.ObjectKind:], tc.badKind)
			}
			mBad, err := mapedit.New(bad)
			if err != nil {
				t.Fatal(err)
			}
			rows := ofRule(findings(t, tc.x, mBad, "structures.alm"), "structure-kind")
			if (len(rows) > 0) != tc.wantFound {
				t.Fatalf("bad kind %d findings = %+v, want found=%v", tc.badKind, rows, tc.wantFound)
			}
		})
	}
}

func TestEditRowStockChoicesAndBagParity(t *testing.T) {
	_, firstHost, _ := nativeInventoryEditor(t)
	if _, err := firstHost.SetField(ui.KindUnit, 0, "carryadd", 0x102); err != nil {
		t.Fatal(err)
	}
	secondRaw, _ := secondCellRecordsMap()
	p := secondPayloads(secondRaw)
	le := binary.LittleEndian
	le.PutUint32(secondRaw[p(alm.TypeUnits)+alm.SecondUnitSack:], 1)
	le.PutUint32(secondRaw[p(alm.TypeLoot)+alm.LootOwner:], uint32(le.Uint16(secondRaw[p(alm.TypeUnits)+alm.SecondUnitTag:])))
	d2, err := secondTestInspector(t).inspect(secondRaw, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	secondHost := d2.Edits.(*mapInspectionEdits)

	for _, tc := range []struct {
		name          string
		host          *mapInspectionEdits
		wantDuplicate bool
		wantRecipe    bool
		replaceCode   int64
	}{
		{"first", firstHost, true, true, 0x101},
		{"second", secondHost, true, true, 0x104},
	} {
		t.Run(tc.name, func(t *testing.T) {
			choices := tc.host.RecordChoices(ui.KindStock, 0, "item1")
			hasDup := slices.ContainsFunc(choices, func(c ui.InspectionChoice) bool { return c.Value == stockDuplicate })
			if hasDup != tc.wantDuplicate {
				t.Fatalf("RecordChoices duplicate = %v, want %v", hasDup, tc.wantDuplicate)
			}
			fields := tc.host.Fields(ui.KindUnit, 0)
			hasRecipe := slices.ContainsFunc(fields, func(f ui.InspectionField) bool { return strings.HasPrefix(f.Key, "carryrecipe") })
			if hasRecipe != tc.wantRecipe {
				t.Fatalf("bag recipe field = %v, want %v", hasRecipe, tc.wantRecipe)
			}
			before := slices.Clone(tc.host.model.Bytes())
			if _, err := tc.host.SetField(ui.KindUnit, 0, "carry1", tc.replaceCode); err != nil {
				t.Fatal(err)
			}
			if bytes.Equal(before, tc.host.model.Bytes()) {
				t.Fatal("editing carry1 changed no byte")
			}
			if _, err := tc.host.Undo(); err != nil || !bytes.Equal(before, tc.host.model.Bytes()) {
				t.Fatalf("undo did not restore authored map: %v", err)
			}
		})
	}
}

func TestEditRowStockLinkAndListsParity(t *testing.T) {
	_, firstHost, _ := nativeInventoryEditor(t)
	firstAuthored := slices.Clone(firstHost.model.Bytes())
	firstX := firstHost.inspector
	secondX := secondTestInspector(t)
	for _, tc := range []struct {
		name      string
		x         *MapInspector
		raw       []byte
		owner     ui.RecordRef
		ownerKind mapedit.Kind
		wantLinks []int
	}{
		{"first", firstX, firstAuthored, ui.RecordRef{Kind: ui.KindUnit, Index: 0}, mapedit.KindUnit, []int{alm.UnitLoot}},
		{"second", secondX, secondFixtureMap(), ui.RecordRef{Kind: ui.KindStructure, Index: 0}, mapedit.KindStructure, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := tc.x.inspect(tc.raw, "stock.alm")
			if err != nil {
				t.Fatal(err)
			}
			s := d.Edits.(*mapInspectionEdits)
			if got := s.model.StockLinks(tc.ownerKind); !slices.Equal(got, tc.wantLinks) {
				t.Fatalf("StockLinks = %v, want %v", got, tc.wantLinks)
			}
			next, err := s.AddStock(tc.owner)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Equal(next.SourceBytes, tc.raw) {
				t.Fatal("AddStock wrote no bytes")
			}
			if rows := ofRule(findings(t, tc.x, s.model, "stock.alm"), "stock-link"); len(rows) != 0 {
				t.Fatalf("stock-link findings after AddStock: %+v", rows)
			}
			if tc.name == "first" {
				rec, err := s.model.Record(mapedit.KindUnit, 0)
				if err != nil || binary.LittleEndian.Uint32(rec[alm.UnitLoot:]) == 0 {
					t.Fatalf("first-game unit stock link not written: %v", err)
				}
			} else {
				view, err := alm.OpenFormat(next.SourceBytes, alm.SecondFormat)
				if err != nil {
					t.Fatal(err)
				}
				stocks, ok := view.ShopStocks()
				if !ok || len(stocks) != 1 || stocks[0].ID != 1 {
					t.Fatalf("second-game shop stocks = %+v, ok = %v", stocks, ok)
				}
			}
			if _, err := s.Undo(); err != nil || !bytes.Equal(s.model.Bytes(), tc.raw) {
				t.Fatalf("undo did not restore authored map: %v", err)
			}
		})
	}
}

// The second game's structure kind has no lower bound but its table lookup, as
// before the row carried it as data: a negative kind whose low byte names a
// table row passes; the first game refuses it.
func TestEditRowStructureKindMinimumIsData(t *testing.T) {
	_, first := openRecords(t)
	firstX := first.Document().Edits.(*mapInspectionEdits).inspector
	secondX := secondTestInspector(t)
	if err := secondX.checkStructureKind(34); err != nil {
		t.Fatal(err)
	}
	if err := secondX.checkStructureKind(-222); err != nil {
		t.Fatalf("second game refused kind -222: %v", err)
	}
	if err := secondX.checkStructureKind(0); err == nil {
		t.Fatal("second game accepted kind 0")
	}
	if err := firstX.checkStructureKind(-222); err == nil {
		t.Fatal("first game accepted kind -222")
	}
}
