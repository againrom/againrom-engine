package game

import (
	"net"
	"slices"
	"testing"
	"time"

	"againrom/pkg/ui"
)

// Broken input, silence and a flood on the host's port end neither his window
// nor his map, take no place and hold no memory. A player who leaves the window
// gives his place back, one whose game only stands keeps it and the host reads
// that he waits, and a line that says nothing is lost.
func TestAHostGoesOnPastABadLine(t *testing.T) {
	guest, silence, beat := netGuestWait, netSilence, netBeat
	netGuestWait, netSilence, netBeat = 300*time.Millisecond, time.Second, 200*time.Millisecond
	defer func() { netGuestWait, netSilence, netBeat = guest, silence, beat }()

	s := openRulesSession(t, sessionEndCases()[1], [2]string{})
	dial := func(b []byte) net.Conn {
		t.Helper()
		c, err := net.Dial("tcp", s.address)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		_, _ = c.Write(b)
		return c
	}
	pass := func(what string, long time.Duration) {
		t.Helper()
		end := time.Now().Add(long)
		s.step(t, what, func() bool { return time.Now().After(end) })
	}
	// settle is longer than netGuestWait by a clear margin: that is how long a
	// stranger who says nothing holds his place, so a window that ends after it
	// sees the host once the silent one has been dropped and not while he still
	// stands. The window a check that nothing happened needs is the whole of it,
	// and the flood held and the line's wait are given the same one.
	const settle = 500 * time.Millisecond
	said := s.app[0].HeadlessMessage()
	for _, b := range [][]byte{[]byte("GET / HTTP/1.1\r\n\r\n"), {0, 0}, {255, 255, 255, 255, 1}, {0, 0, 0, 1, '{'}, nil} {
		dial(b)
		pass("a stranger's bytes", settle)
		if box, open := s.app[0].HeadlessConnection(); !open || !createLive(box) || s.app[0].HeadlessMessage() != said {
			t.Fatalf("after %q the host's window is open %v, %+v, and reads %q", b, open, box, s.app[0].HeadlessMessage())
		}
	}
	both := func() bool {
		box, _ := s.app[0].HeadlessConnection()
		return len(box.Players) == 2 && createLive(box)
	}
	answer := func(peer, at int) {
		t.Helper()
		if err := s.app[peer].HeadlessConnectionAnswer(at); err != nil {
			t.Fatal(err)
		}
	}
	answer(1, 1)
	s.step(t, "the player in the window", both)
	sessionKey(t, s.app[1], "escape")
	left := s.f[0].Words.Engine.Text("session.net.left")
	s.step(t, "the free place", func() bool {
		box, open := s.app[0].HeadlessConnection()
		return open && len(box.Players) < 2 && createLive(box) && s.app[0].HeadlessMessage() == left
	})
	answer(1, 1)
	s.step(t, "the player again", both)
	answer(0, 2)
	s.step(t, "the map", func() bool { return s.f[0].live != nil && s.f[1].live != nil })

	// Turns from far ahead are not kept.
	host, joined := s.f[0].live, s.f[1].live
	slot := sessionSeats()[1]
	for i := range uint64(2000) {
		_ = joined.lockstep.transport.Send(TurnPacket{Gen: joined.lockstep.gen, Turn: 1000 + i, Player: slot, HasHash: true, HashTurn: 1000 + i})
	}
	// He stands and his line lives: the host waits for him and reads so.
	// netWaitLine is the line's own delay, and the window is that and a settle
	// after it, which is still longer than netSilence: a peer that had stopped
	// beating would have been given up before the line was read.
	waits := s.f[0].Words.Engine.Text("session.net.waits")
	read := false
	for end := time.Now().Add(netWaitLine + settle); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if err := s.app[0].HeadlessStep(); err != nil {
			t.Fatal(err)
		}
		read = read || slices.ContainsFunc(host.view.MessageLines(), func(l ui.MessageLine) bool { return l.Text == waits })
	}
	if host.lockstep.alone() || !read {
		t.Fatalf("the host waits alone %v and has read %q %v", host.lockstep.alone(), waits, read)
	}
	if turns, sums := len(host.lockstep.packets), len(host.lockstep.hashes.byTurn); turns > 8 || sums > 8 {
		t.Fatalf("the host keeps %d turns and %d digests of a player far ahead", turns, sums)
	}

	_ = joined.lockstep.transport.Close()
	s.step(t, "the host alone", func() bool { return host.lockstep.alone() })

	// A flood waits on the wire until its packets are taken.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	flood, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer flood.Close()
	conn, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	door := newNetTransport(conn)
	defer door.Close()
	frame, err := encodeNetFrame(TurnPacket{Turn: 1, Player: slot})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for err := error(nil); err == nil; _, err = flood.Write(slices.Repeat(frame, 1000)) {
		}
	}()
	held := func() int {
		door.mu.Lock()
		defer door.mu.Unlock()
		return door.turns.size
	}
	s.step(t, "the flood", func() bool { return held() >= netQueueLimit })
	pass("the flood held", settle)
	if size := held(); size > netQueueLimit+len(frame) {
		t.Fatalf("the door holds %d bytes, want at most %d", size, netQueueLimit)
	}
	door.Drain()
	s.step(t, "the rest of the flood", func() bool { return held() >= netQueueLimit })

	// A line that says nothing is lost.
	mute, err := joinNet(l.Addr().String(), netJoinWait)
	if err != nil {
		t.Fatal(err)
	}
	defer mute.Close()
	at := host.world.Tick()
	s.step(t, "the silent line", func() bool { return mute.Err() != nil })
	s.step(t, "the host playing on", func() bool { return host.world.Tick() > at+8 })
	if host.lockstep.end != SessionPlaying {
		t.Fatalf("the host's session ended %d", host.lockstep.end)
	}
}
