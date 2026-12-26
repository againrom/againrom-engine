package game

import (
	"slices"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/herokind"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

func TestVictoryWithoutAReadableWaitingParty(t *testing.T) {
	d := campaignFlowRows(t, campaignFlowRow(20, "guest = 22\nchapter = 30"))
	for _, reload := range []bool{false, true} {
		f := campaignFlowFront(t, d)
		openMissionFlow(t, f, 10)
		winMissionFlow(t, f, 20)
		waiting := winRouteParty(f.Carried)
		openMissionFlow(t, f, 20)
		f.Town.guest.stash = []byte("damaged")
		if reload {
			raw := guestMissionSave(t, f)
			f = campaignFlowFront(t, d)
			open, city, err := f.RestoreOriginal(raw)
			if err != nil || city {
				t.Fatalf("guest load returned town %t, error %v", city, err)
			}
			if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
				t.Fatal(err)
			}
		}
		mw := f.live
		if err := mw.world.HeadlessDamage(mw.mission.ids[0], 1); err != nil {
			t.Fatal(err)
		}
		mw.latchOutcome(sim.OutcomeWon, lossCause{})
		mw.showOutcome()
		hash, party, gold := mw.world.Hash(), winRouteParty(f.Carried), f.Town.Gold()
		victory := f.continuity(20, mw.mission.state, mw.advanceNotice)
		dest, _, _ := victory(ui.NoticeVictory)
		text, kind, up := f.LiveNotice()
		if dest != ui.NoticeStay || !up || kind != ui.NoticeSuccess || text != (words.Book{}).Text(string(lossWaiting)) {
			t.Fatalf("reload %t, first Victory went to %v with notice %q", reload, dest, text)
		}
		if mw.world.Hash() != hash || winRouteParty(f.Carried) != party || f.Town.Gold() != gold || f.Town.Done(20) || string(f.Town.guest.stash) != "damaged" {
			t.Fatalf("reload %t, the refusal changed the mission or the waiting party", reload)
		}
		dest, line, _ := victory(ui.NoticeVictory)
		if dest != ui.NoticeToTown || !f.Town.Open() || !f.Town.Done(20) || f.Town.Chapter() != 30 || f.Town.guest != nil {
			t.Fatalf("reload %t, second Victory went to %v (%s), chapter %d, guest %v", reload, dest, line, f.Town.Chapter(), f.Town.guest)
		}
		if _, ok := guestMember(f); !ok || !reload && (len(f.Carried) != 2 || winRouteParty(f.Carried[:1]) != waiting) {
			t.Fatalf("reload %t, town party %s", reload, winRouteParty(f.Carried))
		}
	}
}

func TestChapterZeroOffersFollowEachStartingHero(t *testing.T) {
	c := Campaign{
		Main: []int{10, 20, 30, 40, 50, 60}, Side: []int{1, 5, 9}, Offered: []int{1, 5, 9, 30, 50, 60},
		Links:    map[int][]mod.AutoLink{10: {{Mission: 20, Class: herokind.Fighter}, {Mission: 40, Class: herokind.Mage}}},
		Auto:     map[int]int{30: 60},
		Chapters: map[int]Chapter{10: {Mission: 10, Inn: []int{1}, InnNPC: []int{44}, Shop: []int{5}, School: []int{9}}},
	}.settleChapterZeroSides()
	f := winRouteFirstFront(t, mod.MissionData{})
	for _, k := range herokind.PictureOrder {
		if k.Female() {
			c.Towns = &townBook{catalog: &town.Catalog{OfferTable: town.TavernTable, Offers: scenarioTavern(c, []town.Entry{chapterTownEntry})}}
		} else {
			c.Towns = nil
		}
		f.Campaign, f.Town = resolved(c, nil), NewTown(c)
		f.Carried[0].Mage, f.Carried[0].FigureDir = k.Mage(), string(data.FigureDirFor(k.Mage(), k.Female()))
		f.bindAudience()
		first := 30
		if k.Mage() {
			first = 50
		}
		f.Town.Won(10)
		f.Town.Won(first - 10)
		f.Town.Arrive()
		if f.Town.Chapter() != first {
			t.Fatalf("%v starts in chapter %d, want %d", k, f.Town.Chapter(), first)
		}
		s := Snapshot{Party: f.Carried}
		snapshotTown(f.Town, &s, f.campaign())
		record, err := nativeCampaignProjection(f, s)
		if err != nil {
			t.Fatal(err)
		}
		progress, err := campaignProgressFromSAV(c, record)
		if err != nil {
			t.Fatal(err)
		}
		for _, home := range []*Town{f.Town, newTownFromCampaignProgress(c, progress)} {
			home.audience = f.offerAudience
			if len(home.currentRecords().children) != 3 || !slices.Equal(home.ChapterData().InnNPC, []int{44}) {
				t.Fatalf("%v, first chapter %+v, records %+v", k, home.ChapterData(), home.currentRecords().children)
			}
			for i, b := range []TownBuilding{TownTavern, TownShop, TownSchool} {
				rows := home.Offers(b)
				if len(rows) != 1 || rows[0].Mission != c.Side[i] {
					t.Fatalf("%v, building %v gives %v", k, b, rows)
				}
				if _, ok := home.Take(b, rows[0].Index); !ok || len(home.Offers(b)) != 0 {
					t.Fatalf("%v, building %v did not hand out its mission once", k, b)
				}
			}
			home.Won(first)
			if len(candidateSides(home.ChapterData())) != 0 || len(home.currentRecords().children) != 3 {
				t.Fatalf("%v, side missions repeated after chapter %d", k, first)
			}
		}
	}
}
