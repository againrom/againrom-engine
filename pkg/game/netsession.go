package game

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"againrom/pkg/mapload"
	"againrom/pkg/namefold"
	"againrom/pkg/random"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// sessionSeat is the first roster number a human takes on a multiplayer map in
// either game, alone or not: registration starts at 16 for him, and the map's
// own Players have 1 to 15 (ALM-410, R2-ENGINE-2070, R2-ASSET-238). So no unit,
// structure or group the map places for a Player of its own is his (DIV-5509).
const sessionSeat = 16

// netJoinWait bounds the dial of a join and the wait for the host's first
// answer (R2-ENGINE-5991).
const netJoinWait = 15 * time.Second

// sessionSeats are the host's and the joined player's roster numbers; a player
// alone on the map has the host's.
func sessionSeats() [2]uint32 { return [2]uint32{sessionSeat, sessionSeat + 1} }

// netSeat is a network map session's part of the session start: the local
// slot, both players' seats, parties and what they bring (the host's first),
// the random session both worlds start from, the transport, and the live map
// once the schedule is attached.
type netSeat struct {
	local   uint32
	seats   [2]uint32 // the host's and joined player's roster numbers
	parties [2][]mapload.PartyMember
	brought [2]seatRecord
	// launch are the host's launch options, both worlds' own.
	launch    launchOptions
	random    random.Session
	transport *netTransport
	live      *mapWorld
	// Change Map reuses the transport at gen+1 over the same peer and file.
	f         *FrontEnd
	file      sessionFile
	source    string
	host      bool
	hostID    uint64
	gen       uint32
	peerName  string
	finishMap func(*Mission) string
	retry     bool
	// rules are the session's as the founder read them, the host's alone;
	// mapTicks is the map's time on both peers.
	rules    sessionRules
	mapTicks uint64
	// door takes players into the host's running map, guest is the one at it and
	// self what the host tells him. entrant is the start of the last who entered.
	door     *netDoor
	guest    *netGuest
	self     SessionStart
	entrant  *SessionStart
	departed map[uint64]sessionCarry // One record per guest on the map.
	level    uint32
	// sent is the host's running map as it goes to another player.
	sent sentMap
	// joined is the running map the local player enters, nil at a map's start.
	joined *runningMap
}

// players is how many of the seats the map started with: a host may start
// alone.
func (n *netSeat) players() int {
	if len(n.parties[1]) == 0 {
		return 1
	}
	return len(n.seats)
}

// runningMap is the running map the local player enters, if he does.
func (n *netSeat) runningMap() *runningMap {
	if n == nil {
		return nil
	}
	return n.joined
}

// seatRecords are the players of the map with what they bring, the host first.
func (n *netSeat) seatRecords() []seatRecord {
	seats := slices.Clone(n.brought[:n.players()])
	for i := range seats {
		seats[i].slot = n.seats[i]
	}
	return seats
}

// randomSession is the session both peers start from; nil for a
// single-player session.
func (n *netSeat) randomSession() *random.Session {
	if n == nil {
		return nil
	}
	rs := n.random
	return &rs
}

// hostLaunch are the host's launch options; nil for a single-player session.
func (n *netSeat) hostLaunch() *launchOptions {
	if n == nil {
		return nil
	}
	o := n.launch
	return &o
}

// startParty is the party both worlds are built with, the host's members
// first under the host's seat and the second player's under the joined seat.
func (n *netSeat) startParty() []mapload.PartyMember {
	return append(seatedParty(n.parties[0], n.seats[0]), seatedParty(n.parties[1], n.seats[1])...)
}

// seatedParty is a copy of party with every member under seat.
func seatedParty(party []mapload.PartyMember, seat uint32) []mapload.PartyMember {
	out := mapload.CloneParty(party)
	for i := range out {
		out[i].Owner = seat
	}
	return out
}

