package game

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// secondGradeServerID is a Units row's serverID a kill-grade block holds.
const secondGradeServerID = 1234

// secondCommandMission is the guard and creature mission with the building
// caster of the caster fixture and a row of secondGradeServerID.
func secondCommandMission() secondMissionContent {
	c, p := secondSlotCreatureMission(), casterFixtureMission()
	c.objects, c.actions, c.pointers, c.main, c.font, c.casters = p.objects, p.actions, p.pointers, p.main, p.font, p.casters
	graded := slices.Clone(c.creatures[2].params)
	graded[29], graded[55] = 72, secondGradeServerID
	c.creatures[3] = dbEntry{name: "Graded", params: graded}
	return c
}

func secondCommandFresh(t *testing.T, c secondMissionContent) []byte {
	t.Helper()
	f, app, screen, _ := secondBagFrontOf(t, secondBagSample(), c)
	secondBagEnter(t, f, app, screen)
	return secondPageSave(t, f, app)
}

// secondCommandLoad is the mission a SAVE of c LOADs from its edited records
// alone.
func secondCommandLoad(t *testing.T, c secondMissionContent, edit func(*sav.DocumentData)) (*FrontEnd, *ui.App) {
	t.Helper()
	return casterLoad(t, c, editSecondRecordsOnly(t, secondCommandFresh(t, c), edit))
}

func secondCommandResave(t *testing.T, c secondMissionContent, edit func(*sav.DocumentData)) sav.DocumentData {
	t.Helper()
	f, app := secondCommandLoad(t, c, edit)
	return checkSecondMissionFile(t, secondPageSave(t, f, app), 10)
}

func secondCreatureRecord(t *testing.T, doc *sav.DocumentData) *sav.DocumentRecordData {
	t.Helper()
	return secondCreatureRecordByID(t, doc, secondSpellUnitID)
}

func secondCreatureRecordByID(t *testing.T, doc *sav.DocumentData, id uint16) *sav.DocumentRecordData {
	t.Helper()
	for i := range doc.Objects {
		if v, _ := savedStructureValue(&doc.Objects[i], "T08"); doc.Objects[i].Class == "Unit" && v == uint32(id) {
			return &doc.Objects[i]
		}
	}
	t.Fatalf("no creature record for placement %d", id)
	return nil
}

// secondHeroCommandRecord is the record of the hero, the Human with no map unit.
func secondHeroCommandRecord(t *testing.T, doc *sav.DocumentData) *sav.DocumentRecordData {
	t.Helper()
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if owner, _ := savedStructureValue(r, "T08"); r.Class == "Human" && owner != 7 && owner != 8 {
			return r
		}
	}
	t.Fatal("no hero record")
	return nil
}

func secondCommandBlock(r *sav.DocumentRecordData) []byte { return secondRecordRaw(r, "URaw184") }

// secondPlayerRecords is each Player record in file order.
func secondPlayerRecords(doc *sav.DocumentData) (out []*sav.DocumentRecordData) {
	for _, object := range doc.Players {
		if object != 0 {
			out = append(out, &doc.Objects[object-1])
		}
	}
	return out
}

func TestSecondCreatureDetectorLoadsAndSaves(t *testing.T) {
	c := secondCommandMission()
	doc := secondCommandResave(t, c, func(doc *sav.DocumentData) {
		b := secondCommandBlock(secondCreatureRecord(t, doc))
		b[0x14], b[0x71] = 4, 4
		sav.PutOrderWithdrawalThresholds(b, 15, 4)
	})
	b := secondCommandBlock(secondCreatureRecord(t, &doc))
	if withdraw, wimpy, _ := sav.OrderWithdrawalThresholds(b); b[0x14] != 4 || withdraw != 15 || wimpy != 4 || b[0x71] != 4 {
		t.Fatalf("the creature's command holds %d/%d/%d/%d, want the file's 4/15/4/4", b[0x14], withdraw, wimpy, b[0x71])
	}
	f, _ := secondCommandLoad(t, c, func(doc *sav.DocumentData) { secondCommandBlock(secondCreatureRecord(t, doc))[0x71] = 4 })
	if got := secondSpellCreature(t, f.live.world).SeeInvisible; got != 4 {
		t.Fatalf("the loaded creature detects at %d, want the file's 4", got)
	}
}

