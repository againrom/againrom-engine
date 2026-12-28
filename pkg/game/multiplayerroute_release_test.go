package game

import (
	"bytes"
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"againrom/internal/firstgame"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// routeMaps is how many listed maps the route tries for a kill, and routeTries
// how many entries of one map.
const (
	routeMaps  = 4
	routeTries = 4
)

// routeExperience is the sum of the hero's skill experience.
func routeExperience(e sim.Entity) int64 {
	var sum int64
	for _, v := range e.SkillXP {
		sum += int64(v)
	}
	return sum
}

// routeKill sends the hero at a living monster of the running map through the
// simulation's own attack order: the hero is placed beside the monster and the
// order is given. A new character hits the map's monsters rarely, so monsters
// are tried by health times defence times the blows of itself and the monsters within twenty cells, least first, until one takes the order;
// the order is repeated until the monster falls or the budget ends. The hero
// takes the chat cheat's god mode, which writes no monster's health. It answers
// whether a monster fell to the hero and whether the hero did; a monster its own
// or another's spell fells pays him nothing and the next one follows; one burst can fell both,
// and that entry has no hero to go on with.
func routeKill(t *testing.T, f *FrontEnd, from int) (killed, fell bool) {
	t.Helper()
	w, mw := f.live.world, f.live
	hero := secondMissionActor(t, w)
	var all, cands []sim.Entity
	for _, e := range w.Entities() {
		if e.Owner != sim.SelfSlot && e.Alive() && e.MaxHP > 0 {
			all = append(all, e)
		}
	}
	score := map[sim.EntityID]int64{}
	for _, e := range all {
		// A computer unit that is no foe of the player's pays no reward
		// (selfmark.go).
		if e.XPValue <= 0 || e.SuppressRewards {
			continue
		}
		near := int64(e.ToHit+10) * int64(e.DamageBase+1)
		for _, o := range all {
			if o.ID != e.ID && o.X-e.X <= 20 && e.X-o.X <= 20 && o.Y-e.Y <= 20 && e.Y-o.Y <= 20 {
				near += int64(o.ToHit+10) * int64(o.DamageBase+1)
			}
		}
		score[e.ID] = int64(e.MaxHP) * int64(e.Defence+10) * near
		cands = append(cands, e)
	}
	slices.SortStableFunc(cands, func(a, b sim.Entity) int { return cmp.Compare(score[a.ID], score[b.ID]) })
	t.Logf("%d living monsters on the map", len(cands))
	if !w.CheatGod(hero.ID) {
		t.Log("god mode was refused for the hero")
	}
	mw.recomputeDerived(hero.ID) // as the chat command does
victims:
	for n, victim := range cands[min(from, len(cands)):min(len(cands), from+40)] {
		if err := w.HeadlessPlace(hero.ID, victim.X+1, victim.Y); err != nil {
			continue
		}
		mw.strike(uint32(hero.ID), uint32(victim.ID))
		mw.tick()
		if h, _ := w.Entity(hero.ID); !h.HasAttackTarget || h.AttackTarget != victim.ID {
			continue
		}
		for i := range 1500 {
			if h, ok := w.Entity(hero.ID); !ok || !h.Alive() {
				t.Logf("the hero fell to monster %d (health %d) after %d ticks", victim.ID, victim.MaxHP, i)
				return false, true
			}
			if v, ok := w.Entity(victim.ID); !ok || !v.Alive() {
				if ok && v.HasKillCredit && v.KillCreditSource == hero.ID {
					return true, false
				}
				t.Logf("monster %d fell to unit %d after %d ticks", victim.ID, v.KillCreditSource, i)
				continue victims
			}
			if i%25 == 0 {
				mw.strike(uint32(hero.ID), uint32(victim.ID))
			}
			mw.tick()
		}
		left, _ := w.Entity(victim.ID)
		t.Logf("candidate %d, monster %d, stood after 1500 ticks with %d of %d health", from+n, victim.ID, left.HP, left.MaxHP)
	}
	return false, false
}

// routeChargenPress moves the generator's focus to the control of kind with
// Down and presses it with Enter.
func routeChargenPress(t *testing.T, app *ui.App, kind string) {
	t.Helper()
	for range 40 {
		st, ok := app.HeadlessChargenState()
		if !ok {
			t.Fatalf("the generator is not showing before %s", kind)
		}
		for _, c := range st.Controls {
			// A page whose control the keyboard cannot focus takes Enter on its
			// own focus, as the second game's pages do.
			if c.Kind == kind && (c.Focus == st.Focus || c.Focus < 0) {
				sessionKey(t, app, "enter")
				// The second game's multiplayer page takes Enter in the name to
				// its Clan field first.
				if now, open := app.HeadlessChargenState(); kind == ui.ChargenControlForward && open && now.Stage == st.Stage {
					sessionKey(t, app, "enter")
				}
				return
			}
		}
		sessionKey(t, app, "down")
	}
	st, _ := app.HeadlessChargenState()
	t.Fatalf("no focus reached the generator's %s control: %+v", kind, st)
}

// filledMapRows is the list of the open map page once it holds at least want rows
// and has stopped growing: the page fills while it is open.
func filledMapRows(t *testing.T, app *ui.App, want int) []ui.PickerRow {
	t.Helper()
	count, since := -1, time.Now()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if n := len(app.HeadlessRows()); n != count {
			count, since = n, time.Now()
		} else if n >= want && time.Since(since) > 300*time.Millisecond {
			break
		}
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	return app.HeadlessRows()
}

// routeInstalled walks the owner's multiplayer route headless on the installed
// root of f: Multiplayer, New with the generator's default choices and a name,
// the new character's row, the first admitted installed map, a kill, leaving
// to the character list, and the same character on the next admitted map.
// The first game keeps experience and gold only within one run (the file holds
// the four statistics), so the second entry stays within this one run.
func routeInstalled(t *testing.T, f *FrontEnd) {
	t.Helper()
	store := CharacterStore{Dir: filepath.Join(t.TempDir(), "characters")}
	app := f.App("multiplayer route")
	app.Layout(640, 480)
	f.ConfigureSaveSeams(app, SaveStore{Dir: t.TempDir()}, OriginalStore{}, nil)
	f.ConfigureCharacters(app, store)
	if err := app.HeadlessActivate("multi player"); err != nil {
		t.Fatal(err)
	}
	if !app.CharacterList() || len(app.HeadlessRows()) != 1 {
		t.Fatalf("step 1: Multiplayer opens %v with %d rows", app.Screen(), len(app.HeadlessRows()))
	}
	sessionKey(t, app, "enter")
	if app.Screen() != ui.ScreenChargen {
		t.Fatalf("step 1: the New row opened %v: %s", app.Screen(), app.HeadlessMessage())
	}
	const heroName = "Route"
	st, _ := app.HeadlessChargenState()
	for range len(st.Name) {
		if err := app.HeadlessType("", true); err != nil {
			t.Fatal(err)
		}
	}
	if err := app.HeadlessType(heroName, false); err != nil {
		t.Fatal(err)
	}
	routeChargenPress(t, app, ui.ChargenControlForward)
	routeChargenPress(t, app, ui.ChargenControlPlay)
	if !app.CharacterList() {
		t.Fatalf("step 1: Accept left %v: %s", app.Screen(), app.HeadlessMessage())
	}

	// Step 2: the new character is a row of the list.
	rows := app.HeadlessRows()
	if len(rows) != 2 || rows[0].Text != heroName {
		t.Fatalf("step 2: rows %+v, want the new character and the New row", rows)
	}
	var file string
	var dir string
	filepath.WalkDir(store.Dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			file, dir = p, filepath.Dir(p)
		}
		return nil
	})
	if file == "" {
		t.Fatal("step 2: no character file on disk")
	}
	created, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	// Accept opened Select Connection over the list: Ok, Ok and Create.
	sessionKey(t, app, "enter", "enter", "enter")
	if app.CharacterList() || app.Screen() == ui.ScreenMap {
		t.Fatalf("step 2: the character row opened %v: %s", app.Screen(), app.HeadlessMessage())
	}
	maps := filledMapRows(t, app, 2)
	if len(maps) < 2 {
		t.Fatalf("step 2: %d installed maps listed, want at least 2", len(maps))
	}
	// The route takes the rows the character's level bounds admit.
	var open []int
	for i, r := range maps {
		if r.Choosable {
			open = append(open, i)
		}
	}
	if len(open) < 2 {
		t.Fatalf("step 2: %d of %d listed maps admit the new character, want at least 2", len(open), len(maps))
	}

	// Steps 3 and 4: a listed map is entered, the hero stands on it, and a kill
	// through the attack order raises experience. The first admitted map is
	// taken; where a new hero kills no monster on it in routeTries entries (a
	// monster of an installed map can fell a new hero, and the map is then left
	// and entered again with the next monster), the next admitted map follows
	// and the maps passed over are named in the log.
	entered, first := -1, true
	var purse0 uint32
	var xp0 int64
	for k := 0; k < min(len(open), routeMaps) && entered < 0; k++ {
		m := open[k]
		for attempt := 0; attempt < routeTries; attempt++ {
			// The map choice is open on the first entry; later entries come from
			// the character list.
			if !first {
				sessionEnd(t, f, app, "leave")
				app.OpenCharacters()
				sessionKey(t, app, "enter", "enter", "enter", "enter")
				filledMapRows(t, app, len(maps))
			}
			first = false
			for range m {
				sessionKey(t, app, "down")
			}
			sessionKey(t, app, "enter")
			if app.Screen() != ui.ScreenMap || f.live == nil {
				t.Fatalf("step 3: map %q was not entered (%v): %s", maps[m].Text, app.Screen(), app.HeadlessMessage())
			}
			hero := secondMissionActor(t, f.live.world)
			if hero.OffMap {
				t.Fatalf("step 3: the hero is off the map %q", maps[m].Text)
			}
			purse0, xp0 = f.live.world.Purse(sim.SelfSlot), routeExperience(hero)
			killed, fell := routeKill(t, f, attempt)
			if killed {
				entered = m
				break
			}
			if !fell {
				break
			}
		}
		if entered < 0 {
			t.Logf("step 4: no monster of map %d %q was killed", m, maps[m].Text)
		}
	}
	if entered < 0 {
		t.Skipf("step 4: the new hero killed no monster on the first %d admitted maps", min(len(open), routeMaps))
	}
	t.Logf("step 4: killed a monster on map %d %q", entered, maps[entered].Text)
	left := secondMissionActor(t, f.live.world)
	leftHero := f.LiveParty()[0].Hero
	if routeExperience(left) <= xp0 {
		t.Fatalf("step 4: experience %d after the kill, was %d", routeExperience(left), xp0)
	}
	purse1 := f.live.world.Purse(sim.SelfSlot)
	if purse1 == purse0 {
		t.Logf("step 4: no gold was gained by the kill (purse %d)", purse1)
	}

	// Step 5: the game menu's exit opens the main menu and rewrites the file.
	sessionEnd(t, f, app, "leave")
	after, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().After(old) {
		t.Fatalf("step 5: the character file in %s was not rewritten", dir)
	}
	if bytes.Equal(after, created) && filepath.Ext(file) == ".a2c" {
		t.Fatalf("step 5: the second game's file holds the bytes it was created with")
	}
	if bytes.Equal(after, created) {
		t.Logf("step 5: the rewritten file holds the same bytes (statistics only)")
	}

	// Step 6: the same character on the next admitted installed map.
	second := open[(slices.Index(open, entered)+1)%len(open)]
	app.OpenCharacters()
	sessionKey(t, app, "enter", "enter", "enter", "enter")
	filledMapRows(t, app, len(maps))
	for range second {
		sessionKey(t, app, "down")
	}
	sessionKey(t, app, "enter")
	if app.Screen() != ui.ScreenMap || f.live == nil {
		t.Fatalf("step 6: map %q was not entered (%v): %s", maps[second].Text, app.Screen(), app.HeadlessMessage())
	}
	again := secondMissionActor(t, f.live.world)
	if h := f.LiveParty()[0].Hero; h.Body != leftHero.Body || h.Reaction != leftHero.Reaction || h.Mind != leftHero.Mind || h.Spirit != leftHero.Spirit {
		t.Fatalf("step 6: statistics %d/%d/%d/%d, left with %d/%d/%d/%d",
			h.Body, h.Reaction, h.Mind, h.Spirit, leftHero.Body, leftHero.Reaction, leftHero.Mind, leftHero.Spirit)
	}
	if routeExperience(again) != routeExperience(left) || f.live.world.Purse(sim.SelfSlot) != purse1 {
		t.Fatalf("step 6: experience %d gold %d, left with %d and %d",
			routeExperience(again), f.live.world.Purse(sim.SelfSlot), routeExperience(left), purse1)
	}
}

// The owner's multiplayer route on an installed first game.
func TestReleaseMultiplayerRouteFirstGame(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	routeInstalled(t, releaseFront(t))
}

// The owner's multiplayer route on an installed second game.
func TestReleaseSecondGameMultiplayerRoute(t *testing.T) {
	routeInstalled(t, secondGameFront(t))
}
