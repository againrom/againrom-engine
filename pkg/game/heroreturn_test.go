package game

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

const returnWait = 3000

func returnSession(t *testing.T, c sessionCase) (*FrontEnd, *ui.App, string, sim.EntityID, [data.SkillSlots]int32) {
	t.Helper()
	f, app, stored := sessionApp(t, c)
	sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
	if app.Screen() != ui.ScreenMap || f.live == nil || f.live.mission.fall != fallReturns {
		t.Fatalf("no session map entered: %s", app.HeadlessMessage())
	}
	words := f.live.view.Words()
	words.CharacterDead = [2]string{"dead row", "space row"}
	f.live.view.SetWords(words)
	xp := sessionGain(t, f)
	return f, app, stored, secondMissionActor(t, f.live.world).ID, xp
}

func returnHeroEntity(t *testing.T, f *FrontEnd, id sim.EntityID) sim.Entity {
	t.Helper()
	e, ok := f.live.world.Entity(id)
	if !ok {
		t.Fatalf("the world holds no hero %d", id)
	}
	return e
}

func returnWalk(t *testing.T, f *FrontEnd, id sim.EntityID, x, y int32) {
	t.Helper()
	f.live.enqueue(uint32(id), int(x), int(y))
	for tick := 0; tick < returnWait; tick++ {
		if e := returnHeroEntity(t, f, id); e.X == x && e.Y == y {
			return
		}
		f.live.tick()
	}
	t.Fatalf("the hero did not reach %d,%d", x, y)
}

func returnFall(t *testing.T, f *FrontEnd, id sim.EntityID) {
	t.Helper()
	mw := f.live
	mw.pending = append(mw.pending, sim.Damage(id, returnHeroEntity(t, f, id).HP+3))
	for tick := 0; tick < returnWait; tick++ {
		mw.tick()
		if _, waiting := mw.waitingHero(); waiting {
			return
		}
	}
	t.Fatal("the fallen hero's body was never torn down")
}

// returnSpace presses Space and answers the return the outcome pass queues for
// it: one in sixteen ticks, never the pass that marks the death.
func returnSpace(t *testing.T, f *FrontEnd, app *ui.App) (none sim.Command) {
	t.Helper()
	sessionKey(t, app, "space")
	for range 40 {
		if q := f.live.pending; len(q) == 1 && q[0].Kind == sim.KindReturnHero {
			if f.live.world.Tick()%16 != 14 {
				t.Fatalf("the return came on tick %d, off the outcome pass", f.live.world.Tick())
			}
			return q[0]
		}
		f.live.tick()
	}
	t.Fatal("no outcome pass took Space's request")
	return none
}

func returnPenalty(xp [data.SkillSlots]int32) [data.SkillSlots]int32 {
	for s := data.SkillBlade; s < data.SkillSlots; s++ {
		xp[s] = int32(uint32(xp[s])*9) / 10
	}
	return xp
}

func returnNotLost(t *testing.T, f *FrontEnd, app *ui.App) {
	t.Helper()
	if _, _, open := f.LiveNotice(); open || f.live.mission.announced || app.Screen() != ui.ScreenMap {
		t.Fatalf("the fall ended the map: notice %v outcome %v screen %v", open, f.live.mission.outcome, app.Screen())
	}
}

// returnOffered reports whether the message line holds case c's whole offer:
// the install's two character-dead lines in the second game, the engine's one
// line in the first, and neither game the other's.
func returnOffered(mw *mapWorld, c sessionCase) bool {
	words := mw.view.Words()
	own, other := []string{words.Engine.Text("session.return")}, words.CharacterDead[:]
	if c.name == base.ROM2EN {
		own, other = other, own
	}
	var held []string
	for _, l := range mw.view.MessageLines() {
		if slices.Contains(own, l.Text) || slices.Contains(other, l.Text) {
			held = append(held, l.Text)
		}
	}
	return slices.Equal(held, own)
}