func TestSecondCreatureRecordHoldsItsBagIndexAndManaReserve(t *testing.T) {
	c := secondCommandMission()
	c.creatures[2].params[6] = 300
	check := func(doc sav.DocumentData, want uint32) {
		t.Helper()
		r := secondCreatureRecord(t, &doc)
		index, _ := savedStructureValue(r, "Inventory1C")
		if reserve, _ := savedStructureValue(r, "UA0"); index != 0x7fff || reserve != want {
			t.Fatalf("the creature's bag index is %#x and its mana reserve %d, want 0x7fff and %d", index, reserve, want)
		}
	}
	check(checkSecondMissionFile(t, secondCommandFresh(t, c), 10), 300)
	check(secondCommandResave(t, c, func(doc *sav.DocumentData) {
		if err := savedStructureSetValue(secondCreatureRecord(t, doc), "UA0", 285); err != nil {
			t.Fatal(err)
		}
	}), 285)
}

func TestSecondLoadKeepsAUnitsTimedEffect(t *testing.T) {
	c := secondCommandMission()
	keep := func(*sav.DocumentData) {}
	f, app := secondCommandLoad(t, c, keep)
	id := secondSpellCreature(t, f.live.world).ID
	want := []sim.ActiveEffect{
		{Target: id, Spell: 12, Kind: sim.EffectInvisible, Mode: 1, Remaining: 128},
		{Target: id, Spell: 20, Kind: sim.EffectBless, Mode: 1, Magnitude: 28, Remaining: 200},
		{Target: id, Spell: 27, Kind: sim.EffectAbsorption, Mode: 1, Magnitude: 5, Remaining: 506},
		{Target: id, Spell: 28, Kind: sim.EffectCurse, Mode: 1, Magnitude: 32, Remaining: 300},
	}
	if err := f.live.world.ImportOriginalAttachedEffects(want); err != nil {
		t.Fatal(err)
	}
	raw := secondPageSave(t, f, app)
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	refs, _ := savedObjectRefs(secondCreatureRecord(t, &doc), "Effects")
	if len(refs) != len(want) {
		t.Fatalf("effect refs %v", refs)
	}
	for _, ref := range refs {
		r := &doc.Objects[ref-1]
		spell := quietValue(t, r, "E0C")
		tag, ok := map[uint32]uint32{12: 0, 20: 0, 27: 16, 28: 0}[spell]
		if !ok || quietValue(t, r, "E3C") != tag || quietValue(t, r, "T0E") != 2*spell+8 {
			t.Fatalf("spell %d: kind/type %d/%d, want %d/%d", spell, quietValue(t, r, "E3C"), quietValue(t, r, "T0E"), tag, 2*spell+8)
		}
		if old, ok := map[uint32]uint32{12: 38, 20: 39, 28: 40}[spell]; ok {
			quietSet(t, r, "E3C", old)
		}
	}
	legacy, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range [][]byte{raw, legacy, withoutEngineDocument(t, raw), withoutEngineDocument(t, legacy)} {
		loaded, _ := casterLoad(t, c, file)
		if got := loaded.live.world.ActiveEffects(); !slices.Equal(got, want) {
			t.Fatalf("the loaded world holds effects %+v, want %+v", got, want)
		}
	}
}

func TestSecondCreatureDetectorSavesTheTemplates(t *testing.T) {
	c := secondCommandMission()
	c.creatures[2].params[36] = 4
	doc := checkSecondMissionFile(t, secondCommandFresh(t, c), 10)
	if got := secondCommandBlock(secondCreatureRecord(t, &doc))[0x71]; got != 4 {
		t.Fatalf("the creature's detector byte is %d, want the live 4", got)
	}
}

func TestSecondHumanCommandKeepsItsDetectorByte(t *testing.T) {
	for _, want := range []byte{1, 7} {
		doc := secondCommandResave(t, secondCommandMission(), func(doc *sav.DocumentData) {
			b := secondCommandBlock(secondKnightRecord(t, doc, 7))
			if b[0x71] != 1 {
				t.Fatalf("a new Human's command byte +0x71 is %d, want the constructor's 1", b[0x71])
			}
			b[0x71] = want
		})
		if got := secondCommandBlock(secondKnightRecord(t, &doc, 7))[0x71]; got != want {
			t.Fatalf("the Human's command byte +0x71 is %d, want %d", got, want)
		}
	}
}

