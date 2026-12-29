package game

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/herokind"
	"againrom/pkg/hostfile"
	"againrom/pkg/launch"
	"againrom/pkg/locale"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
	"againrom/pkg/words"
)

// TestPlayModID is the id of the map editor's test mod. Its mods folder is
// TestPlayModID in the editor's player profile, and the mod is the folder of
// the same name inside it.
const TestPlayModID = "testplay"

// testPlayMap and testPlayTexts are where a package or test mod written
// before the place rule (mod.MissionPlace) held the map and the mission's
// text pages; the ownership record still admits them, and Save moves them.
const (
	testPlayMap         = "mission/map.alm"
	testPlayMapExtended = "mission/map" + extendedMapExt
	testPlayTexts       = "mission/text"
)

// TestPlayHost is what the map editor's test play takes from its program: the
// player profile the test mod is written under, the game program and the
// launch that starts it.
type TestPlayHost struct {
	// Profile resolves the editor's player profile when a test play writes.
	Profile func() (RuntimeProfile, error)
	// Game is the game program a test play starts.
	Game string
	// Start launches program with args and returns without waiting.
	Start func(program string, args []string) error
	// ModsFolder is the initial folder for creating mods.
	ModsFolder string
	// StarterMods reads the current folder, active mods and settings together.
	StarterMods func(game string) launch.StarterMods
	// Installs is the game roots the starter lists, read when asked; the
	// main page picks one whose game is not the editor's into second-game.
	Installs func() []string
}

// SetTestPlay names the host of the editor's test play.
func (x *MapInspector) SetTestPlay(h TestPlayHost) { x.testPlay = &h }

// TestPlay writes the map as it now stands into the editor's test mod and
// starts the game in that mission. Nothing is written and nothing starts when
// the report holds an error, the install is not the first game's, or the game
// program is missing. It answers the line the window shows.
func (s *mapInspectionEdits) TestPlay() (_ string, said error) {
	defer s.worded(&said)
	return s.testPlayWith(nil, 0)
}

// testPlayWith is TestPlay with the party the test mission declares: party,
// or the open package's own when party is nil. A chosen party plays for the
// hero of kind hero alone. All of it is written into the test mod alone; the
// open package keeps its own.
func (s *mapInspectionEdits) testPlayWith(party []mod.GuestMember, hero herokind.Kind) (string, error) {
	x := s.inspector
	h := x.testPlay
	if h == nil {
		return "", wordErr("editor.err.tp.nogame")
	}
	if x.archives == nil {
		return "", wordErr("editor.err.tp.noinstall")
	}
	if err := s.TestPlayRefusal(); err != nil {
		return "", err
	}
	word := ""
	if party != nil {
		word = hero.Word()
	}
	if !guestKind(s.row().testMission) {
		// Without guest missions the window offers the hero alone, and he
		// starts the campaign's mission as the launch's own hero: a declared
		// party would need a town save this game does not write there.
		party = nil
	}
	if err := s.gate(); err != nil {
		return "", err
	}
	b, err := s.mapBytes(mapSaveBare)
	if err != nil {
		return "", wordErr("editor.err.tp.prefix", err)
	}
	if len(b) > mod.MaxFileBytes {
		return "", wordErr("editor.err.tp.mapsize", len(b), mod.MaxFileBytes)
	}
	var m mod.Mission
	var c *testPlayCopy
	if s.workspace != nil && s.workspace.Project != nil {
		if c, err = s.newTestPlayCopy(b, party, hero); err != nil {
			return "", wordErr("editor.err.tp.prefix", err)
		}
	} else if m, err = s.testPlayAlone(b, party, hero); err != nil {
		return "", err
	}
	if st, err := os.Stat(h.Game); err != nil || !hostfile.IsFile(st) {
		return "", wordErr("editor.err.tp.gamemissing", h.Game)
	}
	profile, err := h.Profile()
	if err != nil {
		return "", wordErr("editor.err.tp.noprofile", err)
	}
	start, modsDir := launch.ModStart{IDs: []string{TestPlayModID}}, ""
	if c != nil {
		player, known := x.starterMods()
		if player.Err != nil {
			return "", wordErr("editor.err.tp.prefix", player.Err)
		}
		m, modsDir, err = c.write(profile, player, known)
		start = c.start
	} else {
		modsDir, err = writeTestMod(profile, x.archives.Root, m, nil, s.packageProtected()...)
	}
	if err != nil {
		return "", wordErr("editor.err.tp.prefix", err)
	}
	id := TestPlayModID
	if c != nil {
		id = c.ws.Package.ID
	}
	args, err := testPlayArgs(x.archives.Root, start.From(filepath.Join(modsDir, id)), m.Number, word)
	if err != nil {
		var refused *launch.Refusal
		if errors.As(err, &refused) {
			if refused.Setting.Key == launch.Mission.Key {
				return "", wordErr("editor.err.tp.prefix", wordErr("editor.err.tp.nonumber"))
			}
			return "", wordErr("editor.err.tp.argument", refused.Value, refused.Setting.Key)
		}
		return "", wordErr("editor.err.tp.prefix", err)
	}
	if err := h.Start(h.Game, args); err != nil {
		return "", wordErr("editor.err.tp.notstart", filepath.Base(h.Game), err)
	}
	number := s.shownMission(m.Kind == mod.MissionGuest, m.Number)
	if c != nil && c.own != nil {
		number = c.own.Number
	}
	line := s.testPlayLine(filepath.Base(h.Game), number)
	if c != nil {
		for _, w := range c.warned {
			line += ". " + fmt.Sprintf(x.word("editor.testplay.warn"), w)
		}
	}
	return line, nil
}

