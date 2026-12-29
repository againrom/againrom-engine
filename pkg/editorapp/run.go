// Package editorapp is the map editor program, run as the --editor mode of the
// game program. It inspects authored ALM content and saves explicit edited
// copies outside installations, without simulation. Its test play key (F5)
// writes the map as it stands into a test mod in the player profile and starts
// the game beside this program in that mission.
package editorapp

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"againrom/internal/appicon"
	"againrom/pkg/game"
	"againrom/pkg/hostfile"
	"againrom/pkg/launch"
	"againrom/pkg/pathdialog"
	"againrom/pkg/ui"
)

// desktop is the window system the editor ends in: the call that gives the
// window its icon and the call that runs the editor in it. A test replaces both.
var desktop = struct {
	setIcon func([]image.Image)
	run     func(*ui.MapEditor) error
}{ui.SetWindowIcon, (*ui.MapEditor).Run}

// openWindow gives the editor's window its own icon and runs the editor.
func openWindow(e *ui.MapEditor) error {
	desktop.setIcon(appicon.Images(appicon.MapEditor))
	return desktop.run(e)
}

// newInspector opens the install at a root for the editor. A test replaces it.
var newInspector = game.NewMapInspector

// Run is the map editor over its own arguments, carrying the game program's
// version, and returns the process exit status.
func Run(version string, args []string, stdout, stderr io.Writer, tell func(string)) int {
	program.Source = version
	if err := run(args, stdout, stderr); err != nil {
		userConfigDir, _ := os.UserConfigDir()
		reportFailure(stderr, userConfigDir, err)
		if tell != nil && err != flag.ErrHelp && !launch.RequestsFlag(args, launch.EditorList.Flag, "check", "version", "snapshot", "out", "mcp", "windowless") {
			tell(err.Error())
		}
		return 1
	}
	return 0
}

// errorLogName is the file beside the player profile that holds the error of a
// start that could not show it.
const errorLogName = "mapedit-error.log"

// reportFailure shows why the program stopped. It writes the error to stderr; a
// program started without a console has no stderr to write to, and then the
// error is written to errorLogName in the Againrom folder of the user
// configuration directory, the folder the player profile falls back to.
func reportFailure(stderr io.Writer, userConfigDir string, err error) {
	line := "mapedit: " + err.Error() + "\n"
	if _, werr := io.WriteString(stderr, line); werr == nil {
		return
	}
	if userConfigDir == "" {
		return
	}
	dir := filepath.Join(userConfigDir, "Againrom")
	if os.MkdirAll(dir, 0o700) == nil {
		_ = os.WriteFile(filepath.Join(dir, errorLogName), []byte(line), 0o600)
	}
}

// assetRoot is the install the editor reads, from the first source that names
// one: -assets, AGAINROM_ASSETS, the install the program's own folders hold
// (the discovery the game makes), the install that holds the map being opened,
// and the base the starter beside the program has selected.
func assetRoot(flagValue, envValue, mapPath, self string) string {
	root, _ := game.FindAssetRoot(
		game.AssetRootSource{Kind: game.AssetRootFlag, Value: flagValue},
		game.AssetRootSource{Kind: game.AssetRootEnvironment, Value: envValue},
		game.AssetRootSource{Kind: game.AssetRootProcessFolders, Value: self},
		game.AssetRootSource{Kind: game.AssetRootOpenedFile, Value: mapPath},
		game.AssetRootSource{Kind: game.AssetRootStarterBase, Value: self},
	)
	return root
}

func run(args []string, out, stderr io.Writer) error {
	self, _ := os.Executable()
	return runAs(self, args, out, stderr)
}