// attach binds the opened map to the turn schedule over the transport and
// selects the local player's hero and inventory.
func (n *netSeat) attach(mw *mapWorld, profile *PersistenceContext) error {
	if mw == nil {
		return fmt.Errorf("no map to play over the network")
	}
	if err := n.attachTurns(mw); err != nil {
		return err
	}
	mw.lockstep.mapTicks = n.mapTicks
	mw.lockstep.countdown = n.f != nil && n.f.Base().Profile.SessionRounds
	n.live = mw
	if mw.view != nil {
		if n.transport != nil && mw.lockstep.localSlot != mw.lockstep.host {
			mw.view.SetNetTraffic(n.transport.trafficRates)
		}
		mw.view.SetNetChangeMap(func(initiate bool) (ui.NetGame, string, error) {
			return n.changeMap(mw, initiate)
		})
		mw.view.SetNetPoll(func() {
			if n.retry {
				return
			}
			n.pollDoor(mw)
			mw.pollSession(func(gen uint32) bool { return n.transport != nil && n.transport.startAfter(gen) })
		})
	}
	if err := seatWorldCarriers(turnSeat, carrierSeat{r: seatsRequest(n.seatRecords()),
		ms: mw.mission.state, mw: mw, profile: profile}); err != nil {
		return err
	}
	if n.joined != nil {
		if err := n.follow(mw); err != nil {
			return err
		}
	}
	if ms := mw.mission.state; ms != nil && mw.view != nil {
		if _, ids := partyOf(ms, n.local); len(ids) > 0 {
			mw.view.SelectUnit(uint32(ids[0]))
			mw.switchInventorySubject(uint32(ids[0]))
			mw.push()
		}
	}
	return nil
}

// attachTurns gives mw its turn schedule: from turn 0 at a map's start, over a
// loopback for a host who is alone, or the host's own turns for a player who
// enters a running map.
func (n *netSeat) attachTurns(mw *mapWorld) error {
	switch {
	case n.joined != nil:
		s, err := emptyTurnSchedule(n.local, n.seats[:], n.transport, n.gen)
		if err != nil {
			return err
		}
		s.entering = n.local
		mw.bindLockstep(s)
		return nil
	case n.transport == nil:
		return mw.attachLockstep(n.local, NewLoopbackTransport(n.seats[:1]).Endpoint(n.local), n.gen)
	}
	return mw.attachLockstep(n.local, n.transport, n.gen)
}

// ended is the message naming why the session ended, empty while it runs.
func (n *netSeat) ended() string {
	if n == nil || n.live == nil || n.live.lockstep == nil || n.live.lockstep.end == SessionPlaying {
		return ""
	}
	if n.live.view == nil {
		return ""
	}
	return sessionEndLine(n.live.view.Words().Engine, n.live.lockstep)
}

// changeMap leaves the running map for Select map to play over the same
// connection, writing the local character first so both peers see its
// updated file and level bounds. After the map's time the host's game
// starts the rotation's next map by itself.
func (n *netSeat) changeMap(mw *mapWorld, initiate bool) (ui.NetGame, string, error) {
	if n == nil || n.f == nil || n.transport == nil && n.door == nil {
		return nil, "", nil
	}
	if initiate && !n.retry {
		mw.changeMapLockstep()
	}
	if n.finishMap != nil && mw.mission != nil {
		if line := n.finishMap(mw.mission.state); line != "" {
			n.retry = true
			return nil, n.file.name, ui.CharacterWriteFailure(line)
		}
		n.retry = false
	}
	// A host whose player left goes on alone, and the door stays open.
	t := n.transport
	if t != nil && n.host && mw.lockstep != nil && mw.lockstep.alone() {
		_ = t.Close()
		t = nil
	}
	if n.guest != nil {
		turnAway(n.guest.t, n.gen, n.local, SessionOver)
	}
	door := n.door
	n.transport, n.live, n.door, n.guest = nil, nil, nil, nil
	g, err := n.f.newNetGame(n.file, n.host)
	if err != nil {
		door.close()
		if t != nil {
			_ = t.Close()
		}
		return nil, n.file.name, err
	}
	g.netDoor = door
	g.gen = n.gen + 1
	g.self.Gen = g.gen
	g.currentMap = n.source
	if n.host {
		g.self.Identity = n.hostID
		g.setMap(n.source)
		g.rules = n.rules
		if mw.lockstep != nil && mw.lockstep.timeOver {
			g.next = g.rules.next()
		}
	}
	if t != nil {
		g.kept, g.peerName = true, n.peerName
		if s := mw.lockstep; n.host && s != nil && s.entering != 0 && s.enterTurn == 0 {
			// He may be in the connect window still, where he tells his start
			// once: the host goes by it, and he has the next map sent or not.
			g.peer = n.entrant
			t.dropParts()
		}
		g.connected(t)
	}
	return g, n.file.name, nil
}