func TestSecondCommandRangeKeepsTheFileUntilAnOrderResets(t *testing.T) {
	c := secondCommandMission()
	f, app := secondCommandLoad(t, c, func(doc *sav.DocumentData) {
		secondCommandBlock(secondCreatureRecord(t, doc))[0x14] = 4
		secondCommandBlock(secondKnightRecord(t, doc, 7))[0x14] = 9
		secondCommandBlock(secondHeroCommandRecord(t, doc))[0x14] = 6
	})
	hero := f.live.world.Entities()[0]
	for _, e := range f.live.world.Entities() {
		if e.Owner == sim.SelfSlot && e.MapUnitID == 0 {
			hero = e
			break
		}
	}
	sim.Step(f.live.world, []sim.Command{sim.MoveTo(hero.ID, sim.CellPoint{X: hero.X + 2, Y: hero.Y})})
	doc := checkSecondMissionFile(t, secondPageSave(t, f, app), 10)
	got := [3]byte{secondCommandBlock(secondCreatureRecord(t, &doc))[0x14], secondCommandBlock(secondKnightRecord(t, &doc, 7))[0x14], secondCommandBlock(secondHeroCommandRecord(t, &doc))[0x14]}
	if want := [3]byte{4, 9, hero.Reach}; got != want {
		t.Fatalf("command ranges %v, want %v: the file's, and the reach of the ordered hero", got, want)
	}
}

func TestSecondCommandSavesTheSelectedBookSpell(t *testing.T) {
	c := secondMageMission()
	block := func(doc *sav.DocumentData) []byte {
		return secondCommandBlock(secondCreatureRecordByID(t, doc, secondMageNecro))
	}
	_, _, raw := startSecondMissionFixture(t, c)
	f, app := loadSecondMissionFixture(t, c, editSecondRecordsOnly(t, raw, func(doc *sav.DocumentData) {
		block(doc)[0x78] = secondMageDrainLife
	}))
	w := f.live.world
	mage := secondMageEntity(t, w, secondMageNecro)
	if mage.AutoSpells.Only() != secondMageDrainLife {
		t.Fatalf("records alone loaded spell %d, want Drain Life", mage.AutoSpells.Only())
	}
	for _, spell := range []byte{0, secondMageDrainLife} {
		sim.Step(w, []sim.Command{sim.Autocast(mage.ID, sim.SpellID(spell))})
		raw = secondPageSave(t, f, app)
		doc := checkSecondMissionFile(t, raw, 10)
		if got := block(&doc)[0x78]; got != spell {
			t.Fatalf("saved command holds spell %d, want %d", got, spell)
		}
		again, _ := loadSecondMissionFixture(t, c, raw)
		if got := secondMageEntity(t, again.live.world, secondMageNecro).AutoSpells.Only(); got != uint16(spell) {
			t.Fatalf("cold load holds spell %d, want %d", got, spell)
		}
	}
}

func TestSecondCommandPostKeepsItsPresence(t *testing.T) {
	c := secondCommandMission()
	doc := secondCommandResave(t, c, func(doc *sav.DocumentData) {
		le := binary.LittleEndian
		le.PutUint16(secondCommandBlock(secondHeroCommandRecord(t, doc)), 0x290b)
		le.PutUint16(secondCommandBlock(secondKnightRecord(t, doc, 7)), 0)
		le.PutUint16(secondCommandBlock(secondKnightRecord(t, doc, 8)), 0x3031)
	})
	le := binary.LittleEndian
	got := [3]uint16{le.Uint16(secondCommandBlock(secondHeroCommandRecord(t, &doc))), le.Uint16(secondCommandBlock(secondKnightRecord(t, &doc, 7))), le.Uint16(secondCommandBlock(secondKnightRecord(t, &doc, 8)))}
	if want := [3]uint16{0x290b, 0, 0x3031}; got != want {
		t.Fatalf("command posts %#04x, want the file's %#04x", got, want)
	}
}

