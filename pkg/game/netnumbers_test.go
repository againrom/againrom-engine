package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/formats/a2c"
	"againrom/pkg/sim"
)

// Two players whose files ask for one number both hold it, and both machines
// show both in its colour. The host's kill and his fall add to the counts of
// his file alone, the file keeps the number, and the character page shows the
// counts (R2-ENGINE-5673, R2-ENGINE-5858).
func TestNetworkPlayersKeepTheirNumbersAndCounts(t *testing.T) {
	c := sessionEndCases()[1]
	record := c.record
	c.record = func(t *testing.T) []byte {
		file, err := a2c.Read(record(t))
		if err != nil {
			t.Fatal(err)
		}
		file.A.Rest[3], file.E.Player = 3, [4]uint32{70000, 5, 0, 2}
		b, err := a2c.Write(file)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	s := newRulesSession(t, c, [2]string{})
	host := s.f[0].live
	seats := [2]uint32{host.localSlot, s.f[1].live.localSlot}
	for i, f := range s.f {
		for _, slot := range seats {
			if got := f.live.ownerShade(slot); got != 2 {
				t.Errorf("peer %d shows player %d in colour row %d, want 2", i, slot, got)
			}
		}
	}
	for _, tc := range []struct{ asked, want []uint8 }{
		{[]uint8{0, 0}, []uint8{1, 2}}, {[]uint8{0, 1}, []uint8{1, 1}}, {[]uint8{2, 0}, []uint8{2, 1}}, {[]uint8{16, 16}, []uint8{16, 16}},
	} {
		if got := playerNumbers(tc.asked); !slices.Equal(got, tc.want) {
			t.Errorf("players who ask for %v hold %v, want %v", tc.asked, got, tc.want)
		}
	}

	until := func(what string, done func(*mapWorld) bool) {
		t.Helper()
		for last := host.world.Tick() + 4000; !done(s.f[0].live) || !done(s.f[1].live); {
			tick := max(host.world.Tick(), s.f[1].live.world.Tick()) + 8
			if tick > last {
				t.Fatalf("%s never came", what)
			}
			s.play(t, [2]uint64{tick, tick})
			s.sameWorld(t, what)
		}
	}
	start := max(host.world.Tick(), s.f[1].live.world.Tick()) + 8
	until("the start", func(mw *mapWorld) bool { return mw.world.Tick() >= start })
	hero := netPlayHero(t, host, seats[0])
	var victim sim.EntityID
	for _, f := range s.f {
		w := f.live.world
		if !w.CheatAddItem(hero.ID, sim.ItemStack{ItemInstance: sim.ItemInstance{Code: eqSwordCode}, Count: 1}) {
			t.Fatal("the sword was refused")
		}
		var err error
		if victim, err = w.CheatSummon(sim.Entity{Owner: 3, HP: 1, MaxHP: 1, DyingTime: 8, XPValue: 4},
			nil, [sim.EquipSlots]sim.ItemInstance{}, hero.X+1, hero.Y); err != nil {
			t.Fatal(err)
		}
	}
	carried, _ := host.world.CarriedItems(hero.ID)
	host.enqueueEquip(len(carried) - 1)
	until("the sword", func(mw *mapWorld) bool { return netPlayHero(t, mw, seats[0]).DamageBase != 0 })
	until("the kill", func(mw *mapWorld) bool {
		if mw.world.PlayerTally(seats[0]).Monsters == 70001 {
			return true
		}
		if mw == host {
			mw.strike(uint32(hero.ID), uint32(victim))
		}
		return false
	})
	for _, f := range s.f {
		f.live.world.CheatKillPlayer(seats[0])
	}
	until("the fall", func(mw *mapWorld) bool {
		return mw.world.PlayerTally(seats[0]).Deaths == 3 && (mw != host || mw.mission.fellWritten)
	})

	for i, want := range [2][4]uint32{{70001, 5, 0, 3}, {70000, 5, 0, 2}} {
		b, err := os.ReadFile(filepath.Join(s.dir[i], c.file))
		if err != nil {
			t.Fatal(err)
		}
		file, err := a2c.Read(b)
		if err != nil || file.E.Player != want || file.A.Rest[3] != 3 {
			t.Errorf("player %d's file holds the counts %v and the number %d (%v), want %v and 3", i, file.E.Player, file.A.Rest[3], err, want)
		}
		stored, err := s.f[i].decodeCharacter(secondCharacterFiles, b)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.f[i].characterSheet(stored).Counts; got[1] != int64(want[0]) || got[2] != int64(want[1]) || got[3] != int64(want[3]) {
			t.Errorf("player %d's character page shows %v, want %v", i, got, want)
		}
	}
}
