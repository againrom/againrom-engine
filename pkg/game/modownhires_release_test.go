package game

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// holdsOwnHire reports a man of a mod's own hire in the party or on the mission
// of a save.
func holdsOwnHire(t *testing.T, raw []byte) bool {
	t.Helper()
	engine, _, err := sav.EngineDocumentWithProfileWidth(raw)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sav.DecodeDocumentData(engine)
	if err != nil {
		t.Fatal(err)
	}
	a, err := readCurrentActions(&doc)
	if err != nil {
		t.Fatal(err)
	}
	if a == nil {
		return false
	}
	party := slices.Concat(a.Party, a.Roster)
	if a.Session != nil && a.Session.Second != nil {
		party = append(party, a.Session.Second.Party...)
	}
	return slices.ContainsFunc(party, currentPartyMember.ownHire) || a.Mission.ownHires()
}

// A mod's own hire over the install of either game, by the two example mods of
// the guide, whose talk and answers his seat opens: three archers of the first
// game for gold, a swordsman of the second for nothing. In the first game a
// squad of the game is hired beside them and keeps its men, its price and the
// city's cost. He is hired, marches, wins, goes home with his losses or rests,
// and can be hired again. The town SAVE, the mission SAVE and the town SAVE
// after the win LOAD with the mod on, off and on again: in the town he leaves
// the party while the mod is off and is back with it, no man and no sum more, on
// the mission he fights on. The file is a SAVX while a man of his is in it, and
// a script reads him as his definition row each time.
func TestReleaseAModsOwnHiresMarchFallAndComeHome(t *testing.T) {
	root := os.Getenv("AGAINROM_ASSETS")
	if root == "" {
		t.Skip("no AGAINROM_ASSETS: a mod's own hires need a lawful install")
	}
	second := strings.HasPrefix(InspectInstall(root).BaseID(), "rom2")
	const id = 101
	men, price, family, example := 3, 750, "NPC06_", "forest-archers"
	if second {
		men, price, family, example = 1, 0, "2MercenaryKnight50", "old-guard"
	}
	dir := t.TempDir()
	if err := os.CopyFS(filepath.Join(dir, example), os.DirFS("../../docs/mods/examples/"+example)); err != nil {
		t.Fatal(err)
	}
	front := func(on bool) *FrontEnd {
		t.Helper()
		f := releaseFront(t)
		f.SetDeterministicFrames(true)
		if !on {
			return f
		}
		res := runTownModsFor(t, BaseID(InspectInstall(root)), dir, example)
		if err := f.SetMods(res.Rules, res.Set, false); err != nil {
			t.Fatal(err)
		}
		if report, err := f.SetModData(res.Data, res.Views...); err != nil || len(report.Warnings) != 0 {
			t.Fatalf("the mod's data: %v, warnings %q", err, report.Warnings)
		}
		if f.Table.Mods.Hires[id] == "" {
			t.Fatal("the hire has no name")
		}
		return f
	}
	load := func(step string, on, inTown bool, raw []byte) *FrontEnd {
		t.Helper()
		f := front(on)
		open, town, err := f.RestoreOriginal(raw)
		var notice *ui.ModLoadNotice
		if err != nil && !errors.As(err, &notice) || town != inTown {
			t.Fatalf("%s, mod on %v: LOAD in town %v: %v", step, on, town, err)
		}
		if !inTown {
			if err := f.App("own hires LOAD").OpenMission(open); err != nil {
				t.Fatalf("%s, mod on %v: %v", step, on, err)
			}
		}
		return f
	}
	save := func(step string, f *FrontEnd, mission, wide bool) []byte {
		t.Helper()
		s, label, err := f.Snapshot(mission)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := f.ExportCurrentSave(s, label)
		if err != nil {
			t.Fatal(err)
		}
		if got := holdsOwnHire(t, raw); got != wide {
			t.Fatalf("%s: a man of the mod is in the file: %v, want %v", step, got, wide)
		}
		// A win under a mod may leave another reason for a SAVX: the places the
		// heroes of the map were at.
		if got := exceedsSAV(raw); got != wide && (wide || !strings.HasPrefix(step, "after the win")) {
			t.Fatalf("%s: the file is a SAVX: %v, want %v", step, got, wide)
		}
		return raw
	}
	row := ""
	marching := func(step string, f *FrontEnd, party []mapload.PartyMember, want int) {
		t.Helper()
		n := 0
		for _, m := range party {
			if !m.Membership().Own() {
				continue
			}
			n++
			got := f.Table.Humans.EntryName(mapload.PartyPersonRow(m, mapload.StartingHero(party), f.Table))
			if row == "" && strings.HasPrefix(got, family) {
				row = got
			}
			if got != row || got == "" {
				t.Fatalf("%s: a script reads a man as the row %q, want %q", step, got, row)
			}
		}
		if n != want {
			t.Fatalf("%s: %d men in the party, want %d", step, n, want)
		}
	}
	stands := func(step string, f *FrontEnd, hired bool, living, rest, sum int) {
		t.Helper()
		e := f.Town.hireFacts.of(id, 0)
		n := men
		if e.Men != nil {
			n = *e.Men
		}
		if e.Hired != hired || n != living || e.Rest != rest {
			t.Fatalf("%s: the entry is %+v with %d men, want hired %v, %d men and %d missions of rest", step, e, n, hired, living, rest)
		}
		if got, kept := f.Town.heldSums().of(id); got != sum || kept != (sum != 0) {
			t.Fatalf("%s: the sum kept is %d, want %d", step, got, sum)
		}
	}
	press := func(f *FrontEnd) {
		f.App("own hires").SetTown(f.TownScreen())
		screen := f.TownScreen().(*townScreen)
		if !second {
			screen.toggleMercenary(id)
			return
		}
		c := screen.state()
		c.enterInn()
		c.seatHire(id)
	}
	inTown := func(on bool) int {
		if second || !on {
			return 0
		}
		return men
	}

	f, mission := front(true), 40
	if second {
		f.startSecondCampaignWith(MissionParty(f.StartWeapon.Value(), f.Bodies, f.Table))
		f.Carried[0].StartingHero = true
		c := secondCampaignAt(mission, mission)
		c.kept = f.Town.second.kept
		c.current, c.room = partyPlace{kind: placeTown, id: 2}, secondTownSquare
		if !c.has(c.current) {
			c.available = append(c.available, c.current)
		}
		f.Town.second = c
	} else {
		reachabilityWalkArrive(t, f, "Own hires")
		for _, won := range []int{30, 40} {
			if _, ok := f.Town.Won(won); !ok {
				t.Fatalf("mission %d is not won", won)
			}
		}
		if mission = f.Town.Chapter(); mission < 50 {
			t.Fatalf("the chapter is %d, before the hire's first", mission)
		}
	}
	f.Town.gold = 10_000
	var beside TavernOffer
	if !second {
		f.Town.addPermanentMercenaries([]int{14})
		f.Town.mercPool[14], f.Town.mercCapacity[14] = 3, 3
		screen := f.TownScreen().(*townScreen)
		for _, o := range screen.tavernMercenaries() {
			if !mapload.OwnHire(o.Type) && !o.Hired && o.Affordable && o.Count > 0 {
				beside = o
				break
			}
		}
		if _, ok := screen.toggleMercenary(beside.Type); !ok || beside.Price == 0 {
			t.Fatalf("the game's own squad %+v is not hired", beside)
		}
	}
	games := func(step string, party []mapload.PartyMember) {
		t.Helper()
		n := 0
		for _, m := range party {
			if m.Membership().Is(mapload.TavernMember) && !m.Membership().Own() {
				n++
			}
		}
		if n != beside.Count {
			t.Fatalf("%s: %d men of the game's squad %d, want %d", step, n, beside.Type, beside.Count)
		}
	}
	// The screen binds the mod's hires to the campaign of the second game.
	f.TownScreen().(*townScreen).state()
	about, _ := f.Town.hires().row(id)
	for _, says := range []func(town.OfferRow) town.TalkDialogue{
		func(r town.OfferRow) town.TalkDialogue { return r.Talk },
		func(r town.OfferRow) town.TalkDialogue { return r.Accept },
		func(r town.OfferRow) town.TalkDialogue { return r.Reject },
	} {
		talk := about.says((*campaignService)(nil).hires(f.Town, f.Table), says)
		if talk.Name == "" && !second {
			continue
		}
		if req := (innTalkRequest{npc: id}); !f.TownScreen().(*townScreen).speakHire(&req, talk) || len(req.payload) == 0 {
			t.Fatalf("the seat opens no dialogue %q", talk.Name)
		}
	}
	press(f)
	if f.Town.Gold() != 10_000-price-beside.Price {
		t.Fatalf("the hire takes %d, want %d", 10_000-beside.Price-f.Town.Gold(), price)
	}
	stands("hired", f, true, men, 0, price)
	marching("hired", f, f.Carried, inTown(true))
	games("hired", f.Carried)

	raw := save("hired", f, false, !second)
	for _, on := range []bool{true, false, true, false, true} {
		f = load("in the town", on, true, raw)
		stands("in the town", f, true, men, 0, price)
		marching("in the town", f, f.Carried, inTown(on))
		games("in the town", f.Carried)
		raw = save("in the town", f, false, inTown(on) != 0)
	}
	if !second {
		if got := cityGlobalDWord(t, raw); got != uint32(beside.Price) {
			t.Fatalf("the city keeps the cost %d, want %d of the game's squad", got, beside.Price)
		}
	}

	app := f.App("own hires")
	app.Layout(1024, 768)
	screen := f.TownScreen().(*townScreen)
	app.SetTown(screen)
	screen.leaveTown()
	if err := app.OpenMission(f.MissionOpener(mission)); err != nil || f.live == nil {
		t.Fatalf("mission %d: %v %s", mission, err, app.HeadlessMessage())
	}
	marching("on the mission", f, f.live.mission.party, men)
	games("on the mission", f.live.mission.party)
	raw = save("on the mission", f, true, true)
	for _, on := range []bool{true, false, true} {
		f = load("on the mission", on, false, raw)
		marching("on the mission after LOAD", f, f.live.mission.party, men)
		games("on the mission after LOAD", f.live.mission.party)
		stands("on the mission after LOAD", f, true, men, 0, price)
		raw = save("on the mission after LOAD", f, true, true)
	}

	left, rest := men, 1
	if !second {
		left, rest = men-1, 0
		for i, m := range f.live.mission.party {
			if m.Membership().Own() {
				if err := f.live.world.HeadlessKill(f.live.mission.ids[i]); err != nil {
					t.Fatal(err)
				}
				break
			}
		}
	}
	ms := f.live.mission
	if next, line := f.finishWin(winInput{n: mission, party: ms.party, w: f.live.world, ids: ms.ids, roster: ms.state.Start.Roster, seam: second, won: second}); next < 0 && line != "" {
		t.Fatal(line)
	}
	stands("after the win", f, false, left, rest, 0)
	if second {
		f.Town.second.current, f.Town.second.room = partyPlace{kind: placeTown, id: 2}, secondTownSquare
	}
	raw = save("after the win", f, false, false)
	for _, on := range []bool{true, false, true} {
		f = load("after the win", on, true, raw)
		stands("after the win and LOAD", f, false, left, rest, 0)
		marching("after the win and LOAD", f, f.Carried, 0)
		raw = save("after the win and LOAD", f, false, false)
	}

	// The next march: the squad as it is left for less gold, or, a mission
	// later, the man who rested. One who falls with nobody left is gone.
	p, state := f.Town.hires(), (*campaignService)(nil).hires(f.Town, f.Table)
	if second {
		p.endMission(state, hiresDeparted, nil)
	}
	gold := f.Town.Gold()
	press(f)
	if sum := price / men * left; f.Town.Gold() != gold-sum {
		t.Fatalf("the second hire takes %d, want %d", gold-f.Town.Gold(), sum)
	}
	stands("hired again", f, true, left, 0, price/men*left)
	p.endMission(state, p.settles, map[int]hireCount{id: {fallen: left}})
	for _, h := range p.told(state) {
		if h.ID == id && h.Men != 0 {
			t.Fatalf("%d men are left of a squad that fell", h.Men)
		}
	}
}
