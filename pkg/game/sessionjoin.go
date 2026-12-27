package game

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"net"
	"os"
	"slices"
	"time"

	"againrom/pkg/mapload"
	"againrom/pkg/random"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A player enters a running map in four steps. The host's door takes his
// connection and both tell their starts, as before a map. Between two turns
// the host puts his hero on the map and sends the World with its next turn's
// number. The host plays on; the player opens the map over that World and runs
// the turns he was sent. Once he is level, the host's packet of one turn takes
// him in, and from the delay of its pace later every turn waits for him.

const (
	// netWorldFile is the file name a running map's state travels under; no map
	// file can have it.
	netWorldFile = "/world"
	// netWorldLimit bounds the state's size unpacked.
	netWorldLimit = 1 << 27
	// followTicksPerFrame bounds how many ticks one frame of an entering player
	// runs.
	followTicksPerFrame = 8 * LockstepTurnTicks
	// netSeatWait bounds the wait for a seat whose player is not off the map
	// yet: the host's connection tells a lost link within 25 seconds.
	netSeatWait = 30 * time.Second
	// newPlayerLine is the main.txt line before the name of a player who joins;
	// the line after it follows the name (SESSION-364).
	newPlayerLine    = 204
	returnPlayerLine = 206
	welcomeBackLine  = 208
)

// netGuestWait bounds the silence of a player at the door before he has the map,
// and in the host's window before he says who he is.
var netGuestWait = netJoinWait

// netDoor is where a host takes players, from Create to his leave.
type netDoor struct {
	listener net.Listener
	conns    chan net.Conn
	stop     chan struct{}
}

func openDoor(address string) (*netDoor, error) {
	l, err := hostNet(address)
	if err != nil {
		return nil, err
	}
	d := &netDoor{listener: l, conns: make(chan net.Conn), stop: make(chan struct{})}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			select {
			case d.conns <- conn:
			case <-d.stop:
				_ = conn.Close()
				return
			}
		}
	}()
	return d, nil
}

// take is the next player at the door, nil for none.
func (d *netDoor) take() *netTransport {
	if d == nil {
		return nil
	}
	select {
	case conn := <-d.conns:
		return newNetTransport(conn)
	default:
		return nil
	}
}

func (d *netDoor) close() {
	if d != nil {
		_ = d.listener.Close()
		close(d.stop)
	}
}

// turnAway tells the player at t why he cannot enter.
func turnAway(t *netTransport, gen, host uint32, reason SessionEnd) {
	_ = t.Send(TurnPacket{Gen: gen, Player: host, End: reason})
	_ = t.Close()
}

// netGuest is a player at the door of a running map: his start, and whether he
// has the map. by is when he is given up.
type netGuest struct {
	t     *netTransport
	start *SessionStart
	held  bool
	by    time.Time
}

// shutDoor ends the taking of players, for the one at the door with reason.
func (n *netSeat) shutDoor(reason SessionEnd) {
	if n.guest != nil {
		turnAway(n.guest.t, n.gen, n.local, reason)
	}
	n.door.close()
	n.guest, n.door = nil, nil
}

// pollDoor is the host's frame at the door of his running map.
func (n *netSeat) pollDoor(mw *mapWorld) {
	s := mw.lockstep
	if n.door == nil || s == nil || s.end != SessionPlaying {
		return
	}
	if t := n.door.take(); t != nil {
		if n.guest != nil {
			turnAway(t, n.gen, n.local, SessionFull)
		} else {
			n.guest = &netGuest{t: t, by: time.Now().Add(netGuestWait)}
			_ = t.offer(TurnPacket{Gen: n.gen, Player: n.local, Start: &n.self})
		}
	}
	g := n.guest
	if g == nil {
		return
	}
	for _, p := range g.t.takeStarts() {
		g.start = p.Start
	}
	for _, p := range g.t.takeFiles() {
		if g.held {
			break
		}
		if p.File.Held {
			if g.held = p.File.Name == n.self.Map && p.File.Sum == n.self.MapSum; g.held {
				g.by = time.Now().Add(netSeatWait)
			}
		} else if !g.t.asks(*p.File) {
			continue
		} else if part, ok := n.sent.part(*p.File, n.self); ok {
			g.by = time.Now().Add(netGuestWait)
			_ = g.t.answer(TurnPacket{Gen: n.gen, Player: n.local, File: &part})
		} else {
			g.by = time.Time{} // no player asks for that
			break
		}
	}
	late := time.Now().After(g.by)
	slot := n.seats[1]
	returning := mw.world.PlayerDisconnected(slot)
	sameGuest := g.start != nil && g.start.Name == n.peerName && n.entrant != nil &&
		g.start.Identity != 0 && g.start.Identity == n.entrant.Identity
	switch {
	case g.t.Err() != nil, late && !g.held,
		g.start != nil && (g.start.Game != n.self.Game || n.self.unlike(*g.start, n.f.Words.Engine) != ""):
		// His own game tells an unlike player why.
		_ = g.t.Close()
		n.guest = nil
	case g.start != nil && !(returning && sameGuest) && n.sent.reserves(g.start.Name):
		turnAway(g.t, n.gen, n.local, SessionNameTaken)
		n.guest = nil
	case late, g.start != nil && (!s.alone() || returning) && g.start.Name != n.peerName:
		// The seat is another player's, or the old line of his own still holds.
		turnAway(g.t, n.gen, n.local, SessionFull)
		n.guest = nil
	case g.start != nil && returning && !sameGuest:
		turnAway(g.t, n.gen, n.local, SessionRefused)
		n.guest = nil
	case g.start != nil && g.held && !slices.Contains(s.players, slot) && (returning || !mw.world.PlayerLeaving(slot)):
		n.guest = nil
		if err := n.takeGuest(mw, g); err != nil {
			fmt.Fprintf(os.Stderr, "network game: %q could not enter the running map: %v\n", g.start.Name, err)
			reason := SessionRefused
			if refusal, ok := err.(joinRefusal); ok {
				reason = SessionTooStrong
				if refusal.kind == joinTooWeak {
					reason = SessionTooWeak
				}
			}
			turnAway(g.t, n.gen, n.local, reason)
		}
	}
}

