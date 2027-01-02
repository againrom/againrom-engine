package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	basepkg "againrom/pkg/base"
	"againrom/pkg/campaignset"
	"againrom/pkg/hostfile"
	"againrom/pkg/ini"
	"againrom/pkg/installinfo"
	"againrom/pkg/launch"
	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/pathdialog"
	"againrom/pkg/ui/widgetkit"
)

type fieldID int

const (
	fNone fieldID = iota
	fModsDir
	fVolume
	fSaves
	fMission
	fShopStockMultiplier
	fExtra
	fAgainrom
	fFolder0 // fFolder0+i is the folder of the game i of frontGames
)

// fSetting0+i is the integer setting i of the mod whose settings are shown.
const fSetting0 = fFolder0 + frontGameCount

type actionKind int

const (
	aNone       actionKind = iota
	aSelectBase            // use the folder i of the list for its game
	aToggleMod
	aShowMod
	aScrollBar
	aRemoveBase // forget the folder i of the list
	aRescan
	aSound
	aVideo
	aWindowFilter
	aMovies
	aMarkers
	aChicken
	aSmoothRegen
	aNetworkMapDebug
	aSkill
	aPicker
	aCloseOnPlay
	aCheck
	aFocus        // type in the field i
	aDown         // lower the number in the field i
	aUp           // raise it
	aSettingCycle // flip or step the shown mod's bool or choice setting, i is its declaration index
	aSettingReset
	aOpenReport
	aChooseBase // ask for a folder of the game i
	aChooseMods
	aTakeFound // use the folder the starter found for the game i
	aWindowed
	aCursorInWindow
	aSelectMission // choose the mission in row i of the list
	aStartMission  // start the game on the chosen mission
	aAbout
	aTab         // show the list of the game i
	aPlain       // run the shown game without mods, or with them when i is 0
	aSetUp       // show the settings of the mod in row i
	aSettingsTab // show the tab i of all settings
	aAllSettings // go to the page of all settings
	aDefaults    // put all settings back
	aBack        // go one page back, what the seal does
	aFrontGame   // a game's logo, i is its index in frontGames
	aFrontMods   // the front page's lines, in their order there
	aFrontMissions
	aFrontEditor
	aFrontSettings
	aExit
	aLanguage  // word the starter in the language i of locale.All
	aCloseNote // put the message away
)

// viewKind is which of the starter's views the window shows.
type viewKind int

const (
	viewFront viewKind = iota
	viewMods
	viewModSettings
	viewMissions
	viewCheck
	viewSettings
	viewAllSettings
	viewAbout
	viewCount
)

type action struct {
	kind actionKind
	i    int // row index for list rows, fieldID for aFocus
}

type itemKind int

const (
	iWord  itemKind = iota // a line in the starter's own letters
	iLogo                  // a game of the front page by its picture
	iPlate                 // the ground of a message
	iField                 // the frame of a typed value
	iRule                  // a thin line across the sheet
	iBar                   // the track of a scrolling list
	iZone                  // a place that only has something to tell
)

// item is one thing the window shows. The same list drives drawing and hit
// testing, so what is drawn is what a click reaches.
type item struct {
	kind  itemKind
	rect  image.Rectangle
	thumb image.Rectangle
	text  string
	open  bool // a field: it is typed in
	quiet bool // a field: no frame while nothing points at it
	off   bool // it cannot be used now: it neither lights nor goes down
	caret int  // an open field: where the next letter goes
	on    bool // a choice between several: it is the one

	listed bool // it stands in the page's list, which scrolls
	modDir string
	act    action
	tip    string // what the line under the page says about it
	word   frontWord
	line   underline
	pic    *image.RGBA // the logo, nil while it is read
}

// modRow is one line of the mod list.
type modRow struct {
	id      string
	title   string // its name and version
	about   string // what the mod says it is
	full    string // all of that with its id and the games it is for
	problem string // non-empty: cannot be ticked
	refusal string // non-empty: the game refuses the mod on the selected base
	why     worded // the problem or the refusal, in the starter's language
	order   int    // place in the load order from 1; 0 when not ordered
	enabled bool
}

// deps are the effects the window cannot own: running programs, the clipboard
// and reading an install.
type deps struct {
	// run starts exe with args, waits for it and returns its combined output.
	run func(exe string, args []string) (string, error)
	// start launches exe with args and returns without waiting; failed gets
	// the last error line of a program that ends with an error.
	start func(exe string, args []string, failed func(line string)) error
	paste func() string
	// inspect looks at a base root.
	inspect func(root string) installinfo.Info
	// async runs f off the interface thread.
	async      func(f func())
	pathDialog pathdialog.Func
	// speaks names the language of the computer, as systemlang.Code.
	speaks func() string
	// click plays the click of the folder root at volume, or with play unset
	// only makes it ready. It never waits; nil is silence.
	click func(root string, volume int, play bool)
	now   func() time.Time // nil is the clock of the computer
}

// app is the starter's state. It has no window code: Update and Draw in main.go
// feed it input and show the image render makes.
type app struct {
	deps deps

	selfPath string // this executable
	goos     string
	iniPath  string

	file     *ini.File // the settings as this window last read or wrote them
	kept     []byte    // the settings as last written, or tried to
	unread   bool      // the settings file could not be read yet
	problems []ini.Problem
	s        settings

	infos      map[string]installinfo.Info // by base path
	scan       []mod.Entry
	scanDir    string
	scanErr    error
	selMod     string // mod shown on the sheet
	details    listState
	detailText wrappedNotes
	declared   map[string]declaredSetts // settings.toml of each scanned mod
	// missions holds what each scanned mod declares, by id and language;
	// selMission is the number of the mission Start names, 0 for none, and
	// selMissionMod the mod it is a mission of.
	missions      map[string]declaredMissions
	selMission    int
	selMissionMod string
	// focused is whether the window had the focus at the last frame.
	focused bool
	// focus is the field typed in, draft its text until it is taken.
	focus     fieldID
	draft     string
	view      viewKind
	tab       int                    // the game whose mods and missions are shown
	allTab    int                    // the tab of the page of all settings
	scroll    [viewCount]int         // offset of each page's list
	list      listState              // the shown page's
	look      [frontGameCount]string // unusable, looked at
	wrong     error
	checkCmd  string
	about     [2]string
	sure      action // the action a second click does
	status    string
	statusBad bool
	saveErr   error // the last settings write that failed, until one succeeds
	output    []string
	// Each failed program keeps its own notice until dismissed, even during
	// a content check.
	failures []programFailure

	front frontState
	held  held
	// lastOver is the item under the pointer that last had something to say.
	lastOver int
	// said is the status line's caption, and outputWords words output anew in
	// another language; it is nil for the lines of a program.
	said captionError
	// computer is the language of the computer when the starter knows it.
	computer    string
	outputWords func() []string

	starterVersion string
	gameVersion    string // what "againrom -version" printed, or "unknown"
	versionProgram string
	versionProbe   uint64
	checkProbe     uint64
	launch         launching

	components []string // rows of the notices file, read by the About view
	notices    string   // the folder that holds that file, "" when absent

	results             chan result
	folderDialogResults chan folderDialogResult
	dirty               bool
	closing             bool
}

