package sim

import (
	"encoding/binary"
	"testing"
)

// A held search writes its seven mover fields and reads back whole; a
// search holding no victim clears a key naming an actor and keeps another
// (SAV-1465).
func TestThePursuitSearchTravelsInTheMoverBytes(t *testing.T) {
	w := pursuitLine(t, 14)
	stepRead(w, []Command{cbOrder(1, 2)})
	Step(w, nil)
	e := cbAt(t, w, 1)
	if !e.Pursuit.Held {
		t.Fatal("the fixture needs a held pursuit")
	}
	key := func(id EntityID) uint32 { return 0x5000 + uint32(id) }
	known := func(k uint32) bool { return k == 0x5002 }
	var m [MoverLen]byte
	w.ProjectPursuit(e, &m, key, known)
	if binary.LittleEndian.Uint32(m[0x7c:]) != 0x5002 || m[0x78] != e.Walk.Age ||
		binary.LittleEndian.Uint16(m[0x74:]) != binary.LittleEndian.Uint16(m[0x8c:]) {
		t.Fatalf("mover % x", m[0x70:0x90])
	}
	// The near search's cells: the victim's, and the cell the actor leaves.
	from := packedCell(e.X, e.Y)
	if e.Transit > 0 && e.Stride.Present {
		from = packedCell(e.X-1, e.Y)
	}
	if v, own := binary.LittleEndian.Uint16(m[0x94:]), binary.LittleEndian.Uint16(m[0x96:]); v != packedCell(14, 10) || own != from {
		t.Fatalf("near search cells %#x and %#x, want %#x and %#x", v, own, packedCell(14, 10), from)
	}
	p := e.Pursuit
	want := moverPursuit{Key: 0x5002, Count: p.Count, Aim: packedCell(p.AimX, p.AimY), End: packedCell(p.EndX, p.EndY), Passes: p.Passes, Age: e.Walk.Age}
	if got := moverPursuitOf(&m); got != want {
		t.Fatalf("read %+v, wrote %+v", got, want)
	}
	idle := e
	idle.Pursuit = PursuitSearch{}
	w.ProjectPursuit(idle, &m, key, known)
	if binary.LittleEndian.Uint32(m[0x7c:]) != 0 || binary.LittleEndian.Uint16(m[0x8a:]) != e.Pursuit.Count {
		t.Fatalf("a forgotten victim left % x", m[0x7c:0x8e])
	}
	binary.LittleEndian.PutUint32(m[0x7c:], 0xfffffff0)
	w.ProjectPursuit(idle, &m, key, known)
	if binary.LittleEndian.Uint32(m[0x7c:]) != 0xfffffff0 {
		t.Fatal("a key naming no actor was not kept")
	}
	if a := w.Actions(); a.Actors[0].Pursuit != nil {
		t.Fatal("the first game's supplement carries the search")
	}
	w.game = newGameProfile(ScriptROM2)
	if a := w.Actions(); a.Actors[0].Pursuit == nil || *a.Actors[0].Pursuit != e.Pursuit {
		t.Fatal("the second game's supplement lost the search")
	}
	var second [MoverLen]byte
	if w.ProjectPursuit(e, &second, key, known); second != ([MoverLen]byte{}) {
		t.Fatal("the second game wrote a first-game mover")
	}
}

// A mover that already holds the actor's search keeps the word the search
// state does not carry, +0x74, and takes the walk's pass count +0x78; a
// changed search rewrites both (SAV-1465, AI-415).
func TestAMoverHoldingTheSearchKeepsItsUncarriedWords(t *testing.T) {
	w := pursuitLine(t, 14)
	stepRead(w, []Command{cbOrder(1, 2)})
	Step(w, nil)
	e := cbAt(t, w, 1)
	if !e.Pursuit.Held {
		t.Fatal("the fixture needs a held pursuit")
	}
	key := func(id EntityID) uint32 { return 0x5000 + uint32(id) }
	known := func(k uint32) bool { return k == 0x5002 }
	var m [MoverLen]byte
	w.ProjectPursuit(e, &m, key, known)
	binary.LittleEndian.PutUint16(m[0x74:], 0x7a79)
	want := m
	m[0x78] = e.Walk.Age + 3
	w.ProjectPursuit(e, &m, key, known)
	if m != want {
		t.Fatalf("mover % x, want % x", m[0x70:0x90], want[0x70:0x90])
	}
	moved := e
	moved.Pursuit.Passes++
	w.ProjectPursuit(moved, &m, key, known)
	if binary.LittleEndian.Uint16(m[0x74:]) != binary.LittleEndian.Uint16(m[0x8c:]) {
		t.Fatalf("a changed search kept +0x74: % x", m[0x70:0x90])
	}
}

