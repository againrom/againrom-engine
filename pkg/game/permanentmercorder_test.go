package game

import (
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
)

// permanentListOf reads campaign row 5, the permanent mercenary list, from a
// town SAV's bytes.
func permanentListOf(t *testing.T, raw []byte) []uint16 {
	t.Helper()
	file, err := sav.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	campaign, ok, err := file.Campaign()
	if err != nil || !ok {
		t.Fatal("town SAV campaign record", ok, err)
	}
	return campaign.PermanentMercenaries
}

// A completed record's EnableMercenary goes onto the permanent list's tail in
// stored order with no duplicate test, and the town SAV writes and reads the
// list in that order (SAV-1471, SAV-CAMPPROG-071). Both completion routes
// append: the town with no loaded records (mission 20) and the loaded record
// a town SAV restored (mission 30).
func TestCompletedRecordAppendsARepeatAndTheTownSAVKeepsTheOrder(t *testing.T) {
	raw, base := cityProjectionSource(t)
	campaign := Campaign{
		Main: []int{30, 40}, Offered: []int{30, 40}, MercenaryCount: []int{0, 0, 2, 2},
		Chapters: map[int]Chapter{
			20: {Mission: 20, EnableMercenary: []int{4, 3, 4}},
			30: {Mission: 30, InnNPC: []int{9}, Inn: []int{0}, Mercenaries: []int{3, 4}, EnableMercenary: []int{3}},
			40: {Mission: 40, Mercenaries: []int{3, 4}},
		},
	}
	newFront := func() *FrontEnd {
		f := base()
		f.Campaign = resolved(campaign, nil)
		return f
	}
	f := cityProjectionLoad(t, raw, base)
	f.InstallResources = newFront().InstallResources
	graph, groups := f.Town.cityObjects, f.Town.cityGroups
	f.Town = NewTown(campaign)
	f.Town.cityGroups = groups
	f.Town.Won(20)
	f.Town.Arrive()
	f.Town.cityObjects = graph
	if got := f.Town.permanentMercenaries(); !slices.Equal(got, []int{4, 3, 4}) {
		t.Fatalf("permanent list after mission 20 = %v, want [4 3 4]", got)
	}

	first := cityProjectionSave(t, f)
	if got := permanentListOf(t, first); !slices.Equal(got, []uint16{4, 3, 4}) {
		t.Fatalf("written row 5 = %v, want [4 3 4]", got)
	}
	loaded := cityProjectionLoad(t, first, newFront)
	if loaded.Town.progress == nil {
		t.Fatal("the town LOAD restored no campaign record")
	}
	if got := loaded.Town.permanentMercenaries(); !slices.Equal(got, []int{4, 3, 4}) {
		t.Fatalf("loaded permanent list = %v, want [4 3 4]", got)
	}
	main := loaded.Town.progress.record(30)
	if main == nil || !slices.Equal(main.enableMercenary, []int{3}) {
		t.Fatalf("loaded main record 30 = %+v, want EnableMercenary [3]", main)
	}
	if _, ok := loaded.Town.Won(30); !ok {
		t.Fatal("the loaded town refused mission 30's completion")
	}
	if got := loaded.Town.permanentMercenaries(); !slices.Equal(got, []int{4, 3, 4, 3}) {
		t.Fatalf("permanent list after mission 30 = %v, want [4 3 4 3]", got)
	}
	if r := loaded.Town.progress.record(30); r != nil && len(r.enableMercenary) != 0 {
		t.Fatalf("completed record 30 kept EnableMercenary %v", r.enableMercenary)
	}
	if !loaded.Town.MercenaryEnabled(3) || !loaded.Town.MercenaryEnabled(4) || loaded.Town.MercenaryEnabled(5) {
		t.Fatal("the shelf filter does not follow list membership")
	}

	second := cityProjectionSave(t, loaded)
	if got := permanentListOf(t, second); !slices.Equal(got, []uint16{4, 3, 4, 3}) {
		t.Fatalf("written row 5 after mission 30 = %v, want [4 3 4 3]", got)
	}
	again := cityProjectionLoad(t, second, newFront)
	if got := again.Town.permanentMercenaries(); !slices.Equal(got, []int{4, 3, 4, 3}) {
		t.Fatalf("reloaded permanent list = %v, want [4 3 4 3]", got)
	}
}