// launchWait is how long the buttons that start a program take no press after
// one of them did: a window needs about as long to come up.
const launchWait = 5 * time.Second

// launching is the last start of a program: until when the buttons wait, and
// whether the editor's map list check still runs.
type launching struct {
	until    time.Time
	checking bool
}

func (a *app) now() time.Time {
	if a.deps.now != nil {
		return a.deps.now()
	}
	return time.Now()
}

// launches reports whether act starts a program.
func (a *app) launches(act action) bool {
	switch act.kind {
	case aFrontGame:
		_, named := a.gameBase(act.i)
		return named
	case aStartMission, aFrontEditor:
		return true
	}
	return false
}

// starting reports whether a start is on its way.
func (a *app) starting() bool { return a.launch.checking || a.now().Before(a.launch.until) }

// waits reports whether act starts a program and another start is on its way.
// While the map list check goes on for long, only the editor still waits.
func (a *app) waits(act action) bool {
	return a.launches(act) && (a.now().Before(a.launch.until) || a.launch.checking && act.kind == aFrontEditor)
}

// launched makes the buttons wait from now on, or with on unset take presses
// again.
func (a *app) launched(on bool) {
	a.launch.until, a.launch.checking, a.dirty = time.Time{}, false, true
	if on {
		a.launch.until = a.now().Add(launchWait)
	}
}

type programFailure struct {
	line, report string
	openErr      error
}

type result struct {
	kind   string // "check", "version", "editor", "failed" or "art"
	output string
	err    error
	probe  uint64
	launch []string // "editor": the program and arguments to start once the check passed
	art    gameArt  // "art": the pictures of an install
}

// settingsReadFile is the read seam of readSettings.
var settingsReadFile = os.ReadFile

// readSettings reads the settings file at path. A missing file is the
// defaults, and so is one that cannot be read, with the error.
func readSettings(path string) (*ini.File, []ini.Problem, settings, error) {
	data, err := settingsReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	f, problems := ini.Parse(data)
	return f, problems, loadSettings(f), err
}

// newApp reads the settings file at iniPath and looks at every base and the
// mods directory.
func newApp(iniPath, selfPath, goos, starterVersion string, d deps) *app {
	a := &app{
		deps: d, selfPath: selfPath, goos: goos, iniPath: iniPath,
		infos:          map[string]installinfo.Info{},
		starterVersion: starterVersion,
		gameVersion:    versionUnknown,
		results:        make(chan result, 8),
		dirty:          true,
	}
	// The first problem is reported once the bases are inspected, so it is
	// worded in the language of the selected base.
	a.computer = locale.Fallback
	if d.speaks != nil {
		speaks := d.speaks()
		for _, l := range locale.All() {
			if l.Code == speaks {
				a.computer = l.Code
			}
		}
	}
	var early func()
	_, problems, s, err := readSettings(iniPath)
	a.problems = problems
	if err != nil {
		a.unread = true
		early = func() { a.fail(cReadSettingsFailed, iniPath, err) }
	}
	if len(a.problems) > 0 {
		p := a.problems[0]
		early = func() { a.fail(cSettingsLine, iniPath, p, len(a.problems)) }
	}
	if early == nil {
		if err := probeWritable(filepath.Dir(iniPath)); err != nil {
			early = func() { a.fail(cFolderNotWritable, err) }
		}
	}
	learned := a.take(s)
	a.rescan()
	if early != nil {
		early()
	}
	if learned {
		if err := a.writeSettings(); err != nil && early == nil {
			a.saveFailed(err)
		}
	}
	a.explainBase()
	a.probeVersion()
	a.readArt()
	a.foundInstall(0)
	return a
}

// take makes s, as the settings file holds it, the window's settings, and
// reports whether it learned a game of a base.
func (a *app) take(s settings) bool {
	a.s, a.file = s, s.file()
	learned := false
	for _, b := range s.Bases {
		a.inspectBase(b.Path)
		learned = a.seenBase(b) || learned
	}
	a.s.LastBase = launch.SelectedKey(s.Bases, s.LastBase)
	if _, named := s.basePath(s.LastBase); !named {
		if b := a.there(-1); b.Key != "" {
			a.s.LastBase = b.Key
		}
	}
	a.s.Game = a.gameIndex(a.selected())
	a.kept = a.s.file().Bytes()
	return learned
}

// keep writes the settings as soon as one of them has changed: every click, a
// typed value once it is taken and a chosen folder end here.
func (a *app) keep() {
	a.s.Game = a.gameIndex(a.selected())
	now := a.s.file().Bytes()
	if bytes.Equal(now, a.kept) {
		return
	}
	a.kept = now
	if err := a.writeSettings(); err != nil {
		a.saveFailed(err)
	}
}

// saveFailed says a settings write failed: in full at the first failure, then
// in the line under the page until a write succeeds.
func (a *app) saveFailed(err error) {
	a.kept = a.s.file().Bytes()
	first := a.saveErr == nil
	a.saveErr = err
	a.fail(cSaveFailed, err)
	if !first {
		a.front.noted = true
	}
}

func probeWritable(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".starter-write-test-*")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

func (a *app) ok(id captionID, args ...any) {
	a.say(id, args, false)
}

func (a *app) fail(id captionID, args ...any) {
	a.say(id, args, true)
}

// printed puts the lines of a program into the output box.
func (a *app) printed(lines []string) {
	a.output, a.outputWords = lines, nil
}

func (a *app) say(id captionID, args []any, bad bool) {
	a.said, a.front.toldAt, a.front.told = captionError{id, args}, a.front.at, true
	a.status, a.statusBad, a.dirty, a.front.noted = a.t(id, args...), bad, true, false
}

// speak words the starter in the language i of locale.All from now on.
func (a *app) speak(i int) {
	code := locale.All()[i].Code
	if a.s.Language == code {
		return
	}
	a.s.Language, a.dirty = code, true
	noted := a.front.noted
	if a.status != "" {
		a.status = a.t(a.said.id, a.said.args...)
	}
	if a.outputWords != nil {
		a.output = a.outputWords()
	}
	a.front.noted = noted
}

func (a *app) inspectBase(path string) {
	if _, ok := a.infos[path]; !ok {
		a.infos[path] = a.deps.inspect(path)
	}
}

// seenBase records the game of b when its folder holds one now; true when the
// file did not know it yet.
func (a *app) seenBase(b base) bool {
	i := installGame(a.infos[b.Path])
	return b.Key != "" && i >= 0 && i < frontGameCount && a.s.rememberBase(b.Key, i)
}

func (a *app) selfDir() string { return filepath.Dir(a.selfPath) }

