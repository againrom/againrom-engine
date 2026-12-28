package game

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"againrom/pkg/sim"
)

// NetPort is the TCP port a hosted game listens on and a join dials when
// the address names none.
const NetPort = "7410"

const (
	// netFrameLimit bounds one frame a peer reads: a turn's commands and
	// deals, or a session start with its character file.
	netFrameLimit = 1 << 22
	// netCharacterLimit is the largest character file a session start
	// carries, both sent and read (the Russian server's refusal above
	// 65,535 bytes).
	netCharacterLimit = 0xffff
	// netExtendedLimit is the same bound of an extended character file; its
	// text form, four bytes for three, fits netFrameLimit.
	netExtendedLimit = 1 << 19
	// netQueueLimit bounds the frames that wait to be taken, in wire bytes: past
	// it the line is not read, and the peer's own system holds him back.
	netQueueLimit = 1 << 20
	// netBacklogLimit bounds, in the same bytes, the turns that wait while the
	// player is sent a running map: he can run none before he has it.
	netBacklogLimit = 1 << 25
	// netWritePart is how much of a frame one write takes.
	netWritePart = 1 << 12
	// netCloseDrain bounds how long a closed connection keeps reading.
	netCloseDrain = 2 * time.Second
	// netChatTextLimit, 255 characters of any width in UTF-8 (DIV-2546), and
	// netChatSenderLimit bound one chat line on the wire; netChatHistoryLimit
	// bounds how many chat lines a peer queues.
	netChatTextLimit    = 255 * utf8.UTFMax
	netChatSenderLimit  = 64
	netChatHistoryLimit = 64
)

// netSilence bounds the time a peer sends nothing or takes nothing of a write:
// then the line is lost. Each netBeat a line sends a beat, which the other
// answers, so a player who only stands or loads is not silent and the answer
// time is known (DIV-7358).
var netSilence, netBeat = 25 * time.Second, 500 * time.Millisecond

// netAnswer is the time one beat's answer took, and when it came.
type netAnswer struct {
	at   time.Time
	took time.Duration
}

// netQueue are packets that wait to be taken and their bytes on the wire.
type netQueue struct {
	pkts []TurnPacket
	size int
}

func (q *netQueue) add(pkt TurnPacket, size int) {
	q.pkts, q.size = append(q.pkts, pkt), q.size+size
}

// netTransport is the TurnTransport over one TCP connection between the
// host and the joined peer. Each packet is one frame: a four-byte
// big-endian length and the packet's JSON. Send delivers the local copy
// decoded from its own frame, so both engines apply the same bytes.
type netTransport struct {
	conn net.Conn
	// mu guards the queues and the error.
	mu sync.Mutex
	// out are the frames to write, and parts a running map's, which go while no
	// other frame waits: a slow line does not hold the turns. wake tells the
	// writer of a frame or the end, and written is closed after its last one.
	out, parts    [][]byte
	closing       bool
	wake, written chan struct{}

	turns, starts, files netQueue
	chats                []TurnPacket
	// fetching is that the peer sends a running map beside its turns.
	fetching bool
	// room tells the reader that packets were taken.
	room *sync.Cond
	err  error
	// silence and beat are netSilence and netBeat as the line was opened.
	silence, beat time.Duration
	// born starts the clock of the beats; heard is that of the last one answered,
	// answers the times of the last paceMemory, and pong the beat to answer.
	born     time.Time
	incoming incomingTraffic
	heard    time.Duration
	answers  []netAnswer
	pong     int64
	// choice numbers the last start that offered the peer a map, and sent is how
	// much of that map's file he was sent.
	choice uint32
	sent   int
}

// netFrame is a packet on the wire: the item marks JSON cannot see in a
// deal travel as the ordinals of the marked items in walk order.
type netFrame struct {
	TurnPacket
	InnMarks []int `json:",omitempty"`
	// HandMarks are the recorded objects, by the same ordinals.
	HandMarks []netHandMark `json:",omitempty"`
}

