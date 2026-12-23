package game

import (
	"image"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/town"
)

// A mod's exits join the departure of the second game: a mission after a win
// opens first where no town stands, a linked one opens over a town, a won one
// never again, and the places the catalogue does not hold survive a rebuilt
// list and make the save SAVX. A partial map text leaves the other cards.
func TestSecondCampaignTakesTheExitsOfMods(t *testing.T) {
	f, _, screen := secondCampaignFixture(t, true)
	f.Table = readUnder(base.GameROM2, &mapload.Table{})
	win := func(n int, m mod.MissionData, links map[int]int) (*secondCampaign, int) {
		f.Table.Mods.Missions, f.Campaign = m, resolved(Campaign{Auto: links}, nil)
		c := secondCampaignAt(n, f.missionBefore(n))
		f.Town.second = c
		w := secondGameScriptWorld(t, nil, nil)
		w.SetROM2ScenarioState(c.bank)
		s := &winState{}
		if refused := bankComplete(f, winInput{n: n, w: w}, s); refused != "" {
			t.Fatal(refused)
		}
		next, _ := bankPlace(f, winInput{n: n}, s)
		return c, next
	}
	after := func(number, n int) mod.MissionData {
		return mod.MissionData{Missions: []mod.Mission{{Kind: mod.MissionGuest, Number: number, After: n, MainParty: true, Title: "Fires", Brief: "Light them."}}}
	}
	if c, next := win(10, after(15, 10), nil); next != 15 || !slices.Equal(c.available, []partyPlace{{1, 15}, {1, 20}}) {
		t.Fatalf("after mission 10 the game opens %d of %v, want 15 before 20", next, c.available)
	}
	// The place of an added mission is its row's, not its number's.
	if c, next := win(15, after(15, 50), nil); next != 0 || !slices.Equal(c.available, []partyPlace{{2, 2}, {1, 60}, {2, 3}}) {
		t.Fatalf("after mission 15, played after 50, the game opens %d of %v, want the map", next, c.available)
	}
	c, next := win(20, after(25, 20), nil)
	if next != 0 || !slices.Equal(c.available, []partyPlace{{1, 25}, {2, 2}}) {
		t.Fatalf("after mission 20 the game opens %d of %v, want the map", next, c.available)
	}
	if !captureSecondCampaign(c).offCatalog() || captureSecondCampaign(secondCampaignAt(20, 20)).offCatalog() {
		t.Fatal("only the mod's place exceeds SAV")
	}
	c.bank[775] = 1
	if c.restoreAvailable(); !c.has(secondMission(25)) || !c.has(secondMission(31)) {
		t.Fatalf("the rebuilt list %v lost a place", c.available)
	}
	// A changed mod that dropped the mission takes its place away on LOAD.
	if kept := f.Town.second.pruneUndeclaredPlaces(after(25, 20)); len(kept) != 0 || !c.has(secondMission(25)) {
		t.Fatalf("the LOAD dropped %v, which the mod still declares", kept)
	}
	if gone := f.Town.second.pruneUndeclaredPlaces(mod.MissionData{}); !slices.Equal(gone, []int{25}) || captureSecondCampaign(c).offCatalog() {
		t.Fatalf("the LOAD dropped %v of %v, want 25", gone, c.available)
	}
	if _, next = win(20, mod.MissionData{}, map[int]int{20: 25}); next != 25 {
		t.Fatalf("the link of mission 20 opens %d, want 25 over the town", next)
	}
	if c, next = win(10, mod.MissionData{}, nil); next != 20 || len(c.available) != 1 {
		t.Fatalf("without a mod mission 10 opens %d of %v", next, c.available)
	}

	// The fixture's art gives every number a point; the shipped catalogue
	// holds no mission 25.
	shipped := *screen.mapArt()
	shipped.desc = worldMapDescriptions["rom2"]
	a := &shipped
	f.Table.Mods.Missions = after(25, 20)
	b := worldMapEntryBuilder{assets: a, in: &f.InstallResources}
	before, _ := a.desc.point(placeMission, 20)
	entry := worldMapEntry{place: secondMission(25), point: "catalog"}
	if m := b.record(entry); !m.Enabled || m.Anchor != before.Add(worldMapFallbackOffset) {
		t.Fatalf("mission 25 without a point stands at %v (%q), want beside mission 20 at %v", m.Anchor, m.Problem, before)
	}
	f.Table.Mods.Missions.Missions[0].MapPoint = &town.MapPoint{Point: []int{100, 120}, Rect: []int{90, 110, 20, 20}}
	if m := b.record(entry); !m.Enabled || m.Anchor != image.Pt(100, 120) {
		t.Fatalf("mission 25 stands at %v, want its own point", m.Anchor)
	}
	if name, text := a.worldMapRecordText(&f.InstallResources, "1", 25); name != "Fires" || text != "Light them." {
		t.Fatalf("the card of mission 25 says %q, %q", name, text)
	}

	desc := a.desc
	bank := Campaign{BankMissions: bankMissions(campaignOf(base.GameROM2))}
	for want, m := range map[string]mod.Mission{
		"":                      {Number: 127},
		"above 127":             {Number: 128},
		"the main party plays":  {Number: 25, Guest: 22},
		"leave the keys out":    {Kind: mod.MissionCampaign, Number: 33, Guest: 22},
		"no such object or rec": {Number: 25, MapPoint: &town.MapPoint{Record: true}},
	} {
		if err := checkBankMission(bank, desc, m); (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Fatalf("mission %+v: %v, want %q", m, err, want)
		}
	}

	install := "#title30\r\nOld\r\n#briefing30\r\nText\r\n#title31\r\nOther\r\n"
	want := "#title30\r\nNew\r\n#briefing30\r\nText\r\n#title31\r\nOther\r\n#title25\r\nFires\r\n"
	if got, err := withTextSections(install, "#title30\nNew\n#title25\nFires"); err != nil || got != want {
		t.Fatalf("the merged map text is %q (%v), want %q", got, err, want)
	}
	if _, err := withTextSections(install, "#title3\nHidden\n"); err == nil || !strings.Contains(err.Error(), "#title3") {
		t.Fatalf("a section the lookup cannot find: %v, want a refusal that names it", err)
	}
}