func (a *app) rescan() {
	previous := a.declared[a.selMod].list
	oldScan, oldSettings := a.scan, a.declared
	dir := a.s.modsDir(a.selfDir())
	if dir != a.scanDir {
		a.selMission, a.selMissionMod = 0, ""
		a.scanDir = dir
	}
	a.scan, a.scanErr = mod.Scan(dir)
	a.declared = map[string]declaredSetts{}
	a.missions = map[string]declaredMissions{}
	a.dirty = true
	a.splitSharedMods(&a.s)
	if a.view == viewCheck && a.checkCmd != "" {
		b, _ := a.gameBase(a.tab)
		cmd, err := a.command(b)
		changed := err != nil || cmd != a.checkCmd
		for _, id := range a.s.Mods[a.gameIndex(b)].Active() {
			match := func(e mod.Entry) bool { return e.Folder == id }
			i, j := slices.IndexFunc(oldScan, match), slices.IndexFunc(a.scan, match)
			if i < 0 || j < 0 || !reflect.DeepEqual(oldScan[i], a.scan[j]) || !reflect.DeepEqual(oldSettings[id], a.declared[id]) {
				changed = true
				break
			}
		}
		if changed {
			a.back()
			a.ok(cModsFound, len(a.scan), dir)
		}
	}
	if a.focus < fSetting0 {
		return
	}
	i := int(a.focus - fSetting0)
	a.focus, a.front.hot = fNone, action{}
	id, current, ok := a.panelSettings()
	if !ok || i >= len(previous) {
		return
	}
	for j, st := range current {
		if st.Key == previous[i].Key && st.Kind == mod.KindInt {
			if a.draft == a.settingText(id, previous[i]) {
				a.draft = a.settingText(id, st)
			}
			a.focus = fSetting0 + fieldID(j)
			a.scroll[a.view] += j - i
			return
		}
	}
}

func (a *app) splitSharedMods(s *settings) {
	scan, dir := a.scan, a.scanDir
	all := basepkg.Games()
	for i := range s.Mods {
		if l := &s.Mods[i]; l.Shared {
			if root := s.modsDir(a.selfDir()); root != dir {
				scan, _ = mod.Scan(root)
				dir = root
			}
			*l = l.Split(func(id string) bool {
				return mod.ForeignIn(scan, id, basepkg.ModNamesOf(all[i]))
			})
		}
	}
}

// setFocused takes in whether the window has the focus. Regaining it reads
// the mods folder again, so a mod published meanwhile is listed; the ticks,
// the order and the selections are settings and stay.
func (a *app) setFocused(now bool) {
	if !now && a.focused {
		a.endPress()
	}
	if now && !a.focused {
		a.rescan()
	}
	a.focused = now
}

// declaredMissions is what reading a mod's missions gave.
type declaredMissions struct {
	list []mod.Mission
	off  []int
	err  error
}

// missionsOf returns the missions the mod id declares for the shown game, worded
// in the language of its folder and read once per scan by the mod package's one
// mission description.
func (a *app) missionsOf(id string) declaredMissions {
	b, _ := a.gameBase(a.tab)
	root, lang := b.Path, a.baseLang(b)
	key := root + "\x00" + id + "\x00" + lang
	if d, ok := a.missions[key]; ok {
		return d
	}
	d := declaredMissions{err: captionErr(cModNoFolder, id)}
	for _, e := range a.scan {
		if e.Folder == id && e.Err == nil {
			var data mod.MissionData
			data, _, err := mod.DescribeMissions(e.Dir, e.Manifest.ID, lang)
			if err == nil {
				data, _, err = data.Listed(a.installAnswer(root))
			}
			d.list, d.err = data.Playable(), err
			for _, m := range data.Missions {
				if m.Off {
					d.off = append(d.off, m.Number)
				}
			}
		}
	}
	a.missions[key] = d
	return d
}

// installAnswer is the game's test of a mission number over the install root; with none readable it holds every file-named map back.
func (a *app) installAnswer(root string) func(n int) error {
	if root != "" && a.infos[root].Valid() {
		if h, err := campaignset.Open(root); err == nil {
			return h.Answer
		}
	}
	return func(int) error { return errors.ErrUnsupported }
}

// missionRow is one line of the mission list: a mission of the mod id, or a line
// that names the mod or says why its missions cannot be read.
type missionRow struct {
	id      string
	text    string
	mission bool
	number  int
	err     error
}

// missionRows are the missions of the mods the shown game runs with. More than
// one mod with missions is named above its own; the name of a single one is
// returned beside the rows.
func (a *app) missionRows() (rows []missionRow, single string) {
	if a.s.Mods[a.tab].Plain {
		return nil, ""
	}
	// The last mod to name a number owns it, even when it switches it off.
	taken := map[int]bool{}
	named := 0
	for _, m := range slices.Backward(a.modRows()) {
		if !m.enabled || m.problem != "" {
			continue
		}
		d := a.missionsOf(m.id)
		name := missionRow{id: m.id, text: m.title, err: d.err}
		if d.err != nil {
			name.text = a.t(cMissionsToml, a.errText(d.err))
		} else {
			for _, n := range d.off {
				taken[n] = true
			}
			before := len(rows)
			for _, one := range slices.Backward(d.list) {
				if !taken[one.Number] {
					rows = append(rows, missionRow{id: m.id, text: a.missionLabel(one), mission: true, number: one.Number})
					taken[one.Number] = true
				}
			}
			if len(rows) == before {
				continue
			}
		}
		named++
		rows = append(rows, name)
	}
	slices.Reverse(rows)
	if named == 1 && rows[0].err == nil {
		return rows[1:], rows[0].text
	}
	return rows, ""
}

// missionLabel is a mission as its row of the mission list shows it: the
// number and the title the mod's strings give it in the language of the base,
// or its map file for a file-form mission.
func (a *app) missionLabel(m mod.Mission) string {
	if m.ByFileName() {
		return fmt.Sprintf("%d. %s", m.Number, a.t(cMissionByName, m.Map))
	}
	return strings.TrimSpace(fmt.Sprintf("%d. %s", m.Number, m.Title))
}

// chosenMission is the mission Start names and the mod it is of: the one chosen
// while the list still shows it, else the first of the list.
func (a *app) chosenMission() (id string, number int, ok bool) {
	rows, _ := a.missionRows()
	for _, m := range rows {
		if m.mission && m.id == a.selMissionMod && m.number == a.selMission {
			return m.id, m.number, true
		}
		if m.mission && !ok {
			id, number, ok = m.id, m.number, true
		}
	}
	return id, number, ok
}

// declaredSetts is what reading a mod's settings.toml gave.
type declaredSetts struct {
	list []mod.Setting
	err  error
}

// settingsOf returns the settings the mod id declares, read once per scan.
func (a *app) settingsOf(id string) ([]mod.Setting, error) {
	if d, ok := a.declared[id]; ok {
		return d.list, d.err
	}
	var d declaredSetts
	found := false
	for _, e := range a.scan {
		if e.Folder == id && e.Err == nil {
			d.list, d.err = mod.LoadSettings(e.Dir, e.Manifest.API)
			d.list = slices.DeleteFunc(d.list, func(s mod.Setting) bool { return s.Scope != "" })
			found = true
		}
	}
	if !found {
		d.err = captionErr(cModNoFolder, id)
	}
	a.declared[id] = d
	return d.list, d.err
}