// secondCommandLive are the command bytes a live state or another row holds.
func secondCommandLive(at int) bool {
	for _, span := range [][2]int{{0, 2}, {8, 9}, {0x0a, 0x10}, {0x10, 0x18}, {0x18, 0x1c}, {0x20, 0x24}, {0x28, 0x2c}, {0x30, 0x34}, {0x3c, 0x3e}, {0x40, 0x48},
		{0x50, 0x5b}, {0x60, 0x61}, {0x68, 0x6c}, {0x71, 0x72}, {0x78, 0x79}, {0x7c, 0x9e}, {0xac, 0xb0}} {
		if at >= span[0] && at < span[1] {
			return true
		}
	}
	return false
}

func secondCommandPayload(block []byte) []byte {
	var out []byte
	for at, b := range block {
		if !secondCommandLive(at) {
			out = append(out, b)
		}
	}
	return out
}

func secondCommandMark(block []byte, seed byte) {
	for at := range block {
		if !secondCommandLive(at) {
			block[at] = seed + byte(at)
		}
	}
}

func TestSecondCommandPayloadAndReferencesSurviveASave(t *testing.T) {
	c := secondCommandMission()
	le := binary.LittleEndian
	slots := []int{0x0c, 0x10, 0x18, 0x20, 0x28, 0x30, 0x68}
	const stale = 0x7abc1234
	var want []byte
	f, app := secondCommandLoad(t, c, func(doc *sav.DocumentData) {
		b := secondCommandBlock(secondKnightRecord(t, doc, 7))
		secondCommandMark(b, 3)
		want = secondCommandPayload(b)
		key := quietValue(t, secondKnightRecord(t, doc, 8), "Identity")
		for _, at := range slots {
			le.PutUint32(b[at:], key)
		}
		le.PutUint32(b[0x68:], stale)
	})
	check := func(name string, raw []byte) {
		t.Helper()
		doc := checkSecondMissionFile(t, raw, 10)
		b, key := secondCommandBlock(secondKnightRecord(t, &doc, 7)), quietValue(t, secondKnightRecord(t, &doc, 8), "Identity")
		if got := secondCommandPayload(b); !bytes.Equal(got, want) {
			t.Fatalf("%s: the payload is % x, want % x", name, got, want)
		}
		for _, at := range slots {
			expect := key
			if at == 0x68 {
				expect = stale
			}
			if got := le.Uint32(b[at:]); got != expect {
				t.Fatalf("%s: reference +%#x is %#x, want %#x", name, at, got, expect)
			}
		}
	}
	raw := secondPageSave(t, f, app)
	check("the records' SAVE", raw)
	again, againApp := casterLoad(t, c, raw)
	check("the engine document's SAVE", secondPageSave(t, again, againApp))
}

// secondPlayerGrades is block's bytes at id, zero and the mapped id.
func secondPlayerGrades(t *testing.T, r *sav.DocumentRecordData, ids ...int) (out []byte) {
	t.Helper()
	for _, id := range ids {
		out = append(out, documentRawBytes(t, r, sav.KillGradeBlock)[id])
	}
	return out
}

func TestSecondMissionRestoresEachPlayersGoldCountsAndManaReserve(t *testing.T) {
	c := secondCommandMission()
	type values struct {
		gold, reserve uint32
		counts        sim.PlayerTally
	}
	want := map[uint32]values{}
	f, app := secondCommandLoad(t, c, func(doc *sav.DocumentData) {
		for _, r := range secondPlayerRecords(doc) {
			slot := quietValue(t, r, "Slot")
			v := values{700 + slot, 40 + slot, sim.PlayerTally{Monsters: 1500 + slot, Players: 20 + slot, Deaths: 3 + slot}}
			want[slot] = v
			quietSet(t, r, "Money", v.gold)
			quietSet(t, r, "F48", v.counts.Monsters)
			quietSet(t, r, "F4C", v.counts.Players)
			quietSet(t, r, "F54", v.counts.Deaths)
			quietSet(t, r, "F58", v.reserve)
		}
	})
	if len(want) < 2 {
		t.Fatal("need distinct Player slots")
	}
	check := func(w *sim.World) {
		t.Helper()
		for slot, v := range want {
			percent, present := w.AutoHealing(slot)
			got := values{w.Purse(slot), percent, w.PlayerTally(slot)}
			if !present || got != v {
				t.Fatalf("slot %d holds %+v, reserve present %t, want %+v", slot, got, present, v)
			}
		}
	}
	check(f.live.world)
	for slot, v := range want {
		v.counts.Monsters++
		f.live.world.SetPlayerTally(slot, v.counts)
		want[slot] = v
	}
	raw := secondPageSave(t, f, app)
	for _, file := range [][]byte{raw, withoutEngineDocument(t, raw)} {
		again, _ := casterLoad(t, c, file)
		check(again.live.world)
	}
}

