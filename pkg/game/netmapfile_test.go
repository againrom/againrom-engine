package game

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"againrom/pkg/ui"
)

// A joined player whose file of the host's map is another one plays the host's
// map, and his own file stays as it was (R2-ENGINE-5995, DIV-7208).
func TestAJoinedPlayerIsSentTheHostsMap(t *testing.T) {
	for _, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) {
			host, _, hostDir := sessionApp(t, c)
			own := c
			own.mapB = func(t *testing.T) []byte { return append(c.mapB(t), 1, 0, 0, 0) }
			join, _, joinDir := sessionApp(t, own)
			at := func(f *FrontEnd, dir string) sessionFile {
				return sessionFile{store: CharacterStore{Dir: filepath.Dir(dir), Now: sessionNow}, row: f.files().characters, name: c.file}
			}
			h, err := host.hostGame(at(host, hostDir), c.mapAt, "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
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
			for end := time.Now().Add(10 * time.Second); !l.Ready || len(l.Players) < 2; time.Sleep(time.Millisecond) {
				guest := j.Lobby()
				fetched = fetched || guest.Fetch != ""
				l = h.Lobby()
				waited = waited || l.Waiting
				if guest.Refused != "" || l.Refused != "" || time.Now().After(end) {
					t.Fatalf("the map did not come: host %q, joined player %q", l.Refused, guest.Refused)
				}
			}
			if !waited || !fetched {
				t.Errorf("the host waited %v, the joined player read a progress line %v; want both", waited, fetched)
			}
			want, _ := host.looseMap(c.mapAt)
			if got, err := join.looseMap(c.mapAt); err != nil || !bytes.Equal(got, want) || len(want) == 0 {
				t.Fatalf("the joined player has %d bytes (%v), want the host's %d", len(got), err, len(want))
			}
			disk, err := join.Archives.Loose.ReadFile(c.mapAt)
			if err != nil || !bytes.Equal(disk, own.mapB(t)) {
				t.Fatalf("the joined player's installed file changed (%v)", err)
			}
		})
	}
}