// panelMod is the mod whose settings are shown, while it is listed.
func (a *app) panelMod() (string, bool) {
	return a.selMod, slices.ContainsFunc(a.modRows(), func(r modRow) bool { return r.id == a.selMod })
}

// lang is the language of the starter's own words: the one the player chose,
// else the selected base's, else the computer's, also for a base whose language
// cannot be read.
func (a *app) lang() string {
	if a.s.Language != "" {
		return a.s.Language
	}
	if root, ok := a.selectedRoot(); ok {
		if l, ok := locale.ByEntry(a.infos[root].Language); ok {
			return l.Code
		}
	}
	return a.computer
}

// baseLang is the language of the folder b, as a label language: the locale code
// of its language entry, else the reference language.
func (a *app) baseLang(b base) string {
	if l, ok := locale.ByEntry(a.infos[b.Path].Language); ok {
		return l.Code
	}
	return locale.Fallback
}

// settingText is the text a setting shows: the stored value, else its default.
func (a *app) settingText(id string, st mod.Setting) string {
	if v, ok := a.s.modValue(id, st.Key); ok {
		return v
	}
	return st.Default.String()
}

// modStart is what the game starts with when mods are the enabled ones.
func (a *app) modStart(mods []string) (launch.ModStart, error) {
	flags, err := launch.SettingFlags(mods, func(id string) ([]mod.Setting, error) {
		decl, err := a.settingsOf(id)
		if err != nil {
			return nil, captionErr(cModError, id, a.errText(err))
		}
		return decl, nil
	}, a.s.modValue)
	return launch.ModStart{IDs: mods, Folder: starterPath(a.s.modsDir(a.selfDir())), Settings: flags}, err
}

func (a *app) selectedRoot() (string, bool) { return a.s.basePath(a.s.LastBase) }

// selected is the selected folder, blank when there is none.
func (a *app) selected() base {
	for _, b := range a.s.Bases {
		if launch.SameBaseKey(b.Key, a.s.LastBase) {
			return b
		}
	}
	return base{}
}

// panelSettings is the panel's mod and its declared settings, when the panel
// shows any.
func (a *app) panelSettings() (string, []mod.Setting, bool) {
	id, ok := a.panelMod()
	if !ok {
		return "", nil, false
	}
	decl, err := a.settingsOf(id)
	return id, decl, err == nil && len(decl) > 0
}

// modRows are the mods of the shown game.
func (a *app) modRows() []modRow { return a.modRowsOn(a.tab) }

// modRowsOn lists the ticked mods of a game in the load order mod.Order gives
// them on its folder, each numbered and with the refusals that stand on it; then
// the ticked mods that cannot be read, by name; then the others by name, each
// with the refusals mod.Fit raises for it, and none that is made for the other
// game. Without a folder nothing is ordered or refused.
func (a *app) modRowsOn(game int) []modRow {
	b, haveBase := a.gameBase(game)
	baseID := a.infos[b.Path].BaseID()
	if a.scanDir != a.s.modsDir(a.selfDir()) {
		a.rescan()
	}
	byID := map[string]mod.Entry{}
	for _, e := range a.scan {
		byID[e.Folder] = e
	}
	var unusable []string
	for _, id := range slices.Sorted(slices.Values(a.s.Mods[game].On)) {
		if e, ok := byID[id]; !ok || e.Err != nil {
			unusable = append(unusable, id)
		}
	}
	describe := func(e mod.Entry, refused []mod.Refusal) modRow {
		if e.Err != nil {
			return modRow{id: e.Folder, title: e.Folder, problem: e.Err.Error(), why: e.Err.Error}
		}
		m := e.Manifest
		r := modRow{id: e.Folder, title: strings.TrimSpace(m.Title + " " + m.Version), about: m.Description,
			full: strings.TrimSpace(fmt.Sprintf("%s %s (%s) %s", m.ID, m.Version, strings.Join(m.AppliesTo, ", "), m.Description))}
		if len(refused) > 0 {
			r.why = func() string {
				var why []string
				for _, f := range refused {
					why = append(why, a.refusalText(e.Folder, f, unusable))
				}
				return strings.Join(why, "; ")
			}
			r.refusal = r.why()
		}
		return r
	}
	var usable []mod.Entry
	for _, id := range slices.Sorted(slices.Values(a.s.Mods[game].On)) {
		if e, ok := byID[id]; ok && e.Err == nil {
			usable = append(usable, e)
		}
	}
	order := mod.Ordering{Mods: usable}
	if haveBase {
		order = mod.Order(usable, baseID)
	}
	var rows []modRow
	for i, e := range order.Mods {
		r := describe(e, order.Of(e.Folder))
		r.enabled = true
		if haveBase {
			r.order = i + 1
		}
		rows = append(rows, r)
	}
	for _, id := range unusable {
		r := modRow{id: id, title: id, problem: a.t(cProblemMissing), why: func() string { return a.t(cProblemMissing) }}
		if e, ok := byID[id]; ok {
			r = describe(e, nil)
		}
		r.enabled = true
		rows = append(rows, r)
	}
	for _, e := range a.scan {
		if a.s.modEnabled(game, e.Folder) || mod.Foreign(e, basepkg.ModNamesOf(basepkg.Games()[game])) {
			continue
		}
		var refused []mod.Refusal
		if haveBase && e.Err == nil {
			refused = mod.Fit(e.Manifest, baseID)
		}
		rows = append(rows, describe(e, refused))
	}
	return rows
}

// refusalText is a refusal as the row of mod id shows it, in the language of
// the selected base, with the mods and values it names as data. unusable lists
// the enabled mods that cannot be read or are missing: a requirement on one of
// them is worded as such, not as a mod that is not enabled.
func (a *app) refusalText(id string, r mod.Refusal, unusable []string) string {
	switch r.Kind {
	case mod.RefusedAPI:
		return a.t(cRefusedAPI, r.API, mod.SupportedAPI)
	case mod.RefusedBase:
		return a.t(cRefusedBase, r.Base)
	case mod.RefusedConflict:
		return a.t(cRefusedConflict, r.Other)
	case mod.RefusedRequirementMissing:
		if slices.Contains(unusable, r.Other) {
			return a.t(cRefusedUnusable, r.Other)
		}
		return a.t(cRefusedMissing, r.Other)
	case mod.RefusedRequirementVersion:
		return a.t(cRefusedVersion, r.Requirement, r.Version)
	case mod.RefusedCycle:
		var others []string
		for _, c := range r.Cycle {
			if c != id {
				others = append(others, c)
			}
		}
		return a.t(cRefusedCycle, strings.Join(others, ", "))
	case mod.RefusedManifest:
		return a.t(cRefusedManifest, r.Error())
	}
	return a.t(cRefusedUnreadable, r.Requirement)
}