// A search a LOAD adopted is held before the actor has its victim: the byte
// form keeps it, and the first order at that victim keeps the search and its
// route (SAV-1465, AI-REISSUE-077).
func TestTheFirstOrderAfterALoadKeepsTheAdoptedSearch(t *testing.T) {
	w := pursuitLine(t, 14)
	Step(w, []Command{cbOrder(1, 2)})
	Step(w, nil)
	i := indexOfEntity(w.entities, 1)
	adopted := w.entities[i].Pursuit
	w.entities[i].clearActiveAttack()
	w.entities[i].Pursuit = adopted
	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var loaded World
	if err := loaded.UnmarshalBinary(raw); err != nil {
		t.Fatalf("the byte form refused an adopted search: %v", err)
	}
	route := loaded.Route(1)
	if !loaded.orderAttack(i, 2) {
		t.Fatal("the order was refused")
	}
	if p := loaded.entities[i].Pursuit; p != adopted || len(loaded.Route(1)) != len(route) {
		t.Fatalf("the order left %+v and %d cells, want %+v and %d", p, len(loaded.Route(1)), adopted, len(route))
	}
}

// importedPursuitLine is pursuitLine after an original LOAD whose mover of
// actor 1 holds a search keyed 0x5002, with the identity map's answer victims.
func importedPursuitLine(t *testing.T, victims map[EntityID]EntityID) *World {
	t.Helper()
	w := pursuitLine(t, 14)
	var motions []SavedActorMotion
	for _, e := range w.entities {
		here := packedCell(e.X, e.Y)
		m := SavedActorMotion{Entity: e.ID, Position: SavedActorPosition{Cell: here, PackedCell: here, FineX: 128, FineY: 128}, Mover: constructorHead.Record()}
		if e.ID == 1 {
			binary.LittleEndian.PutUint32(m.Mover[0x7c:], 0x5002)
			binary.LittleEndian.PutUint16(m.Mover[0x8a:], 7)
			binary.LittleEndian.PutUint16(m.Mover[0x76:], packedCell(7, 10))
			binary.LittleEndian.PutUint16(m.Mover[0x8c:], packedCell(14, 10))
			m.Mover[0x09] = 2
		}
		motions = append(motions, m)
	}
	if err := w.ImportOriginalActorMotions(motions, []SavedActorCell{}, nil); err != nil {
		t.Fatal(err)
	}
	w.ImportOriginalPursuits(victims)
	return w
}

// LOAD adopts the search for the victim the identity map names and keeps a
// key the map lacks in the mover; the first order at an adopted victim keeps
// its search (SAV-1465).
func TestLoadAdoptsTheSearchTheIdentityMapNames(t *testing.T) {
	hit := importedPursuitLine(t, map[EntityID]EntityID{1: 2})
	want := PursuitSearch{Held: true, Victim: 2, Count: 7, Passes: 2, EndX: 7, EndY: 10, AimX: 14, AimY: 10}
	if p := cbAt(t, hit, 1).Pursuit; p != want {
		t.Fatalf("hit: %+v, want %+v", p, want)
	}
	if !hit.orderAttack(indexOfEntity(hit.entities, 1), 2) || cbAt(t, hit, 1).Pursuit != want {
		t.Fatalf("the first order left %+v", cbAt(t, hit, 1).Pursuit)
	}
	miss := importedPursuitLine(t, nil)
	if p := cbAt(t, miss, 1).Pursuit; p != (PursuitSearch{}) {
		t.Fatalf("miss: %+v", p)
	}
	if m := miss.motionFor(1); m == nil || binary.LittleEndian.Uint32(m.Mover[0x7c:]) != 0x5002 {
		t.Fatal("miss: the mover lost its key")
	}
}

// A target holding no source identity is keyed by the cell slots its loaded
// binding gave it, the key a SAVE writes for it.
func TestLivePursuitKeysFollowTheLoadedBinding(t *testing.T) {
	w := pursuitLine(t, 14)
	key, known := w.livePursuitKeys()
	if key(2) != 0 || known(0x5002) {
		t.Fatal("an unbound actor was keyed")
	}
	w.cellRecords = []SavedActorCell{{Cell: 1, Ground: SavedActorSlot{Key: 0x5002, Entity: 2, Bound: true}}}
	if key(2) != 0x5002 || !known(0x5002) || known(0x5003) || known(0) {
		t.Fatalf("a slot-keyed actor: key %#x", key(2))
	}
}