// testPlayAlone is the one mission of the test mod for map b outside any mod
// project: the open package's route, or the install's guest mission for a
// chosen party the package does not take.
func (s *mapInspectionEdits) testPlayAlone(b []byte, party []mod.GuestMember, hero herokind.Kind) (mod.Mission, error) {
	x, ws := s.inspector, s.workspace
	if party != nil && s.testPlayAsDeclared() {
		ws = nil
	}
	var pkg *editorPackageSpec
	if ws != nil {
		pkg = &ws.Package
		own := *pkg
		defer func() { *pkg = own }()
		// A game that holds no guest mission plays a map by replacing one of
		// its campaign's missions: a package route the game does not hold
		// takes the kind the game's test mission row names.
		if kind := s.testPlayKind(pkg.Kind); kind != pkg.Kind {
			pkg.Kind = kind
			if !guestKind(kind) && pkg.Number == 0 {
				n, err := x.testPlayReplaceNumber(s.source, nil)
				if err != nil {
					return mod.Mission{}, wordErr("editor.err.tp.prefix", err)
				}
				pkg.Number = n
			}
		}
		if party != nil {
			pkg.Party, pkg.MainParty = party, false
			if testMissionPlans[pkg.Kind].replaces {
				pkg.Class, pkg.Sex = "", ""
			} else {
				pkg.Class, pkg.Sex = heroWords(hero)
			}
		}
	}
	m, err := x.testPlayMission(s.source, b, pkg)
	if err != nil {
		return m, wordErr("editor.err.tp.prefix", err)
	}
	if pkg == nil && party != nil {
		m.Party, m.MainParty, m.Guest, m.Chapter, m.Carry = party, false, 0, 0, ""
		if !m.Campaign() {
			m.Class, m.Sex = heroWords(hero)
		}
	}
	if open := s.workspace; open != nil {
		// A chosen party plays the map as the install's guest mission, but the
		// map's own pages and dialogue files still travel with it.
		m.TextFiles, m.DialogueFiles = cloneWorkspace(open).Pages, open.dialogueFiles()
	}
	if err := s.carryModSpeakers(&m); err != nil {
		return m, wordErr("editor.err.tp.prefix", err)
	}
	if err := x.checkMissionRoute(m); err != nil {
		return m, wordErr("editor.err.tp.prefix", err)
	}
	// The game loads the test mod through the same rule table; an error there
	// would refuse the mod before the mission opens.
	address, _ := MissionMap(m.Number)
	if rows := x.checkModMap(m, address, ws); hasError(rows) {
		return m, s.loaderRefusal(rows)
	}
	return m, nil
}

// testPlayLine is the line a started test play answers: the game and the
// mission, and the row's word on the party the game holds.
func (s *mapInspectionEdits) testPlayLine(game string, number int) string {
	x := s.inspector
	line := fmt.Sprintf(x.word("editor.testplay.opened"), game, number)
	if word := s.row().testNoteWord; word != "" {
		line += ". " + x.word(word)
	}
	return line
}

func hasError(rows []ui.InspectionFinding) bool {
	errs, _ := ui.CountFindings(rows)
	return errs > 0
}

// TestPlayArgs is the game's command line of a test play: the install root
// and its base, the test mod from modsDir, and the direct start of mission
// n; with a hero word, the start skips character generation and plays that
// kind of hero as the screen makes him unchanged.
func TestPlayArgs(root, modsDir string, n int, hero string, ids ...string) ([]string, error) {
	id := TestPlayModID
	if len(ids) != 0 {
		id = ids[0]
	}
	return testPlayArgs(root, launch.ModStart{IDs: []string{id}, Folder: modsDir}, n, hero)
}