// layout is the window's content.
func (a *app) layout() []item {
	p := &paper{a: a}
	if a.view == viewFront {
		a.frontLayout(p)
	} else {
		a.sheetLayout(p)
	}
	if a.starting() {
		w := versionWord.at(versionLeft, startingLine)
		w.side, w.look = left, lookPale
		p.put(w, a.t(cStarting), startingWide, action{}, image.Rectangle{})
	}
	return p.items
}

// versionUnknown is what gameVersion holds until the game program has told its
// version.
const versionUnknown = "unknown"

// onOff is the caption of a switch.
func (a *app) onOff(b bool) string {
	if b {
		return a.t(cOn)
	}
	return a.t(cOff)
}

// valueText is the value s of the row st as its button shows it: the
// option's caption in the caption language, a value without one as it is.
func (a *app) valueText(st launch.Setting, v optionView, s string) string {
	if i, ok := st.Index(s); ok && i < len(v.values) && v.values[i] != "" {
		return a.t(v.values[i])
	}
	return s
}

// command is the line that starts the game in the folder b.
func (a *app) command(b base) (string, error) {
	args, err := a.gameArgs(b, false, "")
	if err != nil {
		return "", err
	}
	return filepath.Base(a.s.gameExecutable(a.selfPath, a.goos)) + " " + quoteArgs(args), nil
}

func quoteArgs(args []string) string {
	out := make([]string, len(args))
	for i, s := range args {
		if s == "" || strings.ContainsAny(s, " \t\"") {
			s = `"` + s + `"`
		}
		out[i] = s
	}
	return strings.Join(out, " ")
}

// apply does what a choice says and keeps what that changed.
func (a *app) apply(act action) {
	if a.folderDialogResults != nil || a.waits(act) {
		return
	}
	sure := a.sure
	a.sure, a.dirty = action{}, true
	if (act.kind == aDefaults || act.kind == aSettingReset) && sure != act {
		a.sure = act // it is asked for a second click
		return
	}
	defer a.keep()
	if len(a.failures) > 0 && (act.kind == aCloseNote || act.kind == aBack || act.kind == aFrontSettings && a.failures[0].report == "") {
		a.failures = a.failures[1:]
		if act.kind == aCloseNote {
			return
		}
	}
	if a.stepOption(act.kind) {
		return
	}
	switch act.kind {
	case aChooseBase:
		ask := baseFolderChoice
		ask.field, ask.game, a.front.want = fFolder0+fieldID(act.i), frontGames[act.i].name, act.i+1
		a.chooseFolder(ask)
	case aChooseMods:
		a.chooseFolder(modsFolderChoice)
	case aTakeFound:
		a.front.want = act.i + 1
		a.takeFolder(a.foundInstall(act.i))
	case aFocus:
		a.open(fieldID(act.i))
	case aDown:
		a.stepField(fieldID(act.i), -1)
	case aUp:
		a.stepField(fieldID(act.i), 1)
	case aSelectBase:
		if act.i < len(a.s.Bases) {
			b := a.s.Bases[act.i]
			game := a.gameIndex(b)
			a.reinspect(b.Path)
			if info := a.infos[b.Path]; info.Valid() {
				a.look[game] = ""
				a.selectBase(b.Key)
				a.ok(cText, worded(func() string { return a.baseNote(info) }))
			} else {
				a.look[game], a.front.told = b.Path, false
			}
		}
	case aRemoveBase:
		if act.i < len(a.s.Bases) {
			a.removeBase(a.s.Bases[act.i])
		}
	case aShowMod:
		if rows := a.modRows(); act.i < len(rows) {
			a.selectMod(rows[act.i].id)
		}
	case aToggleMod:
		rows := a.modRows()
		if act.i < len(rows) {
			if r := rows[act.i]; r.enabled || r.problem == "" {
				a.s.toggleMod(a.tab, r.id)
				if a.front.byKey && a.front.hot == act {
					a.follow(r.id)
				}
			} else {
				a.fail(cModCannotEnable, r.id, r.why)
			}
		}
	case aPlain:
		a.s.Mods[a.tab].Plain = act.i == 1
	case aSetUp:
		a.setUp(act.i)
	case aTab:
		a.tab, a.scroll[a.view] = act.i, 0
	case aSettingsTab:
		a.allTab = act.i
	case aSettingCycle:
		a.cycleSetting(act.i)
	case aSettingReset:
		if id, ok := a.panelMod(); ok {
			a.s.resetMod(id)
		}
	case aDefaults:
		a.defaultOptions()
	case aRescan:
		a.rescan()
		a.ok(cModsFound, len(a.scan), a.s.modsDir(a.selfDir()))
	case aCloseOnPlay:
		a.s.CloseOnPlay = !a.s.CloseOnPlay
	case aSelectMission:
		if rows, _ := a.missionRows(); act.i < len(rows) {
			a.selMission, a.selMissionMod = rows[act.i].number, rows[act.i].id
		}
	case aStartMission:
		if _, n, ok := a.chosenMission(); ok {
			b, _ := a.gameBase(a.tab)
			a.selectBase(b.Key)
			a.start(strconv.Itoa(n))
		} else {
			a.fail(cCannotPlay, captionErr(cSelectMission))
		}
	case aCheck:
		a.setView(viewCheck)
		a.check()
	case aOpenReport:
		a.openReportFolder()
	case aAllSettings:
		a.setView(viewAllSettings)
	case aAbout:
		a.readNotices()
		a.setView(viewAbout)
	case aBack:
		a.back()
	default:
		a.applyFront(act)
	}
}

// setView goes to the page v, its list at the top.
func (a *app) setView(v viewKind) {
	a.scroll[v] = 0
	a.show(v)
}

// show shows the page v and drops the focus, which may sit on a field v does not
// show.
func (a *app) show(v viewKind) {
	if a.view == viewCheck && v != viewCheck {
		a.checkProbe++
		a.checkCmd = ""
		switch a.said.id {
		case cRunningCheck, cCheckPassed, cCheckFailed, cCannotCheck:
			a.status, a.statusBad, a.front.told = "", false, false
			a.printed(nil)
		}
	}
	a.front.noted, a.front.hot, a.front.at = true, action{}, image.Pt(-1, -1)
	a.view, a.focus, a.sure, a.dirty = v, fNone, action{}, true
	a.endPress()
	a.look = [frontGameCount]string{}
	switch v {
	case viewSettings:
		for _, b := range a.s.Bases {
			a.reinspect(b.Path)
		}
	case viewAbout:
		a.about[0], a.about[1] = a.profileFolders()
	}
}

// back goes to the page the shown one was opened from.
func (a *app) back() { a.show(pageUp[a.view]) }

// showGames opens a page of the games' lists on the selected game, or on one
// that has a folder.
func (a *app) showGames(v viewKind) {
	a.tab = a.gameIndex(a.selected())
	for i := range frontGames {
		if _, ok := a.gameBase(a.tab); !ok {
			a.tab = i
		}
	}
	a.setView(v)
}

