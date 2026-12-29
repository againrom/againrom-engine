package game

import (
	"encoding/binary"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/reg"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// A companion mission won before the town that grants its companion, with
// another mission between, leaves his record waiting through a SAVE and LOAD
// inside that mission; the town then hands over that record, carrying what
// he ended his mission with, not the installed one. The row names no chapter.
func TestCompanionRecordJoinsAtTheLaterTownThatGrantsHim(t *testing.T) {
	d := campaignFlowRows(t, campaignFlowRow(10, "guest = 22"))
	f := campaignFlowFront(t, d)
	openMissionFlow(t, f, 10)
	if len(f.liveParty) != 1 || f.liveParty[0].CompanionNPC != 22 {
		t.Fatalf("mission 10 opened with %s, want companion 22", winRouteParty(f.liveParty))
	}
	if !f.live.world.CheatAddItem(f.live.mission.ids[0], sim.StackItem(sim.PlainItem(uint16(data.QuestDocumentCode)), 1)) {
		t.Fatal("the companion's loot was refused")
	}
	winMissionFlow(t, f, 20)
	openMissionFlow(t, f, 20)
	if _, ok := guestMember(f); ok {
		t.Fatal("the companion joined before the town that grants him")
	}
	g := campaignFlowFront(t, d)
	open, town, err := g.RestoreOriginal(guestMissionSave(t, f))
	if err != nil || town {
		t.Fatalf("LOAD inside mission 20: %t %v", town, err)
	}
	if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
		t.Fatal(err)
	}
	if g.Town.guest == nil || g.Town.guest.member == nil || g.Town.guest.member.CompanionNPC != 22 {
		t.Fatal("the LOAD lost the waiting record")
	}
	winMissionFlow(t, g, 0)
	joined, ok := guestMember(g)
	if !ok || g.Town.Chapter() != 30 {
		t.Fatalf("town %d: the companion did not join", g.Town.Chapter())
	}
	if !slices.ContainsFunc(joined.CarriedItems, func(i sim.ItemInstance) bool { return i.Code == uint16(data.QuestDocumentCode) }) {
		t.Fatal("the town handed over the installed record, not the one the companion ended his mission with")
	}
	if g.Town.guest != nil {
		t.Fatal("the joined record still waits")
	}
}