func testPlayArgs(root string, start launch.ModStart, n int, hero string) ([]string, error) {
	return launch.Build(func(st launch.Setting) []string {
		if values, ok := start.Row(st); ok {
			return values
		}
		switch st.Key {
		case launch.Assets.Key:
			return []string{root}
		case launch.Base.Key:
			if id := BaseID(InspectInstall(root)); base.Nameable(id) {
				return []string{id}
			}
			return nil
		case launch.Mission.Key:
			return []string{strconv.Itoa(n)}
		case launch.Hero.Key:
			return []string{hero}
		case launch.Chicken.Key, launch.TestPlay.Key:
			return []string{"true"}
		}
		return []string{st.Load("")}
	})
}

// testPlayStart is what a test play of the staged mod project starts with, and
// the mods it loads, by the launch's one answer. A mod or a value that keeps
// the game from starting is refused in the editor's language.
func (x *MapInspector) testPlayStart(project mod.Entry, base string, player launch.StarterMods, known bool) (launch.ModStart, []mod.Entry, error) {
	start, entries, err := launch.ProjectStart(project, base, player.Folder, player.GameMods, known)
	if err == nil {
		return start, entries, nil
	}
	var why *words.Refusal
	var order mod.Refusal
	if errors.As(err, &order) {
		why = order.Why()
	} else {
		errors.As(err, &why)
	}
	if why != nil {
		err = &liftedLimit{text: x.contextError(why), cause: err}
	}
	return start, entries, err
}

// testPlayMission wraps the map and its shared page source in the mission the
// test mod declares: the route of the open mod package pkg when there is one,
// else a guest mission of testPlayGuest.
func (x *MapInspector) testPlayMission(source string, b []byte, pkg *editorPackageSpec) (mod.Mission, error) {
	var m mod.Mission
	model, err := x.openModel(b)
	if pkg == nil {
		var rowErr error
		if m, rowErr = x.testMissionOf(rowFor(model), source); rowErr != nil {
			return mod.Mission{}, rowErr
		}
	}
	pages := map[string][]byte{}
	if p := x.editorPages(source); p != nil {
		if p.Err != nil {
			return mod.Mission{}, p.Err
		}
		for name, t := range p.Files() {
			if missionPageName(name) {
				pages[name] = t
			}
		}
	}
	place := missionPlace(source, err == nil && model.Profile().Extended)
	dialogues, _ := hostDialogueFolder(source, x.archives)
	if pkg != nil {
		m = pkg.mission(b, pages, place)
		m.Mod = TestPlayModID
		m.DialogueFiles = dialogues
		return m, nil
	}
	m.MapBytes, m.TextFiles, m.DialogueFiles = b, pages, dialogues
	m.Map = place.Map
	return m, nil
}

// testPlayMapNumber is the number of the map the test mod's guest mission m
// plays: the test mod names a map whose file name is a bare number with an
// m before it (mod.MissionStem), and the number is what the player's own file
// name carried. It reports false for any other mission.
func testPlayMapNumber(m mod.Mission) (int, bool) {
	if m.Mod != TestPlayModID || m.Kind != mod.MissionGuest {
		return 0, false
	}
	stem, ok := strings.CutPrefix(path.Base(m.Map), "m")
	if !ok {
		return 0, false
	}
	return mod.MissionPlace{Map: stem}.NamedNumber()
}

// shownMission is the number the editor names the open map by when test play
// plays it as a guest mission: the number its file name carries, else number,
// the guest slot's. A mission test play replaces keeps its own number.
func (s *mapInspectionEdits) shownMission(guest bool, number int) int {
	if !guest || s.source == "" {
		return number
	}
	if p, ok := mapHostPath(ui.ParseMapSource(s.source), s.inspector.archives); ok {
		if n, ok := (mod.MissionPlace{Map: filepath.ToSlash(p)}).NamedNumber(); ok {
			return n
		}
	}
	return number
}

// testPlayGuestMission is testPlayGuest of the install's campaign.
func (x *MapInspector) testPlayGuestMission() (mod.Mission, error) {
	if x.archives == nil {
		return mod.Mission{}, wordErr("editor.err.noinstall")
	}
	c, err := x.loadCampaign()
	if err != nil {
		return mod.Mission{}, err
	}
	return testPlayGuest(c, x.archives.Containers)
}

