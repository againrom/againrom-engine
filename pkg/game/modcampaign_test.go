package game

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/town"
	"againrom/pkg/vfs"
)

// campaignFrameMod is the fixture mod under testdata: its manifest and the
// third mission's title page. The three registries and maps are synthetic
// bytes this test writes beside them.
const campaignFrameMod = "testdata/campaign-frame"

func campaignFrameMapObject(n int, x, y int32) synth.RegNode {
	return synth.RegNode{Name: fmt.Sprintf("MapObject%d", n), Kind: kindDir, Children: []synth.RegNode{
		{Name: "MapPoint", Kind: kindIntArray, Ints: []int32{x, y}},
		{Name: "MapRect", Kind: kindIntArray, Ints: []int32{x - 1, y - 1, 3, 3}},
	}}
}

func campaignFrameRegistry(objects []synth.RegNode, missions map[int]int) []byte {
	general := synth.RegNode{Name: "General", Kind: kindDir, Children: []synth.RegNode{
		{Name: "ObjectCount", Kind: kindInt, Int: int32(len(objects))},
	}}
	children := append([]synth.RegNode{general}, objects...)
	var rows []synth.RegNode
	for _, n := range []int{10, 20, 30} {
		if object := missions[n]; object > 0 {
			rows = append(rows, synth.RegNode{Name: fmt.Sprintf("Mission%d", n), Kind: kindInt, Int: int32(object)})
		}
	}
	return synth.Reg(kindRoot, append(children, synth.RegNode{Name: "MissionObjects", Kind: kindDir, Children: rows}))
}

// campaignFrameModDir writes the fixture mod with its synthetic registries,
// maps and title page, and returns the folder and the mission-30 map bytes.
func campaignFrameModDir(t *testing.T) (string, []byte) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "campaign-frame")
	write := func(rel string, data []byte) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{"mod.toml", "maps/30.text/title.txt"} {
		data, err := os.ReadFile(filepath.Join(campaignFrameMod, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		write(rel, data)
	}
	scenario := synth.Reg(kindRoot, []synth.RegNode{
		{Name: "Mission10", Kind: kindDir, Children: []synth.RegNode{{Name: "AutoGetMission", Kind: kindInt, Int: 20}}},
		{Name: "Mission20", Kind: kindDir, Children: []synth.RegNode{{Name: "AutoGetMission", Kind: kindInt, Int: 30}}},
		{Name: "Mission30", Kind: kindDir, Children: []synth.RegNode{{Name: "LastMission", Kind: kindInt, Int: 1}}},
	})
	write("files/common/scenario/scenario.reg", scenario)
	write("files/common/scenario/globalmap.reg", campaignFrameRegistry([]synth.RegNode{
		campaignFrameMapObject(1, 2, 3), campaignFrameMapObject(2, 32, 23), campaignFrameMapObject(3, 2, 13),
	}, map[int]int{10: 2, 20: 3, 30: 2}))
	write("files/common/scenario/npc.reg", synth.NPCReg(map[int32]int32{22: 26}))
	var map30 []byte
	for _, n := range []int{10, 20, 30} {
		data := synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: fmt.Sprintf("frame %d", n)})
		if n == 30 {
			map30 = data
		}
		write(fmt.Sprintf("maps/%d.alm", n), data)
	}
	return dir, map30
}

// campaignFrameInstallFS is an install's scenario archive: its own two-mission
// campaign, world map and NPC registries, and missions 10 and 20.
func campaignFrameInstallFS(t *testing.T) *vfs.FS {
	t.Helper()
	scenario := synth.Reg(kindRoot, []synth.RegNode{
		{Name: "Mission10", Kind: kindDir, Children: []synth.RegNode{{Name: "AutoGetMission", Kind: kindInt, Int: 20}}},
		{Name: "Mission20", Kind: kindDir},
	})
	global := campaignFrameRegistry([]synth.RegNode{
		campaignFrameMapObject(1, 2, 3), campaignFrameMapObject(2, 32, 23),
	}, map[int]int{10: 2, 20: 2})
	archive := synth.Archive([]synth.File{
		{Path: "scenario.reg", Data: scenario},
		{Path: "globalmap.reg", Data: global},
		{Path: "npc.reg", Data: synth.NPCReg(map[int32]int32{1: 26})},
		{Path: "10.alm", Data: synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: "install 10"})},
		{Path: "20.alm", Data: synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: "install 20"})},
	})
	path := filepath.Join(t.TempDir(), ScenarioArchive)
	if err := os.WriteFile(path, archive, 0o600); err != nil {
		t.Fatal(err)
	}
	fsys, err := vfs.Open([]string{path}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return fsys
}

