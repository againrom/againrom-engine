package game

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/herokind"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// A row added, switched off or gated in the data appears, disappears or
// follows its gate in the one offer builder: town, stages, the stage floor
// and each bank gate, in row order, the hire bank's options after them.
func TestInnOffersFollowTheRows(t *testing.T) {
	rows := []town.OfferRow{
		{Kind: 0, Topic: 5, NPC: 7, Town: 2, Stages: []int{30}},
		{Kind: 3, Topic: 6, NPC: 8, Zero: []int{900}},
		{Kind: 3, Topic: 7, NPC: 9, Any: []int{901, 902}},
		{Kind: 0, Topic: 8, NPC: 10, One: []int{903}, Nonzero: []int{904}},
		{Kind: 0, Topic: 9, NPC: 11, After: 40},
	}
	keys := func(s innState) []int {
		var out []int
		for _, o := range innOffers(rows, s) {
			out = append(out, o.topic)
		}
		return out
	}
	var b [innBankSlots]int32
	at := func(town, stage int) innState { return innState{town: town, stage: stage, bank: &b} }
	if got := keys(at(2, 30)); !slices.Equal(got, []int{5, 6}) {
		t.Fatalf("town 2 stage 30: %v", got)
	}
	if got := keys(at(3, 30)); !slices.Equal(got, []int{6}) {
		t.Fatalf("town 3 holds town 2's row: %v", got)
	}
	if got := keys(innState{every: true, stage: 30, bank: &b}); !slices.Equal(got, []int{5, 6}) {
		t.Fatalf("every town: %v", got)
	}
	b[900], b[902], b[903], b[904] = 1, 5, 1, -1
	if got := keys(at(2, 41)); !slices.Equal(got, []int{7, 8, 9}) {
		t.Fatalf("gates set at stage 41: %v", got)
	}
	b[903] = 2
	if got := keys(at(2, 40)); !slices.Equal(got, []int{7}) {
		t.Fatalf("slot 903 at 2 and stage 40: %v", got)
	}
	if got := keys(innState{town: 2, stage: 30}); !slices.Equal(got, []int{5, 6}) {
		t.Fatalf("no bank reads zero: %v", got)
	}
	b[secondHireAvailability+1], b[secondHireTown+1], b[secondHireSelection+1] = 1, 2, 1
	got := innOffers(rows[:1], innState{town: 2, stage: 30, bank: &b, hire: &bankHires})
	if want := []innOffer{{kind: 0, topic: 5, npc: 7}, {kind: 1, npc: 2, high: true}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rows then hires: %+v, want %+v", got, want)
	}
	if got := innOffers(nil, innState{town: 2, stage: 30, bank: &b}); got != nil {
		t.Fatalf("a state without the hire bank hires: %+v", got)
	}
}

// The second game's inn reads the rows of its book: a row added to the
// data shows, a row switched off goes, and with none the hire actors alone
// remain.
func TestSecondInnReadsItsBookRows(t *testing.T) {
	c := innAt(2, 30, nil)
	shipped := c.innOptions()
	c.offers = append(slices.Clone(townBooks["rom2"].offerRows()), town.OfferRow{Kind: 0, Topic: 38, NPC: 2110, Town: 2, Stages: []int{30}})
	if got := c.innOptions(); len(got) != len(shipped)+1 || got[len(got)-1] != (innOffer{topic: 38, npc: 2110}) {
		t.Fatalf("added row: %+v", got)
	}
	c.offers = slices.DeleteFunc(slices.Clone(townBooks["rom2"].offerRows()), func(r town.OfferRow) bool { return r.Topic == 39 })
	if got := c.innOptions(); len(got) != len(shipped)-1 || slices.Contains(got, innOffer{topic: 39, npc: 2110}) {
		t.Fatalf("switched off row: %+v", got)
	}
	c.offers = []town.OfferRow{}
	c.bank[secondHireAvailability], c.bank[secondHireTown] = 2, 2
	if got := c.innOptions(); !reflect.DeepEqual(got, []innOffer{{kind: 2, npc: 1}}) {
		t.Fatalf("no rows: %+v", got)
	}
}