type netHandMark struct {
	At   int
	Mark uint32
}

// newNetTransport reads conn's frames until it closes.
func newNetTransport(conn net.Conn) *netTransport {
	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.SetKeepAliveConfig(net.KeepAliveConfig{Enable: true, Idle: 10 * time.Second, Interval: 5 * time.Second, Count: 3})
		_ = tcp.SetNoDelay(true)
	}
	t := &netTransport{conn: conn, wake: make(chan struct{}, 1), written: make(chan struct{}), silence: netSilence, beat: netBeat, born: time.Now()}
	t.room = sync.NewCond(&t.mu)
	go t.read()
	go t.write()
	return t
}

// write writes the waiting frames until the connection fails or is closed.
func (t *netTransport) write() {
	defer close(t.written)
	beat := time.NewTicker(t.beat)
	defer beat.Stop()
	var beaten time.Time
	for {
		t.mu.Lock()
		var frame []byte
		switch {
		case len(t.out) != 0 && (t.err == nil || t.closing):
			frame, t.out = t.out[0], t.out[1:]
		case t.err != nil:
			t.out, t.parts = nil, nil
			t.mu.Unlock()
			return
		case t.pong != 0:
			frame, _ = encodeNetFrame(TurnPacket{Pong: t.pong})
			t.pong = 0
		case time.Since(beaten) >= t.beat*9/10:
			beaten = time.Now()
			frame, _ = encodeNetFrame(TurnPacket{Ping: max(1, int64(time.Since(t.born)))})
		case len(t.parts) != 0:
			frame, t.parts = t.parts[0], t.parts[1:]
		}
		t.mu.Unlock()
		if frame == nil {
			select {
			case <-t.wake:
			case <-beat.C:
			}
			continue
		}
		// Each part has its own time, so a slow line may take long for a frame.
		for part := range slices.Chunk(frame, netWritePart) {
			_ = t.conn.SetWriteDeadline(time.Now().Add(t.silence))
			if _, err := t.conn.Write(part); err != nil {
				t.fail(err)
				return
			}
		}
	}
}

// signal wakes the writer.
func (t *netTransport) signal() {
	select {
	case t.wake <- struct{}{}:
	default:
	}
}

// dropParts forgets the parts of a running map not yet written.
func (t *netTransport) dropParts() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.parts = nil
}

func (t *netTransport) read() {
	r := bufio.NewReader(netLine{t})
	for {
		pkt, size, err := readNetFrame(r)
		if err != nil {
			t.fail(err)
			_ = t.conn.Close()
			return
		}
		t.mu.Lock()
		t.incoming.add(time.Since(t.born), size)
		for t.full() && !t.closing {
			t.room.Wait()
		}
		t.hearBeat(pkt)
		if !t.closing && (pkt.Player != 0 || pkt.Start != nil || pkt.Chat != nil || pkt.File != nil) {
			pkt.remote = true
			t.queue(pkt, size)
		}
		t.mu.Unlock()
	}
}

type incomingTraffic struct {
	seconds, bits, total, current, peak uint64
}

func (m *incomingTraffic) add(age time.Duration, size int) {
	seconds := uint64(age / time.Second)
	if seconds > m.seconds {
		m.total += m.bits
		m.peak = max(m.peak, m.bits)
		m.current = m.bits
		if seconds-m.seconds > 1 {
			m.current = 0
		}
		m.seconds, m.bits = seconds, 0
	}
	m.bits += uint64(size) * 8
}

func (t *netTransport) trafficRates() [3]uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	m := t.incoming
	m.add(time.Since(t.born), 0)
	return [3]uint64{m.current, m.total / max(1, m.seconds), m.peak}
}

