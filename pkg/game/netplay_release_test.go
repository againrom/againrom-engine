package game

import (
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"againrom/pkg/base"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// netPlayCharacter opens the character list of a new engine on f and
// creates a character named name, leaving Select Connection open over it.
func netPlayCharacter(t *testing.T, f *FrontEnd, name string) *ui.App {
	t.Helper()
	app := f.App("net " + name)
	app.Layout(640, 480)
	f.ConfigureSaveSeams(app, SaveStore{Dir: t.TempDir()}, OriginalStore{}, nil)
	f.ConfigureCharacters(app, CharacterStore{Dir: filepath.Join(t.TempDir(), "characters")})
	if err := app.HeadlessActivate("multi player"); err != nil {
		t.Fatal(err)
	}
	sessionKey(t, app, "enter")
	st, _ := app.HeadlessChargenState()
	for range len(st.Name) {
		if err := app.HeadlessType("", true); err != nil {
			t.Fatal(err)
		}
	}
	if err := app.HeadlessType(name, false); err != nil {
		t.Fatal(err)
	}
	routeChargenPress(t, app, ui.ChargenControlForward)
	routeChargenPress(t, app, ui.ChargenControlPlay)
	if box, open := app.HeadlessConnection(); !app.CharacterList() || !open || len(box.Rows) != 1 {
		t.Fatalf("%s: the new character's Accept left %v (%v): %s", name, app.Screen(), open, app.HeadlessMessage())
	}
	return app
}

// netPlayAddress is a free port on the local loopback address.
func netPlayAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// createLive reports a lobby box whose Create takes a press: the host's, once
// the joined player has the map (R2-ENGINE-5995).
func createLive(box ui.HeadlessConnection) bool { return len(box.Disabled) > 2 && !box.Disabled[2] }

// netPlayLobby steps both engines until the box of app shows the map and
// both players and the host can start.
func netPlayLobby(t *testing.T, app *ui.App, other *ui.App, players []string) ui.HeadlessConnection {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		for _, a := range []*ui.App{app, other} {
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
		box, open := app.HeadlessConnection()
		if !open {
			t.Fatalf("the lobby box closed: %s", app.HeadlessMessage())
		}
		peer, _ := other.HeadlessConnection()
		if len(box.Rows) == 1 && slices.Equal(box.Players, players) && (createLive(box) || createLive(peer)) {
			return box
		}
	}
	box, _ := app.HeadlessConnection()
	t.Fatalf("the lobby shows %+v, want the map and players %v", box, players)
	return box
}

// netPlayHero is the first party member the slot owns on mw's map.
func netPlayHero(t *testing.T, mw *mapWorld, slot uint32) sim.Entity {
	t.Helper()
	_, ids := partyOf(mw.mission.state, slot)
	if len(ids) == 0 {
		t.Fatalf("slot %d has no party member", slot)
	}
	e, ok := mw.world.Entity(ids[0])
	if !ok || e.Owner != slot || !e.Alive() {
		t.Fatalf("slot %d's hero %d: %+v %v", slot, ids[0], e, ok)
	}
	return e
}

// Two engines in one process play an installed multiplayer map over TCP on
// the local loopback address: one creates the game with its own character,
// the other joins it with its own, both enter the host's map with the same
// world, each moves its own hero, the other hero moves on both screens with
// its health in full, the digests agree, and a forced divergence ends the
// session on both with the line naming the turn.
func TestReleaseTwoEnginesPlayAnInstalledMapOverTCP(t *testing.T) {
	hostF, joinF := releaseFront(t), releaseFront(t)
	// Two machines start different random sessions; the host's is the one played.
	hostF.SetRandomLaunch(11, true, false)
	joinF.SetRandomLaunch(97, true, false)
	// The profiles differ in auto-healing and formation; each slot takes its
	// own player's choice on both engines.
	for f, o := range map[*FrontEnd][2]int{hostF: {0, 0}, joinF: {2, 2}} {
		f.Options = OptionsStore{Path: filepath.Join(t.TempDir(), "options.txt")}
		if err := f.Options.setGameOption(ui.GameOptionAutoHealing, o[0]); err != nil {
			t.Fatal(err)
		}
		if err := f.Options.setGameOption(ui.GameOptionFormation, o[1]); err != nil {
			t.Fatal(err)
		}
	}
	address := netPlayAddress(t)
	host, join := netPlayCharacter(t, hostF, "Host"), netPlayCharacter(t, joinF, "Guest")

	// Create: Ok, the address, Ok, Create and the first admitted map.
	sessionKey(t, host, "enter")
	if err := host.HeadlessType(address, false); err != nil {
		t.Fatal(err)
	}
	sessionKey(t, host, "enter", "enter")
	var maps []ui.PickerRow
	at := -1
	for deadline := time.Now().Add(10 * time.Second); at < 0 && time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		maps = host.HeadlessRows()
		if at = slices.IndexFunc(maps, func(r ui.PickerRow) bool { return r.Choosable }); at >= 0 {
			break
		}
		if err := host.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	if at < 0 {
		t.Fatalf("no listed map admits the new character: %+v", maps)
	}
	chosenCols := strings.Split(maps[at].Text, "\t")
	if filesOf(hostF.savedGame()).multiplayerMaps.Extras {
		if len(chosenCols) != 3 || chosenCols[0] == "" || !strings.Contains(chosenCols[1], "x") {
			t.Fatalf("host map row %q does not carry name, size and level columns", maps[at].Text)
		}
		if filesOf(hostF.savedGame()).multiplayerMaps.ShowLevel && chosenCols[2] == "" {
			t.Fatalf("second-game host map row %q has empty level column", maps[at].Text)
		}
	} else if len(chosenCols) != 1 || chosenCols[0] == "" {
		t.Fatalf("first-game host map row %q is not the single name column", maps[at].Text)
	}
	for range at {
		sessionKey(t, host, "down")
	}
	sessionKey(t, host, "enter")
	if err := host.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if box, open := host.HeadlessConnection(); !open || !slices.Equal(box.Players, []string{"Host"}) || len(box.Rows) != 1 {
		t.Fatalf("Create opened %+v (%v): %s", box, open, host.HeadlessMessage())
	}

	// Join: Ok, the host's address, Ok, Join.
	sessionKey(t, join, "enter")
	if err := join.HeadlessType(address, false); err != nil {
		t.Fatal(err)
	}
	sessionKey(t, join, "enter")
	if box, _ := join.HeadlessConnection(); len(box.Disabled) < 2 || box.Disabled[1] {
		t.Fatalf("Join is not active with an address: %+v", box)
	}
	if err := join.HeadlessConnectionAnswer(1); err != nil {
		t.Fatal(err)
	}
	players := []string{"Host", "Guest"}
	hostBox := netPlayLobby(t, host, join, players)
	joinBox := netPlayLobby(t, join, host, players)
	if hostBox.Rows[0] != joinBox.Rows[0] || hostBox.Rows[0] != chosenCols[0] {
		t.Fatalf("lobby maps %q and %q, want the host's choice %q", hostBox.Rows[0], joinBox.Rows[0], chosenCols[0])
	}
	if !joinBox.Disabled[2] || hostBox.Disabled[2] {
		t.Fatalf("Create: host disabled %v, joined disabled %v; only the host starts", hostBox.Disabled[2], joinBox.Disabled[2])
	}

	// The host's Create starts both on the same map with the same world.
	if err := host.HeadlessConnectionAnswer(2); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(20 * time.Second); join.Screen() != ui.ScreenMap && time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if err := join.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	if host.Screen() != ui.ScreenMap || join.Screen() != ui.ScreenMap {
		t.Fatalf("screens %v and %v after Create: %s / %s", host.Screen(), join.Screen(), host.HeadlessMessage(), join.HeadlessMessage())
	}
	hostSlot, joinSlot := sessionSeats()[0], sessionSeats()[1]
	mwH, mwJ := hostF.live, joinF.live
	if mwH.localSlot != hostSlot || mwJ.localSlot != joinSlot || mwH.lockstep == nil || mwJ.lockstep == nil {
		t.Fatalf("local slots %d and %d, want %d and %d; schedules %v and %v",
			mwH.localSlot, mwJ.localSlot, hostSlot, joinSlot, mwH.lockstep != nil, mwJ.lockstep != nil)
	}
	if mwH.world.Hash() != mwJ.world.Hash() {
		t.Fatalf("the two engines start different worlds: %#x and %#x", mwH.world.Hash(), mwJ.world.Hash())
	}
	if got := mwH.world.HumanOwners(); !slices.Equal(got, []uint32{hostSlot, joinSlot}) {
		t.Fatalf("human players %v, want %d and %d", got, hostSlot, joinSlot)
	}
	if hostF.Base().Profile.GameOf() == base.GameROM2 {
		_, joinParty := partyOf(mwH.mission.state, joinSlot)
		if len(joinParty) == 0 {
			t.Fatalf("joiner slot %d has no party at start", joinSlot)
		}
		for _, mw := range []*mapWorld{mwH, mwJ} {
			owned := 0
			for _, e := range mw.world.Entities() {
				if e.Owner != joinSlot {
					continue
				}
				owned++
				if !slices.Contains(joinParty, e.ID) {
					t.Fatalf("engine of slot %d: joiner slot %d owns map unit %d (party %v)",
						mw.localSlot, joinSlot, e.ID, joinParty)
				}
			}
			if owned != len(joinParty) {
				t.Fatalf("engine of slot %d: joiner slot %d owns %d units, party holds %d",
					mw.localSlot, joinSlot, owned, len(joinParty))
			}
		}
		for _, mw := range []*mapWorld{mwH, mwJ} {
			ctx := gameMenuContext(mw, false, "")
			var got []uint32
			for _, r := range ctx.Relations {
				got = append(got, r.Slot)
			}
			if !slices.Equal(got, []uint32{hostSlot, joinSlot}) {
				t.Fatalf("engine of slot %d: Diplomacy rows %v, want the players %d and %d",
					mw.localSlot, got, hostSlot, joinSlot)
			}
		}
	}

	// Each player moves his own hero; both screens see both move.
	hostHero, joinHero := netPlayHero(t, mwH, hostSlot), netPlayHero(t, mwJ, joinSlot)
	mwH.enqueue(uint32(hostHero.ID), int(hostHero.X)+3, int(hostHero.Y))
	mwJ.enqueue(uint32(joinHero.ID), int(joinHero.X), int(joinHero.Y)+3)
	const turns = 3 * LockstepHashInterval
	for turn := range turns {
		lockstepTurnWithin(t, mwH, turn)
		lockstepTurnWithin(t, mwJ, turn)
	}
	for _, mw := range []*mapWorld{mwH, mwJ} {
		for slot, want := range map[uint32]struct{ heal, formation int }{hostSlot: {0, 0}, joinSlot: {2, 2}} {
			percent, _ := mw.world.AutoHealing(slot)
			mode, _ := mw.world.CommandFormationMode(slot)
			wantPercent := [...]uint32{100, 50, 0}[want.heal]
			if hostF.Base().Profile.GameOf() == base.GameROM2 {
				wantPercent = 95
			}
			if percent != wantPercent || int(sim.FormationSettingOfMode(mode)) != want.formation {
				t.Fatalf("engine of slot %d: slot %d holds auto-healing %d%% and formation mode %d, want choices %+v",
					mw.localSlot, slot, percent, mode, want)
			}
		}
	}
	if mwH.world.Hash() != mwJ.world.Hash() || mwH.lockstep.hashes.verifiedTurns < 2 || mwJ.lockstep.hashes.verifiedTurns < 2 {
		t.Fatalf("after %d turns: hashes %#x and %#x, verified boundaries %d and %d", turns,
			mwH.world.Hash(), mwJ.world.Hash(), mwH.lockstep.hashes.verifiedTurns, mwJ.lockstep.hashes.verifiedTurns)
	}
	for _, mw := range []*mapWorld{mwH, mwJ} {
		if end, m := mw.lockstep.ended(); end != SessionPlaying {
			t.Fatalf("slot %d ended %d %+v while the worlds agree", mw.localSlot, end, m)
		}
		for _, was := range []sim.Entity{hostHero, joinHero} {
			now, _ := mw.world.Entity(was.ID)
			if now.X == was.X && now.Y == was.Y {
				t.Fatalf("slot %d sees hero %d still at (%d, %d)", mw.localSlot, was.ID, was.X, was.Y)
			}
		}
	}
	// The other hero's health and its maximum are shown in full on each screen.
	for _, pair := range []struct {
		mw    *mapWorld
		other sim.EntityID
	}{{mwH, joinHero.ID}, {mwJ, hostHero.ID}} {
		pair.mw.push()
		e, _ := pair.mw.world.Entity(pair.other)
		d, ok := pair.mw.view.EntityOf(uint32(pair.other))
		if !ok || d.HP != int(e.HP) || d.MaxHP != int(e.MaxHP) || d.MaxHP <= 0 || !d.KnowledgeKnown || d.Knowledge != sim.KnowledgeFull {
			t.Fatalf("slot %d sees the other hero as %+v (ok %v), want health %d of %d at full knowledge",
				pair.mw.localSlot, d, ok, e.HP, e.MaxHP)
		}
	}

	// End quest -> Change Map on the host brings both engines to Select map to
	// play over the same TCP connection: both see the players list with local
	// highlighted, the computer icon on the host's current map row, and chat
	// typed on the joiner; Ok on the host starts the new map on both with equal
	// digests.
	sessionKey(t, host, "escape")
	if err := host.HeadlessGameMenuAction("end"); err != nil {
		t.Fatal(err)
	}
	if endRows := host.HeadlessRows(); len(endRows) != 4 {
		t.Fatalf("End quest menu rows = %d, want 4", len(endRows))
	}
	if err := host.HeadlessGameMenuAction("confirm-end"); err != nil {
		t.Fatal(err)
	}
	var hostMC, joinMC ui.HeadlessMapChoiceState
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		for _, a := range []*ui.App{host, join} {
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
		var hOK, jOK bool
		hostMC, hOK = host.HeadlessMapChoice()
		joinMC, jOK = join.HeadlessMapChoice()
		if hOK && jOK && hostMC.Ready && slices.Equal(hostMC.Players, players) && slices.Equal(joinMC.Players, players) {
			break
		}
	}
	if !hostMC.Ready || !slices.Equal(hostMC.Players, players) || hostMC.LocalPlayer != 0 || !hostMC.Host ||
		!slices.Equal(joinMC.Players, players) || joinMC.LocalPlayer != 1 || joinMC.Host {
		t.Fatalf("Select map to play states host=%+v join=%+v", hostMC, joinMC)
	}
	for name, a := range map[string]*ui.App{"host": host, "join": join} {
		icons := 0
		for _, r := range a.HeadlessRows() {
			if r.Icon != nil {
				icons++
			}
		}
		want := 0
		if filesOf(hostF.savedGame()).multiplayerMaps.Extras {
			want = 1
		}
		if icons != want {
			t.Fatalf("%s Select map to play has %d computer icons, want 1 on the current map row", name, icons)
		}
	}
	hasChat := filesOf(hostF.savedGame()).multiplayerMaps.Extras
	wantChat := "Guest: ready for next"
	if hasChat {
		if err := join.HeadlessType("ready for next", false); err != nil {
			t.Fatal(err)
		}
		sessionKey(t, join, "enter")
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		for _, a := range []*ui.App{host, join} {
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
		hostMC, _ = host.HeadlessMapChoice()
		joinMC, _ = join.HeadlessMapChoice()
		if !hasChat || slices.Contains(hostMC.Chat, wantChat) && slices.Contains(joinMC.Chat, wantChat) {
			break
		}
	}
	if hasChat && (!slices.Contains(hostMC.Chat, wantChat) || !slices.Contains(joinMC.Chat, wantChat)) {
		t.Fatalf("chat after joiner typed: host=%v join=%v, want %q on both", hostMC.Chat, joinMC.Chat, wantChat)
	}
	// The map choice opens on its first row; the players take the same map again.
	if host.HeadlessListSelection() != 0 {
		t.Fatalf("the host's map choice opened on row %d, want the first", host.HeadlessListSelection())
	}
	for deadline := time.Now().Add(10 * time.Second); len(host.HeadlessRows()) <= at && time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if err := host.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	for range at {
		sessionKey(t, host, "down")
	}
	// Ok answers once the joined player holds the chosen map (R2-ENGINE-5995).
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		for _, a := range []*ui.App{host, join} {
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
		if hostMC, _ = host.HeadlessMapChoice(); hostMC.Ready && join.HeadlessListSelection() == at {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the joined player is on row %d, the host ready %v; want row %d and ready", join.HeadlessListSelection(), hostMC.Ready, at)
		}
	}
	sessionKey(t, host, "enter")
	for deadline := time.Now().Add(20 * time.Second); (host.Screen() != ui.ScreenMap || join.Screen() != ui.ScreenMap) && time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		for _, a := range []*ui.App{host, join} {
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if host.Screen() != ui.ScreenMap || join.Screen() != ui.ScreenMap || hostF.live == mwH || joinF.live == mwJ {
		t.Fatalf("after Change Map Ok: screens %v/%v, same world %v/%v", host.Screen(), join.Screen(), hostF.live == mwH, joinF.live == mwJ)
	}
	mwH, mwJ = hostF.live, joinF.live
	if mwH.world.Hash() != mwJ.world.Hash() {
		t.Fatalf("second map started with different hashes: %#x vs %#x", mwH.world.Hash(), mwJ.world.Hash())
	}
	// Both heroes stand idle here. Where the map sets monsters beside the start,
	// an idle hero strikes the nearest and may fall to the rest; both engines
	// hold one world through that fight.
	netPlayHero(t, mwH, hostSlot)
	joinHero = netPlayHero(t, mwJ, joinSlot)
	for turn := range turns {
		lockstepTurnWithin(t, mwH, turn)
		lockstepTurnWithin(t, mwJ, turn)
	}
	if mwH.world.Hash() != mwJ.world.Hash() || mwH.lockstep.hashes.verifiedTurns < 2 || mwJ.lockstep.hashes.verifiedTurns < 2 {
		t.Fatalf("second map after %d turns: hashes %#x and %#x, verified %d and %d", turns,
			mwH.world.Hash(), mwJ.world.Hash(), mwH.lockstep.hashes.verifiedTurns, mwJ.lockstep.hashes.verifiedTurns)
	}

	// A forced divergence of the joined world ends the session on both at the
	// next digest boundary, with the line naming the turn; the notice's
	// answer shows the character list with that line.
	sim.Step(mwJ.world, []sim.Command{sim.MoveTo(joinHero.ID, sim.CellPoint{X: joinHero.X + 1, Y: joinHero.Y + 6})})
	next := mwH.lockstep.nextTurn
	boundary := (next/LockstepHashInterval + 1) * LockstepHashInterval
	for turn := next; turn < boundary; turn++ {
		lockstepTurnWithin(t, mwH, int(turn))
		lockstepTurnWithin(t, mwJ, int(turn))
	}
	for _, c := range []struct {
		app *ui.App
		mw  *mapWorld
	}{{host, mwH}, {join, mwJ}} {
		end, m := lockstepEndWithin(t, c.mw)
		if end != SessionDesync || m.Turn != boundary {
			t.Fatalf("slot %d ended %d at %+v, want SessionDesync at turn %d", c.mw.localSlot, end, m, boundary)
		}
		if err := c.app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
		if !c.app.HeadlessNoticeOpen() {
			t.Fatalf("slot %d shows no notice after the session ended", c.mw.localSlot)
		}
		sessionKey(t, c.app, "enter")
		if !c.app.CharacterList() || !strings.Contains(c.app.HeadlessMessage(), strconv.FormatUint(boundary, 10)) {
			t.Fatalf("slot %d left the ended session to %v with %q", c.mw.localSlot, c.app.Screen(), c.app.HeadlessMessage())
		}
	}
}