// The builder admits a tavern row at its chapter only. An inn row written
// with won, global and class and a tavern row written with when read one
// condition list, give every party the same answer and write back as
// written.
func TestTavernRowsAreInnRows(t *testing.T) {
	offers := []town.OfferRow{town.ChapterOffer(1, 30, 22, 30), town.ChapterOffer(2, 30, 41, 0), town.ChapterOffer(1, 40, 23, 41)}
	if !offers[1].Equal(town.OfferRow{Kind: town.OfferTalk, NPC: 41, Town: 2, Stages: []int{30}}) {
		t.Fatalf("talk row: %+v", offers[1])
	}
	got := innOffers(offers, innState{every: true, stage: 30})
	if want := []innOffer{{kind: 3, topic: 30, npc: 22}, {kind: 0, npc: 41}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("chapter 30: %+v, want %+v", got, want)
	}
	if got := innOffers(offers[:1], innState{every: true, stage: 30}); len(got) != 1 {
		t.Fatalf("a dropped row stays: %+v", got)
	}
	_, rows, err := mod.ParseTowns("fame", mod.TownsFile, []byte(`[[inn]]
topic   = 31
npc     = 2108
kind    = 3
won     = [20]
global  = { id = 7, cmp = 0, value = 2 }
class   = "mage"
[[tavern]]
town    = 1
chapter = 30
npc     = 41
mission = 31
when    = [{ won = 20 }, { global = 7, cmp = 0, value = 2 }, { hero = "mage" }]
`))
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows %+v: %v", rows, err)
	}
	inn, tavern := rows[0].Row, rows[1].Row
	bare := func(r town.OfferRow) []town.OfferCondition {
		out := slices.Clone(r.When)
		for i := range out {
			out[i].Form = town.FormWhen
		}
		return out
	}
	if !slices.Equal(bare(inn), bare(tavern)) || len(inn.When) != 3 {
		t.Fatalf("inn row conditions %+v, tavern row %+v", inn.When, tavern.When)
	}
	for _, value := range []int32{2, 3} {
		globals := &globalReader{declared: mod.GlobalData{Globals: []mod.Global{{RowHead: mod.RowHead{Mod: "fame"}, ID: 7}}}, store: modGlobalStore{"fame": {{ID: 7, Value: value}}}}
		for _, hero := range []herokind.Kind{herokind.MaleFighter, herokind.FemaleFighter, herokind.MaleMage, herokind.FemaleMage} {
			for _, won := range []bool{false, true} {
				s := innState{every: true, stage: 30, won: func(int) bool { return won }, globals: globals, audience: &offerAudience{hero: hero}}
				if a, b := s.admits(inn), s.admits(tavern); a != b || a != (won && hero.Mage() && value == 2) {
					t.Errorf("global %d, hero %v, won %v: inn row %v, tavern row %v", value, hero, won, a, b)
				}
			}
		}
	}
	fresh := []mod.OfferRecord{mod.OfferRecordOf(rows[0].Table, inn, false), mod.OfferRecordOf(rows[1].Table, tavern, false)}
	written, err := mod.WriteOfferRows(nil, nil, fresh)
	for _, line := range []string{"won     = [20]\n", "global  = { id = 7, cmp = 0, value = 2 }\n", "class   = \"mage\"\n",
		"when    = [{ won = 20 }, { global = 7, cmp = 0, value = 2 }, { hero = \"mage\" }]\n"} {
		if err != nil || !strings.Contains(string(written), line) {
			t.Fatalf("written\n%s\nwithout %q: %v", written, line, err)
		}
	}
}

// The first game's catalog states the mercenary rule the tavern reads: 15
// stock types, unit id phase 2, the price ladder from mission 30 in steps of
// 10, and levels 2, 3 and 4 from missions 60, 100 and 130
// (TAVERN-ORDER-015). The expectations restate that rule independently of the
// data.
func TestShippedMercenaryRule(t *testing.T) {
	if tavernRule == nil || tavernRule.StockTypes != 15 || tavernRule.StockIDPhase != 2 {
		t.Fatalf("shipped rule %+v", tavernRule)
	}
	ladder := []int{10, 15, 20, 40, 60, 80, 100, 600, 800, 1000, 6000, 8000, 10000}
	for m := -20; m <= 200; m++ {
		price := 0
		if i := m/10 - 3; m >= 0 && i >= 0 && i < len(ladder) {
			price = ladder[i]
		}
		level := 1
		switch {
		case m >= 130:
			level = 4
		case m >= 100:
			level = 3
		case m >= 60:
			level = 2
		}
		if got := mercenaryUnitPrice(m); got != price {
			t.Errorf("mission %d: unit price %d, want %d", m, got, price)
		}
		if got := mercenaryLevel(m); got != level {
			t.Errorf("mission %d: level %d, want %d", m, got, level)
		}
	}
}