// leave is the local player's leave of a running session.
func (n *netSeat) leave() {
	if n == nil {
		return
	}
	n.shutDoor(SessionOver)
	if n.live != nil {
		n.live.leaveLockstep()
	} else if n.transport != nil {
		_ = n.transport.Close()
	}
}

// netGame is a network game before its map is entered: the character file,
// what this peer tells the other, and the other's answer. The host's door takes
// one peer; the joined peer dials the host.
type netGame struct {
	*netDoor
	f          *FrontEnd
	file       sessionFile
	self       SessionStart
	sent       sentMap // the host's map as it goes to the other player
	host       bool
	gen        uint32
	currentMap string
	peerName   string
	chat       []chatLine
	dialed     chan netDial
	t          *netTransport
	peer       *SessionStart
	open       ui.MapOpener
	refused    string
	// said is why the last player at the host's window went.
	said string
	// rules are the host's session rules; next is the map the host's game
	// starts by itself once the other player answers.
	rules sessionRules
	next  string
	// kept is a connection that played a map before.
	kept bool
	// held is the map the joined player told the host he has, fetch the one he
	// is being sent, world a running map's state; answerBy is when who says
	// nothing is given up.
	held         NetMapFile
	fetch, world *mapFetch
	answerBy     time.Time
}

// canStart reports a host with everyone the next map waits for: the player who
// joined, or nobody.
func (g *netGame) canStart() bool {
	return g.host && (g.t == nil || g.peer != nil && g.peerHolds()) && g.open == nil && g.refused == ""
}

type netDial struct {
	t   *netTransport
	err error
}

// netIdentity binds the guest and the host of his last write to the character file.
// Both forms share the same stem. A zero host means unknown.
func (f *FrontEnd) netIdentity(file sessionFile, doc []byte, id, host uint64) (uint64, uint64) {
	options := f.Options
	stem := strings.TrimSuffix(file.name, filepath.Ext(file.name))
	key := fmt.Sprintf("NetCharacter.%x", sha256.Sum256([]byte(file.row.dir+"/"+stem)))
	sum := fmt.Sprintf("%x", sha256.Sum256(doc))
	if id == 0 {
		value := file.identities[key]
		if value == "" && options.Path != "" {
			value, _ = options.readText(key)
		}
		word, rest, _ := strings.Cut(value, " ")
		held, last, _ := strings.Cut(rest, " ")
		if known, err := strconv.ParseUint(word, 16, 64); err == nil && known != 0 && held == sum {
			if origin, err := strconv.ParseUint(last, 16, 64); err == nil {
				return known, origin
			}
			return known, 0
		}
		// Two guests may play with one fixed seed, so it gives no identity.
		fresh := sha256.Sum256(fmt.Appendf(nil, "%d %s %s", clockSessionSeed(), key, sum))
		id = max(1, binary.BigEndian.Uint64(fresh[:]))
	}
	value := fmt.Sprintf("%x %s %x", id, sum, host)
	if file.identities != nil {
		file.identities[key] = value
	}
	if options.Path != "" {
		_ = options.setText(key, value)
	}
	return id, host
}

const netProtocol = "/7"

// newNetGame reads the character file a network game tells the other peer.
func (f *FrontEnd) newNetGame(file sessionFile, host bool) (*netGame, error) {
	c, err := f.enteringCharacter(file)
	if err != nil {
		return nil, err
	}
	if err := checkNetCharacter(c.doc); err != nil {
		return nil, err
	}
	var opts netOptions
	values, present, err := f.entryOptions()
	if err != nil {
		return nil, err
	}
	opts.Values, opts.Present = values, present
	self := SessionStart{Game: f.Base().Profile.ID, Build: f.runtime.build + netProtocol, Mods: f.modDigest(), Name: asciiLabel([]byte(c.result.Name), f.textSelector()), Character: c.doc,
		Options: opts, Launch: f.runtime.launchOptions()}
	if f.Table != nil {
		self.Data = f.Table.Installed
	}
	if !host {
		self.Identity, self.LastHost = f.netIdentity(file, c.doc, 0, 0)
	}
	return &netGame{f: f, file: file, self: self, host: host}, nil
}

