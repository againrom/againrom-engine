package game

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/hostfile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// A first-game row is today's text and no reason; a second-game row is
// today's word and text.
func TestSaveRefusalTablesGiveTodaysAnswers(t *testing.T) {
	untyped := map[refusalCondition]struct{ word, text string }{
		refusedNoGame:         {"save.refused.no_game", "there is no game to save yet"},
		refusedCompleted:      {"save.refused.completed", "the campaign is complete; there is no save point after its ending"},
		refusedWorldMapReturn: {"save.refused.world_map_return", "return to the city before saving"},
		refusedListMap:        {"save.refused.list_map", "a map opened from the list is not a game and cannot be saved"},
		refusedPassage:        {"save.refused.passage", "the party is on its way to a mission; save inside it"},
	}
	typed := map[refusalCondition]string{
		refusedTalk:     "save.refused.talk",
		refusedNotice:   "save.refused.notice",
		refusedWorldMap: "save.refused.world_map",
		refusedLost:     "save.refused.lost",
		refusedHere:     "save.refused.here",
		refusedRoom:     "save.refused.room",
	}
	ru := words.For("russian")
	f := &FrontEnd{}
	f.Words.Engine = ru
	tables := []struct {
		name  string
		table *refusalTable
		rows  []refusalCondition
	}{
		{"first", firstRefusals, []refusalCondition{refusedNoGame, refusedCompleted, refusedWorldMapReturn, refusedListMap, refusedPassage}},
		{"second", secondRefusals, []refusalCondition{refusedCompleted, refusedWorldMapReturn, refusedListMap, refusedTalk, refusedNotice, refusedWorldMap, refusedLost, refusedHere, refusedPassage, refusedRoom}},
	}
	for _, tc := range tables {
		held := map[refusalCondition]bool{}
		for _, c := range tc.rows {
			held[c] = true
			err := tc.table.refuse(c)
			if !errors.Is(err, c) {
				t.Errorf("%s %d: errors.Is does not match its condition", tc.name, c)
			}
			if want, ok := untyped[c]; ok {
				_, reason := refusalReason(err)
				if err.Error() != want.text || reason || errors.Is(err, errSavingUnavailable) {
					t.Errorf("%s %d: %q reason %v unavailable %v, want %q and no reason", tc.name, c, err, reason, errors.Is(err, errSavingUnavailable), want.text)
				}
				if got, wantRu := f.playerSaveError(err).Error(), ru.Text(want.word); got != wantRu {
					t.Errorf("%s %d: dialog shows %q, want %q", tc.name, c, got, wantRu)
				}
				continue
			}
			word := typed[c]
			if word == "" || tc.name != "second" {
				t.Fatalf("%s %d: no expected row", tc.name, c)
			}
			r, reason := refusalReason(err)
			if !reason || r.reasonWord != word || err.Error() != "saving is not available for this game yet" || !errors.Is(err, errSavingUnavailable) {
				t.Errorf("%s %d: %q word %q unavailable %v, want %q", tc.name, c, err, r.reasonWord, errors.Is(err, errSavingUnavailable), word)
			}
			if got, want := f.playerSaveError(err).Error(), ru.Text(word); got != want {
				t.Errorf("%s %d: dialog shows %q, want %q", tc.name, c, got, want)
			}
		}
		for c := refusalCondition(0); c < refusalConditions; c++ {
			if !held[c] && tc.table[c] != (saveRefusal{}) {
				t.Errorf("%s holds a row for condition %d it does not refuse", tc.name, c)
			}
		}
	}
}

// refusingDisk takes no new file and answers with err.
type refusingDisk struct {
	hostfile.OS
	err error
}

func (d refusingDisk) CreateTemp(dir, _ string) (hostfile.TempFile, error) {
	return nil, &fs.PathError{Op: "open", Path: dir, Err: d.err}
}

type syncQuickPair struct {
	osNamedSaveFiles
	save, owner string
	wrote       bool
}

