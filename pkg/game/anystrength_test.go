package game

import (
	"bytes"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func duelMapBytes() []byte {
	return synth.ALM(synth.ALMOptions{Width: 40, Height: 40,
		Units: []synth.ALMUnit{{X: 20<<8 | 128, Y: 16<<8 | 128, ClassID: 70, UnitID: 91, Owner: 3}}})
}

func duelFront(t *testing.T, health, low, high int32) *FrontEnd {
	f := poolFixtureFrontMap(t, duelMapBytes())
	f.Table, f.Humans = actorRegistryTable(), fourBaseHumans()
	row := f.Table.Units.(dbCollection)[1].params
	row[4], row[11], row[12], row[29], row[30] = health, low, high, 70, 0
	f.Table.Humans = append(fourBaseHumans(), dbEntry{name: "actor runtime", params: humansParams(50, 0, 5)})
	f.Campaign = resolved(Campaign{Main: []int{10}, Offered: []int{10}, Chapters: map[int]Chapter{10: {Mission: 10}}}, nil)
	return f
}

// A fighter of 200 strength plays with whole numbers: he strikes a creature of
// 5,000,000 health, is wounded and healed, is saved as SAVX and is loaded the
// same (DIV-7018, DIV-7019, DIV-7020).
func TestAFighterOf200StrengthPlaysSavesAndLoads(t *testing.T) {
	const creatureHealth, wound, heal = 5000000, 300000000, 30000
	front := func() *FrontEnd { return duelFront(t, creatureHealth, 200000, 400000) }
	f := front()
	party := f.ChargenParty(ui.ChargenResult{Name: "Strong", Choices: []int{0, 0, 1}, Stats: []int{31, 27, 24, 29}})
	party[0].Hero.Body = 200
	potion := sim.ItemInstance{Code: 0x0e07, Kind: 3, Price: 500, Effects: []sim.ItemEffect{{Kind: 6, Operand: heal}}}
	party[0].CarriedItems, party[0].Carried = []sim.ItemInstance{potion}, []uint16{potion.Code}
	if err := f.App("any strength").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
		t.Fatal(err)
	}
	w, id := f.live.world, f.live.mission.ids[0]
	hero := generatedCampaignEntity(t, f, id)
	d := party[0].Hero.Recompute(party[0].Profile, data.Loadout{})
	if hero.MaxHP != d.HealthMax || hero.MaxHP < 400000000 || hero.DamageBase != d.Combat.DamageBase || hero.DamageBase < 9495263 || hero.ToHit < 37981000 {
		t.Fatalf("the hero plays health %d, damage %d, to-hit %d; the formulas give %+v", hero.MaxHP, hero.DamageBase, hero.ToHit, d)
	}
	victim := poolEntity(t, w, 91)
	if victim.MaxHP != creatureHealth || victim.DamageBase != 200000 || victim.DamageSpread != 200000 {
		t.Fatalf("the creature's row gives health %d, damage %d and %d", victim.MaxHP, victim.DamageBase, victim.DamageSpread)
	}
	sim.Step(w, []sim.Command{sim.Attack(id, victim.ID)})
	for i := 0; i < 600 && victim.HP == creatureHealth; i++ {
		sim.Step(w, nil)
		victim, _ = w.Entity(victim.ID)
	}
	if lost := creatureHealth - victim.HP; lost < hero.DamageBase || lost > hero.DamageBase+hero.DamageSpread {
		t.Fatalf("the blow cost %d, want %d to %d", lost, hero.DamageBase, hero.DamageBase+hero.DamageSpread)
	}
	sim.Step(w, []sim.Command{sim.Damage(id, wound)})
	before := generatedCampaignEntity(t, f, id)
	sim.Step(w, []sim.Command{sim.UsePotion(id, 0)})
	healed := generatedCampaignEntity(t, f, id)
	if before.HP > hero.MaxHP-wound || healed.HP < before.HP+heal || healed.HP >= hero.MaxHP {
		t.Fatalf("health %d after the potion, from %d of %d", healed.HP, before.HP, hero.MaxHP)
	}
	raw, _, _ := saveCurrentEffect(t, f)
	if ext := saveExtOf(raw); ext != ".savx" {
		t.Fatalf("the save is %s, want .savx", ext)
	}
	cold := front()
	open, town, err := cold.RestoreOriginal(raw)
	if err != nil || town {
		t.Fatal("LOAD", town, err)
	}
	if err := cold.App("any strength loaded").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	assertCurrentWorldEqual(t, w, cold.live.world, "SAVE and LOAD")
	if got := cold.live.mission.party[0].Hero; got != f.live.mission.party[0].Hero {
		t.Fatalf("the loaded hero is %+v, want %+v", got, f.live.mission.party[0].Hero)
	}
	f.live.mission.party[0].Hero.Body = 300
	if top := valuesOf(sim.Entity{DamageBase: 1<<31 - 1, DamageSpread: 9}).DamageMax; top != 1<<31-1 {
		t.Fatalf("the sheet's highest damage is %d", top)
	}
	checkCodedCreatures(t)
}

