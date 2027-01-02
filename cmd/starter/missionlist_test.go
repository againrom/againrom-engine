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

// writeMissionMod writes the mod id into dir with n guest missions, numbered
// from 25 and chained from campaign mission 20, titled in English and Russian
// through the mod's strings. No map file is written.
func writeMissionMod(t *testing.T, dir, id string, n int) {
	t.Helper()
	files := map[string]string{"mod.toml": goodMod(id)}
	var missions, en, ru strings.Builder
	for i := 0; i < n; i++ {
		after := 20
		if i > 0 {
			after = 24 + i
		}
		fmt.Fprintf(&missions, "[[mission]]\nkey = \"m%d\"\nnumber = %d\nmap = \"maps/m%d.alm\"\ntitle = \"m%d.title\"\nafter = %d\nguest = 22\nchapter = 30\n", i+1, 25+i, i+1, i+1, after)
		fmt.Fprintf(&en, "\"m%d.title\" = \"Ambush %d\"\n", i+1, i+1)
		fmt.Fprintf(&ru, "\"m%d.title\" = \"Засада %d\"\n", i+1, i+1)
	}
	if n > 0 {
		files["data/missions.toml"] = missions.String()
		files["text/en/strings.toml"] = en.String()
		files["text/ru/strings.toml"] = ru.String()
	}
	for name, body := range files {
		path := filepath.Join(dir, id, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// missionRig is a starter on a base of the language with the mod "ambush" of
// n missions in its mods folder, enabled when enabled is set, on the page of the
// missions.
func missionRig(t *testing.T, language string, n int, enabled bool) (*rig, *app) {
	t.Helper()
	r := rigWithLanguage(t, language)
	writeMissionMod(t, filepath.Join(r.dir, "mods"), "ambush", n)
	a := r.app()
	if enabled {
		do(t, a, action{aToggleMod, 0})
	}
	a.setView(viewMissions)
	return r, a
}

// missionTexts are the rows of the mission list in view.
func missionTexts(a *app) []string {
	var out []string
	for _, it := range a.layout() {
		if it.act.kind == aSelectMission && len(it.text) > len("○") {
			out = append(out, it.text)
		}
	}
	return out
}

func hasAction(a *app, kind actionKind) bool {
	for _, it := range a.layout() {
		if it.act.kind == kind {
			return true
		}
	}
	return false
}

// The mission list shows the missions of the ticked mods by number and by the
// title of the starter's language, for a mod with none, one and more than the
// page holds. With none it leads to the mods.
func TestMissionListShowsTheMissionsOfTheEnabledMods(t *testing.T) {
	const inView = 8
	for _, tc := range []struct{ language, lang, title string }{{"english", "en", "Ambush"}, {"russian", "ru", "Засада"}} {
		for _, n := range []int{-1, 0, 1, 12} {
			t.Run(fmt.Sprintf("%s/%d", tc.lang, n), func(t *testing.T) {
				_, a := missionRig(t, tc.language, max(n, 0), n >= 0)
				var want []string
				for i := 0; i < min(n, inView); i++ {
					want = append(want, fmt.Sprintf("%d. %s %d", 25+i, tc.title, i+1))
				}
				if got := missionTexts(a); !reflect.DeepEqual(got, want) {
					t.Fatalf("mission rows %q, want %q; the page shows %q", got, want, texts(a))
				}
				if none := containsText(a, caption(tc.lang, cNoMissions)); none != (n < 1) || hasAction(a, aStartMission) == none {
					t.Fatalf("with %d missions the page shows %q", n, texts(a))
				}
				if n < 1 {
					if do(t, a, action{kind: aFrontMods}); a.view != viewMods {
						t.Fatalf("the link leads to view %v", a.view)
					}
				}
				if n <= inView {
					return
				}
				if !containsText(a, caption(tc.lang, cSettingsInView, 1, inView, n)) {
					t.Fatalf("no rows-in-view note in %q", texts(a))
				}
				a.wheel(100)
				rows := missionTexts(a)
				if last := fmt.Sprintf("%d. %s %d", 24+n, tc.title, n); len(rows) != inView || rows[len(rows)-1] != last {
					t.Fatalf("scrolled rows %q, want the last to be %q", rows, last)
				}
			})
		}
	}
}

// A broken missions file is reported in the list's place.
func TestMissionListReportsAMissionsFileItCannotRead(t *testing.T) {
	r, a := missionRig(t, "english", 1, true)
	if err := os.WriteFile(filepath.Join(r.dir, "mods", "ambush", "data", "missions.toml"), []byte("[[mission]]\nbogus = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.rescan()
	if !slices.ContainsFunc(texts(a), func(s string) bool { return strings.HasPrefix(s, "missions.toml: ") }) || len(missionTexts(a)) != 0 {
		t.Fatalf("a broken missions file shows %q", texts(a))
	}
}

func iniText(t *testing.T, r *rig) string {
	t.Helper()
	data, err := os.ReadFile(r.ini)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Start starts the game with the enabled list and the chosen mission, the first
// one when none was chosen; Play with the enabled list and no mission of the
// list.
func TestStartNamesTheChosenMissionAndPlayNamesNone(t *testing.T) {
	r, a := missionRig(t, "english", 3, true)
	exe, mods := filepath.Join(r.dir, "againrom.exe"), filepath.Join(r.dir, "mods")
	do(t, a, action{kind: aStartMission})
	if len(r.fakes.started) != 1 || !slices.Equal(r.fakes.started[0][7:], []string{"-mission", "25"}) {
		t.Fatalf("Start with no mission chosen started %q, status %q", r.fakes.started, a.status)
	}
	r.fakes.started = nil
	a.launched(false)
	do(t, a, action{aSelectMission, 1})
	do(t, a, action{kind: aStartMission})
	want := []string{exe, "-assets", r.root, "-mods", "ambush", "-mods-dir", mods, "-mission", "26"}
	if len(r.fakes.started) != 1 || !reflect.DeepEqual(r.fakes.started[0], want) {
		t.Fatalf("Start started %q\nwant %q", r.fakes.started, want)
	}
	if a.statusBad || !strings.Contains(iniText(t, r), "enabled = ambush") {
		t.Fatalf("Start left status %q and settings\n%s", a.status, iniText(t, r))
	}

	// Play on a fresh starter: the enabled list, no mission, settings written.
	r, a = missionRig(t, "english", 3, true)
	exe, mods = filepath.Join(r.dir, "againrom.exe"), filepath.Join(r.dir, "mods")
	do(t, a, action{aSelectMission, 2})
	a.play()
	want = []string{exe, "-assets", r.root, "-mods", "ambush", "-mods-dir", mods}
	if len(r.fakes.started) != 1 || !reflect.DeepEqual(r.fakes.started[0], want) {
		t.Fatalf("Play started %q\nwant %q", r.fakes.started, want)
	}
	if a.statusBad || !strings.Contains(iniText(t, r), "enabled = ambush") {
		t.Fatalf("Play left status %q and settings\n%s", a.status, iniText(t, r))
	}
	// The typed mission number is Play's as before; Start's mission is the
	// list's.
	a.s.Mission = "7"
	a.play()
	a.launched(false)
	do(t, a, action{kind: aStartMission})
	if n := len(r.fakes.started); n != 3 || !slices.Equal(r.fakes.started[1][len(want):], []string{"-mission", "7"}) ||
		!slices.Equal(r.fakes.started[2][len(want):], []string{"-mission", "27"}) {
		t.Fatalf("with a typed mission number the starts were %q", r.fakes.started)
	}
}

// A folder of the second game has its own list: a mod ticked there reaches the
// game and not the first one's list.
func TestSecondGameHasItsOwnMods(t *testing.T) {
	for _, id := range []string{basepkg.ROM2EN, basepkg.ROM2RU} {
		r := newRig(t, "[starter]\nlast-base = en\n[bases]\nen = {root}\n")
		r.fakes.validRoots[r.root] = profileInfo(id, true)
		writeMissionMod(t, filepath.Join(r.dir, "mods"), "plain", 0)
		a := r.app()
		do(t, a, action{aTab, 1})
		do(t, a, action{aToggleMod, 0})
		a.setView(viewMissions)
		if !containsText(a, a.t(cNoMissions)) || len(missionTexts(a)) != 0 || len(a.s.Mods[0].On) != 0 {
			t.Fatalf("%s: the page shows %q, the first game has %v", id, texts(a), a.s.Mods[0].On)
		}
		a.play()
		want := []string{filepath.Join(r.dir, "againrom.exe"), "-assets", r.root, "-base", id, "-mods", "plain", "-mods-dir", filepath.Join(r.dir, "mods")}
		if len(r.fakes.started) != 1 || !reflect.DeepEqual(r.fakes.started[0], want) {
			t.Fatalf("%s: Play started %q\nwant %q", id, r.fakes.started, want)
		}
		if !strings.Contains(iniText(t, r), "enabled = plain") {
			t.Fatalf("%s: Play wrote\n%s", id, iniText(t, r))
		}
	}
}

// packInto packs the mod folder into the mods folder dir as mod-<id>.res.
func packInto(t *testing.T, folder, dir string) string {
	t.Helper()
	m, data, err := mod.Pack(folder)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, mod.PackedName(m.ID))
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

// A mod packed into the mods folder while the starter was out of focus is
// listed when its window regains the focus, with no Rescan press; the ticks,
// the order and the selections stay. The starter then starts the packed
// mod's mission.
func TestRegainingFocusListsAModPublishedMeanwhile(t *testing.T) {
	r := rigWithLanguage(t, "english")
	r.fakes.validRoots[r.root] = profileInfo(basepkg.ROM1EN, true)
	mods := launch.ModsFolder("", r.dir)
	writeMissionMod(t, mods, "ambush", 2)
	writeModFolder(t, mods, "zeta", goodMod("zeta"))
	a := r.app()
	a.setFocused(true)
	rowOf := func(id string) int {
		for i, m := range a.modRows() {
			if m.id == id {
				return i
			}
		}
		t.Fatalf("no mod row %s in %+v", id, a.modRows())
		return -1
	}
	do(t, a, action{aToggleMod, rowOf("zeta")})
	do(t, a, action{aToggleMod, rowOf("ambush")})
	a.apply(action{aSelectMission, 1})
	type state struct {
		enabled    []string
		order      []string
		selMod     string
		selMission int
		scroll     [viewCount]int
	}
	snapshot := func() state {
		s := state{enabled: slices.Clone(a.s.Mods[0].On), selMod: a.selMod, selMission: a.selMission, scroll: a.scroll}
		for _, m := range a.modRows() {
			if m.enabled {
				s.order = append(s.order, fmt.Sprintf("%d.%s", m.order, m.id))
			}
		}
		return s
	}
	before := snapshot()

	source := t.TempDir()
	writeMissionMod(t, source, "newcomer", 1)
	file := packInto(t, filepath.Join(source, "newcomer"), mods)
	a.setFocused(true)
	if slices.ContainsFunc(a.modRows(), func(m modRow) bool { return m.id == "newcomer" }) {
		t.Fatal("the mods folder was read again while the window kept the focus")
	}
	a.setFocused(false)
	a.takeDirty()
	a.setFocused(true)
	row := rowOf("newcomer")
	if got := a.modRows()[row]; got.problem != "" || got.enabled || !a.dirty {
		t.Fatalf("the packed mod is listed as %+v, dirty=%v", got, a.dirty)
	}
	if got := snapshot(); !reflect.DeepEqual(got, before) {
		t.Fatalf("regaining the focus changed the state\n got %+v\nwant %+v", got, before)
	}

	// The packed mod's mission starts through the starter's one launch route.
	do(t, a, action{aToggleMod, rowOf("newcomer")})
	rows, _ := a.missionRows()
	at := slices.IndexFunc(rows, func(m missionRow) bool { return m.mission && m.id == "newcomer" })
	if at < 0 || rows[at].text != "25. Ambush 1" {
		t.Fatalf("the packed mod's missions are not in %+v", rows)
	}
	a.setView(viewMissions)
	do(t, a, action{aSelectMission, at})
	do(t, a, action{kind: aStartMission})
	if len(r.fakes.started) != 1 {
		t.Fatalf("Start: %q, status %q", r.fakes.started, a.status)
	}
	got := r.fakes.started[0]
	at = slices.Index(got, "-mods")
	if at < 0 || !slices.Contains(strings.Split(got[at+1], ","), "newcomer") || !slices.Equal(got[len(got)-2:], []string{"-mission", "25"}) ||
		!slices.Equal(got[at+2:at+4], []string{"-mods-dir", filepath.Dir(file)}) {
		t.Fatalf("Start started %q", got)
	}
}

// A chosen mission is a mission of its mod: when that mod leaves the list the
// mark goes to the first mission that is left, not to one of the same number.
func TestAChosenMissionDoesNotMoveToAnotherMod(t *testing.T) {
	r := rigWithLanguage(t, "english")
	r.fakes.validRoots[r.root] = profileInfo(basepkg.ROM1EN, true)
	mods := launch.ModsFolder("", r.dir)
	writeMissionMod(t, mods, "ambush", 2)
	writeMissionMod(t, mods, "border", 1)
	border := filepath.Join(mods, "border")
	manifest := goodMod("border") + "load-after = [\"ambush\"]\n"
	writeModFiles(t, border, map[string]string{"mod.toml": manifest})
	a := r.app()
	rowOf := func(id string) int {
		for i, m := range a.modRows() {
			if m.id == id {
				return i
			}
		}
		t.Fatalf("no mod row %s in %+v", id, a.modRows())
		return -1
	}
	do(t, a, action{aToggleMod, rowOf("border")})
	do(t, a, action{aToggleMod, rowOf("ambush")})
	a.setView(viewMissions)
	if !slices.Equal(missionTexts(a), []string{"26. Ambush 2", "25. Ambush 1"}) || !containsText(a, "T ambush 1.0") || !containsText(a, "T border 1.0") {
		t.Fatalf("two mods with missions show %q", texts(a))
	}
	do(t, a, action{aSelectMission, 1}) // under the name of its mod
	if id, n, ok := a.chosenMission(); !ok || id != "ambush" || n != 26 {
		t.Fatalf("chosen mission %d of %q, %v", n, id, ok)
	}
	writeModFiles(t, border, map[string]string{
		"data/missions.toml": "[[mission]]\nkey = \"west\"\nkind = \"replace\"\nnumber = 25\nmap = \"maps/west.alm\"\n" +
			"[[mission]]\nkey = \"east\"\nkind = \"replace\"\nnumber = 26\nmap = \"maps/east.alm\"\n",
	})
	a.rescan()
	rows, single := a.missionRows()
	if id, n, ok := a.chosenMission(); !ok || id != "border" || n != 25 || single != "T border 1.0" ||
		len(rows) != 2 || rows[1].id != "border" || rows[1].number != 26 {
		t.Fatalf("replacement: chosen %s %d, single %q, rows %+v", id, n, single, rows)
	}
	writeModFiles(t, border, map[string]string{"data/missions.toml": "[[mission]]\nnumber = 26\noff = true\n"})
	a.rescan()
	if id, n, ok := a.chosenMission(); !ok || id != "ambush" || n != 25 || len(missionTexts(a)) != 1 || containsText(a, "T border 1.0") {
		t.Fatalf("switched off: chosen %s %d, page %q", id, n, texts(a))
	}
	writeCampaignInstall(t, r.root, 25)
	writeModFiles(t, border, map[string]string{"maps/25.alm": "map"})
	a.rescan()
	if id, n, ok := a.chosenMission(); !ok || id != "border" || n != 25 || len(missionTexts(a)) != 1 {
		t.Fatalf("numbered file: chosen %s %d, page %q", id, n, texts(a))
	}
	a.apply(action{aToggleMod, rowOf("ambush")})
	if err := os.RemoveAll(filepath.Join(mods, "ambush")); err != nil {
		t.Fatal(err)
	}
	a.rescan()
	if id, n, ok := a.chosenMission(); !ok || id != "border" || n != 25 || len(missionTexts(a)) != 1 {
		t.Fatalf("chosen mission %d of %q, rows %q", n, id, missionTexts(a))
	}
}
