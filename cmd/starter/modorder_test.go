package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	basepkg "againrom/pkg/base"
	"againrom/pkg/launch"
	"againrom/pkg/mod"
)

// servedBases are the profiles the starter serves, in the order baseRig lists
// them.
var servedBases = []string{basepkg.ROM1EN, basepkg.ROM1RU, basepkg.ROM2EN, basepkg.ROM2RU}

// baseRig is a rig whose settings list one exact install of each served
// profile, keyed by its id, with rom1-en selected, the enabled list and the
// mods written into the mods folder beside the starter.
func baseRig(t *testing.T, enabled []string, mods map[string]string) *rig {
	t.Helper()
	r := newRig(t, "")
	var ini strings.Builder
	ini.WriteString("[starter]\nlast-base = " + basepkg.ROM1EN + "\n[bases]\n")
	for _, id := range servedBases {
		root := filepath.Join(r.dir, id)
		r.fakes.validRoots[root] = profileInfo(id, true)
		fmt.Fprintf(&ini, "%s = %s\n", id, root)
	}
	fmt.Fprintf(&ini, "[mods]\nenabled = %s\n", strings.Join(enabled, ","))
	if err := os.WriteFile(r.ini, []byte(ini.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	for id, m := range mods {
		writeModFolder(t, filepath.Join(r.dir, "mods"), id, m)
	}
	return r
}

// manifest is a usable mod.toml of id with the extra lines.
func manifest(id string, lines ...string) string {
	return "id = \"" + id + "\"\ntitle = \"T " + id + "\"\nversion = \"1.0\"\n" + strings.Join(lines, "\n") + "\n"
}

// selectBase selects the folder of profile id and shows the mods of its game.
func selectBase(t *testing.T, a *app, id string) {
	t.Helper()
	for i, b := range a.s.Bases {
		if b.Key == id {
			a.apply(action{aSelectBase, i})
			a.showGames(viewMods)
			return
		}
	}
	t.Fatalf("no base %s", id)
}

// rowsByID are the mod rows by mod id.
func rowsByID(a *app) map[string]modRow {
	out := map[string]modRow{}
	for _, r := range a.modRows() {
		out[r.id] = r
	}
	return out
}

// enabledIDs are the ids of the enabled rows in list order.
func enabledIDs(a *app) []string {
	var out []string
	for _, r := range a.modRows() {
		if r.enabled {
			out = append(out, r.id)
		}
	}
	return out
}

// orderOf is mod.Order's load order of the enabled mods of the folder on base,
// read by the game's own reader.
func orderOf(t *testing.T, dir string, enabled []string, base string) []string {
	t.Helper()
	entries, err := mod.Resolve(dir, enabled)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range mod.Order(entries, base).Mods {
		out = append(out, e.Manifest.ID)
	}
	return out
}

func TestStarterKeepsEachGamesModulesAcrossWindows(t *testing.T) {
	r := baseRig(t, []string{"first", "second"}, map[string]string{
		"first":  manifest("first", `applies-to = ["rom1"]`),
		"second": manifest("second", `applies-to = ["rom2"]`),
	})
	path := filepath.Join(r.dir, "mods", "first", "settings.toml")
	if err := os.WriteFile(path, []byte(panelSettings), 0o644); err != nil {
		t.Fatal(err)
	}
	older := panel(r.app())
	typeInto(t, older, fSetting0, "120")
	check := func(game, want string) {
		t.Helper()
		if got := launch.StarterGameMods(r.dir, game).Active(); !reflect.DeepEqual(got, []string{want}) {
			t.Fatalf("editor sees %v for %s, want %s\n%s", got, game, want, iniText(t, r))
		}
	}
	check("rom1", "first")
	check("rom2", "second")
	a := r.app()
	for game, want := range []string{"first", "second"} {
		if got := a.s.Mods[game].On; !reflect.DeepEqual(got, []string{want}) {
			t.Fatalf("game %d reopened with %v, want %s", game, got, want)
		}
	}
	selectBase(t, a, basepkg.ROM2EN)
	check("rom2", "second")
	first, _, _ := strings.Cut(panelSettings, "[cloaks]")
	if err := os.WriteFile(path, []byte(strings.Replace(first, "skill_cap", "other", 1)+panelSettings), 0o644); err != nil {
		t.Fatal(err)
	}
	older.setFocused(true)
	older.enter()
	older.s.toggleMod(0, "added")
	older.keep()
	check("rom2", "second")
	b := r.app()
	if v, _ := b.s.modValue("first", "skill_cap"); v != "120" {
		t.Fatalf("the draft moved to another setting: %+v", b.s.ModSettings)
	}
	if _, ok := b.s.modValue("first", "other"); ok {
		t.Fatal("rescan changed the newly published setting")
	}
	selectBase(t, b, basepkg.ROM1EN)
	if got := launch.StarterGameMods(r.dir, "rom1").Active(); !reflect.DeepEqual(got, []string{"first", "added"}) {
		t.Fatalf("after switching back the editor sees %v", got)
	}
}

// The enabled rows stand in mod.Order's load order on each served base, common
// mods first, whatever order they were ticked in; changing the base changes
// which rows are refused. The list of an older file goes to both games, each
// without the mods made for the other alone.
func TestEnabledModsStandInTheGamesLoadOrderOnEveryBase(t *testing.T) {
	mods := map[string]string{
		"a-addon":  manifest("a-addon", `requires = ["b-core>=1.0"]`),
		"b-core":   manifest("b-core"),
		"c-first":  manifest("c-first", `applies-to = ["rom1"]`),
		"d-second": manifest("d-second", `applies-to = ["rom2-en", "rom2-ru"]`),
		"e-ru":     manifest("e-ru", `applies-to = ["rom1-ru", "rom2-ru"]`, `load-after = ["c-first", "d-second"]`),
		"f-late":   manifest("f-late", `load-after = ["c-first"]`),
		"g-spare":  manifest("g-spare", `applies-to = ["rom2-en"]`),
	}
	ticked := []string{"f-late", "e-ru", "d-second", "c-first", "b-core", "a-addon"}
	r := baseRig(t, ticked, mods)
	a := r.app()
	want := [][]string{{"b-core", "a-addon", "c-first", "f-late", "e-ru"}, {"b-core", "a-addon", "f-late", "d-second", "e-ru"}}
	refused := map[string][]string{
		basepkg.ROM1EN: {"e-ru"},
		basepkg.ROM1RU: nil,
		basepkg.ROM2EN: {"e-ru"},
		basepkg.ROM2RU: {"g-spare"},
	}
	for _, id := range servedBases {
		selectBase(t, a, id)
		if got := enabledIDs(a); !reflect.DeepEqual(got, want[a.tab]) || !reflect.DeepEqual(got, orderOf(t, filepath.Join(r.dir, "mods"), a.s.Mods[a.tab].On, id)) {
			t.Errorf("%s: enabled rows %v, want %v (mod.Order)", id, got, want[a.tab])
		}
		rows := a.modRows()
		if last := rows[len(rows)-1]; a.tab == 0 && len(rows) != 5 || a.tab == 1 && (last.id != "g-spare" || last.enabled || last.order != 0) {
			t.Errorf("%s: the mod that is not enabled does not follow: %+v", id, last)
		}
		var bad []string
		for i, row := range rows {
			if row.enabled && row.order != i+1 {
				t.Errorf("%s: row %d is numbered %d", id, i, row.order)
			}
			if row.refusal != "" {
				bad = append(bad, row.id)
				if want := a.t(cRefusedBase, id); row.refusal != want {
					t.Errorf("%s: row %s refusal %q, want %q", id, row.id, row.refusal, want)
				}
			}
		}
		if !reflect.DeepEqual(bad, refused[id]) {
			t.Errorf("%s: refused rows %v, want %v", id, bad, refused[id])
		}
	}
}

// Each refusal marks a title and gives the reason in the details. Play names
// the first refused module. A disabled module can also fail to fit the base.
func TestEveryRefusalStandsOnTheRowOfItsMod(t *testing.T) {
	mods := map[string]string{
		"api3":     manifest("api3", "api = 3"),
		"clash":    manifest("clash", `conflicts = ["core"]`),
		"core":     manifest("core"),
		"loop-a":   manifest("loop-a", `load-after = ["loop-b"]`),
		"loop-b":   manifest("loop-b", `load-after = ["loop-a"]`),
		"needy":    manifest("needy", `requires = ["ghost"]`),
		"old":      manifest("old", `requires = ["core>=2"]`),
		"ru-only":  manifest("ru-only", `applies-to = ["rom1-ru"]`),
		"spare":    manifest("spare"),
		"spare-ru": manifest("spare-ru", `applies-to = ["rom1-ru"]`),
	}
	r := baseRig(t, []string{"api3", "clash", "core", "loop-a", "loop-b", "needy", "old", "ru-only"}, mods)
	a := r.app()
	want := map[string]string{
		"api3":     caption("en", cRefusedAPI, 3, mod.SupportedAPI),
		"clash":    caption("en", cRefusedConflict, "core"),
		"core":     "",
		"loop-a":   caption("en", cRefusedCycle, "loop-b"),
		"loop-b":   caption("en", cRefusedCycle, "loop-a"),
		"needy":    caption("en", cRefusedMissing, "ghost"),
		"old":      caption("en", cRefusedVersion, "core>=2", "1.0"),
		"ru-only":  caption("en", cRefusedBase, basepkg.ROM1EN),
		"spare":    "",
		"spare-ru": caption("en", cRefusedBase, basepkg.ROM1EN),
	}
	rows := rowsByID(a)
	for id, w := range want {
		if got := rows[id].refusal; got != w {
			t.Errorf("row %s refusal %q, want %q", id, got, w)
		}
	}
	if rows["spare-ru"].enabled || rows["spare-ru"].problem != "" {
		t.Errorf("the mod that is not enabled: %+v", rows["spare-ru"])
	}
	looks := map[string]look{}
	for a.wheel(-50); ; a.wheel(3) {
		for _, it := range a.layout() {
			looks[it.text] = it.word.look
		}
		if !a.list.moves(1) {
			break
		}
	}
	if looks["T core"] != lookInk || looks["T clash"] != lookAlarm {
		t.Errorf("the accepted row looks %v, the refused row %v", looks["T core"], looks["T clash"])
	}
	a.wheel(-50)
	for _, it := range a.layout() {
		if it.act.kind == aShowMod && it.text == "T clash" {
			do(t, a, it.act)
			break
		}
	}
	if !slices.ContainsFunc(a.layout(), func(it item) bool {
		return it.text == want["clash"] && it.word.look == lookAlarm && frontInk(it).In(modPanel)
	}) {
		t.Errorf("no refusal on the right for clash: %q", texts(a))
	}
	first := enabledIDs(a)[0]
	a.play()
	if len(r.fakes.started) != 0 || !a.statusBad || a.status != caption("en", cCannotPlay, caption("en", cModUnusable, first, want[first])) {
		t.Fatalf("started %v status %q", r.fakes.started, a.status)
	}
	// a refused mod that is not enabled is ticked like any other
	a.apply(action{aToggleMod, len(a.modRows()) - 1})
	if !a.s.modEnabled(0, "spare-ru") {
		t.Fatalf("spare-ru was not ticked: %q", a.status)
	}
	selectBase(t, a, basepkg.ROM1RU)
	rows = rowsByID(a)
	if rows["ru-only"].refusal != "" || rows["spare-ru"].refusal != "" || rows["clash"].refusal != caption("ru", cRefusedConflict, "core") {
		t.Fatalf("on rom1-ru: %+v %+v %+v", rows["ru-only"], rows["spare-ru"], rows["clash"])
	}
}

// A mod that requires an enabled mod which cannot be used (its mod.toml cannot
// be read, or its folder is gone) is refused with the wording of an unusable
// mod, never as one that is not enabled; Play and Check name the unusable mod
// and its own error.
func TestRequirementOnAnEnabledUnusableModIsNotCalledNotEnabled(t *testing.T) {
	for _, tc := range []struct {
		name string
		mods map[string]string
	}{
		{"manifest cannot be read", map[string]string{"good": manifest("good", `requires = ["broken"]`), "broken": "id = \"broken\"\n"}},
		{"folder is missing", map[string]string{"good": manifest("good", `requires = ["broken"]`)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := baseRig(t, []string{"good", "broken"}, tc.mods)
			a := r.app()
			for _, lang := range []struct{ base, code string }{{basepkg.ROM1EN, "en"}, {basepkg.ROM1RU, "ru"}} {
				selectBase(t, a, lang.base)
				rows := rowsByID(a)
				broken := rows["broken"]
				if !broken.enabled || broken.problem == "" {
					t.Fatalf("%s: broken row %+v", lang.code, broken)
				}
				want := caption(lang.code, cRefusedUnusable, "broken")
				if rows["good"].refusal != want || strings.Contains(rows["good"].refusal, caption(lang.code, cRefusedMissing, "broken")) {
					t.Errorf("%s: good refusal %q, want %q", lang.code, rows["good"].refusal, want)
				}
				shown := map[string]look{}
				for _, it := range a.layout() {
					shown[it.text] = it.word.look
				}
				if shown[want] != lookAlarm {
					t.Errorf("%s: the page shows %q", lang.code, texts(a))
				}
				wantErr := caption(lang.code, cModUnusable, "broken", broken.problem)
				a.play()
				if len(r.fakes.started) != 0 || !a.statusBad || a.status != caption(lang.code, cCannotPlay, wantErr) {
					t.Errorf("%s: play status %q, want %q", lang.code, a.status, caption(lang.code, cCannotPlay, wantErr))
				}
				ran := len(r.fakes.ran)
				a.check()
				if len(r.fakes.ran) != ran || !a.statusBad || a.status != caption(lang.code, cCannotCheck, wantErr) {
					t.Errorf("%s: check status %q, want %q", lang.code, a.status, caption(lang.code, cCannotCheck, wantErr))
				}
			}
		})
	}
}

func TestPerGameModsAndSettingsInStarterAndEditorReader(t *testing.T) {
	r := baseRig(t, nil, map[string]string{
		"alpha": manifest("alpha", `applies-to = ["rom1"]`),
		"beta":  manifest("beta", `applies-to = ["rom2"]`),
	})
	for _, id := range []string{"alpha", "beta"} {
		if err := os.WriteFile(filepath.Join(r.dir, "mods", id, "settings.toml"), []byte(panelSettings), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	baseIni := strings.Replace(iniText(t, r), "[mods]\nenabled = \n", "", 1)
	perGame := baseIni + "[mods]\nenabled = beta\nenabled-rom1 = alpha\nplain-rom1 = false\nenabled-rom2 = beta\nplain-rom2 = false\n[mod.alpha]\nskill_cap = 120\n[mod.beta]\nskill_cap = 140\n"
	if err := os.WriteFile(r.ini, []byte(perGame), 0o644); err != nil {
		t.Fatal(err)
	}
	a := r.app()
	wantROM1 := []launch.ModSettingValue{{Mod: "alpha", Key: "skill_cap", Value: "120"}}
	wantROM2 := []launch.ModSettingValue{{Mod: "beta", Key: "skill_cap", Value: "140"}}
	for _, tc := range []struct {
		game, baseID, modID, setting string
		wantSettings                 []launch.ModSettingValue
	}{
		{"rom1", basepkg.ROM1EN, "alpha", "alpha.skill_cap=120", wantROM1},
		{"rom2", basepkg.ROM2EN, "beta", "beta.skill_cap=140", wantROM2},
	} {
		gm := launch.StarterGameMods(r.dir, tc.game)
		if !reflect.DeepEqual(gm.Active(), []string{tc.modID}) || gm.Plain || !reflect.DeepEqual(gm.Settings, tc.wantSettings) {
			t.Fatalf("editor reader %s = %+v", tc.game, gm)
		}
		selectBase(t, a, tc.baseID)
		args, err := a.gameArgs(a.selected(), false, "")
		if err != nil {
			t.Fatalf("starter %s: %v", tc.game, err)
		}
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "-mods "+tc.modID) || !strings.Contains(joined, "-mod-setting "+tc.setting) {
			t.Fatalf("starter %s args = %q", tc.game, args)
		}
	}
	plainTwo := strings.Replace(perGame, "plain-rom2 = false", "plain-rom2 = true", 1)
	if err := os.WriteFile(r.ini, []byte(plainTwo), 0o644); err != nil {
		t.Fatal(err)
	}
	if gm := launch.StarterGameMods(r.dir, "rom2"); !gm.Plain || len(gm.Active()) != 0 || len(gm.Settings) != 0 {
		t.Fatalf("plain rom2 = %+v", gm)
	}
	if gm := launch.StarterGameMods(r.dir, "rom1"); gm.Plain || !reflect.DeepEqual(gm.Active(), []string{"alpha"}) || !reflect.DeepEqual(gm.Settings, wantROM1) {
		t.Fatalf("rom1 under plain rom2 = %+v", gm)
	}
	// Legacy file with one shared enabled list splits by game in both readers.
	legacy := baseIni + "[mods]\nenabled = alpha, beta\n[mod.alpha]\nskill_cap = 120\n[mod.beta]\nskill_cap = 140\n"
	if err := os.WriteFile(r.ini, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	scan, err := mod.Scan(filepath.Join(r.dir, "mods"))
	if err != nil {
		t.Fatal(err)
	}
	for i, tc := range []struct {
		game         string
		g            basepkg.Game
		modID        string
		wantSettings []launch.ModSettingValue
	}{
		{"rom1", basepkg.GameROM1, "alpha", wantROM1},
		{"rom2", basepkg.GameROM2, "beta", wantROM2},
	} {
		gm := launch.StarterGameMods(r.dir, tc.game).Split(func(id string) bool { return mod.ForeignIn(scan, id, basepkg.ModNamesOf(tc.g)) })
		if !reflect.DeepEqual(gm.Active(), []string{tc.modID}) || !reflect.DeepEqual(gm.Settings, tc.wantSettings) {
			t.Fatalf("legacy editor reader %s = %+v", tc.game, gm)
		}
		if got := r.app().s.Mods[i].Active(); !reflect.DeepEqual(got, []string{tc.modID}) {
			t.Fatalf("legacy starter %s = %v", tc.game, got)
		}
	}
}
