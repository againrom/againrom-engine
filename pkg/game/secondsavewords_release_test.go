package game

import (
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// DIV-5386: in saves the original second game wrote, each creature on patrol
// goes on toward the point it walked to, and a SAVE of ours made after that
// LOADs from the original's records alone.
func TestReleaseSecondOriginalPatrolsGoOn(t *testing.T) {
	if m, err := base.Detect(os.Getenv("AGAINROM_ASSETS"), nil); err == nil && m.Profile.HasFirstData() {
		t.Skip("the saves are second-game saves; the root is a first-game install")
	}
	for _, file := range []struct {
		name, hash string
		patrols    int
	}{
		{"2026-10-30/rom2-gog-original-2/game0012.sav", "3ad340d07a3bf55989d7f6b040def4346687447601c23fe4e666588b2e3a4d6a", 4},
		{"2026-10-30/rom2-gog-original-2/game0010.sav", "3666d78aa5d3af3521b864f4e7953e7f9f4433090965506ff67b4d258ce9cebd", 1},
		{"2026-11-09/rom2-urded-original/game0054.sav", "0236105ae0785e963ea582e8b8a0393eb095f4af826272ceda4c369c520c2f84", 0},
	} {
		t.Run(filepath.Base(file.name), func(t *testing.T) {
			_, raw := groundCorpusFile(t, file.name, file.hash)
			f := secondOriginalLoad(t, raw)
			w := f.live.world
			far := func(e sim.Entity, x, y int32) int32 { return max(e.X-x, x-e.X, e.Y-y, y-e.Y) }
			start := map[sim.EntityID]sim.Entity{}
			_, orders, _ := w.SavedGroups()
			for _, o := range orders {
				if e, ok := w.Entity(o.Entity); ok && o.State == 0xa && !o.Authored && e.HasTarget && far(e, e.TargetX, e.TargetY) > 3 {
					start[e.ID] = e
				}
			}
			for range 66 {
				f.live.tick()
			}
			for id, was := range start {
				e, _ := w.Entity(id)
				t.Logf("patrol %d (%d,%d) to (%d,%d): (%d,%d) goal (%d,%d) %t", id, was.X, was.Y, was.TargetX, was.TargetY, e.X, e.Y, e.TargetX, e.TargetY, e.HasTarget)
				if far(e, was.TargetX, was.TargetY) >= far(was, was.TargetX, was.TargetY) {
					t.Errorf("patrol %d came no nearer to its point in 66 ticks", id)
				}
			}
			if len(start) < file.patrols {
				t.Errorf("%d patrols on their way, want %d", len(start), file.patrols)
			}
			s, label, err := f.Snapshot(true)
			if err != nil {
				t.Fatal(err)
			}
			ours, err := f.ExportCurrentSave(s, label)
			if err != nil {
				t.Fatal(err)
			}
			secondOriginalLoad(t, withoutEngineDocument(t, ours))
		})
	}
}

// secondOriginalLoad opens the mission raw holds.
func secondOriginalLoad(t *testing.T, raw []byte) *FrontEnd {
	t.Helper()
	f := secondGameFront(t)
	f.Options = OptionsStore{}
	open, town, err := f.RestoreOriginal(raw)
	if err != nil || town {
		t.Fatalf("LOAD town=%t: %v", town, err)
	}
	app := f.App("second-mission")
	app.Layout(1024, 768)
	if err := app.OpenMission(open); err != nil {
		t.Fatal(err)
	}
	helpCloseNotices(t, f, app)
	f.live.stopped = false
	return f
}

// DIV-4355, DIV-5386: the first SAVE of the installed mission 10 holds the
// words the original's own files of that mission hold from the map record and
// the template, and the records alone LOAD with the hero still on his walk.
func TestReleaseSecondMissionSaveHoldsMapWordsAndTheWalk(t *testing.T) {
	f, app := secondMissionSettledAt(t, 10)
	out := secondMissionSaveDirectory(t)
	w := f.live.world
	var hero sim.Entity
	for _, e := range w.EntityView() {
		if e.Owner == sim.SelfSlot && sim.InPersistBand(e.TypeID) {
			hero = e
			break
		}
	}
	walks := func() bool {
		e, _ := w.Entity(hero.ID)
		return e.HasTarget && e.Transit > 1 && len(w.Route(hero.ID)) > 1
	}
	for _, d := range [][2]int32{{0, 8}, {8, 0}, {0, -8}, {-8, 0}} {
		f.live.enqueue(uint32(hero.ID), int(hero.X+d[0]), int(hero.Y+d[1]))
		if tickUntil(f.live, 60, walks); walks() {
			break
		}
	}
	e, _ := w.Entity(hero.ID)
	if !walks() {
		t.Fatalf("set-up: the hero does not walk: %+v", e)
	}
	raw := secondMissionNamedSave(t, f, app, out, "Walk")
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	value := func(r *sav.DocumentRecordData, name string) uint32 {
		v, err := savedStructureValue(r, name)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	// Three creatures of the map by their map id, and the eight Players, as
	// the original's files of this mission hold them.
	wolves, players := 0, 0
	for i := range doc.Objects {
		r := &doc.Objects[i]
		switch {
		case r.Class == "Unit" && value(r, "T08") >= 0x14 && value(r, "T08") <= 0x16:
			wolves++
			if row, kind, xp := value(r, "T0C"), value(r, "T0E"), value(r, "T1C"); row != 0x72 || kind != 0x4b || xp != 24 {
				t.Errorf("map unit %#x: template row %#x kind %#x experience %d, want 0x72, 0x4b, 24", value(r, "T08"), row, kind, xp)
			}
		case r.Class == "Player":
			players++
			if slot := value(r, "Slot"); value(r, "SlotAgain") != slot || value(r, "F44") != slot+1 {
				t.Errorf("Player %d: map word %d, colour %d", slot, value(r, "SlotAgain"), value(r, "F44"))
			}
		}
	}
	if wolves != 3 || players != 8 {
		t.Errorf("%d of the three creatures and %d Players", wolves, players)
	}
	r := secondActorRecordAt(t, &doc, "Human", e.X, e.Y)
	if len(r.local) != 1 || len(r.static) == 0 || r.mover[0x6c] != 1 || r.static[len(r.static)-1] != moverWord(r.mover, 0x76) {
		t.Fatalf("walk record: static %x local %x +6c %d +76 %#x", r.static, r.local, r.mover[0x6c], moverWord(r.mover, 0x76))
	}
	at := t.TempDir()
	writeSecondBareSave(t, at, raw)
	cold, _ := secondMissionColdAt(t, at, "game0001.sav", 10)
	if got, _ := cold.live.world.Entity(hero.ID); !got.HasTarget || got.TargetX != e.TargetX || got.TargetY != e.TargetY || got.Stride != e.Stride || got.Transit != e.Transit {
		t.Fatalf("LOAD of the records alone: %+v, want the walk of %+v", got, e)
	}
}
