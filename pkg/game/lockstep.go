package game

import (
	"fmt"
	"slices"
	"time"

	"againrom/pkg/mapload"
	"againrom/pkg/random"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

const (
	// LockstepTurnTicks is the number of world ticks in one lockstep turn of the
	// longest wait (turnPaces).
	LockstepTurnTicks = 4

	// LockstepCommandDelay is the turn offset of the longest wait: commands issued
	// during turn N apply at the start of turn N + LockstepCommandDelay.
	LockstepCommandDelay = 2

	// LockstepHashInterval is the interval, in turns of the longest wait, at which
	// each peer records World.Hash() for lockstep agreement checking.
	LockstepHashInterval = 8

	// netWaitLine is how long the turns stand before the player is told.
	netWaitLine = 2 * time.Second
)

// TurnPacket is the one packet type exchanged between lockstep peers: one
// human player's commands stamped for Turn, plus an optional boundary digest.
type TurnPacket struct {
	remote    bool
	Turn      uint64                   `json:",omitempty"`
	Player    uint32                   `json:",omitempty"`
	Commands  []sim.Command            `json:",omitempty"`
	Trades    map[uint32]sim.TradeDeal `json:",omitempty"`
	Wears     map[uint32]sim.WearDeal  `json:",omitempty"`
	HasHash   bool                     `json:",omitempty"`
	HashTurn  uint64                   `json:",omitempty"`
	WorldHash uint64                   `json:",omitempty"`
	// Pace, from the host, is one more than the index in turnPaces that holds
	// from Turn on; Stood is how many milliseconds a guest's turns stood.
	Pace  uint8  `json:",omitempty"`
	Stood uint32 `json:",omitempty"`
	// Ping, of a beat, is the sender's clock, and Pong the answer to it.
	Ping, Pong int64 `json:",omitempty"`
	// Gen names the map generation on a reused network connection.
	Gen uint32 `json:",omitempty"`
	// Start, when set, makes the packet a session start a network peer
	// sends before turn zero; it carries no turn.
	Start *SessionStart `json:",omitempty"`
	// End, when set, is the sender's last packet and names why it ends the
	// session.
	End SessionEnd `json:",omitempty"`
	// Chat, when set, carries one chat line outside the turn schedule and
	// world digest.
	Chat *NetChat `json:",omitempty"`
	// File, when set, carries the host's map to the joined player.
	File *NetMapFile `json:",omitempty"`
	// Enter, from a player who enters a running map, tells the host that he has
	// run every turn sent; in the host's turn it takes the player in.
	Enter bool `json:",omitempty"`
	// Out, with the host's SessionKicked, is the slot of the player put out.
	Out uint32 `json:",omitempty"`
	// Seats, from the host, change who commands whom from Turn on.
	Seats []SeatChange `json:",omitempty"`
}

// NetChat is one chat line carried over the turn transport outside the
// turn schedule and world digest.
type NetChat struct {
	Lobby  bool `json:",omitempty"`
	Sender string
	Text   string
}

// SessionEnd names why a lockstep session ended; the zero value is a
// session still playing.
type SessionEnd uint8

const (
	SessionPlaying SessionEnd = iota
	// SessionLeft: the sender left the map; from the host it ends the game.
	SessionLeft
	// SessionLost: the connection to the host was lost.
	SessionLost
	// SessionDesync: the two worlds' digests differ at a turn boundary.
	SessionDesync
	// SessionChangeMap: a player asked to change the map; both engines open
	// Select map to play over the same connection.
	SessionChangeMap
	// SessionNoMap: the other player's game does not have the map.
	SessionNoMap
	// SessionOut: the local player was taken off the map; no packet sends it.
	SessionOut
	// SessionFull: the host's game has no free place.
	SessionFull
	// SessionOver: the host's map ended before the player entered it.
	SessionOver
	// SessionRefused: the host's game could not put the player on its map.
	SessionRefused
	// SessionKicked: the host put a player out; it ends that one's session.
	SessionKicked
	SessionTooStrong
	SessionTooWeak
	SessionNameTaken
)

// SessionStart is what a network peer tells the other before turn zero: its
// game, its character's name and file, and from the host the chosen map,
// the random session both worlds start from, and Begin when both enter.
type SessionStart struct {
	Gen  uint32 `json:",omitempty"`
	Game string
	// Both peers check the program, active rules mods and installed data.
	Build     string
	Mods      string
	Data      mapload.RuleDigest
	Name      string
	Character []byte
	Identity  uint64 `json:",omitempty"`
	LastHost  uint64 `json:",omitempty"`
	Map       string
	// MapSum is mapFileSum of the host's map.
	MapSum uint32 `json:",omitempty"`
	// Choice numbers the starts that offer a map over one connection.
	Choice uint32 `json:",omitempty"`
	Random random.Session
	Begin  bool
	// Running, from the host, says that the map is being played: its World
	// follows once the other player has the map.
	Running bool `json:",omitempty"`
	// Rules are the map's rules by the sender's session config, used from the
	// host's Begin.
	Rules startRules
	// Options are the sender's stored game options, which its slot starts
	// with; Launch are the sender's launch options, used from the host's.
	Options netOptions
	Launch  launchOptions
}

// netOptions are one player's stored game option values and which of them
// the profile holds.
type netOptions struct {
	Values  [len(gameOptionKeys)]int
	Present [len(gameOptionKeys)]bool
}

// HashMismatch names the first turn boundary at which two human players'
// world digests disagreed.
type HashMismatch struct {
	Turn    uint64
	PlayerA uint32
	HashA   uint64
	PlayerB uint32
	HashB   uint64
}

// TurnTransport carries TurnPackets for one local lockstep peer.
// Send publishes a packet; Drain returns waiting packets in deterministic order.
// Err is why the transport carries no more packets, nil while it does; Close
// ends it.
type TurnTransport interface {
	Send(pkt TurnPacket) error
	Drain() []TurnPacket
	Err() error
	Close() error
}

type turnHashLedger struct {
	players       []uint32
	byTurn        map[uint64]map[uint32]uint64
	mismatch      *HashMismatch
	verifiedTurns uint64
}

func newTurnHashLedger(players []uint32) turnHashLedger {
	return turnHashLedger{
		players: slices.Clone(players),
		byTurn:  make(map[uint64]map[uint32]uint64),
	}
}

func (l *turnHashLedger) record(turn uint64, player uint32, hash uint64) {
	if !slices.Contains(l.players, player) {
		return
	}
	row := l.byTurn[turn]
	if row == nil {
		row = make(map[uint32]uint64, len(l.players))
		l.byTurn[turn] = row
	}
	if _, exists := row[player]; exists {
		return
	}
	row[player] = hash
	l.settle(turn, row)
}

// drop takes player out of the ledger: the rows that waited for him settle by
// the players who stay.
func (l *turnHashLedger) drop(player uint32) {
	l.players = slices.DeleteFunc(l.players, func(p uint32) bool { return p == player })
	for turn, row := range l.byTurn {
		if delete(row, player); len(row) > 0 {
			l.settle(turn, row)
		} else {
			delete(l.byTurn, turn)
		}
	}
}

// settle compares the digests of one turn's row and closes a full row.
func (l *turnHashLedger) settle(turn uint64, row map[uint32]uint64) {
	var firstSlot uint32
	var firstHash uint64
	diverged := false
	for _, slot := range l.players {
		h, ok := row[slot]
		if !ok {
			continue
		}
		if firstSlot == 0 {
			firstSlot, firstHash = slot, h
			continue
		}
		if h != firstHash {
			diverged = true
			if l.mismatch == nil || turn < l.mismatch.Turn {
				l.mismatch = &HashMismatch{
					Turn:    turn,
					PlayerA: firstSlot,
					HashA:   firstHash,
					PlayerB: slot,
					HashB:   h,
				}
			}
			break
		}
	}
	if len(row) == len(l.players) {
		if !diverged {
			l.verifiedTurns++
		}
		delete(l.byTurn, turn)
	}
}

func (l *turnHashLedger) Mismatch() (HashMismatch, bool) {
	if l.mismatch == nil {
		return HashMismatch{}, false
	}
	return *l.mismatch, true
}

func normalizeLockstepPlayers(players []uint32) []uint32 {
	out := make([]uint32, 0, len(players))
	for _, slot := range players {
		if slot != 0 {
			out = append(out, slot)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// LoopbackTransport is the deterministic, in-process TurnTransport carrying
// TurnPackets between human players on one machine and comparing their K-turn
// boundary hashes.
type LoopbackTransport struct {
	players []uint32
	inboxes map[uint32][]TurnPacket
	// sent is the turn after the last each player sent; his turns only go up.
	sent   map[uint32]uint64
	hashes turnHashLedger
}

// NewLoopbackTransport creates an in-process deterministic loopback hub for
// the given human player slots.
func NewLoopbackTransport(players []uint32) *LoopbackTransport {
	norm := normalizeLockstepPlayers(players)
	inboxes := make(map[uint32][]TurnPacket, len(norm))
	for _, slot := range norm {
		inboxes[slot] = nil
	}
	return &LoopbackTransport{
		players: norm,
		inboxes: inboxes,
		sent:    make(map[uint32]uint64),
		hashes:  newTurnHashLedger(norm),
	}
}

// Endpoint returns the TurnTransport bound to one human player slot.
func (b *LoopbackTransport) Endpoint(player uint32) TurnTransport {
	return &loopbackEndpoint{bus: b, player: player}
}

// Mismatch reports the first turn boundary whose recorded world hashes differed.
func (b *LoopbackTransport) Mismatch() (HashMismatch, bool) {
	return b.hashes.Mismatch()
}

// VerifiedBoundaries returns how many K-turn boundaries all players agreed on.
func (b *LoopbackTransport) VerifiedBoundaries() uint64 {
	return b.hashes.verifiedTurns
}

type loopbackEndpoint struct {
	bus    *LoopbackTransport
	player uint32
}

func (e *loopbackEndpoint) Send(pkt TurnPacket) error {
	if e == nil || e.bus == nil {
		return fmt.Errorf("game: nil loopback endpoint")
	}
	if pkt.Player != e.player || !slices.Contains(e.bus.players, pkt.Player) {
		return fmt.Errorf("game: packet player %d does not match loopback endpoint %d", pkt.Player, e.player)
	}
	if pkt.End == SessionPlaying && pkt.Start == nil && pkt.Chat == nil {
		if pkt.Turn < e.bus.sent[pkt.Player] {
			return fmt.Errorf("game: duplicate packet for turn %d player %d", pkt.Turn, pkt.Player)
		}
		e.bus.sent[pkt.Player] = pkt.Turn + 1
	}
	if pkt.HasHash {
		e.bus.hashes.record(pkt.HashTurn, pkt.Player, pkt.WorldHash)
	}
	for _, dst := range e.bus.players {
		copyPkt := pkt
		copyPkt.Commands = slices.Clone(pkt.Commands)
		copyPkt.Seats = slices.Clone(pkt.Seats)
		copyPkt.Trades, copyPkt.Wears = cloneTurnDeals(pkt.Trades, pkt.Wears)
		if pkt.Chat != nil {
			c := *pkt.Chat
			copyPkt.Chat = &c
		}
		e.bus.inboxes[dst] = append(e.bus.inboxes[dst], copyPkt)
	}
	return nil
}

func (e *loopbackEndpoint) Drain() []TurnPacket {
	if e == nil || e.bus == nil {
		return nil
	}
	out := e.bus.inboxes[e.player]
	e.bus.inboxes[e.player] = nil
	return out
}

// Err is nil: the loopback never loses a packet.
func (e *loopbackEndpoint) Err() error { return nil }

// answerTime is unknown: nothing measures a loopback of several players.
func (e *loopbackEndpoint) answerTime() (time.Duration, bool) { return 0, false }

// Close ends nothing: the loopback lives as long as its bus.
func (e *loopbackEndpoint) Close() error { return nil }

type turnSchedule struct {
	localSlot uint32
	players   []uint32
	// host is the founder's slot, the lowest: the session ends with him. gone
	// are the players whose last packet is here and who still stand on the map.
	host      uint32
	gone      map[uint32]SessionEnd
	transport TurnTransport
	gen       uint32
	nextTurn  uint64
	packets   map[uint64]map[uint32]TurnPacket
	hashes    turnHashLedger
	elapsedUS int
	// end is why the session ended, SessionPlaying while it runs; told
	// is set once the map has shown it.
	end  SessionEnd
	told bool
	// mapTicks is the map's time, 0 for no limit; countdown announces its end
	// and timeOver names it as why the session went back to the map choice.
	mapTicks            uint64
	countdown, timeOver bool
	// out are the players put out whom no line has named yet.
	out []uint32
	// diplomacy is the local player's row after the last turn.
	diplomacy map[uint32]byte
	// entering is the player who comes into the running map, 0 for none; level
	// is his word that he has run every turn sent. No turn waits for him before
	// enterTurn, 0 until the host's packet names it.
	entering  uint32
	enterTurn uint64
	level     bool
	// entries is how often each slot was given to a player who entered.
	entries map[uint32]uint32
	// unsent is what the next local packet carries, sent the last turn that has
	// one, and paceAt the pace of the turn that runs.
	unsent TurnPacket
	sent   uint64
	paceAt uint8
	choice paceChoice
	// stands is since when the turns stand, stood the longest stand not yet told.
	stands time.Time
	stood  time.Duration
	// waitLine is when the player is told next that the turns stand.
	waitLine       time.Time
	waitingForTurn bool
	// seats, in a campaign for two, says whose each unit is: the players are
	// then seats of the World's one human player. admits is the test every
	// order passes.
	seats  *seatTable
	admits func(sender uint32, c sim.Command) bool
}

// playerOf is the roster slot in the World of a sender.
func (s *turnSchedule) playerOf(sender uint32) uint32 {
	if s.seats != nil {
		return sim.SelfSlot
	}
	return sender
}

func newTurnSchedule(localSlot uint32, players []uint32, transport TurnTransport, gen ...uint32) (*turnSchedule, error) {
	s, err := emptyTurnSchedule(localSlot, players, transport, gen...)
	if err != nil {
		return nil, err
	}
	if err := s.open(); err != nil {
		return nil, err
	}
	return s, nil
}

// open sends the local packets of the turns before the first delay ends and takes what waits.
func (s *turnSchedule) open() error {
	s.sent = LockstepCommandDelay - 1
	for turn := uint64(0); turn <= s.sent; turn++ {
		if err := s.transport.Send(TurnPacket{Gen: s.gen, Turn: turn, Player: s.localSlot}); err != nil {
			// A peer gone before the map opened has said why in his last packet.
			if s.receive(); s.end != SessionPlaying {
				return nil
			}
			if !s.alone() {
				return err
			}
		}
	}
	s.receive()
	return nil
}

// emptyTurnSchedule is a schedule at turn 0 that has sent nothing.
func emptyTurnSchedule(localSlot uint32, players []uint32, transport TurnTransport, gen ...uint32) (*turnSchedule, error) {
	if transport == nil {
		return nil, fmt.Errorf("game: lockstep schedule requires a transport")
	}
	norm := normalizeLockstepPlayers(players)
	if len(norm) == 0 || !slices.Contains(norm, localSlot) {
		return nil, fmt.Errorf("game: local slot %d is not in human players %v", localSlot, norm)
	}
	var g uint32
	if len(gen) > 0 {
		g = gen[0]
	}
	return &turnSchedule{
		localSlot: localSlot,
		players:   norm,
		host:      norm[0],
		gone:      make(map[uint32]SessionEnd),
		transport: transport,
		gen:       g,
		packets:   make(map[uint64]map[uint32]TurnPacket),
		hashes:    newTurnHashLedger(norm),
		paceAt:    slowestPace,
		choice:    paceChoice{named: slowestPace, wanted: slowestPace},
	}, nil
}

// receive takes the waiting packets, then judges the session: a peer's end
// packet, a digest mismatch, or a transport that carries no more, in that
// order, so a reason sent before the connection closed is kept.
func (s *turnSchedule) receive() {
	lost := s.transport.Err() != nil // read first: all that came before it is in the drain
	s.take(s.transport.Drain())
	if s.end != SessionPlaying {
		return
	}
	if _, bad := s.hashes.Mismatch(); bad {
		s.finish(SessionDesync)
	} else if lost {
		s.lose()
	}
}

// finish ends the session for reason and tells the other peer.
func (s *turnSchedule) finish(reason SessionEnd) {
	if s.end != SessionPlaying {
		return
	}
	s.end = reason
	_ = s.transport.Send(TurnPacket{Gen: s.gen, Turn: s.nextTurn, Player: s.localSlot, End: reason})
}

// ended is why the session ended and the first differing digest, if any.
func (s *turnSchedule) ended() (SessionEnd, HashMismatch) {
	m, _ := s.hashes.Mismatch()
	return s.end, m
}

func (s *turnSchedule) take(pkts []TurnPacket) {
	for _, pkt := range pkts {
		if !slices.Contains(s.players, pkt.Player) || s.gone[pkt.Player] != SessionPlaying || pkt.Start != nil || pkt.Chat != nil || pkt.Gen != s.gen {
			continue
		}
		if pkt.remote && pkt.Player == s.localSlot {
			s.finish(SessionDesync)
			return
		}
		if pkt.End == SessionKicked {
			if pkt.Player == s.host {
				s.putOut(pkt.Out)
			}
			continue
		}
		if pkt.End != SessionPlaying {
			if pkt.Player != s.localSlot && s.end == SessionPlaying {
				s.depart(pkt.Player, pkt.End)
			}
			continue
		}
		if pkt.Enter && pkt.Player != s.host {
			s.level = true
			continue
		}
		if pkt.Player != s.host && pkt.Turn > s.nextTurn+2*maxTurnDelay {
			continue // no guest is so far ahead: his turns wait for the host's
		}
		// Only a missing packet can give a leave its delay.
		if slices.ContainsFunc(pkt.Commands, func(c sim.Command) bool {
			return sim.CommandClassOf(c.Kind).NamesPlayer(c) && c.Player != s.playerOf(pkt.Player) || c.Kind == sim.KindLeaveSession && c.Group != 0
		}) {
			s.finish(SessionDesync)
			return
		}
		if pkt.HasHash {
			s.hashes.record(pkt.HashTurn, pkt.Player, pkt.WorldHash)
		}
		if pkt.Player != s.localSlot {
			s.stood = max(s.stood, time.Duration(pkt.Stood)*time.Millisecond)
		}
		if pkt.Turn < s.nextTurn {
			continue
		}
		row := s.packets[pkt.Turn]
		if row == nil {
			row = make(map[uint32]TurnPacket, len(s.players))
			s.packets[pkt.Turn] = row
		}
		if _, exists := row[pkt.Player]; !exists {
			row[pkt.Player] = pkt
		}
	}
}

func (s *turnSchedule) ready(turn uint64) bool {
	s.receive()
	if s.end != SessionPlaying {
		return false
	}
	row := s.packets[turn]
	for _, slot := range s.players {
		if _, ok := row[slot]; !ok && s.gone[slot] == SessionPlaying && !s.outside(slot, turn) {
			return false
		}
	}
	return true
}

func cloneTurnDeals(trades map[uint32]sim.TradeDeal, wears map[uint32]sim.WearDeal) (map[uint32]sim.TradeDeal, map[uint32]sim.WearDeal) {
	var outT map[uint32]sim.TradeDeal
	if trades != nil {
		outT = make(map[uint32]sim.TradeDeal, len(trades))
		for k, d := range trades {
			outT[k] = cloneTradeDeal(d)
		}
	}
	var outW map[uint32]sim.WearDeal
	if wears != nil {
		outW = make(map[uint32]sim.WearDeal, len(wears))
		for k, d := range wears {
			outW[k] = cloneWearDeal(d)
		}
	}
	return outT, outW
}

func (s *turnSchedule) takeReadyTurn() (turn uint64, cmds []sim.Command, trades map[uint32]sim.TradeDeal, wears map[uint32]sim.WearDeal, ok bool) {
	if !s.ready(s.nextTurn) {
		return 0, nil, nil, nil, false
	}
	turn = s.nextTurn
	row := s.packets[turn]
	type groupKey struct {
		player uint32
		tag    uint32
	}
	var nextTag uint32
	var tags map[groupKey]uint32
	for _, slot := range slices.Clone(s.players) {
		pkt, sent := row[slot]
		if !sent && s.gone[slot] == SessionPlaying {
			continue // he is outside this turn
		}
		if !sent {
			if s.seats != nil {
				// The guest is gone: every unit is the host's and no leave runs.
				s.seats.alone = true
				s.drop(slot)
				continue
			}
			// Every engine holds the same last packet of a player who is gone,
			// so all take him out on the same turn.
			var wait uint32
			if s.gone[slot] == SessionLost {
				wait = sim.LostLine
			}
			cmds = append(cmds, sim.LeaveSession(slot, wait))
			s.drop(slot)
			continue
		}
		if s.seats != nil && slot == s.host {
			for _, c := range pkt.Seats {
				s.seats.take(c)
			}
		}
		if slot == s.host {
			s.takePace(pkt.Pace)
		}
		if pkt.Enter {
			s.takeIn(turn)
		}
		cmdsOf := pkt.Commands
		if s.admits != nil {
			cmdsOf = slices.DeleteFunc(slices.Clone(pkt.Commands), func(c sim.Command) bool {
				return !s.admits(slot, c)
			})
		}
		named := func(kind uint8, group uint32) bool {
			if s.admits == nil {
				return true
			}
			return slices.ContainsFunc(cmdsOf, func(c sim.Command) bool { return c.Kind == kind && c.Group == group })
		}
		for k, d := range pkt.Trades {
			if !named(sim.KindTradeCarried, k) {
				continue
			}
			if trades == nil {
				trades = map[uint32]sim.TradeDeal{}
			}
			trades[k] = cloneTradeDeal(d)
		}
		for k, d := range pkt.Wears {
			if !named(sim.KindWearCarried, k) {
				continue
			}
			if wears == nil {
				wears = map[uint32]sim.WearDeal{}
			}
			wears[k] = cloneWearDeal(d)
		}
		for _, c := range cmdsOf {
			if sim.ListsUnits(c.Kind) {
				if tags == nil {
					tags = make(map[groupKey]uint32)
				}
				key := groupKey{player: slot, tag: c.Group}
				mapped, exists := tags[key]
				if !exists {
					nextTag++
					mapped = nextTag
					tags[key] = mapped
				}
				c.Group = mapped
			}
			cmds = append(cmds, c)
		}
	}
	delete(s.packets, turn)
	s.nextTurn++
	return turn, cmds, trades, wears, true
}

// attachLockstep binds mw to a lockstep turn schedule over transport for
// localSlot, using the world's human player set. Single-player worlds without
// attachLockstep stay on the immediate paceTo path.
func (mw *mapWorld) attachLockstep(localSlot uint32, transport TurnTransport, gen ...uint32) error {
	if mw == nil || mw.world == nil {
		return fmt.Errorf("game: lockstep requires an open map world")
	}
	if localSlot == 0 {
		localSlot = mw.localSlot
	}
	humans := mw.world.HumanOwners()
	sched, err := newTurnSchedule(localSlot, humans, transport, gen...)
	if err != nil {
		return err
	}
	mw.bindLockstep(sched)
	return nil
}

// bindLockstep has mw play sched's turns as its local player.
func (mw *mapWorld) bindLockstep(sched *turnSchedule) {
	if localSlot := sched.localSlot; mw.localSlot != localSlot {
		mw.bindLocalPage(localSlot)
		if mw.fog != nil {
			mw.refreshFog()
		}
		if mw.view != nil {
			mw.view.SetLocalOwner(mw.localSlot)
			mw.push()
		}
	}
	mw.lockstep = sched
	mw.world.SetLiveHost(sched.host)
	sched.diplomacy = mw.diplomacyRow()
	mw.world.SetNetworkSession(true)
	if mw.view != nil {
		mw.view.HearThroughFog(mw.fogSounds()...)
	}
}

func (mw *mapWorld) drainLocalPending() []sim.Command {
	if len(mw.pending) == 0 {
		mw.pendingIgnored = mw.pendingIgnored[:0]
		return nil
	}
	out := make([]sim.Command, 0, len(mw.pending))
	for i, c := range mw.pending {
		if i < len(mw.pendingIgnored) && mw.pendingIgnored[i] {
			continue
		}
		out = append(out, c)
	}
	mw.pending = mw.pending[:0]
	mw.pendingIgnored = mw.pendingIgnored[:0]
	return out
}

// tryLockstepTurn advances one ready turn, of its pace's world ticks, through
// mapWorld's one pending queue and tickStep path, and publishes the local
// commands issued during turn N for the turn its pace's delay names.
func (mw *mapWorld) tryLockstepTurn() (ticks, applied int) {
	s := mw.lockstep
	if s == nil {
		return 0, 0
	}
	turn, turnCmds, trades, wears, ready := s.takeReadyTurn()
	if !ready {
		return 0, 0
	}
	s.unsent.Commands = append(s.unsent.Commands, mw.drainLocalPending()...)
	turnTicks := s.pace().ticks
	mw.mergeDealLists(trades, wears)
	mw.pending = append(mw.pending[:0], turnCmds...)
	mw.pendingIgnored = mw.pendingIgnored[:0]
	for _, c := range turnCmds {
		if c.Kind == sim.KindLeaveSession && c.Group == sim.LostLine && mw.view != nil && !mw.world.PlayerLeaving(c.Player) {
			mw.view.PostEngineMessage(mw.view.Words().Engine.Text("session.net.lost"), ui.MessageWhite, sessionNoticeLife)
		}
		if c.Entity != 0 && c.Kind != sim.KindHeroSetting && c.Kind != sim.KindHandSet && c.Kind != sim.KindModPress {
			mw.commanded[c.Entity] = true
		}
	}
	var deferred []sim.Command
	for i := range turnTicks {
		applied += mw.tickStep(nil, i == turnTicks-1)
		if mw.world.PlayerLeft(s.playerOf(s.localSlot)) {
			s.stepOut()
			return i + 1, applied
		}
		if len(mw.pending) > 0 {
			deferred = append(deferred, mw.drainLocalPending()...)
		}
	}
	if s.seats == nil {
		mw.observeDiplomacy(turnCmds)
	}
	s.dropLeft(mw.world)
	mw.endGrants()
	mw.dropDealLists(turnCmds)
	s.unsent.Commands = append(s.unsent.Commands, deferred...)
	if s.follows() {
		// The player who enters sends nothing yet: he runs the turns already
		// played and compares his worlds with the host's.
		if s.hashesNow() {
			s.hashes.record(s.nextTurn, s.localSlot, mw.turnDigest())
		}
	} else {
		mw.sendTurns(turn)
	}
	mw.passMapTime(turnTicks)
	s.receive()
	return turnTicks, applied
}

// paceLockstepTo uses the wall clock only to decide when to try the next turn;
// the ticks run come from the turn schedule (its pace's if ready, 0 if waiting
// for a human player's packet), never from wall-clock elapsed ticks.
func (mw *mapWorld) paceLockstepTo(now time.Time) (ticks, applied int) {
	defer mw.tellSessionEnd()
	if mw.last.IsZero() {
		mw.last = now
		return 0, 0
	}
	elapsed := now.Sub(mw.last)
	if elapsed <= 0 {
		return 0, 0
	}
	mw.last = now.Add(-(elapsed % time.Microsecond))
	if mw.lockstep.follows() {
		return mw.followTurns()
	}
	// The first human player's machine counts the real time of the session's
	// delivery limits: the turns it waits for. Nothing its player opens stops
	// the turns.
	counts := mw.lockstep.localSlot == mw.lockstep.players[0]
	turnPeriodUS := mw.lockstep.pace().ticks * max(1, mw.clock.Period())
	mw.lockstep.elapsedUS += int(elapsed / time.Microsecond)
	if mw.lockstep.elapsedUS < turnPeriodUS {
		mw.lockstep.receive()
		mw.view.SetPhase(0, mw.clock.Period())
		return 0, 0
	}
	ticks, applied = mw.tryLockstepTurn()
	mw.lockstep.noteStand(now, ticks > 0)
	if ticks > 0 {
		mw.lockstep.choosePace(now, time.Duration(max(1, mw.clock.Period()))*time.Microsecond)
	}
	if waited := mw.lockstep.elapsedUS - turnPeriodUS; counts && ticks > 0 {
		mw.passInnTime(ticks, ticks*mw.clock.Period(), mw.world.Tick()-uint64(ticks))
	} else if counts {
		mw.innTimeUS += min(waited, turnPeriodUS)
	}
	if ticks > 0 {
		mw.lockstep.elapsedUS -= turnPeriodUS
		if mw.lockstep.elapsedUS >= turnPeriodUS {
			mw.lockstep.elapsedUS = turnPeriodUS - 1
		}
	} else {
		mw.lockstep.elapsedUS = turnPeriodUS
	}
	mw.tellWait(now, ticks > 0)
	mw.view.SetPhase(0, mw.clock.Period())
	return ticks, applied
}

// tellWait keeps a line on the map while no turn comes from the other player,
// from netWaitLine on (DIV-7358).
func (mw *mapWorld) tellWait(now time.Time, ran bool) {
	s := mw.lockstep
	switch {
	case ran || s.end != SessionPlaying || mw.view == nil:
		s.waitLine = time.Time{}
		s.waitingForTurn = false
	case s.waitLine.IsZero():
		s.waitLine = now.Add(netWaitLine)
	case !now.Before(s.waitLine):
		s.waitingForTurn = true
		s.waitLine = now.Add(sessionNoticeLife)
		mw.view.PostEngineMessage(mw.view.Words().Engine.Text("session.net.waits"), ui.MessageGrey, sessionNoticeLife)
	}
}

// pollSession takes the waiting packets and tells why the session ended. It
// runs each frame on every screen, also under a page. The
// other player already back at the map choice, peerAhead, has ended the map by
// its time: his packets for the few turns left are here, so the map runs them
// now and both peers leave it at the same tick.
func (mw *mapWorld) pollSession(peerAhead func(gen uint32) bool) {
	s := mw.lockstep
	if s == nil {
		return
	}
	s.receive()
	mw.takeSessionChat()
	if s.mapTicks != 0 && s.end == SessionPlaying && peerAhead(s.gen) {
		for ticks := 1; ticks != 0 && s.end == SessionPlaying; {
			ticks, _ = mw.tryLockstepTurn()
		}
	}
	mw.tellSessionEnd()
}

// tellSessionEnd shows once why the session ended: the message line and a
// notice whose answer leaves the map. A local player taken off the map sees
// the session window at once and no line (R2-ENGINE-5613). The transport
// closes, so the other peer's turn waits no longer either.
func (mw *mapWorld) tellSessionEnd() {
	s := mw.lockstep
	if s == nil {
		return
	}
	mw.namePutOut()
	if s.end == SessionPlaying || s.told {
		return
	}
	s.told = true
	if s.end == SessionChangeMap {
		if mw.view != nil {
			mw.view.RequestNetEnd(ui.NetEndChangeMap)
		}
		return
	}
	_ = s.transport.Close()
	if mw.view == nil {
		return
	}
	if s.end == SessionOut {
		mw.view.RequestNetEnd(ui.NetEndOut)
		return
	}
	line := sessionEndLine(mw.view.Words().Engine, s)
	mw.view.PostEngineMessage(line, ui.MessageWhite, returnLineLife)
	mw.view.SetEngineNotice(line, ui.NoticeOutcome)
	mw.view.RequestNetEnd(ui.NetEndNotice)
}

// changeMapLockstep tells the other peer that the session returns to Select
// map to play, keeping the transport open for the next map.
func (mw *mapWorld) changeMapLockstep() {
	s := mw.lockstep
	if s == nil {
		return
	}
	s.finish(SessionChangeMap)
	s.told = true
}

// leaveLockstep is the local player's leave through the menu: the others are
// told, take his units off their map, and the transport closes.
func (mw *mapWorld) leaveLockstep() {
	s := mw.lockstep
	if s == nil {
		return
	}
	s.finish(SessionLeft)
	s.told = true
	_ = s.transport.Close()
}

// sessionEndLine is the message naming why s ended, in the engine's words.
func sessionEndLine(words interface{ Text(string) string }, s *turnSchedule) string {
	end, m := s.ended()
	switch end {
	case SessionLeft:
		return words.Text("session.net.left")
	case SessionDesync:
		return fmt.Sprintf(words.Text("session.net.desync"), m.Turn)
	case SessionLost:
		return words.Text("session.net.lost")
	case SessionNoMap:
		return words.Text("session.net.nomap")
	case SessionFull:
		return words.Text("connect.full")
	case SessionOver:
		return words.Text("connect.over")
	case SessionRefused:
		return words.Text("connect.refused")
	case SessionKicked:
		return words.Text("session.net.kicked")
	case SessionTooStrong:
		return words.Text(joinRefusalWords[joinTooStrong])
	case SessionNameTaken:
		return words.Text("connect.samename")
	case SessionTooWeak:
		return words.Text(joinRefusalWords[joinTooWeak])
	}
	return ""
}
