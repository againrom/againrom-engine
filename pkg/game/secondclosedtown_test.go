package game

import (
	"os"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mod"
)

// closedLantern is a town of a mod by the point of Kaarg, for the cases that
// close the game's own towns.
const closedLantern = `[[town]]
id = 4
key = "lantern"
name = "Lantern"
map-point = { point = [150, 120], rect = [140, 110, 30, 30] }
description = "rom2-town2"
opens-after = 20
`

// closeTown is a table that closes town id by key.
func closeTown(id, key string) string { return "[[town]]\nid = " + id + "\n" + key + "\n" }

// moveJob is an inn row that moves the job topic of NPC npc to town to.
func moveJob(topic, npc, to string) string {
	return "[[inn]]\ntopic = " + topic + "\nnpc = " + npc + "\ntown = " + to + "\n"
}

// A town a mod closes is off the map, from the start or by a win. A party
// inside keeps it until it leaves, the map is never empty, and nothing of it is
// in the save. The check plays the campaign and refuses one that cannot be
// finished (DIV-8070).
func TestClosedTown(t *testing.T) {
	for _, c := range []struct{ rows, want string }{
		{closeTown("1", "closes-after = 30"), "3: town 1 is where the campaign starts; it cannot be closed"},
		{closeTown("1", "off = true"), "3: town 1 is where the campaign starts; it cannot be closed"},
		{closeTown("2", "closes-after = 120"), "3: town 2: closes-after names no mission 120"},
		{closeTown("2", "closes-after = 20"), "3: town 2: closes-after = 20 must name a mission won after mission 20"},
		{closeTown("3", "closes-after = 41"), "3: town 3: closes-after = 41 must name a mission won after mission 50"},
		{closedLantern + "---\n" + closeTown("4", "closes-after = 10"), "3: town 4: closes-after = 10 must name a mission won after mission 20"},
	} {
		if _, _, err := layerSecondTowns(c.rows, nil); err == nil || !strings.Contains(err.Error(), "data/towns.toml:"+c.want) {
			t.Errorf("%s: %v, want %q", c.rows, err, c.want)
		}
	}

	kaarg, druids, lantern := secondTown(2), secondTown(3), secondTown(4)
	bind := func(rows string, wins ...int) *secondCampaign {
		t.Helper()
		book, _, err := layerSecondTowns(rows, nil)
		if err != nil {
			t.Fatal(err)
		}
		c := newSecondCampaign()
		c.bindRows(book)
		c.current, c.bank[768] = partyPlace{}, 90
		for _, n := range wins {
			c.bank[896+n] = 1
		}
		return c
	}
	opens := func(name string, c *secondCampaign, direct int, want ...partyPlace) {
		t.Helper()
		if got := c.destinations(); !slices.Equal(got, want) || c.enteredWithoutMap() != direct {
			t.Errorf("%s: the map opens %v and mission %d at once, want %v and %d", name, got, c.enteredWithoutMap(), want, direct)
		}
	}
	burnt, shut := closeTown("2", "closes-after = 90"), closeTown("2", "off = true")
	both := shut + closeTown("3", "off = true")
	for _, c := range []struct {
		name      string
		rows      string
		available []partyPlace
		wins      []int
		direct    int
		want      []partyPlace
	}{
		{"before the win", burnt, []partyPlace{kaarg, druids}, nil, 0, []partyPlace{kaarg, druids}},
		{"after the win", burnt, []partyPlace{kaarg, druids}, []int{90}, 0, []partyPlace{druids}},
		{"from the start", shut, []partyPlace{kaarg, secondMission(50), druids}, nil, 0, []partyPlace{secondMission(50), druids}},
		{"missions alone are left", both, []partyPlace{kaarg, druids, secondMission(50), secondMission(60)}, nil, 50, []partyPlace{secondMission(50), secondMission(60)}},
		{"no place but closed towns", both, []partyPlace{kaarg, druids}, nil, 0, []partyPlace{kaarg, druids}},
		{"no place at all", closedLantern + "---\n" + closeTown("4", "off = true"), nil, []int{20}, 0, []partyPlace{lantern}},
		{"a town of a mod is left", both + closedLantern, []partyPlace{kaarg, druids}, []int{20}, 0, []partyPlace{lantern}},
		{"one closes and one opens", burnt + strings.Replace(closedLantern, "20\n", "90\n", 1), []partyPlace{kaarg, druids}, []int{90}, 0, []partyPlace{druids, lantern}},
		{"a later mod closes a town", closedLantern + "---\n" + closeTown("4", "off = true"), []partyPlace{kaarg}, []int{20}, 0, []partyPlace{kaarg}},
	} {
		at := bind(c.rows, c.wins...)
		at.available = slices.Clone(c.available)
		opens(c.name, at, c.direct, c.want...)
	}

	c := bind(burnt)
	c.current, c.available = secondMission(90), []partyPlace{secondMission(90), kaarg, druids}
	c.completeBank(c.bank)
	opens("the win of mission 90", c, 0, druids)
	c.bank[775] = 1
	c.restoreAvailable()
	if got := c.destinations(); !c.has(kaarg) || slices.Contains(got, kaarg) || !slices.Contains(got, druids) {
		t.Errorf("the whole list restored opens %v of %v", got, c.available)
	}

	// A save made in the town before, and a mission entered from it given up.
	c.current, c.available = kaarg, []partyPlace{secondMission(100), kaarg, druids}
	record := captureSecondCampaign(c)
	c = record.restore()
	book, _, err := layerSecondTowns(burnt, nil)
	if err != nil {
		t.Fatal(err)
	}
	c.bindRows(book)
	out := []partyPlace{secondMission(100), druids}
	if c.current != kaarg || !c.savePoint(talkCursor{}) || !c.leaveTown() {
		t.Fatalf("the party is at %v and cannot leave", c.current)
	}
	opens("out of the town", c, 0, out...)
	if c.current = secondMission(100); !c.returnFrom(100, false) || c.current != kaarg || !c.leaveTown() {
		t.Fatalf("the mission given up puts the party at %v", c.current)
	}
	opens("out again", c, 0, out...)
	c = record.restore()
	c.bindRows(secondBook())
	opens("without the mod", c, 0, secondMission(100), kaarg, druids)

	c = bind(burnt+closedLantern, 20, 90)
	c.available, c.current = []partyPlace{kaarg, druids}, lantern
	if m := c.modTown(); m == nil || m.Near != 3 {
		t.Errorf("the save names the town near %+v, want town 3", m)
	}

	var warned []string
	book, _, err = layerSecondTowns(burnt+"[[inn]]\ntopic = 120\nnpc = 2110\ntown = 2\nstages = [100]\n[[shop]]\ntown = 2\nfrom = 100\nthings = [\"Wood Staff\"]\n[[hire]]\nhire = 7\nfrom = 110\nprice = 5\n",
		func(err error) { warned = append(warned, err.Error()) })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(book.townLines(), []string{"town 2 kaarg: closes after 90"}) || len(warned) != 3 ||
		slices.ContainsFunc(warned, func(s string) bool { return !strings.Contains(s, "town 2") || !strings.Contains(s, "closed by then") }) {
		t.Errorf("the check says %q and warns %q", book.townLines(), warned)
	}

	example, err := os.ReadFile("../../docs/mods/examples/kaarg-burnt/data/towns.toml")
	if err != nil {
		t.Fatal(err)
	}
	whole := strings.Replace(string(example), "talk = \"last\"\n", "", 1)
	toLantern := moveJob("30", "22", "4") + moveJob("40", "22", "4") + moveJob("90", "2004", "4") + moveJob("100", "2006", "4") + moveJob("110", "2006", "4")
	f, _, _ := secondModFront(t)
	f.Table = secondDollTable()
	check := func(rows string) (mod.Warnings, error) {
		t.Helper()
		book, d, err := layerSecondTowns(rows, nil)
		if err != nil {
			t.Fatal(rows, err)
		}
		f.Campaign = resolved(Campaign{Towns: book}, nil)
		return f.checkCampaignEnds(d)
	}
	lost := func(line, why, topic, npc, to string) string {
		return "data/towns.toml:" + line + ": " + why + ", and main mission " + topic + " is given only there (npc " + npc + ", topic " + topic +
			"). Put that row in another town: [[inn]] topic = " + topic + ", npc = " + npc + ", town = " + to
	}
	for _, c := range []struct{ name, rows, want string }{
		{"the example", whole, ""},
		{"without its rows", burnt, lost("3", "town 2 closes after mission 90", "100", "2006", "3")},
		{"with one of them", burnt + moveJob("100", "2006", "3"), lost("3", "town 2 closes after mission 90", "110", "2006", "3")},
		{"from the start", shut, lost("3", "town 2 is closed", "30", "22", "N")},
		{"from the start, a town of a mod takes the jobs", closedLantern + shut + toLantern, ""},
		{"both towns of the game", closedLantern + both + toLantern, lost("13", "town 3 is closed", "70", "680", "4")},
		{"a side job closes the town", closeTown("2", "closes-after = 102"), lost("3", "town 2 closes after mission 102", "100", "2006", "3")},
		{"a main mission that may come first", closeTown("3", "closes-after = 60"), lost("3", "town 3 closes after mission 60", "70", "680", "2")},
		{"a job in a town that opens too late", strings.Replace(closedLantern, "20\n", "110\n", 1) + moveJob("100", "2006", "4"),
			lost("11", "town 4 does not give main mission 100 when its turn comes", "100", "2006", "2")},
		{"no row closes or moves", closedLantern, ""},
	} {
		want := strings.Replace(c.want, "when its turn comes, and main mission 100 is given", "when its turn comes, and it is given", 1)
		if warnings, err := check(c.rows); len(warnings) != 0 || (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v with %v, want %q", c.name, err, warnings, want)
		}
	}
	f.Table.Mods.Missions.Missions = []mod.Mission{{Mod: "isles", Key: "after", Kind: mod.MissionGuest, Number: 120}}
	if warnings, err := check(burnt); err != nil || len(warnings) != 1 {
		t.Errorf("where a mission of a mod moves the stage: %v with %v, want one warning", err, warnings)
	}
}
