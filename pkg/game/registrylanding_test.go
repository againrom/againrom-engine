package game

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/reg"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// registryMark is the name the party gives companion 22 before a mission
// names him, which a member built anew does not carry.
const registryMark = "Marked"

// registryRows are the rows of source, each map of a row that names one a
// map whose script drops the party at 16,16.
func registryRows(t *testing.T, source string) mod.MissionData {
	t.Helper()
	d := campaignFlowRows(t, source)
	for i := range d.Missions {
		if d.Missions[i].Map != "" {
			d.Missions[i].MapBytes = synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: "registry", Type7Payload: scriptPayload([]scriptNode{{label: "Drop location", opcode: dropActionOpcode, id: 99, values: []uint32{16, 16}, tags: []uint32{5, 6}}}, nil)})
		}
	}
	return d
}

// registryTavern is a tavern talk of chapter 30 that hands mission 35 out.
const registryTavern = "[[tavern]]\ntown = 1\nchapter = 30\nnpc = 41\nmission = 35\n"

// registryFront is the flow fixture with rows d. The town of chapter 30
// grants companion 22 when granted; when tavern is set its tavern hands
// mission 35 out (registryTavern).
func registryFront(t *testing.T, d mod.MissionData, tavern, granted bool) *FrontEnd {
	t.Helper()
	f := campaignFlowFront(t, mod.MissionData{})
	c := f.Campaign.Value()
	if !granted {
		ch := c.Chapters[30]
		ch.AddHero = nil
		c.Chapters[30] = ch
	}
	f.Campaign, f.Town = resolved(c, nil), NewTown(c)
	// Companion 22 is one definition row, the same at every town.
	npcReg, err := reg.Parse(synth.Reg(0x11, []synth.RegNode{
		{Name: "npc22", Kind: 0x01, Children: []synth.RegNode{{Name: "Flags", Kind: 0x00, Str: "Hero,Human"}, {Name: "DataBinID", Kind: 0x02, Int: 28}}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	npcs := data.LoadNPCCatalog(npcReg)
	f.Table.NPC, f.Table.NPCCatalog = npcs.Defs, npcs
	// The game applies the missions before the towns that hand them out.
	towns := mod.TownData{}
	if tavern {
		c.Towns = townBooks["rom1"]
		f.Campaign, f.Town = resolved(c, nil), NewTown(c)
		tavernLeaves(f, "main/text/inn/npc/npc41m35.txt")
		_, offers, err := mod.ParseTowns("flow", mod.TownsFile, []byte(registryTavern))
		if err != nil {
			t.Fatal(err)
		}
		towns.Offers = offers
	}
	if _, err := f.setModMissions(d, towns.HandedOut()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.SetModTowns(towns); err != nil {
		t.Fatal(err)
	}
	return f
}

// registryCompanion is companion 22 of party, false when it holds none.
func registryCompanion(party []mapload.PartyMember) (mapload.PartyMember, bool) {
	i := slices.IndexFunc(party, func(p mapload.PartyMember) bool { return p.CompanionNPC == 22 })
	if i < 0 {
		return mapload.PartyMember{}, false
	}
	return party[i], true
}

// winRegistry wins f's running mission, which leads to a town.
func winRegistry(t *testing.T, f *FrontEnd) {
	t.Helper()
	ms := f.live.mission.state
	if next, line := f.FinishMissionWithRoster(f.liveMission, ms.Party, ms.World, ms.Start.IDs, ms.Start.Roster); next != 0 {
		t.Fatalf("win %d: next %d: %s", f.liveMission, next, line)
	}
}

// One row that names companion 22 plays alike by every route into it: after
// mission 30's win, by mission 30's automatic link, and handed out by a
// tavern talk of chapter 30 and started from the world map. Once he joined,
// he plays as the party's own member, as the party gave him, while the party
// waits; what he picks up there is the party member's after the win, also
// after a SAVE and LOAD inside the mission, and no record of him waits. Not
// yet met, he is built anew and his record waits after the win.
func TestAMissionLandsItsPlayersAlikeByEveryRoute(t *testing.T) {
	chain := afterRow(35, 30, `party = "hero"`) + afterRow(36, 35, `party = "npc22"`)
	for _, route := range []struct {
		name, rows      string
		tavern, waiting bool
		link            int
	}{
		{"after a win", afterRow(35, 30, `party = "npc22"`), false, false, 35},
		{"automatic link", campaignFlowRow(30, "AutoGetMission = 35") + campaignFlowRow(35, "map = \"r.alm\"\nparty = \"npc22\""), false, false, 35},
		{"tavern", campaignFlowRow(35, "map = \"r.alm\"\nparty = \"npc22\""), true, false, 35},
		{"chain link 2", chain, false, false, 36},
		{"chain link 2 waiting", afterRow(25, 20, `party = "npc22"`) + chain, false, true, 36},
	} {
		for _, joined := range []bool{true, false} {
			name := route.name + " met"
			if !joined {
				name = route.name + " not met"
			}
			t.Run(name, func(t *testing.T) {
				d := registryRows(t, route.rows)
				open := func() *FrontEnd {
					t.Helper()
					f := registryFront(t, d, route.tavern, joined)
					openMissionFlow(t, f, 10)
					winMissionFlow(t, f, 20)
					openMissionFlow(t, f, 20)
					if route.waiting {
						winMissionFlow(t, f, 25)
						openMissionFlow(t, f, 25)
						winRegistry(t, f)
					} else {
						winMissionFlow(t, f, 0)
					}
					if i := slices.IndexFunc(f.Carried, func(p mapload.PartyMember) bool { return p.CompanionNPC == 22 }); i >= 0 {
						f.Carried[i].Name = registryMark
					} else if joined {
						t.Fatal("the town of chapter 30 granted no companion")
					} else if route.waiting {
						r := f.Town.guestMission()
						for r != nil && !r.holds(companionKey(22)) {
							r = r.previous
						}
						if r == nil {
							t.Fatal("no record of companion 22 waits")
						}
						r.member.Name = registryMark
					}
					if !route.tavern {
						openMissionFlow(t, f, 30)
						winMissionFlow(t, f, 35)
						openMissionFlow(t, f, 35)
						if route.link == 36 {
							winMissionFlow(t, f, 36)
							openMissionFlow(t, f, 36)
						}
						return f
					}
					offers := f.Town.Offers(TownTavern)
					i := slices.IndexFunc(offers, func(o TownOffer) bool { return o.Mission == 35 })
					if i < 0 {
						t.Fatalf("the tavern offers %+v, want mission 35", offers)
					}
					if m, ok := f.Town.Take(TownTavern, offers[i].Index); !ok || m != 35 {
						t.Fatalf("the tavern gave %d %t", m, ok)
					}
					action := f.TownScreen().(*townScreen).worldMapMissionAction(35)
					if _, _, _, _, _, _, _, _, _, _, err := action.Open(); err != nil {
						t.Fatalf("the world map start of mission 35: %v", err)
					}
					if f.liveMission != 35 {
						t.Fatalf("the world map opened %d", f.liveMission)
					}
					return f
				}
				f := open()
				lead, ok := registryCompanion(f.liveParty)
				if len(f.liveParty) != 1 || !ok || (lead.Name == registryMark) != (joined || route.waiting) {
					t.Fatalf("mission %d opened with %v named %q; the party's own member %t", route.link, partyIDs(f.liveParty), lead.Name, joined)
				}
				if joined && f.Town.guest.stash == nil {
					t.Fatal("the party does not wait while its member plays")
				}
				if !f.live.world.CheatAddItem(f.live.mission.ids[0], sim.StackItem(sim.PlainItem(uint16(data.QuestDocumentCode)), 1)) {
					t.Fatal("the loot was refused")
				}
				saved := guestMissionSave(t, f)
				winRegistry(t, f)

				g := registryFront(t, d, route.tavern, joined)
				opener, town, err := g.RestoreOriginal(saved)
				if err != nil || town {
					t.Fatalf("LOAD inside mission %d: %t %v", route.link, town, err)
				}
				if _, _, _, _, _, _, _, _, _, _, err := opener(); err != nil {
					t.Fatal(err)
				}
				winRegistry(t, g)
				for name, x := range map[string]*FrontEnd{"played": f, "loaded": g} {
					member, inParty := registryCompanion(x.Carried)
					record, waits := x.Town.heroes(nil).lookup(companionKey(22))
					records := 0
					for r := x.Town.guestMission(); r != nil; r = r.previous {
						if r.holds(companionKey(22)) {
							records++
						}
					}
					switch {
					case joined && (!inParty || member.Name != registryMark || !carriesQuest(member) || len(x.Carried) != 2):
						t.Fatalf("%s: the party %v lost what its member gained in mission %d (companion 22 named %q)", name, partyIDs(x.Carried), route.link, member.Name)
					case joined && waits:
						t.Fatalf("%s: a record of the party's member waits beside him", name)
					case !joined && (inParty || !waits || !carriesQuest(record) || records != 1):
						t.Fatalf("%s: the companion of mission %d left %d records (party %v)", name, route.link, records, partyIDs(x.Carried))
					case !joined && route.waiting && record.Name != registryMark:
						t.Fatalf("%s: the record of companion 22 is %q, not the one that waited", name, record.Name)
					}
				}
			})
		}
	}
}

// A companion played before any town grants him waits as he ended his
// mission; a later mission that names him plays him from that record, not
// built anew, and its win replaces the record.
func TestARegisteredCharacterPlaysALaterMissionFromHisRecord(t *testing.T) {
	d := registryRows(t, afterRow(25, 20, `party = "npc22"`)+afterRow(35, 30, `party = ["npc22"]`))
	f := registryFront(t, d, false, false)
	openMissionFlow(t, f, 10)
	winMissionFlow(t, f, 20)
	openMissionFlow(t, f, 20)
	winMissionFlow(t, f, 25)
	openMissionFlow(t, f, 25)
	if !f.live.world.CheatAddItem(f.live.mission.ids[0], sim.StackItem(sim.PlainItem(uint16(data.QuestDocumentCode)), 1)) {
		t.Fatal("the loot was refused")
	}
	winRegistry(t, f)
	if record, ok := f.Town.heroes(nil).lookup(companionKey(22)); !ok || !carriesQuest(record) {
		t.Fatal("the companion's record does not wait")
	}
	openMissionFlow(t, f, 30)
	winMissionFlow(t, f, 35)
	openMissionFlow(t, f, 35)
	if lead, ok := registryCompanion(f.liveParty); !ok || !carriesQuest(lead) {
		t.Fatal("mission 35 built companion 22 anew instead of playing his record")
	}
	winRegistry(t, f)
	records := 0
	for g := f.Town.guestMission(); g != nil; g = g.previous {
		if g.holds(companionKey(22)) {
			records++
		}
	}
	if records != 1 {
		t.Fatalf("%d records of companion 22 wait, want 1", records)
	}
}

// A row after a win that names no player plays the main party as the win
// left it.
func TestAMissionAfterAWinWithoutAPartyPlaysTheMainParty(t *testing.T) {
	d := registryRows(t, afterRow(25, 20, ""))
	if m := d.Missions[0]; !m.MainParty || m.Guest != 0 || len(m.Party) != 0 {
		t.Fatalf("the row reads %+v", m)
	}
	f := registryFront(t, d, false, true)
	openMissionFlow(t, f, 10)
	winMissionFlow(t, f, 20)
	openMissionFlow(t, f, 20)
	winMissionFlow(t, f, 25)
	before := partyIDs(f.Carried)
	openMissionFlow(t, f, 25)
	if got := partyIDs(f.liveParty); !slices.Equal(got, before) || f.Town.guest.stash != nil {
		t.Fatalf("mission 25 opened with %v, the main party is %v", got, before)
	}
}

// The editor's join line and the game read one companion catalog: companion
// 23, whom no town grants and a mod's tavern talk of chapter 30 adds, joins
// there in the line, and the game's load check meets him there too.
func TestTheEditorJoinLineReadsTheGamesCompanions(t *testing.T) {
	f, e := workspaceFixture(t)
	if err := workspaceField(e, "package", 0, filepath.Join(t.TempDir(), "authored-map")); err != nil {
		t.Fatal(err)
	}
	s := e.Document().Edits.(*mapInspectionEdits)
	f.x.table = &mapload.Table{}
	f.x.table.Mods.Companions.Joins = []mod.CompanionJoin{{RowHead: mod.RowHead{Mod: "talk"}, Key: "monk", Companion: 23, Chapter: 30, Talk: 7}}
	f.x.companions = companionKeep{}
	for _, field := range [][2]string{{"landing", "0"}, {"guest", "23"}} {
		if _, err := s.SetWorkspaceField("package", field[0], field[1]); err != nil {
			t.Fatal(err)
		}
	}
	want := fmt.Sprintf(f.x.word("editor.mod.joinstalk"), 30, s.characterLabel(7))
	if c := heroFields(s)["carry"]; c.TextValue != want {
		t.Fatalf("the join line reads %q, want %q", c.TextValue, want)
	}
	c, err := f.x.loadCampaign()
	if err != nil {
		t.Fatal(err)
	}
	g := &FrontEnd{}
	g.Table, g.Archives = f.x.table, f.x.archives
	m := s.workspace.Package.mission(nil, nil, mod.MissionPlace{})
	if line, err := g.checkCompanion(c, mod.MissionData{Missions: []mod.Mission{m}}, m); err != nil || line != "" {
		t.Fatalf("the game's load check of companion 23: %q %v", line, err)
	}
}
