package game

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/base"
	"againrom/pkg/formats/a2c"
	"againrom/pkg/formats/alch"
	"againrom/pkg/formats/alm"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// rulesSession is a session of two engines over TCP, the host first, each
// with its own server config.
type rulesSession struct {
	f   [2]*FrontEnd
	app [2]*ui.App
	dir [2]string // each player's character folder
	// address is where the host listens.
	address string
}

// fastSessionClock gives f the player's own game speed preference one rung
// above the game's nine speeds: 64 ticks a second, a 16 ms tick where a map
// opens at 62 ms. A session runs on the wall clock, so it plays four times
// faster; nothing else about it changes.
//
// No higher rung is taken: with shorter ticks no pace's line covers paceRoom,
// the host stays at the slowest pace and a newcomer's default is right by
// chance. At 64 the line covers it from {2,2} up (62.5 ms against 60 ms), so
// the host still steps down the ladder and a player still takes his pace.
func fastSessionClock(t *testing.T, f *FrontEnd) {
	t.Helper()
	f.Options = OptionsStore{Path: filepath.Join(t.TempDir(), "options.txt")}
	if err := f.Options.SetGameSpeed(terrain.CadenceShippedHi + 1); err != nil {
		t.Fatal(err)
	}
}

// newRulesSession has both players of case c, under the Russian second game,
// meet in the lobby and enter the map.
func newRulesSession(t *testing.T, c sessionCase, configs [2]string) *rulesSession {
	t.Helper()
	s := openRulesSession(t, c, configs)
	if err := s.app[1].HeadlessConnectionAnswer(1); err != nil {
		t.Fatal(err)
	}
	netPlayLobby(t, s.app[0], s.app[1], []string{sessionHostName, "Stored"})
	if err := s.app[0].HeadlessConnectionAnswer(2); err != nil {
		t.Fatal(err)
	}
	s.step(t, "start", func() bool { return s.f[0].live != nil && s.f[1].live != nil })
	return s
}

// sessionHostName is the host's name in a session of two stored characters:
// two of one name do not play together (R2-SESSION-1092).
const sessionHostName = "Keeper"

// namedRecord is the character file of c under name.
func namedRecord(t *testing.T, c sessionCase, name string) []byte {
	t.Helper()
	var out []byte
	if c.dir == base.ROM1 {
		file, err := alch.Read(c.record(t))
		if err != nil {
			t.Fatal(err)
		}
		file.Name = []byte(name)
		if out, err = alch.Write(file); err != nil {
			t.Fatal(err)
		}
		return out
	}
	file, err := a2c.Read(c.record(t))
	if err != nil {
		t.Fatal(err)
	}
	file.A.Name = []byte(name)
	if out, err = a2c.Write(file); err != nil {
		t.Fatal(err)
	}
	return out
}

// openRulesSession has the host of case c in his lobby and the other player
// before Join.
func openRulesSession(t *testing.T, c sessionCase, configs [2]string) *rulesSession {
	t.Helper()
	made := c.front
	c.front = func(t *testing.T) *FrontEnd {
		f := made(t)
		fastSessionClock(t, f)
		if c.name == base.ROM1EN {
			return f
		}
		profile, _ := base.Find(base.ROM2RU)
		f.Archives.Base = base.Match{Profile: profile}
		setProfileRules(&f.Table.Build, profile)
		return f
	}
	s := &rulesSession{}
	guest := c
	c.record = func(t *testing.T) []byte { return namedRecord(t, guest, sessionHostName) }
	for i, config := range configs {
		if i == 1 {
			c = guest
		}
		f, app, dir := sessionApp(t, c)
		f.SetDeterministicFrames(false) // the pacing carries the session
		f.Archives.Loose.Overlay("srv.cfg", func() ([]byte, error) { return []byte(config), nil })
		if f.townUI == nil {
			f.townUI = f.TownScreen().(*townScreen)
			app.SetTown(f.townUI)
		}
		s.f[i], s.app[i], s.dir[i] = f, app, dir
	}
	host, join := s.app[0], s.app[1]
	address := netPlayAddress(t)
	s.address = address
	sessionKey(t, host, "enter", "enter")
	if err := host.HeadlessType(address, false); err != nil {
		t.Fatal(err)
	}
	sessionKey(t, host, "enter", "enter", "enter")
	sessionKey(t, join, "enter", "enter")
	if err := join.HeadlessType(address, false); err != nil {
		t.Fatal(err)
	}
	sessionKey(t, join, "enter")
	return s
}

