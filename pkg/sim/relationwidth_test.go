package sim

import "testing"

// relationSlots is the first game's width, the one the first-game tests of
// this package build their relations, purses and formations at.
const relationSlots = firstWidth

// relationWidthWorld is a World of the game dialect d whose two actors belong
// to Players 60 and 61, and whose Players 3 and 4 hold a stance each.
func relationWidthWorld(t *testing.T, d ScriptDialect) *World {
	t.Helper()
	s, err := newScript(d, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, b := cbEnt(1, 2, 2), cbEnt(2, 3, 2)
	a.Owner, b.Owner = 60, 61
	w := scriptWorld(t, s, []Entity{a, b})
	w.relations.changeRelation(3, 4, 1)
	w.relations.turnHostile(4, 3)
	return w
}

// A second-game World holds a relation between Players 60 and 61: script
// action 10 and a blow write it, Relations reads it, and the byte form keeps
// it through a decode. The Player's group of Player 60 resolves to its actor,
// and the Player's per-Player settings hold. Fails while the matrix is 50 by
// 50 in both games.
func TestSecondGameRelationCoversPlayersSixtyAndSixtyOne(t *testing.T) {
	w := relationWidthWorld(t, ScriptROM2)
	narrow, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if narrow[0] == widePlayersFormVersion {
		t.Fatal("a World naming no Player past 49 writes the wide Players form")
	}
	w.relations.changeRelation(60, 61, 2)
	w.relations.turnHostile(61, 60)
	if got := w.Relations().Byte(60, 61); got != 2 {
		t.Fatalf("action 10 leaves M[60][61] at %#x, want 2", got)
	}
	if !w.SetAutoCast(60, DefaultAutoCast) || !w.SetPurse(61, 7) || !w.ImportAutoHealing(61, 40) {
		t.Fatal("Player 60 or 61 holds no per-Player setting")
	}
	w.setFormationMode(61, 1)
	check := func(name string, w *World) {
		t.Helper()
		rel := w.Relations()
		if got := rel.Byte(60, 61); got != 2 {
			t.Fatalf("%s: M[60][61] is %#x, want 2", name, got)
		}
		if p, ok := w.AutoHealing(61); w.Purse(61) != 7 || w.FormationMode(61) != 1 || !ok || p != 40 {
			t.Fatalf("%s: Player 61 holds purse %d, formation %d, healing %d/%v",
				name, w.Purse(61), w.FormationMode(61), p, ok)
		}
		if !rel.Hostile(61, 60) {
			t.Fatalf("%s: Player 61 is not hostile to Player 60", name)
		}
		if got := rel.Byte(3, 4); got != 1 {
			t.Fatalf("%s: M[3][4] is %#x, want 1", name, got)
		}
		if !w.AutoCastStored(60) {
			t.Fatalf("%s: Player 60 lost its automatic-casting setting", name)
		}
		groups, err := w.resolveSavedGroups(playerGroupBase + 60)
		if err != nil || len(groups) != 1 || len(groups[0].Members) != 1 || groups[0].Members[0].Entity != 1 {
			t.Fatalf("%s: the Player's group of Player 60 resolves to %v (%v), want actor 1", name, groups, err)
		}
	}
	check("the World", w)
	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if raw[0] != widePlayersFormVersion {
		t.Fatalf("the byte form opens with version %d, want the wide Players form", raw[0])
	}
	var back World
	if err := back.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	check("the decoded World", &back)
	again, err := back.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(raw) {
		t.Fatal("the decoded World marshals to other bytes")
	}
}

// The first game's matrix stays 50 by 50: a write at Player 60 or past is
// ignored, the Player's group of Player 60 names no actor, and the World
// keeps its pinned hash.
func TestFirstGameRelationKeepsItsWidthAndHash(t *testing.T) {
	w := relationWidthWorld(t, ScriptROM1)
	w.relations.changeRelation(60, 61, 2)
	w.relations.turnHostile(61, 60)
	w.relations.changeRelation(49, 3, 1)
	rel := w.Relations()
	if got := rel.Byte(60, 61); got != 0 {
		t.Fatalf("M[60][61] is %#x in the first game, want 0", got)
	}
	if got := rel.Byte(49, 3); got != 1 {
		t.Fatalf("M[49][3] is %#x, want 1", got)
	}
	if w.SetAutoCast(60, DefaultAutoCast) {
		t.Fatal("the first game stores a setting for Player 60")
	}
	if groups, _ := w.resolveSavedGroups(playerGroupBase + 60); len(groups) != 0 {
		t.Fatalf("the first game's Player's group of Player 60 resolves to %v", groups)
	}
	if got := w.Hash(); got != firstGameRelationHash {
		t.Fatalf("the first game's World hashes to %#016x, want %#016x", got, firstGameRelationHash)
	}
}

// firstGameRelationHash is TestFirstGameRelationKeepsItsWidthAndHash's World
// hash at the engine before the second game's 70 by 70 matrix.
const firstGameRelationHash uint64 = 0xdfcf9b19b8505414
