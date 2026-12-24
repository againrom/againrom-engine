package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/a2c"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A session's Diary begins with the file's counts, each under its own row; a
// new grade, spell or statistic is written at once, a grade in the killed
// row's byte.
func TestSessionWritesKillGradesAtOnce(t *testing.T) {
	const row, twin = 70, 80
	first, second := int(killGradeServerID(row)), int(killGradeServerID(twin))
	c := sessionEndCases()[1]
	front, record := c.front, c.record
	c.front = func(t *testing.T) *FrontEnd {
		f := front(t)
		units := make(dbCollection, 100)
		for i := 1; i < len(units); i++ {
			look := int32(100 + i)
			if i == twin {
				look = 100 + row
			}
			params := make([]int32, 56)
			params[55] = killGradeServerID(i)
			units[i] = dbEntry{name: "creature", params: data.WithUnitKeyPair(params, look, 1)}
		}
		f.Table.Units = units
		return f
	}
	c.record = func(t *testing.T) []byte {
		file, err := a2c.Read(record(t))
		if err != nil {
			t.Fatal(err)
		}
		file.Kills[first], file.Kills[second] = 5, 2
		b, err := a2c.Write(file)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	f, app, stored := sessionApp(t, c)
	sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
	if app.Screen() != ui.ScreenMap || f.live == nil {
		t.Fatalf("no session map entered: %s", app.HeadlessMessage())
	}
	w := f.live.world
	if got := w.PlayerDiaryEntries(sim.SelfSlot); len(got) != 2 || got[0].Index != row || got[0].Count != 5 || got[1].Index != twin || got[1].Count != 2 {
		t.Fatalf("the map starts with the counts %+v, want the file's 5 of row %d and 2 of row %d", got, row, twin)
	}
	read := func() []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(stored, c.file))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	f.live.tick()
	if !slices.Equal(read(), c.record(t)) {
		t.Fatal("a step that changed nothing wrote the file")
	}
	sessionGain(t, f)
	hero := secondMissionActor(t, w)
	victim, err := w.CheatSummon(sim.Entity{Owner: 3, TypeID: 100 + row, HP: 1, MaxHP: 1, DyingTime: 8, TokenSize: 1},
		nil, [sim.EquipSlots]sim.ItemInstance{}, hero.X, hero.Y+1)
	if err != nil {
		t.Fatal(err)
	}
	for tick := 0; tick < 3000 && w.PlayerDiaryEntries(sim.SelfSlot)[0].Count == 5; tick++ {
		f.live.strike(uint32(hero.ID), uint32(victim))
		f.live.tick()
	}
	if got := w.PlayerDiaryEntries(sim.SelfSlot); len(got) != 2 || got[0].Index != row || got[0].Count != 6 || got[1].Count != 2 {
		t.Fatalf("the kill counts as %+v, want 6 of row %d and still 2 of its look-alike", got, row)
	}
	want := make([]byte, a2c.KillsSize)
	want[first], want[second] = 6, 2
	file, err := a2c.Read(read())
	if err != nil || !slices.Equal(file.Kills, want) {
		t.Fatalf("the new grade is not in the file at once (%v): bytes %d and %d, want 6 and 2", err, file.Kills[first], file.Kills[second])
	}

	writes := 0
	s := &mapSession{write: func(*Mission) string { writes++; return "" }}
	for i, change := range []func(){func() {}, func() {}, func() { s.mark.spells ^= 1 }, func() { s.mark.stats[2]++ }, func() { s.mark.hero++ }} {
		change()
		s.stepped(f.live)
		if want := max(0, min(i-1, 2)); writes != want {
			t.Fatalf("step %d: %d writes, want %d", i, writes, want)
		}
	}
}