func TestSessionHeroReturnsOnSpaceAtTheDropCell(t *testing.T) {
	for _, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) {
			f, app, _, id, xp := returnSession(t, c)
			mw := f.live
			drop := mw.mission.state.Start.Drop
			mw.mission.state.Start.Drops = []mapload.Cell{drop}
			death := mapload.Cell{X: drop.X + 6, Y: drop.Y}
			returnWalk(t, f, id, death.X, death.Y)
			returnFall(t, f, id)
			returnNotLost(t, f, app)
			if !returnOffered(mw, c) {
				t.Fatalf("the message line holds %+v, want the game's own return offer", mw.view.MessageLines())
			}
			for tick := 0; tick < returnWait; tick++ {
				mw.tick()
			}
			if e := returnHeroEntity(t, f, id); e.Alive() {
				t.Fatal("the hero returned without Space")
			}
			returnNotLost(t, f, app)
			sackAt := slices.IndexFunc(mw.world.Sacks(), func(s sim.Sack) bool { return s.X == death.X && s.Y == death.Y })
			if sackAt < 0 || !slices.Contains(mw.world.Sacks()[sackAt].Items, eqSwordCode) {
				t.Fatalf("no sack with the sword on the death cell: %+v", mw.world.Sacks())
			}
			if q := returnSpace(t, f, app); q != sim.ReturnHero(id, sim.CellPoint{X: drop.X, Y: drop.Y}) {
				t.Fatalf("Space queued %+v, want the return at the drop cell %v", q, drop)
			}
			mw.tick()
			e := returnHeroEntity(t, f, id)
			if !e.Alive() || e.X != drop.X || e.Y != drop.Y {
				t.Fatalf("hero alive %v at %d,%d, want back at the drop cell %v", e.Alive(), e.X, e.Y, drop)
			}
			if want := returnPenalty(xp); e.SkillXP != want {
				t.Fatalf("experience %v, want nine tenths %v of %v", e.SkillXP, want, xp)
			}
			if e.HP != e.MaxHP || e.Mana != e.MaxMana || e.MaxHP <= 0 {
				t.Fatalf("health %d/%d mana %d/%d, want both full", e.HP, e.MaxHP, e.Mana, e.MaxMana)
			}
			carried, worn := sessionHolding(t, f)
			if len(carried) != 0 || slices.ContainsFunc(worn[:], func(i sim.ItemInstance) bool { return !i.Empty() }) {
				t.Fatalf("the hero came back holding %+v wearing %+v", carried, worn)
			}
			returnNotLost(t, f, app)
		})
	}
}

func TestSessionHeroReturnsNearTheShopCell(t *testing.T) {
	for _, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) {
			f, app, _, id, _ := returnSession(t, c)
			mw := f.live
			drop := mw.mission.state.Start.Drop
			shop := mapload.Cell{X: drop.X, Y: drop.Y + 6}
			returnWalk(t, f, id, shop.X, shop.Y)
			mw.observeVisits([]sim.BuildingVisit{{Entity: id, Class: sim.VisitShop}})
			mw.shop.waiting = false
			returnWalk(t, f, id, drop.X+6, drop.Y)
			returnFall(t, f, id)
			if _, err := mw.world.CheatSummon(sim.Entity{Owner: 3, HP: 50, MaxHP: 50}, nil,
				[sim.EquipSlots]sim.ItemInstance{}, shop.X, shop.Y); err != nil {
				t.Fatal(err)
			}
			if q := returnSpace(t, f, app); q != sim.ReturnHero(id, sim.CellPoint{X: shop.X, Y: shop.Y}) {
				t.Fatalf("Space queued %+v, want the return at the Shop cell %v", q, shop)
			}
			mw.tick()
			if e := returnHeroEntity(t, f, id); !e.Alive() || e.X == shop.X && e.Y == shop.Y || max(e.X-shop.X, shop.X-e.X, e.Y-shop.Y, shop.Y-e.Y) > 5 {
				t.Fatalf("hero alive %v at %d,%d, want a free cell of the placement around the Shop cell %v", e.Alive(), e.X, e.Y, shop)
			}
		})
	}
}