func (a *app) selectMod(id string) {
	if id != a.selMod {
		a.selMod, a.details = id, listState{}
	}
}

// setUp shows the settings of the mod in row i.
func (a *app) setUp(i int) {
	if rows := a.modRows(); i < len(rows) {
		a.selectMod(rows[i].id)
		a.setView(viewModSettings)
	}
}

// removeBase forgets the folder b. Another folder of its game takes its place.
func (a *app) removeBase(b base) {
	game := a.gameIndex(b)
	a.look[game] = ""
	a.s.removeBase(b.Key)
	if launch.SameBaseKey(a.s.LastOf[game], b.Key) {
		a.s.LastOf[game] = ""
	}
	if !launch.SameBaseKey(a.s.LastBase, b.Key) {
		return
	}
	a.s.LastBase = ""
	next, ok := a.gameBase(game)
	if !ok || !a.infos[next.Path].Valid() {
		next = a.there(game)
	}
	if next.Key != "" {
		a.selectBase(next.Key)
	}
}

func (a *app) follow(id string) {
	if i := slices.IndexFunc(a.modRows(), func(r modRow) bool { return r.id == id }); i >= 0 {
		a.front.hot.i = i
		a.scroll[a.view] = max(min(a.scroll[a.view], i), i-a.list.shown+1)
	}
}

func (a *app) there(game int) (out base) {
	for _, b := range a.s.Bases {
		if a.infos[b.Path].Valid() && (out.Key == "" || a.gameIndex(b) == game && a.gameIndex(out) != game) {
			out = b
		}
	}
	return out
}

// cycleSetting flips the shown mod's bool setting i, an index into its mod's
// declarations, or steps the choice setting to its next choice.
func (a *app) cycleSetting(i int) {
	id, decl, ok := a.panelSettings()
	if !ok || i < 0 || i >= len(decl) {
		return
	}
	st := decl[i]
	cur := a.settingText(id, st)
	next := ""
	switch st.Kind {
	case mod.KindBool:
		v, perr := st.Parse(cur)
		next = launch.FormatBool(perr != nil || !v.Bool)
	case mod.KindChoice:
		next = st.Choices[0]
		for k, c := range st.Choices {
			if c == cur && k+1 < len(st.Choices) {
				next = st.Choices[k+1]
			}
		}
	default:
		return
	}
	*a.s.modValuePtr(id, st.Key, st.Default.String()) = next
}

// folderFit is the folder text names, looked at anew, and what is wrong with it.
func (a *app) folderFit(text string) (string, error) {
	path := strings.Trim(strings.TrimSpace(text), `"`)
	if path == "" {
		return "", captionErr(cTypeFolder)
	}
	if st, err := os.Stat(path); err != nil || !st.IsDir() {
		return "", captionErr(cNotFolder, path)
	}
	path = starterPath(path)
	if a.reinspect(path); !a.infos[path].Valid() {
		return path, captionErr(cFolderNotTaken, path)
	}
	return path, nil
}

// typed appends typed text to the open field.
func (a *app) typed(s string) {
	if a.folderDialogResults != nil || s == "" || a.focus == fNone {
		return
	}
	before := a.draft
	a.draft = widgetkit.EditText(widgetkit.TextInputState{Text: a.draft}, widgetkit.TextInputKeys{Typed: s},
		widgetkit.TextInputRules{AppendOnly: true, SplitLineBreaks: true}).Text
	if a.draft != before {
		a.dirty, a.front.told, a.wrong = true, false, nil
	}
}

// backspace removes the open field's last character.
func (a *app) backspace() {
	if a.folderDialogResults != nil || a.focus == fNone || a.draft == "" {
		return
	}
	a.draft = widgetkit.EditText(widgetkit.TextInputState{Text: a.draft}, widgetkit.TextInputKeys{Backspace: true},
		widgetkit.TextInputRules{AppendOnly: true, SplitLineBreaks: true}).Text
	a.dirty, a.front.told, a.wrong = true, false, nil
}

// mayClose takes the open field; false keeps the window once.
func (a *app) mayClose() bool {
	f, ok := a.fieldOf(a.focus)
	if a.folderDialogResults != nil || !ok {
		return true
	}
	said := a.status
	if a.takeField() {
		return !a.statusBad || a.status == said
	}
	err := f.check(strings.TrimSpace(a.draft))
	a.focus = fNone
	a.fail(cText, err)
	return false
}

// escape goes back by one: an open field gets its old value, then a question, a
// message and the page are left.
func (a *app) escape() {
	if a.folderDialogResults != nil {
		return
	}
	a.dirty = true
	a.endPress()
	switch {
	case a.focus != fNone:
		a.focus = fNone
	case a.sure.kind != aNone:
		a.sure = action{}
	case a.view == viewFront || a.message() != nil:
		a.apply(action{kind: aCloseNote})
	default:
		a.back()
	}
}

// pasteText pastes the first line of the clipboard into the open field.
func (a *app) pasteText() {
	if a.folderDialogResults != nil || a.focus == fNone || a.deps.paste == nil {
		return
	}
	s := a.deps.paste()
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	if a.focus == fModsDir || a.focus == fSaves || a.focus == fAgainrom || a.focus >= fFolder0 && a.focus < fSetting0 {
		s = strings.TrimSpace(s)
		if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
			s = s[1 : len(s)-1]
		}
	}
	a.typed(s)
}

// wheel scrolls the list of the shown page by lines.
func (a *app) wheel(lines int) {
	a.scrollBy(a.view == viewMods && a.details.shown > 0 && a.front.at.In(modPanel), lines)
}

func (a *app) scrolling(details bool) listState {
	if details {
		return a.details
	}
	return a.list
}

func (a *app) scrollBy(details bool, lines int) {
	a.endPress()
	l := a.scrolling(details)
	if a.folderDialogResults != nil || !l.moves(lines) || !a.takeField() {
		return
	}
	a.scrollTo(details, l.top+lines)
}

func (a *app) scrollTo(details bool, top int) {
	l := a.scrolling(details)
	top = widgetkit.ListTop(top, l.all, l.shown)
	if details {
		a.details.top = top
	} else {
		a.scroll[a.view], a.list.top = top, top
	}
	a.dirty = true
}

// page scrolls the list by as many rows as it shows but one.
func (a *app) page(by int) { a.scrollBy(false, by*a.list.pageStep()) }

