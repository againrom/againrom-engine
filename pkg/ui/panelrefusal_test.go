package ui

import (
	"testing"

	"againrom/pkg/render/terrain"
)

// The panel is silent while an item is in the hand (MENU-543). M raises no
// mode without a selection in the first game (AI-PANEL-060) and does in the
// second (DIV-7543).
func TestThePanelAndTheOrderKeysRefuseAsTheOriginalDoes(t *testing.T) {
	v, err := NewViewer("panel-refusal", terrain.Grid{
		Width: 32, Height: 32, Tiles: make([]uint16, 32*32),
	}, &terrain.Tileset{})
	if err != nil {
		t.Fatalf("NewViewer: %v", err)
	}
	v.Layout(MissionFrameW, MissionFrameH)
	v.SetEntities([]MapEntity{panelEntity(1, "Warrior", 63, 100, 4, 4)})

	v.sel = selection{1}
	v.dragActive = true
	v.pressCommandPanelCell(commandCellAttack, true)
	v.pressCommandPanelCell(commandCellMove, true)
	if v.armed || v.aimedOrder() != 0 {
		t.Fatalf("an item in the hand: armed %v, order %d, want nothing", v.armed, v.aimedOrder())
	}
	v.dragActive = false
	v.pressCommandPanelCell(commandCellMove, true)
	if v.aimedOrder() != commandMove {
		t.Fatalf("an empty hand: order %d, want Move", v.aimedOrder())
	}

	v.sel, v.aimed = nil, 0
	v.armCommand(commandMove)
	if v.aimedOrder() != 0 {
		t.Fatalf("first game, no selection: order %d, want none", v.aimedOrder())
	}
	v.missionScreen.Pointer.UngatedOrderKeys = true
	v.armCommand(commandMove)
	if v.aimedOrder() != commandMove {
		t.Fatalf("second game, no selection: order %d, want Move", v.aimedOrder())
	}
}