// writeInnMod writes a second-game mod id under dir whose towns file is
// towns.
func writeInnMod(t *testing.T, dir, id, towns string) {
	t.Helper()
	files := map[string]string{
		"mod.toml":        "id = \"" + id + "\"\ntitle = \"" + id + "\"\nversion = \"1.0\"\napplies-to = [\"common\"]\nentry = \"main.star\"\n",
		"main.star":       "def init(game, settings):\n    game.data.add(\"data/towns.toml\")\n",
		"data/towns.toml": towns,
	}
	for name, s := range files {
		path := filepath.Join(dir, id, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const innRowsFixture = `[[inn]]
topic  = 38
npc    = 2110
kind   = 0
town   = 2
stages = [30]

[[inn]]
topic   = 31
npc     = 2108
nonzero = [533]

[[inn]]
topic = 39
npc   = 2110
off   = true
`

// Inn rows can change alongside a town's name.
func TestSecondGameModEditsAnInnTalk(t *testing.T) {
	t.Run("stages and from are one field", func(t *testing.T) {
		f, _, _ := secondModFront(t, 2108)
		f.Table = secondTestInspector(t).table
		dir := t.TempDir()
		row := "[[inn]]\ntopic = 31\nnpc = 2108\n"
		writeInnMod(t, dir, "one", row+"stages = [30]\n")
		writeInnMod(t, dir, "floor", row+"from = 30\n")
		_, err := f.setModTowns(runTownModsFor(t, "rom2-en", dir, "one", "floor").Towns, func(error) {})
		if err == nil || !strings.Contains(err.Error(), "stages is set by mod") {
			t.Fatal(err)
		}
	})
	t.Run("a map sets the stage", func(t *testing.T) {
		f, _, _ := secondModFront(t, 2108)
		f.Table = secondTestInspector(t).table
		dir := t.TempDir()
		writeInnMod(t, dir, "job", "[[inn]]\ntopic = 31\nnpc = 2108\nkind = 3\ntown = 2\nstages = [35]\n")
		rows := runTownModsFor(t, "rom2-en", dir, "job").Towns
		for _, slot := range []uint32{772, 768} {
			action := secondGlobalNode("Set", uint32(sim.ScriptInstantSetScenario), 1, slot, 35)
			content := secondMillContent(1)
			content.actions = append(content.actions, action)
			f.Table.Mods.Missions.Missions = []mod.Mission{{Kind: mod.MissionReplace, Number: 31, MapBytes: secondGlobalsMap(t, content)}}
			var warnings []error
			_, err := f.setModTowns(rows, func(err error) { warnings = append(warnings, err) })
			if err != nil || (len(warnings) == 0) != (slot == 768) {
				t.Fatalf("slot %d: %v, warnings %v", slot, err, warnings)
			}
		}
	})
	t.Run("an added mission advances the stage", func(t *testing.T) {
		f, _, _ := secondModFront(t, 2108)
		f.Table = secondTestInspector(t).table
		f.Table.Mods.Missions.Missions = []mod.Mission{{Kind: mod.MissionCampaign, Number: 120, MapBytes: secondMillMap(t, 1)}}
		dir := t.TempDir()
		writeInnMod(t, dir, "job", "[[inn]]\ntopic = 31\nnpc = 2108\nkind = 3\ntown = 1\nstages = [20]\n")
		rows := runTownModsFor(t, "rom2-en", dir, "job").Towns
		if _, err := f.setModTowns(rows, func(err error) { t.Error(err) }); err != nil {
			t.Fatal(err)
		}
	})
	for _, tc := range []struct {
		town   int
		stages string
		warn   bool
	}{
		{2, "30", false}, {2, "35", true}, {2, "20", true}, {2, "20, 110", false},
		{1, "10", false}, {1, "30", true}, {3, "50", true}, {3, "60", false},
		{0, "20", true}, {0, "10, 35", false}, {0, "120", true},
	} {
		dir := t.TempDir()
		writeInnMod(t, dir, "job", fmt.Sprintf("[[inn]]\ntopic = 33\nnpc = 2108\nkind = 3\ntown = %d\nstages = [%s]\n", tc.town, tc.stages))
		rows := runTownModsFor(t, "rom2-en", dir, "job").Towns
		var warnings []error
		in := modTownInstall{Warn: func(err error) { warnings = append(warnings, err) }}
		_, _, err := layerTownBook(secondBook(), rows, Campaign{}, nil, nil, in)
		if err != nil || len(warnings) > 1 || (len(warnings) == 1) != tc.warn {
			t.Fatalf("town %d stages %s: %v, warnings %v", tc.town, tc.stages, err, warnings)
		}
		if tc.warn {
			var w *mod.WordRefusal
			if !errors.As(warnings[0], &w) || w.ID != "editor.mod.warn.innstages" || !strings.Contains(w.Error(), tc.stages) {
				t.Fatalf("inn warning %v", warnings)
			}
		}
	}
	dir := t.TempDir()
	writeInnMod(t, dir, "inn", innRowsFixture)
	res := runTownModsFor(t, "rom2-en", dir, "inn")
	book, overrides, err := layerTownBook(townBooks["rom2"], res.Towns, Campaign{}, nil, nil, modTownInstall{})
	if err != nil || len(overrides) != 0 {
		t.Fatalf("layer: %v, overrides %v", err, overrides)
	}
	if townBooks["rom2"].catalog.Offers[4].Nonzero != nil {
		t.Fatal("the layer changed the shipped rows")
	}
	c := innAt(2, 30, nil)
	c.offers = book.offerRows()
	want := []innOffer{{kind: 3, topic: 30, npc: 22}, {kind: 3, topic: 31, npc: 2108}, {topic: 38, npc: 2110}}
	if got := c.innOptions(); !reflect.DeepEqual(got, []innOffer{want[0], want[2]}) {
		t.Fatalf("slot 533 clear: %+v", got)
	}
	c.bank[533] = 1
	if got := c.innOptions(); !reflect.DeepEqual(got[:3], want) {
		t.Fatalf("slot 533 set: %+v", got)
	}
	dgoods := t.TempDir()
	writeInnMod(t, dgoods, "goods", "[[shop]]\nthings = [\"stormcaller\"]\n")
	goods := runTownModsFor(t, "rom2-en", dgoods, "goods")
	// The second game's NPC table holds no record 0: a shop goods row
	// names no NPC and passes the check.
	if _, _, err := layerTownBook(townBooks["rom2"], goods.Towns, Campaign{}, nil, nil, modTownInstall{NPC: func(npc int) bool { return npc != 0 }}); err != nil {
		t.Fatalf("the second game's shop goods row: %v", err)
	}
	named := t.TempDir()
	writeInnMod(t, named, "named", "[[town]]\nid = 2\nname = \"East\"\n"+innProbeFixture)
	f, _, _ := secondModFront(t, 4321)
	f.Font = resolved(alphabetFont(), nil)
	if _, err := f.SetModTowns(runTownModsFor(t, "rom2-en", named, "named").Towns); err != nil {
		t.Fatal(err)
	}
	if e, _ := f.townEntry(2); e.Name != "East" {
		t.Fatalf("town 2 name %q", e.Name)
	}
	for _, bad := range []struct{ base, towns, want string }{
		{"rom2-en", "[[inn]]\ntopic = 40\nnpc = 22\nzero = [1024]\n", "data/towns.toml:1: inn row topic 40 npc 22: bank slot 1024 is outside the bank"},
		{"rom2-en", "[[inn]]\ntopic = 40\nnpc = 22\nkind = 1\n", "kind 1 is neither a talk"},
		{"rom2-en", "[[inn]]\ntopic = 40\nnpc = 22\ntown = 9\n", "town 9 is not a town of the catalog"},
		{"rom2-en", "[[tavern]]\ntown = 2\nchapter = 30\nnpc = 22\nmission = 31\n", "catalog rom2 takes [[inn]] offer rows, not [[tavern]] ones"},
		{"rom2-en", "[[shop]]\ntown = 2\nchapter = 30\nmission = 31\n", "catalog rom2 takes [[inn]] offer rows, not [[shop]] ones"},
		{"rom2-en", "[[hire]]\nhire = 21\nprice = 5\n", "data/towns.toml:1: [[hire]] hire 21: the game has no hire 21; its hires are 1 to 20"},
		{"rom2-en", "[[hire]]\nhire = 1\nfrom = 35\nprice = 5\n", "data/towns.toml:1: [[hire]] hire 1 from 35: no inn is visited at stage 35"},
		{"rom2-en", "[[hire]]\nhire = 1\noff = true\n", "hire 1 is switched off, but no layer holds it"},
	} {
		d := t.TempDir()
		writeInnMod(t, d, "bad", bad.towns)
		res := runTownModsFor(t, bad.base, d, "bad")
		if _, _, err := layerTownBook(townBooks["rom2"], res.Towns, Campaign{}, nil, nil, modTownInstall{}); err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Errorf("%q: %v, want %q", bad.towns, err, bad.want)
		}
	}
	// The later mod's price wins and is listed; a price under a number nobody
	// has, and one that a later row covers at every stage, are warned of.
	prices := t.TempDir()
	writeInnMod(t, prices, "a", "[[hire]]\nhire = 1\nprice = 5\n[[hire]]\nhire = 2\nprice = 7\n[[hire]]\nhire = 7\nprice = 1\n[[hire]]\nhire = 7\nfrom = 110\nprice = 2\n[[hire]]\nhire = 9\nprice = 3\n")
	writeInnMod(t, prices, "b", "[[hire]]\nhire = 1\nprice = 6\n[[hire]]\nhire = 1\nfrom = 40\nprice = 0\n[[hire]]\nhire = 2\noff = true\n")
	priced := runTownModsFor(t, "rom2-en", prices, "a", "b").Towns
	if _, _, err := layerTownBook(townBooks["rom2"], priced, Campaign{}, nil, nil, modTownInstall{}); err == nil || !strings.Contains(err.Error(), "load-after") {
		t.Fatalf("two mods without an order: %v", err)
	}
	priced.Order = mod.Precedence{"b": {"a"}}
	var warned []string
	book, overrides, err = layerTownBook(townBooks["rom2"], priced, Campaign{}, nil, nil, modTownInstall{Warn: func(err error) {
		var w *mod.WordRefusal
		if errors.As(err, &w) {
			warned = append(warned, w.ID)
		}
	}})
	if err != nil || len(overrides) != 1 || !reflect.DeepEqual(warned, []string{"editor.mod.warn.hireunseen", "editor.mod.warn.hirenever"}) {
		t.Fatalf("the prices: %v, overrides %v, warnings %v", err, overrides, warned)
	}
	for _, p := range [][3]int{{1, 30, 6}, {1, 40, 0}, {2, 30, 0}, {7, 110, 2}, {3, 60, 0}} {
		row, _ := book.hires.row(p[0])
		if got, _ := book.hires.cost(hireState{stage: p[1]}, row, 1); got != p[2] {
			t.Errorf("hire %d at stage %d costs %d, want %d", p[0], p[1], got, p[2])
		}
	}
	d := t.TempDir()
	writeInnMod(t, d, "price", hirePriceRows)
	chapters := Campaign{Main: []int{20, 30, 40}, MercenaryCount: []int{1, 1, 3}}
	first, _, err := layerTownBook(townBooks["rom1"], runTownModsFor(t, "rom1-en", d, "price").Towns, chapters, nil, nil, modTownInstall{})
	if err != nil {
		t.Fatalf("the first game refuses a price: %v", err)
	}
	squad, _ := first.hires.row(1)
	if got, _ := first.hires.cost(hireState{stage: 40}, squad, 2); got != 600 {
		t.Fatalf("two men at 300 cost %d", got)
	}
	if townBooks["rom1"].hires != nil || townBooks["rom1"].hireProfile() != &tavernHires {
		t.Fatal("the shipped book took the rows of a mod")
	}
	for _, bad := range []struct{ base, rows, want string }{
		{"rom1-en", "hire = 3\nfrom = 35\nprice = 5\n", "the campaign has no chapter 35"},
		{"rom1-en", "hire = 2\nlevel = 2\n", "hire 2 has one row and takes no level"},
		{"rom1-en", "hire = 3\nlevel = 5\n", "the game has no row of this level for hire 3"},
		{"rom1-en", "hire = 3\ntown = 9\n", "town = 9 is not a town of the catalog"},
		{"rom1-en", "hire = 3\nprice = 400000\n", "3 men cost 1200000 at 20; a squad costs 999999 at most"},
		{"rom1-en", "hire = 16\nprice = 5\n", "the game has no hire 16; its hires are 1 to 15, and a mod's own are 101 to 200"},
		{"rom1-en", "hire = 201\ncharacter = \"a\"\n", "the game has no hire 201"},
		{"rom1-en", "hire = 101\nprice = 5\n", "nobody is named; give character"},
		{"rom1-en", "hire = 3\ntalk = \"a\"\n", "what a hire of the game says cannot change"},
		{"rom1-en", "hire = 101\ncharacter = \"a\"\nreject = \"a\"\n", "nobody answers Hire in the tavern"},
		{"rom2-en", "hire = 101\ncharacter = \"a\"\naccept = \"a\"\n", "node 1 of dialogue \"a\" has no text in ru"},
		{"rom2-en", "hire = 1\nfigure = \"Unit5\"\n", "who a hire of the game is cannot change"},
		{"rom1-en", "hire = 3\nrest = 1\n", "who a hire of the game is cannot change"},
		{"rom1-en", "hire = 101\ncharacter = \"a\"\nunit = \"Troll\"\n", "both character and unit are named"},
		{"rom1-en", "hire = 101\nunit = \"Troll\"\npack = [\"x\"]\n", "a creature wears what its own row gives it"},
		{"rom1-en", "hire = 101\ncharacter = \"a\"\nprice = \"150%\"\n", "the game has no price for a hire of a mod"},
		{"rom1-en", "hire = 101\ncharacter = \"a\"\n[[hire]]\nhire = 101\nfrom = 30\nrest = 1\n", "only the first row of hire 101 says who he is"},
		{"rom2-en", "hire = 101\ncharacter = \"a\"\nfull = 2\n", "a hire of this game is one man"},
		{"rom2-en", "hire = 1\nprice = \"150%\"\n", "this game has no price of its own"},
		{"rom2-en", "hire = 1\nfull = 2\n", "a hire of this game is one man"},
		{"rom2-en", "hire = 1\nopen = true\n", "set_hire(1, open=True)"},
	} {
		d := t.TempDir()
		writeInnMod(t, d, "bad", "[[hire]]\n"+bad.rows)
		writeModFile(t, d, "bad", "dialogs/a.toml", "[[node]]\nid = 1\nen = \"Hm.\"\n")
		if _, _, err := layerTownBook(townBooks[bad.base[:4]], runTownModsFor(t, bad.base, d, "bad").Towns, chapters, nil, nil, modTownInstall{}); err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Errorf("%q: %v, want %q", bad.rows, err, bad.want)
		}
	}
	two := t.TempDir()
	writeInnMod(t, two, "a", "[[hire]]\nhire = 101\ncharacter = \"a\"\n")
	writeInnMod(t, two, "b", "[[hire]]\nhire = 101\nfrom = 30\ncharacter = \"b\"\n")
	if _, _, err := layerTownBook(townBooks["rom1"], runTownModsFor(t, "rom1-en", two, "a", "b").Towns, chapters, nil, nil, modTownInstall{}); err == nil || !strings.Contains(err.Error(), `mod "a" already brings hire 101; give yours another number`) {
		t.Fatalf("two mods over one own hire: %v", err)
	}
	writeInnMod(t, two, "b", "[[hire]]\nhire = 101\ncharacter = \"b\"\n")
	if _, _, err := layerTownBook(townBooks["rom1"], runTownModsFor(t, "rom1-en", two, "a", "b").Towns, chapters, nil, nil, modTownInstall{}); err == nil || !strings.Contains(err.Error(), "load-after") {
		t.Fatalf("two mods of one row: %v", err)
	}
	writeInnMod(t, d, "first", innRowsFixture)
	res = runTownModsFor(t, "rom1-en", d, "first")
	if _, _, err := layerTownBook(townBooks["rom1"], res.Towns, Campaign{}, nil, nil, modTownInstall{}); err == nil || !strings.Contains(err.Error(), "catalog rom1 takes [[tavern]] offer rows, not [[inn]] ones") {
		t.Fatalf("the first game took an inn row: %v", err)
	}
}

// secondModFront is a second-game install without scenario.reg, with two
// talk sections and NPC records npcs.
func secondModFront(t *testing.T, npcs ...int32) (*FrontEnd, *ui.App, *townScreen) {
	t.Helper()
	text := synth.File{Path: "text/town.txt", Data: []byte("#npc2108talk31\r\n<NPC=2108,PART=1>\r\nThirty-one.\r\n#npc4321talk99\r\n<NPC=4321,PART=1>\r\nNinety-nine.\r\n#other\r\n")}
	f, app, screen := secondCampaignFixtureFiles(t, false, text)
	f.Campaign = resolved(Campaign{}, errors.New("read scenario/scenario.reg: file does not exist"))
	f.NPCFaces = map[int32]data.NPCFace{}
	for _, n := range npcs {
		f.NPCFaces[n] = data.NPCFace{}
	}
	return f, app, screen
}

const innProbeFixture = `[[inn]]
topic  = 99
npc    = 4321
kind   = 0
town   = 2
stages = [30]

[[inn]]
topic = 39
npc   = 2110
off   = true
`

// A second-game mod loads through SetModTowns without a scenario: the inn
// lists and opens the added row and drops the one switched off.
func TestSecondGameModLoadsWithoutAScenario(t *testing.T) {
	f, app, screen := secondModFront(t, 4321)
	dir := t.TempDir()
	writeInnMod(t, dir, "probe", innProbeFixture)
	if _, err := f.SetModTowns(runTownModsFor(t, "rom2-en", dir, "probe").Towns); err != nil {
		t.Fatal(err)
	}
	if f.Campaign.Err() == nil || f.Campaign.Value().Towns.catalog.OfferTable != town.InnTable {
		t.Fatalf("campaign after the layer: %v", f.Campaign.Err())
	}
	c := innAt(2, 30, nil)
	f.Town.second = c
	app.SetTown(screen)
	screen.Choose(0)
	want := []ui.TownRow{{Text: "Sleep", Choosable: true}, {Text: "TALK 22", Choosable: true}, {Text: "TALK 2108", Choosable: true}, {Text: "TALK 4321", Choosable: true}, {Text: "EXIT", Choosable: true}}
	if c.room != secondTownInn || !reflect.DeepEqual(screen.Rows(), want) {
		t.Fatal("inn rows", screen.Rows())
	}
	screen.Choose(3)
	if body, ok := screen.dialogueBody(); !ok || !strings.Contains(body, "Ninety-nine.") {
		t.Fatalf("TALK 4321 shows %q", body)
	}
}

// A second-game row naming a missing NPC record, talk section or mission
// is refused at its line, as a tavern row is.
func TestSecondGameModRefusesMissingReferences(t *testing.T) {
	t.Run("missing voice in a named talk", func(t *testing.T) {
		f, _, _ := secondModFront(t, 4321)
		dir := t.TempDir()
		writeInnMod(t, dir, "m", "[[inn]]\ntopic = 99\nnpc = 4321\ntown = 2\nstages = [30]\ntalk = \"ford\"\n")
		writeFileAll(t, filepath.Join(dir, "m", mod.ModDialogs, "ford.toml"), []byte("[[node]]\nid = 1\nen = \"Hello\"\nvoice = \"sfx/voice/missing.wav\"\n"))
		_, err := f.SetModTowns(runTownModsFor(t, "rom2-en", dir, "m").Towns)
		if err == nil || !strings.Contains(err.Error(), "dialogs/ford.toml:1:") || !strings.Contains(err.Error(), "sfx/voice/missing.wav") {
			t.Fatalf("missing voice: %v", err)
		}
	})
	for _, c := range []struct{ name, towns, want string }{
		{"no npc record", "[[inn]]\ntopic = 99\nnpc = 4322\ntown = 2\nstages = [30]\n",
			`mod "m": data/towns.toml:1: inn row topic 99 npc 4322: npc 4322 is not a record of the install's NPC table`},
		{"no talk text", "[[inn]]\ntopic = 98\nnpc = 4321\ntown = 2\nstages = [30]\n",
			`mod "m": data/towns.toml:1: inn row topic 98 npc 4321: its talk text section npc4321talk98 of main/text/town.txt is neither in the install nor served by a loaded mod`},
		{"no mission", "\n[[inn]]\ntopic = 999\nnpc = 4321\nkind = 3\n",
			`mod "m": data/towns.toml:2: inn row topic 999 npc 4321: mission 999 is not a mission record of the world map`},
		{"changed row without its talk", "[[inn]]\ntopic = 39\nnpc = 2110\nstages = [40]\n",
			"inn row topic 39 npc 2110: its talk text section npc2110talk39 of main/text/town.txt is neither"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, _, _ := secondModFront(t, 4321, 2110)
			dir := t.TempDir()
			writeInnMod(t, dir, "m", c.towns)
			if _, err := f.SetModTowns(runTownModsFor(t, "rom2-en", dir, "m").Towns); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%v, want %q", err, c.want)
			}
		})
	}
}

