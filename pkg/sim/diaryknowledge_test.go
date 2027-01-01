package sim

import (
	"maps"
	"testing"
)

func diaryHero(id EntityID) Entity {
	e := spEnt(id, 0, 0)
	e.Owner, e.TypeID = SelfSlot, HumanTypeID
	return e
}

// diaryBody is a creature credited to killer.
func diaryBody(id EntityID, typeID int32, killer EntityID) Entity {
	e := spEnt(id, 1, 0)
	e.Owner, e.TypeID, e.MapUnitID = 3, typeID, uint16(id)
	e.KillCreditSource, e.HasKillCredit = killer, true
	return e
}

// diaryKill takes the victim to its death teardown, behind which the kill counts.
func diaryKill(w *World, id EntityID) {
	i := indexOfEntity(w.entities, id)
	w.entities[i].HP = -10
	w.markCorpseDecayed(i)
	w.awardKill(i)
}

func diaryWorld(t *testing.T, units map[uint16]DiaryUnit, ents ...Entity) *World {
	t.Helper()
	w := spWorld(t, 1, nil, ents...)
	w.SetDiaryUnits(119, units)
	return w
}

func TestDiaryCountsAHeroKillWhenTheVictimDies(t *testing.T) {
	w := diaryWorld(t, map[uint16]DiaryUnit{2: {Row: 70, Face: 2}}, diaryHero(1), diaryBody(2, 66, 1))
	diaryKill(w, 2)
	d, ok := w.playerDiary()
	if !ok || d.Length != 119 || len(d.Entries) != 1 {
		t.Fatalf("Player diary = %+v, %v", d, ok)
	}
	if e := d.Entries[0]; e.Index != 70 || e.Count != 1 || e.Remaining != 1023 {
		t.Fatalf("entry = %+v, want row 70 count 1 remaining 1023", e)
	}
	// A body made in play carries no placement and counts by its type.
	raised := diaryBody(2, 69, 1)
	raised.MapUnitID = 0
	w = diaryWorld(t, nil, diaryHero(1), raised)
	w.SetDiaryTypes(map[int32]DiaryUnit{69: {Row: 80, Face: 1}})
	diaryKill(w, 2)
	if d, _ := w.playerDiary(); len(d.Entries) != 1 || d.Entries[0].Index != 80 {
		t.Fatalf("a raised body counted %+v, want row 80", d.Entries)
	}
}

// The kill of a computer's hero counts in that Player's own Diary.
func TestDiaryCountsAComputerHeroKillForHisPlayer(t *testing.T) {
	hero, body := diaryHero(1), diaryBody(2, 66, 1)
	hero.Owner = 2
	w := diaryWorld(t, map[uint16]DiaryUnit{2: {Row: 70, Face: 2}}, hero, body)
	w.setCurrentPlayers(&currentPlayerState{Players: []SavedGroupPlayer{{ID: 11, Slot: SelfSlot}, {ID: 12, Slot: 2}}})
	diaryKill(w, 2)
	at := w.diaryOf(2)
	if at < 0 || w.savedDiaries[at].Owner != (SavedDiaryOwner{PlayerID: 12}) || diaryCount(w.savedDiaries[at], 70) != 1 {
		t.Fatalf("the Diaries are %+v, want one kill of row 70 in Player 12's", w.savedDiaries)
	}
	if d, _ := w.playerDiary(); len(d.Entries) != 0 {
		t.Fatal("the local Player's Diary rose")
	}
}

func TestDiaryIgnoresKillsTheWriterDoesNotAdmit(t *testing.T) {
	cases := map[string]func(hero, body *Entity){
		"killer owned by another slot": func(h, b *Entity) { h.Owner = 2 },
		"killer outside the hero band": func(h, b *Entity) { h.TypeID = 10 },
		"killer felled":                func(h, b *Entity) { h.HP = -1 },
		"no credit":                    func(h, b *Entity) { b.HasKillCredit, b.KillCreditSource = false, 0 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			hero, body := diaryHero(1), diaryBody(2, 66, 1)
			mutate(&hero, &body)
			w := diaryWorld(t, map[uint16]DiaryUnit{2: {Row: 70, Face: 2}}, hero, body)
			diaryKill(w, 2)
			if d, _ := w.playerDiary(); len(d.Entries) != 0 {
				t.Fatal("the diary rose")
			}
		})
	}
}

func TestDiaryHumanoidVictimRowAbove63IsRejected(t *testing.T) {
	body := diaryBody(2, 66, 1)
	body.Humanoid = true
	w := diaryWorld(t, map[uint16]DiaryUnit{2: {Row: 70, Face: 2}}, diaryHero(1), body)
	diaryKill(w, 2)
	if d, _ := w.playerDiary(); len(d.Entries) != 0 {
		t.Fatal("a Humanoid row above 63 was counted")
	}
}

func TestDiaryCountCapsAtSeventeenAndRemainderFloorsAtZero(t *testing.T) {
	w := diaryWorld(t, nil, diaryHero(1))
	for range 20 {
		w.addDiaryKill(SelfSlot, 70)
	}
	d, _ := w.playerDiary()
	if e := d.Entries[0]; e.Count != 17 || e.Remaining != 1004 {
		t.Fatalf("entry = %+v, want count 17 remaining 1004", e)
	}
	w.savedDiaries[0].Entries[0].Remaining = 0
	w.addDiaryKill(SelfSlot, 70)
	if d, _ := w.playerDiary(); d.Entries[0].Remaining != 0 {
		t.Fatal("remainder went below zero")
	}
}

