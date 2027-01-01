package game

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// A mod's row of a hire over the install of either game: the hire costs the
// row's price and is built at its level, in the first game as a larger squad.
// He marches, wins and goes home or rests, and the town SAVE, the mission SAVE
// and the town SAVE after the win LOAD with the mod on, off and on again with
// the same men, the same sum and the same definition rows. A dismissal with the
// mod off gives back what was paid.
func TestReleaseHireRowsOfAModHoldThroughTheTavernAndTheMission(t *testing.T) {
	root := os.Getenv("AGAINROM_ASSETS")
	if root == "" {
		t.Skip("no AGAINROM_ASSETS: the rows of hires need a lawful install")
	}
	second := strings.HasPrefix(InspectInstall(root).BaseID(), "rom2")
	id, men, price, rows := 14, 1, 300, ""
	if second {
		id, rows = 2, "[[hire]]\nhire = 2\nlevel = \"+2\"\nprice = 300\n"
	} else {
		men = releaseFront(t).Campaign.Value().MercenaryCount[id-1] + 1
		price, rows = men*250, fmt.Sprintf("[[hire]]\nhire = 14\nlevel = \"+1\"\nfull = %d\nprice = 250\n", men)
	}
	dir := t.TempDir()
	writeInnMod(t, dir, "hires", rows)
	front := func(on bool) *FrontEnd {
		t.Helper()
		if on {
			return townModFront(t, dir, "hires")
		}
		f := releaseFront(t)
		f.SetDeterministicFrames(true)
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
			if err := f.App("hire rows LOAD").OpenMission(open); err != nil {
				t.Fatalf("%s, mod on %v: %v", step, on, err)
			}
		}
		return f
	}
	save := func(f *FrontEnd, mission bool) []byte {
		t.Helper()
		s, label, err := f.Snapshot(mission)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := f.ExportCurrentSave(s, label)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	// The definition row of every man the party has of the hire.
	row := ""
	marching := func(step string, f *FrontEnd, party []mapload.PartyMember) {
		t.Helper()
		n := 0
		for _, m := range party {
			r, ok := f.Town.hires().rowOf(m)
			if !ok || r.identity != id {
				continue
			}
			n++
			if got := f.Table.Humans.EntryName(int(m.DefinitionRow)); got != row {
				t.Fatalf("%s: a man of the row %q, want %q", step, got, row)
			}
		}
		if n != men {
			t.Fatalf("%s: %d men march, want %d", step, n, men)
		}
	}
	paid := func(step string, f *FrontEnd, want int) {
		t.Helper()
		if got, kept := f.Town.heldSums().of(id); got != want || kept != (want != 0) {
			t.Fatalf("%s: the sum kept is %d, want %d", step, got, want)
		}
	}

	f := front(true)
	mission, press := 30, func(f *FrontEnd) {
		c := f.TownScreen().(*townScreen).state()
		c.enterInn()
		c.seatHire(id)
	}
	if second {
		f.startSecondCampaignWith(MissionParty(f.StartWeapon.Value(), f.Bodies, f.Table))
		f.Carried[0].StartingHero = true
		c := secondCampaignAt(mission, mission)
		c.kept = f.Town.second.kept
		c.current, c.room = partyPlace{kind: placeTown, id: 2}, secondTownSquare
		if !c.has(c.current) {
			c.available = append(c.available, c.current)
		}
		c.openHire(id, 2)
		f.Town.second, f.Town.gold = c, 10_000
		row = f.Table.Humans.EntryName(data.FindHumanByServerID(f.Table.Humans, 10023))
	} else {
		reachabilityWalkArrive(t, f, "Hire rows")
		f.Town.gold = 10_000
		for _, won := range []int{30, 40} {
			if _, ok := f.Town.Won(won); !ok {
				t.Fatalf("mission %d is not won", won)
			}
		}
		mission = f.Town.Chapter()
		press = func(f *FrontEnd) { f.TownScreen().(*townScreen).toggleMercenary(id) }
		for level := mercenaryLevel(mission) + 1; level > 0 && row == ""; level-- {
			for i := range f.Table.Humans.Len() {
				if name := fmt.Sprintf("NPC14_%d", level); f.Table.Humans.EntryName(i) == name {
					row = name
				}
			}
		}
	}
	gold := f.Town.Gold()
	f.App("hire rows").SetTown(f.TownScreen())
	f.TownScreen().(*townScreen).state()
	press(f)
	if f.Town.Gold() != gold-price {
		t.Fatalf("the hire takes %d of %d, want %d", gold-f.Town.Gold(), gold, price)
	}
	paid("hired", f, price)
	if !second {
		marching("hired", f, f.Carried)
	}

	raw := save(f, false)
	for _, on := range []bool{true, false, true} {
		g := load("in the town", on, true, raw)
		paid("in the town", g, price)
		if !second {
			marching("in the town", g, g.Carried)
			own, _ := mercenarySquadPrice(g.Table, g.Town.Chapter(), id, g.Town.MercenaryCapacity(id))
			if g.Town.MercenaryPool(id) != g.Town.MercenaryCapacity(id) || cityGlobalDWord(t, raw) != uint32(own) {
				t.Fatalf("the SAV holds a pool of %d and the cost %d, want the game's %d and %d", g.Town.MercenaryPool(id), cityGlobalDWord(t, raw), g.Town.MercenaryCapacity(id), own)
			}
		}
		raw = save(g, false)
		if !on {
			g.App("hire rows").SetTown(g.TownScreen())
			g.TownScreen().(*townScreen).state()
			press(g)
			if g.Town.Gold() != gold {
				t.Fatalf("the dismissal with the mod off leaves %d, want %d", g.Town.Gold(), gold)
			}
			paid("dismissed", g, 0)
		}
	}

	f = load("before the march", true, true, raw)
	app := f.App("hire rows")
	app.Layout(1024, 768)
	screen := f.TownScreen().(*townScreen)
	app.SetTown(screen)
	screen.leaveTown()
	if err := app.OpenMission(f.MissionOpener(mission)); err != nil || f.live == nil {
		t.Fatalf("mission %d: %v %s", mission, err, app.HeadlessMessage())
	}
	marching("on the mission", f, f.live.mission.party)
	raw = save(f, true)
	for _, on := range []bool{true, false, true} {
		f = load("on the mission", on, false, raw)
		marching("on the mission after LOAD", f, f.live.mission.party)
		paid("on the mission after LOAD", f, price)
		raw = save(f, true)
	}

	left := men
	if !second {
		left--
		for i, m := range f.live.mission.party {
			if r, ok := f.Town.hires().rowOf(m); ok && r.identity == id {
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
	home := func(step string, f *FrontEnd) {
		t.Helper()
		paid(step, f, 0)
		p, s := f.Town.hires(), (*campaignService)(nil).hires(f.Town, f.Table)
		r, _ := p.row(id)
		h := r.stand(s)
		if h.mark != 0 || h.men != left || second && h.rest != 1 {
			t.Fatalf("%s: the hire stands at %+v, want %d men at home", step, h, left)
		}
	}
	home("after the win", f)
	if second {
		f.Town.second.current, f.Town.second.room = partyPlace{kind: placeTown, id: 2}, secondTownSquare
	}
	raw = save(f, false)
	for _, on := range []bool{true, false, true} {
		f = load("after the win", on, true, raw)
		home("after the win and LOAD", f)
		raw = save(f, false)
	}
	if !second {
		return
	}
	// The mission he rests through is the next one he is not taken on.
	c := f.TownScreen().(*townScreen).state()
	for _, kind := range []int{2, 1} {
		c.enterInn()
		if o, ok := c.innWord(id); !ok || o.kind != kind || o.high {
			t.Fatalf("the inn offers the hire as %+v, want kind %d", o, kind)
		}
		c.hireProfile().endMission(c.hireState(), hiresDeparted, nil)
	}
}