// hostGame opens a network game of the character on the map at source and
// takes the second player at address, before the map or while it runs.
func (f *FrontEnd) hostGame(file sessionFile, source, address string) (ui.NetGame, error) {
	// The character must be able to enter the map before anyone joins.
	s, err := f.newMapSession(file, source)
	if err != nil {
		return nil, err
	}
	s.releaseLock()
	g, err := f.newNetGame(file, true)
	if err != nil {
		return nil, err
	}
	g.self.Identity = max(1, clockSessionSeed())
	if !g.setMap(source) {
		g.refused = g.said
		return g, nil
	}
	g.currentMap = source
	g.rules = f.Archives.sessionRules(f.files().sessionConfig)
	if g.netDoor, err = openDoor(address); err != nil {
		return nil, err
	}
	return g, nil
}

// joinGame joins the network game hosted at address with the character.
func (f *FrontEnd) joinGame(file sessionFile, address string) (ui.NetGame, error) {
	g, err := f.newNetGame(file, false)
	if err != nil {
		return nil, err
	}
	dialed := make(chan netDial, 1)
	g.dialed = dialed
	go func() {
		t, err := joinNet(address, netJoinWait)
		dialed <- netDial{t: t, err: err}
	}()
	return g, nil
}

// Lobby polls the connection and answers the game as the box shows it.
func (g *netGame) Lobby() ui.NetLobby {
	g.poll()
	l := ui.NetLobby{
		Open:       g.open,
		Refused:    g.refused,
		Said:       g.said,
		CurrentMap: g.currentMap,
		Chat:       g.chatText(),
		Host:       g.host,
		Fetch:      g.fetchLine(),
	}
	peerName := g.otherName()
	names := []string{g.self.Name}
	if peerName != "" {
		if g.host {
			names = append(names, peerName)
			l.LocalSlot = 0
		} else {
			names = []string{peerName, g.self.Name}
			l.LocalSlot = 1
		}
	}
	l.Players = names
	selected := g.currentMap
	if g.host {
		selected = g.self.Map
	} else if g.peer != nil && g.peer.Map != "" {
		selected = g.peer.Map
		l.Choosing = g.gen != 0 && !g.peer.Running
	}
	l.Selected = selected
	if selected != "" {
		l.Map = g.f.netMapTitle(selected, g.file.lent)
	}
	l.Ready = g.canStart()
	l.Waiting = g.host && !l.Ready
	return l
}

// otherName is the other player's name, empty before his start came.
func (g *netGame) otherName() string {
	if g.peer != nil {
		return g.peer.Name
	}
	return g.peerName
}

// chatText is the chat as the window shows it, each line after its sender.
func (g *netGame) chatText() []string {
	var out []string
	for _, line := range g.chat {
		name := cmp.Or(line.name, g.otherName())
		if line.from == g.slot() {
			name = g.self.Name
		}
		if name != "" {
			line.text = name + ": " + line.text
		}
		out = append(out, line.text)
	}
	return out
}

func (g *netGame) appendChat(line chatLine) {
	if len(g.chat) >= netChatHistoryLimit {
		g.chat = append(g.chat[1:], line)
	} else {
		g.chat = append(g.chat, line)
	}
}

