package sim

import "testing"

func TestASavedDeliveryAtABuildingKeepsThatBuilding(t *testing.T) {
	t.Parallel()

	second := structureCombatTarget()
	second.ID, second.Col = 1, 6
	w, err := NewStructuredWorld(1, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{},
		[]Entity{spEnt(1, 2, 2)}, nil, Relations{}, nil, nil, nil, GhostTemplate{},
		[]Structure{structureCombatTarget(), second})
	if err != nil {
		t.Fatalf("NewStructuredWorld: %v", err)
	}
	w.queueSpellDelivery(spellDelivery{Target: 1, TargetKind: AttackTargetStructure, Rule: hlArrow(), Remaining: 3})

	rows := w.NativeSpellDeliverySaveStates()
	if len(rows) != 1 || rows[0].Policy.Structure == nil {
		t.Fatalf("saved deliveries %+v, want one at a building", rows)
	}
	if got := *rows[0].Policy.Structure; got != 1 {
		t.Errorf("the saved delivery names building %d, want 1", got)
	}
}
