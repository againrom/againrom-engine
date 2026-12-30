package game

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

func TestReleaseAdjustedPlacementKeepsItsHealth(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	for _, tc := range []struct {
		n       int
		class   string
		choices []int
	}{
		{100, "fighter", []int{0, 0, 0}}, {100, "mage", []int{0, 1, 3}},
		{40, "fighter", []int{0, 0, 0}}, {70, "fighter", []int{0, 0, 0}}, {140, "fighter", []int{0, 0, 0}},
	} {
		t.Run(fmt.Sprintf("%d/%s", tc.n, tc.class), func(t *testing.T) {
			dir := t.TempDir()
			start := func(ids ...string) *FrontEnd {
				t.Helper()
				f := guestFront(t, dir, ids...)
				prepareAcceptedCampaignMission(t, f, tc.n, tc.choices...)
				if slices.Contains(ids, "earlier") {
					link, ok := tableMissions(f.Table).CampaignMission(10)
					if !ok {
						t.Fatal("missing earlier mission")
					}
					p, err := f.guestMember(mod.GuestMember{Character: "npc24"}, link.Number, f.Carried)
					if err != nil {
						t.Fatal(err)
					}
					p = mapload.MaterializePartyCarry(p, f.Table)
					setWaitingHealth(t, &p, f.Table, false)
					f.Town.guest = (&guestMission{}).withWaiting(link, p, p)
				}
				app := f.App("companion placement")
				t.Cleanup(app.StopAudio)
				if err := app.OpenMission(f.MissionOpenerWith(tc.n, f.NextParty())); err != nil {
					t.Fatal(err)
				}
				if slices.Contains(ids, "earlier") {
					records := f.live.mission.state.Start.ConstructionTable.Waiting
					p, ok := (campaignHeroes{waiting: records}).lookup(companionKey(24))
					if _, hp, _ := mapload.PartyDisplayWithTable(p, f.Table); !ok || hp != 6 {
						t.Fatalf("npc24 waits with %d health, present %t", hp, ok)
					}
				}
				return f
			}
			plain := start()
			ms := plain.live.mission.state
			var ids []sim.EntityID
			var rows []string
			for i, unit := range ms.Map.Units {
				npc, ok := mapload.RegistryNPC(unit, ms.Start.ConstructionTable)
				if !ok || tc.n == 100 && npc != 24 {
					continue
				}
				ids = append(ids, sim.EntityID(i))
				gifts := ""
				if tc.n == 100 {
					gifts = `, wear = ["Adamantium Plate Cuirass", "Adamantium Long Sword"], pack = ["Adamantium Long Sword"]`
				}
				row := fmt.Sprintf(`{ character = %q, mind = "+1"%s }`, mod.InstallCharacterKey(int32(npc)), gifts)
				if !slices.Contains(rows, row) {
					rows = append(rows, row)
				}
			}
			if len(ids) == 0 {
				t.Fatal("no companion placement")
			}
			writeNamedEditorMod(t, dir, "rescue", campaignFlowRow(tc.n, "adjust = ["+strings.Join(rows, ", ")+"]"))
			check := func(f *FrontEnd, reference *FrontEnd, adjusted bool) {
				t.Helper()
				for _, id := range ids {
					want, found := plain.live.world.Entity(id)
					got, ok := f.live.world.Entity(id)
					base, _ := reference.live.world.Entity(id)
					mind := base.Mind
					if adjusted {
						mind++
					}
					if !found || !ok || got.MapUnitID != want.MapUnitID || got.HP != want.HP || got.Mind != mind {
						t.Fatalf("entity %d: got unit %d HP %d mind %d, want unit %d HP %d mind %d", id, got.MapUnitID, got.HP, got.Mind, want.MapUnitID, want.HP, mind)
					}
					if tc.n != 100 {
						continue
					}
					if got.HP != 0 || got.MaxHP != base.MaxHP || got.MaxHP <= 0 || got.Decay != sim.DecayFallen || got.Dwell != want.Dwell ||
						got.X != want.X || got.Y != want.Y || got.Owner != want.Owner || got.Group != want.Group {
						t.Fatalf("npc24: %d/%d decay %v at (%d,%d) owner %d group %d, want 0/%d at (%d,%d) owner %d group %d",
							got.HP, got.MaxHP, got.Decay, got.X, got.Y, got.Owner, got.Group, base.MaxHP, want.X, want.Y, want.Owner, want.Group)
					}
					if !adjusted {
						continue
					}
					worn, _ := f.live.world.Equipped(id)
					pack, _ := f.live.world.Carried(id)
					sword, _ := mapload.ItemByWord("Adamantium Long Sword", f.Table)
					plate, _ := mapload.ItemByWord("Adamantium Plate Cuirass", f.Table)
					packedSword, _ := mapload.CheatItem("Adamantium Long Sword", f.Table)
					if sword.Empty() || plate.Empty() || packedSword.Empty() ||
						!slices.Contains(worn[:], sword.Code) || !slices.Contains(worn[:], plate.Code) ||
						!slices.Contains(pack, packedSword.Code) {
						t.Fatalf("npc24: worn %v pack %v, want worn sword %d plate %d, packed sword %d", worn, pack, sword.Code, plate.Code, packedSword.Code)
					}
				}
			}
			f := start("rescue")
			check(f, plain, true)
			if tc.n != 100 {
				return
			}
			cold := func(f, reference *FrontEnd, adjusted bool, mods ...string) {
				t.Helper()
				g := loadedFront(t, func() *FrontEnd { return guestFront(t, dir, mods...) }, guestMissionSave(t, f), false)
				check(g, reference, adjusted)
			}
			cold(f, plain, true, "rescue")
			writeNamedEditorMod(t, dir, "earlier", campaignFlowRow(10, `party = "npc24"`))
			waiting := start("earlier")
			check(waiting, waiting, false)
			cold(waiting, waiting, false, "earlier")
			changed := start("earlier", "rescue")
			check(changed, waiting, true)
			cold(changed, waiting, true, "earlier", "rescue")
		})
	}
}
