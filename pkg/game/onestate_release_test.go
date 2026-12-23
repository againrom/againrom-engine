package game

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// TestReleaseStartedMissionAndItsSaveAreOneState starts a mission, writes it
// and loads the file: the session head, the Diaries and the baseline row of
// every cell entry stand from the start, the file marks none of them absent,
// and both Worlds are equal then and while they play on. A hired Human has no
// Diary, also after the LOAD of an older engine's file that holds a marked one.
func TestReleaseStartedMissionAndItsSaveAreOneState(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	assets := os.Getenv("AGAINROM_ASSETS")
	if assets == "" {
		t.Skip("no AGAINROM_ASSETS: the missions need a lawful install")
	}
	for _, c := range []savGateCase{
		{name: "mission 10 at its start", mission: 10},
		{name: "mission 10 after 300 ticks", mission: 10, ticks: 300, noDrop: true},
		{name: "mission 20 at its start", mission: 20},
		{name: "the chapter mission with a hired squad", ticks: 60, noDrop: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var f *FrontEnd
			hires := c.mission == 0
			if hires {
				f, _ = hireForOrderTest(t, "One state")
				f.SetDeterministicFrames(true)
				hireInTown(t, f, 14)
				if err := f.App("one state").OpenMission(f.MissionOpener(f.Town.Chapter())); err != nil {
					t.Fatal(err)
				}
			} else {
				var refusal string
				if f, _, refusal, _ = savGateOpen(t, assets, "one state", c, nil); refusal != "" {
					t.Fatal(refusal)
				}
			}
			savGatePlay(t, f, c)
			w := f.live.world
			if w.RawSessionHead() != constructedCurrentSessionHead1115() {
				t.Fatalf("a started World holds the session head %x", w.RawSessionHead())
			}
			want := []sim.SavedDiary{{Owner: sim.SavedDiaryOwner{Player: true}, Length: w.DiaryRows()}}
			var hired []sim.EntityID
			for i, p := range f.live.mission.party {
				if e, _ := f.live.entity(f.live.mission.ids[i]); !p.Hired() {
					want = append(want, sim.SavedDiary{Owner: sim.SavedDiaryOwner{Actor: e.ID}, Length: w.DiaryRows()})
				} else if e.Humanoid {
					hired = append(hired, e.ID)
				}
			}
			if !reflect.DeepEqual(w.SavedDiaries(), want) || hires != (len(hired) != 0) {
				t.Fatalf("a started World holds the Diaries %+v, want %+v; hired %v", w.SavedDiaries(), want, hired)
			}
			_, rows, _ := w.SavedStructures()
			if _, entries, _, _ := w.SavedActorMotions(); len(rows) != len(entries) {
				t.Fatalf("%d cell entries have %d baseline rows", len(entries), len(rows))
			}
			g, _, raw, refusal := savGateSaveLoad(t, assets, c, f)
			if refusal != "" {
				t.Fatal(refusal)
			}
			doc, err := sav.DecodeDocumentData(raw)
			if err != nil {
				t.Fatal(err)
			}
			a, err := readCurrentActions(&doc)
			if err != nil || a.WriterCarriers != currentWriterCarriers {
				t.Fatalf("the file records other carriers: %+v, %v", a, err)
			}
			if len(a.AbsentSessionHead)+len(a.AbsentDiaries)+len(a.AbsentStructureCells) != 0 {
				t.Fatal("the file marks a held carrier absent")
			}
			worlds := []*sim.World{g.live.world}
			if hires {
				old, _, refusal, _ := savGateOpen(t, assets, "older save", c, olderDiarySave(t, f, hired))
				if refusal != "" {
					t.Fatal(refusal)
				}
				worlds = append(worlds, old.live.world)
			}
			for step := 0; step <= 300; step += 60 {
				for i, loaded := range worlds {
					if w.Hash() != loaded.Hash() {
						t.Fatalf("%d ticks on, loaded World %d differs: %v", step, i,
							savGateDiff("World", reflect.ValueOf(w), reflect.ValueOf(loaded)))
					}
				}
				f.LiveAdvance(60)
				g.LiveAdvance(60)
				worlds = worlds[:1]
			}
			// The loaded mission is written again and is still the same state.
			again, _, _, refusal := savGateSaveLoad(t, assets, c, g)
			if refusal != "" {
				t.Fatal(refusal)
			}
			if again.live.world.Hash() != w.Hash() {
				t.Fatalf("a second SAVE and LOAD differ: %v",
					savGateDiff("World", reflect.ValueOf(w), reflect.ValueOf(again.live.world)))
			}
		})
	}
}

// olderDiarySave is the file an older engine wrote for f: every hired Human
// has a constructed Diary record its World did not hold, and the actions leaf
// marks it.
func olderDiarySave(t *testing.T, f *FrontEnd, hired []sim.EntityID) []byte {
	t.Helper()
	w := f.live.world
	held := w.SavedDiaries()
	rows := w.SavedDiaries()
	for _, id := range hired {
		rows = append(rows, sim.SavedDiary{Owner: sim.SavedDiaryOwner{Actor: id}, Length: w.DiaryRows()})
	}
	w.SetSavedDiaries(rows)
	raw, refusal := savGateSave(t, f, true)
	w.SetSavedDiaries(held)
	if refusal != "" {
		t.Fatal(refusal)
	}
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	a, err := readCurrentActions(&doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range a.Bindings {
		if b.Structure || !slices.Contains(hired, b.ID) {
			continue
		}
		if refs, ok := savedObjectRefs(&doc.Objects[b.Object-1], "Diary"); ok && len(refs) == 1 && refs[0] != 0 {
			a.AbsentDiaries = append(a.AbsentDiaries, currentAbsentDiary{Owner: sim.SavedDiaryOwner{Actor: b.ID}, Object: refs[0], Anchor: [32]byte{1}})
		}
	}
	if len(a.AbsentDiaries) != len(hired) {
		t.Fatalf("%d marks for %d hired Humans", len(a.AbsentDiaries), len(hired))
	}
	leaf, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := sav.SetNativeActions(&doc.State, leaf); err != nil {
		t.Fatal(err)
	}
	if raw, err = sav.EncodeDocumentData(doc); err != nil {
		t.Fatal(err)
	}
	return raw
}