func TestSecondPlayersKeepTheirOwnKillGrades(t *testing.T) {
	const mapped, unmapped = secondGradeServerID, 2559
	c := secondCommandMission()
	doc := secondCommandResave(t, c, func(doc *sav.DocumentData) {
		for i, r := range secondPlayerRecords(doc) {
			documentRawBytes(t, r, sav.KillGradeBlock)[mapped] = byte(11 + i)
		}
	})
	for i, r := range secondPlayerRecords(&doc) {
		if got := secondPlayerGrades(t, r, mapped, unmapped)[0]; got != byte(11+i) {
			t.Fatalf("Player %d grade of serverID %d is %d, want %d", i, mapped, got, 11+i)
		}
	}
	if len(secondPlayerRecords(&doc)) < 2 {
		t.Fatal("the fixture holds one Player")
	}
}

func TestSecondKillGradesKeepUnmappedBytes(t *testing.T) {
	const unmapped = 2559
	doc := secondCommandResave(t, secondCommandMission(), func(doc *sav.DocumentData) {
		for i, r := range secondPlayerRecords(doc) {
			b := documentRawBytes(t, r, sav.KillGradeBlock)
			b[0], b[unmapped] = byte(21+i), byte(31+i)
		}
	})
	for i, r := range secondPlayerRecords(&doc) {
		if got, want := secondPlayerGrades(t, r, 0, unmapped), []byte{byte(21 + i), byte(31 + i)}; !bytes.Equal(got, want) {
			t.Fatalf("Player %d holds grades %v at byte zero and an unmapped ID, want %v", i, got, want)
		}
	}
}

func TestSecondPlayersKeepTheirPreferenceBytes(t *testing.T) {
	const last = 35
	plant := func(r *sav.DocumentRecordData, i int) {
		p := documentRawBytes(t, r, sav.PlayerPreferenceName)
		p[0], p[0x1e], p[last] = byte(41+i), byte(51+i), byte(61+i)
	}
	doc := secondCommandResave(t, secondCommandMission(), func(doc *sav.DocumentData) {
		for i, r := range secondPlayerRecords(doc) {
			cast := byte(0xff)
			if i == 0 {
				cast = byte(sim.DefaultAutoCast)
			}
			if p := documentRawBytes(t, r, sav.PlayerPreferenceName); p[sav.PlayerAutoCastByte] != cast || p[last] != 0 {
				t.Fatalf("a new Player holds % x", p)
			}
			plant(r, i)
		}
	})
	for i, r := range secondPlayerRecords(&doc) {
		p := documentRawBytes(t, r, sav.PlayerPreferenceName)
		if got, want := []byte{p[0], p[0x1e], p[last]}, []byte{byte(41 + i), byte(51 + i), byte(61 + i)}; !bytes.Equal(got, want) {
			t.Fatalf("Player %d holds % x at +0, +0x1e and the last byte, want % x", i, got, want)
		}
	}
}