func (g *netGame) poll() {
	if g.refused != "" || g.open != nil {
		return
	}
	if t := g.take(); t != nil {
		if g.t != nil {
			turnAway(t, g.gen, g.slot(), SessionFull)
		} else {
			g.connected(t)
		}
	}
	if g.t == nil {
		select {
		case d := <-g.dialed:
			g.dialed = nil
			if d.err != nil {
				g.refuse(fmt.Sprintf(g.f.Words.Engine.Text("connect.unreachable"), d.err))
				return
			}
			g.connected(d.t)
		default:
		}
		if g.t == nil {
			g.startNext()
			return
		}
	}
	lost := g.t.Err() != nil // read first: all that came before it is queued
	for _, line := range drainChats(g.t, g.slot(), g.gen, true) {
		g.appendChat(line)
	}
	if end := g.t.takePeerEnd(g.gen, g.slot()); end != SessionPlaying {
		g.part(g.endLine(end))
		return
	}
	if g.t.overrun() {
		g.refuse(g.endLine(SessionRefused))
		return
	}
	for _, p := range g.t.takeStarts() {
		st := *p.Start
		if g.kept && st.Gen < g.gen {
			continue
		}
		if !g.host && !g.kept {
			// He counts the maps as the host does, who may have played some.
			g.gen, g.self.Gen = st.Gen, st.Gen
		}
		if line := g.unlike(st); line != "" {
			g.part(line)
			return
		}
		// The records of an extended character are the mod set's own.
		if _, err := g.f.decodeCharacter(g.file.row, st.Character); errors.Is(err, ErrModMark) {
			g.part(err.Error())
			return
		}
		if g.refuseComputerName(st.Name) {
			return
		}
		g.peer = &st
		g.peerName = st.Name
		if !st.Running {
			g.world = nil // that map is over; this start names the next one
		}
		g.t.fetch(!g.host && st.Running)
		if !g.host && st.Begin {
			g.begin(st.Random, nil)
			return
		}
		if !g.host && st.Map != "" {
			if g.wantMap(st.Map, st.MapSum, st.Choice); g.refused != "" {
				return
			}
		}
	}
	for _, p := range g.t.takeFiles() {
		if g.takeFile(*p.File); g.t == nil || g.refused != "" || g.open != nil {
			return
		}
	}
	if g.peer == nil && !g.answerBy.IsZero() && time.Now().After(g.answerBy) {
		if !g.host {
			g.refuse(fmt.Sprintf(g.f.Words.Engine.Text("connect.unreachable"), netJoinWait))
			return
		}
		lost = true
	}
	if lost {
		line := g.endLine(SessionLost)
		if g.host && g.peer == nil && !g.kept {
			line = "" // he never said who he is
		}
		g.part(line)
		return
	}
	g.startNext()
}

// startNext starts the rotation's next map without a hand once the other
// player is back at the map choice. A map the choice does not list, or lists
// outside the characters' level bounds, leaves the choice to the host.
func (g *netGame) startNext() {
	if g.next == "" || !g.canStart() {
		return
	}
	name := g.next
	g.next = ""
	for _, it := range g.Maps() {
		if it.Row.Choosable && namefold.HostEqual(it.Source, name) {
			g.StartMap(it.Source)
			return
		}
	}
}

func (g *netGame) connected(t *netTransport) {
	g.t, g.said, g.answerBy = t, "", time.Time{}
	if !g.kept {
		g.answerBy = time.Now().Add(netJoinWait)
		if g.host {
			g.answerBy = time.Now().Add(netGuestWait)
		}
	}
	if err := t.offer(TurnPacket{Player: g.slot(), Start: &g.self}); err != nil {
		t.fail(err) // the poll reads a waiting refusal first
	}
}

func (g *netGame) slot() uint32 {
	if g.host {
		return sessionSeats()[0]
	}
	return sessionSeats()[1]
}

func (g *netGame) unlike(st SessionStart) string { return g.self.unlike(st, g.f.Words.Engine) }

// unlike names the first difference in game and language, program, mods or
// game files, then checks for the same character name (R2-SESSION-1092).
// It returns an empty string when these checks pass.
func (own SessionStart) unlike(st SessionStart, words interface{ Text(string) string }) string {
	switch {
	case st.Game != own.Game: // DIV-8075
		return words.Text("connect.othergame")
	case st.Build != own.Build:
		return fmt.Sprintf(words.Text("connect.otherbuild"), cmp.Or(own.Build, "?"), cmp.Or(st.Build, "?"))
	case st.Mods != own.Mods:
		return words.Text("connect.othermods")
	case st.Data != own.Data: // DIV-8076
		return fmt.Sprintf(words.Text("connect.otherdata"), differentFiles(own.Data, st.Data))
	case st.Name != "" && st.Name == own.Name:
		return words.Text("connect.samename")
	}
	return ""
}

func differentFiles(a, b mapload.RuleDigest) string {
	var parts []string
	type file struct {
		name string
		a, b uint64
	}
	group := func(archive string, files ...file) {
		var names []string
		for _, file := range files {
			if file.a != file.b {
				names = append(names, file.name)
			}
		}
		if len(names) != 0 {
			parts = append(parts, archive+" ("+strings.Join(names, ", ")+")")
		}
	}
	group("world.res", file{"data.bin", a.DataBin, b.DataBin}, file{"map.reg", a.Map, b.Map},
		file{"ai.reg", a.Guard, b.Guard}, file{"itemname.pkt", a.Items, b.Items})
	group("scenario.res", file{"npc.reg", a.NPC, b.NPC})
	group("main.res", file{"heropicture.txt", a.Bodies, b.Bodies})
	group("graphics.res", file{"projectiles.reg", a.Projectiles, b.Projectiles}, file{"units.reg", a.Units, b.Units})
	return strings.Join(parts, ", ")
}

