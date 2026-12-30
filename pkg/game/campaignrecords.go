package game

import (
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/town"
)

type campaignRecords struct {
	main     campaignProgressRecord
	children []campaignProgressRecord
}

type SnapshotCampaignRecords struct {
	Main     sav.CampaignRecord
	Children []sav.CampaignRecord
}

func newCampaignRecords(c Campaign, main int) campaignRecords {
	r := campaignRecords{main: progressRecordFromCampaign(c, main)}
	for _, mission := range offeredSides(c.chapter(main)) {
		r.children = append(r.children, progressRecordFromCampaign(c, mission))
	}
	return r
}

// originalSideLife is the main missions a side record lives in the
// original: it leaves the list at the second main mission after its own.
const originalSideLife = 2

// jobRows are the rows that hand mission out: a taken job of either game reads
// its lifetime from them.
func jobRows(rows []town.OfferRow, mission int) []town.OfferRow {
	var out []town.OfferRow
	for _, r := range rows {
		if r.Kind == town.OfferMission && r.Topic == mission {
			out = append(out, r)
		}
	}
	return out
}

// sideLife is the main missions a side record of mission lives: the lasts
// of a tavern row that hands it out, else the original's; 0 lives until won.
func (c Campaign) sideLife(mission int) int {
	rows, _ := c.Towns.tavernRows()
	for _, r := range jobRows(rows, mission) {
		if r.Lasts != 0 {
			return max(r.Lasts, 0)
		}
	}
	return originalSideLife
}

// currentSideAge is the whole age of a side record older than SAV holds.
type currentSideAge struct{ Mission, Age uint32 }

// holdSideAges leaves in the document the oldest age the original's record
// holds and keeps the whole one beside it; such a save is SAVX (DIV-7172).
func holdSideAges(record *sav.CityCampaignData, s *currentSessionData) {
	s.SideAges = nil
	for i := range record.Children {
		if child := &record.Children[i]; child.Age >= originalSideLife {
			s.SideAges = append(s.SideAges, currentSideAge{Mission: child.Base.DWords[0], Age: child.Age})
			child.Age = originalSideLife - 1
		}
	}
}

// liftSideAges gives a loaded record its whole ages back. A record whose row
// no longer keeps it that long stays at the age the document holds. Two
// records of one mission take their rows in the order they were written.
func liftSideAges(c Campaign, record *sav.CampaignProjection, s *currentSessionData) {
	if s == nil {
		return
	}
	next := 0
	for _, row := range s.SideAges {
		life := c.sideLife(int(row.Mission))
		at := slices.IndexFunc(record.Children[next:], func(child sav.CampaignRecord) bool {
			return child.Mission == row.Mission && child.Age == originalSideLife-1
		})
		if at < 0 {
			continue
		}
		at += next
		next = at + 1
		if life == 0 || int(row.Age) < life {
			record.Children[at].Age = row.Age
		}
	}
}

// loadMain opens a main mission: the side records age, and each one the
// mission's keys name is added behind them without a test for one that stands
// there already (MISSION-316).
func (r *campaignRecords) loadMain(c Campaign, main int, announced bool) {
	kept := r.children[:0]
	for _, child := range r.children {
		child.age++
		if life := c.sideLife(child.mission); life == 0 || child.age < life {
			kept = append(kept, child)
		}
	}
	r.children = kept
	r.main = progressRecordFromCampaign(c, main)
	r.main.announced = announced
	for _, mission := range offeredSides(c.chapter(main)) {
		// A record a mod's row keeps until it is won needs no second one.
		if c.sideLife(mission) != 0 || r.record(mission) == nil {
			r.children = append(r.children, progressRecordFromCampaign(c, mission))
		}
	}
}

func (r *campaignRecords) follow(c Campaign, mission int) bool {
	if containsMission(c.Main, mission) {
		if mission < r.main.mission {
			return false
		}
		r.loadMain(c, mission, true)
	} else {
		if r.record(mission) == nil {
			r.children = append(r.children, progressRecordFromCampaign(c, mission))
		}
		r.record(mission).announced = true
	}
	return true
}

func (r *campaignRecords) removeChild(mission int) bool {
	for i := range r.children {
		if r.children[i].mission == mission {
			copy(r.children[i:], r.children[i+1:])
			r.children = r.children[:len(r.children)-1]
			return true
		}
	}
	return false
}

