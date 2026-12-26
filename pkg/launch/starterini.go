package launch

import (
	"os"
	"path/filepath"
	"strings"

	"againrom/pkg/ini"
)

// Section and key names of the starter's settings file that name the game
// roots; the starter writes them and every program that wants the selected
// root reads them through ReadBases and SelectedBase.
const (
	StarterSection = "starter"
	BasesSection   = "bases"
	LastBaseKey    = "last-base"
)

// Section and keys of the starter's settings file that name the mods folder
// and the mods enabled in it.
const (
	ModsSection    = "mods"
	ModsDirKey     = "dir"
	ModsEnabledKey = "enabled"
)

// EnabledMods is the ids of the mods the settings file f enables for the game it
// selects, in file order; the starter keeps the list and the editor reads it.
func EnabledMods(f *ini.File) []string {
	return ModList(f, ModsEnabledKey)
}

// ModList is the ids the settings file f lists under key of its mods section.
func ModList(f *ini.File, key string) []string {
	v, _ := f.Get(ModsSection, key)
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// StarterEnabled is EnabledMods of the starter.ini in the folder dir, none
// when it cannot be read.
func StarterEnabled(dir string) []string {
	data, err := os.ReadFile(StarterINI(dir))
	if err != nil {
		return nil
	}
	f, _ := ini.Parse(data)
	return EnabledMods(f)
}

// ModsFolder is the one mods folder of the programs in the folder programDir,
// read by the starter's scan and the game and written by the editor's Publish:
// the folder named, else the mods folder beside the programs.
func ModsFolder(named, programDir string) string {
	if d := strings.TrimSpace(named); d != "" {
		return d
	}
	return filepath.Join(programDir, "mods")
}

// StarterModsDir is the mods folder the starter.ini in the folder dir names,
// blank when it names none or cannot be read.
func StarterModsDir(dir string) string {
	data, err := os.ReadFile(StarterINI(dir))
	if err != nil {
		return ""
	}
	f, _ := ini.Parse(data)
	named, _ := f.Get(ModsSection, ModsDirKey)
	return named
}

// ProgramModsFolder is ModsFolder for a program the starter did not start
// with a folder: the folder its own flag names, else the one the starter.ini
// beside it names.
func ProgramModsFolder(flag, programDir string) string {
	if strings.TrimSpace(flag) == "" {
		flag = StarterModsDir(programDir)
	}
	return ModsFolder(flag, programDir)
}

// ProcessDirs are the folders a program looks for an install in when none is
// named: the working directory, then the folder of the program itself. The game
// and the starter's first page share it.
func ProcessDirs(program string) []string {
	dirs := make([]string, 0, 2)
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	if program != "" {
		dirs = append(dirs, filepath.Dir(program))
	}
	return dirs
}

// AssetsEnv names an install for every program.
const AssetsEnv = "AGAINROM_ASSETS"

// ProfileEnv names a player profile folder; PrivateProfile is the profile
// folder of a program that stands inside a game install.
const (
	ProfileEnv     = "AGAINROM_PROFILE"
	PrivateProfile = "Againrom"
	SavesFolder    = "saves" // in the profile folder
)

// NamedSaves is the saves folder a launch names: saves, the game's own saves
// setting, else the one in the profile folder env, else none.
func NamedSaves(saves, env string) string {
	if saves == "" && env != "" {
		return filepath.Join(env, SavesFolder)
	}
	return saves
}

// ProfileFolder is where the game in programDir, which it runs in, keeps the
// player's files: the folder that holds the saves the launch names, else the
// private folder when programDir is inside an install, else programDir itself.
func ProfileFolder(saves, env, programDir string, inInstall bool) string {
	named := NamedSaves(saves, env)
	switch {
	case named != "" && !filepath.IsAbs(named):
		return filepath.Dir(filepath.Join(programDir, named))
	case named != "":
		return filepath.Dir(named)
	case inInstall:
		return filepath.Join(programDir, PrivateProfile)
	}
	return programDir
}

// NamedBase is one named game root.
type NamedBase struct {
	Key  string
	Path string
}

// StarterINI is the starter's settings file in the folder dir.
func StarterINI(dir string) string {
	return filepath.Join(dir, "starter.ini")
}

// ReadBases is the game roots the settings file f lists, in file order, and the
// key of the selected one.
func ReadBases(f *ini.File) (bases []NamedBase, last string) {
	last, _ = f.Get(StarterSection, LastBaseKey)
	for _, k := range f.Keys(BasesSection) {
		if p, _ := f.Get(BasesSection, k); p != "" {
			bases = append(bases, NamedBase{k, p})
		}
	}
	return bases, last
}

// SelectedKey is the key of the selected base: last when a base carries that
// key, else the first base's key, else last unchanged when there is no base.
func SelectedKey(bases []NamedBase, last string) string {
	for _, b := range bases {
		if strings.EqualFold(b.Key, last) {
			return last
		}
	}
	if len(bases) > 0 {
		return bases[0].Key
	}
	return last
}

// SelectedBase is the root of the selected base, and false when there is none.
func SelectedBase(bases []NamedBase, last string) (string, bool) {
	key := SelectedKey(bases, last)
	for _, b := range bases {
		if strings.EqualFold(b.Key, key) {
			return b.Path, true
		}
	}
	return "", false
}

// StarterBase is the selected base of the starter.ini in the folder dir. A
// missing or unreadable file, and a file with no base, answer false.
func StarterBase(dir string) (string, bool) {
	bases, last := StarterBases(dir)
	return SelectedBase(bases, last)
}

// StarterBases is ReadBases of the starter.ini in the folder dir; none when
// it cannot be read.
func StarterBases(dir string) (bases []NamedBase, last string) {
	data, err := os.ReadFile(StarterINI(dir))
	if err != nil {
		return nil, ""
	}
	f, _ := ini.Parse(data)
	return ReadBases(f)
}
