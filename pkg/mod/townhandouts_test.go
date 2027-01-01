package mod

import (
	"slices"
	"strings"
	"testing"

	"againrom/pkg/town"
)

// A tavern table takes a chapter floor and won missions, and a shop and a
// school table are read into the same row type by the same parser.
func TestOfferTablesReadTheFloorTheWonListAndTheBuildings(t *testing.T) {
	src := "[[tavern]]\ntown = 1\nfrom = 50\nnpc = 41\nmission = 31\nwon = [51, 30]\n" +
		"[[shop]]\ntown = 2\nchapter = 60\nmission = 61\n" +
		"[[school]]\ntown = 1\nfrom = 40\nmission = 41\nwon = [31]\n" +
		"[[shop]]\ntown = 1\nchapter = 30\nmission = 31\noff = true\n"
	_, rows, err := ParseTowns("m", TownsFile, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	want := []town.OfferRow{
		{Kind: town.OfferMission, Topic: 31, NPC: 41, Town: 1, From: 50, When: []town.OfferCondition{{Won: 51, Form: town.FormWon}, {Won: 30, Form: town.FormWon}}},
		{Kind: town.OfferMission, Topic: 61, Town: 2, Stages: []int{60}, Place: town.PlaceShop},
		{Kind: town.OfferMission, Topic: 41, Town: 1, From: 40, When: []town.OfferCondition{{Won: 31, Form: town.FormWon}}, Place: town.PlaceSchool},
		{Kind: town.OfferMission, Topic: 31, Town: 1, Stages: []int{30}, Place: town.PlaceShop},
	}
	keys := []string{"town 1 chapter 50 npc 41", "town 2 chapter 60 mission 61", "town 1 chapter 40 mission 41", "town 1 chapter 30 mission 31"}
	tables := []town.OfferTable{town.TavernTable, town.ShopTable, town.SchoolTable, town.ShopTable}
	if len(rows) != len(want) {
		t.Fatalf("%d rows, want %d", len(rows), len(want))
	}
	for i, r := range rows {
		var got town.OfferRow
		r.Apply(&got)
		if !got.Equal(want[i]) || r.Key().String() != keys[i] || r.Table != tables[i] || r.Table.Catalog() != town.TavernTable || r.Off != (i == 3) {
			t.Fatalf("row %d: %+v key %q table %s off %v, want %+v key %q table %s", i, got, r.Key(), r.Table, r.Off, want[i], keys[i], tables[i])
		}
	}
	// A floor written over a row of one chapter replaces the chapter, and
	// a chapter written over a floor row replaces the floor.
	exact := town.ChapterOffer(1, 50, 41, 0)
	rows[0].Apply(&exact)
	if len(exact.Stages) != 0 || exact.From != 50 {
		t.Fatalf("the floor left the chapter: %+v", exact)
	}
}

// Each new key refuses what it cannot hold with the file and the line.
func TestOfferTableRefusalsOfTheNewKeys(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"chapter and from", "[[tavern]]\ntown = 1\nchapter = 50\nfrom = 50\nnpc = 41\nmission = 0\n",
			"data/towns.toml:1: [[tavern]] states both chapter and from; a row stands in one chapter or from one on"},
		{"neither", "[[shop]]\ntown = 1\nmission = 31\n", "data/towns.toml:1: [[shop]] has no chapter; town, chapter and mission name the row"},
		{"won not a list", "[[tavern]]\ntown = 1\nchapter = 50\nnpc = 41\nwon = 31\n", "data/towns.toml:5: won must be an array of integers"},
		{"won zero", "[[tavern]]\ntown = 1\nchapter = 50\nnpc = 41\nwon = [0]\n", "data/towns.toml:5: won"},
		{"once not a flag", "[[tavern]]\ntown = 1\nchapter = 50\nnpc = 41\nonce = 1\n", "data/towns.toml:5: once must be true or false"},
		{"from zero", "[[school]]\ntown = 1\nfrom = 0\nmission = 31\n", "data/towns.toml:3: from"},
		{"shop names an npc", "[[shop]]\ntown = 1\nchapter = 30\nnpc = 4\nmission = 31\n",
			`data/towns.toml:4: unknown key "npc" in [[shop]] (keys: town, chapter, from, mission, won, global, class, sex, when, things, off)`},
		{"shop mission zero", "[[shop]]\ntown = 1\nchapter = 30\nmission = 0\n", "data/towns.toml:4: mission"},
		{"inn floor and stages", "[[inn]]\ntopic = 7\nnpc = 520\nfrom = 20\nstages = [31]\n", "states both stages and from"},
		{"shop row twice", "[[shop]]\ntown = 1\nchapter = 30\nmission = 31\n[[shop]]\ntown = 1\nfrom = 30\nmission = 31\n",
			"data/towns.toml:5: town 1 chapter 30 mission 31 is named again; its first table is at line 1"},
		{"unknown table", "[[gate]]\ntown = 1\n", `unknown table "gate" (this file holds [[town]], [[tavern]], [[shop]], [[school]], [[inn]], [[hire]])`},
		{"hire without a number", "[[hire]]\nprice = 5\n", "data/towns.toml:1: [[hire]] has no hire; hire name the row"},
		{"hire without a price", "[[hire]]\nhire = 1\nfrom = 40\n", "data/towns.toml:1: [[hire]] hire 1 from 40 changes nothing"},
		{"hire with a number alone", "[[hire]]\nhire = 1\n", "data/towns.toml:1: [[hire]] hire 1 changes nothing"},
		{"hire that is not off", "[[hire]]\nhire = 1\noff = false\n", "data/towns.toml:1: [[hire]] hire 1 changes nothing"},
		{"negative price", "[[hire]]\nhire = 1\nprice = -1\n", "data/towns.toml:3: price is -1; use 0 to 1048576"},
		{"price past every purse", "[[hire]]\nhire = 1\nprice = 1000000\n", "data/towns.toml:3: price is 1000000; use 0 to 999999"},
		{"part of a price without its sign", "[[hire]]\nhire = 1\nprice = \"150\"\n", `data/towns.toml:3: price is "150"; write gold for one man`},
		{"hire level past the last", "[[hire]]\nhire = 1\nlevel = 10\n", "data/towns.toml:3: level is 10; use 1 to 9"},
		{"hire level as a least", "[[hire]]\nhire = 1\nlevel = \">=2\"\n", `data/towns.toml:3: level is ">=2"; write a level`},
		{"hire squad too large", "[[hire]]\nhire = 1\nfull = 13\n", "data/towns.toml:3: full is 13; use 1 to 12"},
		{"hire that rests too long", "[[hire]]\nhire = 101\nrest = 10\n", "data/towns.toml:3: rest is 10; use 0 to 9"},
		{"hire that recovers too fast", "[[hire]]\nhire = 101\nrecovery = 13\n", "data/towns.toml:3: recovery is 13; use 0 to 12"},
		{"hire of a character that is no name", "[[hire]]\nhire = 101\ncharacter = 5\n", "data/towns.toml:3: character must be a string"},
		{"hire of a figure nobody draws", "[[hire]]\nhire = 101\nfigure = \"Crow\"\n", `data/towns.toml:3: figure "Crow" is not a tavern figure`},
		{"hire whose answer is a path", "[[hire]]\nhire = 101\naccept = \"a/b\"\n", "data/towns.toml:3: accept must name a dialogue"},
		{"hire open by a number", "[[hire]]\nhire = 1\nopen = 1\n", "data/towns.toml:3: open must be true or false"},
		{"hire off with a price", "[[hire]]\nhire = 1\nprice = 5\noff = true\n", "off = true stands alone"},
		{"hire twice", "[[hire]]\nhire = 1\nprice = 5\n[[hire]]\nhire = 1\nprice = 6\n", "data/towns.toml:4: hire 1 is named again; its first table is at line 1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, _, err := ParseTowns("m", TownsFile, []byte(c.src)); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%v, want %q", err, c.want)
			}
		})
	}
}