func (t *Town) currentRecords() *campaignRecords {
	if t == nil {
		return nil
	}
	if t.progress != nil {
		return &t.progress.campaignRecords
	}
	return &t.records
}

func (r *campaignRecords) accepts(c Campaign, mission int) bool {
	return r != nil && (r.record(mission) != nil ||
		mission > r.main.mission && mission%mainMissionStride == 0 && containsMission(c.Main, mission))
}

func (t *Town) prepareOfferedRecord(mission int) bool {
	r := t.currentRecords()
	if r == nil || !r.accepts(t.camp, mission) {
		return false
	}
	if r.record(mission) == nil {
		if t.progress != nil {
			t.progress.loadMain(t.campaign(), mission, false)
		} else {
			t.main, t.selected = mission, mission
			t.records.loadMain(t.campaign(), mission, false)
		}
		t.refreshAvailable()
	}
	return true
}

func (t *Town) announceMission(mission int) {
	if record := t.currentRecords().record(mission); record != nil && !t.Done(mission) {
		record.announced = true
		t.available[mission] = true
	}
}

// missionEndTravel is the travel arm of a mission end (SAV-1329) for a
// restored campaign whose AutoGetMission is not -1 and not above the current
// main mission. It latches the main record's announce flag and answers the
// mission whose map opens; it completes nothing. A value equal to the main
// mission selects it. A lower one selects nothing, so a side mission stays
// selected and opens again (MISSION-186). A higher value and -1 answer false
// and take the ordinary completion, as does the win of the campaign's
// terminal mission, whose ending precedes the arm.
func (t *Town) missionEndTravel(won int, terminal bool) (int, bool) {
	if terminal || t == nil || t.progress == nil {
		return 0, false
	}
	p := t.progress
	request := int64(int32(p.autoGet))
	if request == -1 || request > int64(p.main.mission) {
		return 0, false
	}
	p.main.announced = true
	p.selected = p.main.mission
	if request < int64(p.main.mission) && t.currentRecords().record(won) != nil {
		p.selected = won
	}
	t.refreshAvailable()
	return p.selected, true
}

func (t *Town) refreshAvailable() {
	t.available = make(map[int]bool)
	r := t.currentRecords()
	for _, record := range append([]campaignProgressRecord{r.main}, r.children...) {
		if record.announced && !t.Done(record.mission) {
			t.available[record.mission] = true
		}
	}
}

func (t *Town) gateMission() int {
	r := t.currentRecords()
	if r == nil {
		return -1
	}
	if r.main.announced && !t.Done(r.main.mission) {
		return r.main.mission
	}
	for _, child := range r.children {
		if child.announced && !t.Done(child.mission) {
			return child.mission
		}
	}
	return -1
}

func (r *campaignRecords) snapshot() *SnapshotCampaignRecords {
	out := &SnapshotCampaignRecords{Main: r.main.savRecord(false)}
	for _, child := range r.children {
		out.Children = append(out.Children, child.savRecord(true))
	}
	return out
}

func (t *Town) restoreCampaignRecords(s Snapshot) {
	if s.CampaignRecords != nil && int(s.CampaignRecords.Main.Mission) == t.main {
		t.records.main = progressRecordFromSAV(s.CampaignRecords.Main)
		t.records.children = nil
		for _, child := range s.CampaignRecords.Children {
			t.records.children = append(t.records.children, progressRecordFromSAV(child))
		}
	} else {
		t.records = newCampaignRecords(t.camp, t.main)
		for _, mission := range s.Available {
			age := t.main/mainMissionStride - mission/mainMissionStride
			life := t.camp.sideLife(mission)
			if t.records.record(mission) == nil && mission > 0 && mission%mainMissionStride != 0 && age >= 0 && (life == 0 || age < life) {
				r := progressRecordFromCampaign(t.camp, mission)
				r.age = age
				t.records.children = append(t.records.children, r)
			}
			t.prepareOfferedRecord(mission)
			if record := t.records.record(mission); record != nil {
				record.announced = true
			}
		}
	}
	// A win took its record out before a save that holds the records
	// (MISSION-316).
	if s.CampaignRecords == nil || int(s.CampaignRecords.Main.Mission) != t.main {
		for _, mission := range s.Won {
			t.records.removeChild(mission)
		}
	}
	t.refreshAvailable()
}
