package game

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// A joined player who has the host's map without its dialogues is sent both.
// His hero raises the dialogue: he reads the host's words with the choice, the
// host reads them without it, and the reply counts in both worlds.
func TestAJoinedPlayerAnswersADialogueOfTheHostsMap(t *testing.T) {
	c := sessionEndCases()[0]
	c.mapB = func(t *testing.T) []byte {
		b := synth.ALM(synth.ALMOptions{Width: 40, Height: 40, Name: "Arena", Players: []synth.ALMPlayer{{}, {Control: 1}},
			Type7Payload: scriptPayload([]scriptNode{
				{label: "Drop location", opcode: dropActionOpcode, id: 99, values: []uint32{16, 16}, tags: []uint32{5, 6}},
				{label: "elder", opcode: 2, id: 20, values: []uint32{1, 1}, tags: []uint32{1, 1}},
				{label: "Set141", opcode: 3, id: 12, values: []uint32{141, 3}, tags: []uint32{1, 1}},
			}, []scriptNode{
				{label: "near", opcode: 15, id: 1, values: []uint32{sessionSeats()[1], 16, 16}, tags: []uint32{3, 5, 6}},
				{label: "Twenty", opcode: 0x10002, id: 2, values: []uint32{20}, tags: []uint32{1}},
			})})
		binary.LittleEndian.PutUint32(b[alm.FileHeaderSize+alm.RecordHeaderSize+alm.MetaWord70:], 2)
		b, err := alm.AppendScriptRecord(b, alm.ScriptRecord{Variables: 150, Triggers: []alm.ScriptTrigger{
			{Name: "Ask", Once: 1, Group: []uint32{0}, Left: []uint32{1}, Right: []uint32{2}, Cmp: []uint32{uint32(sim.ScriptCmpLT)}, Acts: []uint32{20}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	s := &rulesSession{}
	var files [2]sessionFile
	for i := range s.f {
		s.f[i], s.app[i], s.dir[i] = sessionApp(t, c)
		files[i] = sessionFile{store: CharacterStore{Dir: filepath.Dir(s.dir[i]), Now: sessionNow}, row: s.f[i].files().characters, name: c.file}
	}
	at := mod.MissionPlace{Map: c.mapAt}.Dialogs() + "/elder.toml"
	const talk = `[[node]]
id = 10
en = "Welcome."

[[reply]]
en = "Which way?"
next = 1

[[reply]]
en = "Leave."

` + savedDialogue
	s.f[0].Archives.Loose.Overlay(at, func() ([]byte, error) { return []byte(talk), nil })
	h, err := s.f[0].hostGame(files[0], c.mapAt, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	h.(*netGame).self.Name = sessionHostName
	defer h.Close()
	j, err := s.f[1].joinGame(files[1], h.(*netGame).listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	for end := time.Now().Add(20 * time.Second); s.f[0].live == nil || s.f[1].live == nil; time.Sleep(time.Millisecond) {
		host, guest := h.Lobby(), j.Lobby()
		if host.Refused != "" || guest.Refused != "" || time.Now().After(end) {
			t.Fatalf("the map did not open: host %q, joined player %q", host.Refused, guest.Refused)
		}
		if host.Ready && len(host.Players) == 2 {
			h.Start()
		}
		if s.f[0].live == nil && host.Open != nil {
			if err := s.app[0].OpenMission(host.Open); err != nil {
				t.Fatal(err)
			}
		}
		if s.f[1].live == nil && guest.Open != nil {
			if err := s.app[1].OpenMission(guest.Open); err != nil {
				t.Fatal(err)
			}
		}
	}
	kept := filepath.Join(keptMapDir(files[1].store), keptMapName(c.mapAt, h.(*netGame).self.MapSum))
	if b, err := os.ReadFile(filepath.Join(mod.MissionPlace{Map: kept}.Dialogs(), "elder.toml")); err != nil || string(b) != talk {
		t.Errorf("the profile keeps %d bytes of the dialogue beside the map (%v)", len(b), err)
	}
	host, guest := s.f[0].live, s.f[1].live
	for _, peer := range []*mapWorld{host, guest} {
		for i := range peer.mission.state.Party {
			p := &peer.mission.state.Party[i]
			p.Mage = p.Owner == sessionSeats()[1]
			p.FigureDir = string(data.FigureDirFor(p.Mage, p.Mage))
		}
	}
	for range 20 {
		if s.turns(t, 1); host.mission.open && guest.mission.open {
			break
		}
	}
	if w := guest.mission.dialogue; !guest.mission.open || !w.asks() || w.watch || len(w.rows) != 2 {
		t.Fatalf("the player whose hero raised the dialogue has open %v, %+v", guest.mission.open, w)
	}
	if w := host.mission.dialogue; !host.mission.open || !w.asks() || !w.watch || len(w.rows) != 0 {
		t.Fatalf("the other player has open %v, %+v", host.mission.open, w)
	}
	for _, peer := range []*mapWorld{host, guest} {
		peer.observeScriptMessages([]int32{peer.mission.turn.open.Event})
		if len(peer.mission.pendingMessages) != 0 {
			t.Fatalf("repeated question queued behind itself: %v", peer.mission.pendingMessages)
		}
		if a := peer.mission.dialogueAudience; !a.HeroMage || !a.HeroFemale {
			t.Fatal("dialogue did not use the guest hero")
		}
	}
	guest.followReply(1)
	s.turns(t, 2*LockstepCommandDelay)
	for _, peer := range []*mapWorld{host, guest} {
		if w := peer.mission.dialogue; w == nil || w.at != 1 || w.watch != (peer == host) || peer.mission.turn.open.Taken != 0 {
			t.Fatalf("navigation on slot %d: %+v", peer.localSlot, peer.mission.turn.open)
		}
	}
	guest.followReply(1)
	s.turns(t, 2*LockstepCommandDelay)
	if h, g := host.world.ScriptRegister(141), guest.world.ScriptRegister(141); h != 3 || g != 3 || host.mission.open || guest.mission.open {
		t.Errorf("after the reply the variable is %d and %d, want 3; a page is open %v and %v", h, g, host.mission.open, guest.mission.open)
	}
}

func TestSentMapSkipsOnlyTheReservedDialogue(t *testing.T) {
	const source = "maps/visit.almx"
	b := synth.ALM(synth.ALMOptions{Width: 32, Height: 32, Type7Payload: scriptPayload([]scriptNode{
		{label: "con", opcode: 2, id: 1, values: []uint32{1, 1}, tags: []uint32{1, 1}},
		{label: "elder", opcode: 2, id: 2, values: []uint32{1, 1}, tags: []uint32{1, 1}},
	}, nil)})
	b, err := alm.AppendScriptRecord(b, alm.ScriptRecord{Variables: 150})
	if err != nil {
		t.Fatal(err)
	}
	dir := mod.MissionPlace{Map: source}.Dialogs()
	files := withDialogues(b, source, mapSource{
		dir + "/con.toml":   []byte(savedDialogue),
		dir + "/elder.toml": []byte(savedDialogue),
	})
	got, err := splitMapFiles(files.whole(), len(b))
	if err != nil || len(got.dialogs) != 1 || string(got.dialogs["elder"]) != savedDialogue {
		t.Fatalf("want only elder, got %d dialogues (%v)", len(got.dialogs), err)
	}
	files.dialogs["con"] = []byte(savedDialogue)
	if _, err := splitMapFiles(files.whole(), len(b)); err == nil {
		t.Fatal("receiver accepted a reserved file name")
	}
}

// A reply that only turns the page does not take the dialogue of a session, so
// whoever answers after its player is lost starts from the first page. A reply
// with an effect takes it, and so does the end of the talk.
func TestATurnedPageDoesNotTakeTheDialogue(t *testing.T) {
	const mark = 120
	self := sessionSeats()[1]
	nodes := []mod.DialogueNode{
		{ID: 1, Replies: []mod.DialogueReply{{Next: 2}}},
		{ID: 2, Replies: []mod.DialogueReply{{Next: 3, Once: true, Mark: mark}}},
		{ID: 3},
	}
	for _, who := range []uint32{self, 0} {
		d := sim.RaisedDialogue{Event: 5000, Raised: 7, Who: who}
		mw := &mapWorld{localSlot: self, mission: &missionNotices{}}
		m := mw.mission
		m.turn.open = d
		turned := func() *talkWalk {
			t.Helper()
			mw.pending = nil
			w := mw.mapWalk(nodes)
			w.spent = func(mod.DialogueReply) bool { return false }
			m.dialogue = w
			w.show(1)
			if next := w.follow(1); next != 2 || len(mw.pending) != 0 {
				t.Fatalf("player %d: the first reply leads to page %d and sends %+v, want page 2 and nothing", who, next, mw.pending)
			}
			w.show(2)
			return w
		}
		w := turned()
		w.follow(1)
		mw.endTalk()
		if want := []sim.Command{sim.AnswerDialogue(self, d), sim.OfAnswer(sim.SetVariable(mark, 1), self, d)}; !slices.Equal(mw.pending, want) {
			t.Errorf("player %d: the reply with a mark sends %+v, want %+v", who, mw.pending, want)
		}
		turned()
		mw.endTalk()
		if want := []sim.Command{sim.AnswerDialogue(self, d)}; !slices.Equal(mw.pending, want) {
			t.Errorf("player %d: the talk left on its second page sends %+v, want %+v", who, mw.pending, want)
		}
	}
}
