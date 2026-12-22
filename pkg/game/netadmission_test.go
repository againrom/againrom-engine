package game

import (
	"path/filepath"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/random"
	"againrom/pkg/sim"
)

// networkPair opens case c's map with a hero of each network seat, seen from
// the joined player.
func networkPair(t *testing.T, c sessionCase) (*FrontEnd, [2]uint32) {
	t.Helper()
	f, _, dir := sessionApp(t, c)
	s, err := f.newMapSession(sessionFile{store: CharacterStore{Dir: filepath.Dir(dir)}, row: f.files().characters, name: c.file}, c.mapAt)
	if err != nil {
		t.Fatal(err)
	}
	seats := f.files().netSeats
	s.net = &netSeat{local: seats[1], seats: seats, parties: [2][]mapload.PartyMember{s.party, s.party}, random: random.Session{Seed: 7}}
	party, purse := s.net.startParty()
	open, err := f.prepareFreshGame(missionRequest{party: party, initialPurse: &purse, fill: sessionEntry(s)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
		t.Fatal(err)
	}
	return f, seats
}

// Both players of a second-game network session are to every side of the map
// what its Self entry is, at 0 to each other, and a unit of a hostile side
// takes the hero of each as its target (R2-ENGINE-5555, R2-ENGINE-2073).
func TestNetworkPlayersTakeTheRelationsOfSelf(t *testing.T) {
	m := secondCastingBatMission(false)
	m.gate, m.level, m.players = 2, 1, 3
	m.units = m.units[len(m.units)-1:]
	m.participants = map[int]uint32{0: 1, 1: 1, 2: 1}
	m.stances[[2]int{0, 2}], m.stances[[2]int{2, 0}] = 0x10, 0x12
	c := sessionCases()[1]
	c.front = func(t *testing.T) *FrontEnd { return secondMissionFrontOf(t, m) }
	c.mapB = func(*testing.T) []byte { return secondMissionMapOf(128, 128, m) }
	f, seats := networkPair(t, c)
	w := f.live.world
	r := w.Relations()
	for i, seat := range seats {
		if got := [6]byte{r.Byte(2, seat), r.Byte(seat, 2), r.Byte(3, seat), r.Byte(seat, 3), r.Byte(sim.SelfSlot, seat), r.Byte(seat, seats[1-i])}; got != [6]byte{1, 1, 0x12, 0x10, 0x12, 0} {
			t.Fatalf("player %d's relations %#x", seat, got)
		}
	}
	bat := secondSpellCreature(t, w)
	for i, id := range f.live.mission.ids {
		other := f.live.mission.ids[1-i]
		if err := w.HeadlessPlace(other, 100, 20); err != nil {
			t.Fatal(err)
		}
		if err := w.HeadlessPlace(id, bat.X+2, bat.Y); err != nil {
			t.Fatal(err)
		}
		noticed := false
		for range 300 {
			sim.Step(w, nil)
			e, _ := w.Entity(bat.ID)
			if noticed = e.HasAttackTarget && e.AttackTarget == id; noticed {
				break
			}
		}
		if !noticed {
			t.Fatalf("the hostile unit does not take player %d's hero as its target", seats[i])
		}
	}
}