// runAs is the command as the program at self: its folders and the starter
// beside it name the install when no flag or variable does.
func runAs(self string, args []string, out, stderr io.Writer) error {
	flags := flag.NewFlagSet("mapedit", flag.ContinueOnError)
	assets := flags.String(launch.EditorAssets.Flag, "", launch.EditorAssets.Usage)
	path := flags.String("map", "", "explicit ALM path or catalogue key, e.g. scenario/10.alm")
	starterDir := flags.String(launch.EditorStarterDir.Flag, "", launch.EditorStarterDir.Usage)
	modsDir := flags.String(launch.EditorModsDir.Flag, "", launch.EditorModsDir.Usage)
	list := flags.Bool(launch.EditorList.Flag, launch.EditorList.GameBool(), launch.EditorList.Usage)
	check := flags.Bool("check", false, "load and report every record/warning without opening a window")
	snapshot := flags.String("snapshot", "", "write a headless diagnostic PNG and exit (not GPU readback)")
	selectRecord := flags.String("select", "", "select and jump to Kind:index, e.g. Sack:0")
	size := flags.String("size", "1280x800", "frame dimensions for -snapshot or -windowless")
	detailScroll := flags.Int("scroll-details", 0, "wheel steps down the selected inspector in a diagnostic snapshot")
	triggers := flags.Bool("triggers", false, "show the authored trigger filter")
	focusRef := flags.Int("focus-reference", 0, "focus a selected record's 1-based map reference without changing selection")
	newMap := flags.String("new", "", "start a new map of this size, e.g. 32x32 (width and height, 32 to 256 in steps of 8), or 32x32/altitude40 for a starting height of 0 to 126 (64 without it); with -out the blank map is written and the program exits")
	out2 := flags.String("out", "", "with -new: the new .alm file to write the blank map to; the report is printed and the program exits")
	modDir := flags.String("mod", "", "mod folder Save writes into: Ctrl+S writes the map to the path its data/missions.toml entry names, and refuses a map no entry names")
	mcp := flags.String("mcp", "", "optional editor MCP transport: stdio or http")
	windowless := flags.Bool("windowless", false, "run -mcp stdio without a window")
	mcpAddress := flags.String("mcp-address", "127.0.0.1:0", "MCP HTTP loopback address; port 0 tries the recorded port (8765 in a new record) and, when it is busy, takes a free one for that run")
	mcpNewToken := flags.Bool("mcp-new-token", false, "make a new MCP bearer token and record it; without this the token in the profile's mapedit-mcp.json is reused")
	mcpPace := flags.Duration("mcp-pace", 0, "pause between MCP tool calls (0..1m)")
	debugLog := flags.String("debug-log", "", "file the frame log appends to: one line a second, one line per editor action, one line per slow frame; the environment variable AGAINROM_FRAMELOG names it too")
	debugSlow := flags.Duration("debug-slow", 20*time.Millisecond, "with -debug-log: a frame whose Update, Draw or time since the previous frame reaches this is logged as slow")
	debugCPU := flags.Bool("debug-cpu", false, "with -debug-log: also write a CPU profile of the session to the log path with .cpu.pprof added")
	version := flags.Bool("version", false, "print the program name, game version and source revision, and exit")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *windowless {
		if *mcp != "stdio" {
			return fmt.Errorf("-windowless requires -mcp stdio")
		}
		var debug bool
		flags.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "debug-log", "debug-slow", "debug-cpu":
				debug = true
			}
		})
		if debug {
			return fmt.Errorf("-windowless excludes -debug-log, -debug-slow and -debug-cpu")
		}
	}
	if *mcp != "" && (*list || *check || *snapshot != "" || *out2 != "") {
		return fmt.Errorf("-mcp excludes -list, -check, -snapshot and -out")
	}
	if *version {
		fmt.Fprintln(out, versionLine())
		return nil
	}
	if *mcp != "" && *mcp != "stdio" && *mcp != "http" {
		return fmt.Errorf("-mcp must be stdio or http")
	}
	if *mcpPace < 0 || *mcpPace > time.Minute {
		return fmt.Errorf("-mcp-pace must be between 0 and 1m")
	}
	if flags.NArg() > 1 {
		return fmt.Errorf("unexpected arguments: %v; give one map path, and flags before it", flags.Args())
	}
	if flags.NArg() == 1 {
		if *path != "" || *newMap != "" {
			return fmt.Errorf("a map path argument %q excludes -map and -new", flags.Arg(0))
		}
		*path = flags.Arg(0)
	}
	win, err := ui.ParseWindowSize(*size, image.Point{})
	if err != nil || win.X < 640 || win.Y < 480 || win.X > 3840 || win.Y > 2160 {
		return fmt.Errorf("invalid size %q (640x480..3840x2160)", *size)
	}
	w, h := win.X, win.Y
	if *detailScroll < 0 || *detailScroll > 100000 || (*detailScroll > 0 && (*snapshot == "" || *selectRecord == "")) {
		return fmt.Errorf("-scroll-details requires -snapshot and -select; range 0..100000")
	}
	if *newMap != "" && *path != "" {
		return fmt.Errorf("-new and -map exclude each other")
	}
	if *out2 != "" && *newMap == "" {
		return fmt.Errorf("-out requires -new")
	}
	if *newMap != "" {
		*path = game.NewMapSource(*newMap)
	}
	if *check && *path == "" {
		return fmt.Errorf("-check requires -map")
	}
	if *focusRef < 0 || (*focusRef > 0 && *selectRecord == "") {
		return fmt.Errorf("-focus-reference requires -select and a positive reference index")
	}
	root := assetRoot(*assets, os.Getenv("AGAINROM_ASSETS"), *path, self)
	if root == "" {
		return fmt.Errorf("no asset root: pass -assets, set AGAINROM_ASSETS, or keep the program in the game folder")
	}
	x, err := newInspector(root)
	if err != nil {
		return err
	}
	userConfigDir, _ := os.UserConfigDir()
	ended := make(chan string, 1)
	testPlay := func(root string) game.TestPlayHost {
		return testPlayHost(self, userConfigDir, root, *modsDir, *starterDir, func(line string) { ended <- line })
	}
	x.SetTestPlay(testPlay(root))
	// Both editor loops can switch games.
	mapsFolder := x.MapsFolder
	otherMod := false
	if !*check && !*list && *snapshot == "" && *out2 == "" {
		games := game.NewEditorGames(x, gamesHost(self, *assets, testPlay))
		mapsFolder = games.MapsFolder
		if *modDir != "" {
			need, err := games.GameNeed(*modDir, true)
			otherMod = err == nil && (need.Game != "" || len(need.Choices) > 0)
		}
	}
	if *modDir != "" && !otherMod {
		if err := x.SetMod(*modDir); err != nil {
			return err
		}
	}
	if *out2 != "" {
		target, rows, err := x.WriteNewMap(*path, *out2)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "mapedit: wrote %s (%s)\n", target, *newMap)
		return printFindings(out, rows)
	}
	if *list {
		for _, m := range x.Maps {
			kind := ui.SourceLoose
			if m.FromArchive {
				kind = ui.SourceScenario
			}
			fmt.Fprintf(out, "%s\t%s\n", ui.MapSourceKey(kind, m.Source), m.Text())
		}
		return nil
	}
	e := x.Editor()
	switch {
	case otherMod:
		if err := e.OpenStartupMod(*modDir, *path); err != nil {
			return err
		}
	case ui.NamesMod(*path):
		e.OpenPath(*path)
	case *path != "":
		if err := e.Open(*path); err != nil {
			return err
		}
	}
	e.Layout(w, h)
	if *selectRecord != "" {
		parts := strings.Split(*selectRecord, ":")
		if len(parts) != 2 || e.Document() == nil {
			return fmt.Errorf("-select requires a map and Kind:index")
		}
		n, err := strconv.Atoi(parts[1])
		if err != nil {
			return err
		}
		found := false
		for i, r := range e.Document().Records {
			if strings.EqualFold(parts[0], r.Kind.String()) && r.Index == n {
				e.Select(i, true)
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("record %q not found", *selectRecord)
		}
	}
	if *triggers {
		_ = e.Key("triggers")
	}
	if *focusRef > 0 && !e.FocusReference(*focusRef) {
		return fmt.Errorf("map reference %d is unavailable", *focusRef)
	}
	if *snapshot != "" {
		e.ScrollDetails(*detailScroll)
		pic, note, err := e.HeadlessFrame()
		if err != nil {
			return err
		}
		// The picture is encoded into a new file; a failed encoding leaves
		// what it wrote.
		if _, err := hostfile.Commit(hostfile.Set{Files: []hostfile.File{{
			Path: *snapshot, Perm: 0600, Staging: hostfile.Direct, Overwrite: hostfile.Refuse, Keep: true,
			Stream: func(w io.Writer) error { return png.Encode(w, pic) },
		}}}); err != nil {
			return err
		}
		fmt.Fprintln(out, note)
		return nil
	}
	if *check {
		if e.Document() == nil {
			return fmt.Errorf("-check requires -map")
		}
		d := e.Document()
		fmt.Fprintf(out, "mapedit: %s %dx%d; %d records; authored data, no simulation\n", d.Source, d.Width, d.Height, len(d.Records))
		for _, r := range d.Records {
			fmt.Fprintf(out, "%s #%d type=%d spatial=%v cell=%d,%d %s", r.Kind, r.Index, r.Section, r.Spatial, r.Cell.X, r.Cell.Y, r.Label)
			if r.Warning != "" {
				fmt.Fprintf(out, " WARNING: %s", r.Warning)
			}
			fmt.Fprintln(out)
			if *selectRecord != "" && r.Kind == d.Records[e.Selected()].Kind && r.Index == d.Records[e.Selected()].Index {
				for _, line := range r.Lines {
					fmt.Fprintf(out, "  %s", line.Text)
					if line.Reference > 0 {
						fmt.Fprintf(out, " [map reference %d]", line.Reference)
					}
					fmt.Fprintln(out)
				}
			}
		}
		return reportFindings(out, d)
	}
	e.SetMapsFolder(mapsFolder)
	e.SetProgramFailures(ended)
	host := &mcpHost{editor: e, address: *mcpAddress, pace: *mcpPace, self: self, config: userConfigDir, root: root, diagnostic: stderr}
	defer host.close()
	if !*windowless {
		e.SetPathDialog(pathdialog.Show, root)
		e.SetMCPSwitch(host.switchTo, *mcp == "stdio")
	}
	if err := host.startConfigured(*mcp, *mcpNewToken, os.Stdin, out); err != nil {
		return err
	}
	if *windowless {
		return e.RunWindowless(w, h, stderr)
	}
	loadPanelProfile(e, self, userConfigDir, root)
	if *debugLog == "" {
		*debugLog = os.Getenv(ui.FrameLogEnv)
	}
	if *debugLog != "" {
		if *debugSlow <= 0 {
			return fmt.Errorf("-debug-slow must be positive")
		}
		cpu := *debugCPU || os.Getenv(ui.FrameLogCPUEnv) != ""
		e.SetFrameLog(ui.FrameLogOptions{Path: *debugLog, Slow: *debugSlow, CPU: cpu})
		fmt.Fprintf(stderr, "mapedit: debug log %s\n", *debugLog)
	} else if *debugCPU {
		return fmt.Errorf("-debug-cpu requires -debug-log or %s", ui.FrameLogEnv)
	}
	return openWindow(e)
}