// takeGuest puts the player at the door on the running map and sends it to him.
// A failure leaves the World and the mission as they were.
func (n *netSeat) takeGuest(mw *mapWorld, g *netGuest) error {
	slot := n.seats[1]
	returning := mw.world.PlayerDisconnected(slot)
	if returning {
		_, ids := partyOf(mw.mission.state, slot)
		if len(ids) == 0 {
			return fmt.Errorf("no hero for the returning player")
		}
		if hero, ok := mw.world.Entity(ids[0]); !ok || hero.Owner != slot || hero.Alive() && hero.OffMap {
			return fmt.Errorf("the returning hero is unavailable")
		}
	}
	if err := n.seatPlayer(1, *g.start, returning); err != nil {
		return err
	}
	world, mission, state := *mw.world, *mw.mission, *mw.mission.state
	m, err := n.enterGuest(mw, returning)
	if err != nil {
		*mw.world, *mw.mission, *mission.state = world, mission, state
		return err
	}
	n.transport, n.peerName, n.entrant = g.t, g.start.Name, g.start
	m.Turn, m.Pace = mw.lockstep.admit(n.seats[1], g.t), mw.lockstep.paceAt
	if !returning {
		mw.postNameLine(newPlayerLine, slot, sessionNoticeLife)
	} else if !mw.postNameLine(returnPlayerLine, slot, sessionNoticeLife) {
		line := EncodeInstallText(mw.view.Words().Engine.Text("session.net.returned"), mw.view.TextSelector())
		mw.view.PostMessage(fmt.Sprintf(line, mw.cheatDisplayPlayerName(slot)), ui.MessageWhite, sessionNoticeLife)
	}
	go func() {
		b, err := m.pack()
		if err != nil {
			_ = g.t.Close()
			return
		}
		part := NetMapFile{Name: netWorldFile, Sum: mapFileSum(b), Total: len(b)}
		for ; part.Offset < len(b); part.Offset += len(part.Data) {
			part.Data = b[part.Offset:min(part.Offset+netMapPart, len(b))]
			if g.t.Send(TurnPacket{Gen: n.gen, Player: n.local, File: &part}) != nil {
				return
			}
		}
	}()
	return nil
}

// enterGuest gives the guest the running map. Only a fresh entry brings a party.
func (n *netSeat) enterGuest(mw *mapWorld, returning bool) (runningMap, error) {
	w, ms, slot := mw.world, mw.mission.state, n.seats[1]
	w.ClearSeat(slot)
	if !returning {
		delete(mw.mission.returnCells, slot)
		seats := n.seatRecords()
		if n.f.files().numberedPlayers {
			seats = numberSeats(seats)
		}
		if err := seatHumans(ms, n.seats[:1], seats[1]); err != nil {
			return runningMap{}, err
		}
		member := entryMember(n.parties[1][0], mw.mission.table)
		member.Owner = slot
		id, err := mapload.EnterMember(w, member, mw.mission.table, ms.Start.Drops, sim.NewDraws(w.Tick()))
		if err != nil {
			return runningMap{}, err
		}
		captureNativeHistories(w, []mapload.PartyMember{member}, []sim.EntityID{id})
		mw.enterMember(member, id)
		if err := seatEntrant(carrierSeat{r: seatsRequest(seats[1:]), ms: ms, mw: mw,
			profile: &n.f.PersistenceContext}); err != nil {
			return runningMap{}, err
		}
	}
	var err error
	m := runningMap{Returning: returning, Party: ms.Party, IDs: ms.Start.IDs, Random: n.f.randomService().Session()}
	if m.Actors, err = snapshotActorManifest(ms.ActorManifest, w); err != nil {
		return m, err
	}
	if m.world, err = w.MarshalBinary(); err != nil {
		return m, err
	}
	m.Words, m.Hash = w.SessionWords(), w.Hash()
	m.Party = mapload.CloneParty(m.Party)
	m.IDs = slices.Clone(m.IDs)
	m.Clocks = mw.strikeClocks()
	if at, ok := mw.mission.returnCells[slot]; ok {
		m.ReturnCell = &at
	}
	return m, m.restore(w, mw.mission.table)
}

