package game

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// placingMap is a map that places companion npc as unit 31 under slot 4,
// which is at war with the player's slot 1 both ways, and hands him to
// nobody; its one trigger sets register 5 to 7 once unit 31 carries the
// quest document (check 17 on his unit number).
func placingMap(npc uint16) []byte {
	actions := []scriptNode{
		{label: "Drop location", opcode: dropActionOpcode, id: 99, values: []uint32{16, 16}, tags: []uint32{5, 6}},
		{label: "Mark", opcode: uint32(sim.ScriptInstantSetVariable), id: 50, values: []uint32{5, 7}, tags: []uint32{1, 1}},
	}
	conditions := []scriptNode{
		{label: "One", opcode: 0x10002, id: 1, values: []uint32{1}, tags: []uint32{1}},
		{label: "Carries", opcode: uint32(sim.ScriptCheckItemTest), id: 2, values: []uint32{31, uint32(data.QuestDocumentCode) - 0xe18}, tags: []uint32{4, 8}},
	}
	b := scriptPayload(actions, conditions)
	b = binary.LittleEndian.AppendUint32(b[:len(b)-4], 1)
	mark := winTrigger("Mark", 50)
	binary.LittleEndian.PutUint32(mark[0x80:], 2)
	binary.LittleEndian.PutUint32(mark[0x84:], 1)
	b = append(b, mark...)
	return synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Type7Payload: b,
		Units:   []synth.ALMUnit{{X: 0x0A80, Y: 0x0A80, ClassID: 7, ClassSubID: npc, Flags: 1, UnitID: 31, Owner: 4}},
		Players: []synth.ALMPlayer{{Relation: [16]uint16{3: 1}}, {Control: 1}, {Control: 1}, {Control: 1, Relation: [16]uint16{0: 1}}}})
}

// placedCompanion is the entity of the map's placement of companion npc in
// f's running mission, false when the map placed none.
func placedCompanion(f *FrontEnd, npc int) (sim.EntityID, bool) {
	for id, p := range f.live.mission.state.Start.Roster {
		if p.CompanionNPC == npc {
			if _, alive := f.live.world.Entity(id); alive {
				return id, true
			}
		}
	}
	return 0, false
}

// carriesQuestDocument reports that entity id of w carries the quest
// document.
func carriesQuestDocument(w *sim.World, id sim.EntityID) bool {
	items, _ := w.CarriedItems(id)
	return slices.ContainsFunc(items, func(i sim.ItemInstance) bool { return i.Code == uint16(data.QuestDocumentCode) })
}

// tickMission runs f's mission n ticks.
func tickMission(f *FrontEnd, n int) {
	for i := 0; i < n; i++ {
		f.live.tick()
	}
}

