package game

import (
	"path/filepath"
	"testing"
	"time"

	"againrom/pkg/ui"
)

// A player whose character has the host's name is told so and stays out, and
// the host waits on for another. A name of other letter case is another name
// (R2-SESSION-1092).
func TestTwoCharactersOfOneNameDoNotPlayTogether(t *testing.T) {
	for _, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) {
			base := c.mapB
			c.mapB = func(t *testing.T) []byte {
				b := base(t)
				copy(b[payloadOffsets(t, b)[5]+0x0c:], "Computer\x00")
				return b
			}
			host, _, hostDir := sessionApp(t, c)
			join, _, joinDir := sessionApp(t, c)
			at := func(f *FrontEnd, dir string) sessionFile {
				return sessionFile{store: CharacterStore{Dir: filepath.Dir(dir), Now: sessionNow}, row: f.files().characters, name: c.file}
			}
			candidate := &netGame{host: true, f: host, self: SessionStart{Name: "Computer", Map: "previous"}}
			candidate.StartMap(c.mapAt)
			if candidate.said != host.Words.Engine.Text("connect.samename") || candidate.self.Map != "previous" || candidate.open != nil {
				t.Fatal("host took the computer name or changed the offer")
			}
			candidate.self.Name = "computer"
			if !candidate.setMap(c.mapAt) {
				t.Fatal("host refused for a different letter case")
			}
			h, err := host.hostGame(at(host, hostDir), c.mapAt, "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			meet := func(name string, done func(host, guest ui.NetLobby) bool) {
				t.Helper()
				j, err := join.joinGame(at(join, joinDir), h.(*netGame).listener.Addr().String())
				if err != nil {
					t.Fatal(err)
				}
				defer j.Close()
				j.(*netGame).self.Name = name
				for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
					guest, l := j.Lobby(), h.Lobby()
					if done(l, guest) {
						return
					}
					if l.Refused != "" || time.Now().After(end) {
						t.Fatalf("%q: host %+v, joined player %+v", name, l, guest)
					}
				}
			}
			want := join.Words.Engine.Text("connect.samename")
			meet("Stored", func(l, guest ui.NetLobby) bool { return guest.Refused == want && len(l.Players) < 2 })
			meet("Computer", func(l, guest ui.NetLobby) bool { return guest.Refused == want && len(l.Players) < 2 })
			meet("stored", func(l, guest ui.NetLobby) bool { return guest.Refused == "" && len(l.Players) == 2 })
		})
	}
}