// The fixture mod's registries replace the install's through the existing
// overlay and loaders: the campaign is 10, 20, 30 with its ending at 30, the
// world map places mission 30 and the NPC table holds record 22. Its map and
// page reach the overlay, a new game starts at mission 10, and the win of 30
// reports the ending.
func TestAModCampaignReadsThroughTheOverlayAndEndsAtItsLastMission(t *testing.T) {
	dir, map30 := campaignFrameModDir(t)
	res, err := modrt.Load([]mod.Entry{mod.Load(dir)}, "rom1-en", nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	f := &FrontEnd{InstallResources: InstallResources{
		Archives: &Archives{Containers: campaignFrameInstallFS(t)},
		Table:    &mapload.Table{},
	}}
	layer := f.modFileLayer(res.Files.Order, nil)
	if err := layer.serveInstallFiles(f.Archives, res.Files.Files); err != nil {
		t.Fatal(err)
	}
	npc, err := LoadNPCCatalog(f.Archives.Containers)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := npc.Entry(22); !ok {
		t.Fatal("the mod's npc.reg was not loaded")
	}
	c, err := LoadCampaign(f.Archives.Containers)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.Main, []int{10, 20, 30}) || !c.Last[30] || c.Last[20] {
		t.Fatalf("the mod's campaign is %v with ending %v", c.Main, c.Last)
	}
	if c.MapObjects[30] != 1 {
		t.Fatalf("the mod's world map places mission 30 at object %d, want 1", c.MapObjects[30])
	}
	if err := checkModCampaignFrame(f.Archives, c); err != nil {
		t.Fatalf("the mod's own campaign is refused: %v", err)
	}
	projection := sav.CampaignProjection{
		Main:              sav.CampaignRecord{Mission: 30, MapObject: uint32(c.MapObjects[30])},
		MercenaryWorking:  make([]uint16, 15),
		MercenaryPristine: make([]uint16, 15),
		MercenaryHired:    make([]bool, 15),
		SelectedMission:   30,
		AutoGetMission:    autoGetMissionValue(c, 30),
		LastMission:       lastMissionValue(c, 30),
	}
	progress, err := campaignProgressFromSAV(c, projection)
	if err != nil {
		t.Fatalf("the mod's campaign position does not load: %v", err)
	}
	if back := progress.projection(); back.Main.Mission != 30 || back.SelectedMission != 30 || back.LastMission != 1 {
		t.Fatalf("the campaign position writes main %d, selected %d, ending %d",
			back.Main.Mission, back.SelectedMission, back.LastMission)
	}
	book := &townBook{catalog: &town.Catalog{Towns: []town.Entry{
		{ID: 1, Offers: townOffersChapterKeys}, {ID: 2, Offers: townOffersChapterKeys},
	}}}
	towns := mod.TownData{Records: []mod.TownRecord{{Source: mod.Source{Mod: "campaign-frame", File: mod.TownsFile, Line: 3}, Entry: town.Entry{ID: 2}}}}
	if err := checkModCampaignTowns(f.Archives, towns, book); err == nil || !strings.Contains(err.Error(), "town 2 is a second town") {
		t.Fatalf("a second town is %v", err)
	}
	f.Campaign = resolved(c, nil)
	f.Town = NewTown(c)
	if _, err := f.setModMissions(res.Data.Missions, nil); err != nil {
		t.Fatal(err)
	}
	c = f.Campaign.Value()
	if got, err := f.Archives.Containers.ReadFile("scenario/30.alm"); err != nil || !slices.Equal(got, map30) {
		t.Fatalf("the mod's map 30 is not served at scenario/30.alm: %v", err)
	}
	if page, err := f.Archives.Containers.ReadFile("main/text/battle/m30/title.txt"); err != nil || string(page) != "The third mission\r\n" {
		t.Fatalf("the mod's page is %q, %v", page, err)
	}
	if n := f.NewGameMission(); n != 10 {
		t.Fatalf("a new game starts at mission %d, want 10", n)
	}
	if !c.TerminalMission(30, 0) || c.TerminalMission(20, 0) {
		t.Fatal("the campaign does not end at mission 30")
	}
	f.Town.Won(30)
	if !f.completedCampaign() {
		t.Fatal("the win of mission 30 did not complete the campaign")
	}
	if route := f.CampaignSession.routeAfterWin(c, 30, 0, false); route != winEnding {
		t.Fatalf("the win of mission 30 goes by %d, want the ending", route)
	}
}