// testPlayNumber is the mission number test play starts the map of
// workspace w as: the open package's mission, else the campaign's guest
// mission; 0, the standalone start, when test play has no mission for it.
// The guest number is read once.
func (x *MapInspector) testPlayNumber(w *editorWorkspaceState) int {
	if w != nil {
		return w.Package.Number
	}
	if x.guestNumber == nil {
		n := 0
		if m, err := x.testPlayGuestMission(); err == nil {
			n = m.Number
		}
		x.guestNumber = &n
	}
	return *x.guestNumber
}

// admitGuestMission checks whether guest mission m is admitted by both the
// campaign's guest rules and its scenario bank limits.
func admitGuestMission(c Campaign, src *vfs.FS, desc *WorldMapDescription, m mod.Mission) error {
	if err := checkGuest(c, src, mod.MissionData{Missions: []mod.Mission{m}}, m); err != nil {
		return err
	}
	return checkBankMission(c, desc, m)
}

// testPlayGuest is the guest declaration the test mod plays its map under:
// the first main mission of campaign c whose win opens a town that grants a
// companion, and the lowest number after it that checkGuest admits.
func testPlayGuest(c Campaign, src *vfs.FS) (mod.Mission, error) {
	return defaultGuestMission(c, src, nil)
}

// defaultGuestMission finds the default guest mission of campaign c: the first
// main mission whose win opens a town, and the lowest number after it that
// checkGuest and checkBankMission admit. A registry campaign needs a town
// that grants a companion; a scenario bank has none and plays the main party.
func defaultGuestMission(c Campaign, src *vfs.FS, desc *WorldMapDescription) (mod.Mission, error) {
	bank := c.BankMissions > 0
	for _, after := range c.Main {
		offer, _, ok := c.opensTown(after)
		if !ok {
			continue
		}
		guests, limit := c.Chapters[offer.Mission].AddHero, after+mainMissionStride-1
		if bank {
			guests, limit = []int{0}, c.BankMissions
		}
		for _, guest := range guests {
			m := mod.Mission{Mod: TestPlayModID, File: mod.MissionsFile, Kind: mod.MissionGuest, Key: "map",
				After: after, MainParty: bank}
			if !bank {
				m.Guest, m.Chapter, m.Carry = guest, offer.Mission, mod.CarryJoin
			}
			for n := after + 1; n <= limit; n++ {
				m.Number = n
				if admitGuestMission(c, src, desc, m) == nil {
					return m, nil
				}
			}
		}
	}
	return mod.Mission{}, wordErr("editor.err.tp.noguest")
}

// writeTestMod validates the resulting mod before publishing it. Its record
// admits replacement only of its own files and removal only of its old pages.
func writeTestMod(profile RuntimeProfile, root string, m mod.Mission, plan *missionPackagePlan, protected ...packageGuard) (string, error) {
	if profile.Directory == "" {
		return "", wordErr("editor.err.tp.noprofiledir")
	}
	dir, err := filepath.Abs(profile.Directory)
	if err != nil {
		return "", err
	}
	profile.Directory = dir
	modsDir := filepath.Join(profile.Directory, TestPlayModID)
	id, record := TestPlayModID, testPlayRecord
	if plan != nil {
		id, record = plan.ID, plan.Record
	}
	folder := filepath.Join(modsDir, id)
	old, err := missionPackageOwnership(folder, record, protected)
	if err != nil {
		return "", err
	}
	var grant *runtimeProfileAccess
	if access := profile.Saves.profile; access != nil {
		grant = &runtimeProfileAccess{root: access.root, directory: access.root, descendants: true}
	}
	guard, forget := admittedOnce(func(dir string) error {
		if grant != nil {
			allowed, err := grant.allows(dir)
			if err != nil {
				return err
			}
			if allowed {
				return nil
			}
		}
		return fenceEditorWrite(root, dir, "Test play")
	})
	var files map[string][]byte
	options := missionPackagePlan{}
	if plan != nil {
		files, options = plan.Files, *plan
	} else {
		info := InspectInstall(root)
		lang := locale.Fallback
		if l, ok := locale.ByBaseSuffix(BaseID(info)); ok {
			lang = l.Code
		}
		p := editorPackageSpec{ID: m.Mod, Title: "Map editor test play", Manifest: defaultPackageManifest(info.Base.Profile.GameOf())}
		p.Manifest.Description = "The map the map editor plays: written by its test play key, replaced by the next one."
		files, err = p.missionPackageFiles(m, lang, nil)
		if err != nil {
			return "", err
		}
	}
	if err := testPlayTargets(folder, old, files); err != nil {
		return "", err
	}
	if err := guard(profile.Directory); err != nil {
		return "", err
	}
	if plan != nil && len(old) != 0 {
		if err := filepath.WalkDir(folder, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(folder, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if rel != record && !slices.Contains(old, rel) {
				return wordErr("editor.err.tp.notrecorded", path)
			}
			return nil
		}); err != nil {
			return "", err
		}
	}
	stage, err := stageMissionPackage(profile.Directory, folder, root, id, record, old, files, guard, options)
	if err != nil {
		return "", err
	}
	modsDir, grant, err = profile.folder(TestPlayModID, root)
	if err != nil {
		_ = os.RemoveAll(stage)
		return "", err
	}
	forget()
	folder = filepath.Join(modsDir, id)
	if err := guard(modsDir); err != nil {
		_ = os.RemoveAll(stage)
		return "", err
	}
	if err := installMissionPackage(stage, folder, id, len(old) != 0); err != nil {
		return "", err
	}
	return modsDir, nil
}

