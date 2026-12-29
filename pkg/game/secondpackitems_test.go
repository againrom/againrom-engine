package game

import (
	"reflect"
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The second game's mission strip lets no drag lift a Crown or the
// Documents, nor a Treasure in a network game. Quest Documents open the
// documents panel and stay in the pack; the first game's code does not
// (R2-ENGINE-5377, R2-ENGINE-5670).
func TestSecondQuestItemsStayInTheStripAndDocumentsOpenThePanel(t *testing.T) {
	f, app, screen, _ := secondBagFront(t, []sim.ItemInstance{secondBagWeapon, {Code: 0x0e4d, Price: -1}})
	rows := make(dbCollection, 0x5d)
	rows[0x4d].name, rows[0x4f].name, rows[0x53].name, rows[0x5c].name = "Quest Documents", "Quest Crown1", "Quest Treasure", "Quest RuneA"
	f.Table.MagicItems = rows
	for _, tc := range []struct {
		code           data.ItemCode
		alone, network bool
	}{{0x0e4d, true, true}, {0x0e4f, true, true}, {0x0e53, false, true}, {0x0e5c, false, false}, {0x0ecd, false, false}, {data.ItemCode(secondBagWeapon.Code), false, false}} {
		if a, n := secondPackFixed(f.Table, tc.code, false), secondPackFixed(f.Table, tc.code, true); a != tc.alone || n != tc.network {
			t.Errorf("%#04x fixed %v alone and %v in a network game, want %v and %v", tc.code, a, n, tc.alone, tc.network)
		}
	}
	secondBagEnter(t, f, app, screen)
	mw := f.live
	stacks, _ := mw.world.CarriedStacks(mw.mission.ids[0])
	documents := -1
	for i, st := range stacks {
		if st.Code == 0x0e4d {
			documents = i
		}
		if mw.invSubject.PackFixed[i] != (st.Code == 0x0e4d) {
			t.Errorf("pack element %#04x fixed: %v", st.Code, mw.invSubject.PackFixed[i])
		}
	}
	if documents < 0 {
		t.Fatalf("the mission pack %v holds no documents", stacks)
	}
	mw.enqueueEquip(documents)
	if !mw.view.CoverRaised(ui.CoverDocuments) || len(mw.pending) != 0 {
		t.Fatalf("documents panel raised %v, commands %+v", mw.view.CoverRaised(ui.CoverDocuments), mw.pending)
	}
	if secondOpensDocuments(0x0e5c) || secondOpensDocuments(data.QuestDocumentCode) {
		t.Fatal("another code opens the second game's documents")
	}
}

// Quest Documents show the campaign's document list: a new game's text 1
// (R2-ENGINE-2567), or the pairs of a loaded save, which a SAVE and a LOAD
// keep.
func TestSecondQuestDocumentsShowTheirSheet(t *testing.T) {
	content := secondMissionContent{side: 128, main: []synth.File{{Path: "text/docs/1.txt", Data: []byte("the scroll")}, {Path: "text/docs/2.txt", Data: []byte("a letter")}}}
	pages := func(f *FrontEnd, want ...string) {
		t.Helper()
		var got []string
		for _, p := range (documentSource{f}).Documents() {
			got = append(got, p.Text)
		}
		if !slices.Equal(got, want) {
			t.Errorf("the sheet shows %q, want %q", got, want)
		}
	}
	for _, pairs := range [][][2]uint32{nil, {{2, 1}, {1, 1}}} {
		want := []string{"the scroll"}
		f, app, screen, dir := secondBagFrontOf(t, []sim.ItemInstance{{Code: 0x0e4d, Price: -1}}, content)
		if pairs != nil {
			f.Town.second.kept, want = &secondTailKept{Pairs: pairs}, []string{"a letter", "the scroll"}
		}
		secondBagEnter(t, f, app, screen)
		pages(f, want...)
		if err := app.HeadlessKey("escape"); err != nil {
			t.Fatal(err)
		}
		if err := app.HeadlessGameMenuAction("save"); err != nil {
			t.Fatal(err)
		}
		entries, err := secondSaveFiles(dir)
		if err != nil || len(entries) != 1 {
			t.Fatalf("mission SAVE: %+v %v: %s", entries, err, app.HeadlessMessage())
		}
		cold := secondMissionFrontOf(t, content)
		capp := cold.App("second-mission")
		capp.Layout(1024, 768)
		save, list, load := cold.SaveSeams(SaveStore{Dir: dir}, OriginalStore{}, nil)
		capp.SetSaveSeams(save, list, load)
		groundAppLoad(t, capp, list, entries[0].Name)
		pages(cold, want...)
	}
}

// A double click on a bag potion in the second game's shop uses it up
// (R2-ENGINE-5672, DIV-1691); a scroll stays in the bag.
func TestSecondShopBagPotionIsUsedUp(t *testing.T) {
	potion, _ := secondshop.Tables{}.Instance(secondshop.Item{Table: secondshop.Magic, Row: 1, Price: 20})
	scroll, _ := secondshop.Tables{}.Instance(secondshop.Item{Table: secondshop.Magic, Row: 2, Price: 20})
	s, c := secondDollShop(t, potion, scroll)
	s.in.Table.MagicItems = dbCollection{{}, {name: "Potion of Healing", params: []int32{20}, strings: []string{"health=30"}}, {name: "Scroll of Fire Arrow", params: []int32{20}, strings: []string{"castspell=Fire Arrow:10"}}}
	townPotionMember(&s.sess.Carried[0], s.in.Table)
	gold := s.sess.Town.gold
	if a := s.ShopClick(secondDollPack(s, 1)); a.Msg != "" {
		t.Fatalf("scroll refusal spoke: %+v", a)
	}
	s.ShopClick(secondDollPack(s, 0))
	if hp := s.sess.Carried[0].Saved.HP; hp != 47 {
		t.Fatalf("bag healing gave %d health, want 47", hp)
	}
	if bag := *c.heroBag(); len(bag) != 1 || bag[0].Code != scroll.Code || s.sess.Town.gold != gold {
		t.Fatalf("bag %+v, gold %d of %d", bag, s.sess.Town.gold, gold)
	}

	s, c = secondDollShop(t, potion)
	s.in.Table.MagicItems = dbCollection{{}, {name: "Potion of Body", params: []int32{20}, strings: []string{"body=3"}}}
	s.in.Table.ClassStatCaps = true
	m := &s.sess.Carried[0]
	*m = mapload.PartyMember{}
	townPotionMember(m, s.in.Table)
	m.Profile.Female, m.Hero.Body = true, 45
	m.Saved.HP = 0
	before := secondDollNow(s, c)
	a := s.ShopClick(secondDollPack(s, 0))
	if a.Info || a.Msg != s.in.Words.Engine.Text("town.potion.failed") || !reflect.DeepEqual(secondDollNow(s, c), before) {
		t.Fatalf("failed bag drink %+v, bag %+v", a, *c.heroBag())
	}
	s.sess.Carried[0].Saved.HP = 17
	gold = s.sess.Town.gold
	if a := s.ShopClick(secondDollPack(s, 0)); !a.Info || len(*c.heroBag()) != 0 || s.sess.Town.gold != gold || s.sess.Carried[0].Hero.Body != 46 {
		t.Fatalf("bag drink %+v, body %d, gold %d, bag %+v", a, s.sess.Carried[0].Hero.Body, s.sess.Town.gold, *c.heroBag())
	}
}
