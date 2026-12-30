package game

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/words"
)

const schoolPageScript = `ui.entry("school", "Lessons", lessons)
def lessons(v):
    return ui.window("Lessons", ui.text("Soon"))
`

// Each case names the warning of either game, none where the game does what
// the mod states.
func TestIdleKeysAreSaidOnce(t *testing.T) {
	const mission = "[[mission]]\nkind = \"replace\"\nkey = \"mill\"\nnumber = 20\nmap = \"maps/mill.almx\"\n"
	for _, c := range []struct {
		name, missions, towns string
		school                bool
		first, second         string
	}{
		{name: "page of the school", school: true,
			second: `mod "practice": main.star:1: ui.entry("school") of lessons: this game has no school`},
		{name: "figure of a tavern talk", towns: "[[tavern]]\ntown = 1\nchapter = 30\nnpc = 22\nmission = 31\nspeaker = 20001\n"},
		{name: "figure of an inn talk", towns: "[[inn]]\ntopic = 31\nnpc = 2108\nspeaker = 20001\n[[inn]]\ntopic = 39\nnpc = 2110\nspeaker = 20002\n",
			second: `mod "m": data/towns.toml:4: [[inn]] row topic 31 npc 2108: speaker = 20001: its figure "HeroMage" is not used`},
		{name: "report in the tavern", missions: mission + "report = \"debrief\"\nreport-place = \"tavern\"\n",
			second: `mod "m": data/missions.toml:7: mission 20: report-place = "tavern": no town of this game has that room, and the report never plays; use "inn" or`},
		{name: "report in the inn", missions: mission + "report = \"debrief\"\nreport-place = \"inn\"\n",
			first: `mod "m": data/missions.toml:7: mission 20: report-place = "inn": no town of this game has that room, and the report never plays; use "tavern" or`},
		{name: "way into a mission", missions: mission + "briefing-screen = \"none\"\npassage = \"map\"\nroad-from = 10\n",
			second: `mod "m": data/missions.toml:7: mission 20: passage, road-from: in this game a mission opens with no road`},
		{name: "scroll before a mission", missions: mission + "briefing-screen = \"scroll\"\n",
			second: `mod "m": data/missions.toml:6: mission 20: briefing-screen: in this game a mission opens with no road`},
		{name: "no way asked for", missions: mission + "report = \"debrief\"\npassage = \"none\"\nbriefing-screen = \"none\"\n"},
	} {
		for id, want := range map[string]string{base.ROM1EN: c.first, base.ROM2EN: c.second} {
			if id == base.ROM1EN && strings.HasPrefix(c.towns, "[[inn]]") {
				continue // the first game refuses the table
			}
			t.Run(c.name+" "+id, func(t *testing.T) {
				profile, ok := base.Find(id)
				if !ok {
					t.Fatal("no profile")
				}
				missions, err := mod.ParseMissions("m", mod.MissionsFile, []byte(c.missions), nil, "en")
				if err != nil {
					t.Fatal(err)
				}
				_, offers, err := mod.ParseTowns("m", mod.TownsFile, []byte(c.towns))
				if err != nil {
					t.Fatal(err)
				}
				book := *townBookOf(profile)
				catalog := *book.catalog
				catalog.Offers = nil
				for _, r := range offers {
					catalog.Offers = append(catalog.Offers, r.Row)
				}
				book.catalog = &catalog
				var views []modui.Entry
				if c.school {
					views = townPageMod(t, id, schoolPageScript).Views
				}
				f := &FrontEnd{InstallResources: InstallResources{Archives: &Archives{Base: base.Match{Profile: profile}},
					Campaign: resolved(Campaign{Towns: &book}, nil),
					Table: &mapload.Table{NPCCatalog: &data.NPCCatalog{Entries: []data.NPCEntry{
						{ID: 20001, Mod: "m", Figure: "HeroMage"}, {ID: 20002, Mod: "m"}}}}}}
				got := f.idleWarnings(mod.Data{Towns: mod.TownData{Offers: offers}}, missions, views)
				if want == "" {
					if len(got) != 0 {
						t.Fatalf("warnings %q, want none", got.Lines())
					}
					return
				}
				if len(got) != 1 || !strings.HasPrefix(got[0].Error(), want) {
					t.Fatalf("warnings %q, want one %q", got.Lines(), want)
				}
				var r *mod.WordRefusal
				if !errors.As(got[0], &r) {
					t.Fatal("the warning has no words")
				}
				for _, lang := range []string{"en", "ru"} {
					if s := r.WordedBy(words.For(lang), nil); s == r.ID || strings.Contains(s, "%!") {
						t.Errorf("%s words %q", lang, s)
					}
				}
			})
		}
	}

	// The launch's one report holds the warning of a page.
	f, _, _ := secondModFront(t)
	f.Table = secondDollTable()
	report, err := f.SetModData(mod.Data{}, townPageMod(t, base.ROM2EN, schoolPageScript).Views...)
	if err != nil || !slices.ContainsFunc(report.Warnings, func(w string) bool { return strings.Contains(w, "this game has no school") }) {
		t.Fatalf("launch: %v, warnings %q", err, report.Warnings)
	}
}
