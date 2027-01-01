// Command againrom is the game entry point.
//
// Usage:
//
//	againrom -assets <dir> [-check] [-markers] [-picker | -mission <n>] [-skill <name>]
//
// It opens the original 640x480 brooch main menu, composited from the bitmaps in
// main.res, and nothing else opens first (owner reversal: a normal launch must
// show the menu, not a screen the player never asked for). The menu's NEW GAME
// starts character generation for campaign mission 10 directly and, on a legal
// confirm, enters that mission. -picker changes what NEW GAME opens instead: the
// former map picker, listing campaign and loose maps, in place of generation —
// it is a debug option and does not change what a launch with no flags shows.
// Esc unwinds one screen at a time and, at the menu, exits.
//
// The window covers the screen. macOS uses native fullscreen; other desktops
// use a borderless window the size of the monitor without changing video mode.
// Esc at the main menu and the brooch's EXIT button close the game.
//
// The taskbar and the task switcher show the installed game's icon: the first
// icon group of the install's own executable, read at start like every other
// asset and never compiled in. An install whose icon cannot be read still
// starts, with the platform's default icon and one line on the error stream.
//
// -check does the whole startup headlessly: it opens the required archives,
// validates the menu assets, builds the map list and reports what NEW GAME (or
// an explicit -mission) would open, without opening a window. With -picker it
// reports the former one-line install summary instead, because the picker
// route opens nothing on its own.
//
// -dump-base writes the base dump into a new or empty folder outside the
// install and exits without a window: a mod folder holding layer 0 of every
// layered catalog in the format a mod reads, for a modder to copy.
//
// -pack-mod packs a mod folder into one file, mod-<id>.res, in the existing
// folder -pack-out names, and exits without a window or an install. It
// writes over an existing file only with -pack-replace and never below a
// folder that holds an install's archives.
//
// -mission is a direct entry for development: GIVEN EXPLICITLY, it bypasses the
// main menu and opens character generation for that campaign mission number
// immediately, then that mission's map screen on a legal confirm — the same
// route NEW GAME's own default takes, entered without a click. Left at its
// default of 10, it only NAMES the mission NEW GAME opens; it does not by
// itself open anything, so a bare launch still shows the menu. -picker is
// mutually exclusive with an explicit -mission and changes what NEW GAME opens
// instead of bypassing the menu.
// Without generation, -mission opens the map with the default party.
//
// -markers draws a diagnostic cross on every placed structure, every placed
// unit and every static object of the map on screen. One question, three
// glyphs: the game asks whether the instrument is on, not which part of it.
// What the cross is still good for is unchanged: the art and the cross are
// derived independently, so a sprite standing away from the cell marked for
// it is a placement bug you can see rather than one you have to measure.
//
// Character generation is not a flag any more (owner). STARTING a campaign
// opens it: -mission N shows a sex, a class, a skill and the four statistics
// of the spread before that mission's map screen, and so does a mission row
// chosen from the map list NEW GAME opens. What the player asks for when he
// starts a campaign is a character to play it with, and there was no reason
// for that to depend on remembering a flag.
//
// CONTINUING a campaign does not open it. A mission won hands its successor the
// character it was won with, and a generation screen between the two would throw
// that character away; nothing on that path reaches the screen (pkg/ui's own
// ChargenGate carries why it cannot). -mission N is a fresh start because a
// process that begins inside a mission has nothing to have carried.
//
// -chargen is still ACCEPTED and now DOES NOTHING. It is kept rather than
// deleted because deleting it turns an existing invocation into a hard parse
// error, which is a worse way to learn the flag is gone than a help line saying
// so. It no longer requires -mission either, because it no longer requires
// anything.
//
// -skill trains the party's hero in a named skill instead of the shipped
// default (blade), by NAME rather than by number — one of blade, axe,
// bludgen, pike or shooting, case-insensitive. It is a front-end setting
// applied before the install loads, so it changes which weapon character
// generation hands the hero and, through that weapon, his reach, his cadence
// and, for a melee skill, his damage, to-hit and defence. Without it every
// existing path behaves exactly as it does today. An unrecognised name is
// reported and exits non-zero, the same as any other malformed flag.
//
// The asset root comes from -assets, or AGAINROM_ASSETS, or an install found
// at the working directory or beside this binary, and is never compiled in.
package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"againrom/internal/appicon"
	"againrom/internal/buildinfo"
	"againrom/pkg/base"
	"againrom/pkg/crashreport"
	"againrom/pkg/data"
	"againrom/pkg/editorapp"
	"againrom/pkg/game"
	"againrom/pkg/herokind"
	launchset "againrom/pkg/launch"
	"againrom/pkg/maptool"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/pathdialog"
	"againrom/pkg/ui"
)

var usage = "usage: againrom [-assets <dir>] [-check | --headless <scenario.json> | -dump-base <dir> | -pack-mod <folder> -pack-out <dir> [-pack-replace]] [-markers] [-chicken] [-smooth-regen] [-net-map-debug] [-shop-stock-multiplier <" + launchRange(launchset.ShopStockMultiplier) + ">] [-window] [-seed <n>] [-original-random] [-picker | -mission <n> [-hero <kind>]] [-skill <name>] [-chargen] [-base <id>] [-sound] [-volume <n>] [-saves <dir>] [-test-play] [-mods <id,id,...>] [-mods-dir <dir>] [-mod-folder <dir>] [-mod-setting <mod>.<key>=<value>]... [-mods-accept-unmarked] [-trace-rules]\n       againrom --editor <map editor arguments>\n       with no -assets and no AGAINROM_ASSETS, the working directory and then this binary's own folder are searched for an install"

// chargenUsage is the -chargen flag's own help text, named because parse
// discards the flag set's output, so a second copy of this string could drift
// from this one with nothing anywhere to notice.
//
// THE FLAG IS INERT AS OF 0140 and this string is the only place it is
// mentioned outside parse: generation runs whenever a campaign is started now,
// which -mission always is, so there is nothing left for it to turn on. Nothing
// in run reads its value — it is not even a field of options any more — so
// "inert" is a property of the code and not a promise this comment makes.
const chargenUsage = "accepted and ignored: character generation now runs whenever a campaign is started"

// startMission is the campaign mission NEW GAME opens character generation
// for: -mission when given, otherwise front.NewGameMission, read from the
// installed campaign registry. The map picker is reachable only through
// -picker, and only as what NEW GAME opens instead of generation.
func (o options) startMission(front *game.FrontEnd) int {
	if o.missionSet {
		return o.mission
	}
	return front.NewGameMission()
}