// writeSettings stores the settings in starter.ini through its one writer,
// launch.WriteStarterINI: keep calls it, and so does a start of the game, so
// the game and the next starter read the list of mods the player just played
// with. It reads the file again and stores only what this window changed. A
// file that cannot be read is left as it is, and a new one takes its place whole.
func (a *app) writeSettings() error {
	a.s.Game = a.gameIndex(a.selected())

	was, err := hostfile.Look(a.iniPath)
	if err != nil {
		return err
	}
	f, _, now, err := readSettings(a.iniPath)
	if err != nil {
		return err
	}
	// A folder added here takes a key no other folder has in the file. A row
	// of the file that this window removed holds its key no longer.
	last := a.s.LastBase
	kept := loadSettings(a.file)
	now.Bases = slices.DeleteFunc(now.Bases, func(b base) bool { return kept.hasPath(b.Path) && !a.s.hasPath(b.Path) })
	for i, b := range a.s.Bases {
		if path, old := a.file.Get(secBases, b.Key); old && launch.SameFolder(path, b.Path) {
			continue
		}
		a.s.Bases[i].Key = now.addBase(b.Path)
		a.s.moveBase(b.Key, a.s.Bases[i].Key)
		if last == b.Key {
			a.s.LastBase = a.s.Bases[i].Key
		}
		for g, key := range a.s.LastOf {
			if key == b.Key {
				a.s.LastOf[g] = a.s.Bases[i].Key
			}
		}
	}
	before := a.file
	if len(f.Sections()) == 0 {
		before, _ = ini.Parse(nil) // the file is gone or empty: it gets every setting
	}
	a.splitSharedMods(&now)
	a.s.storeChanges(f, before, now)
	if err := launch.WriteStarterINI(a.iniPath, f, was); errors.Is(err, hostfile.ErrChanged) {
		return captionErr(cSettingsChanged, a.iniPath)
	} else if err != nil {
		return err
	}
	if a.saveErr != nil {
		a.saveErr = nil
		if a.statusBad && a.said.id == cSaveFailed {
			a.status, a.statusBad, a.dirty = "", false, true
		}
	}
	if !a.unread {
		a.file = a.s.file()
		a.kept = a.file.Bytes()
		return nil
	}
	// The games, mods and folders the first read could not give come back.
	a.unread = false
	a.take(loadSettings(f))
	a.rescan()
	return nil
}

// launchPlan resolves the executable and arguments for a launch or a check of the
// folder b and reports why they cannot be had. mission, when not blank, is the
// mission the launch names in place of the mission setting.
func (a *app) launchPlan(b base, check bool, mission string) (string, []string, error) {
	if b.Path == "" {
		return "", nil, captionErr(cNoBaseSelected)
	}
	a.reinspect(b.Path)
	if info := a.infos[b.Path]; !info.Valid() {
		a.explain(b.Path)
		return "", nil, notInstall(b.Key, info)
	}
	if game := a.gameIndex(b); !a.s.Mods[game].Plain {
		rows := a.modRowsOn(game)
		for _, bad := range []func(modRow) string{func(m modRow) string { return m.problem }, func(m modRow) string { return m.refusal }} {
			for _, m := range rows {
				if m.enabled && bad(m) != "" {
					return "", nil, captionErr(cModUnusable, m.id, m.why)
				}
			}
		}
	}
	args, err := a.gameArgs(b, check, mission)
	if err != nil {
		return "", nil, err
	}
	exe := a.s.gameExecutable(a.selfPath, a.goos)
	if !fileExists(exe) {
		return "", nil, captionErr(cGameNotFound, exe)
	}
	return exe, args, nil
}

// gameArgs is the game's argument list for b; mission as launchPlan takes it.
func (a *app) gameArgs(b base, check bool, mission string) ([]string, error) {
	mods, err := a.modStart(a.s.Mods[a.gameIndex(b)].Active())
	if err != nil {
		return nil, err
	}
	g := gameLaunch{Root: starterPath(b.Path), ModStart: mods, Mission: mission, Check: check}
	if id := a.infos[b.Path].Base.ID(); basepkg.Nameable(id) {
		g.Base = id
	}
	return a.s.launchArgs(g)
}

// play starts the game as the settings say.
func (a *app) play() { a.start("") }

// start starts the game: on the mission when one is named, else as the
// settings say. The settings are written first, so the enabled list the game
// was started with is the one starter.ini holds, unless another window
// changed that list meanwhile; a failed write is reported
// and does not hold the game back.
func (a *app) start(mission string) {
	if a.unread {
		// Try the file once more, so the game starts with what it holds; a
		// second failure is reported by the write below.
		_ = a.writeSettings()
	}
	exe, args, err := a.launchPlan(a.selected(), false, mission)
	if err != nil {
		a.fail(cCannotPlay, err)
		return
	}
	written := a.writeSettings()
	closeOnPlay := written == nil && a.s.CloseOnPlay
	failed := a.gameFailed
	if closeOnPlay {
		failed = nil
	}
	if err := a.deps.start(exe, args, failed); err != nil {
		a.fail(cCannotStart, exe, err)
		return
	}
	a.launched(true)
	root, _ := a.selectedRoot()
	if untested(a.infos[root]) {
		a.ok(cStartedUntried, filepath.Base(exe))
		a.explainBase()
	} else {
		a.ok(cStarted, filepath.Base(exe))
	}
	if written != nil {
		a.saveFailed(written)
	}
	a.closing = closeOnPlay
}

// gameFailed takes, off the interface thread, the last error line of a program
// the starter started.
func (a *app) gameFailed(line string) { a.results <- result{kind: "failed", output: line} }

// showFailure says what a started program ended on and, when it left a crash
// report, names the file under the status line and offers its folder.
func (a *app) showFailure(output string) {
	line, report, _ := strings.Cut(output, "\n")
	a.failures = append(a.failures, programFailure{line: line, report: report})
	a.launched(false)
}

func (a *app) openReportFolder() {
	if len(a.failures) > 0 && a.failures[0].report != "" {
		f := &a.failures[0]
		f.openErr = launch.OpenFolder(a.goos, filepath.Dir(f.report))
	}
}

// check asks the game to look at the shown game's folder and mods.
func (a *app) check() {
	a.checkProbe++
	a.checkCmd = ""
	probe := a.checkProbe
	b, _ := a.gameBase(a.tab)
	a.printed(nil)
	exe, args, err := a.launchPlan(b, true, "")
	a.checkCmd, _ = a.command(b)
	if err != nil {
		a.fail(cCannotCheck, err)
		return
	}
	a.ok(cRunningCheck, filepath.Base(exe))
	a.deps.async(func() {
		out, err := a.deps.run(exe, args)
		a.results <- result{kind: "check", probe: probe, output: out, err: err}
	})
}

// editorBase is the install the map editor starts over, which gives it its
// language and its letters: the selected one, else the first usable one of a
// game. The editor finds the other games' folders itself. With none usable the
// answer says what is wrong with the first.
func (a *app) editorBase() (base, error) {
	var tried []base
	try := func(b base) bool {
		if b.Path == "" || slices.Contains(tried, b) {
			return false
		}
		tried = append(tried, b)
		a.reinspect(b.Path)
		return a.infos[b.Path].Valid()
	}
	if b := a.selected(); try(b) {
		return b, nil
	}
	for i := range frontGames {
		if b, ok := a.gameBase(i); ok && try(b) {
			return b, nil
		}
	}
	if len(tried) == 0 {
		return base{}, captionErr(cNoBaseSelected)
	}
	a.explain(tried[0].Path)
	return base{}, notInstall(tried[0].Key, a.infos[tried[0].Path])
}

