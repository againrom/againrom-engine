package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/a2c"
	"againrom/pkg/sim"
)

// Each player's Diary begins with his own file's counts, on both machines.
func TestASessionBeginsWithEachCharactersKillGrades(t *testing.T) {
	rows := [2]int{70, 80}
	c := sessionEndCases()[1]
	front, record := c.front, c.record
	c.front = func(t *testing.T) *FrontEnd {
		f := front(t)
		units := make(dbCollection, 100)
		for i := 1; i < len(units); i++ {
			params := make([]int32, 56)
			params[55] = killGradeServerID(i)
			units[i] = dbEntry{name: "creature", params: data.WithUnitKeyPair(params, int32(100+i), 1)}
		}
		f.Table.Units = units
		return f
	}
	made := 0
	c.record = func(t *testing.T) []byte {
		file, err := a2c.Read(record(t))
		if err != nil {
			t.Fatal(err)
		}
		file.Kills[killGradeServerID(rows[made%2])] = byte(4 + 2*(made%2))
		made++
		b, err := a2c.Write(file)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	s := openRulesSession(t, c, [2]string{})
	if err := s.app[0].HeadlessConnectionAnswer(2); err != nil {
		t.Fatal(err)
	}
	s.step(t, "the host alone", func() bool { return s.f[0].live != nil && s.f[0].live.world.Tick() > 20 })
	s.joinRunning(t, "the entry")
	tick := max(s.f[0].live.world.Tick(), s.f[1].live.world.Tick()) + 4*LockstepTurnTicks
	s.play(t, [2]uint64{tick, tick})
	s.sameWorld(t, "after the entry")

	slots := [2]uint32{s.f[0].live.localSlot, s.f[1].live.localSlot}
	for peer, f := range s.f {
		w := f.live.world
		for i, slot := range slots {
			want := uint32(4 + 2*i)
			if got := w.PlayerDiaryEntries(slot); len(got) != 1 || got[0].Index != rows[i] || got[0].Count != want {
				t.Fatalf("peer %d: player %d begins with %+v, want %d of row %d", peer, i, got, want, rows[i])
			}
			for k, row := range rows {
				card, level := sim.Entity{Owner: 3, TypeID: int32(100 + row)}, 0
				if k == i {
					level = int(want >> 1)
				}
				w.SetDiaryTypes(map[int32]sim.DiaryUnit{card.TypeID: {Row: uint16(row), Face: 1}})
				if got := w.KnowledgeLevelFor(slot, card); got != level {
					t.Fatalf("peer %d: player %d reads the card of row %d at level %d, want %d", peer, i, row, got, level)
				}
			}
		}
	}
}