// campaignSideRegistry is campaignFrameRegistry with side numbers.
func campaignSideRegistry(objects []synth.RegNode, missions map[int]int) []byte {
	general := synth.RegNode{Name: "General", Kind: kindDir, Children: []synth.RegNode{
		{Name: "ObjectCount", Kind: kindInt, Int: int32(len(objects))},
	}}
	children := append([]synth.RegNode{general}, objects...)
	var rows []synth.RegNode
	for _, n := range slices.Sorted(maps.Keys(missions)) {
		rows = append(rows, synth.RegNode{Name: fmt.Sprintf("Mission%d", n), Kind: kindInt, Int: int32(missions[n])})
	}
	return synth.Reg(kindRoot, append(children, synth.RegNode{Name: "MissionObjects", Kind: kindDir, Children: rows}))
}

// campaignSideFrame loads a mod of missions 10, 20, 30 and one side mission
// listed in mission 10's tavern; the first town is at 30.
func campaignSideFrame(t *testing.T, side int) (*FrontEnd, Campaign) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "campaign-side")
	write := func(rel string, data []byte) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("mod.toml", []byte("id = \"campaign-side\"\ntitle = \"Campaign Side\"\nversion = \"1.0\"\n"))
	scenario := synth.Reg(kindRoot, []synth.RegNode{
		{Name: "Mission10", Kind: kindDir, Children: []synth.RegNode{
			{Name: "AutoGetMission", Kind: kindInt, Int: 20},
			{Name: "InnNPC", Kind: kindIntArray, Ints: []int32{41}},
			{Name: "InnMission", Kind: kindIntArray, Ints: []int32{int32(side)}},
		}},
		{Name: fmt.Sprintf("Mission%d", side), Kind: kindDir, Children: []synth.RegNode{
			{Name: "Payment", Kind: kindInt, Int: 700},
		}},
		{Name: "Mission20", Kind: kindDir, Children: []synth.RegNode{
			{Name: "InnNPC", Kind: kindIntArray, Ints: []int32{42}},
			{Name: "InnMission", Kind: kindIntArray, Ints: []int32{30}},
		}},
		{Name: "Mission30", Kind: kindDir, Children: []synth.RegNode{
			{Name: "LastMission", Kind: kindInt, Int: 1},
		}},
	})
	write("files/common/scenario/scenario.reg", scenario)
	write("files/common/scenario/globalmap.reg", campaignSideRegistry(
		[]synth.RegNode{campaignFrameMapObject(1, 2, 3)}, map[int]int{side: 1, 10: 1, 20: 1, 30: 1}))
	write("files/common/scenario/npc.reg", synth.NPCReg(map[int32]int32{22: 26}))
	for _, n := range []int{side, 10, 20, 30} {
		write(fmt.Sprintf("maps/%d.alm", n), synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: fmt.Sprintf("side frame %d", n)}))
	}
	res, err := modrt.Load([]mod.Entry{mod.Load(dir)}, "rom1-en", nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	f := &FrontEnd{InstallResources: InstallResources{
		Archives: &Archives{Containers: campaignFrameInstallFS(t)},
		Table:    &mapload.Table{},
	}}
	layer := f.modFileLayer(res.Files.Order, nil)
	if err := layer.serveInstallFiles(f.Archives, res.Files.Files); err != nil {
		t.Fatal(err)
	}
	c, err := LoadCampaign(f.Archives.Containers)
	if err != nil {
		t.Fatal(err)
	}
	return f, c
}