// gamesHost is how the editor at self finds and reads the install of a game: the
// folders the start names, then the folders of the starter beside it, which also
// keeps one chosen in the editor.
func gamesHost(self, assets string, testPlay func(root string) game.TestPlayHost) game.EditorGamesHost {
	dir := filepath.Dir(self)
	return game.EditorGamesHost{
		Open:     newInspector,
		TestPlay: testPlay,
		Folders:  append([]string{assets, os.Getenv(launch.AssetsEnv)}, launch.ProcessDirs(self)...),
		Listed: func(name string, holds func(string) bool) (string, bool) {
			return launch.StarterBaseOf(dir, name, holds)
		},
		Keep: func(name, path string) error { return launch.KeepStarterBase(dir, name, path) },
	}
}

// reportFindings prints the map report the window shows, one line per finding
// and a count line, and fails when the map holds an error.
func reportFindings(out io.Writer, d *ui.InspectionDocument) error {
	c, ok := ui.Seam[ui.InspectionChecker](d.Edits)
	if !ok {
		return nil
	}
	rows := c.Report()
	if err := printFindings(out, rows); err != nil {
		return err
	}
	if errs, _ := ui.CountFindings(rows); errs > 0 {
		return fmt.Errorf("%s holds %d errors", d.Source, errs)
	}
	return nil
}

