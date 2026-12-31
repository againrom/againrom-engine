package game

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// innJoinRow is a [[join]] row of the inn; topic 0 is left out.
func innJoinRow(companion, chapter int, building string, topic int) string {
	row := fmt.Sprintf("[[join]]\nkey = \"asked\"\ncompanion = %d\nchapter = %d\nbuilding = %q\ntalk = 2108\n", companion, chapter, building)
	if topic != 0 {
		row += fmt.Sprintf("topic = %d\n", topic)
	}
	return row
}

// innCancelRow is a [[join]] row that cancels the coming of its pair.
func innCancelRow(companion, chapter int) string {
	return fmt.Sprintf("[[join]]\ncompanion = %d\nchapter = %d\noff = true\n", companion, chapter)
}

// A mod's inn talk brings a campaign companion in place of the campaign's own
// comings, which it cancels: a refusal leaves him out, his take reply brings
// him once, and a cancelled coming changes nothing else of its talk. A row the
// campaign cannot run is refused at its file and line.
func TestInnTalkBringsACompanionInPlaceOfHisOwnComings(t *testing.T) {
	const asks = "[[inn]]\ntopic = 48\nnpc = 2108\ntalk = \"mill\"\n"
	load := func(t *testing.T, companions, towns string) (*FrontEnd, *ui.App, *townScreen, error) {
		t.Helper()
		text := synth.File{Path: "text/town.txt", Data: []byte("#npc2108talk31\r\n<NPC=2108,PART=1>\r\nThirty-one.\r\n#other\r\n")}
		f, app, screen := secondCampaignFixtureFiles(t, false, text, identityNames())
		f.Campaign = resolved(Campaign{}, errors.New("read scenario/scenario.reg: file does not exist"))
		f.NPCFaces = map[int32]data.NPCFace{2108: {}}
		f.Table = identityTable()
		f.Carried = []mapload.PartyMember{identityHero()}
		dir := t.TempDir()
		writeInnMod(t, dir, "m", towns)
		writeFileAll(t, filepath.Join(dir, "m", "dialogs", "mill.toml"),
			[]byte("[[node]]\nid = 1\nen = \"Take him along?\"\n\n[[reply]]\nen = \"Not now.\"\n\n[[reply]]\nen = \"Come with us.\"\ntake = true\n"))
		if companions != "" {
			writeFileAll(t, filepath.Join(dir, "m", filepath.FromSlash(mod.CompanionsFile)), []byte(companions))
			writeFileAll(t, filepath.Join(dir, "m", "main.star"),
				[]byte("def init(game, settings):\n    game.data.add(\"data/companions.toml\")\n    game.data.add(\"data/towns.toml\")\n"))
		}
		res := runTownModsFor(t, "rom2-en", dir, "m")
		err := f.SetModCompanions(res.Companions)
		if err == nil {
			_, err = f.SetModTowns(res.Towns)
		}
		if err == nil {
			err = f.checkInnJoins()
		}
		return f, app, screen, err
	}

	t.Run("asked, refused and taken", func(t *testing.T) {
		f, app, screen, err := load(t, innJoinRow(22, 40, mod.BuildingInn, 48)+innCancelRow(22, 30)+innCancelRow(22, 60), asks)
		if err != nil {
			t.Fatal(err)
		}
		c := innAt(2, 30, map[int]int32{949: 1})
		f.Town.second = c
		app.SetTown(screen)
		screen.composed = newTownSceneState(nil)
		party := func(when string, want ...int) {
			t.Helper()
			if got := carriedIdentities(f.Carried, f.Table); !slices.Equal(got, want) || len(f.Carried) != len(want) {
				t.Fatalf("%s: %d members, identities %v, want %v", when, len(f.Carried), got, want)
			}
		}
		visit := func(stage int32) {
			c.bank[768] = stage
			screen.campaignTown().setRoom("inn")
			screen.enterSeats()
		}
		talk := func(npc string) {
			t.Helper()
			i := slices.IndexFunc(screen.Rows(), func(r ui.TownRow) bool { return r.Text == "TALK "+npc })
			if i < 0 {
				t.Fatalf("no talk of %s in %v", npc, screen.Rows())
			}
			screen.Choose(i)
		}
		ask := func(reply int) {
			t.Helper()
			talk("2108")
			if got := screen.view().Page.Replies; !slices.Equal(got, []string{"Not now.", "Come with us."}) {
				t.Fatalf("the talk offers %q", got)
			}
			screen.ChooseTownReply(reply)
			if screen.campaignTown().talking() {
				t.Fatalf("reply %d left the talk open", reply)
			}
		}
		// The stage-30 talk has no section here: it says its fixed line and ends.
		visit(30)
		talk("22")
		innRecordClose(screen)
		hire, _ := bankHires.row(2)
		if party("after the cancelled talk", 21); !c.has(secondMission(30)) || c.bank[hire.availability] != 1 {
			t.Fatalf("the cancelled coming took mission 30 or the second hire: %v", c.available)
		}
		visit(40)
		party("at the cancelled entry of stage 40", 21)
		ask(1)
		party("after the refusal", 21)
		visit(60)
		party("at the cancelled entry of stage 60", 21)
		visit(40)
		ask(2)
		party("after the reply that takes him", 21, 22)
		ask(2)
		visit(40)
		party("after a second talk", 21, 22)
		for mission, want := range map[int][]int{30: {21}, 40: {21, 22}, 50: {21, 22, 23}} {
			if got := carriedIdentities(MissionPartyAt(&Definitions{Table: f.Table}, false, mission), f.Table); !slices.Equal(got, want) {
				t.Errorf("mission %d alone starts with %v, want %v", mission, got, want)
			}
		}
		if at, ok := f.townInstall().joins().meeting(22, 20); !ok || at.Chapter != 40 || at.Talker != 2108 {
			t.Errorf("companion 22 is met %+v, %t", at, ok)
		}
	})

	t.Run("every coming cancelled", func(t *testing.T) {
		f, _, _, err := load(t, innCancelRow(22, 30)+innCancelRow(22, 40)+innCancelRow(22, 60)+innCancelRow(23, 50), "# No rows.\n")
		if err != nil {
			t.Fatal(err)
		}
		if got := carriedIdentities(MissionPartyAt(&Definitions{Table: f.Table}, false, 110), f.Table); !slices.Equal(got, []int{21}) {
			t.Errorf("mission 110 alone starts with %v, want the hero", got)
		}
		joins := f.townInstall().joins()
		if hero, companions := joins.heroCompanions(); hero != 21 || !slices.Equal(companions, []int{22, 23}) {
			t.Errorf("the campaign's companions are %d and %v", hero, companions)
		}
		if got := joins.byServerID(); !maps.Equal(got, map[int32]int32{10220: 22, 10230: 23}) {
			t.Errorf("the companions' records read %v", got)
		}
		if at, ok := joins.meeting(22, 20); ok || !joins.holds(22) {
			t.Errorf("companion 22 is met %+v", at)
		}
		f.Town.second = innAt(2, 50, map[int]int32{773: 23})
		if f.leftLocation(f.townInstall(), true); len(f.Carried) != 1 {
			t.Errorf("the cancelled departure left %d members", len(f.Carried))
		}
	})

	for _, c := range []struct{ name, companions, towns, want string }{
		{"companion", innJoinRow(24, 40, mod.BuildingInn, 48), asks, "companion 24 is not a companion of this campaign; it has [22 23]"},
		{"stage", innJoinRow(22, 45, mod.BuildingInn, 48), asks, "chapter 45 is not a stage of this campaign; its stages are 10 to 110 by 10"},
		{"topic", innJoinRow(22, 40, mod.BuildingInn, 0), asks, "[[join]] has no topic"},
		{"tavern", innJoinRow(22, 40, mod.BuildingTavern, 0), asks, `write building = "inn" with talk and topic`},
		{"talk", innJoinRow(22, 40, mod.BuildingInn, 99), "# No rows.\n", "the inn of chapter 40 has no talk of record 2108 on topic 99"},
		{"talk of another stage", innJoinRow(22, 50, mod.BuildingInn, 48), asks, "the inn of chapter 50 has no talk of record 2108 on topic 48"},
	} {
		if _, _, _, err := load(t, c.companions, c.towns); err == nil || !strings.Contains(err.Error(), `mod "m": data/companions.toml:1: `) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	for _, c := range []struct{ name, companions, towns, want string }{
		{"no such coming", innCancelRow(22, 50), asks, "companion 22 of chapter 50 is switched off, but no layer holds it"},
		{"row switched off", innJoinRow(22, 40, mod.BuildingInn, 48), "[[inn]]\ntopic = 48\nnpc = 2108\noff = true\n",
			`inn row topic 48 npc 2108 is switched off, but mod "m" (data/companions.toml line 1) makes companion 22 join on this talk in chapter 40`},
		{"nothing to take", "", asks, "takes a mission, and the row gives none"},
	} {
		if _, _, _, err := load(t, c.companions, c.towns); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	first := joinOf(30, 22, 22)
	first.Topic = 30
	first.SetField("topic")
	if err := joinFixtureFront(t).SetModCompanions(mod.CompanionData{Joins: []mod.CompanionJoin{first}}); err == nil || !strings.Contains(err.Error(), "leave topic out") {
		t.Errorf("a topic in the first game: %v", err)
	}
	first.Building = mod.BuildingInn
	if err := joinFixtureFront(t).SetModCompanions(mod.CompanionData{Joins: []mod.CompanionJoin{first}}); err == nil || !strings.Contains(err.Error(), `write building = "tavern"`) {
		t.Errorf("the inn in the first game: %v", err)
	}
}