// A companion played in a mod mission before a mod's later map places him
// under a computer owner at war with the player enters that map as his
// record holds him: the quest document he picked up, the spell and the
// experience his record gained, as that owner's unit; the map's trigger on
// his unit number fires on him, and the speakers find him by that number and
// as companion 22, also after a mission SAVE and LOAD. Never met, he enters
// with the map's values and the trigger does not fire. The mod's checks note
// the placement. Killed and the mission won, he is dead in the registry: his
// record ends and the town of chapter 30 does not grant him, also after a
// town SAVE and LOAD; alive, he joins there as his record stood before.
func TestAMetCompanionPlacedOnAMapEntersFromHisRecord(t *testing.T) {
	const spell = 1 << 3
	for _, c := range []struct {
		name        string
		met, killed bool
	}{{"met", true, false}, {"met and killed", true, true}, {"never met and killed", false, true}} {
		t.Run(c.name, func(t *testing.T) {
			rows := campaignFlowRow(20, `map = "enemy.alm"`)
			if c.met {
				rows = campaignFlowRow(10, "guest = 22\nchapter = 30") + rows
			}
			d := campaignFlowRows(t, rows)
			for i := range d.Missions {
				if d.Missions[i].Number == 20 {
					d.Missions[i].MapBytes = placingMap(22)
				}
			}
			f := campaignFlowFront(t, d)
			notes, err := f.checkModMaps(d)
			if err != nil || !slices.ContainsFunc(notes, func(s string) bool { return strings.Contains(s, "companion 22 stands under computer owner 4") }) {
				t.Fatalf("the mod's checks note %q (%v), want companion 22 under computer owner 4", notes, err)
			}
			openMissionFlow(t, f, 10)
			if c.met && !f.live.world.CheatAddItem(f.live.mission.ids[0], sim.StackItem(sim.PlainItem(uint16(data.QuestDocumentCode)), 1)) {
				t.Fatal("the companion's loot was refused")
			}
			winMissionFlow(t, f, 20)
			var xp int32
			if c.met {
				record := f.Town.guest.member
				if record == nil || record.Carry == nil {
					t.Fatal("mission 10 left no record of companion 22")
				}
				record.KnownSpells |= spell
				record.Carry.SkillXP[1] += 5000
				xp = record.Carry.SkillXP[1]
			}
			openMissionFlow(t, f, 20)
			enemy := func(f *FrontEnd, name string) sim.EntityID {
				t.Helper()
				placed, ok := placedCompanion(f, 22)
				if !ok {
					t.Fatalf("%s: map 20 placed no companion 22", name)
				}
				e, _ := f.live.world.Entity(placed)
				if got := carriesQuestDocument(f.live.world, placed); got != c.met {
					t.Fatalf("%s: the placement carries the quest document %t, want %t", name, got, c.met)
				}
				if c.met && (e.KnownSpells&spell == 0 || e.SkillXP[1] != xp) {
					t.Fatalf("%s: the placement knows spells %#x with experience %d, want the record's spell and %d", name, e.KnownSpells, e.SkillXP[1], xp)
				}
				if e.MapUnitID != 31 || e.Owner != 4 || !f.live.world.Relations().Hostile(4, sim.SelfSlot) {
					t.Fatalf("%s: the placement is unit %d under slot %d, want the map's unit 31 under slot 4 at war with the player", name, e.MapUnitID, e.Owner)
				}
				if id, ok := f.live.unitEntity(31); !ok || id != placed {
					t.Fatalf("%s: the speakers find unit 31 at %d %t, want %d", name, id, ok, placed)
				}
				if !slices.ContainsFunc(f.live.speakerActors, func(a speakerActor) bool { return a.id == placed && a.npc == 22 }) {
					t.Fatalf("%s: the speakers do not hold the placement as companion 22", name)
				}
				return placed
			}
			enemy(f, "played")
			g := campaignFlowFront(t, d)
			open, town, err := g.RestoreOriginal(guestMissionSave(t, f))
			if err != nil || town {
				t.Fatalf("LOAD inside mission 20: %t %v", town, err)
			}
			if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
				t.Fatal(err)
			}
			f = g
			placed := enemy(f, "loaded")
			tickMission(f, 32)
			if got := f.live.world.ScriptRegister(5) == 7; got != c.met {
				t.Fatalf("the trigger on unit 31 fired %t, want %t", got, c.met)
			}
			if c.killed {
				if err := f.live.world.HeadlessKill(placed); err != nil {
					t.Fatal(err)
				}
				tickMission(f, 32)
			} else if !f.live.world.CheatAddItem(placed, sim.StackItem(sim.PlainItem(uint16(data.QuestDocumentCode)), 1)) {
				t.Fatal("the enemy's pickup was refused")
			}
			winMissionFlow(t, f, 0)
			key := companionKey(22)
			member, joined := registryCompanion(f.Carried)
			if joined == c.killed || f.Town.registryDead(key) != c.killed {
				t.Fatalf("companion 22 (killed %t) joins at chapter 30 %t, dead in the registry %t", c.killed, joined, f.Town.registryDead(key))
			}
			if _, waits := f.Town.heroes(nil).lookup(key); waits {
				t.Fatal("a record of companion 22 still waits")
			}
			documents := slices.DeleteFunc(slices.Clone(member.CarriedItems), func(i sim.ItemInstance) bool { return i.Code != uint16(data.QuestDocumentCode) })
			if joined && len(documents) != 1 {
				t.Fatalf("companion 22 joins with %d quest documents, want his record's one", len(documents))
			}
			if c.killed {
				h := campaignFlowFront(t, d)
				if _, town, err := h.RestoreOriginal(currentTownSave(t, f)); err != nil || !town {
					t.Fatalf("town LOAD after mission 20: %t %v", town, err)
				}
				if !h.Town.registryDead(key) {
					t.Fatal("the loaded town does not hold companion 22 dead")
				}
			}
		})
	}
}

