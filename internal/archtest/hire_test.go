package archtest

import (
	"os"
	"strings"
	"testing"
)

// TestCheckHireNamesEveryShape drives the scan with one synthetic source per
// shape and its admitted twin.
func TestCheckHireNamesEveryShape(t *testing.T) {
	cases := []struct {
		name, file, src, want string
	}{
		{"a bank hire slot index", "pkg/game/a.go",
			"package game\nfunc f(c *secondCampaign, id int) bool { return c.bank[511+id] > 0 }\n", "f indexes a hire slot of the bank"},
		{"a dereferenced bank slot", "pkg/game/a.go",
			"package game\nfunc f(bank *[1024]int32) int32 { return (*bank)[552] }\n", "f indexes a hire slot of the bank"},
		{"a bank slot outside the range", "pkg/game/a.go",
			"package game\nfunc f(c *secondCampaign) int32 { return c.bank[768] + c.bank[510] + c.bank[572] }\n", ""},
		{"a hire slot write", "pkg/game/a.go",
			"package game\nfunc f(c *secondCampaign) { sim.SetScenario(&c.bank, 532, 1) }\n", "f sets a hire slot of the bank"},
		{"another scenario write", "pkg/game/a.go",
			"package game\nfunc f(c *secondCampaign) { sim.SetScenario(&c.bank, 772, 1) }\n", ""},
		{"a hire slot constant", "pkg/game/a.go",
			"package game\nfunc f(c *secondCampaign, id int) int32 { return c.bank[secondHireSelection+id] }\n", "f names the hire slot secondHireSelection"},
		{"the hire rows", "pkg/game/hire.go",
			"package game\nconst secondHireTown = 552\nfunc f(c *secondCampaign) int32 { return c.bank[511] }\n", ""},
		{"a retired producer", "pkg/game/a.go",
			"package game\nfunc buildMercenarySquad() {}\n", "buildMercenarySquad is a retired second hire producer"},
		{"a retired producer in the hire rows", "pkg/game/hire.go",
			"package game\nfunc (c *secondCampaign) hireOrFire(npc int) string { return \"\" }\n", "hireOrFire is a retired second hire producer"},
		{"a hire flag write", "pkg/game/a.go",
			"package game\nfunc (t *Town) hire(typ int) { t.mercHired[typ] = true }\n", "hire writes a first-game hire flag"},
		{"a pool write", "pkg/game/a.go",
			"package game\nfunc (s *townState) after(typ int) { s.mercPool[typ]++ }\n", "after writes a first-game hire pool"},
		{"whole lists put back", "pkg/game/a.go",
			"package game\nfunc back(t, e *Town) { t.mercPool, t.mercHired = e.mercPool, e.mercHired }\n", "back writes a first-game hire flag"},
		{"a new town's stock", "pkg/game/town.go",
			"package game\nfunc newTownState() (s townState) { s.mercPool[1] = 4; return s }\n", ""},
		{"a second walk at a mission's end", "pkg/game/a.go",
			"package game\nfunc (t *Town) mercenaryBoundary(live [16]int) {}\n", "mercenaryBoundary is a retired second walk"},
		{"a game's hire profile", "pkg/game/a.go",
			"package game\nvar p = &bankHires\n", "package scope names a game's hire profile bankHires"},
		{"the game's files", "pkg/game/gamefiles.go",
			"package game\nvar p = &tavernHires\n", ""},
		{"a hire flag address", "pkg/game/a.go",
			"package game\nfunc (t *Town) hire(typ int) *bool { return &t.mercHired[typ] }\n", "hire takes a first-game hire flag's address"},
		{"the travel restore", "pkg/game/towntravel.go",
			"package game\nfunc (t *Town) restoreTowns() { t.mercHired[1] = true }\n", ""},
		{"the squad deal", "pkg/game/tavern.go",
			"package game\nfunc (t *Town) squadDeal(typ int) hireDeal { var d hireDeal; d.held = &t.mercHired[typ]; return d }\n", "squadDeal takes a first-game hire flag's address"},
		{"a hire row", "pkg/game/tavern.go",
			"package game\nfunc f() hireRow { return hireRow{identity: 101} }\n", "f makes a hire row"},
		{"a hire row of the mods' layer", "pkg/game/modhires.go",
			"package game\nfunc f() hireRow { return hireRow{identity: 101} }\n", ""},
		{"a hire number against the last", "pkg/game/a.go",
			"package game\nfunc f(p mapload.PartyMember) bool { return int(p.TavernType()) > 15 }\n", "f holds a hire number against a game's last one"},
		{"a hire number against the last, turned", "pkg/mapload/a.go",
			"package mapload\nfunc f(p PartyMember) bool { return 20 >= p.CampaignHire }\n", "f holds a hire number against a game's last one"},
		{"whose number it is", "pkg/mapload/membership.go",
			"package mapload\nfunc f(p PartyMember) bool { return p.CampaignHire <= 20 }\n", ""},
		{"a second way to a character's row", "pkg/game/tavern.go",
			"package game\nfunc f() { mapload.CharacterRow(nil, s, nil, true) }\n", "f finds a character's row"},
		{"a hire flag read", "pkg/game/a.go",
			"package game\nfunc (t *Town) hired(typ int) bool { return t.mercHired[typ] }\n", ""},
		{"a hire spec", "pkg/game/a.go",
			"package game\nvar s = mapload.CampaignActorSpec{Identity: 1, Hire: true}\n", "package scope sets Hire of a campaign actor spec"},
		{"a mercenary spec", "pkg/game/a.go",
			"package game\nfunc f() { _ = mapload.CampaignActorSpec{MercenaryType: 3} }\n", "f sets MercenaryType of a campaign actor spec"},
		{"a hire spec field", "pkg/game/a.go",
			"package game\nfunc f(s mapload.CampaignActorSpec) { s.Hire = true }\n", "f sets Hire of a campaign actor spec"},
		{"a character spec", "pkg/mapload/joined.go",
			"package mapload\nfunc f() { _ = CampaignActorSpec{Profile: CampaignActorProfile{PlayerCharacter: true}} }\n", ""},
		{"a second transaction method", "pkg/game/hire.go",
			"package game\nfunc (d hireDeal) refund() {}\n", "hireDeal.refund is a second hire transaction"},
		{"the transaction elsewhere", "pkg/game/a.go",
			"package game\nfunc (d *hireDeal) run() {}\n", "hireDeal.run is a second hire transaction"},
		{"the transaction", "pkg/game/hire.go",
			"package game\nfunc (d hireDeal) run() (string, bool, []string) { return \"\", false, nil }\n", ""},
		{"a test", "pkg/game/a_test.go",
			"package game\nfunc f(c *secondCampaign) { c.bank[512] = 1 }\n", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, v := range CheckHire(map[string]string{tc.file: tc.src}) {
				got = append(got, v.Reason)
			}
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("CheckHire = %v, want none", got)
				}
				return
			}
			if len(got) == 0 || !strings.Contains(strings.Join(got, "\n"), tc.want) {
				t.Fatalf("CheckHire = %v, want one naming %q", got, tc.want)
			}
		})
	}
}

// TestHireHasOneProducerAndOneTransaction is the live-tree half, with the one
// walk at a mission's end.
func TestHireHasOneProducerAndOneTransaction(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := LoadDrawnTextSources(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"func hireMembers(", "func (d hireDeal) run(", "func (p *hireProfile) endMission("} {
		if !strings.Contains(files[hireFile], want) {
			t.Fatalf("%s holds no %q; the scan guards nothing", hireFile, want)
		}
	}
	for _, v := range CheckHire(files) {
		t.Errorf("%s: %s", v.From, v.Reason)
	}
}
