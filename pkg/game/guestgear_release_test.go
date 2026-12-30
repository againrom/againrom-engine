package game

import (
	"reflect"
	"strings"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// bestGearMember is a fresh generated hero, a mage or not.
func bestGearMember(t *testing.T, f *FrontEnd, mage bool) mapload.PartyMember {
	t.Helper()
	choices := []int{0, 0, 0}
	if mage {
		choices = []int{0, 1, 0}
	}
	party := f.ChargenParty(ui.ChargenResult{Name: "Gear", Choices: choices, Stats: []int{25, 25, 25, 25}})
	if len(party) != 1 || party[0].Mage != mage {
		t.Fatalf("generated hero: mage=%v, want %v", len(party) == 1 && party[0].Mage, mage)
	}
	return party[0]
}

// strengthThree reports that the item has exactly the Strength +3 effect.
func strengthThree(it sim.ItemInstance) bool {
	return len(it.Effects) == 1 && it.Effects[0] == sim.ItemEffect{Kind: 2, Operand: 3}
}

func TestReleaseBestGearFighter(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := releaseFront(t)
	m := bestGearMember(t, f, false)
	if err := grantGuestMember(&m, mod.GuestMember{Hero: true, Gear: mod.GuestGearBest}, f.Table); err != nil {
		t.Fatal(err)
	}
	worn := mapload.MemberItemEquipment(m, f.Table)
	sword, err := data.WeaponFromCode(data.ItemCode(worn[0].Code), f.Table.Shapes, f.Table.Materials, f.Table.Weapons)
	if err != nil || !strings.HasSuffix(sword.Name, "Crystal Two Handed Sword") || !strengthThree(worn[0]) {
		t.Fatalf("weapon = %q %+v, err %v", sword.Name, worn[0], err)
	}
	pieces := 0
	for slot := 1; slot < len(worn); slot++ {
		if worn[slot].Empty() || len(worn[slot].Effects) == 0 {
			continue
		}
		a, err := data.ArmorFromCode(data.ItemCode(worn[slot].Code), f.Table.Shapes, f.Table.Materials, f.Table.Armors)
		if err != nil || !strings.Contains(a.Name, "Crystal") || !strengthThree(worn[slot]) || strings.HasSuffix(a.Name, "Helm") || a.Slot == 6 {
			t.Fatalf("slot %d wears %q %+v (err %v), want a crystal piece with Strength +3 and no helmet", slot+1, a.Name, worn[slot], err)
		}
		pieces++
	}
	if pieces < 5 || !worn[5].Empty() {
		t.Fatalf("a fighter wears %d armour pieces, head %+v", pieces, worn[5])
	}
	d0, _, _ := mapload.PartySpawnWithTable(bestGearMember(t, f, false), f.Table)
	d1, _, _ := mapload.PartySpawnWithTable(m, f.Table)
	if d1.Body != d0.Body+3*int32(pieces+1) {
		t.Fatalf("Body %d -> %d, want +%d", d0.Body, d1.Body, 3*(pieces+1))
	}
}

func TestReleaseBestGearMage(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := releaseFront(t)
	m := bestGearMember(t, f, true)
	if err := grantGuestMember(&m, mod.GuestMember{Hero: true, Gear: mod.GuestGearBest}, f.Table); err != nil {
		t.Fatal(err)
	}
	tb := f.Table
	worn := mapload.MemberItemEquipment(m, tb)
	cast := func(it sim.ItemInstance) (string, int32) {
		for _, e := range it.Effects {
			if e.Kind == 41 {
				return tb.Spells.EntryName(int(shopstock.OperandLow(e.Operand))), shopstock.OperandPower(e.Operand)
			}
		}
		return "", 0
	}
	if spell, power := cast(worn[0]); spell != "Prismatic Spray" || power != 100 {
		t.Fatalf("held staff casts %q at %d", spell, power)
	}
	var curse bool
	for _, it := range mapload.MemberCarriedItems(m, tb) {
		if spell, power := cast(it); spell == "Stone Curse" && power == 100 {
			curse = true
		}
	}
	if !curse {
		t.Fatal("no Stone Curse staff at 100 in the pack")
	}
	best := map[int32]int32{}
	for row := range data.CatalogueRows(tb.Armors, data.ArmorShopClass) {
		for shape, mat := range row.Pairs() {
			code := row.Code(shape, mat)
			a, err := data.ArmorFromCode(code, tb.Shapes, tb.Materials, tb.Armors)
			if got, ok := mapload.ItemByModName(mapload.FullItemName(tb, code), tb); err == nil && (!ok || mapload.CodeOf(got) != code) {
				t.Errorf("%q is not read back as %#04x", mapload.FullItemName(tb, code), uint16(code))
			}
			if ok, _ := data.AllowsItem(code, true, tb.Weapons, tb.Shields, tb.Armors); err == nil && ok {
				best[a.Slot] = max(best[a.Slot], a.Defence+a.Absorption)
			}
		}
	}
	pieces := 0
	for slot := 1; slot < len(worn); slot++ {
		if worn[slot].Empty() {
			continue
		}
		a, err := data.ArmorFromCode(data.ItemCode(worn[slot].Code), tb.Shapes, tb.Materials, tb.Armors)
		if err != nil || !strengthThree(worn[slot]) || a.Defence+a.Absorption != best[a.Slot] {
			t.Fatalf("slot %d wears %q %+v (err %v); the best a mage may wear there protects %d", slot+1, a.Name, worn[slot], err, best[a.Slot])
		}
		if ok, _ := data.AllowsItem(data.ItemCode(worn[slot].Code), true, tb.Weapons, tb.Shields, tb.Armors); !ok {
			t.Fatalf("%q is no mage's", a.Name)
		}
		pieces++
	}
	if want := len(best); pieces != want {
		t.Fatalf("a mage wears %d armour pieces, want one for each of the %d slots a mage can fill", pieces, want)
	}
}

// The picks of the best-gear switch on the shipped install, as the cells they
// compose, stay what they were when the picks were named by table words.
func TestReleaseBestGearPicksAreTheShippedOnes(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := releaseFront(t)
	const fx = " {body=3}"
	cases := []struct {
		mage  bool
		cells map[int]string
		pack  []string
	}{
		{false, map[int]string{0: "Very Rare Crystal Two Handed Sword" + fx, 2: "Very Rare Crystal Ring" + fx,
			3: "Very Rare Crystal Amulet" + fx, 4: "Very Rare Crystal Plate Cuirass" + fx, 5: "Very Rare Crystal Plate Bracers" + fx,
			6: "Very Rare Crystal Scale Gauntlets" + fx, 7: "Very Rare Crystal Plate Boots" + fx}, nil},
		{true, map[int]string{0: "Wood Staff {castSpell=Prismatic_Spray:100}", 2: "Very Rare Crystal Ring" + fx,
			3: "Very Rare Meteoric Amulet" + fx, 4: "Very Rare None Hat" + fx, 5: "Very Rare None Dress" + fx,
			6: "Very Rare None Cape" + fx, 7: "Very Rare None Gloves" + fx, 8: "Very Rare None Shoes" + fx},
			[]string{"Wood Staff {castSpell=Stone_Curse:100}"}},
	}
	for _, c := range cases {
		cells, pack, err := bestGearCells(f.Table, c.mage)
		if err != nil || !reflect.DeepEqual(cells, c.cells) || !reflect.DeepEqual(pack, c.pack) {
			t.Fatalf("mage=%v: cells %v pack %v err %v, want cells %v pack %v", c.mage, cells, pack, err, c.cells, c.pack)
		}
	}
}

func TestReleaseBestGearOffChangesNothing(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := releaseFront(t)
	for _, mage := range []bool{false, true} {
		m := bestGearMember(t, f, mage)
		want := mapload.CloneParty([]mapload.PartyMember{m})[0]
		if err := grantGuestMember(&m, mod.GuestMember{Hero: true}, f.Table); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(m, want) {
			t.Fatalf("mage=%v: a member without the switch changed", mage)
		}
	}
}

// The party a mission declares reaches the gear through the one guest party
// builder: the hero and a companion each come in the gear of their class, and
// a member without the key comes as he was built.
func TestReleaseBestGearThroughTheGuestParty(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := releaseFront(t)
	hero := bestGearMember(t, f, false)
	row := mod.Mission{Party: []mod.GuestMember{{Hero: true, Gear: mod.GuestGearBest}, {Character: "npc22", Gear: mod.GuestGearBest}, {Character: "npc23"}}}
	party, err := f.guestParty(row, 0, []mapload.PartyMember{hero}, nil, true)
	if err != nil || len(party) != 3 {
		t.Fatalf("party %d, err %v", len(party), err)
	}
	for i, m := range party {
		worn := mapload.MemberItemEquipment(m, f.Table)
		if got, want := strengthThree(worn[3]), i < 2; got != want {
			t.Fatalf("member %d (mage %v) has Strength +3 on the ring: %v, want %v", i, m.Mage, got, want)
		}
	}
}

func TestReleaseBestGearCellsAreRealItems(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := releaseFront(t)
	for _, mage := range []bool{false, true} {
		cells, pack, err := bestGearCells(f.Table, mage)
		if err != nil {
			t.Fatal(err)
		}
		for pos, cell := range append(pack, mapCells(cells)...) {
			item, ok := mapload.ItemByModName(cell, f.Table)
			if !ok || item.Empty() {
				t.Fatalf("mage=%v: %q (%d) is no item", mage, cell, pos)
			}
			if icon, err := loadItemIcon(f.Archives.Containers, graphicsPrefix+data.ItemIconPath(data.ItemCode(item.Code))); icon == nil {
				t.Fatalf("mage=%v: %q has no picture: %v", mage, cell, err)
			}
		}
	}
}

func mapCells(cells map[int]string) []string {
	var out []string
	for _, c := range cells {
		out = append(out, c)
	}
	return out
}
