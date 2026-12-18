package game

import (
	"fmt"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// carriedAutoHealing is the Player autohealing percentage the carried source
// loads hold. When they disagree, the first such member in party order
// decides (DIV-6694).
func carriedAutoHealing(party []mapload.PartyMember) (uint32, bool) {
	for _, member := range party {
		if member.Carry == nil || member.Carry.LiveLoad == nil {
			continue
		}
		source := member.Carry.LiveLoad.Inventory.Source
		if source.Class != 0 && source.HasOwner {
			return source.ManaReservePercent, true
		}
	}
	return 0, false
}

func (mw *mapWorld) autoHealingSetting() int {
	mode := -1
	if percent, present := mw.world.AutoHealing(mw.localSlot); present {
		switch percent {
		case 100:
			mode = 0
		case 50:
			mode = 1
		case 0:
			mode = 2
		}
	}
	for _, c := range mw.pending {
		if c.Kind == sim.KindPlayerParameter && c.Player == mw.localSlot && sim.PlayerParameter(c.X) == sim.PlayerParameterAutoHealing {
			mode = int(c.Y)
		}
	}
	return mode
}

func (mw *mapWorld) checkAutoHealing(value int) error {
	players, present := mw.world.SavedGroupPlayers()
	if present {
		count := 0
		for _, p := range players {
			if p.Slot == mw.localSlot {
				count++
			}
		}
		if count != 1 {
			return fmt.Errorf("autohealing requires one exact player identity")
		}
	}
	probe := *mw.world
	if !probe.SetAutoHealing(mw.localSlot, int32(value)) {
		return fmt.Errorf("autohealing could not derive the party's mana floors")
	}
	return nil
}