// admittedOnce runs check once per folder spelling until forget: a folder it
// admitted is admitted again without a new install census, and a refusal is
// never remembered. writeTestModFile still checks each folder on a file's path
// for a link or a redirect before it asks the guard.
func admittedOnce(check func(string) error) (guard func(string) error, forget func()) {
	passed := map[string]bool{}
	guard = func(dir string) error {
		if passed[dir] {
			return nil
		}
		if err := check(dir); err != nil {
			return err
		}
		passed[dir] = true
		return nil
	}
	return guard, func() { clear(passed) }
}

// testPlayCompanion is a companion the party window before a test play
// offers: his npc.reg record and the level of the composed row he takes, 0
// for the first.
type testPlayCompanion struct {
	npc   int32
	level int
}

// heroWords are the class and sex words a mission names hero by.
func heroWords(hero herokind.Kind) (class, sex string) {
	class, sex = herokind.Fighter, herokind.Male
	if hero.Mage() {
		class = herokind.Mage
	}
	if hero.Female() {
		sex = herokind.Female
	}
	return class, sex
}

// testPlayHeroes are the heroes the open map's test mission plays for: the
// open package's class and sex, else the kinds the install's new-game screen
// offers, read from its generator description.
func (s *mapInspectionEdits) testPlayHeroes() herokind.Set {
	if s.workspace != nil && !s.testPlayAsDeclared() {
		return herokind.Named(s.workspace.Package.Class, s.workspace.Package.Sex)
	}
	return s.inspector.newGameHeroes()
}

// newGameHeroes are the hero kinds the install's new-game screen offers: the
// pictures of its generator description as the screen chooses them, every hero
// when the description or the install names none.
func (x *MapInspector) newGameHeroes() herokind.Set {
	if x == nil || x.archives == nil {
		return herokind.Every
	}
	l := GeneratorDescription(x.archives.Base.Profile)
	if l == nil {
		return herokind.Every
	}
	var set herokind.Set
	for _, h := range l.PreCreate.Heroes {
		set |= herokind.SetOf(herokind.Of(h.Class != 0, h.Sex != 0))
	}
	if set == 0 {
		return herokind.Every
	}
	return set
}

// looseMap reports that a mod is open and no row of it names the open map,
// whether the map lies in the mod's folder or outside it.
func (s *mapInspectionEdits) looseMap() bool {
	d := s.project0()
	return d != nil && d.Selected < 0 && s.model != nil
}

// testPlayKind is the mission kind the test mod plays the open map under: the
// package's kind, or the kind the game's test mission row names when the game
// holds no mission of the package's kind (the second game has no guest
// mission).
func (s *mapInspectionEdits) testPlayKind(kind string) string {
	if testMissionPlans[kind].replaces || kind == mod.MissionCampaign || guestKind(s.row().testMission) {
		return kind
	}
	return s.row().testMission
}

// testPlayReplaceNumber is the mission a replacing test row replaces: the map's
// own number when the install's campaign holds it, else the first mission the
// install holds that no row of project d names. A numbered scenario map the
// campaign cannot run is refused by checkMissionRoute, the builder the first
// game's test play uses; it refuses a map with no campaign mission to replace.
func (x *MapInspector) testPlayReplaceNumber(source string, d *editorModDocument) (int, error) {
	c, err := x.loadCampaign()
	if err != nil {
		return 0, err
	}
	held := missionNumbersOf(campaignOf(x.installGame()), c, x.archives.Containers)
	free := func(n int) bool { return d == nil || !missionNumberHeld(d.Missions, n) }
	if n := sourceMission(source); n > 0 {
		if err := x.checkMissionRoute(mod.Mission{Kind: mod.MissionReplace, Number: n}); err != nil {
			return 0, err
		}
		if free(n) {
			return n, nil
		}
	}
	for _, n := range held.Main {
		if free(n) {
			return n, nil
		}
	}
	return 0, wordErr("editor.err.tp.noreplace")
}