// full reports that the reader waits until packets are taken; the caller holds
// mu.
func (t *netTransport) full() bool {
	if t.fetching {
		return t.turns.size >= netBacklogLimit || t.starts.size+t.files.size >= netQueueLimit
	}
	return t.turns.size+t.starts.size+t.files.size >= netQueueLimit
}

// fetch tells whether the peer sends a running map.
func (t *netTransport) fetch(on bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.fetching = on
	t.room.Signal()
}

// overrun reports more turns beside a running map than may wait for it.
func (t *netTransport) overrun() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.fetching && t.turns.size >= netBacklogLimit
}

// hearBeat has a beat answered and keeps the time of an answer; the caller holds
// mu.
func (t *netTransport) hearBeat(pkt TurnPacket) {
	now := time.Now()
	if pkt.Ping != 0 {
		t.pong = pkt.Ping
		t.signal()
	}
	if sent := time.Duration(pkt.Pong); sent > t.heard && sent <= now.Sub(t.born) {
		t.heard = sent
		t.forgetAnswers(now)
		t.answers = append(t.answers, netAnswer{now, now.Sub(t.born) - sent})
	}
}

// forgetAnswers drops the answers older than paceMemory; the caller holds mu.
func (t *netTransport) forgetAnswers(now time.Time) {
	t.answers = slices.DeleteFunc(t.answers, func(a netAnswer) bool { return now.Sub(a.at) > paceMemory })
}

// answerTime is the worst answer time of the last paceMemory, and at least how
// long the beat after the last one answered waits.
func (t *netTransport) answerTime() (time.Duration, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	t.forgetAnswers(now)
	if len(t.answers) == 0 {
		return 0, false
	}
	worst := now.Sub(t.born) - t.heard - 2*t.beat
	for _, a := range t.answers {
		worst = max(worst, a.took)
	}
	return worst, true
}

// netLine reads the connection and gives a silent peer netSilence; a closed one
// keeps the deadline Close set.
type netLine struct{ t *netTransport }

func (l netLine) Read(b []byte) (int, error) {
	l.t.mu.Lock()
	if !l.t.closing {
		_ = l.t.conn.SetReadDeadline(time.Now().Add(l.t.silence))
	}
	l.t.mu.Unlock()
	return l.t.conn.Read(b)
}

// queue puts pkt of size bytes with its kind; the caller holds mu.
func (t *netTransport) queue(pkt TurnPacket, size int) {
	switch {
	case pkt.Chat != nil:
		if len(t.chats) >= netChatHistoryLimit {
			t.chats = append(t.chats[1:], pkt)
		} else {
			t.chats = append(t.chats, pkt)
		}
	case pkt.File != nil:
		t.files.add(pkt, size)
	case pkt.Start != nil:
		t.starts.add(pkt, size)
	default:
		t.turns.add(pkt, size)
	}
}

func (t *netTransport) fail(err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.err == nil {
		t.err = err
	}
	t.signal()
}

