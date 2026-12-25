package game

import (
	"fmt"
	"image"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
	"againrom/pkg/town"
)

// An Inn row added as data, with a board, takes the board's page through the
// one page path; a row without a board does not.
func TestInnRowAsDataBuildsTheBoardPage(t *testing.T) {
	const mode town.InnMode = "testboard"
	hostInnProfiles[mode] = &innProfile{board: innBoard{plaques: "map-quests", awardCaption: map[int]int{1: 2}, awardColumns: 4}}
	defer delete(hostInnProfiles, mode)
	s := &townScreen{visit: &missionShopVisit{inn: mode}}
	if !s.questPage() {
		t.Fatal("a row with a board does not show the board page")
	}
	if got := s.pageBoard().awardColumns; got != 4 {
		t.Fatalf("award columns = %d, want 4", got)
	}
	other := 9
	if b := s.questListButton(town.ButtonSpec{Caption: &other}); *b.Caption != 9 {
		t.Fatalf("a caption the row does not name changed to %d", *b.Caption)
	}
	s.visit.inn = town.InnBank
	if s.questPage() {
		t.Fatal("a row without a board shows the board page")
	}
}

// An Inn row given its own board shows its page, captions, About quest and
// Exit through the session Inn's path.
func TestInnRowGivenABoardShowsItsPageCaptionsAndActions(t *testing.T) {
	const mode town.InnMode = "testboard"
	row := *hostInnProfiles[innSessionMode]
	row.board.awardColumns = 2
	row.board.awardCaption = map[int]int{mainSlotGetQuest: mainSlotAboutAward, mainSlotAboutQuest: mainSlotGetAward}
	hostInnProfiles[mode] = &row
	defer delete(hostInnProfiles, mode)
	c := visitCasesOf(67)[1]
	c.mapB = func(t *testing.T) []byte {
		return secondMissionMapOf(128, 128, secondMissionContent{gate: 2, level: 1,
			objects: []alm.Object{{X: 20<<8 | 0x80, Y: 20<<8 | 0x80, Kind: 67, Field0C: 1, Field12: 7}}})
	}
	v := visitEnter(t, c)
	s, w := v.f.townUI, v.f.live.world
	s.visit.inn = mode
	owner := s.visit.owner
	restore := func(q ...sim.InnQuest) {
		t.Helper()
		policy := w.CurrentPolicy()
		policy.ROM2.InnQuests = q
		if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
			t.Fatal(err)
		}
	}
	captions := func(r *town.RoomSpec) string {
		var out []string
		for _, b := range r.Buttons {
			b = s.questListButton(b)
			if b.Text != "" {
				out = append(out, b.Name+":"+b.Text)
				continue
			}
			if b.Caption == nil {
				out = append(out, b.Name+":-")
				continue
			}
			out = append(out, fmt.Sprintf("%s:%d", b.Name, *b.Caption))
		}
		return fmt.Sprint(out)
	}
	restore(sim.InnQuest{Kind: 1, State: 1, Owner: owner, Giver: 7, Subject: uint32(v.hero), Count: 1, Progress: 1, Reward: 1249, Ready: true})
	r := s.pageRoom(s.townDescription().Room(s.roomName()))
	if !s.MissionShopOpen() || !s.questPage() || !s.rewardPage() || r.Seats == nil || r.Seats.Columns != 2 {
		t.Fatalf("board page %v, reward page %v, grid %+v; want the reward list two to a row", s.questPage(), s.rewardPage(), r.Seats)
	}
	if got := captions(r); got != "[get:357 about:356 leave:232]" {
		t.Fatalf("reward list captions %s, want the row's swapped award captions", got)
	}
	restore(sim.InnQuest{Kind: 2, State: 3, Owner: owner, Giver: 7, Subject: 9, Count: 2}, sim.InnQuest{Kind: 2, State: 3, Owner: owner, Giver: 7, Subject: 9, Count: 3})
	r = s.pageRoom(s.townDescription().Room(s.roomName()))
	if got := captions(r); r.Seats == nil || r.Seats.Columns != 4 || got != "[get:351 about:352 leave:232]" {
		t.Fatalf("offer grid %+v, captions %s; want four cards under the room's own captions", r.Seats, got)
	}
	rec := addRoomSounds(v.f)
	if d, ok := s.composedTown(); ok {
		room := s.displayRoom()
		s.composed.art[d.Town+"/"+room] = &townRoomArt{scene: &town.Art{Frames: map[string][]image.Image{}}, page: recordPageArt(d.Room(room))}
	}
	d, room, ok := s.composedRoom()
	if !ok {
		t.Fatal("the row's board page is not a composed room")
	}
	addSceneSounds(v.f, d, room)
	s.SelectTownSquare(1)
	if s.composed.seat != 0 {
		t.Fatalf("choosing the first card selected seat %d", s.composed.seat)
	}
	s.visit.questText = lineText{row: questTextSource, body: []byte("#quest2\r\n<part=1>Kill several.<part=2>Done.\r\n"), ok: true}
	from := len(rec.requests)
	s.TownSquareButton(1)
	if s.TownBox() != "Kill several." || !requested(rec, from, "talk.wav") {
		t.Fatalf("About quest box %q, sounds %v; want the kind's description and talk.wav", s.TownBox(), rec.keys(from))
	}
	// A kind without a text opens the default one (R2-ENGINE-3856), and the held
	// quest nothing (R2-ENGINE-3930, R2-ENGINE-3931).
	s.CloseTownBox()
	s.visit.questText.body = []byte("#quest3\r\n<part=1>Other.\r\n")
	if s.TownSquareButton(1); s.TownBox() != dialogueDefaultText {
		t.Fatalf("About quest without a text shows %q, want %q", s.TownBox(), dialogueDefaultText)
	}
	s.CloseTownBox()
	restore(sim.InnQuest{Kind: 2, State: 0, Owner: owner, Giver: 7, Subject: 9, Count: 2})
	from = len(rec.requests)
	s.TownSquareButton(1)
	s.in.Words.QuestCancel = "Cancel quest"
	if got, want := captions(r), "[get:Cancel quest about:- leave:232]"; !s.holdsInnQuest() || s.TownBox() != "" || requested(rec, from, "talk.wav") || got != want {
		t.Fatalf("About over the held quest shows %q, sounds %v, captions %s; want nothing", s.TownBox(), rec.keys(from), got)
	}
	restore(sim.InnQuest{Kind: 2, State: 3, Owner: owner, Giver: 7, Subject: 9, Count: 2}, sim.InnQuest{Kind: 2, State: 3, Owner: owner, Giver: 7, Subject: 9, Count: 3})
	s.TownSquareButton(0)
	if s.visit.given != 0 {
		t.Fatalf("Get on the first card marks %d, want 0", s.visit.given)
	}
	s.ActivateTownSquare(1)
	if s.visit.given != -1 {
		t.Fatalf("a double click on the marked card leaves mark %d, want -1 as Get does", s.visit.given)
	}
	s.ActivateTownSquare(1)
	if s.visit.given != 0 {
		t.Fatalf("a double click on an offered card marks %d, want 0 as Get does", s.visit.given)
	}
	s.Back()
	taken := w.CurrentPolicy().ROM2.InnQuests
	if s.MissionShopOpen() || len(taken) != 1 || taken[0].State != 0 || taken[0].Count != 2 {
		t.Fatalf("Exit left %+v, want the GIVEN card's hunt of two open", taken)
	}
}
