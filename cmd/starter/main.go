// Command starter is the launcher for againrom: it chooses a base game, the
// mods to load and the game's parameters, keeps them in an ini file, and starts
// againrom.exe with the resulting command line. It reads game folders only to
// look at them and writes only its own ini file. Its Editor starts
// the game beside the starter in its editor mode, which serves every game.
//
//	starter [-ini <path>] [-screenshot <png> [-screenshot-page <page>]] [-version]
//
// The ini file defaults to starter.ini in the folder of starter.exe. The game
// program defaults to againrom.exe in that folder, and the mods directory to
// its mods subfolder; the ini can name others.
//
// -screenshot draws the window once into a PNG and exits, without opening a
// window. -screenshot-page names the page: front, second (the second game
// chosen), editor, modules, module (the settings of the first mod that has
// some), missions, settings, more, advanced, starter (the tabs of all settings),
// about, check, number and wrong (a number being typed, and one that is
// refused), or refused, the front page with what a start of the selected game
// would refuse. No game is started; check runs its look at the folder.
//
// # Ini format
//
//	[starter]
//	againrom =
//	close-on-play = false
//	last-base = en
//	last-rom1 = en
//	last-rom2 =
//	language = ru
//
//	[bases]
//	en = C:\Games\againrom\en
//
//	[base-games]
//	en = rom1
//
//	[mods]
//	dir =
//	enabled = alpha,beta
//	enabled-rom1 = alpha,beta
//	plain-rom1 = false
//	enabled-rom2 = alpha
//	plain-rom2 = false
//
//	[options]
//	sound = default
//	volume =
//	movies = true
//	video = normal
//	markers = false
//	saves =
//	mission =
//	picker = false
//	skill =
//	extra =
//
// againrom names the game program (empty: againrom.exe beside the starter),
// last-base the key of the selected base, last-rom1 and last-rom2 the keys of
// the first and the second game's base used last, base-games the game of each
// base the starter has seen, language the starter's
// own words' (ru or en; the selected base's while absent, and the computer's with no
// base), dir the mods folder (empty: mods
// beside the starter), enabled-rom1 and enabled-rom2 the ticked mods of each
// game, plain-rom1 and plain-rom2 whether it runs without them, and enabled what
// runs with the selected game. sound is default,
// on or off; volume is empty (the game's saved preference) or 0-100; video is
// normal, 4x or 8x; picker opens the map picker for New Game; skill is empty,
// blade, axe, bludgen, pike or shooting; extra is a free argument line split on
// blanks, double quotes grouping.
//
// Values are the text after the first '=' without surrounding blanks; a
// comment is a whole line starting with ';' or '#'. Keys the starter does not
// know and comment lines survive a save.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"againrom/internal/toolpic"
	basepkg "againrom/pkg/base"
	"againrom/pkg/crashreport"
	"againrom/pkg/hostfile"
	"againrom/pkg/installinfo"
	"againrom/pkg/launch"
	"againrom/pkg/pathdialog"
	"againrom/pkg/systemlang"
)

func main() {
	desktop.tell = pathdialog.Tell
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func realDeps() deps {
	return deps{
		run: func(exe string, args []string) (string, error) {
			return launch.For(exe, args).Run(2 * time.Minute)
		},
		start: func(exe string, args []string, failed func(line string)) error {
			return launch.For(exe, args).StartWatched(failed)
		},
		paste:   clipboardText,
		inspect: installinfo.Inspect,
		async:   func(f func()) { go f() },
		speaks:  systemlang.Code,
	}
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("starter", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	iniPath := fs.String("ini", "", "settings file (default: starter.ini beside this program)")
	shot := fs.String("screenshot", "", "draw the window into this PNG file and exit, opening no window")
	page := fs.String("screenshot-page", "front", "the page -screenshot draws, such as front, modules or settings")
	version := fs.Bool("version", false, "print the program name, version and source revision, and exit")
	fail := func(err error) int {
		fmt.Fprintln(stderr, "starter:", err)
		if desktop.tell != nil && err != flag.ErrHelp && !launch.RequestsFlag(args, "version", "screenshot") {
			_ = desktop.tell("AgainROM", err.Error())
		}
		return 1
	}
	err := fs.Parse(withoutProcessSerial(args))
	if err == nil && fs.NArg() != 0 {
		err = fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	open, known := pages[*page]
	if err == nil && !known {
		err = fmt.Errorf("no page %q", *page)
	}
	if err != nil {
		fail(err)
		fmt.Fprintln(stderr, "usage: starter [-ini <path>] [-screenshot <png> [-screenshot-page <page>]] [-version]")
		return 2
	}
	if *version {
		fmt.Fprintln(stdout, versionLine())
		return 0
	}
	self, err := os.Executable()
	if err != nil {
		return fail(err)
	}
	settingsFile := defaultINIPath(filepath.Dir(self))
	configDir, _ := os.UserConfigDir()
	if profile := bundleProfile(self, runtime.GOOS, configDir); profile != "" {
		if settingsFile, err = prepareBundleProfile(profile); err != nil {
			return fail(err)
		}
	}
	if *iniPath == "" {
		*iniPath = settingsFile
	}
	if *shot == "" {
		// The programs this one starts read the same settings file.
		file, err := filepath.Abs(*iniPath)
		if err == nil {
			err = os.Setenv(launch.StarterINIEnv, file)
		}
		if err != nil {
			return fail(err)
		}
	}
	d := realDeps()
	if *shot != "" {
		d.async = func(f func()) { f() }
	}
	var report *crashreport.Report
	if *shot == "" {
		_, _, s, _ := readSettings(*iniPath)
		named := launch.NamedSaves(strings.TrimSpace(s.Saves), os.Getenv(launch.ProfileEnv)) != ""
		report = openCrashReport(self, s.profileFolder(self, runtime.GOOS), named)
	}
	a := newApp(*iniPath, self, runtime.GOOS, program.Version(), d)
	if *shot != "" {
		a.poll()
		open(a)
		a.poll()
		return writeScreenshot(a, *shot, stderr)
	}
	err = runWindow(a)
	report.Close()
	if err != nil {
		return fail(err)
	}
	return 0
}

// openCrashReport starts the starter's crash report in profile, where the game
// looks for it at its next start. A folder that cannot be written, or that
// lies in an install and is not the private profile, gives way to the user
// configuration directory's. A profile the player named is never the private
// one.
func openCrashReport(self, profile string, named bool) *crashreport.Report {
	profiles := []string{profile}
	if config, err := os.UserConfigDir(); err == nil {
		profiles = append(profiles, filepath.Join(config, launch.PrivateProfile))
	}
	fence := hostfile.Fence{Archives: basepkg.MarkArchives()}
	for i, dir := range profiles {
		private := filepath.Base(dir) == launch.PrivateProfile && (i > 0 || !named)
		if !private && fence.RefuseOriginalWriteTarget(filepath.Join(dir, crashreport.Folder), "") != nil {
			continue
		}
		report, err := crashreport.Open(filepath.Join(dir, crashreport.Folder), "starter", versionLine(),
			crashreport.Dir{Name: "<profile>", Path: dir}, crashreport.Dir{Name: "<program>", Path: filepath.Dir(self)})
		if err == nil {
			return report
		}
	}
	return nil
}

func writeScreenshot(a *app, path string, stderr io.Writer) int {
	if err := toolpic.WritePNG(path, a.render()); err != nil {
		fmt.Fprintln(stderr, "starter:", err)
		return 1
	}
	return 0
}
