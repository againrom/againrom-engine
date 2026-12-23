package game

import (
	"bytes"
	"encoding/binary"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// secondSwordMission is a second-game mission whose hero holds a sword and
// carries bag; equip puts one of its items on through the World's own step.
func secondSwordMission(t *testing.T, bag ...sim.ItemInstance) (f *FrontEnd, app *ui.App, hero sim.EntityID, equip func(uint16, sim.EquipSlot)) {
	t.Helper()
	sword := sim.PlainItem(eqSwordCode)
	f, app, screen, _ := secondBagFrontOf(t, bag, secondGuardMission())
	defs := eqDefsTable(t)
	f.Table.Shapes, f.Table.Materials = actorItemModeScale("Common"), actorItemModeScale("Iron")
	f.Table.Weapons = defs.Weapons
	f.Table.Shields, f.Table.Armors = defs.Shields, defs.Armors
	f.Carried[0].WornItems[0], f.Carried[0].Worn[0] = sword, sword.Code
	f.Carried[0].WornItems[2], f.Carried[0].Worn[2] = sim.ItemInstance{}, 0
	secondBagEnter(t, f, app, screen)
	w := f.live.world
	found := false
	for _, e := range w.Entities() {
		if worn, ok := w.EquippedItems(e.ID); ok && e.Owner == sim.SelfSlot && worn[0].Code == sword.Code {
			hero, found = e.ID, true
			break
		}
	}
	if !found {
		t.Fatal("the mission holds no hero with the sword")
	}
	return f, app, hero, func(code uint16, slot sim.EquipSlot) {
		t.Helper()
		stacks, _ := w.CarriedStacks(hero)
		index := -1
		for k, s := range stacks {
			if s.Code == code {
				index = k
			}
		}
		if index < 0 {
			t.Fatalf("the hero's bag holds no %#04x: %+v", code, stacks)
		}
		sim.Step(w, []sim.Command{sim.Equip(hero, sim.ItemSlot(index), slot)})
		if worn, _ := w.EquippedItems(hero); worn[slot-1].Code != code {
			t.Fatalf("the hero holds %#04x at %d, want %#04x", worn[slot-1].Code, slot, code)
		}
	}
}

// wornHuman is the one Human of doc whose field place holds an item of code,
// and that item's record.
func wornHuman(t *testing.T, doc *sav.DocumentData, place string, code uint16) (human, item *sav.DocumentRecordData) {
	t.Helper()
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if r.Class != "Human" {
			continue
		}
		refs, _ := savedObjectRefs(r, place)
		if len(refs) != 1 || refs[0] == 0 {
			continue
		}
		if held, _ := savedStructureValue(&doc.Objects[refs[0]-1], "F40"); held != uint32(code) {
			continue
		}
		if human != nil {
			t.Fatalf("two Humans hold %#04x", code)
		}
		human, item = r, &doc.Objects[refs[0]-1]
	}
	if human == nil {
		t.Fatalf("no Human holds %#04x", code)
	}
	return human, item
}

// A second-game mission SAVE after a weapon swap writes the hero's
// weapon-arm modifier words as his held weapon's own record forms them:
// to-hit at UD4 +0x12, damage base and spread at +0x20/+0x21, each the
// weapon record's attack block (DIV-3359). The original's removal subtracts
// that record's block from these words, so words left from the previous
// weapon wrap its damage to about 243 after the next swap.
func TestSecondMissionSaveWritesTheSwappedWeaponArm(t *testing.T) {
	f, app, _, equip := secondSwordMission(t, sim.PlainItem(eqMaceCode))
	equip(eqMaceCode, 1)
	doc := checkSecondMissionFile(t, secondPageSave(t, f, app), 10)
	hero, weapon := wornHuman(t, &doc, "HeldWeapon", eqMaceCode)
	block, words := secondRecordRaw(weapon, "W52"), secondRecordRaw(hero, "UD4")
	want := []byte{block[0], block[1], block[14], block[15]}
	if got := []byte{words[0x12], words[0x13], words[0x20], words[0x21]}; !bytes.Equal(got, want) || want[2] == 0 {
		t.Fatalf("the hero's weapon-arm words %x, want his weapon's %x", got, want)
	}
}

// After a shield and a bow go on, the SAVE's defence block is the shield
// record's own with a running spell's absorption on top, and the ranged
// triple is the bow's base, its spread and the bow kind 1.
func TestAWornSwapSavesTheShotAndDefenceBytes(t *testing.T) {
	const absorption = 5
	f, app, id, equip := secondSwordMission(t, sim.PlainItem(eqShieldCode), sim.PlainItem(eqBowCode))
	equip(eqShieldCode, 2)
	if !f.live.world.RestorePotionEffect(id, sim.ActiveEffect{Kind: sim.EffectAbsorption, Mode: 1, Magnitude: absorption, Remaining: 4000}) {
		t.Fatal("the absorption is refused")
	}
	doc := checkSecondMissionFile(t, secondPageSave(t, f, app), 10)
	hero, shield := wornHuman(t, &doc, "HeldShield", eqShieldCode)
	want := bytes.Clone(secondRecordRaw(shield, "S50"))
	if len(want) != 22 {
		t.Fatalf("the shield record holds %d defence bytes", len(want))
	}
	if want = want[2:]; binary.LittleEndian.Uint16(want) == 0 {
		t.Fatal("the shield absorbs nothing")
	}
	binary.LittleEndian.PutUint16(want, binary.LittleEndian.Uint16(want)+absorption)
	if got := secondRecordRaw(hero, "UD4")[44:]; !bytes.Equal(got, want) {
		t.Fatalf("the hero's defence block %x, want the shield's and the spell's %x", got, want)
	}
	equip(eqBowCode, 1)
	doc = checkSecondMissionFile(t, secondPageSave(t, f, app), 10)
	hero, bow := wornHuman(t, &doc, "HeldWeapon", eqBowCode)
	block := secondRecordRaw(bow, "W52")
	if got, want := secondRecordRaw(hero, "UD4")[0x25:0x28], []byte{block[14], block[15], 1}; !bytes.Equal(got, want) || want[0] == 0 {
		t.Fatalf("the hero's ranged triple %x, want the bow's %x", got, want)
	}
}
