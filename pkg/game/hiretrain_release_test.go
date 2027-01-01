package game

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/internal/firstgame"
	"againrom/pkg/mapload"
)

// The school takes the hero right after a hire in the tavern: with and without
// a purchase or a lesson before it, and across a SAVE and LOAD.
func TestReleaseHireThenTrain(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	for _, c := range []struct {
		name               string
		buy, train, reload bool
	}{
		{name: "hire"},
		{name: "buy hire", buy: true},
		{name: "train hire", train: true},
		{name: "hire load", reload: true},
		{name: "buy hire load", buy: true, reload: true},
		{name: "train hire load", train: true, reload: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, _ := hireForOrderTest(t, "Hire Then Train")
			f = currentTownReload(t, currentTownSave(t, f))
			if f.Town.cityObjects == nil {
				t.Fatal("fixture assumption broke: the loaded town has no city objects")
			}
			if c.buy {
				buyTrainingItem(t, f)
			}
			if c.train {
				trainFirstHero(t, f, "before the hire")
			}
			if msg, ok := f.TownScreen().(*townScreen).toggleMercenary(14); !ok {
				t.Fatal("hire refused:", msg)
			}
			act := f.TownScreen().(*townScreen).ModAct().(townAct)
			if ok, err := act.change(0, func(*townScreen, *mapload.PartyMember) bool { return true }); !ok || err != nil {
				t.Fatalf("a mod's change in the town after the hire: %t %v", ok, err)
			}
			if c.reload {
				f = currentTownReload(t, currentTownSave(t, f))
			}
			trainFirstHero(t, f, "after the hire")
		})
	}
}

// trainFirstHero buys one lesson in the school for the first member.
func trainFirstHero(t *testing.T, f *FrontEnd, when string) {
	t.Helper()
	f.Town.gold = max(f.Town.gold, 1_000_000)
	s := f.TownScreen().(*townScreen)
	s.room, s.schoolCell, s.shopMember = roomSchool, 0, 0
	slot, _, ok := s.selectedSchoolSlot()
	if !ok {
		t.Fatal("fixture assumption broke: no skill to train")
	}
	gold := f.Town.Gold()
	if msg := s.trainHeroSkill(slot); !strings.HasPrefix(msg, "trained ") || f.Town.Gold() >= gold {
		t.Fatalf("%s: %q, purse %d -> %d", when, msg, gold, f.Town.Gold())
	}
}

// A city SAV may keep a squad as its hire mark and pool alone: the LOAD builds
// the men, and the school takes the hero.
func TestReleaseLoadedHiresThenTrain(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f, _ := hireForOrderTest(t, "Marks Alone")
	f = currentTownReload(t, currentTownSave(t, f))
	f.Town.mercHired[14], f.Town.mercPool[14] = true, 2
	if slices.ContainsFunc(f.Carried, mapload.PartyMember.Hired) {
		t.Fatal("fixture assumption broke: the party already holds a hired man")
	}
	f = currentTownReload(t, currentTownSave(t, f))
	if f.Town.cityObjects == nil || !slices.ContainsFunc(f.Carried, mapload.PartyMember.Hired) {
		t.Fatal("fixture assumption broke: the city holds no objects or no hired man")
	}
	trainFirstHero(t, f, "after the LOAD")
}

// A mission loaded with squads, restarted and then abandoned, or abandoned at
// once, leaves a town whose school takes the hero.
func TestReleaseLeftMissionWithHiresThenTrain(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	for _, restart := range []bool{true, false} {
		t.Run(fmt.Sprintf("restart=%t", restart), func(t *testing.T) {
			dir, ids := writeLeaveMod(t), "mission-leave"
			f, a, _, s := abandonTown(t, dir, ids)
			f.Town.gold = 5_000_000
			if msg, ok := s.toggleMercenary(14); !ok {
				t.Fatal("hire refused:", msg)
			}
			abandonEnter(t, f, a, s, 30)
			abandonSteps(t, a, 40)
			store := SaveStore{Dir: t.TempDir()}
			save, _, _ := f.SaveSeams(store, OriginalStore{}, func() time.Time { return time.Date(2001, 1, 2, 0, 0, 0, 0, time.UTC) })
			if _, err := save(true); err != nil {
				t.Fatalf("mission SAVE: %v", err)
			}
			g, b, screens := abandonLoadFront(t, store, OriginalStore{}, false, dir, ids)
			abandonLoadMission(t, g, b, 0)
			if restart {
				abandonThroughMenu(t, g, b, screens.Screens[1])
			}
			abandonThroughMenu(t, g, b, screens.Screens[0])
			abandonWalkHome(t, g, b)
			if hired := slices.ContainsFunc(g.Carried, mapload.PartyMember.Hired); hired != restart || g.Town.cityObjects == nil {
				t.Fatalf("fixture assumption broke: hired men %t, city objects %t", hired, g.Town.cityObjects != nil)
			}
			trainFirstHero(t, g, "in the town")
		})
	}
}