// A mod's side mission 5 loads, leaves the town at mission 30, and is offered
// in the first town reached; side mission 15 is still refused.
func TestAModCampaignSideMissionBelowTenLoadsAndIsOfferedInTheFirstTown(t *testing.T) {
	f, c := campaignSideFrame(t, 5)
	if want := []int{5}; !slices.Equal(c.Side, want) || !slices.Equal(c.Main, []int{10, 20, 30}) || !slices.Contains(c.Offered, 5) {
		t.Fatalf("the mod's campaign is main %v side %v offered %v", c.Main, c.Side, c.Offered)
	}
	if err := checkModCampaignFrame(f.Archives, c); err != nil {
		t.Fatalf("the mod's side mission 5 is refused: %v", err)
	}
	if begins, ok := c.TownBegins(); !ok || begins != 30 {
		t.Fatalf("the town begins at %d, %v; want 30", begins, ok)
	}
	if got := WithDefaultTransitionRewards(c).TransitionRewards[20]; got != firstTownTransitionReward {
		t.Fatalf("the transition reward of mission 20 is %d, want %d", got, firstTownTransitionReward)
	}
	progress, err := campaignProgressFromSAV(c, campaignProjectionAt(c, 10))
	if err != nil {
		t.Fatal(err)
	}
	if newTownFromCampaignProgress(c, progress).Open() {
		t.Fatal("a save inside mission 10 loads with the town open")
	}
	f.Campaign = resolved(c, nil)
	f.Town = NewTown(c)
	if f.Town.Open() {
		t.Fatal("the town is open before the first win")
	}
	f.FinishMissionWithRoster(10, nil, nil, nil, nil)
	f.FinishMissionWithRoster(20, nil, nil, nil, nil)
	if !f.Town.Open() || f.Town.Chapter() != 30 {
		t.Fatalf("after mission 20 the town is open %v in chapter %d, want chapter 30", f.Town.Open(), f.Town.Chapter())
	}
	offers := f.Town.Offers(TownTavern)
	if got := offerMissions(offers); !slices.Equal(got, []int{5}) {
		t.Fatalf("in the first town the tavern offers missions %v, want [5]", got)
	}
	if m, ok := f.Town.Take(TownTavern, offers[0].Index); !ok || m != 5 {
		t.Fatalf("the tavern gave mission %d, %v; want 5", m, ok)
	}
	if side, ok := f.Town.Won(5); !ok || !side || f.Town.Chapter() != 30 {
		t.Fatalf("the win of mission 5: side %v accepted %v in chapter %d", side, ok, f.Town.Chapter())
	}

	badF, bad := campaignSideFrame(t, 15)
	if err := checkModCampaignFrame(badF.Archives, bad); err == nil || !strings.Contains(err.Error(), "mission 15 is not a multiple of 10") {
		t.Fatalf("a mod's side mission 15 is %v; it was refused before", err)
	}

	d, err := mod.ParseMissions("side", mod.MissionsFile, []byte("[[mission]]\nkind = \"campaign\"\nkey = \"side\"\nnumber = 5\nmap = \"maps/side.alm\"\n"), nil, "en")
	if err != nil {
		t.Fatal(err)
	}
	d.HandedOut = []int{5}
	added, err := (Campaign{Main: []int{10, 20}, Offered: []int{10, 20}}).withModMissions(d)
	if err != nil {
		t.Fatalf("an added campaign mission 5 is refused: %v", err)
	}
	if !slices.Contains(added.Side, 5) {
		t.Fatalf("the added campaign mission 5 is not a side mission: %v", added.Side)
	}
}