// The local Player's formation is the program's after a LOAD, Auto here; any
// other Player keeps the file's.
func TestSecondPlayersKeepTheirFormation(t *testing.T) {
	c := secondCommandMission()
	var want []byte
	plant := func(doc *sav.DocumentData) {
		want = nil
		for i, r := range secondPlayerRecords(doc) {
			mode := byte((i + 1) % 2)
			documentRawBytes(t, r, sav.PlayerPreferenceName)[sav.PlayerTailFormationByte] = mode
			if i == 0 {
				mode = newPlayerFormation
			}
			want = append(want, mode)
		}
	}
	f, app := secondCommandLoad(t, c, plant)
	check := func(name string, f *FrontEnd, raw []byte) {
		t.Helper()
		doc := checkSecondMissionFile(t, raw, 10)
		for i, r := range secondPlayerRecords(&doc) {
			slot := quietValue(t, r, "Slot")
			if got := f.live.world.FormationMode(slot); f.live.world.HoldsFormation(slot) && got != want[i] {
				t.Fatalf("%s: Player %d at slot %d forms at %d, want %d", name, i, slot, got, want[i])
			}
			if got := documentRawBytes(t, r, sav.PlayerPreferenceName)[sav.PlayerTailFormationByte]; got != want[i] {
				t.Fatalf("%s: Player %d writes formation %d, want %d", name, i, got, want[i])
			}
		}
	}
	raw := secondPageSave(t, f, app)
	check("the records' SAVE", f, raw)
	again, againApp := casterLoad(t, c, raw)
	check("the engine document's SAVE", again, secondPageSave(t, again, againApp))
}

func TestSecondPlayersKeepTheirAutoCastMask(t *testing.T) {
	c := secondCommandMission()
	load := func() (*FrontEnd, *ui.App) {
		return secondCommandLoad(t, c, func(doc *sav.DocumentData) {
			for i, r := range secondPlayerRecords(doc) {
				documentRawBytes(t, r, sav.PlayerPreferenceName)[sav.PlayerAutoCastByte] = 0xff &^ (1 << i)
			}
		})
	}
	f, app := load()
	masks := func(doc sav.DocumentData) (out []byte) {
		for _, r := range secondPlayerRecords(&doc) {
			out = append(out, documentRawBytes(t, r, sav.PlayerPreferenceName)[sav.PlayerAutoCastByte])
		}
		return out
	}
	got := masks(checkSecondMissionFile(t, secondPageSave(t, f, app), 10))
	for i, m := range got {
		want := byte(0xff &^ (1 << i))
		if i == 0 {
			// The program's setting replaces the local Player's.
			want = byte(sim.DefaultAutoCast)
		}
		if m != want {
			t.Fatalf("Player %d holds mask %#x, want %#x", i, m, want)
		}
	}
	f, app = load()
	setting := sim.AutoCastMaximum | sim.AutoCastAllies
	if !f.live.world.SetAutoCast(sim.SelfSlot, setting) {
		t.Fatal("the setting is refused")
	}
	if now := masks(checkSecondMissionFile(t, secondPageSave(t, f, app), 10)); now[0] != byte(setting) || !bytes.Equal(now[1:], got[1:]) {
		t.Fatalf("masks % x after the local Player set %#x", now, setting)
	}
}

func secondCasterTails(t *testing.T, doc *sav.DocumentData) (out [][]byte) {
	t.Helper()
	for i := range doc.World.Extra {
		out = append(out, documentRawBytes(t, &doc.Objects[doc.World.Extra[i]-1], "VC40")[4:])
	}
	return out
}

func TestSecondCasterKeepsItsLastTwoBytes(t *testing.T) {
	c := secondCommandMission()
	f, app := secondCommandLoad(t, c, func(doc *sav.DocumentData) {
		if len(doc.World.Extra) != 1 {
			t.Fatalf("the fixture holds %d casters", len(doc.World.Extra))
		}
		copy(documentRawBytes(t, &doc.Objects[doc.World.Extra[0]-1], "VC40")[4:], []byte{0x5a, 0xa5})
	})
	raw := secondPageSave(t, f, app)
	for range 2 {
		doc := checkSecondMissionFile(t, raw, 10)
		if got := secondCasterTails(t, &doc); len(got) != 1 || !bytes.Equal(got[0], []byte{0x5a, 0xa5}) {
			t.Fatalf("the caster's last two bytes are % x", got)
		}
		again, againApp := casterLoad(t, c, raw)
		raw = secondPageSave(t, again, againApp)
	}
}

