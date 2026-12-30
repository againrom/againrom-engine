package game

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/ui"
)

// A joined player whose file of the host's map is another one plays the host's
// map, and his own file stays as it was (R2-ENGINE-5995, DIV-7208).
//
// The host turns twice to a map both have and back while the file is on its way:
// at once, so both choices meet a later part of the first, and again after the joined
// player answered. Each choice has the file sent from its beginning. The host's
// file is another one by the start: he too plays the map he offered.
func TestAJoinedPlayerIsSentTheHostsMap(t *testing.T) {
	const both = "both.alm"
	for k, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) {
			c.others = map[string][]byte{both: sessionCases()[k].mapB(t)}
			host, hostApp, hostDir := sessionApp(t, c)
			own := c
			own.mapB = func(t *testing.T) []byte { return append(c.mapB(t), 1, 0, 0, 0) }
			join, joinApp, joinDir := sessionApp(t, own)
			at := func(f *FrontEnd, dir string) sessionFile {
				return sessionFile{store: CharacterStore{Dir: filepath.Dir(dir), Now: sessionNow}, row: f.files().characters, name: c.file}
			}
			h, err := host.hostGame(at(host, hostDir), c.mapAt, "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			h.(*netGame).self.Name = sessionHostName
			j, err := join.joinGame(at(join, joinDir), h.(*netGame).listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			defer j.Close()
			if h.(*netGame).self.MapSum == 0 {
				t.Fatal("the host names no sum of its map")
			}
			var l ui.NetLobby
			waited, fetched := false, false
			turned := 0
			for end := time.Now().Add(10 * time.Second); turned < 3 || !l.Ready || len(l.Players) < 2; time.Sleep(time.Millisecond) {
				guest := j.Lobby()
				fetched = fetched || guest.Fetch != ""
				l = h.Lobby()
				switch g := h.(*netGame); {
				case turned < 2 && g.t != nil && g.t.sent > netMapPart:
					h.SelectMap(both)
					l.Ready = false
					if turned++; turned == 1 {
						h.SelectMap(c.mapAt)
					}
				case turned == 2 && g.held.Name == both:
					h.SelectMap(c.mapAt)
					turned, l.Ready = 3, false
				}
				waited = waited || l.Waiting
				if guest.Refused != "" || l.Refused != "" || time.Now().After(end) {
					t.Fatalf("the map did not come after %d turns: host %q, joined player %q", turned, l.Refused, guest.Refused)
				}
			}
			if !waited || !fetched {
				t.Errorf("the host waited %v, the joined player read a progress line %v; want both", waited, fetched)
			}
			want, _, _ := host.looseMap(c.mapAt)
			var got []byte
			if lent := j.(*netGame).file.lent; lent != nil {
				got, err = join.mapBytes(*lent)
			}
			if err != nil || !bytes.Equal(got, want) || len(want) == 0 {
				t.Fatalf("the joined player has %d bytes (%v), want the host's %d", len(got), err, len(want))
			}
			disk, err := join.Archives.Loose.ReadFile(c.mapAt)
			if err != nil || !bytes.Equal(disk, own.mapB(t)) {
				t.Fatalf("the joined player's installed file changed (%v)", err)
			}
			host.Archives.Loose.Overlay(c.mapAt, func() ([]byte, error) { return bytes.Clone(c.others[both]), nil })
			playOfferedMap(t, h, j, &rulesSession{f: [2]*FrontEnd{host, join}, app: [2]*ui.App{hostApp, joinApp}}, want)
		})
	}
}

func playOfferedMap(t *testing.T, h, j ui.NetGame, s *rulesSession, want []byte) {
	t.Helper()
	h.Start()
	for i, game := range []ui.NetGame{h, j} {
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
			l := game.Lobby()
			if l.Refused != "" || time.Now().After(end) {
				t.Fatalf("player %d did not open the map: %q", i, l.Refused)
			}
			if l.Open != nil {
				if err := s.app[i].OpenMission(l.Open); err != nil {
					t.Fatal(err)
				}
				break
			}
		}
		if i == 0 {
			defer h.(*netGame).netDoor.close()
		}
		defer s.f[i].live.leaveLockstep()
		if m := s.f[i].live.mission.loose.(*receivedMap); !bytes.Equal(m.files.data, want) {
			t.Errorf("player %d plays different bytes from the offer", i)
		}
	}
	s.sameWorld(t, "opening the offered map")
}

