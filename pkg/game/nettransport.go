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
	netFrameLimit = 1 << 20
	// netCharacterLimit is the largest character file a session start
	// carries, both sent and read (the Russian server's refusal above
	// 65,535 bytes).
	netCharacterLimit = 0xffff
	// netExtendedLimit is the same bound of an extended character file; its
	// text form, four bytes for three, fits netFrameLimit.
	netExtendedLimit = 1 << 19
	// netWriteWait bounds one write, so a peer that stopped reading ends
	// the session rather than holding the game.
	netWriteWait = 10 * time.Second
	// netCloseDrain bounds how long a closed connection keeps reading.
	netCloseDrain = 2 * time.Second
	// netChatTextLimit, 255 characters of any width (R2-ENGINE-6121), and
	// netChatSenderLimit bound one chat line on the wire; netChatHistoryLimit
	// bounds how many chat lines a peer queues.
	netChatTextLimit    = 255 * utf8.UTFMax
	netChatSenderLimit  = 64
	netChatHistoryLimit = 64
)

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

	turns  []TurnPacket
	starts []TurnPacket
	chats  []TurnPacket
	files  []TurnPacket
	err    error
}

// netFrame is a packet on the wire: the item marks JSON cannot see in a
// deal travel as the ordinals of the marked items in walk order.
type netFrame struct {
	TurnPacket
	InnMarks []int `json:",omitempty"`
}

// newNetTransport reads conn's frames until it closes.
func newNetTransport(conn net.Conn) *netTransport {
	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.SetKeepAliveConfig(net.KeepAliveConfig{Enable: true, Idle: 10 * time.Second, Interval: 5 * time.Second, Count: 3})
		_ = tcp.SetNoDelay(true)
	}
	t := &netTransport{conn: conn, wake: make(chan struct{}, 1), written: make(chan struct{})}
	go t.read()
	go t.write()
	return t
}

// write writes the waiting frames until the connection fails or is closed.
func (t *netTransport) write() {
	defer close(t.written)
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
		case len(t.parts) != 0:
			frame, t.parts = t.parts[0], t.parts[1:]
		}
		t.mu.Unlock()
		if frame == nil {
			<-t.wake
			continue
		}
		_ = t.conn.SetWriteDeadline(time.Now().Add(netWriteWait))
		if _, err := t.conn.Write(frame); err != nil {
			t.fail(err)
			return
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
	r := bufio.NewReader(t.conn)
	for {
		pkt, err := readNetFrame(r)
		if err != nil {
			t.fail(err)
			_ = t.conn.Close()
			return
		}
		t.queue(pkt)
	}
}

func (t *netTransport) queue(pkt TurnPacket) {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case pkt.Chat != nil:
		if len(t.chats) >= netChatHistoryLimit {
			t.chats = append(t.chats[1:], pkt)
		} else {
			t.chats = append(t.chats, pkt)
		}
	case pkt.File != nil:
		t.files = append(t.files, pkt)
	case pkt.Start != nil:
		t.starts = append(t.starts, pkt)
	default:
		t.turns = append(t.turns, pkt)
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
		t.queue(own)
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
	t.mu.Lock()
	defer t.mu.Unlock()
	out := t.turns
	t.turns = nil
	return out
}

// takeStarts returns the waiting session starts in arrival order.
func (t *netTransport) takeStarts() []TurnPacket {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := t.starts
	t.starts = nil
	return out
}

// takeFiles returns the waiting map file packets in arrival order.
func (t *netTransport) takeFiles() []TurnPacket {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := t.files
	t.files = nil
	return out
}

// takeChats returns the waiting chat packets in arrival order.
func (t *netTransport) takeChats() []TurnPacket {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := t.chats
	t.chats = nil
	return out
}

// chatCarrier is a turn transport that also carries chat lines outside the
// turn schedule.
type chatCarrier interface {
	Send(pkt TurnPacket) error
	takeChats() []TurnPacket
}

// chatLine is one chat line and the slot of the player who sent it. Where the
// line is shown the slot gives his name.
type chatLine struct {
	from uint32
	text string
}

// sendChat sends line to the other players over t. sender is the name a packet
// of the connect window carries besides the slot; a packet of the map has none.
func sendChat(t chatCarrier, line chatLine, sender string) error {
	return t.Send(TurnPacket{Player: line.from, Chat: &NetChat{Sender: sender, Text: line.text}})
}

// newChatLine is text of the player in slot from, cut to what a packet carries.
func newChatLine(from uint32, text string) chatLine {
	return chatLine{from: from, text: trimUTF8Bytes(text, netChatTextLimit)}
}

// drainChats takes the waiting chat lines of the players other than self.
func drainChats(t chatCarrier, self uint32) []chatLine {
	var lines []chatLine
	for _, p := range t.takeChats() {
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
	return slices.ContainsFunc(t.starts, func(p TurnPacket) bool { return p.Start.Gen > gen })
}

// takePeerEnd drops turn packets from older generations and answers why the
// peer ended the game before its map at gen or later: SessionLeft,
// SessionNoMap, SessionFull, SessionOver, SessionRefused or SessionKicked, or
// SessionPlaying for no end. Current-generation turn packets stay queued for
// the next map's lockstep.
func (t *netTransport) takePeerEnd(gen, self uint32) SessionEnd {
	t.mu.Lock()
	defer t.mu.Unlock()
	kept := t.turns[:0]
	end := SessionPlaying
	for _, p := range t.turns {
		if p.Gen < gen {
			continue
		}
		switch p.End {
		case SessionLeft, SessionNoMap, SessionFull, SessionOver, SessionRefused, SessionKicked:
			if p.Player != self && (p.End != SessionKicked || p.Out == self) {
				end = p.End
				continue
			}
		}
		kept = append(kept, p)
	}
	t.turns = kept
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
// carries of its form.
func checkNetCharacter(doc []byte) error {
	limit := netCharacterLimit
	if isExtendedCharacter(doc) {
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
	walkDealItems(&pkt, func(marked bool) bool {
		if marked {
			f.InnMarks = append(f.InnMarks, n)
		}
		n++
		return marked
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

func readNetFrame(r io.Reader) (TurnPacket, error) {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return TurnPacket{}, err
	}
	n := binary.BigEndian.Uint32(head[:])
	if n > netFrameLimit {
		return TurnPacket{}, fmt.Errorf("a packet of %d bytes is larger than %d", n, netFrameLimit)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return TurnPacket{}, err
	}
	return decodeNetFrame(body)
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
	walkDealItems(&pkt, func(bool) bool {
		marked := slices.Contains(f.InnMarks, n)
		n++
		return marked
	})
	return pkt, nil
}

// walkDealItems visits the Inn mark of every item a packet's deals carry,
// in ascending ticket order, each deal's lists in field order; an item
// whose mark visit answers changed takes the answer.
func walkDealItems(pkt *TurnPacket, visit func(marked bool) bool) {
	stack := func(s *sim.ItemStack) {
		if m := s.Instance().InnMarked(); visit(m) != m {
			*s = sim.StackItem(s.Instance().WithInnMarked(!m), s.Count)
		}
	}
	item := func(i *sim.ItemInstance) {
		if m := i.InnMarked(); visit(m) != m {
			*i = i.WithInnMarked(!m)
		}
	}
	guard := func(g *sim.DealGuard) {
		if g == nil {
			return
		}
		for i := range g.Carried {
			stack(&g.Carried[i])
		}
		for i := range g.Equipped {
			item(&g.Equipped[i])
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
