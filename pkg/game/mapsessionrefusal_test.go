package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/random"
	"againrom/pkg/ui"
)

func TestReusedCharacterCannotReceiveAnOlderSession(t *testing.T) {
	for _, c := range sessionCases() {
		f, _, dir := sessionApp(t, c)
		file := sessionFile{store: CharacterStore{Dir: filepath.Dir(dir)}, row: f.files().characters, name: c.file, locks: characterLocks{}}
		g, err := f.newNetGame(file, true)
		if err != nil {
			t.Fatal(err)
		}
		g.setMap(c.mapAt)
		old, err := f.enteringCharacter(file)
		if err != nil {
			t.Fatal(err)
		}
		other := old
		other.result.Name = "Birch"
		_, replacement, err := f.writeCharacter(file.row, file.store, other, c.file)
		if err != nil {
			t.Fatal(err)
		}
		g.Start()
		if g.open != nil || g.refused == "" || g.refused != f.Words.Engine.Text("characters.changed") || len(file.locks) != 0 {
			t.Fatal("stale offer admitted or character still held")
		}
		if _, _, err := f.writeCharacter(file.row, file.store, old, c.file); err == nil {
			t.Fatal("old session replaced another character")
		}
		if got, err := os.ReadFile(filepath.Join(dir, c.file)); err != nil || !slices.Equal(got, replacement) {
			t.Fatal("replacement changed", err)
		}
	}
}

func TestFailedNetworkMapPreparationFreesTheCharacter(t *testing.T) {
	c := sessionCases()[1]
	f, _, dir := sessionApp(t, c)
	file := sessionFile{store: CharacterStore{Dir: filepath.Dir(dir)}, row: secondCharacterFiles, name: c.file, locks: characterLocks{}}
	g, err := f.newNetGame(file, true)
	if err != nil {
		t.Fatal(err)
	}
	f.Archives.Loose.Overlay(c.mapAt, func() ([]byte, error) { return []byte("cut"), nil })
	if _, err := g.sessionOpener(c.mapAt, random.Session{}, nil); err == nil {
		t.Fatal("a cut map opened")
	}
	next, err := f.newMapSession(file, c.mapAt)
	if err != nil {
		t.Fatalf("the character cannot try again: %v", err)
	}
	next.releaseLock()
}

// A source outside the multiplayer map choice, a name outside the store and
// a statistic past a byte are refused before any map opens.
func TestMapSessionRefusals(t *testing.T) {
	c := sessionCases()[1]
	f, _, stored := sessionApp(t, c)
	store := CharacterStore{Dir: filepath.Dir(stored)}
	row := secondCharacterFiles
	if _, err := f.newMapSession(sessionFile{store: store, row: row, name: c.file}, "10.alm"); err == nil {
		t.Fatal("a campaign map was entered as a multiplayer map")
	}
	if _, err := f.newMapSession(sessionFile{store: store, row: row, name: "../" + c.file}, c.mapAt); err == nil {
		t.Fatal("a path outside the store was read")
	}
	if _, err := storedFrom("x", nil, [4]uint32{256, 20, 20, 20}); err == nil {
		t.Fatal("a statistic of 256 was accepted")
	}
	if s, err := f.newMapSession(sessionFile{store: store, row: row, name: c.file}, c.mapAt); err != nil || s.purse != int64(c.purse) {
		t.Fatalf("session %+v, %v", s, err)
	}
	// A character file already in a running session refuses a second entry
	// until that session ends (R2-SESSION-776).
	locks := characterLocks{}
	file := sessionFile{store: store, row: row, name: c.file, locks: locks}
	s, err := f.newMapSession(file, c.mapAt)
	if err != nil || s.purse != int64(c.purse) {
		t.Fatalf("locked session %+v, %v", s, err)
	}
	if _, err := f.newMapSession(file, c.mapAt); err == nil {
		t.Fatal("a character file already in a running session entered again")
	}
	s.releaseLock()
	s, err = f.newMapSession(file, c.mapAt)
	if err != nil {
		t.Fatalf("a character file released by its session was refused: %v", err)
	}
	s.releaseLock()
	// A lost map answers with the load panel or the menu; either ends the
	// session and frees the file, while a stay keeps it.
	for _, dest := range []ui.NoticeDest{ui.NoticeStay, ui.NoticeToLoad, ui.NoticeToMenu} {
		lost, err := f.newMapSession(file, c.mapAt)
		if err != nil {
			t.Fatalf("entry before dest %d: %v", dest, err)
		}
		lost.advance(nil, func(...ui.NoticeAction) (ui.NoticeDest, string, ui.MapOpener) { return dest, "", nil })()
		next, err := f.newMapSession(file, c.mapAt)
		next.releaseLock()
		if (dest == ui.NoticeStay) != (err != nil) {
			t.Fatalf("after answer %d the file's second entry error is %v", dest, err)
		}
		lost.releaseLock()
	}
	if firstCharacterFiles.lock {
		t.Fatal("the first game's character row holds a session lock")
	}
}
