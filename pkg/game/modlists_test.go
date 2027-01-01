package game

import (
	"slices"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

func TestModWearSlotsAreTheSlotsOfTheGame(t *testing.T) {
	slots := mod.EquipmentSlots()
	if len(slots) != sim.EquipSlots {
		t.Fatalf("the mod editor has %d wear slots, the game %d", len(slots), sim.EquipSlots)
	}
	for i, slot := range slots {
		if slot.Number != i+1 {
			t.Errorf("slot %q has number %d at place %d", slot.Name, slot.Number, i+1)
		}
	}
	added, _, err := mod.ItemData{}.PositionTable()
	if err != nil {
		t.Fatal(err)
	}
	var numbers []int
	for _, p := range added {
		numbers = append(numbers, p.Slot)
	}
	if len(numbers) == 0 || slices.Min(numbers) != sim.EquipSlots+1 {
		t.Fatalf("added positions take slots %v, want the first at %d", numbers, sim.EquipSlots+1)
	}
}

func TestEveryModDataFileHasItsWarningPage(t *testing.T) {
	without := []string{mod.ManifestName, mod.ReadmeName, mod.MissionsFile}
	for _, kind := range mod.TreeKinds() {
		for _, file := range kind.Files {
			if slices.Contains(without, file) {
				continue
			}
			page, ok := warningPage(file)
			if !ok {
				t.Errorf("%s: a warning of %s has no page", kind.Name, file)
			} else if modPageTab[page] == "" {
				t.Errorf("%s: the page %q of %s has no tab word", kind.Name, page, file)
			}
		}
	}
}