// Every loaded field at once: the records' LOAD and SAVE write them all, and
// the engine document's LOAD and SAVE hold the same World and the same file.
func TestSecondUnitAndPlayerRecordsOnlyRoundTrip(t *testing.T) {
	c := secondCommandMission()
	le := binary.LittleEndian
	type fields struct {
		Creature, Knight, Hero, Payload []byte
		Post                            [3]uint16
		Players                         []string
		Casters                         [][]byte
	}
	read := func(doc *sav.DocumentData) (out fields) {
		creature, knight, hero := secondCommandBlock(secondCreatureRecord(t, doc)), secondCommandBlock(secondKnightRecord(t, doc, 7)), secondCommandBlock(secondHeroCommandRecord(t, doc))
		out.Creature = slices.Concat(creature[0x14:0x15], creature[0x40:0x48], creature[0x71:0x72], secondCommandPayload(creature))
		out.Knight = slices.Concat(knight[0x14:0x15], knight[0x71:0x72], knight[0x78:0x79])
		out.Hero = slices.Concat(hero[0x14:0x15], hero[0x71:0x72])
		out.Payload = secondCommandPayload(knight)
		out.Post = [3]uint16{le.Uint16(creature), le.Uint16(knight), le.Uint16(hero)}
		for _, r := range secondPlayerRecords(doc) {
			out.Players = append(out.Players, fmt.Sprintf("% x / % x", secondPlayerGrades(t, r, 0, secondGradeServerID, 2559), documentRawBytes(t, r, sav.PlayerPreferenceName)))
		}
		out.Casters = secondCasterTails(t, doc)
		return out
	}
	var want fields
	f, app := secondCommandLoad(t, c, func(doc *sav.DocumentData) {
		creature, knight, hero := secondCommandBlock(secondCreatureRecord(t, doc)), secondCommandBlock(secondKnightRecord(t, doc, 7)), secondCommandBlock(secondHeroCommandRecord(t, doc))
		secondCommandMark(creature, 5)
		secondCommandMark(knight, 9)
		creature[0x14], creature[0x71] = 4, 4
		sav.PutOrderWithdrawalThresholds(creature, 15, 4)
		knight[0x14], knight[0x71], knight[0x78] = 9, 7, 0x81
		hero[0x14], hero[0x71] = 6, 2
		le.PutUint16(knight, 0)
		le.PutUint16(hero, 0x290b)
		for i, r := range secondPlayerRecords(doc) {
			grades, preference := documentRawBytes(t, r, sav.KillGradeBlock), documentRawBytes(t, r, sav.PlayerPreferenceName)
			grades[0], grades[secondGradeServerID], grades[2559] = byte(21+i), byte(11+i), byte(31+i)
			preference[3], preference[0x1f], preference[0x20], preference[35] = byte(41+i), byte(i%2), 0xff&^(1<<i), byte(61+i)
			if i == 0 {
				// A LOAD gives the local Player the program's two.
				preference[0x1f], preference[0x20] = newPlayerFormation, byte(sim.DefaultAutoCast)
			}
		}
		copy(documentRawBytes(t, &doc.Objects[doc.World.Extra[0]-1], "VC40")[4:], []byte{0x5a, 0xa5})
		want = read(doc)
	})
	raw := secondPageSave(t, f, app)
	doc := checkSecondMissionFile(t, raw, 10)
	if got := read(&doc); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("the SAVE holds\n%+v\nwant\n%+v", got, want)
	}
	first, firstApp := casterLoad(t, c, raw)
	again := secondPageSave(t, first, firstApp)
	doc = checkSecondMissionFile(t, again, 10)
	if got := read(&doc); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("the engine document's SAVE holds\n%+v\nwant\n%+v", got, want)
	}
	second, _ := casterLoad(t, c, again)
	if first.live.world.Hash() != second.live.world.Hash() {
		t.Fatal("the engine document's LOADs hold different Worlds")
	}
}