// A campaign row lands the main party or one companion, and no party array;
// the companion choice list holds every companion the campaign hands to the
// party after mission 10: the traitor mage and the monk its towns grant,
// labelled by role as the speaker list labels them, and Brian, whom the map
// of mission 41 hands over, by his name.
func TestCompanionChoicesHoldTheCampaignsCompanionsByRole(t *testing.T) {
	for _, c := range []struct{ entry, traitor, monk string }{
		{"english", "22: Traitor mage", "23: Monk"},
		{"russian", "22: Маг-предатель", "23: Монах"},
	} {
		t.Run(c.entry, func(t *testing.T) {
			f, e := graphFixtureIn(t, c.entry, nil, []string{"Ford", "Ambush", "Vault"})
			table := companionTable(t)
			npcReg, err := reg.Parse(synth.Reg(0x11, []synth.RegNode{
				{Name: "npc22", Kind: 0x01, Children: []synth.RegNode{{Name: "Flags", Kind: 0x00, Str: "Hero,Mage,!MySex,Start"}, {Name: "DataBinID", Kind: 0x02, Int: 26}}},
				{Name: "npc23", Kind: 0x01, Children: []synth.RegNode{{Name: "Flags", Kind: 0x00, Str: "Hero,Start"}, {Name: "DataBinID", Kind: 0x02, Int: 27}}},
				{Name: "npc31", Kind: 0x01, Children: []synth.RegNode{{Name: "Flags", Kind: 0x00, Str: "Hero,Human"}, {Name: "DataBinID", Kind: 0x02, Int: 28}}},
			}))
			if err != nil {
				t.Fatal(err)
			}
			npcs := data.LoadNPCCatalog(npcReg)
			table.NPC, table.NPCCatalog = npcs.Defs, npcs
			table.NPCNames = make([]string, 31)
			table.NPCNames[30] = "Brian"
			f.x.table = table
			registry := synth.Reg(kindRoot, []synth.RegNode{
				{Name: "Mission10", Kind: kindDir, Children: []synth.RegNode{{Name: "AutoGetMission", Kind: kindInt, Int: 20}}},
				{Name: "Mission20", Kind: kindDir, Children: []synth.RegNode{{Name: "Mercenaries", Kind: kindInt, Int: 1}}},
				{Name: "Mission30", Kind: kindDir, Children: []synth.RegNode{
					{Name: "InnMission", Kind: kindInt, Int: 30}, {Name: "ShopMission", Kind: kindInt, Int: 31},
					{Name: "AddHero", Kind: kindIntArray, Ints: []int32{22}}}},
				{Name: "Mission31", Kind: kindDir, Children: []synth.RegNode{{Name: "Payment", Kind: kindInt, Int: 700}}},
				{Name: "Mission40", Kind: kindDir, Children: []synth.RegNode{
					{Name: "InnMission", Kind: kindIntArray, Ints: []int32{0, 40, 41}},
					{Name: "AddHero", Kind: kindIntArray, Ints: []int32{23}}}},
				{Name: "Mission41", Kind: kindDir, Children: []synth.RegNode{{Name: "Payment", Kind: kindInt, Int: 900}}},
			})
			f.x.archives.Containers.Overlay(ScenarioRegistry, func() ([]byte, error) { return registry, nil })
			address, _ := MissionMap(41)
			f.x.archives.Containers.Overlay(address, func() ([]byte, error) { return handingMap(31), nil })
			dir := writeEditorMod(t, t.TempDir(), graphEditableRows)
			writeFileAll(t, filepath.Join(dir, "maps", "first.alm"), synth.ALM(synth.ALMOptions{Width: 24, Height: 24}))
			if err := f.x.SetMod(dir); err != nil {
				t.Fatal(err)
			}
			if err := e.Open(filepath.Join(dir, "maps", "first.alm")); err != nil {
				t.Fatal(err)
			}
			s := e.Document().Edits.(*mapInspectionEdits)
			var landings []int64
			for _, field := range s.WorkspaceFields("package") {
				if field.Key == "landing" {
					for _, choice := range field.Choices {
						landings = append(landings, choice.Value)
					}
				}
			}
			if !slices.Equal(landings, []int64{2, 0}) {
				t.Fatalf("landing choices %v, want the main party (2) and one companion (0)", landings)
			}
			if _, err := s.SetWorkspaceField("package", "landing", "1"); err == nil {
				t.Fatal("the editor made a party array")
			}
			if _, err := s.SetWorkspaceField("package", "landing", "0"); err != nil {
				t.Fatal(err)
			}
			labels := map[int64]string{}
			for _, field := range s.WorkspaceFields("package") {
				if field.Key == "guest" {
					for _, choice := range field.Choices {
						labels[choice.Value] = choice.Label
					}
				}
			}
			if labels[22] != plainText(c.traitor) || labels[23] != plainText(c.monk) || !strings.Contains(labels[31], "Brian") {
				t.Fatalf("companion choices %v, want %q, %q and Brian", labels, c.traitor, c.monk)
			}
		})
	}
}

