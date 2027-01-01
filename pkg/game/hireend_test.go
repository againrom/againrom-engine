package game

import (
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// The hires of both games end a mission through the one walk. Each case is a
// hire's two cells, the pool and the hired flag of a tavern type or the
// availability and the selection of a bank hire, before and after a mission
// won and after one left for the town. The men of the party stand, lie
// restorable, are dead for good or have left the World. The first two tavern
// types are siege engines, whom a won mission's tally leaves out.
func TestHiresEndAMissionByOneWalk(t *testing.T) {
	s, err := sim.NewScript(missionChecks(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	const stands, lies, dead, gone = 1, 2, 3, 4
	var men []sim.Entity
	for i, hp := range []int32{40, -5, -20} {
		men = append(men, sim.Entity{ID: sim.EntityID(i + 1), X: 10 + 2*int32(i), Y: 10, HP: hp, MaxHP: 40, Owner: sim.SelfSlot, TypeID: 1, TokenSize: 1})
	}
	w, err := sim.NewScriptedWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH},
		sim.ModeCanonical, make([]byte, worldFixtureW*worldFixtureH), men, s)
	if err != nil {
		t.Fatal(err)
	}
	type cells [2]int
	type hireCase struct {
		name              string
		men               []sim.EntityID
		before, won, left cells
	}
	type game struct {
		name    string
		hires   *hireProfile
		state   hireState
		settles hireEnd
		member  func(id int) mapload.PartyMember
		cells   func(id int) (*cells, func())
		cases   []hireCase
	}
	tavern, bank := &Town{}, newSecondCampaign()
	for typ := range tavern.mercCapacity {
		tavern.mercCapacity[typ] = 4
	}
	for _, g := range []game{
		{"rom1", tavern.hires(), hireState{town: tavern}, hiresHome,
			func(id int) mapload.PartyMember { return mapload.PartyMember{MercenaryType: uint8(id)} },
			func(id int) (*cells, func()) {
				c := &cells{tavern.mercPool[id], int(boolInt32(tavern.mercHired[id]))}
				return c, func() { tavern.mercPool[id], tavern.mercHired[id] = c[0], c[1] != 0 }
			},
			[]hireCase{
				{"some fell", []sim.EntityID{stands, lies, dead, gone}, cells{4, 1}, cells{1, 0}, cells{4, 1}},
				{"all fell", []sim.EntityID{dead, gone}, cells{2, 1}, cells{0, 0}, cells{2, 1}},
				{"hired and not in the party", nil, cells{2, 1}, cells{0, 0}, cells{2, 1}},
				{"left at home", nil, cells{1, 0}, cells{2, 0}, cells{1, 0}},
				{"a full pool at home", nil, cells{4, 0}, cells{4, 0}, cells{4, 0}},
				{"more men than the squad has", []sim.EntityID{stands, stands, stands, stands, stands}, cells{4, 1}, cells{4, 0}, cells{4, 1}},
			}},
		{"rom2", bank.hireProfile(), bank.hireState(), hiresDeparted,
			func(id int) mapload.PartyMember {
				return mapload.PartyMember{Temporary: true, CampaignHire: uint8(id)}
			},
			func(id int) (*cells, func()) {
				avail, sel := &bank.bank[secondHireAvailability-1+id], &bank.bank[secondHireSelection-1+id]
				c := &cells{int(*avail), int(*sel)}
				return c, func() { *avail, *sel = int32(c[0]), int32(c[1]) }
			},
			[]hireCase{
				{"stands", []sim.EntityID{stands}, cells{1, 1}, cells{2, 0}, cells{1, 1}},
				{"lies", []sim.EntityID{lies}, cells{1, 1}, cells{2, 0}, cells{1, 1}},
				{"dead", []sim.EntityID{dead}, cells{1, 1}, cells{0, 0}, cells{0, 0}},
				{"gone", []sim.EntityID{gone}, cells{1, 1}, cells{0, 0}, cells{0, 0}},
				{"hired and not in the party", nil, cells{1, 1}, cells{2, 0}, cells{1, 1}},
				{"left at home", nil, cells{1, 0}, cells{1, 0}, cells{1, 0}},
				{"resting", nil, cells{2, 0}, cells{1, 0}, cells{2, 0}},
				{"closed", nil, cells{0, 0}, cells{0, 0}, cells{0, 0}},
				{"a word above rest", nil, cells{3, 0}, cells{1, 0}, cells{3, 0}},
			}},
	} {
		var party []mapload.PartyMember
		var ids []sim.EntityID
		for i, c := range g.cases {
			for _, id := range c.men {
				party, ids = append(party, g.member(i+1)), append(ids, id)
			}
		}
		count := g.hires.count(party, ids, w)
		for _, end := range []hireEnd{hiresHome, hiresWon, hiresDeparted, hiresLeft} {
			for i, c := range g.cases {
				at, store := g.cells(i + 1)
				*at = c.before
				store()
			}
			g.hires.endMission(g.state, end, count)
			for i, c := range g.cases {
				want := c.before
				switch {
				case end == hiresWon && g.settles == hiresHome && c.before[1] != 0 && tavern.hires().rows[i].untallied:
					want = cells{0, 0}
				case end == g.settles, end == hiresWon && g.settles == hiresHome:
					want = c.won
				case end == hiresLeft:
					want = c.left
				}
				if at, _ := g.cells(i + 1); *at != want {
					t.Errorf("%s, %s, moment %d: cells %v, want %v", g.name, c.name, end, *at, want)
				}
			}
		}
	}
}