// A slot that names a spell of the actor's own book names that spell's record
// in the next file.
func TestSecondCommandSpellReferenceFollowsTheBook(t *testing.T) {
	const slot = 0x28
	c := secondMageMission()
	spell := func(doc *sav.DocumentData) (block []byte, key uint32) {
		for i := range doc.Objects {
			r := &doc.Objects[i]
			spells, ok := savedObjectRefs(r, "Spells")
			if at := slices.IndexFunc(spells, func(o archiveIndex) bool { return o != 0 }); ok && at >= 0 && secondCommandBlock(r) != nil {
				return secondCommandBlock(r), quietValue(t, &doc.Objects[spells[at]-1], "This")
			}
		}
		t.Fatal("no actor holds a book")
		return nil, 0
	}
	_, _, raw := startSecondMissionFixture(t, c)
	f, app := loadSecondMissionFixture(t, c, editSecondRecordsOnly(t, raw, func(doc *sav.DocumentData) {
		const moved = 0x7a5b0000
		block, key := spell(doc)
		for i := range doc.Objects {
			if r := &doc.Objects[i]; r.Class == "Spell" && quietValue(t, r, "This") == key {
				quietSet(t, r, "This", moved)
			}
		}
		binary.LittleEndian.PutUint32(block[slot:], moved)
	}))
	doc := checkSecondMissionFile(t, secondPageSave(t, f, app), 10)
	if block, key := spell(&doc); key == 0 || binary.LittleEndian.Uint32(block[slot:]) != key {
		t.Fatalf("reference +%#x is %#x, want the spell's %#x", slot, binary.LittleEndian.Uint32(block[slot:]), key)
	}
}

// A killed kind's grade replaces the loaded byte and leaves the others.
func TestSecondKillGradesOverlayACountThatChanged(t *testing.T) {
	f, app := secondCommandLoad(t, secondCommandMission(), func(doc *sav.DocumentData) {
		b := documentRawBytes(t, secondPlayerRecords(doc)[0], sav.KillGradeBlock)
		b[0], b[secondGradeServerID], b[2559] = 21, 11, 31
	})
	diaries := f.live.world.SavedDiaries()
	if len(diaries) == 0 {
		t.Fatal("the LOAD holds no Diary")
	}
	for i := range diaries {
		for j := range diaries[i].Entries {
			diaries[i].Entries[j].Count++
		}
	}
	f.live.world.SetSavedDiaries(diaries)
	doc := checkSecondMissionFile(t, secondPageSave(t, f, app), 10)
	if got, want := secondPlayerGrades(t, secondPlayerRecords(&doc)[0], 0, secondGradeServerID, 2559), []byte{21, 12, 31}; !bytes.Equal(got, want) {
		t.Fatalf("grades %v, want %v", got, want)
	}
}

// A loaded unit played for 100 ticks under one new order is saved with the
// order's range and its loaded payload: the field play changed is written
// from play, every byte it left alone keeps the file's.
func TestSecondCommandSavesTheChangedFieldAndKeepsTheLoadedBytes(t *testing.T) {
	c := secondCommandMission()
	var want []byte
	f, app := secondCommandLoad(t, c, func(doc *sav.DocumentData) {
		b := secondCommandBlock(secondKnightRecord(t, doc, 7))
		secondCommandMark(b, 5)
		b[0x14] = 0xee
		// A trap move that waits runs once the knight rests beside his goal.
		b[0xb0], b[0xb1] = 0, 0
		want = secondCommandPayload(b)
	})
	var knight sim.Entity
	found := false
	for _, e := range f.live.world.Entities() {
		if e.MapUnitID == 7 {
			knight, found = e, true
		}
	}
	if !found || knight.Reach == 0xee {
		t.Fatalf("knight 7 is %+v", knight)
	}
	sim.Step(f.live.world, []sim.Command{sim.MoveTo(knight.ID, sim.CellPoint{X: knight.X + 2, Y: knight.Y})})
	for range 99 {
		sim.Step(f.live.world, nil)
	}
	doc := checkSecondMissionFile(t, secondPageSave(t, f, app), 10)
	b := secondCommandBlock(secondKnightRecord(t, &doc, 7))
	if b[0x14] != knight.Reach {
		t.Fatalf("range %#x, want the ordered knight's reach %#x", b[0x14], knight.Reach)
	}
	if got := secondCommandPayload(b); !bytes.Equal(got, want) {
		t.Fatalf("the payload is % x, want the file's % x", got, want)
	}
}
