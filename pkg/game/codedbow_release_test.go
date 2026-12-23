package game

import (
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/ui"
)

// Mission 77's A_Skeleton.5 save as SAV with bytes 148, 20 and load the same.
func TestReleaseSecondGameCreatureWeaponEntersItsCodedPair(t *testing.T) {
	open := func() (*FrontEnd, *ui.App) {
		f := secondGameFront(t)
		app := f.App("coded bow")
		app.Layout(1024, 768)
		return f, app
	}
	f, app := open()
	enterSecondCampaignMission(t, app)
	f.Town.second.current = partyPlace{}
	f.Town.second.available = append(f.Town.second.available, partyPlace{kind: placeMission, id: 77})
	if err := app.OpenMission(f.MissionOpenerWith(77, f.NextParty())); err != nil {
		t.Fatal(err)
	}
	for ticks := 0; ticks < 20; ticks++ {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	dismissSecondMissionDialogue(t, app, f.live)
	check := func(f *FrontEnd, cut string) {
		for _, id := range []uint16{180, 181} {
			e := poolEntity(t, f.live.world, id)
			if e.DamageBase != 300 || e.DamageSpread != 300 {
				t.Fatalf("%s: unit %d plays %d and %d, want 300 and 300", cut, id, e.DamageBase, e.DamageSpread)
			}
			if base, spread := f.live.cardDamage(&e); e.Owner == f.live.localSlot || base != 195 || spread != 195 {
				t.Fatalf("%s: unit %d of owner %d cards %d and %d, want the row's 195 and 195", cut, id, e.Owner, base, spread)
			}
		}
	}
	check(f, "start")
	snapshot, _, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(snapshot, "Coded bow")
	if err != nil {
		t.Fatal(err)
	}
	if ext := saveExtOf(raw); ext != ".sav" {
		t.Fatalf("the save is %s, want .sav", ext)
	}
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	coded := 0
	for i := range doc.Objects {
		if block, err := savedActorRaw(&doc.Objects[i], "UA6", 24); err == nil && doc.Objects[i].Class == "Unit" && block[14] == 148 && block[15] == 20 {
			coded++
		}
	}
	if coded < 2 {
		t.Fatalf("%d records hold 148 and 20, want the two skeletons", coded)
	}
	cold, coldApp := open()
	mission, town, err := cold.RestoreOriginal(raw)
	if err != nil || town {
		t.Fatal("LOAD", town, err)
	}
	if err := coldApp.OpenMission(mission); err != nil {
		t.Fatal(err)
	}
	check(cold, "loaded")
}