// modDigest names the active mods that change the World, with their files,
// versions, settings and order.
func (f *FrontEnd) modDigest() string {
	if f.Table == nil {
		return ""
	}
	return f.Table.Mods.Set.Marked().Digest()
}

// endLine names the guest when the host reads a level refusal.
func (g *netGame) endLine(end SessionEnd) string {
	if g.host {
		switch end {
		case SessionTooStrong:
			return g.f.Words.Engine.Text("mapchoice.otherstrong")
		case SessionTooWeak:
			return g.f.Words.Engine.Text("mapchoice.otherweak")
		}
	}
	return sessionEndLine(g.f.Words.Engine, &turnSchedule{end: end})
}

// part ends the game with the other player for the reason line. The host's own
// goes on with a free place, and his window shows the line; the joined player's
// is over (DIV-7357).
func (g *netGame) part(line string) {
	if !g.host {
		g.refuse(line)
		return
	}
	if g.t != nil {
		_ = g.t.Close()
	}
	for i := range g.chat {
		if l := &g.chat[i]; l.from != g.slot() {
			l.name = cmp.Or(l.name, g.otherName())
		}
	}
	g.said, g.t, g.peer, g.peerName, g.held, g.kept = line, nil, nil, "", NetMapFile{}, false
}

func (g *netGame) refuse(line string) {
	g.refused = line
	g.Close()
}

func (s sentMap) reserves(name string) bool {
	return name != "" && slices.Contains(s.computers, name)
}

func (g *netGame) refuseComputerName(name string) bool {
	if !g.host || !g.sent.reserves(name) {
		return false
	}
	_ = g.t.Send(TurnPacket{Gen: g.gen, Player: g.slot(), End: SessionNameTaken})
	g.part(g.endLine(SessionNameTaken))
	return true
}

// SelectMap publishes the host's highlighted map in Select map to play.
func (g *netGame) SelectMap(source string) {
	if !g.host || g.open != nil || g.refused != "" || source == "" {
		return
	}
	if g.said != "" && g.said == g.endLine(SessionNameTaken) {
		g.said = ""
	}
	if source == g.self.Map || !g.setMap(source) {
		return
	}
	if g.t != nil {
		st := g.self
		st.Gen, st.Begin = g.gen, false
		if err := g.t.offer(TurnPacket{Player: g.slot(), Start: &st}); err != nil {
			g.part(g.endLine(SessionLost))
		}
	}
}

// StartMap starts the chosen map on both engines from Select map to play, a
// map the joined player still lacks once he has it.
func (g *netGame) StartMap(source string) {
	if source == "" || !g.host {
		return
	}
	connected := g.t != nil
	g.SelectMap(source)
	if g.self.Map != source || connected && g.t == nil || g.peer != nil && g.refuseComputerName(g.peer.Name) {
		return
	}
	if !g.canStart() {
		g.next = source
		return
	}
	g.Start()
}

// SendChat appends text to the local chat and sends it over the transport.
func (g *netGame) SendChat(text string) {
	text = strings.TrimSpace(text)
	// A # line is a command and is not relayed (R2-ENGINE-6112).
	if text == "" || text[0] == '#' || g.open != nil || g.refused != "" {
		return
	}
	line := newChatLine(g.slot(), text)
	g.appendChat(line)
	if g.t != nil {
		if err := sendChat(g.t, line, g.self.Name, g.gen, true); err != nil {
			g.part(g.endLine(SessionLost))
		}
	}
}

func (g *netGame) mapBounds() levelBounds {
	bounds := levelBounds{}
	if c, err := g.f.decodeCharacter(g.file.row, g.self.Character); err == nil {
		bounds = g.f.levelBounds(c)
	}
	if g.peer != nil && len(g.peer.Character) > 0 {
		if c, err := g.f.decodeCharacter(g.file.row, g.peer.Character); err == nil {
			bounds = intersectLevelBounds(bounds, g.f.levelBounds(c))
		}
	}
	return bounds
}