// Both engines build the map with the host's return time of killed groups: the
// map's own number, or 120, at his percent, held to 500 (R2-ENGINE-4955,
// R2-ENGINE-3115).
func TestNetworkSessionTakesTheHostsReturnTimeOfKilledGroups(t *testing.T) {
	c := monsterCases()[1]
	c.mapB = func(t *testing.T) []byte {
		m := secondGuardMission()
		m.gate, m.level, m.outposts = 2, 1, [][4]uint32{{5, 7, 2, 0}}
		m.units[1].GroupID = 6
		return secondMissionMapOf(128, 128, m)
	}
	s := newRulesSession(t, c, [2]string{"[Settings]\r\nRepopDelay=900\r\n", "[Settings]\r\nRepopDelay=20\r\n"})
	for i, f := range s.f {
		got := map[uint32]int32{}
		for _, o := range f.live.world.Outposts() {
			got[o.Group] = o.Reload
		}
		if got[5] != 35 || got[6] != 600 {
			t.Errorf("peer %d's groups return after %v passes, want 35 and 600", i, got)
		}
	}
	s.sameWorld(t, "the start")
}

func (s *rulesSession) step(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s: screens %v %v: %s / %s", what, s.app[0].Screen(), s.app[1].Screen(), s.app[0].HeadlessMessage(), s.app[1].HeadlessMessage())
		}
		for _, a := range s.app {
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// play runs whole turns until each engine's own tick and answers the message
// lines each showed.
func (s *rulesSession) play(t *testing.T, ticks [2]uint64) (told [2][]string) {
	t.Helper()
	for _, f := range s.f {
		words := f.live.view.Words()
		words.MapChangeIn, words.RoundOver = [2]string{"in %d min", "in %d sec"}, [2]string{"limit reached", "round over"}
		words.RuneNotices, words.SessionScore, words.RoundList = ui.AuthoredWords().RuneNotices, ui.AuthoredWords().SessionScore, "the list"
		f.live.view.SetWords(words)
	}
	for turn := 0; s.f[0].live.world.Tick() < ticks[0] || s.f[1].live.world.Tick() < ticks[1]; turn++ {
		// The engine behind goes first: the one ahead may have run all it was sent.
		next := 0
		if at := s.f[1].live.world.Tick(); at < ticks[1] && (at < s.f[0].live.world.Tick() || s.f[0].live.world.Tick() >= ticks[0]) {
			next = 1
		}
		lockstepTurnWithin(t, s.f[next].live, turn)
		for i, f := range s.f {
			for _, l := range f.live.view.MessageLines() {
				if !slices.Contains(told[i], l.Text) {
					told[i] = append(told[i], l.Text)
				}
			}
		}
	}
	return told
}

// nextMap steps the frames of both engines until each plays another map.
func (s *rulesSession) nextMap(t *testing.T, what string) {
	t.Helper()
	was := [2]*mapWorld{s.f[0].live, s.f[1].live}
	s.step(t, what, func() bool {
		return s.f[0].live != nil && s.f[1].live != nil && s.f[0].live != was[0] && s.f[1].live != was[1]
	})
}

func TestFailedMapChangeReturnsTheGuestToTheSessionWindow(t *testing.T) {
	s := newRulesSession(t, sessionEndCases()[1], [2]string{})
	s.turns(t, 3)
	s.f[1].Options.Path = t.TempDir()
	sessionChangeMap(t, s.f[0], s.app[0])
	s.step(t, "the failed map change", func() bool {
		_, open := s.app[1].HeadlessConnection()
		return open && s.app[1].CharacterList()
	})
	if s.app[1].HeadlessMessage() == "" {
		t.Fatal("the guest was not told why the map could not open")
	}
}

func (s *rulesSession) sameWorld(t *testing.T, when string) {
	t.Helper()
	if h, j := s.f[0].live.world.Hash(), s.f[1].live.world.Hash(); h != j {
		t.Fatalf("the worlds differ after %s: %#x and %#x", when, h, j)
	}
}

// sessionPages are the pages that stand over a running map, each opened as
// its player opens it.
var sessionPages = []struct {
	name string
	open func(t *testing.T, f *FrontEnd, app *ui.App)
	up   func(f *FrontEnd, app *ui.App) bool
}{
	{"shop", nil, sessionTownPage},
	{"game menu", sessionMenuPage(""), sessionMenuUp},
	{"inn", nil, sessionTownPage},
	{"diplomacy", sessionMenuPage("diplomacy"), sessionMenuUp},
	{"options", sessionMenuPage("game-options"), sessionMenuUp},
	{"dialogue", func(_ *testing.T, f *FrontEnd, _ *ui.App) { f.live.view.SetNotice("words", ui.NoticeDialogue) },
		func(f *FrontEnd, _ *ui.App) bool { return f.live.view.NoticeOpen() }},
	{"keys", sessionMenuPage("keys"), sessionMenuUp},
	{"inventory and book", func(t *testing.T, _ *FrontEnd, app *ui.App) { sessionKey(t, app, "inventory", "book") },
		func(_ *FrontEnd, app *ui.App) bool { return app.Screen() == ui.ScreenMap }},
}

func sessionTownPage(f *FrontEnd, app *ui.App) bool {
	return app.Screen() == ui.ScreenTown && f.townUI.MissionShopOpen()
}

func sessionMenuUp(_ *FrontEnd, app *ui.App) bool { return app.Screen() == ui.ScreenGameMenu }

func sessionMenuPage(action string) func(*testing.T, *FrontEnd, *ui.App) {
	return func(t *testing.T, _ *FrontEnd, app *ui.App) {
		t.Helper()
		sessionKey(t, app, "escape")
		if action == "" {
			return
		}
		if err := app.HeadlessGameMenuAction(action); err != nil {
			t.Fatal(err)
		}
	}
}

// Two engines play the founder's session settings, whatever the joined
// peer's own config says: the countdown lines stand on both, the map ends on
// both at the same tick past its time, the rotation's next map opens on both
// without a hand, and there an arena round ends by its time and kills both
// heroes, who return with their whole experience. A page over the map on
// either peer, stopped short of the map's end or not, closes for the next map.
func TestNetworkSessionPlaysTheFoundersMapTimes(t *testing.T) {
	played := sessionEndCases()[1] // its font shows the retry page
	s := newRulesSession(t, played, [2]string{
		"[Settings]\r\nGameType=ARENA ; mode\r\nArenaTimeLimit=1\r\n[Maps]\r\nDuel.alm=0.02\r\nduel.alm\r\n",
		"[Settings]\r\nGameType=DEATHMATCH\r\nArenaTimeLimit=9\r\n[Maps]\r\nduel.alm=5\r\n"})
	first := [2]*mapWorld{s.f[0].live, s.f[1].live}
	for i, mw := range first {
		if r := mw.world.BuildRules(); r.GameType != sim.GameArena || r.ArenaRoundTicks != 960 || mw.lockstep.mapTicks != 960 {
			t.Fatalf("peer %d plays game type %d, rounds of %d and a map of %d ticks, want the founder's", i, r.GameType, r.ArenaRoundTicks, mw.lockstep.mapTicks)
		}
	}
	for i, lines := range s.play(t, [2]uint64{960, 960}) {
		if first[i].lockstep.end != SessionPlaying {
			t.Fatalf("peer %d's map ended at its limit, not past it", i)
		}
		for _, want := range []string{"in 45 sec", "in 30 sec", "in 15 sec"} {
			if !slices.Contains(lines, want) {
				t.Errorf("peer %d never showed %q: %q", i, want, lines)
			}
		}
	}
	s.play(t, [2]uint64{964, 964})
	for i, mw := range first {
		if mw.lockstep.end != SessionChangeMap || !mw.lockstep.timeOver {
			t.Fatalf("peer %d at tick %d: session %d", i, mw.world.Tick(), mw.lockstep.end)
		}
	}

	path := filepath.Join(s.dir[0], played.file)
	if err := os.Rename(path, path+".held"); err != nil {
		t.Fatal(err)
	}
	if err := s.app[0].HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if d, ok := first[0].view.ShownDialogue(); !ok || len(d.Replies) != 2 || d.Text == "" || s.f[0].live != first[0] {
		t.Fatalf("failed end write advanced without a retry: %+v", d)
	}
	if err := os.Rename(path+".held", path); err != nil {
		t.Fatal(err)
	}
	sessionKey(t, s.app[0], "enter")
	s.step(t, "next map after retry", func() bool {
		return s.f[0].live != nil && s.f[1].live != nil && s.f[0].live != first[0] && s.f[1].live != first[1]
	})
	heroes := [2]sim.Entity{}
	for i, f := range s.f {
		if l := f.live.lockstep; l.gen != 1 || l.mapTicks != 0 {
			t.Fatalf("peer %d: map %d of %d ticks, want the second entry, without a limit", i, l.gen, l.mapTicks)
		}
		heroes[i] = netPlayHero(t, f.live, f.live.localSlot)
	}
	s.play(t, [2]uint64{980, 980})
	for i := range s.f {
		mw := s.f[i].live
		for _, e := range mw.world.Entities() {
			if mw.world.HumanOwner(e.Owner) && e.Alive() {
				t.Errorf("peer %d: unit %d of player %d outlived the round", i, e.ID, e.Owner)
			}
		}
	}
	s.sameWorld(t, "the round")
	s.step(t, "the round's result", func() bool {
		_, host := s.app[0].HeadlessRoundResult()
		_, join := s.app[1].HeadlessRoundResult()
		return host && join
	})
	for i, app := range s.app {
		r, _ := app.HeadlessRoundResult()
		own := func(r ui.RoundResultRow) bool { return r.Own && r.Points == "0" }
		if r.Title != "round over" || len(r.Rows) != 2 || own(r.Rows[0]) == own(r.Rows[1]) {
			t.Errorf("peer %d shows the round's result as %+v", i, r)
		}
		if err := app.HeadlessGameMenuAction("page-return"); err != nil {
			t.Fatal(err)
		}
		if app.Screen() != ui.ScreenMap {
			t.Errorf("peer %d's result closed to %v", i, app.Screen())
		}
	}
	for i, app := range s.app {
		s.f[i].live.refreshScoreCard()
		if i == 0 {
			sessionKey(t, app, "f2")
		} else { // the game menu's row in the place of the objectives
			sessionKey(t, app, "escape")
			if err := app.HeadlessGameMenuAction("round-list"); err != nil {
				t.Fatal(err)
			}
		}
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
		r, ok := app.HeadlessRoundResult()
		if !ok || r.Title != "the list" || !r.Playing || len(r.Rows) != 2 {
			t.Errorf("peer %d opens the arena list as %+v", i, r)
		} else if err := app.HeadlessGameMenuAction("page-return"); err != nil {
			t.Fatal(err)
		}
	}
	asked := [2]bool{}
	for tick := s.f[0].live.world.Tick(); !asked[0] || !asked[1]; {
		if tick += 40; tick > 980+returnWait {
			t.Fatalf("no return was offered: %v", asked)
		}
		s.play(t, [2]uint64{tick, tick})
		for i, f := range s.f {
			asked[i] = asked[i] || f.live.returnHero()
		}
	}
	tick := s.f[0].live.world.Tick() + 40
	s.play(t, [2]uint64{tick, tick})
	for i, f := range s.f {
		if e := netPlayHero(t, f.live, f.live.localSlot); heroes[i].SkillXP[3] == 0 || e.SkillXP != heroes[i].SkillXP {
			t.Errorf("peer %d's hero returned to the arena with experience %v, want his %v", i, e.SkillXP, heroes[i].SkillXP)
		}
	}
	s.sameWorld(t, "the return")

	c := visitCases()[1]
	c.mapB = func(t *testing.T) []byte {
		return secondMissionMapOf(128, 128, secondMissionContent{gate: 2, level: 1, objects: []alm.Object{
			{X: 20<<8 | 0x80, Y: 20<<8 | 0x80, Kind: 34, Field0C: 1}, {X: 28<<8 | 0x80, Y: 20<<8 | 0x80, Kind: 67, Field0C: 1}}})
	}
	s = newRulesSession(t, c, [2]string{"[Maps]\r\nDuel.alm=0.04\r\nduel.alm=0.04\r\n", ""})
	const end = 1920
	for k := range sessionPages {
		// The peers stand on different pages, and one of them is stopped short
		// of the end, which the other has passed.
		pages, late := [2]int{k, (k + 1) % len(sessionPages)}, k%2
		names := sessionPages[pages[0]].name + " and " + sessionPages[pages[1]].name
		visitors := [2]sim.EntityID{}
		for i, f := range s.f {
			page := sessionPages[pages[i]]
			if page.open != nil {
				continue
			}
			visitors[i] = netPlayHero(t, f.live, f.live.localSlot).ID
			at := slices.IndexFunc(f.live.world.Structures(), func(b sim.Structure) bool {
				return (b.Kind == 67) == (page.name == "inn")
			})
			f.live.useStructure(uint32(visitors[i]), uint32(f.live.world.Structures()[at].ID))
		}
		s.play(t, [2]uint64{end - 100, end - 100})
		for i, f := range s.f {
			page := sessionPages[pages[i]]
			if page.open != nil {
				page.open(t, f, s.app[i])
			}
			if err := s.app[i].HeadlessStep(); err != nil {
				t.Fatal(err)
			}
			if !page.up(f, s.app[i]) {
				t.Fatalf("%s: peer %d shows %v, not his page: %s", names, i, s.app[i].Screen(), s.app[i].HeadlessMessage())
			}
		}
		ticks := [2]uint64{end + 1, end + 1} // within the shortest wait of the turns
		ticks[late] = end - 1
		s.play(t, ticks)
		if s.f[late].live.lockstep.end != SessionPlaying || s.f[1-late].live.lockstep.end != SessionChangeMap {
			t.Fatalf("%s: sessions %d and %d before the frames", names, s.f[0].live.lockstep.end, s.f[1].live.lockstep.end)
		}
		if k == len(sessionPages)-1 {
			s.f[0].Maps, s.f[1].Maps = nil, nil
			break
		}
		// A map the joined player's game lost goes on from the copy he holds.
		if k == len(sessionPages)-2 {
			s.f[1].Maps = nil
		}
		s.nextMap(t, names)
		for i, f := range s.f {
			if s.app[i].Screen() != ui.ScreenMap || f.townUI.MissionShopOpen() {
				t.Fatalf("%s: peer %d entered the next map with %v on top", names, i, s.app[i].Screen())
			}
		}
	}
	// Both games lost the map: the host is told its name, the joined player why
	// the game ended.
	nomap := s.f[0].Words.Engine.Text("session.net.nomap")
	s.step(t, "missing map", func() bool {
		told := s.app[1].HeadlessMessage()
		if s.f[1].live != nil && told == "" {
			told, _, _ = s.f[1].live.view.NoticeState()
		}
		return told == nomap && strings.Contains(strings.ToLower(s.app[0].HeadlessMessage()), "duel.alm")
	})

	rotation := s.f[0].Archives.sessionRules("srv.cfg")
	if rotation.play("other.alm").MapTicks != 0 || rotation.next() != "" {
		t.Errorf("a map outside the rotation has a limit or a next map: %+v", rotation)
	}
	rotation.play("DUEL.ALM")
	if second, first := rotation.next(), rotation.next(); second != "duel.alm" || first != "Duel.alm" {
		t.Errorf("the rotation goes on to %q and %q, want its second entry and its first", second, first)
	}
	for left, want := range map[uint64]int{16: 0, 32: 0, 240: 15, 960: 60, 1920: 120, 1936: 0, 9600: 600, 10560: 0, 241: 0} {
		if got, ok := countdownMark(left); ok != (want != 0) || ok && got != want {
			t.Errorf("%d ticks left announce %d (%v), want %d", left, got, ok, want)
		}
	}
	for minutes, want := range map[float64]uint64{0.99: 0, -3: 0, 1.9: 960, 600: 576000, 1e12: 0} {
		if got := limitTicks(minutes); got != want {
			t.Errorf("%v minutes are %d ticks, want %d", minutes, got, want)
		}
	}
}
