package main

import (
	"errors"
	"image"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/internal/witness"
	basepkg "againrom/pkg/base"
	"againrom/pkg/ini"
	"againrom/pkg/installinfo"
)

type fakes struct {
	started    [][]string // exe followed by args
	watched    bool
	startErr   error
	failLine   string // the last error line of a game that ends at once
	ran        [][]string
	runOut     map[string]string // by first argument
	runErr     error
	clipboard  string
	validRoots map[string]installinfo.Info
}

func (f *fakes) deps() deps {
	return deps{
		run: func(exe string, args []string) (string, error) {
			f.ran = append(f.ran, append([]string{exe}, args...))
			return f.runOut[args[len(args)-1]], f.runErr
		},
		start: func(exe string, args []string, failed func(line string)) error {
			f.watched = failed != nil
			if f.watched && f.failLine != "" {
				failed(f.failLine)
			}
			f.started = append(f.started, append([]string{exe}, args...))
			return f.startErr
		},
		paste: func() string { return f.clipboard },
		inspect: func(root string) installinfo.Info {
			if info, ok := f.validRoots[root]; ok {
				return info
			}
			return installinfo.Info{Missing: basepkg.RequiredArchives()}
		},
		async: func(fn func()) { fn() },
	}
}

// rig is a starter folder in a temp directory with a fake game program beside
// it and one valid base.
type rig struct {
	t     *testing.T
	dir   string
	self  string
	ini   string
	root  string
	fakes *fakes
}