// testPlayRow is the one builder of the row the test mod plays the open map
// under beside the author's rows: the kind the game's test mission row names,
// a number and a key no row of the project has, and the map with its texts
// from the open map's row own (nil for a map no row of rows, the copy's,
// names). A chosen party takes the place of own's. A game whose test mission
// is a guest mission takes a guest row; a game whose test mission replaces a
// campaign mission takes the replacing row, with the campaign's own start.
func (s *mapInspectionEdits) testPlayRow(w *editorWorkspaceState, rows []mod.Mission, own *mod.Mission, party []mod.GuestMember, hero herokind.Kind) (mod.Mission, error) {
	x, d := s.inspector, w.Project
	kind := s.row().testMission
	var guest, row mod.Mission
	var err error
	replace := 0
	if guestKind(kind) {
		guest, err = s.guestRow(d, w.Package.ID)
	} else {
		replace, err = x.testPlayReplaceNumber(s.source, d)
	}
	if err != nil {
		return row, err
	}
	if own == nil {
		held := *d
		held.Missions = rows
		list, data := s.mapList(&held)
		e, err := s.mapOf(list, d.Loose)
		if err != nil {
			return row, err
		}
		row, err = mod.MakeMission(w.Package.ID, data, e, guest, mod.ReplaceTarget{Number: replace}, x.pageLanguage(), x.missionAnswer())
		if errors.Is(err, mod.ErrMapNamed) {
			// The map's name declares a mission the open project does not
			// list, because another declaration of its number stands beside it.
			row, err = guest, nil
			if !guestKind(kind) {
				row = mod.Mission{Kind: kind, Number: replace}
			}
			row = row.AsRow("")
			row.Mod, row.Map = w.Package.ID, d.Loose
		}
		if err != nil {
			return row, err
		}
		row.Key = freeMissionKey(d.Missions, cmp.Or(row.Key, "testplay"))
	} else {
		row = own.AsRow(freeMissionKey(d.Missions, "testplay"))
		row.Kind, row.Number = kind, max(guest.Number, replace)
		if own.Campaign() {
			// The place in the campaign and what its start changes are the
			// author's mission's own.
			row.After, row.Adjust = guest.After, nil
			row.Passage, row.BriefingScreen, row.RoadFrom, row.RouteColor, row.MapPoint = "", "", 0, "", nil
			row.Report, row.ReportPlace = "", ""
		}
		row.AutoGetMission, row.Links, row.Payment = nil, nil, nil
		if party == nil && !row.GuestParty() {
			row.MainParty, row.Gold = true, 0
		}
	}
	if party != nil {
		row.Party, row.MainParty, row.Guest, row.Chapter, row.Carry = party, false, 0, 0, ""
		if guestKind(kind) {
			row.Class, row.Sex = heroWords(hero)
		}
	}
	if !guestKind(kind) {
		row.After, row.Guest, row.Chapter, row.Carry, row.Class, row.Sex = 0, 0, 0, "", "", ""
	}
	return row, nil
}

// testPlayTakesParty reports that the party window may open for the open
// map: any mission that is on. A mission of the open package that declares
// its own party, replaces a campaign mission or is declared by its map file
// has the window's switch beside it; see testPlayAsDeclared.
func (s *mapInspectionEdits) testPlayTakesParty() bool {
	w := s.workspace
	if w == nil || w.Project == nil {
		return true
	}
	d := w.Project
	return s.looseMap() || d.Selected >= 0 && d.Selected < len(d.Missions) && !d.Missions[d.Selected].Off
}

// testPlayAsDeclared reports that the open package's mission plays as the
// package declares it: it replaces a campaign mission or its map file is its
// declaration. The window's chosen party plays such a map as the install's
// guest mission, as a map outside any package does.
func (s *mapInspectionEdits) testPlayAsDeclared() bool {
	w := s.workspace
	if w == nil || s.looseMap() {
		return false
	}
	if (mod.Mission{Kind: w.Package.Kind}).Campaign() {
		return true
	}
	d := w.Project
	return d != nil && d.Selected >= 0 && d.Selected < len(d.Missions) && d.Missions[d.Selected].ByFileName()
}