func TestKnowledgeLevelFollowsTheDiaryNibble(t *testing.T) {
	monster := spEnt(2, 1, 0)
	monster.Owner, monster.TypeID, monster.MapUnitID = 3, 66, 2
	w := diaryWorld(t, map[uint16]DiaryUnit{2: {Row: 70, Face: 2}}, diaryHero(1), monster)
	want := []int{0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 7, 7}
	for count, level := range want {
		for len(w.savedDiaries) == 0 || diaryCount(w.savedDiaries[0], 70) < uint32(count) {
			w.addDiaryKill(SelfSlot, 70)
		}
		if got := w.knowledgeLevelOf(2); got != level {
			t.Fatalf("count %d: level %d, want %d", count, got, level)
		}
	}
	if got := w.knowledgeLevelOf(1); got != KnowledgeFull {
		t.Fatalf("own unit level %d", got)
	}
}

func TestKnowledgeLevelIsZeroOutsideTheTable(t *testing.T) {
	for name, tc := range map[string]struct {
		typeID int32
		unit   DiaryUnit
	}{
		"human type":       {10, DiaryUnit{Row: 70, Face: 2}},
		"type past table":  {81, DiaryUnit{Row: 70, Face: 2}},
		"face zero":        {66, DiaryUnit{Row: 70, Face: 0}},
		"face past nibble": {66, DiaryUnit{Row: 70, Face: 5}},
		"row below 64":     {66, DiaryUnit{Row: 30, Face: 2}},
	} {
		t.Run(name, func(t *testing.T) {
			m := spEnt(2, 1, 0)
			m.Owner, m.TypeID, m.MapUnitID = 3, tc.typeID, 2
			w := diaryWorld(t, map[uint16]DiaryUnit{2: tc.unit}, m)
			for range 16 {
				w.addDiaryKill(SelfSlot, int(tc.unit.Row))
			}
			if got := w.knowledgeLevelOf(2); got != 0 {
				t.Fatalf("level %d, want 0", got)
			}
		})
	}
}

func TestDiaryRoundTripsThroughTheByteForm(t *testing.T) {
	// The Humans row of a person: his saved row, his placement's, or the one
	// installed for him, which a network game lacks.
	people := diaryWorld(t, map[uint16]DiaryUnit{2: {Row: 41}}, diaryHero(1))
	people.SetPersonRows(map[EntityID]uint16{1: 28})
	people.SetPersonRows(map[EntityID]uint16{3: 29})
	for _, c := range []struct {
		person  Entity
		network bool
		row     int
	}{
		{Entity{ID: 1}, false, 28}, {Entity{ID: 3}, false, 29}, {Entity{ID: 4}, false, 0}, {Entity{ID: 1}, true, 0},
		{Entity{ID: 1, MapUnitID: 2}, true, 41},
		{Entity{ID: 1, MapUnitID: 2, SourceBinding: SourceBinding{Class: 2, TokenRow: 300}}, true, 300},
	} {
		if people.networkSession = c.network; people.personRow(&c.person) != c.row {
			t.Errorf("person %+v: row %d, want %d", c.person.SourceBinding, people.personRow(&c.person), c.row)
		}
	}
	// A World LOAD made names the ally the party left out by what the file binds
	// him to; one whom a placement names or who is gone has no row there.
	hero, ally, placed := diaryHero(1), diaryHero(2), diaryHero(3)
	ally.SourceBinding, placed.MapUnitID = SourceBinding{Class: 5, TokenRow: 30, Identity: 16}, 9
	loaded := diaryWorld(t, nil, hero)
	loaded.entities = []Entity{hero, ally, placed}
	loaded.SetPersonRows(map[EntityID]uint16{1: 28, 3: 31, 4: 29})
	loaded.SettlePersonRows()
	if want := map[EntityID]uint16{1: 28, 2: 30}; !maps.Equal(loaded.diary.persons, want) {
		t.Errorf("the rows after LOAD are %v, want %v", loaded.diary.persons, want)
	}
	before := loaded.diary.persons
	forgetLeavingPersons(loaded, &unitLeave{requested: []EntityID{2}})
	loaded.entities = loaded.entities[:1]
	forgetLeavingPersons(loaded, &unitLeave{requested: []EntityID{2}})
	if want := map[EntityID]uint16{1: 28}; !maps.Equal(loaded.diary.persons, want) || len(before) != 2 {
		t.Errorf("the rows after a person is gone are %v, want %v", loaded.diary.persons, want)
	}
	w := diaryWorld(t, nil, diaryHero(1))
	w.addDiaryKill(SelfSlot, 70)
	b, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var back World
	back.SetDiaryUnits(119, nil)
	if err := back.UnmarshalBinary(b); err != nil {
		t.Fatal(err)
	}
	if d, ok := back.playerDiary(); !ok || diaryCount(d, 70) != 1 || back.diary.rows != 119 {
		t.Fatalf("decoded diary = %+v, %v, rows %d", d, ok, back.diary.rows)
	}
}
