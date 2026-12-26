package game

import (
	"image"
	"slices"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// A burst lights its block on one call of its driver and blackens it on a
// later one: bare water steams, without a flame, and never turns black, and
// the ground waits for its call though the World has it scorched already
// (MAGIC-948, ANIM-103).
func TestABurstLightsItsBlockBeforeItBlackensIt(t *testing.T) {
	mage := sim.Entity{ID: 7, Owner: sim.SelfSlot, X: 3, Y: 3, HP: 100, MaxHP: 100, Mana: 100, MaxMana: 100, KnownSpells: 1 << 2, TokenSize: 1}
	w, err := sim.NewStockedSpelledWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical,
		sim.Terrain{}, []sim.Entity{mage}, nil, sim.Relations{}, nil, nil,
		[]sim.SpellRule{{ID: 2, ManaCost: 5, School: 1, MaxRange: 15, Area: true, Distribution: 3, Radius: 1, Damaging: true, DamageMin: 5, DamageMax: 8, Delivery: 2, EffectSpeed: 128}})
	if err != nil {
		t.Fatal(err)
	}
	m := worldFixtureMap()
	m.Tiles[3*worldFixtureW+8] = 8 << 6
	ms := &Mission{Number: 1, Map: m, World: w, Party: []mapload.PartyMember{{Hero: eqHero(), Mage: true}}, Start: mapload.Start{IDs: []sim.EntityID{7}}}
	mw := openMission(ms, nil, nil, worldFixtureViewer(t, m), missionSource{}, nil, nil)
	mw.pending = append(mw.pending, sim.CastAt(7, 2, sim.CellPoint{X: 7, Y: 3}))
	ground, water, calls := uint16(3<<8|7), uint16(3<<8|8), 0
	for n := 0; n < 200 && calls < 23; n++ {
		mw.tick()
		mw.push()
		items := mw.world.SavedProjectiles().Items
		at := slices.IndexFunc(items, func(p sim.SavedProjectile) bool { return p.Picture == fireBallBurstPicture })
		if at < 0 {
			if calls > 0 {
				break
			}
			continue
		}
		calls++
		phase, fires := items[at].ActionPhase, mw.view.BurningScenery()
		if !slices.Contains(mw.world.ScorchedCells(), ground) {
			t.Fatalf("phase %d: the World has not scorched the block", phase)
		}
		if burnt := mw.blackenedCells(); slices.Contains(burnt, ground) != (phase >= 8) || phase < 8 && len(burnt) != 0 {
			t.Fatalf("phase %d: burnt cells %x", phase, burnt)
		}
		lit := len(fires) == 1 && fires[0].Cell == image.Pt(int(water&255), int(water>>8)) && fires[0].Age == int(phase)-4 && fires[0].Steams && !fires[0].Flames
		if phase < 4 && len(fires) != 0 || phase >= 4 && phase < 22 && !lit {
			t.Fatalf("phase %d: fires %+v", phase, fires)
		}
	}
	if calls < 20 {
		t.Fatalf("the burst made %d calls", calls)
	}
}

func TestLoadedFireBallBlackensTheLastTileOfTheFirstRow(t *testing.T) {
	w, err := sim.NewStockedSpelledWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH},
		sim.ModeCanonical, sim.Terrain{}, nil, nil, sim.Relations{}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.SetSavedProjectiles(sim.SavedProjectiles{IDs: []uint16{1}, Items: []sim.SavedProjectile{{
		ID: 1, Picture: fireBallBurstPicture, X: 7 * 256, Y: 3 * 256, ActionPhase: 8,
	}}})
	mw := mapWorld{world: w}
	mw.noteBurntGround()
	want := []uint16{0, 1, worldFixtureW - 1, 256, 257}
	if got := mw.blackenedCells(); !slices.Equal(got, want) {
		t.Fatalf("first burn after load = %v, want %v", got, want)
	}
}
