package game

import (
	"slices"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// A campaign row's adjust changes the companion its map places, filled from
// his waiting record as the original fills a companion placement with the
// person its npc record names (HERO-JOIN-120, HERO-JOIN-122): the fresh start
// mints him changed, a LOAD inside the map changes him no further, and the
// handover brings him home with the change.
func TestAdjustChangesThePlacedCompanionOnceAndHeKeepsIt(t *testing.T) {
	d := campaignFlowRows(t, campaignFlowRow(10, "guest = 22\nchapter = 30")+
		campaignFlowRow(20, `adjust = [{ character = "npc22", body = "+7", blade = 33, pack = ["Uncommon Dress"] }]`))
	front := func() *FrontEnd {
		f := campaignFlowFront(t, d)
		address, _ := MissionMap(20)
		f.Archives.Containers.Overlay(address, func() ([]byte, error) { return handingMap(22), nil })
		return f
	}
	f := front()
	openMissionFlow(t, f, 10)
	winMissionFlow(t, f, 20)
	before, ok := f.Town.guest.waitingRecord(companionKey(22))
	if !ok {
		t.Fatal("companion 22 has no waiting record after mission 10")
	}
	dresses := func(items []sim.ItemInstance) int {
		dress, err := data.ResolveArmor("Uncommon Dress", f.Table.Shapes, f.Table.Materials, f.Table.Armors)
		if err != nil {
			t.Fatal(err)
		}
		return len(slices.DeleteFunc(slices.Clone(items), func(i sim.ItemInstance) bool { return i.Code != uint16(dress.Code) }))
	}
	want := func(p mapload.PartyMember, where string) {
		t.Helper()
		if p.Hero.Body != before.Hero.Body+7 || p.Hero.Skill[data.SkillBlade] != 33 ||
			dresses(mapload.MemberCarriedItems(p, f.Table)) != dresses(mapload.MemberCarriedItems(before, f.Table))+1 {
			t.Fatalf("%s: body %d skill %d, want body %d+7, skill 33 and one more dress in the pack",
				where, p.Hero.Body, p.Hero.Skill[data.SkillBlade], before.Hero.Body)
		}
	}
	openMissionFlow(t, f, 20)
	placed, found := sim.EntityID(0), false
	for id, p := range f.live.mission.state.Start.Roster {
		if p.CompanionNPC == 22 {
			placed, found = id, true
			want(p, "the placement at the fresh start")
		}
	}
	if !found {
		t.Fatal("map 20 placed no companion 22")
	}
	g := front()
	open, town, err := g.RestoreOriginal(guestMissionSave(t, f))
	if err != nil || town {
		t.Fatalf("LOAD inside mission 20: %t %v", town, err)
	}
	if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 32; i++ {
		g.live.tick()
	}
	if e, ok := g.live.world.Entity(placed); !ok || e.Owner != sim.SelfSlot {
		t.Fatal("the map's script did not hand companion 22 to the player")
	}
	winMissionFlow(t, g, 0)
	joined, ok := guestMember(g)
	if !ok {
		t.Fatal("companion 22 did not come home")
	}
	want(joined, "the companion after the win")
}

// A headless start plays the row's adjust as the door: the placed companion's
// statistic, and at the hero's cell the item his zero capacity refuses.
func TestAdjustHeadlessStartPlaysAsTheDoor(t *testing.T) {
	d := campaignFlowRows(t, campaignFlowRow(10,
		`adjust = [{ hero = true, pack = ["Uncommon Dress"] }, { character = "npc22", body = "+7" }]`))
	f := campaignFlowFront(t, d)
	address, _ := MissionMap(10)
	f.Archives.Containers.Overlay(address, func() ([]byte, error) { return handingMap(22), nil })
	load := f.Carried[0].Carry.LiveLoad
	load.Capacity, load.Movement = 0, sim.HumanMovement{}
	party := mapload.CloneParty(f.Carried)
	openMissionFlow(t, f, 10)
	headless, err := StartMission(f.Archives.Containers, 10, f.Table, openDifficulty, party)
	if err != nil {
		t.Fatal(err)
	}
	dress, _ := mapload.CheatItem("Uncommon Dress", f.Table)
	var bodies []int32
	for _, s := range []struct {
		name string
		ms   *Mission
	}{{"the door", f.live.mission.state}, {"the headless start", headless}} {
		at := s.ms.Start.Cells[0]
		sacks := slices.DeleteFunc(s.ms.World.Sacks(), func(k sim.Sack) bool { return k.X != at.X || k.Y != at.Y })
		if len(sacks) != 1 || len(sacks[0].ItemInstances) != 1 || sacks[0].ItemInstances[0].Code != dress.Code {
			t.Fatalf("%s: sacks %+v at the hero's cell %v, want one holding the dress", s.name, sacks, at)
		}
		for _, p := range s.ms.Start.Roster {
			if p.CompanionNPC == 22 {
				bodies = append(bodies, p.Hero.Body)
			}
		}
	}
	if len(bodies) != 2 || bodies[0] != bodies[1] {
		t.Fatalf("companion 22's body: %v from the door and the headless start, want one adjusted value twice", bodies)
	}
}

// A campaign row's adjust changes a waiting record off the map at the win:
// a LOAD inside the mission changes it no further, and the town that grants
// the record joins it changed once. The hero a guest link's stash holds in
// an original save's state takes his statistics, skill and gear at its win.
func TestAdjustChangesAWaitingRecordOffTheMapOnce(t *testing.T) {
	d := campaignFlowRows(t, campaignFlowRow(10, "guest = 22\n"+
		`adjust = [{ hero = true, body = "+4", axe = 20, wear = ["Wood Staff"], pack = ["Uncommon Dress"] }]`)+
		campaignFlowRow(20, `adjust = [{ character = "npc22", spirit = "-3", fire = "+2" }]`))
	f := campaignFlowFront(t, d)
	heroOf := func(f *FrontEnd) mapload.PartyMember { return mapload.StartingHero(mapload.OwnParty(f.Carried)) }
	hero := heroOf(f)
	openMissionFlow(t, f, 10)
	winMissionFlow(t, f, 20)
	back := heroOf(f)
	staff, _ := mapload.CheatItem("Wood Staff", f.Table)
	dress, _ := mapload.CheatItem("Uncommon Dress", f.Table)
	if !mapload.HasSourceActor(back) || back.Hero.Body != hero.Hero.Body+4 || back.Hero.Skill[data.SkillAxe] != 20 ||
		mapload.MemberItemEquipment(back, f.Table)[0].Code != staff.Code ||
		!slices.ContainsFunc(mapload.MemberCarriedItems(back, f.Table), func(i sim.ItemInstance) bool { return i.Code == dress.Code }) {
		t.Fatalf("the hero the stash's save brought back (source state %t): body %d, axe %d, want %d+4, 20, a worn staff and a dress in the pack",
			mapload.HasSourceActor(back), back.Hero.Body, back.Hero.Skill[data.SkillAxe], hero.Hero.Body)
	}
	record, ok := f.Town.guest.waitingRecord(companionKey(22))
	if !ok {
		t.Fatal("companion 22 has no waiting record after mission 10")
	}
	openMissionFlow(t, f, 20)
	if r, _ := f.Town.guest.waitingRecord(companionKey(22)); r.Hero != record.Hero {
		t.Fatal("the fresh start changed the waiting record before the win")
	}
	g := campaignFlowFront(t, d)
	open, town, err := g.RestoreOriginal(guestMissionSave(t, f))
	if err != nil || town {
		t.Fatalf("LOAD inside mission 20: %t %v", town, err)
	}
	if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
		t.Fatal(err)
	}
	winMissionFlow(t, g, 0)
	joined, ok := guestMember(g)
	_, skill := adjustCaps(g.Table)
	if !ok || joined.Hero.Spirit != max(1, record.Hero.Spirit-3) || joined.Hero.Skill[data.SkillBlade] != min(skill, record.Hero.Skill[data.SkillBlade]+2) {
		t.Fatalf("companion 22 joined %t: spirit %d skill %d, want spirit %d-3 and skill %d+2",
			ok, joined.Hero.Spirit, joined.Hero.Skill[data.SkillBlade], record.Hero.Spirit, record.Hero.Skill[data.SkillBlade])
	}
}