// checkCodedCreatures: a second-game save with creatures whose pair passes
// what two plain bytes state is a .sav, its records hold the pair in fifteens,
// and a LOAD of it, and of those records alone as the original writes them,
// gives the pair back (DIV-7020). A pair no code states stands in its record
// as the nearest below it, and the row beside the records gives it whole.
func checkCodedCreatures(t *testing.T) {
	t.Helper()
	row := func(name string, id, low, high int32) dbEntry {
		p := make([]int32, 62)
		for i := range p {
			p[i] = -1
		}
		p[4], p[11], p[12], p[29], p[30], p[55] = 500, low, high, 71, 4, id
		return dbEntry{name: name, params: p}
	}
	unit := func(x uint32, id uint32, at uint16) alm.Unit {
		return alm.Unit{X: x<<8 | 0x80, Y: 64<<8 | 0x80, ClassID: 9, ClassSubID: 1, ServerID: id, Owner: 2, UnitID: at, GroupID: 6}
	}
	content := secondMissionContent{side: 128, players: 2,
		creatures: map[int]dbEntry{2: row("Wide", 9101, 262, 4047), 3: row("Middle", 9102, 197, 393)},
		units:     []alm.Unit{unit(64, 9101, 91), unit(68, 9102, 92)}}
	pairs := map[uint16][2]int32{91: {255, 3780}, 92: {195, 195}}
	coded := map[uint32][]byte{91: {0x91, 0xfc}, 92: {0x8d, 0x0d}}
	check := func(name string, f *FrontEnd, raw []byte) {
		t.Helper()
		for id, want := range pairs {
			if e := poolEntity(t, f.live.world, id); e.HP != 500 || [2]int32{e.DamageBase, e.DamageSpread} != want {
				t.Fatalf("%s: creature %d has health %d and damage %d and %d, want 500 and %v", name, id, e.HP, e.DamageBase, e.DamageSpread, want)
			}
		}
		if ext := saveExtOf(raw); ext != ".sav" {
			t.Fatalf("%s: the save is %s, want .sav", name, ext)
		}
		seen := 0
		for _, r := range checkSecondMissionFile(t, raw, 10).Objects {
			id, _ := secondRecordValue(r, "T08")
			if want := coded[id]; r.Class == "Unit" && want != nil {
				seen++
				if b, err := savedActorRaw(&r, "UA6", 24); err != nil || !bytes.Equal(b[14:16], want) {
					t.Fatalf("%s: creature %d is stored as %x, want %x (%v)", name, id, b[14:16], want, err)
				}
			}
		}
		if seen != len(coded) {
			t.Fatalf("%s: %d creature records, want %d", name, seen, len(coded))
		}
	}
	f, _, raw := startSecondMissionFixture(t, content)
	check("SAVE", f, raw)
	cold, _ := loadSecondMissionFixture(t, content, raw)
	check("LOAD", cold, raw)
	assertCurrentWorldEqual(t, f.live.world, cold.live.world, "second game SAVE and LOAD")

	original, app := loadSecondMissionFixture(t, content, editSecondRecordsOnly(t, raw, func(*sav.DocumentData) {}))
	again := secondPageSave(t, original, app)
	check("LOAD of the records alone", original, again)
	cold, app = loadSecondMissionFixture(t, content, again)
	check("its SAVE and LOAD", cold, again)
	// A World knows which kind of record it was loaded from, so the whole
	// hash is compared from the first LOAD of the engine's document on.
	assertCurrentActorsEqual(t, original.live.world, cold.live.world, "original records, SAVE and LOAD")
	last, _ := loadSecondMissionFixture(t, content, secondPageSave(t, cold, app))
	assertCurrentWorldEqual(t, cold.live.world, last.live.world, "the next SAVE and LOAD")

	engine, err := sav.EngineDocument(raw)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sav.DecodeDocumentData(engine)
	if err != nil {
		t.Fatal(err)
	}
	a, err := readCurrentActions(&doc)
	if err != nil || a == nil || a.exceeds(&doc, true) {
		t.Fatal("the pairs of the engine's document exceed", err)
	}
	for i := range doc.Objects {
		if id, _ := secondRecordValue(doc.Objects[i], "T08"); id == 92 && doc.Objects[i].Class == "Unit" {
			b, _ := savedActorRaw(&doc.Objects[i], "UA6", 24)
			b[14], b[15] = 202, 202
		}
	}
	if !a.exceeds(&doc, true) {
		t.Fatal("a pair of 202 and 202, which no code states, does not exceed")
	}

	for _, c := range []struct {
		pair   [2]int32
		stored []byte
	}{{[2]int32{202, 202}, coded[92]}, {[2]int32{262, -65}, []byte{0x91, 0}}, {[2]int32{20, -5}, []byte{20, 0}},
		{[2]int32{255, 0}, []byte{0x91, 0}}, {[2]int32{300, 150}, []byte{0x94, 0x0a}}} {
		held, _ := loadSecondMissionFixture(t, content, again)
		id := poolEntity(t, held.live.world, 92).ID
		for _, row := range held.live.world.ActorKinds() {
			if row.ID == id {
				row.Kind.Damage = &c.pair
				if err := held.live.world.RestoreActorKinds([]sim.ActorKindRow{row}); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, save := range []string{"the first SAVE", "the second SAVE"} {
			raw = savedMission(t, held)
			stored := false
			for _, r := range checkSecondMissionFile(t, raw, 10).Objects {
				if id, _ := secondRecordValue(r, "T08"); id == 92 && r.Class == "Unit" {
					b, err := savedActorRaw(&r, "UA6", 24)
					if stored = err == nil && bytes.Equal(b[14:16], c.stored); !stored {
						t.Errorf("%s: the pair %v is stored as %x, want %x (%v)", save, c.pair, b[14:16], c.stored, err)
					}
				}
			}
			held, _ = loadSecondMissionFixture(t, content, withoutEngineLeaf(t, raw))
			if e := poolEntity(t, held.live.world, 92); !stored || e.DamageBase != c.pair[0] || e.DamageSpread != c.pair[1] {
				t.Errorf("%s: the records and their rows give damage %d and %d, want %v", save, e.DamageBase, e.DamageSpread, c.pair)
			}
		}
	}
}
