package game

import (
	"bytes"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/internal/cityfixture"
	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func modTestSet(cap int64) mod.Set {
	return mod.Set{Base: "rom1-en", Mods: []mod.SetEntry{{ID: "skill-cap", Version: "1.0.0", Digest: "abc",
		Settings: []mod.SettingValue{{Key: "skill_cap", Value: mod.Value{Kind: mod.KindInt, Int: cap}}}}}}
}

// modTestSAV is a SAV document of the town fixture, which has actor records
// with the skill blocks the projection reads.
func modTestSAV(t *testing.T) []byte {
	t.Helper()
	city, err := sav.CityFromData(cityfixture.City(false))
	if err != nil {
		t.Fatal(err)
	}
	update := sav.CityUpdate{Money: 1}
	for _, c := range city.Roster() {
		update.Characters = append(update.Characters, originalCityBaselineUpdate(c))
	}
	raw, err := city.Marshal(update)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// modTestActors returns the indices of the document objects that carry skill
// blocks.
func modTestActors(t *testing.T, doc sav.DocumentData) []int {
	t.Helper()
	var out []int
	for i := range doc.Objects {
		if _, _, ok := readModObject(&doc.Objects[i]); ok {
			out = append(out, i)
		}
	}
	if len(out) == 0 {
		t.Fatal("the fixture has no actor with skill blocks")
	}
	return out
}

// raiseActor writes a true skill state beyond the original domain into object i.
func raiseActor(t *testing.T, doc *sav.DocumentData, i int, level int32) modMarkObject {
	t.Helper()
	r, err := rules.New(rules.Params{SkillCap: 150})
	if err != nil {
		t.Fatal(err)
	}
	m, hasXP, _ := readModObject(&doc.Objects[i])
	m.Levels[1], m.BaseLevels[1] = level, level
	if hasXP {
		m.XP[1] = uint32(r.SkillXP(level))
		m.Experience += m.XP[1]
	}
	if err := writeModObject(&doc.Objects[i], m, hasXP); err != nil {
		t.Fatal(err)
	}
	back, _, _ := readModObject(&doc.Objects[i])
	if back != m {
		t.Fatalf("write then read changed the state: %+v != %+v", back, m)
	}
	return m
}

func TestTheModMarkProjectsAndRestoresTrueSkillState(t *testing.T) {
	raw := modTestSAV(t)
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	k := -1
	for _, i := range modTestActors(t, doc) {
		if _, withXP, _ := readModObject(&doc.Objects[i]); withXP {
			k = i
		}
	}
	if k < 0 {
		t.Fatal("the fixture has no actor with a per-slot experience block")
	}
	_, hasXP, _ := readModObject(&doc.Objects[k])
	true130 := raiseActor(t, &doc, k, 130)
	set := modTestSet(150)
	if err := markDocumentForMods(&doc, set, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	projected, _, _ := readModObject(&doc.Objects[k])
	maxLevel, maxXP := originalSkillDomain()
	if projected.Levels[1] != maxLevel || projected.BaseLevels[1] != maxLevel {
		t.Fatalf("levels not projected: %+v", projected)
	}
	if hasXP && (projected.XP[1] != maxXP || projected.Experience != true130.Experience-(true130.XP[1]-maxXP)) {
		t.Fatalf("experience not projected: %+v", projected)
	}
	encoded, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !sav.MayCarryNativeMods(encoded) {
		t.Fatal("the leaf name is not visible in the bytes the fast path searches")
	}
	loaded, err := applyModMark(encoded, mapload.ModContext{Set: set}, rules.Rules{})
	if err != nil {
		t.Fatal(err)
	}
	cold, err := sav.DecodeDocumentData(loaded.saved)
	if err != nil {
		t.Fatal(err)
	}
	got, _, _ := readModObject(&cold.Objects[k])
	want := true130
	want.Object = 0
	if got != want {
		t.Fatalf("restored %+v, want %+v", got, want)
	}
	// Saving the restored document again yields the same projection and mark.
	again, err := sav.DecodeDocumentData(loaded.saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := markDocumentForMods(&again, set, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	reencoded, err := sav.EncodeDocumentData(again)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reencoded, encoded) {
		t.Fatal("a load then a save changed the bytes of a marked save")
	}
}

func TestAMarkedSaveThatNeedsNoRestoreLoadsAsWritten(t *testing.T) {
	doc, err := sav.DecodeDocumentData(modTestSAV(t))
	if err != nil {
		t.Fatal(err)
	}
	set := modTestSet(150)
	if err := markDocumentForMods(&doc, set, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	mark, ok, err := readModMark(doc)
	if err != nil || !ok || len(mark.Domain) != 0 || mark.Format != modMarkFormat || mark.SetDigest != set.Digest() {
		t.Fatalf("mark %+v %v %v", mark, ok, err)
	}
	encoded, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := applyModMark(encoded, mapload.ModContext{Set: set}, rules.Rules{})
	if err != nil || !bytes.Equal(loaded.saved, encoded) {
		t.Fatal(err)
	}
}

func TestWithoutModsTheDocumentIsLeftExactlyAsItIs(t *testing.T) {
	doc, err := sav.DecodeDocumentData(modTestSAV(t))
	if err != nil {
		t.Fatal(err)
	}
	raiseActor(t, &doc, modTestActors(t, doc)[0], 130)
	before, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := markDocumentForMods(&doc, mod.Set{}, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	after, err := sav.EncodeDocumentData(doc)
	if err != nil || !bytes.Equal(before, after) || sav.MayCarryNativeMods(after) {
		t.Fatal("an unmodded save changed", err)
	}
	loaded, err := applyModMark(after, mapload.ModContext{}, rules.Rules{})
	if err != nil || &loaded.saved[0] != &after[0] {
		t.Fatal("an unmodded load touched the bytes", err)
	}
}

// modInMission is saved with its head set inside a mission.
func modInMission(t *testing.T, saved []byte) []byte {
	t.Helper()
	d, err := sav.DecodeDocumentData(saved)
	if err != nil {
		t.Fatal(err)
	}
	d.Head.Mission = 3
	b, err := sav.EncodeDocumentData(d)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestLoadRefusalsNameTheMods(t *testing.T) {
	plain := modTestSAV(t)
	mark := func(set mod.Set) []byte {
		d, err := sav.DecodeDocumentData(plain)
		if err != nil {
			t.Fatal(err)
		}
		if err := markDocumentForMods(&d, set, nil, nil, nil, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		b, err := sav.EncodeDocumentData(d)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	other := modTestSet(150)
	other.Mods = append(other.Mods, mod.SetEntry{ID: "extra", Version: "2", Digest: "e"})
	for _, c := range []struct {
		name  string
		saved []byte
		ctx   mapload.ModContext
		want  string
	}{
		{"marked save, no mods", mark(modTestSet(150)), mapload.ModContext{}, "skill-cap 1.0.0"},
		{"marked mission save, other setting", modInMission(t, mark(modTestSet(150))), mapload.ModContext{Set: modTestSet(140)}, `mod "skill-cap" setting skill_cap is 140, the saved game used 150`},
		{"marked save, extra mod", mark(modTestSet(150)), mapload.ModContext{Set: other}, `mod "extra" is active but the saved game did not use it`},
		{"marked save, one mod fewer", mark(other), mapload.ModContext{Set: modTestSet(150)}, `mod "extra" 2 is missing`},
		{"unmarked save, mods", plain, mapload.ModContext{Set: modTestSet(150)}, "-mods-accept-unmarked"},
	} {
		_, err := applyModMark(c.saved, c.ctx, rules.Rules{})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want a refusal naming %q", c.name, err, c.want)
		}
		if err != nil && !strings.Contains(err.Error(), ErrModMark.Error()) {
			t.Errorf("%s: the refusal is not an ErrModMark: %v", c.name, err)
		}
	}
	got, err := applyModMark(plain, mapload.ModContext{Set: modTestSet(150), AcceptUnmarked: true}, rules.Rules{})
	if err != nil || !bytes.Equal(got.saved, plain) {
		t.Fatal("-mods-accept-unmarked did not load the unmarked save as it is", err)
	}
}

func TestAMarkThatDoesNotBelongToTheSaveIsRefused(t *testing.T) {
	doc, err := sav.DecodeDocumentData(modTestSAV(t))
	if err != nil {
		t.Fatal(err)
	}
	k := modTestActors(t, doc)[0]
	raiseActor(t, &doc, k, 130)
	set := modTestSet(150)
	if err := markDocumentForMods(&doc, set, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	// Change the projected field the mark describes.
	m, hasXP, _ := readModObject(&doc.Objects[k])
	m.Levels[1] = 90
	if err := writeModObject(&doc.Objects[k], m, hasXP); err != nil {
		t.Fatal(err)
	}
	encoded, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := applyModMark(encoded, mapload.ModContext{Set: set}, rules.Rules{}); err == nil || !strings.Contains(err.Error(), "does not match the save's actor") {
		t.Fatalf("%v", err)
	}
}

func TestAMarkWithAnUnreadableOrUnknownPayloadIsRefused(t *testing.T) {
	for _, payload := range []string{`{"format":2}`, `{"format":1,"surprise":3}`, `not json`} {
		doc, err := sav.DecodeDocumentData(modTestSAV(t))
		if err != nil {
			t.Fatal(err)
		}
		if err := sav.SetNativeMods(&doc.State, []byte(payload)); err != nil {
			t.Fatal(err)
		}
		encoded, err := sav.EncodeDocumentData(doc)
		if err != nil {
			t.Fatal(err)
		}
		for _, ctx := range []mapload.ModContext{{}, {Set: modTestSet(150)}, {Set: modTestSet(150), AcceptUnmarked: true}} {
			if _, err := applyModMark(encoded, ctx, rules.Rules{}); err == nil {
				t.Errorf("%q accepted with mods active %v", payload, !ctx.Set.Empty())
			}
		}
	}
}

func TestProjectionKeepsEveryValueThatIsAlreadyInTheOriginalDomain(t *testing.T) {
	for _, m := range []modMarkObject{{}, {Levels: [6]int32{0, 100, 99, 5, 0, -3}, XP: [6]uint32{0, 13779612}, Experience: 99}} {
		if m.project() != m {
			t.Errorf("%+v changed", m)
		}
	}
	over := modMarkObject{Levels: [6]int32{0, 101}, BaseLevels: [6]int32{0, 120}, XP: [6]uint32{0, 13779612 + 50}, Experience: 20}
	p := over.project()
	if p.Levels[1] != 100 || p.BaseLevels[1] != 100 || p.XP[1] != 13779612 || p.Experience != 0 {
		t.Fatalf("%+v", p)
	}
}

// modTestAddArmor appends an Armor record of the given code and definition row
// to the document and returns its object index.
func modTestAddArmor(t *testing.T, doc *sav.DocumentData, code uint16, row uint8) int {
	t.Helper()
	r, err := savedCurrentItemRecord(sim.SavedItemObject{
		Token: sim.SavedObjectToken{T0C: row},
		Value: sim.ItemStack{
			ItemInstance: sim.ItemInstance{
				Code:            code,
				Kind:            1,
				Price:           120,
				Weight:          6,
				WeightPresent:   true,
				SourceEquipment: sim.SourceEquipment{Class: sim.SourceArmor, DefinitionRow: row},
			},
			Count: 1,
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc.Objects = append(doc.Objects, r)
	return len(doc.Objects) - 1
}

func TestChangedModUpdatesCarriedEquipmentCodes(t *testing.T) {
	mail := mapload.ModItem{Mod: "smith", Key: "mail", Code: 0x071e, Row: 30}
	mark := modMark{Coded: modMarkNames([]mapload.ModItem{mail})}
	moved := mail
	moved.Code, moved.Row = 0x071f, 31
	for _, remaining := range [][]mapload.ModItem{{moved}, nil} {
		carry := &mapload.Carry{}
		carry.Equipped[6] = mail.Code
		want := moved.Code
		if len(remaining) == 0 {
			carry.EquippedItems[6] = sim.PlainItem(mail.Code)
			want = 0
		}
		guest := captureCurrentParty(0, mapload.PartyMember{Name: "Guest", Carry: carry})
		r := movedCodes(mark, remaining)
		if r == nil {
			t.Fatal("no change of item numbers")
		}
		r.member(&guest)
		if got := mapload.MemberItemEquipment(guest.restore(), nil)[6].Code; got != want {
			t.Fatalf("guest wears %#x, want %#x", got, want)
		}
	}
}

func TestModMarkKeepsAnAddedPairWhenItsRowAndMaterialMove(t *testing.T) {
	doc, err := sav.DecodeDocumentData(modTestSAV(t))
	if err != nil {
		t.Fatal(err)
	}
	mail := mapload.ModItem{Mod: "smith", Key: "mail", Code: 0x071e, Row: 30, StandInCode: 0x1701, StandInRow: 1}
	ore := mapload.ModItem{Mod: "mine", Key: "ore", Own: 1}
	code := data.WideCode(0x173e, ore.Own)
	at := modTestAddArmor(t, &doc, code.Word(), mail.Row)
	if err := savedStructureSetValue(&doc.Objects[at], "F40", uint32(code)); err != nil {
		t.Fatal(err)
	}
	original := doc.Objects[at]
	before := []mapload.ModItem{mail, ore}
	marks, err := standInModItems(&doc, before)
	if err != nil || len(marks) != 1 || marks[0].Key != mail.Key {
		t.Fatalf("marked items %+v, %v", marks, err)
	}
	mail.Code, mail.Row, ore.Own = 0x071f, 31, 2
	for _, items := range [][]mapload.ModItem{{mail, ore}, {mail}} {
		want := data.WideCode(0x173f, 0)
		if len(items) == 2 {
			want = data.WideCode(want.Word(), ore.Own)
		}
		cold := doc
		cold.Objects = slices.Clone(doc.Objects)
		if gone, err := restoreModItems(&cold, marks, items, true); err != nil || len(gone) != 0 {
			t.Fatalf("missing items %+v, %v", gone, err)
		}
		got, err := savedStructureValue(&cold.Objects[at], "F40")
		if err != nil || data.ItemCode(got) != want {
			t.Fatalf("restored %#x, %v, want %#x", got, err, want)
		}
		for _, mark := range []modMark{{Items: marks}, {Coded: modMarkNames(before)}} {
			records := movedCodes(mark, items)
			if records == nil {
				t.Fatal("no change of item numbers")
			}
			it := sim.ItemInstance{Code: code.Word(), Own: code.Own(), SourceEquipment: sim.SourceEquipment{Class: sim.SourceArmor, DefinitionRow: 30}}
			records.instance(&it, "Hero", ui.ModMismatchItemPack)
			if got := mapload.CodeOf(it); got != want || it.SourceEquipment.DefinitionRow != mail.Row {
				t.Fatalf("pack holds %#x row %d, want %#x row %d", got, it.SourceEquipment.DefinitionRow, want, mail.Row)
			}
			absent := currentPartyTemplate{}
			absent.Records.Objects = []sav.DocumentRecordData{original}
			o := &absent.Records.Objects[0]
			o.Values = slices.Clone(original.Values)
			records.template(&absent)
			got, _ := savedStructureValue(o, "F40")
			row, _ := savedStructureValue(o, "T0C")
			if data.ItemCode(got) != want || row != uint32(mail.Row) {
				t.Fatalf("absent member holds %#x row %d, want %#x row %d", got, row, want, mail.Row)
			}
		}
	}
}

func TestTheModMarkHoldsAModItemsStandInAndRestoresIt(t *testing.T) {
	doc, err := sav.DecodeDocumentData(modTestSAV(t))
	if err != nil {
		t.Fatal(err)
	}
	k := modTestAddArmor(t, &doc, 0x071f, 31)
	bystander := modTestAddArmor(t, &doc, 0x0a09, 16)
	trueCode, _ := savedStructureValue(&doc.Objects[k], "F40")
	trueRow, _ := savedStructureValue(&doc.Objects[k], "T0C")
	item := mapload.ModItem{Mod: "skill-cap", Key: "x", Code: uint16(trueCode), Row: uint8(trueRow), StandInCode: 0x0a07, StandInRow: 15}
	set := modTestSet(150)
	before := doc.Objects[k]
	if err := markDocumentForMods(&doc, set, []mapload.ModItem{item}, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := savedStructureValue(&doc.Objects[k], "F40"); got != 0x0a07 {
		t.Fatalf("the object holds code %#x, want the stand-in", got)
	}
	if row, _ := savedStructureValue(&doc.Objects[k], "T0C"); row != 15 {
		t.Fatalf("the object holds row %d, want the stand-in's", row)
	}
	for _, v := range before.Values {
		if v.Name == "F40" || v.Name == "T0C" {
			continue
		}
		if got, _ := savedStructureValue(&doc.Objects[k], v.Name); got != v.Value {
			t.Fatalf("%s changed: %d -> %d", v.Name, v.Value, got)
		}
	}
	if v, _ := savedStructureValue(&before, "F40"); v != trueCode {
		t.Fatal("marking changed the record it was given")
	}
	mark, present, err := readModMark(doc)
	if err != nil || !present || len(mark.Items) != 1 || mark.Items[0] != (modMarkItem{Object: k, Code: item.Code, Row: item.Row, Mod: "skill-cap", Key: "x"}) {
		t.Fatalf("the mark holds %+v %v %v", mark.Items, present, err)
	}
	items := []mapload.ModItem{item}
	cold := doc
	cold.Objects = append([]sav.DocumentRecordData(nil), doc.Objects...)
	if _, err := restoreModItems(&cold, mark.Items, items, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := savedStructureValue(&cold.Objects[k], "F40"); got != trueCode {
		t.Fatalf("the LOAD restored code %#x, want %#x", got, trueCode)
	}
	if got, _ := savedStructureValue(&cold.Objects[k], "T0C"); got != trueRow {
		t.Fatalf("the LOAD restored row %d, want %d", got, trueRow)
	}
	if got, _ := savedStructureValue(&doc.Objects[k], "F40"); got != 0x0a07 {
		t.Fatal("restoring changed the document it was copied from")
	}
	// A second SAVE of the restored document marks the same object the same way.
	if err := markDocumentForMods(&cold, set, items, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if again, _, _ := readModMark(cold); len(again.Items) != 1 || again.Items[0] != mark.Items[0] {
		t.Fatalf("a second SAVE marks %+v", again.Items)
	}
	// The mark is refused where the item is not the active mods' or the
	// object is not the stand-in.
	if _, err := restoreModItems(&doc, mark.Items, nil, false); err == nil || !strings.Contains(err.Error(), "no active mod adds") {
		t.Fatalf("a mark of an item no mod adds: %v", err)
	}
	other := item
	other.StandInCode = 0x0a08
	if _, err := restoreModItems(&doc, mark.Items, []mapload.ModItem{other}, false); err == nil || !strings.Contains(err.Error(), "does not match the save's item object") {
		t.Fatalf("a mark whose stand-in differs: %v", err)
	}
	if _, err := restoreModItems(&doc, []modMarkItem{{Object: 9999, Code: item.Code}}, items, false); err == nil || !strings.Contains(err.Error(), "item object 9999") {
		t.Fatalf("a mark of an object the save lacks: %v", err)
	}
	if _, err := restoreModItems(&doc, []modMarkItem{mark.Items[0], mark.Items[0]}, items, false); err == nil {
		t.Fatal("an object named twice was accepted")
	}
	// Under changed mods an item no mod declares under its key is gone and
	// keeps what its object holds; one whose stand-in changed is still its
	// item, matched by its key.
	held, _ := savedStructureValue(&doc.Objects[k], "F40")
	gone, err := restoreModItems(&doc, mark.Items, nil, true)
	if err != nil || !slices.Equal(gone, mark.Items) {
		t.Fatalf("changed mods without the item: gone %v, %v", gone, err)
	}
	if got, _ := savedStructureValue(&doc.Objects[k], "F40"); got != held {
		t.Fatal("a gone item's object changed")
	}
	moved := doc
	moved.Objects = append([]sav.DocumentRecordData(nil), doc.Objects...)
	if gone, err := restoreModItems(&moved, mark.Items, []mapload.ModItem{other}, true); err != nil || len(gone) != 0 {
		t.Fatalf("changed mods with another stand-in: gone %v, %v", gone, err)
	}
	if got, _ := savedStructureValue(&moved.Objects[k], "F40"); got != trueCode {
		t.Fatalf("the item with another stand-in restored %#x, want %#x", got, trueCode)
	}
	if _, err := restoreModItems(&doc, []modMarkItem{{Object: bystander, Code: item.Code}}, items, false); err == nil {
		t.Fatal("a mark of an object that holds another item was accepted")
	}
	// Without items the mark records none, and the document keeps its codes.
	plain, err := sav.DecodeDocumentData(modTestSAV(t))
	if err != nil {
		t.Fatal(err)
	}
	pk := modTestAddArmor(t, &plain, 0x071f, 31)
	if err := markDocumentForMods(&plain, set, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	plainMark, _, _ := readModMark(plain)
	if len(plainMark.Items) != 0 {
		t.Fatalf("items recorded without a mod item: %+v", plainMark.Items)
	}
	if got, _ := savedStructureValue(&plain.Objects[pk], "F40"); got != trueCode {
		t.Fatal("an item the mods do not add was changed")
	}
	if got, _ := savedStructureValue(&doc.Objects[bystander], "F40"); got != 0x0a09 {
		t.Fatalf("an item the mods do not add holds %#x", got)
	}
}

// TestLoadRefusalsCarryTheirDifferencesAsData: each refusal answers the Load
// page's window with the same differences its prose names, and the prose stays
// the error's text.
func TestLoadRefusalsCarryTheirDifferencesAsData(t *testing.T) {
	plain := modTestSAV(t)
	mark := func(set mod.Set) []byte {
		d, err := sav.DecodeDocumentData(plain)
		if err != nil {
			t.Fatal(err)
		}
		if err := markDocumentForMods(&d, set, nil, nil, nil, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		b, err := sav.EncodeDocumentData(d)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// Only a mission save is refused over another version or setting.
	newer := modTestSet(150)
	newer.Mods[0].Version, newer.Mods[0].Digest = "1.1.0", "abd"
	other := modTestSet(150)
	other.Mods = append(other.Mods, mod.SetEntry{ID: "extra", Version: "2", Digest: "e"})
	for _, c := range []struct {
		name  string
		saved []byte
		ctx   mapload.ModContext
		want  ui.ModMismatch
	}{
		{"no mods", mark(modTestSet(150)), mapload.ModContext{},
			ui.ModMismatch{Reason: ui.ModMismatchSet, Rows: []ui.ModMismatchRow{{Kind: ui.ModMismatchMissing, Mod: "skill-cap", Saved: "1.0.0"}}}},
		{"other version", modInMission(t, mark(modTestSet(150))), mapload.ModContext{Set: newer},
			ui.ModMismatch{Reason: ui.ModMismatchSet, Rows: []ui.ModMismatchRow{{Kind: ui.ModMismatchVersion, Mod: "skill-cap", Saved: "1.0.0", Current: "1.1.0"}}}},
		{"other setting", modInMission(t, mark(modTestSet(150))), mapload.ModContext{Set: modTestSet(140)},
			ui.ModMismatch{Reason: ui.ModMismatchSet, Rows: []ui.ModMismatchRow{{Kind: ui.ModMismatchSetting, Mod: "skill-cap", Setting: "skill_cap", Saved: "150", Current: "140"}}}},
		{"extra mod", mark(modTestSet(150)), mapload.ModContext{Set: other},
			ui.ModMismatch{Reason: ui.ModMismatchSet, Rows: []ui.ModMismatchRow{{Kind: ui.ModMismatchAdded, Mod: "extra", Current: "2"}}}},
		{"one mod fewer", mark(other), mapload.ModContext{Set: modTestSet(150)},
			ui.ModMismatch{Reason: ui.ModMismatchSet, Rows: []ui.ModMismatchRow{{Kind: ui.ModMismatchMissing, Mod: "extra", Saved: "2"}}}},
		{"unmarked", plain, mapload.ModContext{Set: modTestSet(150)},
			ui.ModMismatch{Reason: ui.ModMismatchUnmarked, Rows: []ui.ModMismatchRow{{Kind: ui.ModMismatchAdded, Mod: "skill-cap", Current: "1.0.0"}}}},
	} {
		_, err := applyModMark(c.saved, c.ctx, rules.Rules{})
		var refusal interface{ ModMismatch() ui.ModMismatch }
		if !errors.As(err, &refusal) || !errors.Is(err, ErrModMark) {
			t.Fatalf("%s: %v carries no mismatch", c.name, err)
		}
		if got := refusal.ModMismatch(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
		for _, r := range c.want.Rows {
			if !strings.Contains(err.Error(), r.Mod) {
				t.Errorf("%s: the prose %q does not name %s", c.name, err, r.Mod)
			}
		}
	}
	doc, err := sav.DecodeDocumentData(plain)
	if err != nil {
		t.Fatal(err)
	}
	if err := sav.SetNativeMods(&doc.State, []byte("not json")); err != nil {
		t.Fatal(err)
	}
	broken, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	_, err = applyModMark(broken, mapload.ModContext{Set: modTestSet(150)}, rules.Rules{})
	var refusal interface{ ModMismatch() ui.ModMismatch }
	if !errors.As(err, &refusal) || refusal.ModMismatch().Reason != ui.ModMismatchMark || len(refusal.ModMismatch().Rows) != 0 {
		t.Fatalf("an unreadable mark: %v", err)
	}
}
