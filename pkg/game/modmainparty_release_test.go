package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// mainPartyRow plays the reniesta mod's mission 25 after mission 20's win with
// the main party.
const mainPartyRow = "[[mission]]\nkey = \"prologue\"\nnumber = 25\nmap = \"maps/{lang}/m10.alm\"\n" +
	"title = \"prologue.title\"\nbriefing = \"prologue.briefing\"\nafter = 20\nparty = \"main\"\n"

// mainPartyKill has the live hero kill the nearest living enemy through the
// ordinary attack order, healed each tick, and returns his experience then.
func mainPartyKill(t *testing.T, f *FrontEnd) [6]int32 {
	t.Helper()
	live, w := f.live, f.live.world
	hero := live.mission.ids[0]
	h, _ := live.entity(hero)
	before := h.SkillXP
	victim, best := sim.EntityID(0), int64(-1)
	relations := w.Relations()
	for _, e := range w.Entities() {
		if !e.Alive() || e.HP <= 0 || !relations.Hostile(sim.SelfSlot, e.Owner) {
			continue
		}
		if d := int64(e.X-h.X)*int64(e.X-h.X) + int64(e.Y-h.Y)*int64(e.Y-h.Y); best < 0 || d < best {
			victim, best = e.ID, d
		}
	}
	if best < 0 {
		t.Fatal("the mission has no enemy to fight")
	}
	v, _ := live.entity(victim)
	if err := w.HeadlessPlace(hero, v.X-1, v.Y); err != nil {
		t.Fatal(err)
	}
	for i := 0; ; i++ {
		if i == 30000 {
			t.Fatalf("the hero did not kill entity %d", victim)
		}
		if i%300 == 0 {
			live.pending = append(live.pending, sim.Attack(hero, victim))
		}
		if h, _ := live.entity(hero); h.HP < h.MaxHP {
			_ = w.HeadlessHeal(hero)
		}
		live.tick()
		if e, ok := live.entity(victim); !ok || e.HP < 0 {
			break
		}
	}
	h, _ = live.entity(hero)
	if h.SkillXP == before {
		t.Fatalf("the hero gained no experience: %v", h.SkillXP)
	}
	return h.SkillXP
}

// TestReleaseModMissionMainPartyAfterAWinCarriesItsState proves, on the
// lawful install, the main-party landing of a mission played after a win:
// mission 20's win opens the mod's mission 25 with the party and purse
// mission 20 left; the hero's experience from a kill there comes home to the
// town of chapter 30, which grants companion 22 as without the mod. A SAVE
// and cold LOAD inside mission 25, and a town SAVE and LOAD after it, keep
// that experience.
func TestReleaseModMissionMainPartyAfterAWinCarriesItsState(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	dir := guestMods(t, guestModID)
	if err := os.WriteFile(filepath.Join(dir, guestModID, "data", "missions.toml"), []byte(mainPartyRow), 0o644); err != nil {
		t.Fatal(err)
	}
	plain := guestFront(t, dir)
	if _, next := guestRoute(t, plain, []int{0, 0, 0}); next != 0 || plain.Town.Chapter() != 30 {
		t.Fatalf("unmodded win of mission 20 answered %d in chapter %d", next, plain.Town.Chapter())
	}
	granted, ok := guestMember(plain)
	if !ok {
		t.Fatalf("the unmodded town granted %v", modJoinRoster(plain))
	}

	f := guestFront(t, dir, guestModID)
	app, next := guestRoute(t, f, []int{0, 0, 0})
	if next != guestMissionNo || f.Town.guest == nil || !f.Town.guest.mission.MainParty || f.Town.guest.stash != nil {
		t.Fatalf("mission 20's win answered %d (guest %v)", next, f.Town.guest != nil)
	}
	waiting, gold := partyIDs(f.Carried), f.Town.Gold()
	hero := mapload.StartingHero(f.Carried).ID
	if err := app.OpenMission(f.MissionOpener(guestMissionNo)); err != nil {
		t.Fatalf("open mission 25: %v", err)
	}
	if got := partyIDs(f.LiveParty()); !slices.Equal(got, waiting) || f.live.mission.state.Address != "scenario/25.alm" {
		t.Fatalf("mission 25 opened %q with %v, the party is %v", f.live.mission.state.Address, got, waiting)
	}
	if got := f.live.world.Purse(sim.SelfSlot); got != uint32(gold) {
		t.Fatalf("mission 25's purse is %d, the town holds %d", got, gold)
	}
	gained := mainPartyKill(t, f)
	purse := int(f.live.world.Purse(sim.SelfSlot))
	saved := guestMissionSave(t, f)
	if dest, line := guestWin(t, f); dest != ui.NoticeToTown {
		t.Fatalf("mission 25's win led to %v: %q", dest, line)
	}

	h := guestFront(t, dir, guestModID)
	open, town, err := h.RestoreOriginal(saved)
	if err != nil || town {
		t.Fatalf("cold LOAD of mission 25: town %v %v", town, err)
	}
	if err := h.App("main party load").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	if !h.Town.guest.mission.MainParty || !h.Town.guest.playing(guestMissionNo) {
		t.Fatal("the cold LOAD lost the main party's link")
	}
	if _, _, err := h.LiveCompleteCampaign(); err != nil {
		t.Fatal(err)
	}

	for name, x := range map[string]*FrontEnd{"played": f, "loaded": h} {
		member := mainPartyMember(t, x, hero)
		switch {
		case x.Town.guest != nil || !x.Town.Open() || x.Town.Chapter() != 30:
			t.Fatalf("%s: town open %t chapter %d guest %v", name, x.Town.Open(), x.Town.Chapter(), x.Town.guest != nil)
		case member.Carry == nil || member.Carry.SkillXP != gained:
			t.Fatalf("%s: the hero came home with %v, he ended mission 25 with %v", name, member.Carry, gained)
		case x.Town.Gold() != purse:
			t.Fatalf("%s: town gold %d, mission 25 ended with %d", name, x.Town.Gold(), purse)
		}
		if joined, ok := guestMember(x); !ok || joined.Name != granted.Name {
			t.Fatalf("%s: the town of chapter 30 granted %v, without the mod %q", name, modJoinRoster(x), granted.Name)
		}
	}
	cold := guestFront(t, dir, guestModID)
	if _, town, err := cold.RestoreOriginal(currentTownSave(t, f)); err != nil || !town {
		t.Fatalf("town LOAD after mission 25: %t %v", town, err)
	}
	if member := mainPartyMember(t, cold, hero); member.Carry == nil || member.Carry.SkillXP != gained {
		t.Fatal("the town LOAD lost the hero's experience from mission 25")
	}
}