// skillNone is the resolved -skill value that means the flag was not given:
// data.SkillGeneral, which is ALREADY not a slot any hero can be trained in
// (StartingWeaponName's own refusal) — so "leave it alone" and "a slot
// that trains nothing" need no second sentinel to tell apart.
const skillNone = data.SkillGeneral

// skillUsage is the -skill flag's help text: its row's, listing skillNames.
var skillUsage = launchset.Skill.Help(skillNames()...)

// skillNames are the -skill names, from data.SkillName over skillSlot's own
// range, so the values the flag accepts and its help cannot part company.
func skillNames() []string {
	var names []string
	for slot := int32(data.SkillGeneral + 1); slot < data.SkillSlots; slot++ {
		names = append(names, strings.ToLower(data.SkillName(slot)))
	}
	return names
}

// The mod flags' own help text. Mods are resolved, ordered and run before the
// front end is built; -check lists them.
const (
	packModUsage     = "pack this mod folder into one file, mod-<id>.res, in the -pack-out folder, and exit without a window"
	packOutUsage     = "the existing folder -pack-mod writes mod-<id>.res into, outside any install"
	packReplaceUsage = "let -pack-mod write over an existing mod-<id>.res"
)

const dumpBaseUsage = "write the base dump, a mod folder holding the install's towns in the format a mod reads, into this new or empty folder outside the install, and exit without a window"

// resolveMods loads the mods o names. A missing or malformed mod is an error
// naming it. Without -mods it returns nothing and reads no directory.
func resolveMods(o options, executable string) ([]mod.Entry, error) {
	if len(o.mods) == 0 {
		return nil, nil
	}
	dir := o.modsDir
	if dir == "" {
		if executable == "" {
			return nil, errors.New("no -mods-dir and the executable's folder is unknown")
		}
		dir = launchset.ProgramModsFolder("", filepath.Dir(executable))
	}
	if o.modFolder != "" {
		if !slices.Contains(o.mods, filepath.Base(o.modFolder)) {
			return nil, fmt.Errorf("-mod-folder %s is the folder of none of -mods", o.modFolder)
		}
		return mod.Resolve(dir, o.mods, o.modFolder)
	}
	return mod.Resolve(dir, o.mods)
}

// activateMods orders and runs the mods o names for the base of the install at
// root and returns what they set. Without -mods it runs nothing and returns the
// original game's rules.
func activateMods(o options, mods []mod.Entry, root string) (modrt.Result, error) {
	base := game.BaseID(game.InspectInstall(root))
	opt := modrt.Options{}
	if o.ruleOutput != nil {
		opt.Report = func(line string) { fmt.Fprintln(o.ruleOutput, "againrom:", line) }
		if o.traceRules {
			opt.Trace = opt.Report
		}
		// In play the lines of print stay unseen.
		if o.check || o.traceRules || o.headless != "" {
			opt.Print = func(id, line string) { fmt.Fprintf(o.ruleOutput, "againrom: %s/%s\n", id, line) }
		}
	}
	return modrt.Load(mods, base, o.modSettings, opt)
}

// dumpBase writes the base dump into dir and reports each file written and
// each note, or the refusal.
func dumpBase(front *game.FrontEnd, dir string, stdout, stderr io.Writer) int {
	report, err := front.WriteBaseDump(dir)
	if err != nil {
		fmt.Fprintln(stderr, "againrom: -dump-base:", err)
		return 1
	}
	fmt.Fprintf(stdout, "againrom: base dump of %s in %s\n", report.Base, report.Dir)
	for _, file := range report.Files {
		fmt.Fprintln(stdout, "againrom: wrote", file)
	}
	for _, note := range report.Notes {
		fmt.Fprintln(stdout, "againrom: note:", note)
	}
	return 0
}

// modLines is the -check report of the active mods, game.ModCheckLines
// printed as the command's own lines.
func modLines(res modrt.Result) []string {
	lines := game.ModCheckLines(res)
	for i, l := range lines {
		lines[i] = "againrom: " + l
	}
	return lines
}

func skillSlot(name string) (int32, bool) {
	name = strings.ToLower(name)
	for slot := int32(data.SkillGeneral + 1); slot < data.SkillSlots; slot++ {
		if strings.ToLower(data.SkillName(slot)) == name {
			return slot, true
		}
	}
	return 0, false
}

func main() {
	// almtool is this program under its own name (cmd/almtool).
	if len(os.Args) > 1 && os.Args[1] == launchset.MapToolFlag {
		os.Exit(maptool.Main(os.Args[2:]))
	}
	desktop.tell, desktop.console = pathdialog.Tell, pathdialog.LaunchConsole
	report := openCrashReport(os.Args[1:], os.Stderr)
	code := run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr)
	report.Close()
	os.Exit(code)
}

// openCrashReport starts the crash report of this launch in its player
// profile. A launch that only reads and prints keeps none, and one whose
// profile cannot be written runs without it.
func openCrashReport(args []string, stderr io.Writer) *crashreport.Report {
	o, err := parse(args)
	if err != nil || o.version || o.check || o.mediaCheck || o.dumpBase != "" || o.packMod != "" {
		return nil
	}
	executable, _ := os.Executable()
	userConfigDir, _ := os.UserConfigDir()
	paths, name := o.profileLaunch(), "game"
	if o.editor {
		if launchset.RequestsFlag(o.editorArgs, "windowless") {
			return nil
		}
		paths, name = game.ProfileLaunch{}, "map editor"
	}
	profile, folder, err := paths.CrashFolder(executable, userConfigDir)
	if err != nil {
		return nil
	}
	report, err := crashreport.Open(folder, name, versionLine(), crashDirs(profile.Directory, "")...)
	if err == nil && os.Getenv(crashreport.WatchedEnv) != "" {
		fmt.Fprintln(stderr, crashreport.Marker+report.Path())
	}
	return report
}

// crashDirs are the folders a crash report names and does not spell out.
func crashDirs(profile, root string) []crashreport.Dir {
	executable, _ := os.Executable()
	return []crashreport.Dir{{Name: "<profile>", Path: profile}, {Name: "<game>", Path: root}, {Name: "<program>", Path: filepath.Dir(executable)}}
}

// desktop is the window system a normal launch ends in: the call that gives the
// window its icon, the call that opens the window and runs the game in it, and
// the message window of a start that fails. A test replaces the calls to watch
// a launch without opening a window.
var desktop = struct {
	setIcon func([]image.Image)
	run     func(*ui.App) error
	tell    func(title, text string) error
	console func() pathdialog.Console
}{setIcon: ui.SetWindowIcon, run: (*ui.App).Run}