// A companion in the party who plays a map that places him is one body: the
// map's placement does not stand beside him, and its unit number is his, so
// the map's trigger on that number fires on the party member, and a record
// bound to it shows his live figure, the same after a SAVE and LOAD.
func TestAPartyMemberPlacedOnTheMapIsOneBody(t *testing.T) {
	front := func() *FrontEnd {
		f := registryFront(t, mod.MissionData{}, false, true)
		address, _ := MissionMap(30)
		f.Archives.Containers.Overlay(address, func() ([]byte, error) { return placingMap(22), nil })
		return f
	}
	f := front()
	openMissionFlow(t, f, 10)
	winMissionFlow(t, f, 20)
	openMissionFlow(t, f, 20)
	winMissionFlow(t, f, 0)
	if _, ok := registryCompanion(f.Carried); !ok {
		t.Fatal("the town of chapter 30 granted no companion 22")
	}
	openMissionFlow(t, f, 30)
	member := func(x *FrontEnd) sim.EntityID {
		t.Helper()
		i := slices.IndexFunc(x.live.mission.party, func(p mapload.PartyMember) bool { return p.CompanionNPC == 22 })
		if i < 0 {
			t.Fatal("mission 30 opened without companion 22")
		}
		if id, ok := placedCompanion(x, 22); ok {
			t.Fatalf("the map placed companion 22 at %d beside the party's own member", id)
		}
		id := x.live.mission.ids[i]
		if e, _ := x.live.world.Entity(id); e.MapUnitID != 31 {
			t.Fatalf("the party's companion 22 answers unit %d, want the map's 31", e.MapUnitID)
		}
		if got, ok := x.live.unitEntity(31); !ok || got != id {
			t.Fatalf("the speakers find unit 31 at %d %t, want %d", got, ok, id)
		}
		return id
	}
	member(f)
	saved := guestMissionSave(t, f)
	g := front()
	open, town, err := g.RestoreOriginal(saved)
	if err != nil || town {
		t.Fatalf("LOAD inside mission 30: %t %v", town, err)
	}
	if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
		t.Fatal(err)
	}
	type shown struct {
		p  speakerPlacement
		eq data.Equipment
	}
	speaker := map[string]shown{}
	for name, x := range map[string]*FrontEnd{"played": f, "loaded": g} {
		id := member(x)
		// A mod record bound to unit 31 of this map shows the party's member.
		bound := data.NPCUnit{Mod: "flow", Map: "maps/30.alm", Script: 31}
		units := *x.live.speakerUnits
		units.here = speakerMap{mod: bound.Mod, path: bound.Map}
		cast := newSpeakerCast(x.live.mission.party, &speakerWorld{actors: x.live.speakerActors,
			alive: x.live.entityAlive, worn: x.live.equipmentOf, units: &units})
		p, eq, ok := cast.unit(bound)
		a, found := cast.actor(id)
		if !ok || !p.person || !found || p.fig != a.figure() || eq != x.live.equipmentOf(id) {
			t.Fatalf("%s: a speaker bound to unit 31 shows %+v (%t), want companion 22's live figure", name, p, ok)
		}
		speaker[name] = shown{p, eq}
		if !x.live.world.CheatAddItem(id, sim.StackItem(sim.PlainItem(uint16(data.QuestDocumentCode)), 1)) {
			t.Fatalf("%s: the quest document was refused", name)
		}
		tickMission(x, 32)
		if x.live.world.ScriptRegister(5) != 7 {
			t.Fatalf("%s: the trigger on unit 31 did not fire on the party's companion 22", name)
		}
	}
	if speaker["played"] != speaker["loaded"] {
		t.Fatalf("the bound speaker shows %+v in straight play and %+v after LOAD", speaker["played"], speaker["loaded"])
	}
}