// printFindings prints one line per finding and the count line.
func printFindings(out io.Writer, rows []ui.InspectionFinding) error {
	for _, f := range rows {
		fmt.Fprintln(out, f.Line())
	}
	errs, warnings := ui.CountFindings(rows)
	fmt.Fprintf(out, "report: %d errors, %d warnings\n", errs, warnings)
	return nil
}

// testPlayHost starts the game beside the editor. An explicit modsDir
// overrides the starter folder. failed receives the game error on exit.
func testPlayHost(self, userConfigDir, root, modsDir, starterDir string, failed ...func(line string)) game.TestPlayHost {
	var tell func(line string)
	if len(failed) != 0 {
		tell = failed[0]
	}
	read := func(game string) launch.StarterMods {
		m := launch.StarterGameMods(filepath.Dir(self), game)
		if strings.TrimSpace(modsDir) != "" {
			m.Folder = modsDir
		} else if m.Folder != "" && starterDir != "" && !filepath.IsAbs(m.Folder) {
			m.Folder = filepath.Join(starterDir, m.Folder)
		}
		m.Folder = launch.ModsFolder(m.Folder, filepath.Dir(self))
		return m
	}
	return game.TestPlayHost{
		ModsFolder:  read("").Folder,
		StarterMods: read,
		Installs: func() []string {
			bases, _ := launch.StarterBases(filepath.Dir(self))
			roots := make([]string, len(bases))
			for i, b := range bases {
				roots[i] = b.Path
			}
			return roots
		},
		Profile: func() (game.RuntimeProfile, error) {
			return game.ResolveRuntimeProfile("", self, userConfigDir, root)
		},
		Game:  launch.Beside(self, "againrom", runtime.GOOS),
		Start: func(program string, args []string) error { return launch.For(program, args).StartWatched(tell) },
	}
}