// Maps returns the complete multiplayer map choice rows bounded by both joined
// characters' level bounds.
func (g *netGame) Maps() []ui.MapChoiceItem {
	items, _ := g.f.MultiplayerMapChoice(g.mapBounds())
	return items
}

// MapsFeed opens a streaming feed of multiplayer map choice rows bounded by
// both joined characters' level bounds.
func (g *netGame) MapsFeed() ui.MapChoiceFeed {
	return g.f.multiplayerMapFeed(g.mapBounds(), g.file.store)
}

// Start sends the host's begin with the random session both worlds start
// from and enters the map.
func (g *netGame) Start() {
	if !g.canStart() {
		return
	}
	g.self.Rules = g.rules.play(g.self.Map)
	rs := g.f.randomService().Fresh(clockSessionSeed())
	g.begin(rs, nil)
}

// begin builds the session this peer enters: the map the host chose, the
// local character from its file, the other's from the bytes it sent, and the
// running map m, if the host plays already.
func (g *netGame) begin(rs random.Session, m *runningMap) {
	source := g.self.Map
	if !g.host {
		source = g.peer.Map
	}
	open, err := g.sessionOpener(source, rs, m)
	if err != nil {
		g.refuseMap(source, err)
		return
	}
	g.open = open
}

// joinRefusalEnd maps level errors to their network reasons.
func joinRefusalEnd(err error) SessionEnd {
	if refusal, ok := err.(joinRefusal); ok {
		switch refusal.kind {
		case joinTooStrong:
			return SessionTooStrong
		case joinTooWeak:
			return SessionTooWeak
		}
	}
	return SessionRefused
}

// refuseMap reports only a missing map to the peer.
func (g *netGame) refuseMap(source string, err error) {
	if !errors.Is(err, errNoSessionMap) || g.t == nil {
		g.refuse(err.Error())
		return
	}
	_ = g.t.Send(TurnPacket{Gen: g.gen, Player: g.slot(), End: SessionNoMap})
	g.refuse(fmt.Sprintf(g.f.Words.Engine.Text("connect.nomap"), source))
}

// Close ends a game that has not started: the door, a dial still under way,
// and the connection. A connection that already failed or was refused is closed
// without a leave frame.
func (g *netGame) Close() {
	if g.open != nil {
		return
	}
	g.netDoor.close()
	g.netDoor = nil
	if g.t != nil {
		if g.refused == "" && g.t.Err() == nil {
			_ = g.t.Send(TurnPacket{Gen: g.gen, Player: g.slot(), End: SessionLeft})
		}
		_ = g.t.Close()
		g.t = nil
	} else if g.dialed != nil {
		dialed := g.dialed
		go func() {
			if d := <-dialed; d.t != nil {
				_ = d.t.Close()
			}
		}()
	}
	g.dialed = nil
}

// sessionOpener opens the map of a network session. Both parties are built from
// the character bytes the peers exchanged, so both worlds start from the same
// bytes; the local file is the one the session writes back. The map plays by
// the rules of the host's start, whatever the joined peer's own config says.
func (g *netGame) sessionOpener(source string, rs random.Session, m *runningMap) (ui.MapOpener, error) {
	f := g.f
	file := g.file
	file.skipLevel = m != nil && m.Returning
	s, err := f.newMapSession(file, source)
	if err != nil {
		return nil, err
	}
	if err := f.checkCharacterDocument(s.character.doc, g.self.Character); err != nil {
		s.releaseLock()
		return nil, err
	}
	n := &netSeat{
		local: g.slot(), seats: sessionSeats(), random: rs, transport: g.t,
		f: f, file: g.file, source: source, host: g.host, gen: g.gen, rules: g.rules, joined: m, self: g.self,
	}
	starts := []SessionStart{g.self}
	if g.peer != nil {
		n.peerName = g.peer.Name
		if starts = append(starts, *g.peer); !g.host {
			slices.Reverse(starts)
		}
	}
	for i, st := range starts {
		if err := n.seatPlayer(i, st, playerEntry{}); err != nil {
			s.releaseLock()
			return nil, err
		}
	}
	n.hostID = starts[0].Identity
	s.rules, n.launch, n.mapTicks = starts[0].Rules, starts[0].Launch, starts[0].Rules.MapTicks
	if g.host {
		n.door, n.sent, n.entrant = g.netDoor, g.sent, g.peer
		n.level = f.files().multiplayerMaps.mapLevel(s.entry.Word74)
		n.self.Gen, n.self.Running = g.gen, true
	}
	s.net = n
	open, err := f.sessionOpener(s)
	if err == nil && open != nil && g.host && g.t != nil {
		st := g.self
		st.Gen, st.Begin, st.Random = g.gen, true, rs
		if err := g.t.Send(TurnPacket{Player: g.slot(), Start: &st}); err != nil {
			s.releaseLock()
			g.part(g.endLine(SessionLost))
			return nil, nil
		}
	}
	return open, err
}