// writtenParty gives the selected row the party array a mod file written
// before the landing became the main party or one companion holds: the
// row's guest, else companion 22, as its one member.
func writtenParty(t *testing.T, s *mapInspectionEdits) {
	t.Helper()
	if _, err := s.changeWorkspace(func(w *editorWorkspaceState) error {
		p := &w.Package
		n := p.Guest
		if n == 0 {
			n = 22
		}
		p.Party = []mod.GuestMember{{Character: mod.InstallCharacterKey(int32(n))}}
		p.Guest, p.Chapter, p.MainParty = 0, 0, false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// handingMap is a map whose script hands its one placement, companion npc
// standing under slot 4, to the player at once.
func handingMap(npc uint16) []byte {
	actions := []scriptNode{
		{label: "Drop location", opcode: dropActionOpcode, id: 99, values: []uint32{16, 16}, tags: []uint32{5, 6}},
		{label: "Give", opcode: uint32(sim.ScriptInstantGiveUnit), id: 50, values: []uint32{31, sim.SelfSlot}, tags: []uint32{4, 3}},
	}
	b := scriptPayload(actions, []scriptNode{{label: "One", opcode: 0x10002, id: 1, values: []uint32{1}, tags: []uint32{1}}})
	b = binary.LittleEndian.AppendUint32(b[:len(b)-4], 1)
	give := winTrigger("Give", 50)
	binary.LittleEndian.PutUint32(give[0x80:], 1)
	binary.LittleEndian.PutUint32(give[0x84:], 1)
	b = append(b, give...)
	return synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Type7Payload: b,
		Units: []synth.ALMUnit{{X: 0x0A80, Y: 0x0A80, ClassID: 7, ClassSubID: npc, Flags: 1, UnitID: 31, Owner: 4}}})
}

// A companion mission won before a map that hands its companion to the
// player mints that placement from his waiting record, also across a SAVE
// and LOAD on that map: the handover joins him as he ended his mission, and
// the win ends the record, so the town after it keeps him as he is.
func TestCompanionRecordJoinsOnTheMapThatHandsHimOver(t *testing.T) {
	d := campaignFlowRows(t, campaignFlowRow(10, "guest = 22\nchapter = 30"))
	front := func() *FrontEnd {
		f := campaignFlowFront(t, d)
		address, _ := MissionMap(20)
		f.Archives.Containers.Overlay(address, func() ([]byte, error) { return handingMap(22), nil })
		return f
	}
	f := front()
	openMissionFlow(t, f, 10)
	if !f.live.world.CheatAddItem(f.live.mission.ids[0], sim.StackItem(sim.PlainItem(uint16(data.QuestDocumentCode)), 1)) {
		t.Fatal("the companion's loot was refused")
	}
	winMissionFlow(t, f, 20)
	openMissionFlow(t, f, 20)
	quest := func(items []sim.ItemInstance) bool {
		return slices.ContainsFunc(items, func(i sim.ItemInstance) bool { return i.Code == uint16(data.QuestDocumentCode) })
	}
	placed, found := sim.EntityID(0), false
	for id, p := range f.live.mission.state.Start.Roster {
		if p.CompanionNPC == 22 {
			placed, found = id, true
		}
	}
	if items, _ := f.live.world.CarriedItems(placed); !found || !quest(items) {
		t.Fatalf("map 20 placed companion 22 (entity %d) from the installed record, not from the one he ended mission 10 with", placed)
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
	if !ok || !quest(joined.CarriedItems) {
		t.Fatalf("town %d: companion 22 did not come home as he ended mission 10", g.Town.Chapter())
	}
	if g.Town.guest != nil {
		t.Fatal("the record the map handed over still waits")
	}
}

// A campaign mission a mod lands with the traitor mage, opened from the
// campaign after the win before it, is played for the hero the player chose:
// with a male fighter chosen the companion is Reniesta, the main hero role
// speaks for the chosen kind, speaker 22 is the companion herself and speaker
// 23 is the monk that hero meets (a woman fighter), not the records composed
// for the companion as if she were the main hero.
func TestCompanionMissionKeepsTheChosenMainHero(t *testing.T) {
	d := missionFlowData(t, false)
	d.Missions[1].Guest, d.Missions[1].Chapter = 22, 30
	front := func() *FrontEnd {
		f := missionFlowFront(t, false, d)
		f.NPCFaces = partySpeakerFaces(t)
		return f
	}
	f := front()
	hero, ok := f.townInstall().character(mapload.CharacterSpec{Row: 28}, "Danath", nil)
	if !ok {
		t.Fatal("main hero definition was refused")
	}
	fighter := string(data.FigureDirFor(false, false))
	hero.ID, hero.StartingHero, hero.PlayerCharacter, hero.Mage, hero.FigureDir = "hero", true, true, false, fighter
	f.Carried = []mapload.PartyMember{hero}
	openMissionFlow(t, f, 10)
	winMissionFlow(t, f, 11)
	openMissionFlow(t, f, 11)
	check := func(when string, f *FrontEnd) {
		t.Helper()
		if len(f.liveParty) != 1 || f.liveParty[0].CompanionNPC != 22 {
			t.Fatalf("%s: mission 11 opened with %s, want companion 22", when, winRouteParty(f.liveParty))
		}
		if got := data.FigureDir(f.liveParty[0].FigureDir); got != data.FigureDirFor(true, true) {
			t.Fatalf("%s: companion 22 is drawn as %q, want the woman mage a male fighter meets", when, got)
		}
		if h := f.live.mission.hero; !h.Absent || h.Dir.Mage() || h.Dir.Female() {
			t.Errorf("%s: the mission's main hero is %+v, want the chosen male fighter", when, h)
		}
		for _, c := range []struct {
			speaker int
			want    data.FigureDir
		}{
			{21, data.FigureDirFor(false, false)},
			{22, data.FigureDirFor(true, true)},
			{23, data.FigureDirFor(false, true)},
		} {
			clear(f.live.figurePics)
			f.live.SpeakerFace(c.speaker)
			var got figureID
			for key := range f.live.figurePics {
				got = key.fig
			}
			if got.Dir != c.want {
				t.Errorf("%s: speaker %d is drawn as %q, want %q", when, c.speaker, got.Dir, c.want)
			}
		}
	}
	check("fresh", f)
	saved := guestMissionSave(t, f)
	g := front()
	open, town, err := g.RestoreOriginal(saved)
	if err != nil || town {
		t.Fatalf("LOAD: town %t, err %v", town, err)
	}
	if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
		t.Fatal(err)
	}
	check("after LOAD", g)
}

// A chain whose links land two companions, 22 then 23, loads and saves; both
// records wait side by side after the wins, each carrying what he ended his
// mission with, through a SAVE and LOAD between; the town that grants each
// takes his record and only his.
func TestCompanionChainKeepsOneRecordPerCompanion(t *testing.T) {
	front := func(handover bool) *FrontEnd {
		f := campaignFlowFront(t, mod.MissionData{})
		c := f.Campaign.Value()
		ch := c.Chapters[40]
		ch.AddHero = []int{22, 23}
		c.Chapters[40] = ch
		c30 := c.Chapters[30]
		c30.AddHero = nil
		c.Chapters[30] = c30
		f.Campaign, f.Town = resolved(c, nil), NewTown(c)
		f.Table.Mods.Catalog = mod.InstallCharacters([]int32{22, 23})
		npcReg, err := reg.Parse(synth.Reg(0x11, []synth.RegNode{
			{Name: "npc22", Kind: 0x01, Children: []synth.RegNode{{Name: "Flags", Kind: 0x00, Str: "Hero,Mage,!MySex,Start"}, {Name: "DataBinID", Kind: 0x02, Int: 26}}},
			{Name: "npc23", Kind: 0x01, Children: []synth.RegNode{{Name: "Flags", Kind: 0x00, Str: "Hero,Human"}, {Name: "DataBinID", Kind: 0x02, Int: 27}}},
		}))
		if err != nil {
			t.Fatal(err)
		}
		npcs := data.LoadNPCCatalog(npcReg)
		f.Table.NPC, f.Table.NPCCatalog = npcs.Defs, npcs
		humans := f.Table.Humans.(dbCollection)
		humans[27] = humans[28]
		humans[27].params = slices.Clone(humans[28].params)
		humans[27].params[0x18] = 27
		src := "[[mission]]\nkey = \"naira\"\nnumber = 25\nmap = \"a.alm\"\nafter = 20\nguest = 22\n" +
			"[[mission]]\nkey = \"monk\"\nnumber = 26\nmap = \"b.alm\"\nafter = 25\nguest = 23\n"
		d := campaignFlowRows(t, src)
		if handover {
			d.Missions = d.Missions[:1]
			d.Missions[0].MapBytes = handingMap(23)
		}
		if _, err := f.SetModMissions(d); err != nil {
			t.Fatalf("a chain landing 22 then 23 is refused: %v", err)
		}
		return f
	}
	carry := func(f *FrontEnd) {
		t.Helper()
		if !f.live.world.CheatAddItem(f.live.mission.ids[0], sim.StackItem(sim.PlainItem(uint16(data.QuestDocumentCode)), 1)) {
			t.Fatal("the companion's loot was refused")
		}
	}
	waits := func(f *FrontEnd) []int {
		var out []int
		for h := range f.Town.heroes(nil).walk() {
			out = append(out, h.member().CompanionID())
		}
		slices.Sort(out)
		return out
	}
	f := front(false)
	openMissionFlow(t, f, 20)
	winMissionFlow(t, f, 25)
	openMissionFlow(t, f, 25)
	carry(f)
	winMissionFlow(t, f, 26)
	openMissionFlow(t, f, 26)
	if !slices.Equal(waits(f), []int{22}) {
		t.Fatalf("waiting while link 26 runs: %v, want companion 22", waits(f))
	}
	g := front(false)
	if open, _, err := g.RestoreOriginal(guestMissionSave(t, f)); err != nil {
		t.Fatal(err)
	} else if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(waits(g), []int{22}) {
		t.Fatalf("the LOAD inside link 26 keeps %v, want companion 22", waits(g))
	}
	carry(g)
	winMissionFlow(t, g, 0)
	if g.Town.Chapter() != 30 || !slices.Equal(waits(g), []int{22, 23}) {
		t.Fatalf("town %d: waiting %v, want both records of the chain", g.Town.Chapter(), waits(g))
	}
	snap, label, err := g.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := g.ExportCurrentSave(snap, label)
	if err != nil {
		t.Fatal(err)
	}
	h := front(false)
	if _, town, err := h.RestoreOriginal(raw); err != nil || !town || !slices.Equal(waits(h), []int{22, 23}) {
		t.Fatalf("the town LOAD: town %t, err %v, waiting %v, want both records", town, err, waits(h))
	}
	g = h
	for _, npc := range []int{22, 23} {
		if !g.CampaignSession.joinChapterMember(g.townInstall(), 40, npc) {
			t.Fatalf("the town of chapter 40 did not grant companion %d", npc)
		}
		var joined mapload.PartyMember
		for _, p := range g.Carried {
			if p.CompanionID() == npc {
				joined = p
			}
		}
		if joined.CompanionID() != npc || !slices.ContainsFunc(joined.CarriedItems, func(i sim.ItemInstance) bool { return i.Code == uint16(data.QuestDocumentCode) }) {
			t.Fatalf("companion %d did not join as his record", npc)
		}
		if got := waits(g); len(got) != 1-(npc-22) || slices.Contains(got, npc) {
			t.Fatalf("after companion %d joined, waiting %v", npc, got)
		}
	}

	x := front(true)
	openMissionFlow(t, x, 20)
	winMissionFlow(t, x, 25)
	openMissionFlow(t, x, 25)
	var monk sim.EntityID
	for id, p := range x.live.mission.state.Start.Roster {
		if p.CompanionNPC == 23 {
			monk = id
		}
	}
	for range 32 {
		x.live.tick()
	}
	if e, ok := x.live.world.Entity(monk); !ok || e.Owner != sim.SelfSlot || !x.live.world.CheatAddItem(monk, sim.StackItem(sim.PlainItem(uint16(data.QuestDocumentCode)), 1)) {
		t.Fatal("the script did not give the guests a companion able to carry the loot")
	}
	winMissionFlow(t, x, 0)
	if !slices.Equal(waits(x), []int{22, 23}) || x.Town.guest.member.CompanionID() != 22 {
		t.Fatalf("waiting after the handover: %v, want the guest then the new companion", waits(x))
	}
	if !x.CampaignSession.joinChapterMember(x.townInstall(), 40, 23) {
		t.Fatal("chapter 40 did not grant the new companion")
	}
	joined, ok := (campaignHeroes{party: x.Carried}).lookup(companionKey(23))
	if !ok || !slices.Contains(joined.Carried, uint16(data.QuestDocumentCode)) {
		t.Fatalf("the later grant lost the new companion or his loot: %+v", joined)
	}
}

// Two links landing the same companion keep the later record; each of two
// companions is taken by the map that hands him over and by him only.
func TestCompanionChainReplacesARecordAndAMapTakesOnlyItsCompanion(t *testing.T) {
	var g *guestMission
	link := func(n, npc int) mod.Mission { return mod.Mission{Number: n, Guest: npc} }
	rec := func(npc int, name string) *mapload.PartyMember {
		return &mapload.PartyMember{CompanionNPC: npc, Name: name}
	}
	g = &guestMission{mission: link(26, 22), start: mapload.PartyMember{}}
	g.previous = g.withWaiting(link(25, 22), mapload.PartyMember{}, *rec(22, "early"))
	g.previous = g.withWaiting(link(26, 23), mapload.PartyMember{}, *rec(23, "monk"))
	g.previous = g.withWaiting(link(27, 22), mapload.PartyMember{}, *rec(22, "late"))
	_, w := (campaignHeroes{records: g}).parties()
	if len(w) != 2 || w[0].CompanionID() != 22 || w[0].Name != "late" || w[1].CompanionID() != 23 {
		t.Fatalf("waiting %v, want the later record of 22, then 23", w)
	}
	town := &Town{guest: g}
	town.takeMapJoined(map[sim.EntityID]mapload.PartyMember{1: *rec(23, "monk")}, []mapload.PartyMember{*rec(23, "monk")})
	if _, w := town.heroes(nil).parties(); len(w) != 1 || w[0].CompanionID() != 22 {
		t.Fatalf("after the map handed 23 over, waiting %v, want 22 only", w)
	}
}

// A save written when a chain kept one record, taken inside the second link,
// holds that record on the running link; it loads as the record of the link
// that landed him, waiting.
func TestCompanionRunningLinkSaveOfOneRecordStillLoads(t *testing.T) {
	f := campaignFlowFront(t, mod.MissionData{})
	f.Table.Mods.Catalog = mod.InstallCharacters([]int32{22, 23})
	src := "[[mission]]\nkey = \"naira\"\nnumber = 25\nmap = \"a.alm\"\nafter = 20\nguest = 22\n" +
		"[[mission]]\nkey = \"second\"\nnumber = 26\nmap = \"b.alm\"\nafter = 25\nparty = [{ character = \"npc22\" }]\n"
	if _, err := f.SetModMissions(campaignFlowRows(t, src)); err != nil {
		t.Fatal(err)
	}
	member := captureCurrentParty(0, mapload.PartyMember{CompanionNPC: 22, Name: "Naira"})
	r := &currentGuest{Mod: "flow", Key: "second", Number: 26, Stash: []byte{1}, Start: &member, Member: &member}
	g, err := restoreGuest(&currentSessionData{Guest: r}, f.modContext())
	if err != nil {
		t.Fatal(err)
	}
	if _, w := (campaignHeroes{records: g}).parties(); len(w) != 1 || w[0].CompanionID() != 22 || g.member != nil || g.previous.mission.Number != 25 {
		t.Fatalf("restored waiting %v, want the record of 22 on link 25", w)
	}
}