func TestSessionHeroReturnsAtFullHealthAndManaEachTime(t *testing.T) {
	for _, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) {
			f, app, _, id, _ := returnSession(t, c)
			for round := 1; round <= 4; round++ {
				returnFall(t, f, id)
				returnSpace(t, f, app)
				for tick := 0; tick < 4; tick++ {
					f.live.tick()
					e := returnHeroEntity(t, f, id)
					if !e.Alive() || e.HP != e.MaxHP || e.Mana != e.MaxMana {
						t.Fatalf("return %d tick %d: alive %v health %d/%d mana %d/%d, want both full",
							round, tick, e.Alive(), e.HP, e.MaxHP, e.Mana, e.MaxMana)
					}
				}
				returnNotLost(t, f, app)
			}
		})
	}
}

func TestSessionDeathWritesTheCharacterFile(t *testing.T) {
	for _, c := range sessionEndCases() {
		for _, returned := range []bool{false, true} {
			for _, exact := range []bool{false, true} {
				name := c.name + "/fallen"
				if returned {
					name = c.name + "/returned"
				}
				if exact {
					name += "/exactly-zero"
				}
				t.Run(name, func(t *testing.T) {
					f, app, stored, id, xp := returnSession(t, c)
					if !f.live.world.CheatAddGold(uint32(returnHeroEntity(t, f, id).Owner), 250) {
						t.Fatal("purse fixture refused")
					}
					purse := f.live.world.Purse(sim.SelfSlot)
					if exact {
						f.live.pending = append(f.live.pending, sim.Damage(id, returnHeroEntity(t, f, id).HP))
						for tick := 0; tick < returnWait; tick++ {
							f.live.tick()
							if _, waiting := f.live.waitingHero(); waiting {
								break
							}
						}
						if _, waiting := f.live.waitingHero(); !waiting {
							t.Fatal("the hero at zero health never fell")
						}
					} else {
						returnFall(t, f, id)
					}
					tally := f.live.world.PlayerTally(sim.SelfSlot)
					// The file the death wrote holds the gold and the experience the
					// hero held, before any return penalty; his things lie in the sack.
					b, err := os.ReadFile(filepath.Join(stored, c.file))
					if err != nil {
						t.Fatal(err)
					}
					if !returned {
						sessionEnd(t, f, app, "leave")
						after, err := os.ReadFile(filepath.Join(stored, c.file))
						if err != nil || !bytes.Equal(after, b) {
							t.Fatalf("leaving a fallen hero changed the file: %v", err)
						}
						sessionWantFile(t, c, sessionGains{xp: xp, purse: purse, tally: tally, file: b})
						return
					}
					returnSpace(t, f, app)
					f.live.tick()
					sessionEnd(t, f, app, "leave")
					b, err = os.ReadFile(filepath.Join(stored, c.file))
					if err != nil {
						t.Fatal(err)
					}
					sessionWantFile(t, c, sessionGains{xp: returnPenalty(xp), purse: purse, tally: tally, file: b})
				})
			}
		}
	}
}

