package game

import (
	"bytes"
	"encoding/json"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// A doll a trigger gave the hero draws his inventory doll for the rest of
// the mission and leaves his party record alone; a SAV taken then carries
// it in the script program, and its LOAD draws the same doll. A mission
// whose hero keeps his own doll saves no Dolls field.
func TestMissionDollDrawsAndCrossesSAV(t *testing.T) {
	m := readGlobalsMill(t, "maps/mill.almx")
	f := extendedScriptFront(t, m)
	w := openExtendedMission(t, f, 2)
	mw := f.live
	hero := sim.EntityID(mw.invSubject.ID)
	own := mw.invFigureID()
	if !mw.invSubjectSet || own.Dir == data.FigureDirWomanFighter {
		t.Fatalf("the mill's hero has no inventory doll to change (%v, %+v)", mw.invSubjectSet, own)
	}
	value := mod.DollValue("ffighter", 70)
	if err := w.SeatMissionDolls([]sim.MissionDoll{{Unit: hero, Doll: value}}); err != nil {
		t.Fatal(err)
	}
	if fig := mw.invFigureID(); fig.Dir != data.FigureDirWomanFighter || fig.Face != 70 {
		t.Fatalf("the inventory draws %+v, want ffighter 70", fig)
	}
	if dir, face := memberFigure(mw.mission.party[0]); dir != own.Dir || face != own.Face {
		t.Fatalf("the party record became %s %d", dir, face)
	}
	save := func() []byte {
		snapshot, label, err := f.Snapshot(true)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := f.ExportCurrentSave(snapshot, label)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	raw := save()
	cold := extendedScriptFront(t, m)
	open, town, err := cold.RestoreOriginal(raw)
	if err == nil && !town {
		err = cold.App("doll reload").OpenMission(open)
	}
	if err != nil || town {
		t.Fatal("LOAD", town, err)
	}
	if fig := cold.live.invFigureID(); fig.Dir != data.FigureDirWomanFighter || fig.Face != 70 || cold.live.world.Hash() != w.Hash() {
		t.Fatalf("after LOAD the inventory draws %+v, dolls %v", fig, cold.live.world.MissionDolls())
	}
	if err := w.SeatMissionDolls(nil); err != nil {
		t.Fatal(err)
	}
	doc, err := sav.DecodeDocumentData(save())
	if err != nil {
		t.Fatal(err)
	}
	actions, err := readCurrentActions(&doc)
	if err != nil || actions.Program == nil {
		t.Fatal("the supplement lacks the program", err)
	}
	if b, _ := json.Marshal(actions.Program); bytes.Contains(b, []byte(`"Dolls"`)) || mw.invFigureID() != own {
		t.Fatalf("a mission without dolls saved %s", b)
	}
}