func newRig(t *testing.T, iniText string) *rig {
	t.Helper()
	dir := t.TempDir()
	r := &rig{t: t, dir: dir, self: filepath.Join(dir, "starter.exe"), ini: filepath.Join(dir, "starter.ini"), root: filepath.Join(dir, "en")}
	if err := os.MkdirAll(r.root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "againrom.exe"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.fakes = &fakes{
		runOut:     map[string]string{"-version": "againrom 0.9.0 abcdef123456\n", "-check": "line one\r\nline two\r\n"},
		validRoots: map[string]installinfo.Info{r.root: {Language: "english"}},
	}
	if iniText != "" {
		if err := os.WriteFile(r.ini, []byte(strings.ReplaceAll(iniText, "{root}", r.root)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

// app is a starter on the page of the mods of the first game.
func (r *rig) app() *app {
	a := newApp(r.ini, r.self, "windows", "0.1.0", r.fakes.deps())
	a.poll()
	a.setView(viewMods)
	return a
}

// A settings file that could not be read at the start, and one another window
// wrote meanwhile, keep every entry this window did not change. Each change is
// written at once.
func TestSavingKeepsWhatThisWindowDidNotChange(t *testing.T) {
	r := newRig(t, "[starter]\nlast-base = old\n[bases]\nold = D:\\old\n[mods]\nenabled = alpha\n[mod.alpha]\nmood = grim\n[options]\nsaves = D:\\saves\n")
	before, _ := os.ReadFile(r.ini)
	read := settingsReadFile
	defer func() { settingsReadFile = read }()
	settingsReadFile = func(string) ([]byte, error) { return nil, os.ErrPermission }
	a := r.app()
	nameFolder(t, a, 0, r.root)
	if now, _ := os.ReadFile(r.ini); !a.statusBad || string(now) != string(before) {
		t.Fatalf("status %q, an unreadable file became\n%s", a.status, now)
	}
	settingsReadFile = read
	a.apply(action{aLanguage, 1})
	if a.s.Saves != `D:\saves` || len(a.s.Bases) != 2 || !a.s.modEnabled(0, "alpha") || a.lang() != "ru" {
		t.Fatalf("after the language %q %+v", a.status, a.s)
	}

	other := r.app()
	other.s.toggleMod(0, "beta")
	other.s.Volume = "40"
	other.keep()
	a.s.toggleMod(0, "alpha")
	a.s.Markers = true
	a.keep()
	f, _ := ini.Parse(mustRead(t, r.ini))
	got := loadSettings(f)
	if len(got.Bases) != 2 || !slices.Equal(got.Mods[0].On, []string{"beta"}) || got.Volume != "40" || !got.Markers || got.Saves != `D:\saves` {
		t.Fatalf("after two windows %+v", got)
	}
	if v, _ := got.modValue("alpha", "mood"); v != "grim" {
		t.Fatalf("mod setting %q", v)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeModFolder(t *testing.T, dir, id, manifest string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, id), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, id, "mod.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

func goodMod(id string) string {
	return "id = \"" + id + "\"\ntitle = \"T " + id + "\"\nversion = \"1.0\"\napplies-to = [\"common\"]\n"
}

// do clicks the first item that carries act.
func do(t *testing.T, a *app, act action) {
	t.Helper()
	for _, it := range a.layout() {
		if it.act == act {
			a.click(image.Pt((it.rect.Min.X+it.rect.Max.X)/2, (it.rect.Min.Y+it.rect.Max.Y)/2))
			return
		}
	}
	t.Fatalf("no item carries %+v", act)
}

// nameFolder types the folder of the game i on the settings page.
func nameFolder(t *testing.T, a *app, i int, path string) {
	t.Helper()
	a.setView(viewSettings)
	typeInto(t, a, fFolder0+fieldID(i), path)
	a.enter()
}

// onTab shows the tab i of all settings.
func onTab(a *app, i int) {
	a.allTab = i
	a.setView(viewAllSettings)
}

// typeInto types s in place of what the field id holds; Enter is left to the
// test.
func typeInto(t *testing.T, a *app, id fieldID, s string) {
	t.Helper()
	do(t, a, action{aFocus, int(id)})
	if a.focus != id {
		t.Fatalf("focus %v, want %v", a.focus, id)
	}
	for a.draft != "" {
		a.backspace()
	}
	a.typed(s)
}

func TestMissingIniStartsWithDefaultsAndNoProblem(t *testing.T) {
	r := newRig(t, "")
	a := r.app()
	if a.statusBad || !reflect.DeepEqual(a.s, defaultSettings()) {
		t.Fatalf("%v %q %+v", a.statusBad, a.status, a.s)
	}
	if a.gameVersion != "0.9.0 abcdef123456" {
		t.Fatalf("game version %q", a.gameVersion)
	}
}

func TestMalformedIniLineIsReportedNotFatal(t *testing.T) {
	r := newRig(t, "[starter]\nlast-base = en\nnot a pair\n[bases]\nen = {root}\n")
	a := r.app()
	if !a.statusBad || !strings.Contains(a.status, "line 3") {
		t.Fatalf("status %q bad=%v", a.status, a.statusBad)
	}
	if got, ok := a.selectedRoot(); !ok || got != r.root {
		t.Fatalf("base lost: %q %v", got, ok)
	}
	a.apply(action{kind: aMarkers})
	data, _ := os.ReadFile(r.ini)
	if !strings.Contains(string(data), "not a pair\n") {
		t.Fatalf("malformed line dropped by save:\n%s", data)
	}
}

func TestIniFolderThatCannotBeWrittenIsReportedAndTheWindowKeepsRunning(t *testing.T) {
	r := newRig(t, "")
	blocker := filepath.Join(r.dir, "blocker")
	if err := os.Mkdir(blocker, 0o755); err != nil {
		t.Fatal(err)
	}
	r.ini = filepath.Join(blocker, "starter.ini")
	if err := os.WriteFile(r.ini, []byte("[starter]\nlast-base = en\n[bases]\nen = "+r.root+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := r.app()
	if root, ok := a.selectedRoot(); a.statusBad || !ok || root != r.root {
		t.Fatalf("status %q", a.status)
	}
	if err := os.Remove(r.ini); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blocker, []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.apply(action{kind: aMarkers})
	if !a.statusBad || !strings.Contains(a.status, "cannot save") || a.closing || a.message() == nil {
		t.Fatalf("status %q", a.status)
	}
	if a.escape(); a.message() != nil || !a.statusBad || !strings.Contains(a.status, "cannot save") {
		t.Fatalf("the first failure's message did not close: %q", a.status)
	}
	a.apply(action{kind: aSound})
	if !a.statusBad || !strings.Contains(a.status, "cannot save") || a.message() != nil ||
		!slices.ContainsFunc(a.layout(), func(it item) bool { return strings.Contains(it.text, "cannot save") }) {
		t.Fatalf("second failure: status %q, message %v, page %q", a.status, a.message(), texts(a))
	}
	if len(a.render().Pix) == 0 {
		t.Fatal("window did not render")
	}
	a.s.CloseOnPlay = true
	a.play()
	if len(r.fakes.started) != 1 || !r.fakes.watched || !a.statusBad || !strings.Contains(a.status, "cannot save") || a.closing {
		t.Fatalf("started %v, status %q, closing %v", r.fakes.started, a.status, a.closing)
	}
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(blocker, 0o755); err != nil {
		t.Fatal(err)
	}
	a.apply(action{kind: aMovies})
	if a.statusBad || a.saveErr != nil || a.message() != nil ||
		slices.ContainsFunc(a.layout(), func(it item) bool { return strings.Contains(it.text, "cannot save") }) {
		t.Fatalf("a good write left %q on the page: %q", a.status, texts(a))
	}
}

func TestGameAndEditorReceiveTheFoldersTheStarterChecked(t *testing.T) {
	r := newRig(t, "[starter]\nagainrom = bin/againrom.exe\n[bases]\nen = en\n[mods]\ndir = mods\nenabled = alpha\n")
	t.Chdir(r.dir)
	r.self = filepath.Join(r.dir, "bin", "starter.exe")
	game := filepath.Join(r.dir, "bin", "againrom.exe")
	if err := os.Mkdir(filepath.Dir(game), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(game, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.fakes.validRoots["en"] = r.fakes.validRoots[r.root]
	mods := filepath.Join(r.dir, "mods")
	writeModFolder(t, mods, "alpha", goodMod("alpha"))
	a := r.app()
	a.play()
	a.openMapEditor()
	a.poll()
	want := [][]string{
		{game, "-assets", r.root, "-mods", "alpha", "-mods-dir", mods},
		{game, "-editor", "-assets", r.root, "-starter-cwd", starterPath(".")},
	}
	if !reflect.DeepEqual(r.fakes.started, want) {
		t.Fatalf("started %q, want %q (%s)", r.fakes.started, want, a.status)
	}
	typeInto(t, a, fModsDir, mods+"-missing")
	a.enter()
	a.play()
	if !a.statusBad || !strings.Contains(a.status, "alpha") || !reflect.DeepEqual(r.fakes.started, want) {
		t.Fatalf("used old mods after editing the folder: %q, %s", r.fakes.started, a.status)
	}
}

// A folder is named by typing or pasting. One that is no install is refused, a
// good one stays beside the one named before and either can be used again.
func TestNamingAFolderByTypingOrPasting(t *testing.T) {
	r := newRig(t, "")
	a := r.app()
	nameFolder(t, a, 0, r.root)
	if got, ok := a.selectedRoot(); !ok || got != r.root || a.s.LastBase != "en" || a.statusBad || a.focus != fNone {
		t.Fatalf("not taken: %q %v %q %q", got, ok, a.s.LastBase, a.status)
	}
	// paste a quoted path with a trailing line break, as Explorer copies one
	other := filepath.Join(r.dir, "second")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	r.fakes.clipboard = "\"" + other + "\"\r\n"
	for _, bad := range []string{other, filepath.Join(r.dir, "nosuch")} {
		typeInto(t, a, fFolder0, "")
		if a.pasteText(); bad != other {
			typeInto(t, a, fFolder0, bad)
		}
		if a.enter(); a.focus != fFolder0 || len(a.s.Bases) != 1 {
			t.Fatalf("%s was taken: %+v", bad, a.s.Bases)
		}
		if a.escape(); a.focus != fNone || a.view != viewSettings {
			t.Fatal("Escape did not leave the field alone")
		}
	}
	r.fakes.validRoots[other] = r.fakes.validRoots[r.root]
	nameFolder(t, a, 0, other)
	if len(a.s.Bases) != 2 || a.s.LastBase != "second" {
		t.Fatalf("bases %+v", a.s.Bases)
	}
	do(t, a, action{aSelectBase, 0})
	if a.s.LastBase != "en" {
		t.Fatal(a.s.LastBase)
	}
	do(t, a, action{aRemoveBase, 0})
	if len(a.s.Bases) != 1 || a.s.LastBase != "second" {
		t.Fatalf("%+v %q", a.s.Bases, a.s.LastBase)
	}
}

func TestModListOrderAndBrokenFolders(t *testing.T) {
	r := newRig(t, "")
	mods := filepath.Join(r.dir, "mods")
	writeModFolder(t, mods, "alpha", goodMod("alpha"))
	writeModFolder(t, mods, "beta", goodMod("beta"))
	writeModFolder(t, mods, "broken", "id = nope\n")
	a := r.app()
	rows := a.modRows()
	if len(rows) != 3 || rows[2].problem == "" || rows[0].problem != "" {
		t.Fatalf("rows %+v", rows)
	}
	a.apply(action{aToggleMod, 1}) // beta first
	a.apply(action{aToggleMod, 1}) // alpha is now row 1
	if !reflect.DeepEqual(a.s.Mods[0].On, []string{"beta", "alpha"}) {
		t.Fatalf("enabled %v", a.s.Mods[0].On)
	}
	// without a base nothing is ordered: the enabled mods stand first, unnumbered
	if rows := a.modRows(); rows[0].id != "alpha" || rows[1].id != "beta" || !rows[0].enabled || rows[0].order != 0 {
		t.Fatalf("enabled mods are not listed first: %+v", rows)
	}
	// on a base the load order is mod.Order's, not the order of the ticks
	a.s.LastBase = "en"
	a.s.Bases = []base{{Key: "en", Path: r.root}}
	a.inspectBase(r.root)
	if itemOf(t, a, action{aShowMod, 0}).text != "T alpha" || itemOf(t, a, action{aShowMod, 1}).text != "T beta" ||
		itemOf(t, a, action{aShowMod, 2}).word.look != lookAlarm || !containsText(a, a.t(cModOrder)) {
		t.Fatalf("order or broken folder not shown: %q", texts(a))
	}
	do(t, a, action{aToggleMod, 2}) // the broken one
	if a.s.modEnabled(0, "broken") || !a.statusBad {
		t.Fatalf("a broken manifest was ticked: %v %q", a.s.Mods[0].On, a.status)
	}
	// an enabled mod that vanished stays listed, can be unticked, and blocks Play
	a.escape() // the refusal
	a.s.Mods[0].On = append(a.s.Mods[0].On, "ghost")
	if rows := a.modRows(); rows[2].id != "ghost" || rows[2].problem == "" || rows[2].order != 0 {
		t.Fatalf("%+v", rows)
	}
	a.play()
	if len(r.fakes.started) != 0 || !a.statusBad || !strings.Contains(a.status, "ghost") {
		t.Fatalf("started %v status %q", r.fakes.started, a.status)
	}
	a.escape()
	do(t, a, action{aToggleMod, 2})
	if a.s.modEnabled(0, "ghost") {
		t.Fatal("ghost still enabled")
	}
}

func TestPlayStartsTheGameWithTheExactArgumentList(t *testing.T) {
	mods := "[mods]\nenabled = alpha\n"
	r := newRig(t, "[starter]\nlast-base = en\n[bases]\nen = {root}\n"+mods+"[options]\nsound = off\nvolume = 30\nvideo = 4x\nmarkers = true\nextra = -skill axe\n")
	writeModFolder(t, filepath.Join(r.dir, "mods"), "alpha", goodMod("alpha"))
	a := r.app()
	a.play()
	want := []string{filepath.Join(r.dir, "againrom.exe"), "-assets", r.root, "-mods", "alpha", "-mods-dir", filepath.Join(r.dir, "mods"),
		"-sound=false", "-volume", "30", "-4x", "-markers", "-skill", "axe"}
	if len(r.fakes.started) != 1 || !reflect.DeepEqual(r.fakes.started[0], want) {
		t.Fatalf("started %q\nwant %q", r.fakes.started, want)
	}
	if a.closing || a.statusBad {
		t.Fatalf("closing=%v status %q", a.closing, a.status)
	}
	// A game that ends with an error shows the failure in a notice.
	r.fakes.failLine = "againrom: no picture"
	a.play()
	a.poll()
	if msg := a.message(); len(msg) != 1 || msg[0] != "the program ended with an error: againrom: no picture" {
		t.Fatalf("failure notice %q", msg)
	}
	a.escape()
	r.fakes.failLine = ""
	a.s.CloseOnPlay = true
	a.play()
	if !a.closing || r.fakes.watched {
		t.Fatalf("close-on-play: closing %v, watched %v", a.closing, r.fakes.watched)
	}
}

func TestPlayRefusals(t *testing.T) {
	r := newRig(t, "")
	a := r.app()
	a.play()
	if !a.statusBad || !strings.Contains(a.status, "no base game") {
		t.Fatalf("%q", a.status)
	}
	a.escape()
	nameFolder(t, a, 0, r.root)
	a.s.Volume = "loud"
	a.play()
	if len(r.fakes.started) != 0 || !strings.Contains(a.status, "volume") {
		t.Fatalf("%v %q", r.fakes.started, a.status)
	}
	a.s.Volume = ""
	a.s.Againrom = filepath.Join(r.dir, "missing.exe")
	a.play()
	if len(r.fakes.started) != 0 || !strings.Contains(a.status, "game program not found") {
		t.Fatalf("%v %q", r.fakes.started, a.status)
	}
	a.s.Againrom = ""
	r.fakes.startErr = errors.New("boom")
	a.play()
	if !a.statusBad || !strings.Contains(a.status, "boom") {
		t.Fatalf("%q", a.status)
	}
	// a folder that is not an install cannot be played
	bad := filepath.Join(r.dir, "bad")
	os.MkdirAll(bad, 0o755)
	a.s.addBase(bad)
	a.inspectBase(bad)
	a.s.LastBase = "bad"
	r.fakes.startErr = nil
	r.fakes.started = nil
	a.play()
	if len(r.fakes.started) != 0 || !strings.Contains(a.status, "not an install") {
		t.Fatalf("%v %q", r.fakes.started, a.status)
	}
}

func TestCheckRunsTheGameWithCheckAndShowsItsOutput(t *testing.T) {
	r := newRig(t, "[starter]\nlast-base = en\n[bases]\nen = {root}\n")
	a := r.app()
	r.fakes.ran = nil
	do(t, a, action{kind: aCheck})
	a.poll()
	want := []string{filepath.Join(r.dir, "againrom.exe"), "-assets", r.root, "-check"}
	if len(r.fakes.ran) != 1 || !reflect.DeepEqual(r.fakes.ran[0], want) {
		t.Fatalf("ran %q want %q", r.fakes.ran, want)
	}
	if !reflect.DeepEqual(a.output, []string{"line one", "line two"}) || a.statusBad || a.status != "content check passed" {
		t.Fatalf("output %q status %q", a.output, a.status)
	}
	r.fakes.runErr = errors.New("exit status 1")
	r.fakes.runOut["-check"] = strings.Repeat("install details\r\n", 30) + "againrom: boom\n"
	do(t, a, backTo)
	do(t, a, action{kind: aCheck})
	a.poll()
	if !a.statusBad || !strings.Contains(a.status, "exit status 1") || len(a.output) != 31 || a.output[0] != "againrom: boom" {
		t.Fatalf("output %q status %q", a.output, a.status)
	}
	var pending []func()
	a.deps.async = func(fn func()) { pending = append(pending, fn) }
	a.check()
	a.s.Extra = "-windowed"
	a.check()
	if len(pending) != 2 {
		t.Fatal("expected two checks", a.status)
	}
	r.fakes.runErr = nil
	pending[1]()
	a.poll()
	r.fakes.runErr = errors.New("stale")
	pending[0]()
	a.poll()
	if a.statusBad || !strings.Contains(a.checkCmd, "-windowed") {
		t.Fatal("late check replaced the current result", a.status, a.checkCmd)
	}
	a.check()
	a.s.Extra = `"unfinished`
	a.check()
	refusal := a.status
	if !a.statusBad || len(pending) != 3 {
		t.Fatal("expected immediate refusal", refusal)
	}
	pending[2]()
	a.poll()
	if a.status != refusal || len(a.output) != 0 {
		t.Fatal("late result replaced a refusal", a.status, a.output)
	}
}

func TestCheckStaysOnItsPageAndKeepsCrashReports(t *testing.T) {
	r := newRig(t, "[starter]\nlast-base = en\n[bases]\nen = {root}\n")
	mods := filepath.Join(r.dir, "mods")
	writeModFolder(t, mods, "alpha", goodMod("alpha"))
	a := r.app()
	var finish func()
	a.deps.async = func(fn func()) { finish = fn }
	do(t, a, action{kind: aCheck})
	a.escape()
	do(t, a, action{aToggleMod, 0})
	finish()
	a.poll()
	if !a.s.modEnabled(0, "alpha") || containsText(a, a.t(cCheckPassed)) || len(a.output) != 0 {
		t.Fatalf("old check on changed list: %q %q", texts(a), a.output)
	}

	do(t, a, action{kind: aCheck})
	writeModFolder(t, mods, "alpha", "id = nope\n")
	a.rescan()
	finish()
	a.poll()
	if a.view != viewMods || containsText(a, a.t(cCheckPassed)) || len(a.output) != 0 {
		t.Fatalf("old check after rescan: %q %q", texts(a), a.output)
	}

	writeModFolder(t, mods, "alpha", goodMod("alpha"))
	a.rescan()
	for _, crashFirst := range []bool{true, false} {
		do(t, a, action{kind: aCheck})
		writeModFolder(t, mods, "beta", goodMod("beta"))
		a.rescan()
		if !crashFirst {
			finish()
		}
		a.gameFailed("exit status 2\n" + filepath.Join(r.dir, "crash.txt"))
		if crashFirst {
			finish()
		}
		a.poll()
		if _, act := a.remedy(); act.kind != aOpenReport || !strings.Contains(strings.Join(a.message(), " "), "crash.txt") {
			t.Fatalf("missing crash report: %q", a.message())
		}
		a.escape()
		if !containsText(a, a.t(cCheckPassed)) || !containsText(a, "line one") {
			t.Fatalf("lost check result: %q", texts(a))
		}
		a.escape()
	}
}

func TestVersionProbe(t *testing.T) {
	r := newRig(t, "")
	r.fakes.runErr = errors.New("exit status 2")
	if a := r.app(); a.gameVersion != "unknown" {
		t.Fatalf("failed probe shows %q", a.gameVersion)
	}
	r.fakes.runErr = nil
	r.fakes.runOut["-version"] = "something else\n"
	if a := r.app(); a.gameVersion != "unknown" {
		t.Fatalf("odd output shows %q", a.gameVersion)
	}
	r.fakes.runOut["-version"] = "againrom 1.2.3 deadbeef0000+dirty\n"
	a := r.app()
	if a.gameVersion != "1.2.3 deadbeef0000+dirty" {
		t.Fatal(a.gameVersion)
	}
	a.setView(viewAbout)
	if joined := strings.Join(texts(a), "\n"); !strings.Contains(joined, "0.1.0 (") || !strings.Contains(joined, "1.2.3 deadbeef0000+dirty") {
		t.Fatalf("the versions stand nowhere in\n%s", joined)
	}
	a.s.Againrom = filepath.Join(r.dir, "other.exe")
	if a.displayVersion() != a.t(cUnknown) {
		t.Fatal("still showing the old program version")
	}
	a.s.Againrom = ""
	var pending func()
	a.deps.async = func(fn func()) { pending = fn }
	a.probeVersion()
	if pending == nil {
		t.Fatal("no version request")
	}
	os.Remove(filepath.Join(r.dir, "againrom.exe"))
	if b := r.app(); b.gameVersion != "unknown" {
		t.Fatalf("no program shows %q", b.gameVersion)
	}
	a.s.Againrom = filepath.Join(r.dir, "other.exe")
	a.probeVersion()
	pending()
	a.poll()
	if a.gameVersion != versionUnknown {
		t.Fatal("an old reply replaced the missing program's version")
	}
}

func TestAChangeWritesTheIniAndKeepsUnknownKeys(t *testing.T) {
	r := newRig(t, "; hello\n[starter]\nfuture = 1\n")
	a := r.app()
	nameFolder(t, a, 0, r.root)
	do(t, a, action{kind: aSound})
	do(t, a, action{kind: aMovies})
	typeInto(t, a, fVolume, "55")
	a.backspace()
	a.typed("0")
	a.enter()
	if a.statusBad {
		t.Fatalf("%q", a.status)
	}
	data, err := os.ReadFile(r.ini)
	if err != nil {
		t.Fatal(err)
	}
	b := newApp(r.ini, r.self, "windows", "0.1.0", r.fakes.deps())
	if b.s.Sound != soundOn || b.s.Movies || b.s.Volume != "50" || b.s.LastBase != "en" || len(b.s.Bases) != 1 {
		t.Fatalf("reloaded %+v from\n%s", b.s, data)
	}
	if !strings.HasPrefix(string(data), "; hello\n[starter]\nfuture = 1\n") {
		t.Fatalf("existing lines changed:\n%s", data)
	}
}

func TestSettingsCyclesAndToggles(t *testing.T) {
	r := newRig(t, "")
	a := r.app()
	onTab(a, 0)
	var seen []string
	for i := 0; i < 3; i++ {
		do(t, a, action{kind: aSound})
		seen = append(seen, a.s.Sound)
	}
	if !reflect.DeepEqual(seen, []string{soundOn, soundOff, soundDefault}) {
		t.Fatal(seen)
	}
	seen = nil
	for i := 0; i < 3; i++ {
		do(t, a, action{kind: aVideo})
		seen = append(seen, a.s.Video)
	}
	if !reflect.DeepEqual(seen, []string{video4x, video8x, videoNormal}) {
		t.Fatal(seen)
	}
	do(t, a, action{kind: aMarkers})
	onTab(a, 1)
	do(t, a, action{kind: aPicker})
	onTab(a, 2)
	do(t, a, action{kind: aCloseOnPlay})
	do(t, a, action{kind: aAcceptUnmarked})
	if !a.s.Picker || !a.s.CloseOnPlay || !a.s.Markers || !a.s.AcceptUnmarked {
		t.Fatalf("%+v", a.s)
	}
}

func TestFieldEditing(t *testing.T) {
	r := newRig(t, "")
	a := r.app()
	onTab(a, 1)
	typeInto(t, a, fExtra, "ab\tc\n")
	if a.draft != "abc" || a.s.Extra != "" {
		t.Fatalf("typed %q, kept %q", a.draft, a.s.Extra)
	}
	a.click(image.Pt(1, 1)) // elsewhere: the text is taken
	if a.s.Extra != "abc" || a.focus != fNone {
		t.Fatalf("%q, focus %v", a.s.Extra, a.focus)
	}
	typeInto(t, a, fExtra, "")
	a.backspace()
	a.enter()
	if a.s.Extra != "" {
		t.Fatalf("%q", a.s.Extra)
	}
	typeInto(t, a, fExtra, "dropped")
	a.escape()
	a.typed("ignored")
	if a.view != viewAllSettings || a.s.Extra != "" {
		t.Fatal("Escape took the text")
	}
	typeInto(t, a, fExtra, "")
	r.fakes.clipboard = `-saves "My Saves"` + "\r\nignored"
	a.pasteText()
	if !a.takeField() || a.s.Extra != `-saves "My Saves"` {
		t.Fatal("paste damaged quoted arguments", a.draft, a.s.Extra)
	}
	if a.escape(); a.view != viewSettings {
		t.Fatalf("Escape led to view %v", a.view)
	}
}

// The wheel and the keys scroll the list of a page and stop at its ends.
func TestWheelAndKeysScrollTheList(t *testing.T) {
	r := newRig(t, "[bases]\nen = {root}\n")
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		writeModFolder(t, filepath.Join(r.dir, "mods"), id, goodMod(id))
	}
	a := r.app()
	want := func(first int) {
		t.Helper()
		var rows []action
		for _, act := range a.choices() {
			if act.kind == aToggleMod || act.kind == aShowMod {
				rows = append(rows, act)
			}
		}
		var want []action
		for i := first; i < first+8; i++ {
			want = append(want, action{aToggleMod, i}, action{aShowMod, i})
		}
		if !slices.Equal(rows, want) {
			t.Fatalf("rows %v in view, want them from %d", rows, first)
		}
	}
	want(0)
	a.wheel(1)
	want(1)
	a.wheel(50)
	want(2)
	a.wheel(-50)
	want(0)
	a.heat(action{aToggleMod, 7})
	a.step(1)
	a.enter()
	if want(0); a.selMod != "h" || len(a.s.Mods[0].On) != 0 {
		t.Fatal("Enter on the title did not just show h")
	}
	a.step(1)
	if want(1); a.front.hot != (action{aToggleMod, 8}) {
		t.Fatalf("the key went to %+v", a.front.hot)
	}
	a.keyDown(bySpace)
	a.keyUp(bySpace)
	if want(0); !a.s.modEnabled(0, "i") || a.front.hot != (action{aToggleMod, 0}) || a.selMod != "h" {
		t.Fatal("Space did not follow the ticked row or changed the shown module")
	}
	a.point(image.Pt(400, 200))
	a.page(1)
	want(2)
	a.page(-1)
	want(0)
	a.heat(action{aToggleMod, 0})
	a.step(1)
	a.keyDown(bySpace)
	a.keyUp(bySpace)
	if a.selMod != "i" || !a.s.modEnabled(0, "i") {
		t.Fatal("Space on the title did not just show i")
	}
}

func TestScreenshotWritesAPNGWithoutAWindow(t *testing.T) {
	r := newRig(t, "[starter]\nlast-base = en\n[bases]\nen = {root}\n")
	for page, size := range map[string]image.Point{"front": {960, 720}, "modules": {960, 720}} {
		checkScreenshot(t, r, page, size)
	}
	if code := run([]string{"-ini", r.ini, "-screenshot", "x.png", "-screenshot-page", "nowhere"}, nil, io.Discard); code == 0 {
		t.Error("a page the starter does not have was drawn")
	}
}

func checkScreenshot(t *testing.T, r *rig, page string, size image.Point) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "starter.png")
	var stderr strings.Builder
	if code := run([]string{"-ini", r.ini, "-screenshot", out, "-screenshot-page", page}, nil, &stderr); code != 0 {
		t.Fatalf("%s: exit %d: %s", page, code, stderr.String())
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := witness.Decode(f)
	if err != nil || img.Bounds() != (image.Rectangle{Max: size}) {
		t.Fatalf("%v %v", img, err)
	}
	// the window is not blank: more than one colour is present
	first := img.At(0, 0)
	varied := false
	for y := 0; y < size.Y && !varied; y += 3 {
		for x := 0; x < size.X; x += 3 {
			if img.At(x, y) != first {
				varied = true
				break
			}
		}
	}
	if !varied {
		t.Fatal("blank window")
	}
}

func TestVersionFlag(t *testing.T) {
	var out, errOut strings.Builder
	if code := run([]string{"-version"}, &out, &errOut); code != 0 || !strings.HasPrefix(out.String(), "starter "+program.Version()+" ") || strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("%d %q %q", code, out.String(), errOut.String())
	}
	saved := desktop.tell
	defer func() { desktop.tell = saved }()
	var notices []string
	desktop.tell = func(_, text string) error {
		notices = append(notices, text)
		return nil
	}
	for _, args := range [][]string{{"-bogus"}, {"-bogus", "-version"}, {"-bogus", "--screenshot=shot.png"}} {
		if code := run(args, &out, &errOut); code != 2 {
			t.Fatalf("exit %d", code)
		}
	}
	if len(notices) != 1 || !strings.Contains(notices[0], "bogus") {
		t.Fatalf("notices %q", notices)
	}
}

func TestVersionFileIsValid(t *testing.T) {
	if program.Version() == "unknown" {
		t.Fatalf("VERSION %q", versionFile)
	}
}

func TestRenderIsDeterministic(t *testing.T) {
	r := newRig(t, "[starter]\nlast-base = en\n[bases]\nen = {root}\n")
	a := r.app()
	if string(a.render().Pix) != string(a.render().Pix) {
		t.Fatal("render differs between calls")
	}
}