// A written file holds each row under its building's table with only the
// keys the row has a value for, and a row without the new keys is written
// as before them.
func TestWriteTownsWritesEachRowUnderItsTable(t *testing.T) {
	shop := town.ChapterOffer(1, 30, 0, 31)
	shop.Place = town.PlaceShop
	won := []town.OfferCondition{{Won: 31, Form: town.FormWon}, {Won: 30, Form: town.FormWon}}
	floor := town.OfferRow{Kind: town.OfferMission, Topic: 41, NPC: 23, Town: 1, From: 40, When: won}
	out, err := WriteTowns(nil, nil, town.ChapterOffer(1, 30, 22, 30), shop, floor)
	if err != nil {
		t.Fatal(err)
	}
	want := "[[tavern]]\ntown    = 1\nchapter = 30\nnpc     = 22\nmission = 30\n" +
		"[[shop]]\ntown    = 1\nchapter = 30\nmission = 31\n" +
		"[[tavern]]\ntown    = 1\nfrom    = 40\nnpc     = 23\nmission = 41\nwon     = [31, 30]\n"
	if string(out) != want {
		t.Fatalf("written\n%s\nwant\n%s", out, want)
	}
	_, rows, err := ParseTowns("", TownsFile, out)
	if err != nil || len(rows) != 3 || !slices.Equal(rows[2].Row.When, won) {
		t.Fatalf("read back %+v, %v", rows, err)
	}
}

func TestTalkEditPreservesParts(t *testing.T) {
	const body = "<NPC=17,PART=1>\r\nOld.\r\n<part=2 npc=18>\r\nNext.\r\n"
	const want = "<NPC=17,PART=1>\r\nNew.\r\nSecond line.\r\n<part=2 npc=18>\r\nNext.\r\n"
	if got := string(EditTalkText([]byte(body), 17, "New.\nSecond line.")); got != want || TalkBody([]byte(got)) != "New.\nSecond line." {
		t.Fatalf("edited talk %q", got)
	}
}

func TestInnFloorAndStagesReplaceEachOther(t *testing.T) {
	row := town.ChapterOffer(2, 10, 17, 21)
	row.Zero = []int{3}
	for _, tc := range []struct {
		fields string
		floor  int
		wins   []int
	}{
		{"from = 20\nwon = [10]\n", 20, []int{10}},
		{"stages = []\nwon = []\n", 0, nil},
	} {
		src := []byte("[[inn]]\ntopic = 21\nnpc = 17\n" + tc.fields)
		_, rs, err := ParseTowns("m", TownsFile, src)
		if err != nil {
			t.Fatal(err)
		}
		written, err := WriteTownData(nil, TownData{}, TownData{Offers: rs})
		if err != nil {
			t.Fatal(err)
		}
		_, back, err := ParseTowns("m", TownsFile, written)
		if err != nil || len(back) != 1 {
			t.Fatal(string(written), err)
		}
		back[0].Apply(&row)
		var wins []int
		for _, c := range row.Stated(town.FormWon) {
			wins = append(wins, c.Won)
		}
		if row.From != tc.floor || len(row.Stages) != 0 || !slices.Equal(wins, tc.wins) || !slices.Equal(row.Zero, []int{3}) {
			t.Fatalf("%+v", row)
		}
	}
}