func (s *syncQuickPair) Replace(from, to string) error {
	if err := s.osNamedSaveFiles.Replace(from, to); err != nil {
		return err
	}
	if !s.wrote && sameSaveName(to, s.save) {
		s.wrote = true
		if err := os.WriteFile(s.save, []byte("outside save"), 0600); err != nil {
			return err
		}
		return os.WriteFile(s.owner, []byte("outside owner"), 0600)
	}
	return nil
}

// A save the disk does not take leaves the older save whole and no other
// file, and the player reads why in the language of the game.
func TestSaveTheDiskRefusesIsToldInTheGamesLanguage(t *testing.T) {
	ru := words.For("russian")
	f := &FrontEnd{}
	t.Run("quick pair changed during publication", func(t *testing.T) {
		store := SaveStore{Dir: t.TempDir()}
		raw := quickFixtureRaw(t)
		if err := writeQuickSave(store, nil, 0, 1, raw, nil); err != nil {
			t.Fatal(err)
		}
		stem := filepath.Join(store.Dir, string(quickSaveBase(0)))
		pair := syncQuickPair{save: stem + saveExtOf(raw), owner: stem + quickSlots.ownerExt}
		err := writeQuickSave(store, nil, 0, 2, withSlotLabel(t, raw, "new state"), &pair)
		var report *hostfile.RestoreReport
		if !errors.As(err, &report) {
			t.Fatalf("no rollback report: %v", err)
		}
		kept, globErr := filepath.Glob(filepath.Join(store.Dir, namedSaveStage))
		if globErr != nil || len(kept) != 1 {
			t.Fatalf("backups %v, %v", kept, globErr)
		}
		for path, want := range map[string]string{pair.save: "outside save", pair.owner: "outside owner", kept[0]: string(raw)} {
			if b, err := os.ReadFile(path); err != nil || string(b) != want {
				t.Fatalf("wrong bytes at %s: %v", path, err)
			}
		}
		rows := f.saveRows(store, OriginalStore{}, false)
		if len(rows) != 1 || rows[0].Name != localOriginalSaveToken(filepath.Base(kept[0])) || !strings.HasPrefix(rows[0].Label, "[Recovery]") {
			t.Fatalf("recovery rows: %+v", rows)
		}
		for _, book := range []words.Book{words.For(""), ru} {
			f.Words.Engine = book
			got := f.playerSaveError(err).Error()
			want := fmt.Sprintf(book.Text("save.refused.outside"), pair.save) + ". " + fmt.Sprintf(book.Text("save.earlierfile"), kept[0])
			if got != want {
				t.Errorf("rollback message %q for %s and %s", got, pair.save, kept[0])
			}
		}
	})
	f.Words.Engine = ru
	for _, tc := range []struct {
		err  error
		word string
	}{
		{diskFull[0], "save.refused.disk_full"},
		{fs.ErrPermission, "save.refused.read_only"},
		{fileHeld[0], "save.refused.file_held"},
		{fs.ErrNotExist, "save.refused.dir_gone"},
	} {
		dir := t.TempDir()
		older := dir + "/battle.sav"
		if err := os.WriteFile(older, []byte("older"), 0o600); err != nil {
			t.Fatal(err)
		}
		prepared, err := prepareNamedSave(dir, "battle", []namedSavePayload{{".sav", []byte("newer")}}, nil, refusingDisk{err: tc.err})
		if err != nil {
			t.Fatal(err)
		}
		_, err = prepared.Commit(true)
		worded := func(book words.Book) string {
			text := book.Text(tc.word)
			if strings.Contains(text, "%s") {
				return fmt.Sprintf(text, filepath.Base(prepared.Paths[0]))
			}
			return text
		}
		if got, want := f.playerSaveError(err).Error(), worded(ru); err == nil || got != want || got == worded(words.For("")) {
			t.Errorf("%s: the player reads %q, want %q", tc.word, got, want)
		}
		kept, err := os.ReadFile(older)
		entries, _ := os.ReadDir(dir)
		if err != nil || string(kept) != "older" || len(entries) != 1 {
			t.Errorf("%s: older save %q %v beside %d files", tc.word, kept, err, len(entries)-1)
		}
	}
}