// TestPlayDeclaresParty reports that the open mission has a party or a start
// of its own beside the party window's choice.
func (s *mapInspectionEdits) TestPlayDeclaresParty() bool {
	return s.workspace != nil && (len(s.workspace.Package.Party) != 0 || s.testPlayAsDeclared()) && s.testPlayTakesParty()
}

// testPlayOfferWorkspace is the workspace the window's cards are built for: none
// for a mission that plays as declared, whose chosen party plays as the
// install's guest mission.
func (s *mapInspectionEdits) testPlayOfferWorkspace() *editorWorkspaceState {
	if s.testPlayAsDeclared() || s.looseMap() {
		return nil
	}
	return s.workspace
}

// townInstall is the install's definitions as the game's member builder
// reads them: the editor's table, body list and name lines.
func (x *MapInspector) townInstall() townInstall {
	var bodies data.BodyList
	if x.archives != nil {
		bodies, _ = ReadBodyList(x.archives.artSource())
	}
	return newTownInstall(x.table, bodies, Campaign{}, func(index int, fallback string) string {
		if index < 0 || index >= len(x.table.NPCNames) || x.table.NPCNames[index] == "" {
			return fallback
		}
		return x.table.NPCNames[index]
	})
}

// testPlayOffer are the party window's cards for a hero of kind hero and the
// party member each one stands for: the hero, then the game's companions the
// install builds. A companion's card is the member the game's builder builds
// beside that hero: his name, whether he casts, and his face as a dialogue
// cuts it. A game whose registry holds no companion list offers the hero card
// alone, with no options where the game has no guest missions. None when test
// play is closed to the map, its mission takes no chosen party or does not
// play for that hero.
func (s *mapInspectionEdits) testPlayOffer(hero herokind.Kind) ([]ui.TestPlayCard, []mod.GuestMember) {
	x := s.inspector
	if x.testPlay == nil || x.archives == nil || x.table == nil || s.TestPlayRefusal() != nil || !s.testPlayTakesParty() || !s.testPlayHeroes().Holds(hero) {
		return nil, nil
	}
	rows := campaignOf(x.archives.Game()).testPlayParty
	in, catalog, town, selector := x.townInstall(), installCharacters(x.table), x.testPlayNumber(s.testPlayOfferWorkspace()), x.textSelector()
	ref := []mapload.PartyMember{{StartingHero: true, PlayerCharacter: true, Mage: hero.Mage(),
		FigureDir: string(data.FigureDirFor(hero.Mage(), hero.Female()))}}
	heroCard := ui.TestPlayCard{}
	if guestKind(s.row().testMission) {
		heroCard = guestCard(x.table, hero.Mage(), 0)
	}
	heroCard.Hero = true
	cards, members := []ui.TestPlayCard{heroCard}, []mod.GuestMember{{Hero: true}}
	for _, r := range rows {
		at := slices.IndexFunc(catalog, func(c mod.Character) bool { return c.NPC == r.npc })
		if at < 0 {
			continue
		}
		g := mod.GuestMember{Character: catalog[at].Key, Level: r.level}
		p, err := in.guestMember(g, town, ref, selector)
		if err != nil {
			continue
		}
		face := composeMemberPortrait(x.archives.artSource(), x.units, 0, mapload.PartyDoll(p, x.table), p, figureLayersFor(p.Positions, x.table)...).Figure
		card := guestCard(x.table, p.Mage, in.guestKits(g, town, ref))
		card.Name, card.Key, card.Portrait = x.messageUTF8([]byte(p.Name)), g.Character, ui.SpeakerPortrait(face, image.Rectangle{})
		for n, v := range mod.GuestGears {
			for i, r := range mod.GuestRows {
				if len(r.Values) > 0 && card.Picks[i]&(1<<(n+1)) != 0 {
					card.Looks[n+1] = x.guestLook(in, g, v, town, ref, selector)
				}
			}
		}
		cards = append(cards, card)
		members = append(members, g)
	}
	return cards, members
}

// TestPlayRows are the switch rows of the party window after the plays row.
func (s *mapInspectionEdits) TestPlayRows() []ui.TestPlayRow { return guestRows() }

// TestPlayCards are the characters the party window offers for the hero of
// kind hero, in herokind's order.
func (s *mapInspectionEdits) TestPlayCards(hero int) []ui.TestPlayCard {
	if hero < 0 || hero >= ui.TestPlayHeroes {
		return nil
	}
	cards, _ := s.testPlayOffer(herokind.Kind(hero))
	return cards
}

