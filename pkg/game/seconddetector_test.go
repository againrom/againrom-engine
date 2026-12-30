package game

import (
	"slices"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// secondHiddenEnemyID is the first placement number of the hidden enemies,
// secondInvisibilitySpell the second game's Invisibility and
// secondCatapultClass the actor class of its Catapult.
const (
	secondHiddenEnemyID     = 20
	secondInvisibilitySpell = 12
	secondCatapultClass     = 70
)

func detectorDistance(a, b sim.Entity) int32 {
	d := func(p, q int32) int32 { return max(p-q, q-p) }
	return max(d(a.X, b.X), d(a.Y, b.Y))
}

// secondDetectorFront is mission 10 of c entered by the hero and a hired
// catapult, whose Units row 2 states no See invisible.
func secondDetectorFront(t *testing.T, c secondMissionContent) (*FrontEnd, []byte) {
	t.Helper()
	f, app, screen, _ := secondBagFrontOf(t, secondBagSample(), c)
	screen.leaveTown()
	bank := &f.Town.second.bank
	bank[secondHireSelection+3], bank[secondHireAvailability+3] = 1, 1
	f.Carried = append(f.Carried[:1], mapload.PartyMember{ID: "hire:4", Name: "Catapult", Temporary: true,
		CampaignHire: 4, CampaignUnit: true, DefinitionRow: 2, Class: secondCatapultClass})
	if err := app.OpenMission(f.MissionOpener(10)); err != nil || f.live == nil {
		t.Fatalf("mission 10: %v %s", err, app.HeadlessMessage())
	}
	return f, secondPageSave(t, f, app)
}

// A hero and a hired catapult see an invisible enemy on the next cell and not
// one two cells away: the constructor's detector 1 (R2-ENGINE-777,
// R2-ENGINE-1795), in a fresh mission and in its records' LOAD. Their bodies
// detect nothing.
func TestSecondHeroAndCatapultSeeAnInvisibleEnemyBesideThem(t *testing.T) {
	c := secondCommandMission()
	if c.creatures[2].params[36] != -1 {
		t.Fatal("the fixture's creature row states a See invisible radius")
	}
	party := func(f *FrontEnd) (out [2]sim.Entity) {
		held := 0
		for _, e := range f.live.world.Entities() {
			if e.Owner != sim.SelfSlot {
				continue
			}
			i := 0
			if e.Class == secondCatapultClass {
				i = 1
			}
			held, out[i] = held+1, e
			if e.SeeInvisible != 1 {
				t.Fatalf("the member of class %d detects at %d, want 1", e.Class, e.SeeInvisible)
			}
		}
		if held != 2 || out[1].Class != secondCatapultClass {
			t.Fatalf("the mission holds %d members, want the hero and the catapult", held)
		}
		return out
	}
	f, _ := secondDetectorFront(t, c)
	members := party(f)
	// One enemy beside each member alone, one two cells from the nearer.
	taken := map[[2]int32]bool{}
	for k, want := range [][2]int32{{1, 2}, {2, 1}, {2, 2}} {
		found := false
		for y := members[0].Y - 6; y <= members[0].Y+6 && !found; y++ {
			for x := members[0].X - 6; x <= members[0].X+6 && !found; x++ {
				at := sim.Entity{X: x, Y: y}
				near := [2]int32{detectorDistance(at, members[0]), detectorDistance(at, members[1])}
				if near[0] < want[0] || near[1] < want[1] || min(near[0], near[1]) != min(want[0], want[1]) || taken[[2]int32{x, y}] {
					continue
				}
				found, taken[[2]int32{x, y}] = true, true
				c.units = append(c.units, alm.Unit{X: uint32(x)<<8 | 0x80, Y: uint32(y)<<8 | 0x80, ClassID: 9, ClassSubID: 1,
					ServerID: secondSpellServerID, Owner: 2, UnitID: uint16(secondHiddenEnemyID + k), GroupID: 7})
			}
		}
		if !found {
			t.Fatalf("no cell %v from the members at %d/%d and %d/%d", want, members[0].X, members[0].Y, members[1].X, members[1].Y)
		}
	}
	_, raw := secondDetectorFront(t, c)
	loaded, _ := casterLoad(t, c, withoutEngineDocument(t, raw))
	members = party(loaded)
	w := loaded.live.world
	var hidden []sim.ActiveEffect
	enemies := map[int]sim.Entity{}
	for _, e := range w.Entities() {
		if k := int(e.MapUnitID) - secondHiddenEnemyID; k >= 0 && k < 3 {
			enemies[k] = e
			hidden = append(hidden, sim.ActiveEffect{Target: e.ID, Spell: secondInvisibilitySpell, Kind: sim.EffectInvisible,
				Mode: sim.EffectDuration, Remaining: 500})
		}
	}
	if err := w.ImportOriginalAttachedEffects(hidden); err != nil || len(enemies) != 3 {
		t.Fatalf("%d hidden enemies: %v", len(enemies), err)
	}
	for k, seen := range []bool{true, true, false} {
		e := enemies[k]
		near := min(detectorDistance(e, members[0]), detectorDistance(e, members[1]))
		if (near == 1) != seen || w.InvisibleTo(e.ID, sim.SelfSlot) == seen {
			t.Errorf("enemy %d, %d cells away, is seen %v, want %v", k, near, !w.InvisibleTo(e.ID, sim.SelfSlot), seen)
		}
	}
	// The bodies lie on the same cells and detect nothing.
	w.CheatKillPlayer(sim.SelfSlot)
	for k, was := range members {
		body, held := w.Entity(was.ID)
		if !held || body.Alive() || detectorDistance(body, enemies[k]) != 1 || !w.InvisibleTo(enemies[k].ID, sim.SelfSlot) {
			t.Errorf("the body of member %d (held %v, alive %v) shows the enemy beside it", k, held, body.Alive())
		}
	}
	// The first game's constructor stores the same 1 (AI-449).
	first := missionFrontEnd(t)
	first.Table = readUnder(base.GameROM1, &mapload.Table{})
	if err := first.App("first detector").OpenMission(first.MissionOpener(10)); err != nil || first.live == nil {
		t.Fatalf("the first game's mission 10: %v", err)
	}
	for _, e := range first.live.world.Entities() {
		if e.SeeInvisible != 1 {
			t.Errorf("the first game's actor %d detects at %d, want 1", e.ID, e.SeeInvisible)
		}
	}
}

// The detector byte and the hand-over mark cross SAVE and LOAD, from the
// records alone and from our own file; an older SAVE of ours, whose current
// values hold detector 0, loads the constructor's 1.
func TestSecondDetectorAndHandOverMarkCrossSaveAndLoad(t *testing.T) {
	c := secondCommandMission()
	type bytesOf struct {
		detector byte
		packed   uint32
	}
	read := func(raw []byte) (out [3]bytesOf) {
		doc := checkSecondMissionFile(t, raw, 10)
		for i, r := range []*sav.DocumentRecordData{secondCreatureRecord(t, &doc), secondKnightRecord(t, &doc, 7), secondHeroCommandRecord(t, &doc)} {
			packed, err := savedStructureValue(r, "U148")
			if err != nil {
				t.Fatal(err)
			}
			out[i] = bytesOf{secondCommandBlock(r)[0x71], packed & 0xffff0000}
		}
		return out
	}
	fresh := secondCommandFresh(t, c)
	if got, want := read(fresh), ([3]bytesOf{{1, 0}, {1, 0}, {1, 0}}); got != want {
		t.Fatalf("a fresh SAVE holds %v, want %v", got, want)
	}
	raw := editSecondRecordsOnly(t, fresh, func(doc *sav.DocumentData) {
		creature, knight := secondCreatureRecord(t, doc), secondKnightRecord(t, doc, 7)
		secondCommandBlock(creature)[0x71], secondCommandBlock(knight)[0x71] = 3, 7
		packed, _ := savedStructureValue(knight, "U148")
		mustSetValue(knight, "U148", packed|1<<16)
	})
	want := [3]bytesOf{{3, 0}, {7, 1 << 16}, {1, 0}}
	for pass := range 3 {
		f, app := casterLoad(t, c, raw)
		for _, e := range f.live.world.Entities() {
			if marked := e.MapUnitID == 7; e.HandedOver != marked || marked && e.SeeInvisible != 7 {
				t.Fatalf("LOAD %d: placement %d holds mark %v and detector %d", pass, e.MapUnitID, e.HandedOver, e.SeeInvisible)
			}
		}
		raw = secondPageSave(t, f, app)
		if got := read(raw); got != want {
			t.Fatalf("SAVE %d holds %v, want %v", pass, got, want)
		}
	}
	old := withSecondActions(t, fresh, func(m map[string]any) {
		delete(m, "DetectorsWritten")
		for _, v := range m["Values"].(map[string]any) {
			v.(map[string]any)["SeeInvisible"] = 0
		}
	})
	f, _ := casterLoad(t, c, old)
	if i := slices.IndexFunc(f.live.world.Entities(), func(e sim.Entity) bool { return e.SeeInvisible != 1 }); i >= 0 {
		t.Fatalf("entity %d of an older SAVE detects at %d, want 1", i, f.live.world.Entities()[i].SeeInvisible)
	}
}

// withSecondActions edits the current values of the engine document a
// second-game file holds, which LOAD then reads.
func withSecondActions(t *testing.T, raw []byte, edit func(map[string]any)) []byte {
	t.Helper()
	inner, err := sav.EngineDocument(raw)
	if err != nil {
		t.Fatal(err)
	}
	inner = withNativeActions(t, inner, edit)
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	if doc, err = sav.StoreEngineDocument(doc, inner); err != nil {
		t.Fatal(err)
	}
	out, err := sav.EncodeDocumentData(asOlderBuild(doc))
	if err != nil {
		t.Fatal(err)
	}
	return out
}