// The rules return their game's rows; the first game's dialog keeps its text.
func TestSaveRefusalRoutesReadTheirTable(t *testing.T) {
	f := &FrontEnd{}
	if err := firstRefusals.townSavePoint(f); err != firstRefusals.refuse(refusedNoGame) {
		t.Fatalf("first-game town save point: %v", err)
	}
	if err := secondRefusals.townSavePoint(f); err != secondRefusals.refuse(refusedHere) {
		t.Fatalf("second-game town save point: %v", err)
	}
	if err := secondRefusals.exportable(Snapshot{}); err != secondRefusals.refuse(refusedHere) {
		t.Fatalf("second-game exportable with no bank: %v", err)
	}
	f.Words.Engine = words.For("")
	dir := t.TempDir()
	seams := f.SaveDialogSeams(SaveStore{Dir: dir}, OriginalStore{})
	if _, err := seams.Prepare(ui.SaveRequest{Admission: true}); err != nil {
		t.Fatalf("first-game admission: %v, want nil", err)
	}
	_, err := seams.Prepare(ui.SaveRequest{Directory: dir, Name: "refused", Format: ui.SaveSAV})
	if err == nil || err.Error() != "there is no game to save yet" {
		t.Fatalf("first-game named SAVE: %v, want today's text", err)
	}
}

// The first game's save point rules give its own answers: a closed town is
// no game, every snapshot is exportable, a town save of a completed
// campaign is refused, and a map capture over an open won notice records no
// notice, animation, motion or bank.
func TestFirstGameSaveRefusalsAndCaptureUnchanged(t *testing.T) {
	c := Campaign{Main: []int{30}, Last: map[int]bool{30: true}}
	f := &FrontEnd{InstallResources: InstallResources{Campaign: resolved(c, nil)}, CampaignSession: CampaignSession{Town: NewTown(c)}}
	rules := campaignOf(base.GameROM1)
	table := rules.refusals
	if table != firstRefusals {
		t.Fatal("first game reads another refusal table")
	}
	if err := table.townSavePoint(f); err != firstRefusals.refuse(refusedNoGame) {
		t.Fatalf("closed town: %v", err)
	}
	f.Town.open = true
	if err := table.townSavePoint(f); err != nil {
		t.Fatalf("open town: %v", err)
	}
	town := func() Snapshot {
		var s Snapshot
		snapshotTown(f.Town, &s, rules)
		return s
	}
	s := town()
	if s.second != nil {
		t.Fatal("first-game town captured second-campaign state")
	}
	if err := table.exportable(s); err != nil {
		t.Fatalf("town exportable: %v", err)
	}
	if err := table.exportable(Snapshot{Mission: 30, World: []byte{1}}); err != nil {
		t.Fatalf("mission exportable: %v", err)
	}
	if err := table.refuseCompleted(f, s); err != nil {
		t.Fatalf("town before the ending: %v", err)
	}
	f.Town.Won(30)
	s = town()
	if err := table.refuseCompleted(f, s); err != firstRefusals.refuse(refusedCompleted) {
		t.Fatalf("town after the ending: %v", err)
	}
	s.Mission = 30
	if err := table.refuseCompleted(f, s); err != nil {
		t.Fatalf("mission after the ending: %v", err)
	}
	f.live = &mapWorld{view: &ui.Viewer{}, mission: &missionNotices{open: true, delayedVictory: true, outcome: sim.OutcomeWon}}
	s = Snapshot{Mission: 30, noticeOpen: true}
	rules.captureMission(f, &s)
	if s.noticeOpen || s.victoryContinued || s.mapAnimation != nil || s.mapMotion != nil || s.liveBank != nil {
		t.Fatalf("first-game capture: notice %v continued %v animation %v motion %v bank %v", s.noticeOpen, s.victoryContinued, s.mapAnimation != nil, s.mapMotion != nil, s.liveBank != nil)
	}
}