// A multiplayer session map has no save and no load: the game menu offers
// neither row, the quick and function keys do nothing, and entering the map
// and closing the menu write no save file. W shows the QUESTS card there and
// Ctrl+K hides the names, and a message of two lines into the empty list keeps
// its first line in the second game alone.
func TestSessionMapOffersNoSaveOrLoad(t *testing.T) {
	for i, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) {
			f, app, _, _, _ := returnSession(t, c)
			view, second := f.live.view, i == 1
			words := view.Words()
			words.QuestNone = "NO QUESTS"
			if second {
				words.SettingNotice[367], words.SettingNotice[368] = "names off", "names on"
			}
			view.SetWords(words)
			steps := func(n int) {
				t.Helper()
				for range n {
					if err := app.HeadlessStep(); err != nil {
						t.Fatal(err)
					}
				}
			}
			view.PostMessage("first", ui.MessageWhite, time.Minute)
			steps(2)
			view.ClearMessages()
			steps(100)
			if got := view.MessageLines(); len(got) != 0 {
				t.Fatalf("the message list holds %+v, want none", got)
			}
			half := strings.Repeat("a", 400)
			view.PostMessage(half+" "+half, ui.MessageWhite, time.Second)
			posted := len(view.MessageLines())
			steps(1)
			if left := len(view.MessageLines()); posted != 2 || (left == 2) != second {
				t.Fatalf("a message of %d lines keeps %d of them a step later", posted, left)
			}
			view.ClearMessages()
			for _, hidden := range []bool{true, false} {
				sessionKey(t, app, "ctrl-k")
				if view.GraphicsOptions().HideNames != hidden || f.graphics.HideNames != hidden {
					t.Fatalf("Ctrl+K left the names hidden %v, want %v", view.GraphicsOptions().HideNames, hidden)
				}
			}
			var said []string
			for _, l := range view.MessageLines() {
				said = append(said, l.Text)
			}
			if second != slices.Equal(said, []string{"names off", "names on"}) || !second && len(said) != 0 {
				t.Fatalf("Ctrl+K posted %q", said)
			}
			for _, shown := range []bool{true, false} {
				sessionKey(t, app, "w")
				if _, _, ok := view.QuestCard(); ok != shown {
					t.Fatalf("W left the QUESTS card shown %v, want %v", ok, shown)
				}
			}
			for _, key := range []string{"f2", "f3"} {
				sessionKey(t, app, key)
				if app.Screen() != ui.ScreenMap {
					t.Fatalf("%s opened %v on the session map", key, app.Screen())
				}
			}
			sessionKey(t, app, "load")
			if app.Screen() != ui.ScreenMap {
				t.Fatalf("the Load key opened %v on the session map", app.Screen())
			}
			openMissionGameMenu(t, app)
			for _, row := range []string{"save", "load"} {
				if err := app.HeadlessGameMenuAction(row); err == nil || app.Screen() != ui.ScreenGameMenu {
					t.Fatalf("the session game menu took %q: %v, screen %v", row, err, app.Screen())
				}
			}
		})
	}
}

func TestSessionHeroLeftAtLowHealthIsOfferedTheReturnAtOnce(t *testing.T) {
	for _, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) {
			for _, over := range []int32{0, 3, 9, 10, 11, 200, 100000} {
				f, _, _, id, _ := returnSession(t, c)
				mw := f.live
				mw.mission.state.Start.IDs = append([]sim.EntityID{1 << 30}, mw.mission.state.Start.IDs...)
				h := returnHeroEntity(t, f, id)
				mw.enqueue(uint32(id), int(h.X)+4, int(h.Y))
				mw.tick()
				mw.pending = append(mw.pending, sim.Damage(id, returnHeroEntity(t, f, id).HP+over))
				offered := false
				for tick := 0; tick < 60 && !offered; tick++ {
					mw.tick()
					_, offered = mw.waitingHero()
				}
				if !offered {
					t.Fatalf("a hero left at health %d was not offered the return within 60 ticks", -over)
				}
			}
		})
	}
}

func TestSessionHeroThatFallsAgainIsOfferedTheReturnAgain(t *testing.T) {
	for _, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) {
			f, app, _, id, _ := returnSession(t, c)
			mw := f.live
			for round := 1; round <= 3; round++ {
				mw.view.ClearMessages()
				returnFall(t, f, id)
				if !returnOffered(mw, c) {
					t.Fatalf("fall %d: the message line holds %+v, want the return offer", round, mw.view.MessageLines())
				}
				mw.view.ClearMessages()
				mw.tick()
				if !returnOffered(mw, c) {
					t.Fatalf("fall %d: a waiting hero was left without the offer once the line was gone", round)
				}
				returnSpace(t, f, app)
				mw.tick()
				if e := returnHeroEntity(t, f, id); !e.Alive() {
					t.Fatalf("fall %d: Space did not return the hero", round)
				}
			}
		})
	}
}

func TestSessionFallenHeroWaitsForSpaceWithoutEndingTheMap(t *testing.T) {
	for _, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) {
			f, app, _, id, _ := returnSession(t, c)
			f.live.world.SetMainHeroes(nil)
			f.live.pending = append(f.live.pending, sim.Damage(id, returnHeroEntity(t, f, id).HP+5000))
			for tick := 0; tick < returnWait; tick++ {
				f.live.tick()
			}
			returnNotLost(t, f, app)
			for tick := 0; tick < 40000; tick++ {
				f.live.tick()
			}
			if _, waiting := f.live.waitingHero(); !waiting {
				t.Fatal("the fallen hero's body left the world while waiting")
			}
			returnNotLost(t, f, app)
		})
	}
}