// A received map is kept in the profile: a later run of the game joins without
// a transfer, lists it as received beside its own, and fetches a damaged copy
// anew. The installed file stays as it was, and no name leaves the folder
// (DIV-7208).
func TestAReceivedMapIsKeptForTheNextRun(t *testing.T) {
	c := sessionEndCases()[0]
	original := c.mapB(t)
	height := payloadOffsets(t, original)[2] + 64*128 + 64
	original[height] = 1
	c.mapB = func(*testing.T) []byte { return bytes.Clone(original) }
	own := c
	own.mapB = func(t *testing.T) []byte { return append(c.mapB(t), 1, 0, 0, 0) }
	host, hostApp, hostDir := sessionApp(t, c)
	var profile string
	var kept []byte
	var path string
	run := func(wantTransfer bool, play []byte) *FrontEnd {
		join, app, joinDir := sessionApp(t, own)
		if profile == "" {
			profile = joinDir
		}
		join.ConfigureCharacters(app, CharacterStore{Dir: filepath.Dir(profile), Now: sessionNow})
		at := func(f *FrontEnd, dir string) sessionFile {
			return sessionFile{store: CharacterStore{Dir: filepath.Dir(dir), Now: sessionNow}, row: f.files().characters, name: c.file}
		}
		h, err := host.hostGame(at(host, hostDir), c.mapAt, "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		h.(*netGame).self.Name = sessionHostName
		defer h.Close()
		j, err := join.joinGame(at(join, profile), h.(*netGame).listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer j.Close()
		var l ui.NetLobby
		fetched := false
		for end := time.Now().Add(10 * time.Second); !l.Ready || len(l.Players) < 2; time.Sleep(time.Millisecond) {
			guest := j.Lobby()
			fetched = fetched || guest.Fetch != ""
			l = h.Lobby()
			if guest.Refused != "" || l.Refused != "" || time.Now().After(end) {
				t.Fatalf("the map did not come: host %q, joined player %q", l.Refused, guest.Refused)
			}
		}
		if fetched != wantTransfer {
			t.Fatalf("a transfer ran %v, want %v", fetched, wantTransfer)
		}
		if disk, err := join.Archives.Loose.ReadFile(c.mapAt); err != nil || !bytes.Equal(disk, own.mapB(t)) {
			t.Fatalf("the joined player's installed file changed (%v)", err)
		}
		if play != nil {
			playOfferedMap(t, h, j, &rulesSession{f: [2]*FrontEnd{host, join}, app: [2]*ui.App{hostApp, app}}, play)
		}
		return join
	}
	run(true, nil)
	kept, _, _ = host.looseMap(c.mapAt)
	name := keptMapName(c.mapAt, mapFileSum(kept))
	path = filepath.Join(keptMapDir(CharacterStore{Dir: filepath.Dir(profile)}), name)
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, kept) {
		t.Fatalf("the profile holds %d bytes (%v), want %d", len(b), err, len(kept))
	}
	join := run(false, nil)
	items, _ := join.MultiplayerMapChoice(levelBounds{})
	mine := slices.IndexFunc(items, func(it ui.MapChoiceItem) bool { return it.Source == c.mapAt })
	got := slices.IndexFunc(items, func(it ui.MapChoiceItem) bool { return it.Source == name })
	mark := join.Words.Engine.Text("mapchoice.received")
	if mine < 0 || got <= mine || mark == "" || !strings.Contains(items[got].Row.Text, mark) || strings.Contains(items[mine].Row.Text, mark) {
		t.Fatalf("the choice lists own row %d and received row %d of %v", mine, got, items)
	}
	if err := os.WriteFile(path, kept[:len(kept)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	run(true, nil)
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, kept) {
		t.Fatalf("the damaged copy was not replaced (%v)", err)
	}
	moved := bytes.Clone(kept)
	for i := range 4 {
		a, b := height+i, height+128+i
		moved[a], moved[b] = moved[b], moved[a]
	}
	host.Archives.Loose.Overlay(c.mapAt, func() ([]byte, error) { return bytes.Clone(moved), nil })
	run(true, moved)
	movedPath := filepath.Join(filepath.Dir(path), keptMapName(c.mapAt, mapFileSum(moved)))
	if b, err := os.ReadFile(movedPath); err != nil || !bytes.Equal(b, moved) {
		t.Fatalf("the moved height was not kept (%v)", err)
	}
	for _, bad := range []string{`..\..\x.alm`, "../../x", "CON.alm", "nul", "a:b.alm", " . "} {
		n := keptMapName(bad, 7)
		if _, ok := keptMapSum(n); !ok || n != filepath.Base(n) || strings.ContainsAny(n, `/\:`) || strings.Count(n, ".") != 1 || n == "nul-00000007" {
			t.Errorf("%q is kept as %q", bad, n)
		}
	}
	old := time.Now().Add(-time.Hour)
	dir := filepath.Dir(path)
	for i := range keptMapCount {
		p := filepath.Join(dir, keptMapName("old", uint32(i)))
		if err := os.WriteFile(p, []byte{1}, 0o600); err != nil {
			t.Fatal(err)
		}
		at := old.Add(time.Duration(i) * time.Second)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	trimKeptMaps(dir, name)
	if _, err := os.Stat(filepath.Join(dir, keptMapName("old", 0))); !os.IsNotExist(err) {
		t.Errorf("the map used longest ago stayed (%v)", err)
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != keptMapCount {
		t.Errorf("the folder holds %d files (%v), want %d", len(left), err, keptMapCount)
	}
}