// consoleOf is who reads what the program prints.
func consoleOf() pathdialog.Console {
	if desktop.console == nil {
		return pathdialog.NoConsole
	}
	return desktop.console()
}

// gameWindowIcon hands the game's own icon to the window, on every root.
func gameWindowIcon() { desktop.setIcon(appicon.Images(appicon.Game)) }

// tellPlayer shows sentence in a message window on a direct start.
func tellPlayer(o options, getenv func(string) string, sentence string) {
	if desktop.tell != nil && directStart(o, getenv) {
		_ = desktop.tell("AgainROM", sentence)
	}
}

// directStart reports whether the launch shows a message window of its own:
// not watched by the starter and not a command-line-only mode.
func directStart(o options, getenv func(string) string) bool {
	if getenv(crashreport.WatchedEnv) != "" {
		return false
	}
	return !o.version && o.packMod == "" && !o.check && !o.mediaCheck &&
		o.headless == "" && o.dumpBase == "" && o.fidelityCheck == ""
}

// launchStamp identifies the source tree a normal window was built from. A
// `go run` process is otherwise visually indistinguishable from a stale binary,
// which made the owner's live acceptance report impossible to attribute. The
// VCS values are Go build metadata; no generated version file can go stale.
func launchStamp() string { return buildinfo.Revision() }

// runMissionStage is the whole mission-stage headless route: open the archives
// under the resolved root, start the mission the scenario names, and drive it.
//
// The root is the one the caller already resolved, which is the flag or
// AGAINROM_ASSETS or neither. It is deliberately NOT o.assets: the flag is
// empty whenever the root came from the environment, which is how the game
// is normally launched, and reading the flag here would give a mission
// scenario a different install from the one every other mode uses.
// runSyntheticStage drives a scenario over the world the scenario itself
// authors. It opens nothing and needs no asset root.
func runSyntheticStage(scenario game.HeadlessScenario, stdout, stderr io.Writer) error {
	play, err := scenario.World.Build()
	if err != nil {
		return err
	}
	fmt.Fprintf(stderr, "againrom: synthetic world  %dx%d, %d unit(s), party of %d\n",
		scenario.World.Width, scenario.World.Height, len(scenario.World.Units), len(play.Party))
	return game.RunPlayScenario(play, scenario, stdout, stderr)
}

func runMissionStage(root string, o options, scenario game.HeadlessScenario, stdout, stderr io.Writer) error {
	if err := o.applyPartySkill(); err != nil {
		return err
	}
	archives, err := game.OpenArchives(root)
	if err != nil {
		return err
	}
	play, ms, err := game.StartScenarioMission(archives, scenario)
	if err != nil {
		return err
	}
	return playScenarioMission(play, ms, scenario, stdout, stderr)
}

func runModMissionStage(front *game.FrontEnd, scenario game.HeadlessScenario, stdout, stderr io.Writer) error {
	play, ms, err := game.StartScenarioMissionWith(front.Archives.Containers, front.Table,
		front.StartWeapon.Value(), front.Bodies, scenario)
	if err != nil {
		return err
	}
	return playScenarioMission(play, ms, scenario, stdout, stderr)
}

func playScenarioMission(play *game.PlayWorld, ms *game.Mission, scenario game.HeadlessScenario, stdout, stderr io.Writer) error {
	fmt.Fprintf(stderr, "againrom: mission %d  %s  %d unit(s), party of %d, %d script arm(s) this build cannot run\n",
		ms.Number, ms.Address, len(ms.World.Entities())-len(play.Party), len(play.Party),
		len(ms.World.Script().Unsupported()))
	if ms.RaiseErr != nil {
		fmt.Fprintln(stderr, "againrom: this mission's script did not decode:", ms.RaiseErr)
	}
	return game.RunPlayScenario(play, scenario, stdout, stderr)
}

