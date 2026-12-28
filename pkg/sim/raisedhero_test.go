package sim

import "testing"

// A raise takes a session hero's body and leaves the hero to his return: the
// body is not raised twice and stays until the hero comes back alive. Each
// player's kills go to his own Diary.
func TestRaisedSessionHeroReturnsAndEachPlayerKeepsHisKills(t *testing.T) {
	victim := diaryBody(4, 70, 1)
	victim.X, victim.Y = 30, 30
	w := animateWorld(t, animateCorpse(3, decayLast), victim)
	w.entities[0].TypeID = HumanTypeID
	hero := &w.entities[1]
	hero.Owner, hero.TypeID, hero.CorpseDecayed = SelfSlot, HumanTypeID, true
	hero.setCurrentHealth(mainCorpseHP)
	w.SeatHuman(SelfSlot)
	w.SeatHuman(7)
	w.SetDiaryUnits(119, map[uint16]DiaryUnit{4: {Row: 70, Face: 1}})
	w.StartDiary(SelfSlot, nil)
	w.StartDiary(7, nil)
	w.SetMainHeroes([]EntityID{3})
	w.SetBuildingVisits(true, []EntityID{3})

	if !w.ordinaryEffect(0, 1, w.spells[0], 17) || len(w.entities) != 4 {
		t.Fatalf("%d units after the raise, want the caster, the body, the victim and the raised one", len(w.entities))
	}
	if e := w.entities[indexOfEntity(w.entities, 3)]; e.HasKillCredit || e.KillCreditSource != 0 || w.relations.Hostile(7, SelfSlot) {
		t.Fatalf("the raise blamed the hero's body: source %d", e.KillCreditSource)
	}
	if w.controlSpiritCorpseAt(16, 16) >= 0 {
		t.Fatal("the raised body can be raised again")
	}
	for range 64 {
		Step(w, nil)
	}
	body, ok := w.Entity(3)
	if !ok || body.Alive() || !body.CorpseRemoved() {
		t.Fatalf("the hero's body is there %v, alive %v; want it waiting", ok, body.Alive())
	}
	w.returnHero(indexOfEntity(w.entities, 3), CellPoint{X: 20, Y: 20})
	if back, ok := w.Entity(3); !ok || !back.Alive() || back.HP != back.MaxHP {
		t.Fatalf("the hero did not return whole: %v %d/%d", ok, back.HP, back.MaxHP)
	}

	w.addDiaryKill(7, 70)
	diaryKill(w, 4)
	seen, _ := w.Entity(4)
	if got := w.PlayerDiaryEntries(7); len(got) != 1 || got[0].Index != 70 || got[0].Count != 2 || w.KnowledgeLevelFor(7, seen) != 1 {
		t.Fatalf("the killer holds %+v and reads the card at level %d, want 2 kills and level 1", got, w.KnowledgeLevelFor(7, seen))
	}
	if got := w.PlayerDiaryEntries(SelfSlot); len(got) != 0 || w.KnowledgeLevelFor(SelfSlot, seen) != 0 {
		t.Fatalf("the other player holds %+v, want nothing", got)
	}
	start := []SavedDiaryEntry{{Index: 70, Count: 20}, {Index: 71, Count: 3}, {Index: 500, Count: 9}}
	w.StartDiary(7, start)
	if got := w.PlayerDiaryEntries(7); len(got) != 2 || got[0].Count != w.game.diaryCap() || got[1].Count != 3 || start[0].Count != 20 {
		t.Fatalf("a Diary begun with a file's counts holds %+v, want the cap and 3", got)
	}
	w.StartDiary(7, nil)
	if got := w.PlayerDiaryEntries(7); len(got) != 0 {
		t.Fatalf("a new hero's Diary holds %+v, want nothing", got)
	}
}
