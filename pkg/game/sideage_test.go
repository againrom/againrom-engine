package game

import (
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/town"
)

// A side record older than the original keeps, of a tavern row without end,
// is written as SAVX with the oldest age SAV holds and comes back whole.
func TestLongLivedSideRecordSurvivesSAVX(t *testing.T) {
	f := restoredWorldMapFront(t, true, false)
	seed := currentTrainingCity(t)
	f.Table, f.Carried = seed.Table, seed.Carried
	c := f.Campaign.Value()
	c.Towns = &townBook{catalog: &town.Catalog{OfferTable: town.TavernTable, Offers: []town.OfferRow{
		{Kind: town.OfferMission, Topic: 31, Lasts: town.LastsUntilWon},
	}}}
	f.Campaign = resolved(c, nil)
	p := f.Town.progress
	p.children = []campaignProgressRecord{progressRecordFromCampaign(c, 31)}
	p.loadMain(c, 30, true)
	p.loadMain(c, 30, true)
	age := func(records []campaignProgressRecord) int {
		i := slices.IndexFunc(records, func(r campaignProgressRecord) bool { return r.mission == 31 })
		if i < 0 {
			return -1
		}
		return records[i].age
	}
	if got := age(p.children); got != 2 {
		t.Fatalf("side age after two main loads = %d", got)
	}

	snapshot, label, err := f.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(snapshot, label)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, child := range doc.Campaign.Children {
		if child.Age >= originalSideLife {
			t.Fatalf("SAV record holds age %d", child.Age)
		}
	}
	if !exceedsSAV(raw) {
		t.Fatal("the long-lived record is not SAVX")
	}
	g := &FrontEnd{InstallResources: f.InstallResources}
	if _, _, err := g.RestoreOriginal(raw); err != nil {
		t.Fatal(err)
	}
	if g.Town.progress == nil || age(g.Town.progress.children) != 2 {
		t.Fatalf("restored campaign progress = %+v", g.Town.progress)
	}
}
