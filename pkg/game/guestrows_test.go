package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// The rows of mod.GuestRows by index.
const (
	rowSkills = iota
	rowSpells
	rowBest
)

// tpm is a window choice with the plays box and the three rows as named here.
func tpm(on, skills, spells, best bool) ui.TestPlayMember {
	return ui.TestPlayMember{On: on, Rows: [ui.TestPlayMostRows]uint8{rowSkills: b2u(skills), rowSpells: b2u(spells), rowBest: b2u(best)}}
}

// b2u is the value of a switch box.
func b2u(on bool) uint8 {
	if on {
		return 1
	}
	return 0
}

// Every row of mod.GuestRows has its step, and a step's grant is set; the
// table the window, the profile and the mission file read is the one the
// grant reads.
func TestGuestRowStepsFollowTheTable(t *testing.T) {
	for i, r := range mod.GuestRows {
		s := guestRowSteps[i]
		if s.offered == nil || s.grant == nil {
			t.Fatalf("row %q has no offered test or grant step", r.Key)
		}
		var g mod.GuestMember
		if r.Has(g) {
			t.Fatalf("row %q is asked for by an empty member", r.Key)
		}
		r.Set(&g, mod.GuestGearBest)
		if !r.Has(g) {
			t.Fatalf("row %q is not asked for after Set", r.Key)
		}
	}
}

// A character built from a row of one of the four hero families has the kits
// of the family's three stages, whatever stage he is built from; another
// character has only his own row.
func TestGuestKitRowName(t *testing.T) {
	for _, c := range []struct{ built, value, want string }{
		{"PC_Danath_2", mod.GuestGearStarting, "PC_Danath"},
		{"PC_Danath", mod.GuestGearMonastery, "PC_Danath_2"},
		{"PC_Fergard_3", mod.GuestGearPrisoner, "PC_Fergard_3"},
		{"PC_Paladin", mod.GuestGearOwn, "PC_Paladin"},
		{"PC_Paladin", mod.GuestGearStarting, ""},
		{"PC_Elf", mod.GuestGearPrisoner, ""},
		{"PC_Danath", mod.GuestGearOwn, ""},
		{"PC_Danath_2", mod.GuestGearOwn, ""},
		{"PC_Naira", mod.GuestGearOwn, ""},
		{"PC_Fergard_3", mod.GuestGearOwn, ""},
		{"PC_Reniesta", mod.GuestGearOwn, ""},
	} {
		if got, ok := guestKitRowName(c.built, c.value); got != c.want || ok != (c.want != "") {
			t.Errorf("%s %s: row %q %v, want %q", c.built, c.value, got, ok, c.want)
		}
	}
	f, _, s := partyFixture(t)
	table := f.x.table
	town := f.x.testPlayNumber(s.workspace)
	in := townInstall{table: table}
	hero := herokind.MaleFighter
	ref := []mapload.PartyMember{{StartingHero: true, PlayerCharacter: true, Mage: hero.Mage(),
		FigureDir: string(data.FigureDirFor(hero.Mage(), hero.Female()))}}
	best := uint8(0)
	if bestGearOffered(table, hero.Mage()) {
		best = 1 << 5
	}
	for _, c := range []struct {
		character string
		want      uint8
	}{
		{"npc22", 1<<2 | 1<<3 | 1<<4 | best},
		{"npc25", 1<<1 | best},
	} {
		card := guestCard(table, hero.Mage(), in.guestKits(mod.GuestMember{Character: c.character}, town, ref))
		if got := card.Picks[rowBest]; got != c.want {
			t.Errorf("%s: the production gear mask is %#x, want %#x", c.character, got, c.want)
		}
	}
}
