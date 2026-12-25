package game

import (
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A mod's piece that weighs 900,000 and holds 700,000 of magic is made with
// both, is carried and worn, makes the save SAVX, and comes back from it with
// its weight, its own capacity and the wearer's load and speed (DIV-7560).
func TestAModsHeavyPieceIsCarriedSavedAndLoadedWhole(t *testing.T) {
	const weight, magic, left = 900000, 700000, 699995
	front := func() *FrontEnd {
		f := poolFixtureFrontMap(t, synth.ALM(synth.ALMOptions{Width: 40, Height: 40}))
		f.Table, f.Humans = actorRegistryTable(), fourBaseHumans()
		f.Table.Humans = append(fourBaseHumans(), dbEntry{name: "actor runtime", params: humansParams(50, 0, 5)})
		f.Campaign = resolved(Campaign{Main: []int{10}, Offered: []int{10}, Chapters: map[int]Chapter{10: {Mission: 10}}}, nil)
		return f
	}
	arm := func(f *FrontEnd) {
		tab, pair := fixtureItemTable(10, 5, 5), testMaterial("m", "Soft Mail", "Common", "Leather", true)
		pair.Numbers = []mod.PairNumber{{Key: "weight", Value: weight, Line: 8}, {Key: "mana", Value: magic, Line: 9}}
		if err := itemFront(tab).SetModItems(mod.ItemData{Rows: []mod.ItemRow{pair}}); err != nil {
			t.Fatal(err)
		}
		f.Table.Shapes, f.Table.Materials, f.Table.Armors, f.Table.Shields, f.Table.Weapons, f.Table.Names = tab.Shapes, tab.Materials, tab.Armors, tab.Shields, tab.Weapons, tab.Names
	}
	f := front()
	party := f.ChargenParty(ui.ChargenResult{Name: "Porter", Choices: []int{0, 0, 1}, Stats: []int{31, 27, 24, 29}})
	arm(f)
	code := uint16(data.ComposeItemCode(1, 7, 0, 1))
	piece := mapload.SourceConstructedItem(sim.ItemInstance{Code: code, Price: 10}, f.Table)
	if fresh := mapload.NewItemCapacity(data.ItemCode(code), f.Table); piece.Weight != weight || fresh != magic {
		t.Fatalf("made with weight %d and capacity %d", piece.Weight, fresh)
	}
	piece.LoadedWord = piece.LoadedWord.WithCapacity(left)
	party[0].CarriedItems, party[0].Carried = []sim.ItemInstance{piece, piece.Clone()}, []uint16{code, code}
	if err := f.App("heavy").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
		t.Fatal(err)
	}
	id := f.live.mission.ids[0]
	sim.Step(f.live.world, []sim.Command{sim.Equip(id, 0, 7)})
	hero := generatedCampaignEntity(t, f, id)
	if hero.Load != weight || hero.SpeedWord() != 6 {
		t.Fatalf("the wearer's load %d and speed %d, want %d and 6", hero.Load, hero.SpeedWord(), weight)
	}
	raw, _, _ := saveCurrentEffect(t, f)
	if ext := saveExtOf(raw); ext != ".savx" {
		t.Fatalf("the save is %s, want .savx", ext)
	}
	cold := front()
	arm(cold)
	open, town, err := cold.RestoreOriginal(raw)
	if err != nil || town {
		t.Fatal("LOAD", town, err)
	}
	if err := cold.App("heavy loaded").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	assertCurrentWorldEqual(t, f.live.world, cold.live.world, "SAVE and LOAD")
	id = cold.live.mission.ids[0]
	worn, _ := cold.live.world.EquippedItems(id)
	pack, _ := cold.live.world.CarriedStacks(id)
	if len(pack) != 1 {
		t.Fatalf("the loaded pack holds %d stacks", len(pack))
	}
	for name, item := range map[string]sim.ItemInstance{"worn": worn[6], "carried": pack[0].Instance()} {
		if own, held := item.LoadedWord.Capacity(); item.Weight != weight || !held || own != left {
			t.Errorf("the %s piece loaded with weight %d and capacity %d", name, item.Weight, own)
		}
	}
	if back := generatedCampaignEntity(t, cold, id); back.Load != weight || back.SpeedWord() != hero.SpeedWord() {
		t.Errorf("the loaded wearer's load %d and speed %d", back.Load, back.SpeedWord())
	}
}