// TestPlayParty is TestPlay for the hero of kind hero with the cards
// chosen: each card that is on is a member of the test mission's party, with
// the keys its boxes set. A card takes no key of a row it is not offered.
func (s *mapInspectionEdits) TestPlayParty(hero int, choice []ui.TestPlayMember) (_ string, said error) {
	defer s.worded(&said)
	if hero < 0 || hero >= ui.TestPlayHeroes {
		return "", wordErr("editor.err.tp.partyhero")
	}
	cards, members := s.testPlayOffer(herokind.Kind(hero))
	if len(cards) == 0 || len(choice) != len(cards) {
		return "", wordErr("editor.err.tp.partymatch")
	}
	var party []mod.GuestMember
	for i, c := range choice {
		if !c.On {
			continue
		}
		g := members[i]
		for j, r := range mod.GuestRows {
			if v := c.Rows[j]; v != 0 && cards[i].Offered[j] {
				value := ""
				if len(r.Values) > 0 {
					value = r.Values[v-1]
				}
				r.Set(&g, value)
			}
		}
		party = append(party, g)
	}
	if len(party) == 0 {
		return "", wordErr("editor.err.tp.partynone")
	}
	return s.testPlayWith(party, herokind.Kind(hero))
}

// TestPlayRefusal is the campaign's refusal of every test play, nil when the
// install's campaign allows it or no install is open.
func (s *mapInspectionEdits) TestPlayRefusal() (said error) {
	defer s.worded(&said)
	x := s.inspector
	if x == nil || x.archives == nil {
		return nil
	}
	kind := s.row().testMission
	if err := filesOf(x.archives.Game()).testMissionRefusals[kind]; err != nil {
		return err
	}
	if !testMissionPlans[kind].replaces {
		return nil
	}
	var d *editorModDocument
	if s.workspace != nil {
		d = s.workspace.Project
		if !s.looseMap() {
			// The copy of a mod gives the map a number the game holds.
			if d != nil || !testMissionPlans[s.testPlayKind(s.workspace.Package.Kind)].replaces {
				return nil
			}
			if n := s.workspace.Package.Number; n > 0 {
				return x.checkMissionRoute(mod.Mission{Kind: mod.MissionReplace, Number: n})
			}
		}
	}
	_, err := x.testPlayReplaceNumber(s.source, d)
	return err
}

// testMissionPlans is, by mission kind, how the test mod finds the mission
// row it plays a map under; a row names its kind in testMission. A plan reads
// only what its kind needs, so no kind pays for another's lookup.
var testMissionPlans = map[string]testMissionPlan{
	mod.MissionGuest: {guest: true, find: func(x *MapInspector, _ string) (mod.Mission, error) {
		return x.testPlayGuestMission()
	}},
	mod.MissionReplace: {replaces: true, find: func(x *MapInspector, source string) (mod.Mission, error) {
		number, err := x.testPlayReplaceNumber(source, nil)
		if err != nil {
			return mod.Mission{}, err
		}
		return mod.Mission{Mod: TestPlayModID, File: mod.MissionsFile, Kind: mod.MissionReplace, Key: "map", Number: number}, nil
	}},
}

// testMissionPlan is how one mission kind is found (find) and what the kind
// is: a guest row of the party's, or a replacement of a campaign mission.
type testMissionPlan struct {
	find     func(x *MapInspector, source string) (mod.Mission, error)
	guest    bool
	replaces bool
}

// guestKind is whether the test mod plays under a guest mission of kind.
func guestKind(kind string) bool { return testMissionPlans[kind].guest }

// testMissionOf is the mission row the test mod plays a map of row's format
// under, of the kind the row names.
func (x *MapInspector) testMissionOf(row *editRow, source string) (mod.Mission, error) {
	if x.archives == nil {
		return mod.Mission{}, wordErr("editor.err.noinstall")
	}
	return testMissionPlans[row.testMission].find(x, source)
}

// guestLook is the picture of guest g dressed as gear value v: the member
// the grant builds for that value, drawn as the card's portrait is; nil when
// he cannot be built so.
func (x *MapInspector) guestLook(in townInstall, g mod.GuestMember, v string, town int, ref []mapload.PartyMember, selector int) *image.RGBA {
	g.Gear = v
	p, err := in.guestMember(g, town, ref, selector)
	if err == nil {
		err = grantGearChoice(&p, g, in.table)
	}
	if err != nil {
		return nil
	}
	face := composeMemberPortrait(x.archives.artSource(), x.units, 0, mapload.PartyDoll(p, x.table), p, figureLayersFor(p.Positions, x.table)...).Figure
	return ui.SpeakerPortrait(face, image.Rectangle{})
}