// Send gives pkt to the writer; a turn packet is also queued locally. A
// connection that failed answers why, and Err tells of a later failure.
func (t *netTransport) Send(pkt TurnPacket) error {
	frame, err := encodeNetFrame(pkt)
	if err != nil {
		return err
	}
	if pkt.Start == nil && pkt.Chat == nil && pkt.File == nil {
		own, err := decodeNetFrame(frame[4:])
		if err != nil {
			return err
		}
		t.mu.Lock()
		t.queue(own, 0)
		t.mu.Unlock()
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.err != nil {
		return t.err
	}
	if pkt.File != nil && pkt.File.Name == netWorldFile {
		t.parts = append(t.parts, frame)
	} else {
		t.out = append(t.out, frame)
	}
	t.signal()
	return nil
}

// Drain returns the waiting turn packets in arrival order.
func (t *netTransport) Drain() []TurnPacket {
	return t.takeAll(&t.turns)
}

// takeAll empties q and lets the reader go on.
func (t *netTransport) takeAll(q *netQueue) []TurnPacket {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := q.pkts
	*q = netQueue{}
	t.room.Signal()
	return out
}

// takeStarts returns the waiting session starts in arrival order.
func (t *netTransport) takeStarts() []TurnPacket {
	return t.takeAll(&t.starts)
}

// takeFiles returns the waiting map file packets in arrival order.
func (t *netTransport) takeFiles() []TurnPacket {
	return t.takeAll(&t.files)
}

// offer sends pkt, a start that names a map, as a new choice: the peer may ask
// for that map's file from its beginning, and nothing of an earlier choice
// still on the way counts.
func (t *netTransport) offer(pkt TurnPacket) error {
	st := *pkt.Start
	t.choice, t.sent = t.choice+1, 0
	st.Choice, pkt.Start = t.choice, &st
	return t.Send(pkt)
}

// asks reports a request m of the last choice that goes on where the peer's last
// answer ended. Each part is sent once a choice, so no peer has a file read and
// sent without an end.
func (t *netTransport) asks(m NetMapFile) bool {
	return m.Choice == t.choice && m.Offset >= t.sent
}

// answer sends the peer the part he asked for.
func (t *netTransport) answer(pkt TurnPacket) error {
	t.sent = pkt.File.Offset + len(pkt.File.Data)
	return t.Send(pkt)
}

// takeChats returns the waiting chat packets in arrival order.
func (t *netTransport) takeChats(gen uint32, lobby bool) []TurnPacket {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []TurnPacket
	kept := t.chats[:0]
	for _, p := range t.chats {
		switch {
		case p.Gen > gen || p.Gen == gen && lobby && !p.Chat.Lobby:
			kept = append(kept, p)
		case p.Gen == gen && p.Chat.Lobby == lobby:
			out = append(out, p)
		}
	}
	t.chats = kept
	return out
}

// chatCarrier is a turn transport that also carries chat lines outside the
// turn schedule.
type chatCarrier interface {
	Send(pkt TurnPacket) error
	takeChats(gen uint32, lobby bool) []TurnPacket
}

// chatLine is one chat line and the slot of the player who sent it. Where the
// line is shown the slot gives his name, or name does, his who has gone.
type chatLine struct {
	from uint32
	text string
	name string
}

// sendChat sends line to the other players over t. sender is the name a packet
// of the connect window carries besides the slot; a packet of the map has none.
func sendChat(t chatCarrier, line chatLine, sender string, gen uint32, lobby bool) error {
	return t.Send(TurnPacket{Gen: gen, Player: line.from, Chat: &NetChat{Lobby: lobby, Sender: sender, Text: line.text}})
}

// newChatLine is text of the player in slot from, cut to what a packet carries.
func newChatLine(from uint32, text string) chatLine {
	return chatLine{from: from, text: trimUTF8Bytes(text, netChatTextLimit)}
}

// drainChats takes the waiting chat lines of the players other than self.
func drainChats(t chatCarrier, self, gen uint32, lobby bool) []chatLine {
	var lines []chatLine
	for _, p := range t.takeChats(gen, lobby) {
		if p.Chat != nil && p.Player != self {
			lines = append(lines, chatLine{from: p.Player, text: p.Chat.Text})
		}
	}
	return lines
}

// startAfter reports a waiting start of a map after generation gen.
func (t *netTransport) startAfter(gen uint32) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.ContainsFunc(t.starts.pkts, func(p TurnPacket) bool { return p.Start.Gen > gen })
}

