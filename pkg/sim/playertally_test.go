package sim

import "testing"

// A hero's kills add to the monster or hero-typed count by the victim's type,
// the main character's teardown adds a death, and the three and an unpaid owner
// survive the byte form.
func TestPlayerTallyCountsKillsAndMainHeroDeaths(t *testing.T) {
	foe := diaryBody(3, HumanTypeID, 1)
	foe.MapUnitID = 0
	w := diaryWorld(t, nil, diaryHero(1), diaryBody(2, 66, 1), foe)
	w.SetMainHeroes([]EntityID{1})
	if !w.SetPlayerTally(SelfSlot, PlayerTally{Monsters: 10, Players: 20, Deaths: 0xffff}) {
		t.Fatal("tally not seated")
	}
	diaryKill(w, 2)
	diaryKill(w, 3)
	i := indexOfEntity(w.entities, 1)
	w.entities[i].HP = -20
	w.markCorpseDecayed(i)
	want := PlayerTally{Monsters: 11, Players: 21, Deaths: 0xffff}
	if got := w.PlayerTally(SelfSlot); got != want {
		t.Fatalf("tally = %+v, want %+v", got, want)
	}
	w.SetPlayerTally(SelfSlot, PlayerTally{Monsters: 11, Players: 21, Deaths: 2})
	w.markCorpseDecayed(i)
	saved := diaryWorld(t, nil, diaryHero(1))
	saved.SetPlayerTally(SelfSlot, w.PlayerTally(SelfSlot))
	saved.unpaidOwners[3] = true
	b, err := saved.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var back World
	if err := back.UnmarshalBinary(b); err != nil {
		t.Fatal(err)
	}
	if got := back.PlayerTally(SelfSlot); got != (PlayerTally{Monsters: 11, Players: 21, Deaths: 3}) {
		t.Fatalf("decoded tally = %+v", got)
	}
	if back.unpaidOwners != saved.unpaidOwners {
		t.Fatalf("decoded unpaid owners %v", back.unpaidOwners)
	}
}
