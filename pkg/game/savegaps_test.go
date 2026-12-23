package game

import (
	"os"
	"slices"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The player's mission save of a World whose Group names an archive member no
// document binds, beside a retained dead actor the loaded document never
// held, writes SAV. Every actor and the dead actor load back, and so does the
// Group with the member that lives (DIV-6676, DIV-6681).
func TestSaveWritesPastProjectionGaps(t *testing.T) {
	f, s, w := partialCurrentGraphAs(t, false, false, func(g *sim.SavedGroup) { g.Members[0].Archive = 0x55 })
	dead := sim.OriginalDeadActor{ID: 60000, Source: sim.OriginalDeadSource{Identity: 0x7f5a5a5a, Class: 1, ArchiveIndex: 9,
		State: sim.DeadActorState{Cell: 0x0f0f, FineX: 128, FineY: 128, Stage: 5, HP: -10001}}}
	if err := w.ImportOriginalDeadActors([]sim.OriginalDeadActor{dead}); err != nil {
		t.Fatal(err)
	}
	var err error
	if s.World, err = w.MarshalBinary(); err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(s, "projection gaps")
	if err != nil {
		t.Fatal("a projection gap refused the save:", err)
	}
	cold := cellStateFront(t)
	cold.Campaign, cold.Table = f.Campaign, f.Table
	open, town, err := cold.RestoreOriginal(raw)
	if err != nil || town {
		t.Fatal("the written SAV does not load", err, town)
	}
	if err := cold.App("projection gaps").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	if got := cold.live.world.OriginalDeadActors(); len(got) != 1 || got[0].Current.Stage != 5 || got[0].Current.HP != -10001 {
		t.Fatalf("the retained dead actor loads as %+v", got)
	}
	groups, _, _ := cold.live.world.SavedGroups()
	if at := slices.IndexFunc(groups, func(g sim.SavedGroup) bool { return g.Selector == 7 }); at < 0 ||
		len(groups[at].Members) != 1 || groups[at].Members[0].Entity != 41 || !slices.Equal(groups[at].Words, []uint16{11, 19}) {
		t.Fatalf("the Group of a member without a record loads as %+v", groups)
	}
	saved, loaded := w.Entities(), cold.live.world.Entities()
	if len(loaded) != len(saved) {
		t.Fatalf("loaded %d actors, saved %d", len(loaded), len(saved))
	}
	for i := range saved {
		if a, b := saved[i], loaded[i]; a.ID != b.ID || a.X != b.X || a.Y != b.Y || a.HP != b.HP {
			t.Fatalf("actor %d loads as %+v", a.ID, b)
		}
	}
}

// A town save of a party whose hero carries a timed potion, a worn item with
// a runtime identity and an ordered pack without a load snapshot, beside a
// hired companion, writes SAV in both games and reads back with the same
// roster and pack (DIV-6679, DIV-6680).
func TestTownSaveWritesRetainedMemberState(t *testing.T) {
	f := releaseFront(t)
	party := f.ChargenParty(ui.ChargenResult{Name: "Retained witness", Choices: []int{1, 0, 3}, Stats: []int{31, 27, 24, 29}})
	if len(party) == 0 {
		t.Fatal("generator built no party")
	}
	hero := &party[0]
	hero.PotionEffect = &sim.ActiveEffect{}
	for i := range hero.WornItems {
		if hero.WornItems[i].Code != 0 {
			hero.WornItems[i].ObjectID = 77
		}
	}
	pack := sim.FoldItems(append(mapload.MemberCarriedItems(*hero, f.Table), sim.PlainItem(0x0e01), sim.PlainItem(0x0e01)))
	if hero.Carry == nil {
		hero.Carry = &mapload.Carry{}
	}
	hero.Carry.OrderedStacks, hero.Carry.LiveLoad = pack, nil
	names := []string{hero.Name}
	var hired []mapload.PartyMember
	if m, err := base.Detect(os.Getenv("AGAINROM_ASSETS"), nil); err == nil && m.Profile.HasFirstData() {
		companion, ok := mapload.CampaignNPCMember(f.Table, 22, 30, party)
		if !ok {
			t.Fatal("fixture lacks a companion to hire")
		}
		hired = append(hired, companion)
		names = append(names, companion.Name)
	}
	data, err := nativeCityData(party, hired, f.Table, mapload.DifficultyNormal)
	if err != nil {
		t.Fatal("retained member state refused the town save:", err)
	}
	city, err := sav.CityFromData(data)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := city.DocumentData()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	file, err := sav.Open(raw)
	if err != nil {
		t.Fatal("the written town SAV does not open:", err)
	}
	read, err := file.Party()
	if err != nil {
		t.Fatal(err)
	}
	units := 0
	for _, stack := range pack {
		units += int(stack.Count)
	}
	for _, name := range names {
		found := false
		for _, c := range read {
			if c.Name != name {
				continue
			}
			found = true
			if name == hero.Name {
				count := 0
				for _, piece := range c.Items {
					count += int(piece.Stack)
				}
				if count != units {
					t.Fatalf("hero pack reads back %d units, wrote %d", count, units)
				}
			}
		}
		if !found {
			t.Fatalf("member %q missing from the written town SAV", name)
		}
	}
}
