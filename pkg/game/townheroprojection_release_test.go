package game

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func currentHeroTownFixture(t *testing.T) (*FrontEnd, *ui.App, SaveStore, int) {
	t.Helper()
	f := releaseFront(t)
	entryApp := f.App("current hero mission return")
	if err := entryApp.OpenMission(f.MissionOpenerWith(90, skillCaseParty(f, skillCases()[0]))); err != nil {
		t.Fatal(err)
	}
	open, town, err := f.RestoreOriginal(skillExport(t, f, true, "current hero entry"))
	if err != nil || town {
		t.Fatal("actual current mission cold LOAD", town, err)
	}
	if err := entryApp.OpenMission(open); err != nil {
		t.Fatal(err)
	}
	ms := f.live.mission
	if refusal := f.CampaignSession.carryMissionHome(f.townInstall(), 90, ms.party, f.live.world, ms.ids, nil); refusal != "" {
		t.Fatal(refusal)
	}
	store := SaveStore{Dir: t.TempDir()}
	seed, _, _ := f.SaveSeams(store, OriginalStore{}, nil)
	if _, err := seed(false); err != nil {
		t.Fatal(err)
	}
	app := f.App("current town hero")
	app.Layout(1024, 768)
	f.ConfigureSaveSeams(app, store, OriginalStore{}, nil)
	if err := headlessOpenLoad(app); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessActivate("@first"); err != nil {
		t.Fatal("actual town LOAD", err)
	}
	member := -1
	for i := range f.Carried {
		if f.Carried[i].StartingHero {
			member = i
		}
	}
	if member < 0 {
		t.Fatal("actual town lacks starting hero")
	}
	p := &f.Carried[member]
	if p.Carry == nil || p.Carry.NativeHistory == nil || p.Carry.LiveLoad != nil && p.Carry.LiveLoad.Inventory.Source.Class != 0 {
		t.Fatalf("actual returned hero lacks native current history: Carry=%+v", p.Carry)
	}
	return f, app, store, member
}

func TestReleaseTownCurrentHeroFieldsThroughF2(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f, app, store, member := currentHeroTownFixture(t)
	p := &f.Carried[member]
	before := mapload.CloneParty([]mapload.PartyMember{*p})[0]
	p.Hero.Body += 3
	p.Hero.Reaction += 4
	p.Hero.Mind += 5
	p.Hero.Spirit += 6
	p.Hero.Skill = [6]int32{27, 130, 29, 31, 33, 35}
	if err := mapload.UpdatePartyLoad(before, p, f.Table, true, true); err != nil {
		t.Fatal("accepted current Hero mutation", err)
	}
	p.Saved = &mapload.Saved{HP: 17, MaxHP: 257, Mana: 19, MaxMana: 113, HealthRegenPeriod: 73, ManaRegenPeriod: 79}
	if p.Carry.LiveLoad == nil {
		p.Carry.LiveLoad = &sim.ActorLoadSnapshot{Inventory: sim.ActorLoad{Present: true}}
	}
	load := p.Carry.LiveLoad
	load.Inventory.OwnWeight, load.Load, load.Capacity, load.Speed = 23, 47, 211, 69
	load.Movement = sim.HumanMovement{Present: true, RawSpeed: 67, NativeSpeed: 69, Load: 47, Capacity: 211}
	if err := load.Validate(); err != nil {
		t.Fatal("explicit current load", err)
	}
	d, _, _ := mapload.PartyDisplayWithTable(*p, f.Table)
	wantStats := [14]uint16{uint16(d.Body), uint16(d.Reaction), uint16(d.Mind), uint16(d.Spirit), 67, 23, 47, 211, 17, 257, 73, 19, 113, 79}
	wantHero := p.Hero
	id := p.ID
	store = SaveStore{Dir: t.TempDir()}
	if output := os.Getenv("AGAINROM_CURRENT_ROUTES_OUT"); output != "" {
		store.Dir = filepath.Join(output, filepath.Base(f.Archives.Root), "town-hero-fields")
		if err := os.MkdirAll(store.Dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	f.ConfigureSaveSeams(app, store, OriginalStore{}, nil, func(route string, s Snapshot) {
		writeWriterSourceCapture(t, store.Dir, "source-"+route+".json", observeWriterSources(f, s, route))
	})
	raw := cityRosterF2Save(t, app, store, "current-hero")
	assert := func(phase string, front *FrontEnd, raw []byte) {
		t.Helper()
		h := routeBoundHero(t, front, raw)
		names := []string{"Body", "Reaction", "Mind", "Spirit", "Speed", "OwnWeight", "Load", "Capacity", "HP", "MaxHP", "HealthPeriod", "Mana", "MaxMana", "ManaPeriod"}
		for i, want := range wantStats {
			if h.Stats[i] != want {
				t.Errorf("%s %s got %d want current %d", phase, names[i], h.Stats[i], want)
			}
		}
		for slot := range d.Skill {
			if h.SkillLevels[slot] != uint16(d.Skill[slot]) {
				t.Errorf("%s skill%d got %d want current %d", phase, slot, h.SkillLevels[slot], d.Skill[slot])
			}
			if slot > 0 && binary.LittleEndian.Uint16(h.Basis.Human.Fields.Base[2+2*slot:]) != uint16(wantHero.Skill[slot]) {
				t.Errorf("%s trained skill%d lost current %d", phase, slot, wantHero.Skill[slot])
			}
		}
		for _, field := range []struct {
			name string
			at   int
			want int32
		}{{"HealthRegeneration", 10, d.HealthRegeneration}, {"ManaRegeneration", 14, d.ManaRegeneration}} {
			if got := binary.LittleEndian.Uint16(h.Basis.Human.Fields.Modifier[field.at:]); got != uint16(field.want) {
				t.Errorf("%s %s got %d want current %d", phase, field.name, got, field.want)
			}
		}
	}
	assert("town F2", f, raw)
	cold := currentTownReload(t, raw)
	for _, p := range cold.Carried {
		if p.ID == id && !reflect.DeepEqual(p.Hero, wantHero) {
			t.Errorf("cold Hero got %+v want %+v", p.Hero, wantHero)
		}
	}
	assert("cold next SAVE", cold, currentTownSave(t, cold))
	if err := cold.App("current town hero next mission").OpenMission(cold.MissionOpener(90)); err != nil {
		t.Fatal(err)
	}
	current, found := cold.live.world.Entity(cold.live.mission.ids[member])
	if !found {
		t.Fatal("next entry lost exact hero")
	}
	wantStats[4] = uint16(current.Speed)
	// Entry derives the maxima from the current statistics and ends the held
	// ones (UNIT-1005); the pools below them stay.
	entry := mapload.CloneParty([]mapload.PartyMember{*p})[0]
	entry.Saved = nil
	derived, _, _ := mapload.PartySpawnWithTable(entry, f.Table)
	wantStats[9], wantStats[12] = uint16(derived.HealthMax), uint16(derived.ManaMax)
	assert("next mission SAVE", cold, skillExport(t, cold, true, "current town hero next mission"))
	cold.LiveAdvance(3)
	e, ok := cold.live.world.Entity(cold.live.mission.ids[member])
	if !ok || e.NativeBasis.Body != int32(wantStats[0]) || e.NativeBasis.BodyKnown == false || e.MaxHP != derived.HealthMax || e.MaxMana != derived.ManaMax || e.Mana != 19 || e.HP != 17 {
		t.Errorf("next three ticks lost current Body/pools: %+v", e)
	}
}