func TestInnPageRowsReadsOneOfferRowShape(t *testing.T) {
	p := secondInnProfile()
	options := []innOffer{{kind: 3, topic: 30, npc: 22}, {kind: 0, topic: 0, npc: 207}}
	hires := []innOffer{{kind: 1, npc: 1}, {kind: 1, npc: 2, high: true}}
	seats, nhires := innSeats(p, nil, options, hires)
	hired := func(npc int) bool { return npc == 2 }
	pressed := 0
	offers := append(innSeatOfferRows(p, seats, nhires, hired), innOfferRow{
		caption: "Carry the parcel (68,100)",
		index:   0,
		apply: func(*townScreen) ui.TownAction {
			pressed++
			return ui.TownAction{Msg: "applied"}
		},
	})
	rows := innPageRows(p, "Sleep", offers, true)
	want := []ui.TownRow{
		{Text: "Sleep", Choosable: true},
		{Text: "HIRE 1", Choosable: true},
		{Text: "FIRE 2", Choosable: true},
		{Text: "TALK 22", Choosable: true},
		{Text: "TALK 207", Choosable: true},
		{Text: "Carry the parcel (68,100)", Choosable: true},
		{Text: secondInnExit, Choosable: true},
	}
	if got := innRowTexts(rows); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows = %+v, want %+v", got, want)
	}
	if rows[0].seat != nil || rows[1].seat == nil || rows[4].seat == nil || rows[5].seat != nil || rows[6].seat != nil {
		t.Fatalf("seat binding mismatch across sources")
	}
	var screen townScreen
	if act := screen.innAct(rows, 5); act.Msg != "applied" || pressed != 1 {
		t.Fatalf("innAct(5) = %+v pressed=%d", act, pressed)
	}
	if act := screen.innAct(rows, -1); !reflect.DeepEqual(act, ui.TownAction{}) || pressed != 1 {
		t.Fatalf("out-of-range innAct = %+v pressed=%d", act, pressed)
	}
	if screen.innMapChoiceRows() != nil {
		t.Fatalf("innMapChoiceRows without a visit returned rows")
	}
	ctrl, ok := innControl(p, nil, seats, 0, len(seats)+1+1, "exit", 0)
	if !ok || ctrl.Door != len(rows)-1 {
		t.Fatalf("exit control = %+v ok=%v, want door %d", ctrl, ok, len(rows)-1)
	}
	first := firstInnProfile()
	firstSeats, firstHires := innSeats(first, nil, nil, hires)
	firstRows := innPageRows(first, "Sleep", innSeatOfferRows(first, firstSeats, firstHires, hired), true)
	if len(firstRows) != 1 || firstRows[0].Choosable || firstRows[0].Text != first.rows.quiet {
		t.Fatalf("first game quiet rows = %+v", firstRows)
	}
	if act := screen.innAct(firstRows, 0); !reflect.DeepEqual(act, ui.TownAction{}) {
		t.Fatalf("non-choosable quiet row acted: %+v", act)
	}
}
