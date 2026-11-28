package game

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// secondOrderOf is a record's order, action state and command byte +8.
func secondOrderOf(r *sav.DocumentRecordData) (order, state uint32, prepared byte) {
	return binary.LittleEndian.Uint32(secondRecordRaw(r, "U50")), binary.LittleEndian.Uint32(secondRecordRaw(r, "U54")),
		secondRecordRaw(r, "URaw184")[8]
}

// A second-game SAVE writes a hero walking in its Move Group under order 1
// with +8 set to 1 (R2-ENGINE-541, R2-ENGINE-1074), the idle hero under 0xc
// and the knights under 0xb. Both LOADs hold the hero. Fails while the
// walking hero is written under order 0xb with +8 zero.
func TestSecondMissionSaveWritesTheWalkOrder(t *testing.T) {
	c := secondGuardMission()
	f, app, screen, _ := secondBagFrontOf(t, secondBagSample(), c)
	secondBagEnter(t, f, app, screen)
	w := f.live.world
	idle := checkSecondMissionFile(t, secondPageSave(t, f, app), 10)
	var hero sim.Entity
	for _, e := range w.Entities() {
		if e.Owner == sim.SelfSlot {
			hero = e
			break
		}
	}
	sim.Step(w, []sim.Command{sim.GroupMoveTo(hero.ID, sim.CellPoint{X: hero.X + 4, Y: hero.Y}, 1)})
	raw := secondPageSave(t, f, app)
	doc := checkSecondMissionFile(t, raw, 10)

	walking, idleHero := 0, 0
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if r.Class != "Unit" && r.Class != "Human" {
			continue
		}
		order, state, prepared := secondOrderOf(r)
		switch {
		case state == 1:
			walking++
			if order != 1 || prepared != 1 {
				t.Fatalf("the walking member writes order %#x with +8 %d, want 1 and 1", order, prepared)
			}
		case order == 0xc:
			idleHero++
			if prepared != 0 {
				t.Fatalf("the idle hero writes +8 %d, want 0", prepared)
			}
		default:
			if order != 0xb || prepared != 0 {
				t.Fatalf("record %d writes order %#x with +8 %d, want the guard's 0xb and 0", i+1, order, prepared)
			}
		}
	}
	if walking != 1 || idleHero != 1 {
		t.Fatalf("%d walking members and %d idle heroes in the file, want 1 and 1", walking, idleHero)
	}
	for i := range idle.Objects {
		r := &idle.Objects[i]
		if r.Class != "Unit" && r.Class != "Human" {
			continue
		}
		if order, _, prepared := secondOrderOf(r); order == 1 || prepared != 0 {
			t.Fatalf("the file before the order writes order %#x with +8 %d", order, prepared)
		}
	}

	cold := secondMissionLoadBytesOf(t, c, raw)
	if cold.live == nil {
		t.Fatal("the file does not LOAD")
	}
	assertCurrentActorsEqual(t, w, cold.live.world, "cold LOAD")
	if cold.live.world.Tick() != w.Tick() {
		t.Fatalf("the engine's LOAD holds tick %d, want %d", cold.live.world.Tick(), w.Tick())
	}
	bare, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	bare.State.ValueRecords = slices.DeleteFunc(slices.Clone(bare.State.ValueRecords), func(r sav.CityStateRecordData) bool {
		return strings.EqualFold(r.Path, sav.NativeFormPath)
	})
	bareRaw, err := sav.EncodeDocumentData(bare)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), bareRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, _ := secondMissionLoadOf(t, c, dir, "game0001.sav")
	if loaded.live == nil {
		t.Fatal("the file's records alone do not LOAD")
	}
	if e, ok := loaded.live.world.Entity(hero.ID); !ok || !e.Alive() {
		t.Fatal("the records' LOAD holds no hero")
	}
}