// enterMember takes member, who entered the running map as entity id, into the
// mission in place of the members his player had before.
func (mw *mapWorld) enterMember(member mapload.PartyMember, id sim.EntityID) {
	m := mw.mission
	var party []mapload.PartyMember
	var ids []sim.EntityID
	for i, p := range m.party {
		if i < len(m.ids) && mapload.MemberOwner(p) != mapload.MemberOwner(member) {
			party, ids = append(party, p), append(ids, m.ids[i])
		}
	}
	first := len(party)
	party, ids = append(party, member), append(ids, id)
	mw.tiers = partyTiers(mw.tiers, party, ids)
	mw.takeParty(party, ids, first)
	m.guarded = guardedEntities(party, ids)
	// Both engines derive every member's sheet anew from the same start.
	mw.derives = nil
	mw.installCharacterDerivations(m.state, m.table)
	mw.recomputeRaisedSkills()
	mw.recomputeDerived(id)
}

// runningMap is a running map as its host hands it to the player who enters:
// the World's byte form and digest, the session words beside it, the party with
// its entities, the actors made in play, the first turn he runs and the pace.
// ReturnCell is the cell of his last visit to a building, nil for none.
type runningMap struct {
	Returning  bool `json:",omitempty"`
	Turn       uint64
	Pace       uint8
	Hash       uint64
	Words      sim.SessionWords
	Party      []mapload.PartyMember  `json:"-"`
	IDs        []sim.EntityID         `json:"-"`
	Actors     *SnapshotActorManifest `json:",omitempty"`
	Random     random.Session
	world      []byte
	Clocks     strikeClocks
	ReturnCell *mapload.Cell `json:",omitempty"`
}

type runningMapHeader struct {
	runningMap
	Members []currentPartyMember
}

// pack is m for the wire: the length of its JSON, the JSON and the byte form,
// packed.
func (m runningMap) pack() ([]byte, error) {
	if len(m.Party) == 0 || len(m.Party) != len(m.IDs) {
		return nil, fmt.Errorf("a running map with %d members and %d entities", len(m.Party), len(m.IDs))
	}
	header := runningMapHeader{runningMap: m}
	for i, p := range m.Party {
		header.Members = append(header.Members, captureCurrentParty(m.IDs[i], p))
	}
	head, err := json.Marshal(header)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	z, err := flate.NewWriter(&out, flate.BestSpeed)
	if err != nil {
		return nil, err
	}
	for _, b := range [][]byte{binary.BigEndian.AppendUint32(nil, uint32(len(head))), head, m.world} {
		if _, err := z.Write(b); err != nil {
			return nil, err
		}
	}
	err = z.Close()
	return out.Bytes(), err
}

func unpackRunningMap(b []byte) (*runningMap, error) {
	raw, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(b)), netWorldLimit))
	if err != nil {
		return nil, err
	}
	if len(raw) < 4 || uint64(binary.BigEndian.Uint32(raw)) > uint64(len(raw)-4) {
		return nil, fmt.Errorf("a running map of %d bytes is cut short", len(raw))
	}
	at := 4 + int(binary.BigEndian.Uint32(raw))
	var header runningMapHeader
	if err := json.Unmarshal(raw[4:at], &header); err != nil {
		return nil, err
	}
	m := header.runningMap
	m.world = raw[at:]
	if len(header.Members) == 0 {
		return nil, fmt.Errorf("a running map without a party")
	}
	for _, p := range header.Members {
		if p.Member == nil {
			return nil, fmt.Errorf("no party member for entity %d", p.Entity)
		}
		m.Party = append(m.Party, p.restore())
		m.IDs = append(m.IDs, p.Entity)
	}
	if err := m.Clocks.check(); err != nil {
		return nil, err
	}
	return &m, nil
}

