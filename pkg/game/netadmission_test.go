package game

import (
	"encoding/binary"
	"path/filepath"
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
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
	seats := sessionSeats()
	s.net = &netSeat{local: seats[1], seats: seats, parties: [2][]mapload.PartyMember{s.party, s.party}, random: random.Session{Seed: 7}}
	open, err := f.prepareFreshGame(missionRequest{party: s.net.startParty(), fill: sessionEntry(s)}, 0)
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

// Each unit a multiplayer map places stays with the map's own Player, whoever
// plays: a host with a guest, or a player alone. The players' heroes are apart
// from them, and to every side of the map a player is what its Self entry is,
// who is his ally (ALM-410, R2-ENGINE-2070, R2-ENGINE-2073).
func TestMapUnitsStayWithThePlayersOfTheMap(t *testing.T) {
	cases := sessionCases()
	cases[0].mapB = func(*testing.T) []byte {
		var units []synth.ALMUnit
		for i := range uint32(3) {
			units = append(units, synth.ALMUnit{X: (90 + 4*i) << 8, Y: 40 << 8, Owner: i + 1, ClassID: 64, UnitID: uint16(7 + i)})
		}
		b := synth.ALM(synth.ALMOptions{Width: 160, Height: 160, Name: "Arena", Units: units,
			Players: []synth.ALMPlayer{{Control: 1, Relation: [16]uint16{2, 1}}, {Control: 1, Relation: [16]uint16{1}}, {Control: 1}}})
		binary.LittleEndian.PutUint32(b[alm.FileHeaderSize+alm.RecordHeaderSize+alm.MetaWord70:], 2)
		return b
	}
	m := secondCastingBatMission(false)
	m.gate, m.level, m.players = 2, 1, 3
	unit := m.units[len(m.units)-1]
	m.units = nil
	for i := range uint32(3) {
		unit.Owner, unit.UnitID, unit.GroupID = i+1, uint16(7+i), 1+i
		unit.X += 4 << 8
		m.units = append(m.units, unit)
	}
	m.participants = map[int]uint32{0: 1, 1: 1, 2: 1}
	cases[1].front = func(t *testing.T) *FrontEnd { return secondMissionFrontOf(t, m) }
	cases[1].mapB = func(*testing.T) []byte { return secondMissionMapOf(128, 128, m) }
	for i, ally := range []byte{0x02, 0x12} {
		for _, alone := range []bool{true, false} {
			t.Run(cases[i].name+map[bool]string{true: "/alone", false: "/pair"}[alone], func(t *testing.T) {
				var f *FrontEnd
				seats := sessionSeats()
				humans := seats[:]
				if alone {
					front, app, _ := sessionApp(t, cases[i])
					sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
					if f, humans = front, humans[:1]; f.live == nil {
						t.Fatalf("the map was not entered: %s", app.HeadlessMessage())
					}
					if f.live.localSlot != seats[0] || f.live.view.LocalOwner() != seats[0] || !f.live.invSubjectSet {
						t.Fatalf("the local player is %d, the view's %d", f.live.localSlot, f.live.view.LocalOwner())
					}
				} else {
					f, _ = networkPair(t, cases[i])
				}
				w := f.live.world
				if got := w.HumanOwners(); !slices.Equal(got, humans) {
					t.Fatalf("human players %v, want %v", got, humans)
				}
				var placed, heroes []uint32
				for _, e := range w.Entities() {
					if slices.Contains(f.live.mission.ids, e.ID) {
						heroes = append(heroes, e.Owner)
					} else {
						placed = append(placed, e.Owner)
					}
				}
				if !slices.Equal(placed, []uint32{1, 2, 3}) || !slices.Equal(heroes, humans) {
					t.Fatalf("the map's units belong to %v and the heroes to %v, want 1 to 3 and %v", placed, heroes, humans)
				}
				r := w.Relations()
				for _, seat := range humans {
					for slot := uint32(2); slot <= 3; slot++ {
						if r.Byte(slot, seat) != r.Byte(slot, sim.SelfSlot) || r.Byte(seat, slot) != r.Byte(sim.SelfSlot, slot) {
							t.Fatalf("player %d and side %d are not what Self and it are", seat, slot)
						}
					}
					if got := r.Byte(sim.SelfSlot, seat); got != ally {
						t.Fatalf("Self holds player %d as %#x, want %#x", seat, got, ally)
					}
				}
			})
		}
	}
}