type playerEntry struct {
	returning bool
	replace   *sim.Entity
	gone      []sim.EntityID
}

func (n *netSeat) changedAtAnotherHost(st SessionStart, last []byte) bool {
	return st.LastHost != 0 && st.LastHost != n.hostID && !bytes.Equal(last, st.Character)
}

func (n *netSeat) seatPlayer(i int, st SessionStart, entry playerEntry) error {
	// The host seats itself first, a guest second. A peer's file name is not
	// known here: its character's name stands for it.
	name := n.file.name
	if own := n.host == (i == 0); !own {
		name = st.Name
	}
	c, err := n.f.decodeCharacter(n.file.row, st.Character)
	if err != nil {
		return n.f.characterFileFailure(name, err)
	}
	if err := n.f.refuseCharacter(c); err != nil {
		return n.f.characterFileFailure(name, err)
	}
	if entry.returning {
		if st.Name != asciiLabel([]byte(c.result.Name), n.f.textSelector()) {
			return fmt.Errorf("the character name differs")
		}
		if entry.replace == nil {
			return nil
		}
	} else if n.live != nil {
		if err := n.f.refuseLevel(n.f.levelBounds(c), n.level); err != nil {
			return err
		}
		if kept, ok := n.departed[st.Identity]; ok && !n.changedAtAnotherHost(st, kept.doc) {
			n.parties[i], n.brought[i] = mapload.CloneParty(kept.party), kept.seatRecord
			n.brought[i].asked, n.brought[i].options = c.asked, st.Options
			return nil
		}
	}
	party := n.f.storedParty(c)
	if len(party) == 0 {
		return fmt.Errorf("no party for the stored character")
	}
	n.parties[i], n.brought[i] = party, c.brings()
	n.brought[i].options = st.Options
	return nil
}

// netMapTitle is the map choice row's name column for source, as both peers'
// installs list it or as the sent map lent names it; the source itself where
// no row lists it.
func (f *FrontEnd) netMapTitle(source string, lent *MapEntry) string {
	items, _ := f.MultiplayerMapChoice(levelBounds{})
	if lent != nil && lent.Source == source {
		items = f.multiplayerItems([]MapEntry{*lent}, levelBounds{})
	}
	if i := slices.IndexFunc(items, func(it ui.MapChoiceItem) bool { return it.Source == source }); i >= 0 {
		name, _, _ := strings.Cut(items[i].Row.Text, "\t")
		return name
	}
	return source
}

// partyOf is the members of the session's party the slot owns, with their
// entities; a party no second player shares is the slot's whole.
func partyOf(ms *Mission, slot uint32) ([]mapload.PartyMember, []sim.EntityID) {
	return ownedParty(ms.Party, ms.Start.IDs, slot)
}

// ownedParty is partyOf over a party and its entities.
func ownedParty(all []mapload.PartyMember, allIDs []sim.EntityID, slot uint32) ([]mapload.PartyMember, []sim.EntityID) {
	if !slices.ContainsFunc(all, func(p mapload.PartyMember) bool { return p.Owner != 0 }) {
		return all, allIDs
	}
	var party []mapload.PartyMember
	var ids []sim.EntityID
	for i, p := range all {
		if i < len(allIDs) && mapload.MemberOwner(p) == slot {
			party, ids = append(party, p), append(ids, allIDs[i])
		}
	}
	return party, ids
}

// localParty is the members of the mission's party this window's player owns,
// with their entities.
func (mw *mapWorld) localParty() ([]mapload.PartyMember, []sim.EntityID) {
	if mw == nil || mw.mission == nil {
		return nil, nil
	}
	return ownedParty(mw.mission.party, mw.mission.ids, mw.localSlot)
}