// restore makes w the World of m, with t's rows bound to its item codes.
func (m *runningMap) restore(w *sim.World, t *mapload.Table) error {
	if err := w.RestoreSession(m.world, m.Words); err != nil {
		return err
	}
	if h := w.Hash(); h != m.Hash {
		return fmt.Errorf("the host's world has the digest %#x, this one %#x", m.Hash, h)
	}
	mapload.BindMergeOperands(w, t)
	for i, id := range m.IDs {
		if i < len(m.Party) {
			m.Party[i].Positions = w.Positions(id)
		}
	}
	setPartyWords(partyEntered, w, m.Party, m.IDs, true)
	return nil
}

// seat puts m in place of the map ms has just started.
func (m *runningMap) seat(ms *Mission, t *mapload.Table) error {
	if err := m.restore(ms.World, t); err != nil {
		return err
	}
	ms.Party, ms.Start.IDs = m.Party, m.IDs
	ms.Start.Cells = make([]mapload.Cell, len(m.IDs))
	for i, id := range m.IDs {
		if e, ok := ms.World.Entity(id); ok {
			ms.Start.Cells[i] = mapload.Cell{X: e.X, Y: e.Y}
		}
	}
	return restoreActorManifest(ms, m.Actors)
}

// follow has the entering player's map take the host's World a last time, with
// what the map's opening wrote to it undone, and run the host's turns from it.
func (n *netSeat) follow(mw *mapWorld) error {
	if err := n.joined.restore(mw.world, mw.mission.table); err != nil {
		return err
	}
	mw.lockstep.nextTurn = n.joined.Turn
	mw.lockstep.takePace(n.joined.Pace + 1)
	mw.lockstep.receive()
	n.joined.Clocks.restore(mw)
	if at := n.joined.ReturnCell; at != nil {
		mw.mission.returnCells = map[uint32]mapload.Cell{n.local: *at}
	}
	mw.askAgain()
	if mw.view == nil {
		return nil
	}
	if n.joined.Returning {
		mw.postNameLine(welcomeBackLine, n.local, sessionNoticeLife)
	}
	if _, ids := partyOf(mw.mission.state, n.local); len(ids) > 0 {
		if e, ok := mw.world.Entity(ids[0]); ok {
			mw.view.SetStartView(image.Pt(int(e.X), int(e.Y)))
		}
	}
	mw.view.RestoreLightClock(mw.world.Tick())
	if mw.fog != nil {
		mw.refreshFog()
	}
	return nil
}

// admit takes player into the running schedule over t and answers the first
// turn he runs. The local packets of the turns not yet run go to him first.
func (s *turnSchedule) admit(player uint32, t TurnTransport) uint64 {
	s.receive()
	s.players = normalizeLockstepPlayers(append(s.players, player))
	s.transport, s.entering, s.enterTurn, s.level = t, player, 0, false
	if s.entries == nil {
		s.entries = map[uint32]uint32{}
	}
	s.entries[player]++
	s.slowPace()
	for turn := s.nextTurn; ; turn++ {
		pkt, ok := s.packets[turn][s.localSlot]
		if !ok {
			return s.nextTurn
		}
		_ = t.Send(pkt)
	}
}

// entry is how often slot was given to a player who entered the running map.
func (s *turnSchedule) entry(slot uint32) uint32 {
	if s == nil {
		return 0
	}
	return s.entries[slot]
}

// outside reports a turn that does not wait for slot, who enters later.
func (s *turnSchedule) outside(slot uint32, turn uint64) bool {
	return slot == s.entering && (s.enterTurn == 0 || turn < s.enterTurn)
}

// follows reports a local player who is not taken in yet.
func (s *turnSchedule) follows() bool { return s.localSlot == s.entering && s.enterTurn == 0 }

// callsIn is the host's word, once, that the entering player is level.
func (s *turnSchedule) callsIn() bool {
	if s.localSlot != s.host || s.entering == 0 || !s.level {
		return false
	}
	s.level = false
	return true
}

// takeIn is the turn of the host's word.
func (s *turnSchedule) takeIn(turn uint64) {
	if s.entering != 0 && s.enterTurn == 0 {
		s.enterTurn = turn + uint64(s.pace().delay)
		if s.localSlot == s.entering {
			s.sent = s.enterTurn - 1
		}
		s.hashes.add(s.entering)
	}
}

// add takes player into the ledger from the next digest on.
func (l *turnHashLedger) add(player uint32) {
	l.players = normalizeLockstepPlayers(append(l.players, player))
}

// followTurns is a frame of the entering player: he runs the turns he was sent
// and tells the host once none is left.
func (mw *mapWorld) followTurns() (ticks, applied int) {
	s := mw.lockstep
	for ticks < followTicksPerFrame {
		n, a := mw.tryLockstepTurn()
		ticks, applied = ticks+n, applied+a
		if n != 0 && s.follows() {
			continue
		}
		if n == 0 && s.end == SessionPlaying && !s.level {
			s.level = true
			_ = s.transport.Send(TurnPacket{Gen: s.gen, Player: s.localSlot, Enter: true})
		}
		break
	}
	return ticks, applied
}
