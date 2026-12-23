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

// A session's kills go over the counts of the character file, one count a
// look; a new grade is written to the file at once, in the byte of the look's
// first row alone. The map's own counts start empty (DIV-5119). A new spell or
// statistic writes at once too, and nothing else does.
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
	if got := w.PlayerDiaryEntries(sim.SelfSlot); len(got) != 0 {
		t.Fatalf("the map starts with the counts %+v, want none", got)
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
	for tick := 0; tick < 3000 && len(w.PlayerDiaryEntries(sim.SelfSlot)) == 0; tick++ {
		f.live.strike(uint32(hero.ID), uint32(victim))
		f.live.tick()
	}
	if got := w.PlayerDiaryEntries(sim.SelfSlot); len(got) != 1 || got[0].Index != row || got[0].Count != 1 {
		t.Fatalf("the kill counts as %+v, want one of row %d", got, row)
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