// mapEditorPlan resolves the map editor beside this program, the install it
// starts over, its arguments and the arguments of its map list check, and
// reports why they cannot be had.
func (a *app) mapEditorPlan() (exe string, over base, start, check []string, err error) {
	if over, err = a.editorBase(); err != nil {
		return "", base{}, nil, nil, err
	}
	exe = editorExecutable(a.selfPath, a.goos)
	if !fileExists(exe) {
		return "", base{}, nil, nil, captionErr(cEditorNotFound, exe)
	}
	root, cwd := starterPath(over.Path), starterPath(".")
	if start, err = editorArgs(root, cwd, false); err == nil {
		check, err = editorArgs(root, cwd, true)
	}
	if err != nil {
		return "", base{}, nil, nil, refusalErr(err)
	}
	return exe, over, start, check, nil
}

// The editor resolves relative mods folders from the starter's working directory.
func editorArgs(root, cwd string, list bool) ([]string, error) {
	return launch.Editor.Build(launch.One(func(st launch.Setting) string {
		switch st.Key {
		case launch.EditorMode.Key:
			return launch.FormatBool(true)
		case launch.EditorAssets.Key:
			return root
		case launch.EditorStarterDir.Key:
			return cwd
		case launch.EditorList.Key:
			return launch.FormatBool(list)
		}
		return st.Load("")
	}))
}

// openMapEditor first runs the map editor's map list on the install the editor
// starts over, which loads it as the window would and exits; poll starts the editor
// the way Play starts the game when the list passed, and otherwise shows the
// editor's own error output, which a window started without a console loses.
func (a *app) openMapEditor() {
	if a.launch.checking {
		return
	}
	exe, over, args, check, err := a.mapEditorPlan()
	if err != nil {
		a.fail(cCannotOpenEditor, err)
		return
	}
	a.ok(cCheckingEditor, filepath.Base(exe), over.Key)
	a.printed(nil)
	a.launched(true)
	a.launch.checking = true
	a.deps.async(func() {
		out, err := a.deps.run(exe, check)
		a.results <- result{kind: "editor", output: out, err: err, launch: append([]string{exe}, args...)}
	})
}

// startMapEditor takes in the map list check of openMapEditor.
func (a *app) startMapEditor(r result) {
	a.launched(false)
	exe := r.launch[0]
	if r.err != nil {
		a.printed(outputOf(r))
		a.fail(cEditorCannotOpen, r.err)
		return
	}
	if err := a.deps.start(exe, r.launch[1:], a.gameFailed); err != nil {
		a.fail(cCannotStart, exe, err)
		return
	}
	a.launched(true)
	a.ok(cStarted, filepath.Base(exe))
}

// probeVersion asks the game program for its version line.
func (a *app) probeVersion() {
	exe := a.s.gameExecutable(a.selfPath, a.goos)
	a.versionProbe++
	probe := a.versionProbe
	a.versionProgram = a.s.Againrom
	a.setGameVersion("")
	if !fileExists(exe) {
		return
	}
	a.deps.async(func() {
		args, _ := launch.Version.Args(launch.FormatBool(true))
		out, err := a.deps.run(exe, args)
		a.results <- result{kind: "version", probe: probe, output: out, err: err}
	})
}

func (a *app) displayVersion() string {
	if a.versionProgram != a.s.Againrom || a.gameVersion == versionUnknown {
		return a.t(cUnknown)
	}
	return a.gameVersion
}

func (a *app) setGameVersion(line string) {
	v := versionUnknown
	if f := strings.Fields(line); len(f) >= 2 && f[0] == "againrom" {
		v = strings.Join(f[1:], " ")
	}
	if v != a.gameVersion {
		a.gameVersion, a.dirty = v, true
	}
}

// poll takes in the results of finished background work.
func (a *app) poll() {
	if !a.launch.until.IsZero() && !a.now().Before(a.launch.until) {
		a.launch.until, a.dirty = time.Time{}, true
	}
	for {
		select {
		case r := <-a.results:
			switch r.kind {
			case "version":
				if r.probe != a.versionProbe {
					continue
				}
				if r.err != nil {
					r.output = ""
				}
				a.setGameVersion(strings.TrimSpace(r.output))
			case "check":
				if r.probe != a.checkProbe {
					continue
				}
				a.printed(outputOf(r))
				if r.err != nil {
					a.fail(cCheckFailed, r.err)
				} else {
					a.ok(cCheckPassed)
				}
				a.dirty = true
			case "editor":
				a.startMapEditor(r)
			case "failed":
				a.showFailure(r.output)
			case "art":
				a.takeArt(r.art)
			}
		default:
			a.readArt()
			return
		}
	}
}

// outputOf is a program's output as the window's lines.
func outputOf(r result) []string {
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(r.output, "\r\n", "\n"), "\n"), "\n")
	if r.err != nil && len(lines) > 1 {
		reason := lines[len(lines)-1]
		copy(lines[1:], lines)
		lines[0] = reason
	}
	return lines
}

// takeDirty reports whether the image needs redrawing, and clears the flag.
func (a *app) takeDirty() bool {
	d := a.dirty
	a.dirty = false
	return d
}

// installLang names the language of an install: in the starter's words where
// there is one, else as its entry reads.
func (a *app) installLang(info installinfo.Info) string {
	i := slices.IndexFunc(locale.All(), func(l locale.Locale) bool { return l.Entry == info.Language })
	if i >= 0 && i < len(installLangs) {
		return a.t(installLangs[i])
	}
	return info.Language
}

// installLangs are the languages of the installs in the order of locale.All.
var installLangs = [...]captionID{cInstallEN, cInstallRU}

// folderState is a folder that can be used in a few words.
func (a *app) folderState(info installinfo.Info) string {
	s := a.t(cFolderFine, a.installLang(info))
	if m := info.Base; m.Profile.Known() && !m.Exact {
		s += a.t(cUnrecognised)
	}
	if hasLimits(info.Base.Profile) {
		s += a.t(cHasLimits)
	}
	return s
}

func hasLimits(p basepkg.Profile) bool {
	l := p.Limits
	return l.NoCharacterGeneration || len(l.Notes) != 0
}

// baseNote is the status line a selected or added base gets: the profile and
// each limit the profile states.
func (a *app) baseNote(info installinfo.Info) string {
	m := info.Base
	if !m.Profile.Known() {
		return a.t(cInstallOf, a.installLang(info))
	}
	head := m.Profile.ID + " (" + m.Profile.Title + "; "
	parts := []string{m.String()}
	if how, ok := strings.CutPrefix(strings.TrimSuffix(m.String(), ")"), head); ok {
		parts[0] = m.Profile.ID + " (" + a.baseText(m.Profile.Title) + "; " + a.baseText(how) + ")"
	}
	l := m.Profile.Limits
	if l.NoCharacterGeneration {
		parts = append(parts, a.t(cNoCharGen, m.Profile.Mission()))
	}
	for _, n := range l.Notes {
		parts = append(parts, a.baseText(n))
	}
	return strings.Join(parts, "; ")
}
