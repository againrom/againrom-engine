package game

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// modTownFront is a front end over f's install whose table runs set under r
// with items, as a game started under changed mods does.
func modTownFront(t *testing.T, f *FrontEnd, items []mapload.ModItem, set mod.Set, r sim.Rules) *FrontEnd {
	t.Helper()
	table := *f.Table
	table.Mods = mapload.ModContext{Items: items}
	next := &FrontEnd{InstallResources: f.InstallResources, RuntimeServices: f.RuntimeServices}
	next.Table = &table
	if err := next.SetMods(r, set, false); err != nil {
		t.Fatal(err)
	}
	return next
}

// modTownSave is the bytes of an ordinary SAVE of f.
func modTownSave(t *testing.T, f *FrontEnd) []byte {
	t.Helper()
	store := SaveStore{Dir: t.TempDir()}
	save, _, _ := f.SaveSeams(store, OriginalStore{}, nil)
	name, err := save(false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(store.Dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// modFilesEdited is set with its first mod's files changed: the same id,
// version and settings.
func modFilesEdited(set mod.Set) mod.Set {
	set.Mods = slices.Clone(set.Mods)
	set.Mods[0].Digest += "-edited"
	return set
}

// modLoadRows is the list a LOAD's notice carries.
func modLoadRows(t *testing.T, err error) []ui.ModMismatchRow {
	t.Helper()
	var n *ui.ModLoadNotice
	if !errors.As(err, &n) || n.Changes.Reason != ui.ModMismatchChanged {
		t.Fatalf("the LOAD answered %v, want a notice of changed mods", err)
	}
	return n.Changes.Rows
}

// modsWentOff requires a LOAD without the save's mods to open, with a list of
// what went where it lists any.
func modsWentOff(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		modLoadRows(t, err)
	}
}

// openWithoutMods opens a mission save on the plain install, as a player whose
// mods are off does, and answers what the notice lists.
func openWithoutMods(t *testing.T, raw []byte) (*FrontEnd, []ui.ModMismatchRow) {
	t.Helper()
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	open, town, err := f.RestoreOriginal(raw)
	var rows []ui.ModMismatchRow
	if err != nil {
		rows = modLoadRows(t, err)
	}
	if town || open == nil {
		t.Fatalf("a mission save without its mods opens no mission: town %v, %v", town, err)
	}
	if err := f.App("mods off").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	return f, rows
}

func modTownCodes(f *FrontEnd, id string) []uint16 {
	var codes []uint16
	for _, m := range f.Carried {
		if m.ID != id {
			continue
		}
		for _, it := range mapload.MemberCarriedItems(m, f.Table) {
			codes = append(codes, it.Code)
		}
		for _, it := range mapload.MemberItemEquipment(m, f.Table) {
			if !it.Empty() {
				codes = append(codes, it.Code)
			}
		}
	}
	return codes
}

// modTownBuy buys one unit of code from the armour shelf for party member i.
func modTownBuy(t *testing.T, f *FrontEnd, i int, code uint16) {
	t.Helper()
	f.Shop = NewShop(1000)
	f.Shop.shelves[ShelfArmour] = []ShopItem{{Code: data.ItemCode(code), Kind: 1, Count: 1, Price: 10, Weight: 1, WeightPresent: true}}
	s := f.TownScreen().(*townScreen)
	s.room, s.shopMember = roomShop, i
	takeFromShelf(s, roomArmour)
	if action := click(s, ui.ShopControlButton, 1); !strings.HasPrefix(action.Msg, "bought") {
		t.Fatal(action.Msg)
	}
}

// modTownKeyless is a SAVE as the engine wrote it before marks named their
// items: the mark's items and positions without mod and key.
func modTownKeyless(t *testing.T, raw []byte) []byte {
	t.Helper()
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	mark := modTownMark(t, raw)
	mark.Coded = nil
	for i := range mark.Items {
		mark.Items[i].Mod, mark.Items[i].Key = "", ""
	}
	for i := range mark.Positions {
		mark.Positions[i].Mod, mark.Positions[i].Key = "", ""
	}
	payload, err := json.Marshal(mark)
	if err != nil {
		t.Fatal(err)
	}
	if err := sav.SetNativeMods(&doc.State, payload); err != nil {
		t.Fatal(err)
	}
	out, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// modTownMark is the mark of a SAVE.
func modTownMark(t *testing.T, raw []byte) modMark {
	t.Helper()
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	mark, present, err := readModMark(doc)
	if err != nil || !present {
		t.Fatal("no mod mark", err)
	}
	return mark
}

// A town save whose mod no longer defines an item in the hero's pack loads
// with the item gone and the list naming it; the loaded file is untouched,
// and the next SAVE carries the new mark and loads with no list.
func TestATownSaveLoadsWithoutThePackItemItsModNoLongerDefines(t *testing.T) {
	f := currentTrainingCity(t)
	item := mapload.ModItem{Mod: "skill-cap", Key: "x", Code: 0x0e01, StandInCode: 0x0e02}
	f.Table.Mods.Items = []mapload.ModItem{item}
	set := modTestSet(150)
	if err := f.SetMods(rules.Default(), set, false); err != nil {
		t.Fatal(err)
	}
	buyTrainingItem(t, f)
	raw := modTownSave(t, f)
	kept := bytes.Clone(raw)
	hero := trainingPartyMember(t, f, "hero")

	same := modTownFront(t, f, []mapload.ModItem{item}, set, rules.Default())
	if _, town, err := same.RestoreOriginal(raw); err != nil || !town {
		t.Fatal("the unchanged mods' LOAD", town, err)
	}
	if !slices.Contains(modTownCodes(same, "hero"), item.Code) {
		t.Fatal("the unchanged mods' LOAD lost the item")
	}

	edited := modFilesEdited(set)
	next := modTownFront(t, f, nil, edited, rules.Default())
	_, town, err := next.RestoreOriginal(raw)
	rows := modLoadRows(t, err)
	if want := []ui.ModMismatchRow{{Kind: ui.ModMismatchItemPack, Who: hero.Name, Mod: "skill-cap", What: "x"}}; !town || !reflect.DeepEqual(rows, want) {
		t.Fatalf("town %v rows %+v, want %+v", town, rows, want)
	}
	if codes := modTownCodes(next, "hero"); slices.Contains(codes, item.Code) || slices.Contains(codes, item.StandInCode) {
		t.Fatalf("the hero still holds %#x", codes)
	}
	root := cityShopRoots(t, next, slices.IndexFunc(next.Carried, func(p mapload.PartyMember) bool { return p.ID == "hero" }))
	if len(root.Pack) != 0 {
		t.Fatalf("the pack root still names %v", root.Pack)
	}
	if !bytes.Equal(raw, kept) {
		t.Fatal("the LOAD changed the file it read")
	}

	again := modTownSave(t, next)
	if mark := modTownMark(t, again); mark.SetDigest != edited.Digest() || len(mark.Items) != 0 {
		t.Fatalf("the next SAVE marks %s with %d items, want %s", mark.SetDigest, len(mark.Items), edited.Digest())
	}
	third := modTownFront(t, f, nil, edited, rules.Default())
	if _, town, err := third.RestoreOriginal(again); err != nil || !town {
		t.Fatal("the next SAVE's LOAD", town, err)
	}
}

// A town save whose mod changed only its files, with nothing the active mods
// no longer hold, loads with no list.
func TestATownSaveWhoseModChangedOnlyItsFilesLoadsWithNoList(t *testing.T) {
	f := currentTrainingCity(t)
	set := modTestSet(150)
	if err := f.SetMods(rules.Default(), set, false); err != nil {
		t.Fatal(err)
	}
	raw := modTownSave(t, f)
	for _, now := range []mod.Set{modFilesEdited(set), func() mod.Set {
		s := modFilesEdited(set)
		s.Mods[0].Version = "1.1.0"
		return s
	}()} {
		next := modTownFront(t, f, nil, now, rules.Default())
		if _, town, err := next.RestoreOriginal(raw); err != nil || !town {
			t.Fatalf("%+v: %v %v", now, town, err)
		}
	}
}

// A town save whose mod no longer defines the item the hero wears loads with
// the slot empty and the item in no pack.
func TestATownSaveLoadsWithoutTheWornItemItsModNoLongerDefines(t *testing.T) {
	f, screen := shopRoom(t, nil)
	f.Town.open = true
	f.Carried[0].ID, f.Carried[0].Name = "hero", "Hero"
	f.Carried[0].StartingHero, f.Carried[0].PlayerCharacter = true, true
	f.Carried[0].Profile.Fighter = true
	f.Carried[0].Hero = data.NewHero(data.Spread{Body: 25, Reaction: 25, Mind: 25, Spirit: 25}, 1)
	item := f.Shop.Shelf(ShelfArmour)[shopWearableShelfIndex(t, f, ShelfArmour)].Instance()
	slot, _ := EquipTarget(data.ItemCode(item.Code), f.Table)
	cityShopSetTestPack(t, f, 0, sim.StackItem(item, 1))
	cityShopGraph(t, f)
	if a := screen.shopEquipFromPack(screen.packCell(0)); a.Msg != "worn" {
		t.Fatal(a)
	}
	doc, err := sav.DecodeDocumentData(cityProjectionSave(t, f))
	if err != nil {
		t.Fatal(err)
	}
	row := uint32(0)
	for i := range doc.Objects {
		if code, err := savedStructureValue(&doc.Objects[i], "F40"); err == nil && uint16(code) == item.Code && equipmentRecordClass(doc.Objects[i].Class) {
			row, _ = savedStructureValue(&doc.Objects[i], "T0C")
		}
	}
	worn := mapload.ModItem{Mod: "skill-cap", Key: "w", Code: item.Code, Row: uint8(row), StandInCode: item.Code, StandInRow: uint8(row)}
	f.Table.Mods.Items = []mapload.ModItem{worn}
	set := modTestSet(150)
	if err := f.SetMods(rules.Default(), set, false); err != nil {
		t.Fatal(err)
	}
	raw := cityProjectionSave(t, f)
	if mark := modTownMark(t, raw); len(mark.Items) != 1 {
		t.Fatalf("the mark holds %+v", mark.Items)
	}
	next := modTownFront(t, f, nil, modFilesEdited(set), rules.Default())
	_, town, err := next.RestoreOriginal(raw)
	rows := modLoadRows(t, err)
	if want := []ui.ModMismatchRow{{Kind: ui.ModMismatchItemWorn, Who: "Hero", Mod: "skill-cap", What: "w"}}; !town || !reflect.DeepEqual(rows, want) {
		t.Fatalf("town %v rows %+v, want %+v", town, rows, want)
	}
	if codes := modTownCodes(next, "hero"); slices.Contains(codes, item.Code) {
		t.Fatalf("the hero still holds %#x", codes)
	}
	if root := cityShopRoots(t, next, 0); root.Worn[slot-1] != 0 || len(root.Pack) != 0 {
		t.Fatalf("roots %+v", root)
	}
	if again := cityShopColdLoad(t, next); len(modTownCodes(again, "hero")) != 0 {
		t.Fatal("the next SAVE brought the item back")
	}

	// With the mod off the save keeps the item, and the mod brings it back worn.
	want := []ui.ModMismatchRow{{Kind: ui.ModMismatchItemWorn, Fate: ui.ModFateKept, Who: "Hero", Mod: "skill-cap", What: "w"}}
	without := modTownFront(t, f, nil, mod.Set{}, rules.Default())
	_, town, err = without.RestoreOriginal(raw)
	if rows := modLoadRows(t, err); !town || !slices.Equal(rows, want) || slices.Contains(modTownCodes(without, "hero"), item.Code) {
		t.Fatalf("without the mod: town %v rows %+v, want %+v", town, rows, want)
	}
	want[0].Fate = ui.ModFateReturned
	with := modTownFront(t, f, []mapload.ModItem{worn}, set, rules.Default())
	_, town, err = with.RestoreOriginal(cityProjectionSave(t, without))
	if rows := modLoadRows(t, err); !town || !slices.Equal(rows, want) || cityShopRoots(t, with, 0).Worn[slot-1] == 0 {
		t.Fatalf("with the mod again: town %v rows %+v, want %+v", town, rows, want)
	}
}

// Under changed mods a stamped item stays the item its mod and key name,
// though its code moved: an item inserted or removed before it shifts the
// codes, and two items sharing a stand-in do not trade places. Nothing went,
// so the LOAD answers no list.
func TestATownSaveKeepsItsModItemsWhenTheirCodesShift(t *testing.T) {
	x := mapload.ModItem{Mod: "skill-cap", Key: "x", StandInCode: 0x0e02}
	y := mapload.ModItem{Mod: "skill-cap", Key: "y", StandInCode: 0x0e02}
	at := func(m mapload.ModItem, code uint16) mapload.ModItem {
		m.Code = code
		return m
	}
	for _, c := range []struct {
		name       string
		saved, now []mapload.ModItem
		// bought and want are the hero's and the companion's code, 0 for none.
		bought, want [2]uint16
	}{
		{"an item inserted before", []mapload.ModItem{at(x, 0x0e01)}, []mapload.ModItem{at(y, 0x0e01), at(x, 0x0e03)},
			[2]uint16{0x0e01}, [2]uint16{0x0e03}},
		{"an item removed before", []mapload.ModItem{at(y, 0x0e01), at(x, 0x0e03)}, []mapload.ModItem{at(x, 0x0e01)},
			[2]uint16{0x0e03}, [2]uint16{0x0e01}},
		{"two items sharing a stand-in in the other order", []mapload.ModItem{at(x, 0x0e01), at(y, 0x0e03)},
			[]mapload.ModItem{at(y, 0x0e01), at(x, 0x0e03)}, [2]uint16{0x0e01, 0x0e03}, [2]uint16{0x0e03, 0x0e01}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := currentTrainingCity(t)
			f.Table.Mods.Items = c.saved
			set := modTestSet(150)
			if err := f.SetMods(rules.Default(), set, false); err != nil {
				t.Fatal(err)
			}
			for i, code := range c.bought {
				if code != 0 {
					modTownBuy(t, f, i, code)
				}
			}
			raw := modTownSave(t, f)
			next := modTownFront(t, f, c.now, modFilesEdited(set), rules.Default())
			if _, town, err := next.RestoreOriginal(raw); err != nil || !town {
				t.Fatal("LOAD", town, err)
			}
			for i, want := range c.want {
				if want == 0 {
					continue
				}
				got := modTownCodes(next, next.Carried[i].ID)
				if !slices.Contains(got, want) || c.bought[i] != want && slices.Contains(got, c.bought[i]) {
					t.Errorf("member %d holds %#x, want %#x", i, got, want)
				}
			}
		})
	}
}

func TestSecondTownFileKeepsTheBagTreasureByKey(t *testing.T) {
	f := coldSecondTown(t, secondTownSave(t))
	set := modTestSet(150)
	set.Base = "rom2-en"
	cup := mapload.ModItem{Mod: "skill-cap", Key: "cup", Code: 0x0e1d, StandInCode: 0x0e1d, Treasure: true}
	f.Table.Mods.Items = []mapload.ModItem{cup}
	if err := f.SetMods(rules.Default(), set, false); err != nil {
		t.Fatal(err)
	}
	*f.Town.second.heroBag() = []sim.ItemInstance{{Code: cup.Code, Price: 75}}
	raw := modTownSave(t, f)
	urn := cup
	urn.Key = "urn"
	cup.Code, cup.StandInCode = 0x0e1e, 0x0e1e
	edited := modFilesEdited(set)
	next := modTownFront(t, f, []mapload.ModItem{urn, cup}, edited, rules.Default())
	if _, town, err := next.RestoreOriginal(raw); err != nil || !town {
		t.Fatal("moved treasure", town, err)
	}
	if bag := *next.Town.second.heroBag(); len(bag) != 1 || bag[0].Code != cup.Code || bag[0].Price != 75 {
		t.Fatalf("want the cup at its new code with its saved price, got %+v", bag)
	}
	next = modTownFront(t, f, []mapload.ModItem{urn}, edited, rules.Default())
	_, town, err := next.RestoreOriginal(raw)
	rows := modLoadRows(t, err)
	if !town || !slices.ContainsFunc(rows, func(r ui.ModMismatchRow) bool {
		return r.Kind == ui.ModMismatchItemPack && r.Mod == cup.Mod && r.What == cup.Key
	}) {
		t.Fatalf("missing cup, town %v, notice %+v", town, rows)
	}
	if bag := *next.Town.second.heroBag(); len(bag) != 0 {
		t.Fatalf("removed treasure left %+v", bag)
	}
}

// A save written before marks named their items: under changed mods it loads
// and matches an item by its number, with a line that says so; under its own
// mods it loads with the item and no list.
func TestATownSaveWrittenBeforeItemKeys(t *testing.T) {
	item := mapload.ModItem{Mod: "skill-cap", Key: "x", Code: 0x0e01, StandInCode: 0x0e02}
	f := currentTrainingCity(t)
	f.Table.Mods.Items = []mapload.ModItem{item}
	set := modTestSet(150)
	if err := f.SetMods(rules.Default(), set, false); err != nil {
		t.Fatal(err)
	}
	empty := modTownKeyless(t, modTownSave(t, f))
	modTownBuy(t, f, 0, item.Code)
	held := modTownKeyless(t, modTownSave(t, f))
	if mark := modTownMark(t, held); len(mark.Items) != 1 || mark.Items[0].Key != "" {
		t.Fatalf("the keyless mark holds %+v", mark.Items)
	}
	edited := modFilesEdited(set)
	items := []mapload.ModItem{item}
	if _, town, err := modTownFront(t, f, items, edited, rules.Default()).RestoreOriginal(empty); err != nil || !town {
		t.Fatal("a keyless save without items", town, err)
	}
	numbered := modTownFront(t, f, items, edited, rules.Default())
	_, _, err := numbered.RestoreOriginal(held)
	if rows := modLoadRows(t, err); !slices.Equal(rows, []ui.ModMismatchRow{{Kind: ui.ModMismatchItemNumber}}) || !slices.Contains(modTownCodes(numbered, "hero"), item.Code) {
		t.Fatalf("a keyless save with an item: %+v", rows)
	}
	same := modTownFront(t, f, items, set, rules.Default())
	if _, town, err := same.RestoreOriginal(held); err != nil || !town || !slices.Contains(modTownCodes(same, "hero"), item.Code) {
		t.Fatal("a keyless save under its own mods", town, err)
	}
}

// A tavern hire, whom no town picker shows, gives up a removed item through
// the same take as any member. The whole LOAD with a hire needs install hire
// data, so the take runs on the restored session directly.
func TestARemovedItemComesOffATavernHireToo(t *testing.T) {
	f := currentTrainingCity(t)
	if len(f.Carried) < 2 {
		t.Fatal("the fixture party has no companion")
	}
	modTownBuy(t, f, 1, 0x0e01)
	root := cityShopRoots(t, f, 1)
	if len(root.Pack) != 1 {
		t.Fatalf("the companion's pack root is %v", root.Pack)
	}
	// A human hire, tavern type 3, keeps his own pack.
	f.Carried[1].MercenaryType = 3
	if !f.Carried[1].Hired() || f.Carried[1].UnitMember() || townPickerIndex(f.Carried, 1) == 1 {
		t.Fatal("the companion is not a hire the pickers skip")
	}
	hire, hero := f.Carried[1].ID, slices.Clone(modTownCodes(f, f.Carried[0].ID))
	if err := f.takeModLoss(&f.CampaignSession, modTownLoss{items: []modLostItem{{member: hire, id: root.Pack[0]}}}); err != nil {
		t.Fatal(err)
	}
	if codes := modTownCodes(f, hire); slices.Contains(codes, 0x0e01) {
		t.Fatalf("the hire still holds %#x", codes)
	}
	if root := cityShopRoots(t, f, 1); len(root.Pack) != 0 {
		t.Fatalf("the hire's pack root still names %v", root.Pack)
	}
	if !reflect.DeepEqual(modTownCodes(f, f.Carried[0].ID), hero) {
		t.Fatal("the take touched another member")
	}
}

// A town save whose skills stand above the cap its mod now gives loads with
// each lowered skill held to the cap and listed.
func TestATownSaveLoadsWithItsSkillsHeldToTheLoweredCap(t *testing.T) {
	f := currentTrainingCity(t)
	high, err := rules.New(rules.Params{SkillCap: 150})
	if err != nil {
		t.Fatal(err)
	}
	set := modTestSet(150)
	if err := f.SetMods(high, set, false); err != nil {
		t.Fatal(err)
	}
	doc, err := sav.DecodeDocumentData(modTownSave(t, f))
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range modTestActors(t, doc) {
		raiseActor(t, &doc, i, 120)
	}
	if err := markDocumentForMods(&doc, set, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	same := modTownFront(t, f, nil, set, high)
	if _, _, err := same.RestoreOriginal(raw); err != nil || trainingPartyMember(t, same, "hero").Hero.Skill[1] != 120 {
		t.Fatal("the unchanged mods' LOAD", err)
	}
	low, err := rules.New(rules.Params{SkillCap: 110})
	if err != nil {
		t.Fatal(err)
	}
	// Edited files and another setting value take the same one path.
	for _, now := range []mod.Set{modFilesEdited(set), modTestSet(110)} {
		next := modTownFront(t, f, nil, now, low)
		_, town, err := next.RestoreOriginal(raw)
		rows := modLoadRows(t, err)
		hero := trainingPartyMember(t, next, "hero")
		what := "blade"
		if hero.Mage {
			what = "fire"
		}
		want := ui.ModMismatchRow{Kind: ui.ModMismatchSkill, Who: hero.Name, What: what, Saved: "120", Current: "110"}
		if !town || !slices.Contains(rows, want) || hero.Hero.Skill[1] != 110 {
			t.Fatalf("%v: town %v rows %+v skill %d, want %+v", now, town, rows, hero.Hero.Skill[1], want)
		}
		for _, r := range rows {
			if r.Kind != ui.ModMismatchSkill || !slices.ContainsFunc(next.Carried, func(p mapload.PartyMember) bool { return p.Name == r.Who }) {
				t.Fatalf("row %+v names no party member's skill", r)
			}
		}
	}

	ordinary, err := sav.DecodeDocumentData(modTownSave(t, f))
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range modTestActors(t, ordinary) {
		raiseActor(t, &ordinary, i, 90)
	}
	if err := markDocumentForMods(&ordinary, set, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	first, err := sav.EncodeDocumentData(ordinary)
	if err != nil {
		t.Fatal(err)
	}
	secondSet := modTestSet(150)
	secondSet.Base = "rom2-en"
	second := coldSecondTown(t, secondTownSave(t))
	if err := second.SetMods(high, secondSet, false); err != nil {
		t.Fatal(err)
	}
	check := func(raw []byte, next *FrontEnd, slot int, saved, cap, bonus int32) {
		t.Helper()
		if len(modTownMark(t, raw).Domain) != 0 {
			t.Fatal("ordinary skills should need no mark entry")
		}
		_, town, err := next.RestoreOriginal(raw)
		rows := modLoadRows(t, err)
		p := trainingPartyMember(t, next, "hero")
		words := modSkillWords[0]
		if p.Mage {
			words = modSkillWords[1]
		}
		want := ui.ModMismatchRow{Kind: ui.ModMismatchSkill, Who: p.Name, What: words[slot], Saved: strconv.Itoa(int(saved)), Current: strconv.Itoa(int(cap))}
		if !town || !slices.Contains(rows, want) {
			t.Fatalf("ordinary skills %v, town %t, rows %+v, want %+v", p.Hero.Skill, town, rows, want)
		}
		xp := mapload.TableRules(next.Table).SkillXP(cap)
		if _, source := mapload.SourceSkills(p); source {
			xp, err = rules.SchoolTrainedXP(cap)
			if err != nil {
				t.Fatal(err)
			}
		}
		checkHeld := func(m mapload.PartyMember) {
			t.Helper()
			trained, ok := mapload.SourceSkills(m)
			if !ok {
				trained = m.Hero.Skill
			}
			if trained[slot] != cap || m.Hero.Skill[slot] != cap+bonus || m.Carry == nil || m.Carry.SkillXP[slot] != xp {
				t.Fatalf("trained %v, effective %v, carry %+v, want %d + %d and %d XP", trained, m.Hero.Skill, m.Carry, cap, bonus, xp)
			}
		}
		checkHeld(p)
		again := modTownSave(t, next)
		cold := modTownFront(t, next, nil, next.ModSet(), mapload.TableRules(next.Table))
		if _, town, err := cold.RestoreOriginal(again); err != nil || !town {
			t.Fatal("capped town reloaded with a notice or error", town, err)
		}
		checkHeld(trainingPartyMember(t, cold, "hero"))
	}
	lower := func(cap int32) sim.Rules {
		t.Helper()
		r, err := rules.New(rules.Params{SkillCap: cap})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	check(first, modTownFront(t, f, nil, modFilesEdited(set), lower(80)), 1, 90, 80, 2)
	check(modTownSave(t, second), modTownFront(t, second, nil, modFilesEdited(secondSet), lower(15)), 2, 20, 15, 0)

	under := modTownFront(t, f, nil, modFilesEdited(set), lower(10))
	if _, town, err := under.RestoreOriginal(modTownSave(t, f)); err != nil || !town {
		t.Fatal("a source bonus alone caused a notice", town, err)
	}
	source := trainingPartyMember(t, under, "hero")
	if trained, ok := mapload.SourceSkills(source); !ok || trained[1] != 9 || source.Hero.Skill[1] != 11 || source.Carry.SkillXP[1] != 1400 {
		t.Fatalf("source training %v, effective %v, carry %+v", trained, source.Hero.Skill, source.Carry)
	}

	equipped, screen := shopRoom(t, nil)
	equipped.Town.open = true
	hero := &equipped.Carried[0]
	hero.ID, hero.Name, hero.StartingHero, hero.PlayerCharacter, hero.Profile.Fighter = "hero", "Hero", true, true, true
	hero.Hero = data.NewHero(data.Spread{Body: 25, Reaction: 25, Mind: 25, Spirit: 25}, 1)
	hero.Hero.Skill[1], hero.Carry.SkillXP[1] = 79, high.SkillXP(79)
	item := equipped.Shop.Shelf(ShelfArmour)[shopWearableShelfIndex(t, equipped, ShelfArmour)].Instance()
	item.Effects = []sim.ItemEffect{{Kind: 27, Operand: 3}}
	cityShopSetTestPack(t, equipped, 0, sim.StackItem(item, 1))
	cityShopGraph(t, equipped)
	if action := screen.shopEquipFromPack(screen.packCell(0)); action.Msg != "worn" {
		t.Fatal(action)
	}
	if err := equipped.SetMods(high, set, false); err != nil {
		t.Fatal(err)
	}
	worn := modTownFront(t, equipped, nil, modFilesEdited(set), lower(80))
	if _, town, err := worn.RestoreOriginal(modTownSave(t, equipped)); err != nil || !town {
		t.Fatal("a worn bonus alone caused a notice", town, err)
	}
	p := trainingPartyMember(t, worn, "hero")
	d, _, _ := mapload.PartyDisplayWithTable(p, worn.Table)
	if p.Hero.Skill[1] != 79 || p.Carry == nil || p.Carry.SkillXP[1] != high.SkillXP(79) || d.Skill[1] != 82 {
		t.Fatalf("worn bonus: training %v, effective %v, carry %+v", p.Hero.Skill, d.Skill, p.Carry)
	}
}

// A town save's campaign under changed mods drops each mission the active
// campaign no longer declares, as a child, a selection and an inn candidate;
// the same file under unchanged mods keeps today's refusal.
func TestATownSaveUnderChangedModsDropsTheMissionsItsCampaignLost(t *testing.T) {
	c, projection := restoredCampaignFixture()
	c.Side, c.Offered = []int{41}, []int{30, 40, 50, 60}
	for _, selected := range []uint32{41, 51} {
		p := projection
		p.SelectedMission = selected
		saved := originalSaveWithCampaign(t, 0, p)
		sf, err := sav.Open(saved)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := decodeOriginalCampaign(sf, saved, c, originalFileState{}, false); err == nil || !strings.Contains(err.Error(), "mission 51 is not a declared side mission") {
			t.Fatalf("unchanged mods: %v", err)
		}
		d, err := decodeOriginalCampaign(sf, saved, c, originalFileState{}, true)
		if err != nil || !slices.Equal(d.dropped, []int{51}) {
			t.Fatalf("changed mods: %v dropped %v", err, d)
		}
		want := int(selected)
		if selected == 51 {
			want = 50
		}
		if len(d.progress.children) != 1 || d.progress.children[0].mission != 41 || d.progress.selected != want ||
			!slices.Equal(d.progress.innNPC, []int{1, 2}) || !slices.Equal(d.progress.innMission, []int{0, 50}) {
			t.Fatalf("progress %+v", d.progress)
		}
	}
	if rows := droppedMissionRows([]int{51}); !reflect.DeepEqual(rows, []ui.ModMismatchRow{{Kind: ui.ModMismatchMission, What: "51"}}) {
		t.Fatalf("rows %+v", rows)
	}
}

// A town save's guest records under changed mods take the number their
// mission has now, or are dropped and listed when it is gone.
func TestATownSaveUnderChangedModsHoldsItsGuestsToTheDeclaredMissions(t *testing.T) {
	mods := mapload.ModContext{Missions: mod.MissionData{Missions: []mod.Mission{{Mod: "m", Key: "a", Number: 27}}}}
	s := &currentSessionData{GuestWaiting: true, Guest: &currentGuest{Mod: "m", Key: "a", Number: 25,
		Previous: &currentGuest{Mod: "m", Key: "gone", Number: 26}}}
	rows := adoptChangedGuests(s, mods)
	if !reflect.DeepEqual(rows, []ui.ModMismatchRow{{Kind: ui.ModMismatchGuest, Mod: "m", What: "26"}}) ||
		s.Guest == nil || s.Guest.Number != 27 || s.Guest.Previous != nil || !s.GuestWaiting {
		t.Fatalf("rows %+v session %+v", rows, s)
	}
	s = &currentSessionData{GuestWaiting: true, Guest: &currentGuest{Mod: "m", Key: "gone", Number: 26}}
	if rows := adoptChangedGuests(s, mods); len(rows) != 1 || s.Guest != nil || s.GuestWaiting {
		t.Fatalf("rows %+v session %+v", rows, s)
	}
	if rows := adoptChangedGuests(nil, mods); rows != nil {
		t.Fatal(rows)
	}
}

// A town save loads under another load order of its mods, and as changed, so
// its items are matched by mod and key, as in a mission. The item
// codes of a waiting guest's and the second campaign's records follow.
func TestATownSaveLoadsUnderAnotherLoadOrder(t *testing.T) {
	doc, err := sav.DecodeDocumentData(modTestSAV(t))
	if err != nil {
		t.Fatal(err)
	}
	set := modTestSet(150)
	set.Mods = append(set.Mods, mod.SetEntry{ID: "extra", Version: "2", Digest: "e"})
	item := func(code uint16) []mapload.ModItem {
		return []mapload.ModItem{{Mod: "skill-cap", Key: "x", Code: code, StandInCode: 0x0e02}}
	}
	if err := markDocumentForMods(&doc, set, item(0x0e01), nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	guest := captureCurrentParty(0, mapload.PartyMember{CompanionNPC: 23, Carried: []uint16{0x0e01}})
	waiting := mapload.PartyMember{Name: "Waiting", CompanionNPC: 22, Mage: true, Carry: &mapload.Carry{},
		Positions: []sim.Position{{Key: "cloak", Slot: sim.EquipSlots + 1, Item: sim.PlainItem(0x0e01)}}}
	entry := captureCurrentParty(0, mapload.PartyMember{Name: "At entry", CompanionNPC: 23, Positions: waiting.Positions})
	waiting.Hero.Skill[1] = 90
	waiting.Carry.SkillXP[1] = rules.Default().SkillXP(90)
	earlier := captureCurrentParty(0, waiting)
	waiting.Hero.Skill[1], waiting.Carry.SkillXP[1] = 85, rules.Default().SkillXP(85)
	start := captureCurrentParty(0, waiting)
	hero := captureCurrentParty(0, mapload.PartyMember{Worn: [sim.EquipSlots]uint16{0x0e01}})
	records, err := json.Marshal(currentActionData{Version: 1, Session: &currentSessionData{
		Game: base.GameROM2,
		Guest: &currentGuest{Mod: "skill-cap", Key: "m", Number: 26, Start: &entry, Member: &guest,
			Previous: &currentGuest{Mod: "skill-cap", Key: "prior", Number: 25, Member: &earlier, Start: &start}},
		Second: &currentSecondCampaign{Current: currentSecondLocation{1, 10}, Available: []currentSecondLocation{{1, 10}},
			Party: []currentPartyMember{hero}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := sav.SetNativeActions(&doc.State, records); err != nil {
		t.Fatal(err)
	}
	town, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	doc.Head.Mission = 3
	mission, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	swapped := set
	swapped.Mods = []mod.SetEntry{set.Mods[1], set.Mods[0]}
	low, err := rules.New(rules.Params{SkillCap: 80})
	if err != nil {
		t.Fatal(err)
	}
	ctx := mapload.ModContext{Set: swapped, Items: item(0x0e03), Missions: mod.MissionData{Missions: []mod.Mission{
		{Mod: "skill-cap", Key: "prior", Number: 25, After: 20, Guest: 22},
		{Mod: "skill-cap", Key: "m", Number: 26, After: 25, Guest: 23},
	}}}
	load, err := applyModMark(town, ctx, low)
	if err != nil || !load.changed {
		t.Fatalf("a town save under another order: %v", err)
	}
	got, err := sav.DecodeDocumentData(load.saved)
	if err != nil {
		t.Fatal(err)
	}
	a, err := readCurrentActions(&got)
	if err != nil {
		t.Fatal(err)
	}
	for _, snapshot := range []*currentPartyMember{a.Session.Guest.Start, a.Session.Guest.Member} {
		if carried := snapshot.Member.Carried; !slices.Equal(carried, []uint16{0x0e03}) {
			t.Fatalf("the waiting guest carries %#x", carried)
		}
	}
	if worn := a.Session.Second.Party[0].Member.Worn[0]; worn != 0x0e03 {
		t.Fatalf("the second campaign's hero wears %#x", worn)
	}
	chain, err := restoreGuest(a.Session, ctx)
	if err != nil {
		t.Fatal(err)
	}
	src := &originalSource{mods: load, guest: chain}
	var draft CampaignSession
	var loss modTownLoss
	if err := draft.forgetGoneSpells(src, &mapload.Table{Rules: low}, nil, &loss, nil, nil); err != nil {
		t.Fatal(err)
	}
	links, _ := (campaignHeroes{records: chain}).links()
	if len(links) != 2 || links[1].member == nil {
		t.Fatal("the earlier guest is missing")
	}
	for _, p := range []mapload.PartyMember{*links[1].member, links[1].start} {
		if len(p.Positions) != 0 || !slices.Equal(p.Carried, []uint16{0x0e03}) || !slices.Equal(p.Carry.Items, p.Carried) ||
			p.Hero.Skill[1] != 80 || p.Carry.SkillXP[1] != low.SkillXP(80) {
			t.Fatalf("earlier guest after the change: %+v", p)
		}
	}
	want := []ui.ModMismatchRow{
		{Kind: ui.ModMismatchLayer, Who: waiting.Name, Mod: "skill-cap", What: "x"},
		{Kind: ui.ModMismatchSkill, Who: waiting.Name, What: "fire", Saved: "90", Current: "80"},
	}
	if !slices.Equal(loss.rows, want) {
		t.Fatalf("waiting losses %+v, want %+v", loss.rows, want)
	}
	if l, err := applyModMark(mission, ctx, low); err != nil || !l.changed {
		t.Fatalf("a mission save under another order: %v", err)
	}
}

func TestChangedModsAdmitATownAndAMissionSave(t *testing.T) {
	doc, err := sav.DecodeDocumentData(modTestSAV(t))
	if err != nil {
		t.Fatal(err)
	}
	set := modTestSet(150)
	if err := markDocumentForMods(&doc, set, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	town, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	doc.Head.Mission = 3
	mission, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	edited := modFilesEdited(set)
	if load, err := applyModMark(town, mapload.ModContext{Set: edited}, rules.Rules{}); err != nil || !load.changed {
		t.Fatalf("a town save under edited files: %v", err)
	}
	if load, err := applyModMark(town, mapload.ModContext{Set: modTestSet(140)}, rules.Rules{}); err != nil || !load.changed {
		t.Fatalf("a town save under another setting: %v", err)
	}
	extra := modFilesEdited(set)
	extra.Mods = append(extra.Mods, mod.SetEntry{ID: "extra", Version: "2", Digest: "e"})
	renamed := modFilesEdited(set)
	renamed.Mods[0].ID = "skill-cap-2"
	for _, c := range []struct {
		name  string
		saved []byte
		now   mod.Set
	}{
		{"a mission save with one mod more", mission, extra},
		{"a town save with one mod more", town, extra},
		{"a town save under a renamed mod", town, renamed},
		{"a mission save under a renamed mod", mission, renamed},
	} {
		if load, err := applyModMark(c.saved, mapload.ModContext{Set: c.now}, rules.Rules{}); err != nil || !load.changed {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// A town's list names a holder as the town's character pane does: a name of the
// install's code page by its letters, a nameless one by his class.
func TestATownListNamesTheHolderAsTheTownDoes(t *testing.T) {
	in := &InstallResources{Words: ui.Words{UnitNames: []string{"", "Fighter"}}}
	party := []mapload.PartyMember{{Name: "\x83\x90"}, {StartingHero: true, Class: 1}}
	var rows, want []ui.ModMismatchRow
	for _, k := range []ui.ModMismatchKind{ui.ModMismatchItemPack, ui.ModMismatchItemWorn, ui.ModMismatchLayer, ui.ModMismatchSkill, ui.ModMismatchSpell} {
		for who, name := range []string{"\u0413\u0420", "Fighter"} {
			rows = append(rows, ui.ModMismatchRow{Kind: k, Who: party[who].Name})
			want = append(want, ui.ModMismatchRow{Kind: k, Who: name})
		}
	}
	// One holder's rows stand together, in the order of the party.
	slices.SortStableFunc(want, func(a, b ui.ModMismatchRow) int { return cmp.Compare(b.Who, a.Who) })
	if got := in.townRows(rows, party, 1); !slices.Equal(got, want) {
		t.Fatalf("%+v, want %+v", got, want)
	}
	// The pack of the second game's town may not name the hero, who has a name.
	named := []mapload.PartyMember{party[0], {Name: "Aldor", StartingHero: true}}
	unnamed := []ui.ModMismatchRow{{Kind: ui.ModMismatchItemPack, Mod: "m"}}
	if got := in.townRows(unnamed, named, 1); len(got) != 1 || got[0].Who != "Aldor" {
		t.Fatalf("the hero's row without his name reads %+v", got)
	}
	// Loss control: a row that names no holder keeps its words.
	if set := []ui.ModMismatchRow{{Kind: ui.ModMismatchState, Mod: "m"}}; !slices.Equal(in.townRows(set, party, 1), set) {
		t.Fatal("a row without a holder gained one")
	}
}
