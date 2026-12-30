package game

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
)

func TestReleaseSecondKaargMod(t *testing.T) {
	plain, _, _, _ := secondTownTwo(t)
	save := func() []byte {
		t.Helper()
		s, _, err := plain.Snapshot(false)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := plain.ExportCurrentSave(s, "Port")
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	current := save()
	plain.Town.camp = Campaign{}
	if !bytes.Equal(current, save()) {
		t.Fatal("the installed campaign changed the plain town save")
	}

	dir := filepath.Join(t.TempDir(), "kaarg")
	if err := os.CopyFS(dir, os.DirFS("../../docs/mods/examples/kaarg")); err != nil {
		t.Fatal(err)
	}
	writeFileAll(t, filepath.Join(dir, "maps", "jetty.alm"), secondMissionMap(128, 128))
	writeFileAll(t, filepath.Join(dir, "data", "missions.toml"), []byte(`[[mission]]
kind = "campaign"
key = "jetty"
number = 33
map = "maps/jetty.alm"
map-point = { point = [300, 300], rect = [290, 290, 20, 20] }
Payment = 37
`))
	path := filepath.Join(dir, "data", "towns.toml")
	rows, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	writeFileAll(t, path, append(rows, `
[[inn]]
topic = 31
npc = 2108
off = true

[[inn]]
topic = 33
npc = 2108
kind = 3
town = 2
stages = [30]
talk = "jetty"
when = [{ companion = "npc22", in = "met" }]
`...))
	writeFileAll(t, filepath.Join(dir, "dialogs", "jetty.toml"), []byte(`[[node]]
id = 1
en = "Guard the jetty."
ru = "Охраняйте пристань."
`))
	prepare := func(f *FrontEnd) {
		t.Helper()
		if _, err := launchModsOn(t, f, dir, f.Archives.BaseID()); err != nil {
			t.Fatal(err)
		}
	}
	f := secondGameFront(t)
	prepare(f)
	_, app, screen, _ := secondTownTwoOf(t, f)
	card := func(f *FrontEnd) {
		t.Helper()
		name, brief := "Lantern Port", "A lamp burns for every ship still at sea."
		if f.Archives.BaseID() == "rom2-ru" {
			name, brief = "Порт Огней", "На берегу горит фонарь за каждый корабль в море."
		}
		got, text := f.worldMapAssets().worldMapRecordText(&f.InstallResources, "2", 2)
		if got != EncodeModLines(name, f.textSelector()) || text != EncodeModLines(brief, f.textSelector()) {
			t.Fatalf("map: %q, %q", got, text)
		}
	}
	card(f)
	secondLaterChoose(t, app, "TAVERN")
	screen.TownSquareActive(true)
	check := func(joined bool) {
		t.Helper()
		rows := secondInnRows(screen)
		for _, talk := range []string{"TALK 2110", "TALK 2108"} {
			if slices.Contains(rows, talk) != joined {
				t.Fatalf("joined %v: %s in %v", joined, talk, rows)
			}
		}
	}
	check(false)
	secondPageTalk(t, f, app, "TALK 22")
	check(true)
	secondPageTalk(t, f, app, "TALK 2110")
	secondLaterChoose(t, app, "TALK 2108")
	if !bytes.Contains(f.Town.talk.payload, []byte(": 37")) {
		t.Fatalf("offer: %q", f.Town.talk.payload)
	}
	secondInnNotice(t, app)
	if !f.Town.second.has(secondMission(33)) {
		t.Fatal("the talk did not open the jetty")
	}
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	raw := secondTownNamedSave(t, f, app, out, "Port")
	actions := townLeaf(t, raw, sav.NativeActionsPath)
	if len(actions) == 0 || f.Town.Chapter() != 0 || bytes.Contains(actions, []byte(`"OfferLabels"`)) {
		t.Fatalf("bank town actions before load: %.300q", actions)
	}
	cold, loaded := secondTownCold(t, out, secondSaveFile(t, out, "Port"), prepare)
	again := secondTownNamedSave(t, cold, loaded, t.TempDir(), "Port")
	if got := townLeaf(t, again, sav.NativeActionsPath); cold.Town.Chapter() != 0 || !bytes.Equal(got, actions) {
		t.Fatalf("bank town actions after load: %.300q, want %.300q", got, actions)
	}
	card(cold)
	if !cold.Town.second.has(secondMission(33)) || cold.Town.campaignPayment(33) != 37 || !slices.Contains(secondCarriedIdentities(cold), 22) {
		t.Fatal("cold load lost the mission, payment or companion")
	}
	before := cold.Town.Gold()
	for pass := 1; pass <= 2; pass++ {
		c := cold.Town.second
		c.current = secondMission(33)
		w := secondGameScriptWorld(t, nil, nil)
		w.SetROM2ScenarioState(c.bank)
		if line := bankComplete(cold, winInput{n: 33, w: w}, &winState{}); line != "" || cold.Town.Gold() != before+37 {
			t.Fatalf("win %d: %s, gained %d", pass, line, cold.Town.Gold()-before)
		}
	}
}