// takePeerEnd drops older packets and reports a refusal or departure before
// the map opens, else SessionPlaying. Turns at gen or later stay queued.
func (t *netTransport) takePeerEnd(gen, self uint32) SessionEnd {
	t.mu.Lock()
	defer t.mu.Unlock()
	kept := t.turns.pkts[:0]
	end := SessionPlaying
	for _, p := range t.turns.pkts {
		if p.Gen < gen {
			continue
		}
		switch p.End {
		case SessionLeft, SessionNoMap, SessionFull, SessionOver, SessionRefused, SessionKicked, SessionTooStrong, SessionTooWeak, SessionNameTaken:
			if p.Player != self && (p.End != SessionKicked || p.Out == self) {
				end = p.End
				continue
			}
		}
		kept = append(kept, p)
	}
	if t.turns.pkts = kept; len(kept) == 0 {
		t.turns.size = 0
		t.room.Signal()
	}
	return end
}

func trimUTF8Bytes(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	out := 0
	for i := range s {
		if i > limit {
			break
		}
		out = i
	}
	return s[:out]
}

// Err is why the connection carries no more frames, nil while it does.
func (t *netTransport) Err() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.err
}

// Close ends the connection once the waiting frames are written, but for the
// parts of a running map, or after netCloseDrain. A TCP connection is closed on the write side
// only and the reader drains what the peer still sends until the peer's end
// or a short deadline, then closes it: closing at once with unread data
// would reset the connection and the peer could lose the last packet sent,
// a leave, and read the close as a lost connection.
func (t *netTransport) Close() error {
	t.mu.Lock()
	t.closing = true
	t.room.Signal()
	t.mu.Unlock()
	t.fail(net.ErrClosed)
	select {
	case <-t.written:
	case <-time.After(netCloseDrain):
	}
	if tcp, ok := t.conn.(*net.TCPConn); ok {
		if tcp.CloseWrite() == nil {
			return tcp.SetReadDeadline(time.Now().Add(netCloseDrain))
		}
	}
	return t.conn.Close()
}

// checkNetCharacter refuses a character file longer than a session start
// carries of its form. A first-game file with the archived hero is held to the
// extended file's bound, as its writer holds it.
func checkNetCharacter(doc []byte) error {
	limit := netCharacterLimit
	if len(doc) > limit && holdsGraph(doc) {
		limit = netExtendedLimit
	}
	if len(doc) > limit {
		return fmt.Errorf("the character file holds %d bytes, more than %d", len(doc), limit)
	}
	return nil
}

func encodeNetFrame(pkt TurnPacket) ([]byte, error) {
	if pkt.Start != nil {
		if err := checkNetCharacter(pkt.Start.Character); err != nil {
			return nil, err
		}
	}
	if pkt.Chat != nil && (len(pkt.Chat.Text) > netChatTextLimit || len(pkt.Chat.Sender) > netChatSenderLimit) {
		return nil, fmt.Errorf("a chat line of %d/%d bytes is larger than %d/%d", len(pkt.Chat.Sender), len(pkt.Chat.Text), netChatSenderLimit, netChatTextLimit)
	}
	f := netFrame{TurnPacket: pkt}
	n := 0
	walkDealItems(&pkt, func(v sim.ItemInstance) sim.ItemInstance {
		if v.InnMarked() {
			f.InnMarks = append(f.InnMarks, n)
		}
		if m := v.HandMark(); m != 0 {
			f.HandMarks = append(f.HandMarks, netHandMark{At: n, Mark: m})
		}
		n++
		return v
	})
	body, err := json.Marshal(f)
	if err != nil {
		return nil, err
	}
	if len(body) > netFrameLimit {
		return nil, fmt.Errorf("a packet of %d bytes is larger than %d", len(body), netFrameLimit)
	}
	return append(binary.BigEndian.AppendUint32(make([]byte, 0, 4+len(body)), uint32(len(body))), body...), nil
}

// readNetFrame is the next packet on r and its bytes on the wire.
func readNetFrame(r io.Reader) (TurnPacket, int, error) {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return TurnPacket{}, 0, err
	}
	n := binary.BigEndian.Uint32(head[:])
	if n > netFrameLimit {
		return TurnPacket{}, 0, fmt.Errorf("a packet of %d bytes is larger than %d", n, netFrameLimit)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return TurnPacket{}, 0, err
	}
	pkt, err := decodeNetFrame(body)
	return pkt, len(head) + len(body), err
}