// secondCompanionMap is a second-game map that places identity 23 (Humans
// serverID 10230) as unit 89 under slot 3, handed to the player by an
// instant 19 when hand is set.
func secondCompanionMap(hand bool) []byte {
	c := secondMissionContent{units: []alm.Unit{{X: 0x0A80, Y: 0x0A80, Flags: 0x10, ServerID: 10230, Owner: 3, UnitID: 89, GroupID: 8}}}
	if hand {
		give := alm.ScriptNode{Label: "Give", Opcode: uint32(sim.ScriptInstantGiveUnit), ID: 50}
		give.Value[0], give.Type[0], give.Value[1], give.Type[1] = 89, 4, sim.SelfSlot, 3
		c.actions = []alm.ScriptNode{give}
	}
	return secondMissionMapOf(24, 24, c)
}

// On a second-game map, the companion placement of identity 23 is his by the
// game's unit rule: the map that hands him over is read in its own format
// and names him in the companion catalog; and once he has a record, the
// placement enters from it whether the map hands him over or not, the
// roster holding that record, so the handover joins that one person.
func TestASecondGameMapPlacesAMetCompanionFromHisRecord(t *testing.T) {
	table := identityTable()
	s := &CampaignSession{Town: NewTown(Campaign{}), Carried: []mapload.PartyMember{identityHero()}}
	if !s.addPartyIdentity(townInstall{table: table}, 23) {
		t.Fatal("identity 23 was not built")
	}
	record := s.Carried[1]
	record.CarriedItems = append(record.CarriedItems, sim.PlainItem(uint16(data.QuestDocumentCode)))
	record.Carried = append(record.Carried, uint16(data.QuestDocumentCode))

	t.Run("catalog", func(t *testing.T) {
		address, _ := MissionMap(40)
		src, err := vfs.Open(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		src.Overlay(address, func() ([]byte, error) { return secondCompanionMap(true), nil })
		rows := mapHandovers(Campaign{Main: []int{40}}, src, table)
		if !slices.Contains(rows, base.PartyIdentity{Identity: 23, Chapter: 40, Trigger: base.JoinMap}) {
			t.Fatalf("the companion catalog reads %+v from the second-game map, want identity 23 at mission 40", rows)
		}
	})
	// A handover by unit number 300 that two placements carry names, as the
	// second game's compiler resolves it, the later record of the greater
	// owner (identity 23 under slot 3), not identity 22 under slot 2.
	t.Run("by role", func(t *testing.T) {
		give := alm.ScriptNode{Label: "Give", Opcode: uint32(sim.ScriptInstantGiveUnit), ID: 50}
		give.Value[0], give.Type[0], give.Value[1], give.Type[1] = 300, 4, sim.SelfSlot, 3
		m, err := MapOpener(base.GameROM2)(secondMissionMapOf(24, 24, secondMissionContent{
			units: []alm.Unit{
				{X: 0x0A80, Y: 0x0A80, Flags: 0x10, ServerID: 10230, Owner: 3, UnitID: 300, GroupID: 8},
				{X: 0x0B80, Y: 0x0A80, Flags: 0x10, ServerID: 10220, Owner: 2, UnitID: 300, GroupID: 9}},
			actions: []alm.ScriptNode{give}}))
		if err != nil {
			t.Fatal(err)
		}
		s, _, err := tableFiles(table).scriptCompiler.Compile(m, campaignScriptRefs(m, table, nil, 40))
		if err != nil {
			t.Fatal(err)
		}
		var compiled []int
		for _, in := range s.Instants() {
			if in.Op == sim.ScriptInstantGiveUnit && in.HasUnit {
				id, _ := mapload.RegistryNPC(m.Units[in.Unit], table)
				compiled = append(compiled, id)
			}
		}
		if got := mapHandoversAt(m, table, 40); !slices.Equal(compiled, []int{23}) || !slices.Equal(got, compiled) {
			t.Fatalf("the map hands over %v; the compiled node gives %v, want [23]", got, compiled)
		}
	})
	// A handover of group 8, which identity 23 under slot 3 and identity 22
	// under slot 2 carry, gives the Group the game resolves the number to,
	// the greater owner's: the handover reader, the editor's group choice and
	// the started mission's script all name slot 3's Group.
	t.Run("by group", func(t *testing.T) {
		give := alm.ScriptNode{Label: "Give", Opcode: uint32(sim.ScriptInstantGiveGroup), ID: 50}
		give.Value[0], give.Type[0], give.Value[1], give.Type[1] = 8, 2, sim.SelfSlot, 3
		b := secondMissionMapOf(24, 24, secondMissionContent{
			units: []alm.Unit{
				{X: 0x0A80, Y: 0x0A80, Flags: 0x10, ServerID: 10230, Owner: 3, UnitID: 89, GroupID: 8},
				{X: 0x0B80, Y: 0x0A80, Flags: 0x10, ServerID: 10220, Owner: 2, UnitID: 88, GroupID: 8}},
			actions: []alm.ScriptNode{give}})
		m, err := MapOpener(base.GameROM2)(b)
		if err != nil {
			t.Fatal(err)
		}
		if got := mapHandoversAt(m, table, 40); !slices.Equal(got, []int{23}) {
			t.Errorf("the map hands over %v, want [23]", got)
		}
		x := secondTestInspector(t)
		d, err := x.inspect(b, "second.alm")
		if err != nil {
			t.Fatal(err)
		}
		later := slices.IndexFunc(d.Records, func(r ui.InspectionRecord) bool { return r.Kind == ui.KindUnit && r.Index == 0 })
		i := slices.IndexFunc(d.Script.Targets[mapload.ScriptGroup], func(g ui.InspectionScriptTarget) bool { return g.Value == 8 })
		if i < 0 {
			t.Fatal("no choice for group 8")
		}
		if g := d.Script.Targets[mapload.ScriptGroup][i]; g.Members != 1 || !slices.Equal(g.Held, []int{later}) {
			t.Errorf("group 8 choice %+v, want record %d alone", g, later)
		}
		w, _, err := mapload.StartMission(m, table, mapload.DifficultyNormal, []mapload.PartyMember{identityHero()})
		if err != nil {
			t.Fatal(err)
		}
		if got := sim.ObserveScriptGroups(w, 8); len(got) != 1 || got[0].Owner != 3 {
			t.Errorf("the script names group 8 as %+v, want slot 3's", got)
		}
	})
	for _, hand := range []bool{true, false} {
		name := "handed over"
		if !hand {
			name = "placed"
		}
		t.Run(name, func(t *testing.T) {
			m, err := MapOpener(base.GameROM2)(secondCompanionMap(hand))
			if err != nil {
				t.Fatal(err)
			}
			if got := mapHandoversAt(m, table, 40); hand != slices.Equal(got, []int{23}) {
				t.Fatalf("the map hands over %v", got)
			}
			started := *table
			started.Waiting = []mapload.PartyMember{record}
			w, st, err := mapload.StartMission(m, &started, mapload.DifficultyNormal, []mapload.PartyMember{identityHero()})
			if err != nil {
				t.Fatal(err)
			}
			if p := st.Roster[0]; p.CompanionID() != 23 || !carriesQuestDocument(w, 0) {
				t.Fatalf("the placement of identity 23 is %q (identity %d), not his record", p.ID, p.CompanionID())
			}
		})
	}
}

// A party companion who falls in a mission is gone from the party after its
// win, whether the party played the mission (mission 30) or waited while he
// played a mod mission with the hero (mission 35); the hero stays.
func TestAPartyCompanionWhoFallsAwayFromThePartyIsGoneFromIt(t *testing.T) {
	for _, away := range []bool{false, true} {
		name := "with the party"
		if away {
			name = "away from the party"
		}
		t.Run(name, func(t *testing.T) {
			f := registryFront(t, registryRows(t, afterRow(35, 30, `party = ["hero", "npc22"]`)), false, true)
			openMissionFlow(t, f, 10)
			winMissionFlow(t, f, 20)
			openMissionFlow(t, f, 20)
			winMissionFlow(t, f, 0)
			if _, ok := registryCompanion(f.Carried); !ok {
				t.Fatal("the town of chapter 30 granted no companion 22")
			}
			openMissionFlow(t, f, 30)
			if away {
				winMissionFlow(t, f, 35)
				openMissionFlow(t, f, 35)
				if f.Town.guest == nil || f.Town.guest.stash == nil {
					t.Fatal("the party does not wait while mission 35 plays")
				}
			}
			i := slices.IndexFunc(f.live.mission.party, func(p mapload.PartyMember) bool { return p.CompanionNPC == 22 })
			if i < 0 {
				t.Fatalf("mission %d opened without companion 22", f.liveMission)
			}
			if err := f.live.world.HeadlessKill(f.live.mission.ids[i]); err != nil {
				t.Fatal(err)
			}
			tickMission(f, 32)
			if away {
				winRegistry(t, f)
			} else {
				winMissionFlow(t, f, 35)
			}
			if _, ok := registryCompanion(f.Carried); ok {
				t.Fatalf("companion 22 fell and the party %v still holds him", partyIDs(f.Carried))
			}
			if !slices.ContainsFunc(f.Carried, func(p mapload.PartyMember) bool { return p.StartingHero }) {
				t.Fatalf("the party %v lost its hero", partyIDs(f.Carried))
			}
			if _, waits := f.Town.heroes(nil).lookup(companionKey(22)); waits {
				t.Fatal("a record of the fallen companion waits")
			}
			if !away {
				return
			}
			g := registryFront(t, registryRows(t, afterRow(35, 30, `party = ["hero", "npc22"]`)), false, true)
			if _, town, err := g.RestoreOriginal(currentTownSave(t, f)); err != nil || !town {
				t.Fatalf("town LOAD after mission 35: %t %v", town, err)
			}
			if _, ok := registryCompanion(g.Carried); ok || len(g.Carried) != len(f.Carried) {
				t.Fatalf("the loaded party %v, the played one %v", partyIDs(g.Carried), partyIDs(f.Carried))
			}
		})
	}
}

// A row's grants (here every skill at the cap) go to a character built for
// that row only: companion 22 met before, in the party or as a waiting
// record, plays mission 35 with the skills he has; never met, he is built
// with every skill at the cap.
func TestARowGrantsOnlyACharacterBuiltForIt(t *testing.T) {
	const grant = `party = [{ character = "npc22", skills = 100 }]`
	for _, c := range []struct {
		name          string
		rows          string
		granted, wait bool
	}{
		{"party member", afterRow(35, 30, grant), true, false},
		{"waiting record", afterRow(25, 20, `party = "npc22"`) + afterRow(35, 30, grant), false, true},
		{"never met", afterRow(35, 30, grant), false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := registryFront(t, registryRows(t, c.rows), false, c.granted)
			openMissionFlow(t, f, 10)
			winMissionFlow(t, f, 20)
			openMissionFlow(t, f, 20)
			var before mapload.PartyMember
			if c.wait {
				winMissionFlow(t, f, 25)
				openMissionFlow(t, f, 25)
				winRegistry(t, f)
				record, ok := f.Town.heroes(nil).lookup(companionKey(22))
				if !ok {
					t.Fatal("mission 25 left no record of companion 22")
				}
				before = record
			} else {
				winMissionFlow(t, f, 0)
				before, _ = registryCompanion(f.Carried)
			}
			openMissionFlow(t, f, 30)
			winMissionFlow(t, f, 35)
			openMissionFlow(t, f, 35)
			lead, ok := registryCompanion(f.liveParty)
			if !ok {
				t.Fatal("mission 35 opened without companion 22")
			}
			limit := min(int32(mod.GuestSkills), mapload.TableRules(f.Table).SkillCap())
			capped := true
			for slot := 1; slot < data.SkillSlots; slot++ {
				capped = capped && lead.Hero.Skill[slot] >= limit
			}
			met := c.granted || c.wait
			if met && lead.Hero.Skill != before.Hero.Skill {
				t.Fatalf("met companion 22 plays with skills %v, he has %v", lead.Hero.Skill, before.Hero.Skill)
			}
			if capped == met {
				t.Fatalf("companion 22 (met %t) plays with skills %v; the row's cap %d applies %t", met, lead.Hero.Skill, limit, capped)
			}
		})
	}
}
