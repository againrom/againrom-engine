package game

import (
	"fmt"
	"net"
	"slices"
	"time"

	"againrom/pkg/mapload"
	"againrom/pkg/random"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// netSecondSlot is the roster slot the joined player's party takes; the
// host's takes the single-player slot.
const netSecondSlot = 2

// netJoinWait bounds the dial of a join.
const netJoinWait = 10 * time.Second

// netSeat is a network map session's part of the session start: the local
// slot, both players' parties and purses (the host's first), the random
// session both worlds start from, the transport, and the live map once the
// schedule is attached.
type netSeat struct {
	local   uint32
	parties [2][]mapload.PartyMember
	purses  [2]uint32
	// options are the players' stored game options, the local player's
	// first; smoothRegen is the host's launch option, both worlds' own.
	options     [2]netOptions
	smoothRegen bool
	random      random.Session
	transport   *netTransport
	live        *mapWorld
}

// others is the second player's seat; none for a single-player session.
func (n *netSeat) others() []otherSeat {
	if n == nil {
		return nil
	}
	return []otherSeat{{slot: netSecondSlot, purse: n.purses[1]}}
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

// hostSmoothRegen is the host's launch option; nil for a single-player
// session.
func (n *netSeat) hostSmoothRegen() *bool {
	if n == nil {
		return nil
	}
	on := n.smoothRegen
	return &on
}

// startParty is the party both worlds are built with, the host's members
// first and the second player's under its slot, and the host's purse.
func (n *netSeat) startParty() ([]mapload.PartyMember, uint32) {
	party := mapload.CloneParty(n.parties[0])
	for _, p := range mapload.CloneParty(n.parties[1]) {
		p.Owner = netSecondSlot
		party = append(party, p)
	}
	return party, n.purses[0]
}

// attach binds the opened map to the turn schedule over the transport and
// selects the local player's hero and inventory.
func (n *netSeat) attach(mw *mapWorld, profile *PersistenceContext) error {
	if mw == nil {
		return fmt.Errorf("no map to play over the network")
	}
	if err := mw.attachLockstep(n.local, n.transport); err != nil {
		return err
	}
	n.live = mw
	other := uint32(netSecondSlot)
	if n.local == netSecondSlot {
		other = sim.SelfSlot
	}
	var party []mapload.PartyMember
	if mw.mission != nil && mw.mission.state != nil {
		party = mw.mission.state.Party
	}
	if err := profile.applyNetGameOptions(mw, party, n.options[0], n.options[1], other); err != nil {
		return err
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

// leave is the local player's leave of a running session.
func (n *netSeat) leave() {
	if n == nil {
		return
	}
	if n.live != nil {
		n.live.leaveLockstep()
		return
	}
	_ = n.transport.Close()
}

// netGame is a network game before its map is entered: the character file,
// what this peer tells the other, and the other's answer. The host listens
// for one peer; the joined peer dials the host.
type netGame struct {
	f        *FrontEnd
	file     sessionFile
	self     SessionStart
	host     bool
	listener net.Listener
	accepted chan net.Conn
	stop     chan struct{}
	dialed   chan netDial
	t        *netTransport
	peer     *SessionStart
	open     ui.MapOpener
	refused  string
}

type netDial struct {
	t   *netTransport
	err error
}

// newNetGame reads the character file a network game tells the other peer.
func (f *FrontEnd) newNetGame(file sessionFile, host bool) (*netGame, error) {
	c, err := f.readStoredCharacter(file.store, file.row, file.name)
	if err != nil {
		return nil, err
	}
	if len(c.doc) > netCharacterLimit {
		return nil, fmt.Errorf("the character file holds %d bytes, more than %d", len(c.doc), netCharacterLimit)
	}
	var opts netOptions
	values, present, err := f.Options.gameOptions()
	if err != nil {
		return nil, fmt.Errorf("read game options: %w", err)
	}
	opts.Values, opts.Present = values, present
	self := SessionStart{Game: f.Base().Profile.ID, Name: asciiLabel([]byte(c.result.Name), f.textSelector()), Character: c.doc,
		Options: opts, SmoothRegen: f.runtime.smoothRegen}
	return &netGame{f: f, file: file, self: self, host: host}, nil
}

// hostGame opens a network game of the character on the map at source and
// waits at address for the second player.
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
	g.self.Map = source
	l, err := hostNet(address)
	if err != nil {
		return nil, err
	}
	accepted, stop := make(chan net.Conn), make(chan struct{})
	g.listener, g.accepted, g.stop = l, accepted, stop
	go func() {
		conn, err := l.Accept()
		_ = l.Close()
		if err != nil {
			return
		}
		// A connection nobody takes before the game is cancelled is closed.
		select {
		case accepted <- conn:
		case <-stop:
			_ = conn.Close()
		}
	}()
	return g, nil
}

// joinGame joins the network game hosted at address with the character.
func (f *FrontEnd) joinGame(file sessionFile, address string) (ui.NetGame, error) {
	g, err := f.newNetGame(file, false)
	if err != nil {
		return nil, err
	}
	g.dialed = make(chan netDial, 1)
	go func() {
		t, err := joinNet(address, netJoinWait)
		g.dialed <- netDial{t: t, err: err}
	}()
	return g, nil
}

// Lobby polls the connection and answers the game as the box shows it.
func (g *netGame) Lobby() ui.NetLobby {
	g.poll()
	l := ui.NetLobby{Open: g.open, Refused: g.refused}
	names := []string{g.self.Name}
	if g.peer != nil {
		if g.host {
			names = append(names, g.peer.Name)
		} else {
			names = []string{g.peer.Name, g.self.Name}
		}
	}
	l.Players = names
	if g.host {
		l.Map = g.f.netMapTitle(g.self.Map)
	} else if g.peer != nil {
		l.Map = g.f.netMapTitle(g.peer.Map)
	}
	l.Ready = g.host && g.peer != nil && g.refused == "" && g.open == nil
	return l
}

func (g *netGame) poll() {
	if g.refused != "" || g.open != nil {
		return
	}
	if g.t == nil {
		select {
		case conn := <-g.accepted:
			g.connected(newNetTransport(conn))
		case d := <-g.dialed:
			if d.err != nil {
				g.refuse(fmt.Sprintf(g.f.Words.Engine.Text("connect.unreachable"), d.err))
				return
			}
			g.connected(d.t)
		default:
			return
		}
		if g.t == nil {
			return
		}
	}
	for _, p := range g.t.takeStarts() {
		st := *p.Start
		if st.Game != g.self.Game {
			g.refuse(g.f.Words.Engine.Text("connect.othergame"))
			return
		}
		if !g.host && g.peer == nil {
			// The joined character must be able to enter the host's map.
			s, err := g.f.newMapSession(g.file, st.Map)
			if err != nil {
				g.refuse(err.Error())
				return
			}
			s.releaseLock()
		}
		g.peer = &st
		if !g.host && st.Begin {
			g.begin(st.Random)
			return
		}
	}
	if g.t.Err() != nil {
		g.refuse(g.f.Words.Engine.Text("session.net.lost"))
	}
}

func (g *netGame) connected(t *netTransport) {
	g.t = t
	if err := t.Send(TurnPacket{Player: g.slot(), Start: &g.self}); err != nil {
		g.refuse(g.f.Words.Engine.Text("session.net.lost"))
	}
}

func (g *netGame) slot() uint32 {
	if g.host {
		return sim.SelfSlot
	}
	return netSecondSlot
}

func (g *netGame) refuse(line string) {
	g.refused = line
	g.Close()
}

// Start sends the host's begin with the random session both worlds start
// from and enters the map.
func (g *netGame) Start() {
	if !g.host || g.peer == nil || g.open != nil || g.refused != "" {
		return
	}
	rs := g.f.randomService().Fresh(clockSessionSeed())
	st := g.self
	st.Begin, st.Random = true, rs
	if err := g.t.Send(TurnPacket{Player: sim.SelfSlot, Start: &st}); err != nil {
		g.refuse(g.f.Words.Engine.Text("session.net.lost"))
		return
	}
	g.begin(rs)
}

// begin builds the session both peers start: the map the host chose, the
// local character from its file, the other's from the bytes it sent.
func (g *netGame) begin(rs random.Session) {
	source := g.self.Map
	if !g.host {
		source = g.peer.Map
	}
	open, err := g.f.netSessionOpener(g.file, source, g.host, [2]SessionStart{g.self, *g.peer}, rs, g.t)
	if err != nil {
		g.refuse(err.Error())
		return
	}
	g.open = open
}

// Close ends a game that has not started: the listener, a dial still under
// way, and the connection.
func (g *netGame) Close() {
	if g.open != nil {
		return
	}
	if g.listener != nil {
		_ = g.listener.Close()
	}
	if g.stop != nil {
		close(g.stop)
		g.stop = nil
	}
	if g.t != nil {
		_ = g.t.Close()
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

// netSessionOpener opens the map of a network session. Both parties are
// built from the character bytes the peers exchanged, the local one's
// first, so both worlds start from the same bytes; the local file is the
// one the session writes back.
func (f *FrontEnd) netSessionOpener(file sessionFile, source string, host bool, starts [2]SessionStart, rs random.Session, t *netTransport) (ui.MapOpener, error) {
	s, err := f.newMapSession(file, source)
	if err != nil {
		return nil, err
	}
	var parties [2][]mapload.PartyMember
	var purses [2]uint32
	for i, st := range starts {
		c, err := file.row.read(f, st.Character)
		if err == nil {
			parties[i], purses[i] = f.storedParty(c), c.purse
		}
		if err == nil && len(parties[i]) == 0 {
			err = fmt.Errorf("no party for the stored character")
		}
		if err != nil {
			s.releaseLock()
			return nil, err
		}
	}
	n := &netSeat{local: sim.SelfSlot, random: rs, transport: t, parties: parties, purses: purses,
		options: [2]netOptions{starts[0].Options, starts[1].Options}}
	if host {
		n.smoothRegen = starts[0].SmoothRegen
	} else {
		n.local = netSecondSlot
		n.parties[0], n.parties[1] = n.parties[1], n.parties[0]
		n.purses[0], n.purses[1] = n.purses[1], n.purses[0]
		n.smoothRegen = starts[1].SmoothRegen
	}
	s.net = n
	return f.sessionOpener(s)
}

// netMapTitle is the map choice row of the map at source, as both peers'
// installs list it; the source itself where no row lists it.
func (f *FrontEnd) netMapTitle(source string) string {
	items, _ := f.MultiplayerMapChoice(levelBounds{})
	if i := slices.IndexFunc(items, func(it ui.MapChoiceItem) bool { return it.Source == source }); i >= 0 {
		return items[i].Row.Text
	}
	return source
}

// partyOf is the members of the session's party the slot owns, with their
// entities; a party no second player shares is the slot's whole.
func partyOf(ms *Mission, slot uint32) ([]mapload.PartyMember, []sim.EntityID) {
	if !slices.ContainsFunc(ms.Party, func(p mapload.PartyMember) bool { return p.Owner != 0 }) {
		return ms.Party, ms.Start.IDs
	}
	var party []mapload.PartyMember
	var ids []sim.EntityID
	for i, p := range ms.Party {
		if i < len(ms.Start.IDs) && mapload.MemberOwner(p) == slot {
			party, ids = append(party, p), append(ids, ms.Start.IDs[i])
		}
	}
	return party, ids
}