func decodeNetFrame(body []byte) (TurnPacket, error) {
	var f netFrame
	if err := json.Unmarshal(body, &f); err != nil {
		return TurnPacket{}, err
	}
	pkt := f.TurnPacket
	if pkt.Start != nil {
		if err := checkNetCharacter(pkt.Start.Character); err != nil {
			return TurnPacket{}, err
		}
		if err := pkt.Start.Rules.check(); err != nil {
			return TurnPacket{}, err
		}
	}
	if pkt.Chat != nil && (len(pkt.Chat.Text) > netChatTextLimit || len(pkt.Chat.Sender) > netChatSenderLimit) {
		return TurnPacket{}, fmt.Errorf("a chat line of %d/%d bytes is larger than %d/%d", len(pkt.Chat.Sender), len(pkt.Chat.Text), netChatSenderLimit, netChatTextLimit)
	}
	n := 0
	hand := map[int]uint32{}
	for _, m := range f.HandMarks {
		hand[m.At] = m.Mark
	}
	walkDealItems(&pkt, func(v sim.ItemInstance) sim.ItemInstance {
		v = v.WithInnMarked(slices.Contains(f.InnMarks, n)).WithHandMark(hand[n])
		n++
		return v
	})
	return pkt, nil
}

// walkDealItems visits every item a packet's deals carry, in ascending ticket
// order, each deal's lists in field order; an item whose marks visit answers
// changed takes the answer.
func walkDealItems(pkt *TurnPacket, visit func(sim.ItemInstance) sim.ItemInstance) {
	changed := func(a, b sim.ItemInstance) bool {
		return a.InnMarked() != b.InnMarked() || a.HandMark() != b.HandMark()
	}
	stack := func(s *sim.ItemStack) {
		if v := visit(s.Instance()); changed(v, s.Instance()) {
			*s = sim.StackItem(v, s.Count)
		}
	}
	item := func(i *sim.ItemInstance) {
		if v := visit(*i); changed(v, *i) {
			*i = v
		}
	}
	guard := func(g *sim.DealGuard) {
		if g == nil {
			return
		}
		for i := range g.Carried {
			stack(&g.Carried[i])
		}
		for i := range sim.Worn(&g.Equipped) {
			item(&g.Equipped[i])
		}
		for i := range g.Positions {
			item(&g.Positions[i].Item)
		}
	}
	taken := func(takes []sim.PackTake) {
		for _, t := range takes {
			guard(t.Guard)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(pkt.Trades)) {
		d := pkt.Trades[k]
		for i := range d.Bought {
			stack(&d.Bought[i])
		}
		guard(d.Guard)
		taken(d.Taken)
	}
	for _, k := range slices.Sorted(maps.Keys(pkt.Wears)) {
		d := pkt.Wears[k]
		for i := range d.Bought {
			stack(&d.Bought[i])
		}
		for i := range d.Steps {
			item(&d.Steps[i].Item)
		}
		guard(d.Guard)
		taken(d.Taken)
	}
}

// hostNet listens at address for the one peer that joins; an address
// without a port takes NetPort, and 0.0.0.0 is every interface.
func hostNet(address string) (net.Listener, error) {
	return net.Listen("tcp", netAddress(address))
}

// joinNet dials the host at address within wait.
func joinNet(address string, wait time.Duration) (*netTransport, error) {
	if address == "" {
		return nil, errors.New("no host address")
	}
	conn, err := net.DialTimeout("tcp", netAddress(address), wait)
	if err != nil {
		return nil, err
	}
	return newNetTransport(conn), nil
}

// netAddress is address with NetPort where it names no port.
func netAddress(address string) string {
	if _, _, err := net.SplitHostPort(address); err == nil {
		return address
	}
	return net.JoinHostPort(address, NetPort)
}