func launchSource() string {
	dir, err := os.Getwd()
	if err != nil {
		return "unknown"
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

// options is this command's parsed command line.
type options struct {
	// editor runs the map editor over editorArgs, the arguments after the
	// -editor flag or a lone map path, instead of the game.
	editor              bool
	editorArgs          []string
	assets              string
	check               bool
	markers             bool
	chicken             bool
	smoothRegen         bool
	netMapDebug         bool
	shopStockMultiplier int
	// window opens the game in a decorated window instead of over the whole
	// screen; Alt+Enter switches between the two while the game runs.
	window         bool
	cursorInWindow bool
	// seed is -seed, the fixed session seed, when seedSet; originalRandom is
	// -original-random, the original's random number generator.
	seed           uint64
	seedSet        bool
	originalRandom bool
	picker         bool
	mission        int

	// missionSet is whether -mission was given ON THE COMMAND LINE, distinct
	// from mission's VALUE: a bare launch leaves mission at zero and
	// startMission reads the installed campaign instead; only this field
	// tells a bare launch from an explicit number. run() reads it to decide whether -mission
	// bypasses the main menu as a direct entry, or a bare launch instead
	// leaves the number for NEW GAME to open when it is pressed.
	missionSet bool

	// hero is -hero's kind, read from heroWord: the -mission start accepts
	// the generation screen for that hero at once. heroSet is whether -hero
	// was given.
	heroWord string
	hero     herokind.Kind
	heroSet  bool

	// skill is -skill's value, already resolved to its slot by skillSlot —
	// skillNone when the flag was not given. Resolving it here rather than in
	// frontEnd means a bad name is reported at parse time, the same moment
	// every other malformed flag is.
	skill int32

	sound               bool
	volume              int
	soundSet, volumeSet bool

	// saves is the explicit override; an empty value selects the launch profile.
	saves    string
	testPlay bool

	// headless names a versioned declarative scenario. Unlike -check it drives
	// the production App/controller/simulation pipeline and omits only the
	// window, renderer and physical-input adapters.
	headless      string
	mediaCheck    bool
	fidelityCheck string
	movies        bool
	// noMusic is -nomusic: no music archive is opened, so every music
	// request is silent.
	noMusic       bool
	fourX, eightX bool
	// mitchell is the starter's softer window filter.
	mitchell bool

	// mods names the mods to load, in order; modsDir is the directory holding
	// their folders, empty for the profile default; modFolder is the folder of
	// one of them that is read in place of the one modsDir holds.
	mods      []string
	modsDir   string
	modFolder string

	// modSettings are the -mod-setting values in the order given;
	// modsAcceptUnmarked is -mods-accept-unmarked.
	modSettings        []mod.SettingFlag
	modsAcceptUnmarked bool
	traceRules         bool
	ruleOutput         io.Writer

	// base is -base: the profile id the asset root must be detected as, empty
	// for any.
	base string

	// version asks for the version line and nothing else.
	version bool

	// dumpBase is -dump-base: the folder the base dump is written into.
	dumpBase string

	// packMod, packOut and packReplace are -pack-mod, -pack-out and
	// -pack-replace.
	packMod     string
	packOut     string
	packReplace bool
}

// parse reads the command line. Split out of run so a test can read the
// flags and their defaults — the marker default in particular, which is
// contract and not a convenience — without opening a window.
func parse(args []string) (options, error) {
	var o options
	fs := flag.NewFlagSet("againrom", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // the error is reported once, by run
	fs.StringVar(&o.dumpBase, "dump-base", "", dumpBaseUsage)
	fs.StringVar(&o.packMod, "pack-mod", "", packModUsage)
	fs.StringVar(&o.packOut, "pack-out", "", packOutUsage)
	fs.BoolVar(&o.packReplace, "pack-replace", false, packReplaceUsage)
	// The flag itself of -skill is a NAME, empty by default meaning "leave the
	// trained skill alone" — o.skill starts at skillNone and stays there
	// unless a name is given, exactly that default's own resolved form.
	var skill, mods string
	flags := registerLaunchFlags(fs, &o, &skill, &mods)
	fs.Func("seed", "fix the session seed every new game draws from (default: the clock at each new game)", func(v string) error {
		n, err := strconv.ParseUint(v, 0, 64)
		if err != nil {
			return fmt.Errorf("-seed must be an unsigned integer: %w", err)
		}
		o.seed, o.seedSet = n, true
		return nil
	})
	fs.BoolVar(&o.originalRandom, "original-random", false, "draw every placed random consumer from the original game's random number generator")
	// -chargen IS BOUND TO A THROWAWAY (0140). The flag must still PARSE — an
	// invocation that carries it has to keep working — but nothing may read it,
	// because generation is unconditional now and a value nobody reads is the
	// only shape of "inert" a later reader cannot mistake for a switch that
	// happens to be unused this month.
	var ignoredChargen bool
	fs.BoolVar(&ignoredChargen, "chargen", false, chargenUsage)
	fs.StringVar(&o.headless, "headless", "", "run a versioned JSON scenario through the production controller without opening a window")
	fs.BoolVar(&o.noMusic, "nomusic", false, "play no music: every music request is silent")
	fs.BoolVar(&o.mediaCheck, "media-check", false, "check movie events and town speech without writing files or loading the native decoder")
	fs.StringVar(&o.fidelityCheck, "owner-fidelity-check", "", "check installed HUD, pathfinding preference and LOAD; write only to this existing private profile directory")
	// The -editor flag ends the game's flags: the arguments after it are the map
	// editor's. An error from its Set is the flag package's one way to stop
	// parsing here, leaving those arguments in fs.Args().
	fs.BoolFunc(launchset.EditorMode.Flag, launchset.EditorMode.Usage, func(v string) error {
		on, err := strconv.ParseBool(v)
		if err != nil || !on {
			return err
		}
		o.editor = true
		return errors.New("the map editor's arguments follow")
	})
	if err := fs.Parse(args); err != nil {
		if !o.editor {
			return o, flagRefusal(fs, err)
		}
		if fs.NFlag() != 0 {
			return o, errors.New("--editor must come first: the map editor's arguments follow it")
		}
		o.editorArgs = fs.Args()
		return o, nil
	}
	// A map opened from the desktop arrives as the only argument; the shell
	// cannot add the flag.
	if len(args) == 1 && fs.NArg() == 1 && game.IsMapPath(args[0]) {
		o.editor, o.editorArgs = true, fs.Args()
		return o, nil
	}
	if fs.Arg(0) == "/?" {
		return o, flagRefusal(fs, flag.ErrHelp)
	}
	if fs.NArg() != 0 {
		return o, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	o.missionSet = given[launchset.Mission.Flag]
	o.soundSet = given[launchset.Sound.Flag]
	o.volumeSet = given[launchset.Volume.Flag]
	if err := checkLaunchBounds(flags); err != nil {
		return o, err
	}
	if o.heroSet = given[launchset.Hero.Flag]; o.heroSet {
		k, ok := herokind.ParseWord(o.heroWord)
		if !ok {
			return o, fmt.Errorf("unknown -hero %q; one of: %s", o.heroWord, strings.Join(herokind.Words(), ", "))
		}
		if !o.missionSet {
			return o, errors.New("-hero needs -mission")
		}
		o.hero = k
	}
	if strings.TrimSpace(mods) == "" && (len(o.modSettings) != 0 || o.modsAcceptUnmarked) {
		return o, errors.New("-mod-setting and -mods-accept-unmarked need -mods")
	}
	if err := checkLaunchExclusions(flags, given); err != nil {
		return o, err
	}
	if o.base != "" {
		if !base.Nameable(o.base) {
			return o, fmt.Errorf("unknown -base %q; one of: %s", o.base, strings.Join(base.IDs(), ", "))
		}
	}
	if o.check && o.headless != "" {
		return o, errors.New("-check and -headless are mutually exclusive")
	}
	if o.dumpBase != "" && (o.check || o.headless != "" || strings.TrimSpace(mods) != "" || o.mediaCheck || o.fidelityCheck != "") {
		return o, errors.New("-dump-base excludes -check, -headless, -mods and the other check modes")
	}
	if (o.packOut != "" || o.packReplace) && o.packMod == "" {
		return o, errors.New("-pack-out and -pack-replace need -pack-mod")
	}
	if o.packMod != "" && o.packOut == "" {
		return o, errors.New("-pack-mod needs -pack-out, the folder the packed file is written into")
	}
	if o.packMod != "" && (o.check || o.headless != "" || o.dumpBase != "" || strings.TrimSpace(mods) != "" || o.mediaCheck || o.fidelityCheck != "") {
		return o, errors.New("-pack-mod excludes -check, -headless, -dump-base, -mods and the other check modes")
	}
	if o.mediaCheck && (o.check || o.headless != "" || !o.movies) {
		return o, errors.New("media checks require movies and exclude -check/-headless")
	}
	if o.fidelityCheck != "" && (o.saves == "" || o.check || o.headless != "" || o.mediaCheck) {
		return o, errors.New("-owner-fidelity-check requires an explicit -saves directory and excludes other check modes")
	}
	if strings.TrimSpace(mods) != "" {
		for _, id := range strings.Split(mods, ",") {
			o.mods = append(o.mods, strings.TrimSpace(id))
		}
	}
	o.skill = skillNone
	if skill != "" {
		slot, ok := skillSlot(skill)
		if !ok {
			return o, fmt.Errorf("unknown -skill %q; %s", skill, skillUsage)
		}
		o.skill = slot
	}
	return o, nil
}

func (o options) profileLaunch() game.ProfileLaunch {
	return game.ProfileLaunch{Saves: o.saves, TestPlay: o.testPlay}
}

// loadSources selects one profile for saves, options and the hall. Original
// saves remain readable from the resolved asset root if profile selection fails.
func loadSources(root string, o options, executable, userConfigDir string) (game.RuntimeProfile, game.OriginalStore, error) {
	orig := game.OriginalStore{Dir: root}
	profile, err := o.profileLaunch().Resolve(executable, userConfigDir, root)
	return profile, orig, err
}

// frontEnd loads an install and applies the options that configure the
// front-end itself.
//
// Split out of run for the same reason parse is: this is where -markers becomes
// the marker selection every map the session opens is loaded with, and a test
// can drive it against a synthetic install where run() would try to open a
// window.
func frontEnd(root string, o options, preferences game.OptionsStore) (*game.FrontEnd, error) {
	return modFrontEnd(root, o, preferences, mod.FileData{})
}

func (o options) applyPartySkill() error {
	// -skill, BEFORE game.NewFrontEnd: NewFrontEnd calls LoadDefinitions, which
	// resolves the party's starting weapon against whatever game.PartySkillSlot
	// answers AT THAT MOMENT (table.go's own resolveStartingWeapon). Setting it
	// after NewFrontEnd has returned would reach a hero already built and
	// change nothing.
	if o.skill == skillNone {
		return nil
	}
	return game.SetPartySkill(o.skill)
}

// modFrontEnd is frontEnd with the install files the mods carry served in
// place of the install's own.
func modFrontEnd(root string, o options, preferences game.OptionsStore, files mod.FileData) (*game.FrontEnd, error) {
	if err := o.applyPartySkill(); err != nil {
		return nil, err
	}
	// Resolve local preferences before opening any audio device. Each explicit
	// flag overrides only its own value, including true and 100. Launching
	// alone never writes those overrides back to the preference file.
	sound := startupSoundOptions(preferences, o)
	game.SetSoundOptions(sound)
	channels, _ := preferences.SoundChannelVolumes()
	game.SetSoundChannelVolumes(channels)
	front, err := game.NewModFrontEnd(root, files)
	if err != nil {
		return nil, err
	}
	// One flag, all three overlays: the game asks whether the instrument is on,
	// not which part of it (DD33). The independent toggles are the developer
	// viewer's surface.
	//
	// The static-object cross rides this flag rather than one of its own because
	// it is the SAME question — and the layer's art is not on this switch at all:
	// trees and stones are the map's content, drawn unconditionally by the load
	// path, so -markers=false leaves them on screen and takes the crosses off.
	front.Markers = game.Markers{Objects: o.markers, Units: o.markers, Statics: o.markers}
	front.SetChickenAtMissionStart(o.chicken)
	front.SetSmoothRegen(o.smoothRegen)
	front.SetNetworkMapDebug(o.netMapDebug)
	front.SetBuild(buildLabel())
	ui.SetWindowKernel(o.mitchell)
	if err := front.SetShopStockMultiplier(max(launchset.ShopStockMultiplier.Min, o.shopStockMultiplier)); err != nil {
		return nil, err
	}
	front.SetRandomLaunch(o.seed, o.seedSet, o.originalRandom)
	front.Options = preferences
	front.LoadOptions()
	if o.noMusic {
		// DIV-2860: the original's -nomusic clears music availability.
		front.MusicBank = nil
	}
	return front, nil
}

func startupSoundOptions(store game.OptionsStore, o options) game.SoundOptions {
	sound, _ := store.SoundOptions(game.SoundOptions{Enabled: o.sound, Volume: o.volume})
	if o.soundSet {
		sound.Enabled = o.sound
	}
	if o.volumeSet {
		sound.Volume = o.volume
	}
	if o.headless != "" {
		sound.Enabled = false
	}
	return sound
}

// armNewGameDoor decides what generation for o.startMission is wired to, once app
// and front are built and that mission is already known to name a real mission
// (run's own MissionMap check at the call site). It is split out of run so a
// test can drive App.HeadlessActivate("new game") against the exact wiring a
// window gets, without opening one — see cmd/againrom's own
// TestNewGameOpensGenerationDirectly.
//
// o.missionSet, NOT o.mission's value, decides between the two arms: the flag
// value alone does not say whether the flag was given, so the number cannot tell
// a bare launch from an explicit "-mission 10". SET means -mission is a direct
// entry for development and bypasses the menu, arming generation before the
// first window frame exactly as normal startup always did before the owner's
// reversal (docs/divergences DIV-523). UNSET means the menu is what a bare
// launch shows, and NEW GAME there arms the same setup instead, through
// SetNewGameChargen.
//
// begin IS ONE CLOSURE SHARED BY BOTH ARMS. Whichever door reaches it, a
// confirmed spread does what front.NewGameBegin(o.startMission(front)) does
// for the install's game: the first game opens that mission, the second game
// commits its new campaign and shows its first town.
// A base without generation uses DirectNewGame and ignores -hero.
func armNewGameDoor(app *ui.App, front *game.FrontEnd, o options) error {
	if front.Base().Profile.Limits.NoCharacterGeneration {
		if o.missionSet {
			return app.OpenMission(front.DirectNewGame(o.startMission(front)))
		}
		return nil
	}
	begin := front.NewGameBegin(o.startMission(front))
	if o.missionSet {
		begin = front.MissionBegin(o.startMission(front))
		if err := app.OpenChargen(ui.NewChargen(front.ChargenSetup()), begin); err != nil {
			return err
		}
		// -hero accepts the screen for that hero as it opened; a start the
		// screen refuses leaves it showing with its line.
		if o.heroSet {
			app.AcceptChargenHero(o.hero.Female(), o.hero.Mage())
		}
		return nil
	}
	app.SetNewGameChargen(func() *ui.ChargenEntry {
		return &ui.ChargenEntry{Model: ui.NewChargen(front.ChargenSetup()), Begin: begin}
	})
	return nil
}

func chargenSummary(front *game.FrontEnd) string {
	setup := front.ChargenSetup()
	names := make([]string, 0, len(setup.Choices)+len(setup.Stats))
	for _, c := range setup.Choices {
		names = append(names, c.Name)
	}
	for _, s := range setup.Stats {
		names = append(names, s.Name)
	}
	return fmt.Sprintf("againrom: chargen offers %s; budget %d", strings.Join(names, ", "), setup.Budget)
}

// run is the whole command, with its inputs and outputs injected so that both
// the exit status and the environment fallback are testable without mutating the
// process.
//
// Every startup failure is reported on the error stream and exits non-zero, in
// the windowed and the headless mode alike. That includes an install missing an
// archive the menu itself never reads: the application should say so before the
// user picks a map, not after.
func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	executable, _ := os.Executable()
	userConfigDir, _ := os.UserConfigDir()
	return runWithProfilePaths(args, getenv, stdout, stderr, executable, userConfigDir)
}

// refuseUsage prints the usage and, last, the reason: the starter shows the
// last line of a program that ended with an error.
func refuseUsage(stderr io.Writer, reason string) int {
	fmt.Fprintf(stderr, "%s\nagainrom: %s\n", usage, reason)
	return 2
}

func runWithProfilePaths(args []string, getenv func(string) string, stdout, stderr io.Writer, executable, userConfigDir string) int {
	o, err := parse(args)
	var help helpRequest
	if errors.As(err, &help) {
		fmt.Fprint(stdout, help.text)
		if consoleOf() == pathdialog.OwnConsole {
			fmt.Fprint(stdout, "\nPress Enter to close. Нажмите Enter, чтобы закрыть окно.")
			_, _ = fmt.Scanln()
		}
		return 0
	}
	if err != nil {
		var unknown unknownFlag
		isUnknown := errors.As(err, &unknown)
		// An unknown flag opens no window for a caller who reads the refusal.
		if (!(isUnknown && consoleOf() == pathdialog.CallerConsole) || getenv(launchset.UnreadEnv) != "") && !launchset.RequestsFlag(args, launchset.Check.Flag, launchset.Version.Flag,
			"headless", "media-check", "owner-fidelity-check", "dump-base", "pack-mod", "pack-out", "pack-replace") {
			tellPlayer(o, getenv, err.Error())
		}
		if isUnknown {
			// The last line is the one the starter shows.
			fmt.Fprintf(stderr, "againrom: %s\nagainrom: %s\n", unknown.russian(), unknown.english())
			return 2
		}
		return refuseUsage(stderr, err.Error())
	}
	if o.editor {
		return editorapp.Run(program.Source, o.editorArgs, stdout, stderr, func(reason string) {
			tellPlayer(o, getenv, reason)
		})
	}
	if o.version {
		fmt.Fprintln(stdout, versionLine())
		return 0
	}
	if o.packMod != "" {
		path, err := game.PackModReport(o.packMod, o.packOut, o.packReplace, func(line string) { fmt.Fprintln(stdout, line) })
		if err != nil {
			fmt.Fprintln(stderr, "againrom: -pack-mod:", err)
			return 1
		}
		fmt.Fprintln(stdout, "againrom: packed", o.packMod, "into", path)
		return 0
	}
	fail := func(code int, err error) int {
		fmt.Fprintln(stderr, "againrom:", err)
		tellPlayer(o, getenv, err.Error())
		return code
	}
	mods, err := resolveMods(o, executable)
	if err != nil {
		return fail(2, err)
	}

	// THE SCENARIO IS READ BEFORE THE ASSET ROOT IS REQUIRED. A synthetic
	// scenario states its own world and reads no game file at all, so demanding
	// a root for it would make the one mode that needs no install the one mode
	// that refuses to run without one.
	var scenario game.HeadlessScenario
	if o.headless != "" {
		scenario, err = game.ReadHeadlessScenario(o.headless)
		if err != nil {
			fmt.Fprintln(stderr, "againrom: headless scenario:", err)
			return 2
		}
		// A scenario has no sound device adapter. This is the same supported
		// silent state as -sound=false, selected before NewFrontEnd opens audio.
		o.sound = false
		if scenario.AssetSource() == game.AssetsSynthetic {
			if err := runSyntheticStage(scenario, stdout, stderr); err != nil {
				fmt.Fprintln(stderr, "againrom: headless:", err)
				return 1
			}
			return 0
		}
	}

	// Flag over environment over unset, decided in the one place that already
	// owns that precedence.
	root, rootFrom := game.FindAssetRoot(
		game.AssetRootSource{Kind: game.AssetRootFlag, Value: o.assets},
		game.AssetRootSource{Kind: game.AssetRootEnvironment, Value: getenv("AGAINROM_ASSETS")},
		game.AssetRootSource{Kind: game.AssetRootProcessFolders, Value: executable},
	)

	// A COPY OF THIS BINARY SITTING IN THE GAME FOLDER CONFIGURES ITSELF.
	// Discovery is the LAST step of the precedence, so -assets and
	// AGAINROM_ASSETS both still win and no existing invocation changes.
	//
	// It reports the root it picked. A configured root is already printed in the
	// launch line below, but the mission stage returns before that line and a
	// discovered root is the one case where nobody typed the path — a run that
	// silently chose between two installs on the same machine would be
	// unattributable.
	if root != "" && rootFrom == game.AssetRootProcessFolders {
		fmt.Fprintf(stderr, "againrom: no -assets and no AGAINROM_ASSETS; using the install found at %s\n", root)
	}
	if root == "" {
		// A game folder that lacks an archive is not discovered.
		reason := "no asset root configured; pass -assets or set AGAINROM_ASSETS, or run this binary from inside the game folder"
		if lacking := game.LackingInstall(executable); lacking != nil {
			reason = game.NotInstallText(lacking.Root, lacking.Missing)
		}
		tellPlayer(o, getenv, reason)
		return refuseUsage(stderr, reason)
	}

	// THE BASE IS DETECTED BEFORE ANYTHING IS BUILT FROM THE INSTALL. -base is a
	// demand on the result. A root that merely lacks archives keeps the message
	// the front end gives for it; a known build missing a file of its profile is
	// refused here, naming the file.
	match, baseErr := game.DetectBase(root)
	var partial *base.PartialError
	switch {
	case baseErr == nil:
		if err := base.Require(o.base, match); err != nil {
			return fail(2, err)
		}
	case o.base != "" || errors.As(baseErr, &partial):
		return fail(2, baseErr)
	}

	// THE MODS RUN BEFORE ANYTHING IS BUILT FROM THE INSTALL: a script error, a
	// refused setting or a refused order stops the launch here, naming the mod.
	missionStage := o.headless != "" && scenario.StageName() == game.StageMission
	var modRun modrt.Result
	if len(mods) > 0 {
		o.ruleOutput = stderr
		if modRun, err = activateMods(o, mods, root); err != nil {
			return fail(2, err)
		}
	}

	// THE MISSION STAGE RETURNS BEFORE THE FRONT END IS BUILT. Such a scenario
	// drives one mission's simulation and reaches no menu, no font, no sprite
	// sheet and no save directory, so building the whole front end for it would
	// load assets nothing in the run reads and would make a play scenario fail
	// on an install whose menu graphics are the only thing wrong with it.
	if missionStage && len(mods) == 0 {
		if err := runMissionStage(root, o, scenario, stdout, stderr); err != nil {
			fmt.Fprintln(stderr, "againrom: headless:", err)
			return 1
		}
		return 0
	}

	if o.dumpBase != "" {
		// The dump plays nothing and reads no profile.
		o.sound = false
	}
	profileOptions := o
	if o.headless != "" && scenario.Saves != "" {
		profileOptions.saves = scenario.Saves
	}
	var profile game.RuntimeProfile
	orig := game.OriginalStore{Dir: root}
	if !missionStage && (profileOptions.saves != "" || !o.check && !o.mediaCheck && o.dumpBase == "") {
		profile, orig, err = loadSources(root, profileOptions, executable, userConfigDir)
		if err != nil {
			if o.testPlay {
				return fail(1, fmt.Errorf("test play profile unavailable: %w", err))
			}
			fmt.Fprintln(stderr, "againrom: profile unavailable:", err)
		}
	}
	brought := 0
	if o.headless == "" {
		if brought, err = profile.BringPlayerFiles(root); err != nil {
			fmt.Fprintln(stderr, "againrom: player files left behind:", err)
		}
	}
	preferences := profile.Options
	if missionStage {
		preferences = game.OptionsStore{}
	}
	modRun.Files.Whole = o.check
	front, err := modFrontEnd(root, o, preferences, modRun.Files)
	if err != nil {
		var notInstall *base.NotInstallError
		if errors.As(baseErr, &notInstall) {
			fmt.Fprintln(stderr, "againrom:", err)
			err = errors.New(game.NotInstallText(notInstall.Root, notInstall.Missing))
		}
		return fail(1, err)
	}
	crashreport.Note("game %s", front.Base().Profile.ID)
	for _, m := range modRun.Ordered {
		crashreport.Note("mod %s %s", m.Manifest.ID, m.Manifest.Version)
	}
	var applied []string
	if len(mods) > 0 {
		if err := front.SetMods(modRun.Rules, modRun.Set, o.modsAcceptUnmarked); err != nil {
			return fail(1, err)
		}
		report, err := front.SetModData(modRun.Data, modRun.Views...)
		applied = report.Applied
		for _, w := range report.Warnings {
			fmt.Fprintln(stderr, "againrom: warning:", w)
		}
		if err != nil {
			return fail(2, err)
		}
		for _, o := range report.Overrides {
			fmt.Fprintln(stderr, "againrom: override:", o)
		}
		for _, o := range front.ModFileOverrides() {
			fmt.Fprintln(stderr, "againrom: override:", o)
		}
	}
	if missionStage {
		if err := runModMissionStage(front, scenario, stdout, stderr); err != nil {
			fmt.Fprintln(stderr, "againrom: headless:", err)
			return 1
		}
		return 0
	}
	if o.dumpBase != "" {
		return dumpBase(front, o.dumpBase, stdout, stderr)
	}
	if o.fidelityCheck != "" {
		fmt.Fprintf(stdout, "againrom: owner fidelity witness build=%s assets=%s\n", launchStamp(), root)
		if err := front.WitnessOwnerFidelity(root, o.fidelityCheck, stdout); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	if o.mediaCheck {
		front.Cutscenes = front.OpenCutscenes(game.CutsceneArchive(o.fourX, o.eightX))
		fmt.Fprintf(stdout, "againrom: media witness build=%s assets=%s files=read-only\n", launchStamp(), root)
		if err := front.WitnessMedia(stdout); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}

	if o.check {
		fmt.Fprintln(stdout, front.CheckLine())
		for _, l := range front.BaseLines() {
			fmt.Fprintln(stdout, l)
		}
		broken := false
		if len(mods) > 0 {
			for _, issue := range modRun.PageErrors {
				fmt.Fprintln(stderr, "againrom: error:", issue)
				broken = true
			}
			warnings, err := front.CheckModPages(modRun)
			if err != nil {
				fmt.Fprintln(stderr, "againrom: error:", err)
				broken = true
			}
			for _, msg := range warnings {
				fmt.Fprintln(stderr, "againrom: warning:", msg)
			}
			for _, l := range modLines(modRun) {
				if strings.HasPrefix(l, "againrom: warning:") {
					fmt.Fprintln(stderr, l)
				} else {
					fmt.Fprintln(stdout, l)
				}
			}
			for _, l := range applied {
				fmt.Fprintln(stdout, "againrom:", l)
			}
			for _, line := range front.MissionChecks() {
				if line.Level == "route" {
					fmt.Fprintln(stdout, "againrom:", line.Text)
				} else {
					fmt.Fprintf(stderr, "againrom: %s: %s\n", line.Level, line.Text)
					broken = broken || line.Level == "error"
				}
			}
		}
		// THE CHECK MODE ACCEPTS -mission TOO and reports the same outcome without
		// opening a window. All three startup failures are settled before anything
		// a window touches, so the headless run and the windowed one agree about
		// whether a mission can be started.
		if !o.picker {
			line, err := front.MissionLine(o.startMission(front))
			if err != nil {
				fmt.Fprintln(stderr, "againrom:", err)
				return 1
			}
			fmt.Fprintln(stdout, line)
			// THE ADVANCE LINE COMES RIGHT AFTER THE MISSION LINE, on the same
			// "-check -mission N" run and about the SAME mission: MissionLine answers
			// what mission N itself is, this answers what winning it would do, and it
			// runs the real decision — starting mission N and, where a successor
			// comes back, starting that mission too — rather than reporting a guess
			// (front.AdvanceLine's own doc).
			advance, err := front.AdvanceLine(o.startMission(front))
			if err != nil {
				fmt.Fprintln(stderr, "againrom:", err)
				return 1
			}
			fmt.Fprintln(stdout, advance)
			if !front.Base().Profile.Limits.NoCharacterGeneration {
				fmt.Fprintln(stdout, chargenSummary(front))
			}
		}
		if broken {
			return 2
		}
		return 0
	}

	if o.headless != "" {
		front.SetDeterministicFrames(true)
		app := front.App("againrom-headless")
		defer app.StopAudio()
		defer app.FlushBackground()
		if scenario.OriginalSaves != "" {
			orig = game.OriginalStore{Dir: scenario.OriginalSaves}
		}
		if profile.Saves.Dir != "" {
			fmt.Fprintln(stderr, "againrom: headless saves in", profile.Saves.Dir)
		}
		front.ConfigureSaveSeams(app, profile.Saves, orig, nil)
		front.ConfigureCharacters(app, profile.Characters)
		if err := app.SetModScreens(game.ModScreens(modRun.Screens, modRun.Rules, front.Words.Engine), modRun.Views...); err != nil {
			fmt.Fprintln(stderr, "againrom:", err)
			return 2
		}
		for _, msg := range app.ModEntryWarnings() {
			fmt.Fprintln(stderr, "againrom:", msg)
		}
		if err := game.RunHeadlessScenario(front, app, scenario, stdout, stderr); err != nil {
			fmt.Fprintln(stderr, "againrom: headless:", err)
			return 1
		}
		return 0
	}

	// A normal GUI run states the exact checkout and build revision before the
	// window opens, and repeats their compact form in the OS window title. This
	// is intentionally after the headless/check exits: their output formats are
	// already machine-readable contracts, while this line diagnoses which live
	// executable the owner is actually accepting.
	for _, l := range front.BaseLines() {
		fmt.Fprintln(stderr, l)
	}
	source, stamp := launchSource(), launchStamp()
	fmt.Fprintf(stderr, "againrom: launch source=%s build=%s assets=%s profile=%s\n", source, stamp, root, profile.Directory)
	if len(mods) > 0 {
		fmt.Fprintf(stderr, "againrom: %d mod(s) active, mod-set %s\n", len(modRun.Ordered), modRun.Set.Digest())
	}
	if o.movies {
		front.Cutscenes = front.OpenCutscenes(game.CutsceneArchive(o.fourX, o.eightX))
	}
	app := front.App(fmt.Sprintf("againrom [%s %s]", filepath.Base(source), stamp))
	app.SetMenuLabel(menuLabel())
	app.SetWindowed(o.window)
	app.SetCursorInWindow(o.cursorInWindow)
	if err := app.SetModScreens(game.ModScreens(modRun.Screens, modRun.Rules, front.Words.Engine), modRun.Views...); err != nil {
		return fail(2, err)
	}
	for _, msg := range app.ModEntryWarnings() {
		fmt.Fprintln(stderr, "againrom:", msg)
	}
	if profile.Saves.Dir != "" {
		fmt.Fprintln(stderr, "againrom: saves in", profile.Saves.Dir)
	}
	if profile.WriteFault != nil {
		fmt.Fprintln(stderr, "againrom: the profile folder beside the game took no test write:", profile.WriteFault)
	}
	front.ConfigureSaveSeams(app, profile.Saves, orig, nil)
	front.ConfigureCharacters(app, profile.Characters)
	// NEW GAME IS THE GENERATION DOOR FOR MISSION N, NOT NORMAL STARTUP (owner
	// reversal; docs/divergences DIV-523 carries the ruling this replaces).
	// The window always opens at the main menu now — app.Run below draws
	// ScreenMenu's own first frame — and what pressing NEW GAME there does is
	// decided once, here, before that ever happens. -picker alone skips this
	// block and leaves NEW GAME at its own zero value, the former map-picker
	// route front.App already wired above through SetChargenGate.
	//
	// -mission N, GIVEN EXPLICITLY (o.missionSet, not o.mission's value: the
	// flag's value alone does not say it was given, so it cannot tell a bare
	// launch from "-mission 10"), is the one case that still bypasses the
	// menu — a direct entry for development, arming generation before the
	// first window frame exactly as normal startup always did before the
	// reversal. Left implicit, the same setup instead becomes what NEW GAME
	// itself arms, through SetNewGameChargen, so the menu is what a bare
	// launch actually shows.
	//
	// THIS DOOR IS A FRESH START EITHER WAY, which is why both arms take the
	// same screen NEW GAME does: a process that begins inside a mission has no
	// won mission behind it and nothing to have carried out of one. The
	// campaign's OWN transitions, which do have something to carry, are
	// elsewhere entirely — front.App's gate does not see them and neither
	// does this statement.
	//
	// THE CONFIRM CALLBACK OPENS NOTHING ITSELF. It hands back a MapOpener,
	// exactly as MissionOpener does, and the same flow.enter every other entry
	// path uses is what eventually enters it — which is also why a mission whose
	// MAP will not decode is reported on the generation screen's own message
	// line rather than before the window opens. That is the price of putting a
	// screen in front of it, and it is the same price a picker row has always
	// paid for a map that will not decode.
	//
	// A NUMBER THAT NAMES NO MISSION AT ALL still never opens a window (0140).
	// game.MissionMap decides that WITHOUT reading an archive — it refuses a
	// number that is not positive and composes an address for every other — so
	// the half of the old refusal that can be settled before anything is opened
	// still is, and only the half that needs the map itself moved onto the
	// screen. It is asked here rather than inside begin because a command line
	// that could never have worked should not first cost the player a spread
	// or, on the menu-first route, a click.
	if o.picker {
		app.SetNewGameDirect(nil)
	} else {
		if _, ok := game.MissionMap(o.startMission(front)); !ok {
			reason := fmt.Sprintf("%d names no mission", o.startMission(front))
			tellPlayer(o, getenv, reason)
			return refuseUsage(stderr, reason)
		}
		if err := armNewGameDoor(app, front, o); err != nil {
			return fail(1, err)
		}
	}

	// The folder the report was opened in, checked the same way: a profile in an
	// install has none, and nothing there is read or marked.
	if _, folder, err := o.profileLaunch().CrashFolder(executable, userConfigDir); err == nil {
		if path := crashreport.Untold(folder); path != "" {
			dirs := crashDirs(profile.Directory, root)
			app.SetCrashNotice(path, func() { crashreport.Seen(path, dirs...) })
		}
	}
	if brought > 0 {
		fmt.Fprintf(stderr, "againrom: %d saves and characters brought into %s\n", brought, profile.Directory)
		app.SetSavesNotice(profile.Saves.Dir, nil, nil)
	} else if dir, names, seen := profile.UnmarkedSaves(root); len(names) != 0 {
		app.SetSavesNotice(dir, names, func() {
			if err := seen(); err != nil {
				fmt.Fprintln(stderr, "againrom: cannot record saves notice:", err)
			}
		})
	}
	gameWindowIcon()
	if err := desktop.run(app); err != nil {
		return fail(1, err)
	}
	return 0
}
