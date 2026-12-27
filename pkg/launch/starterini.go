package launch

import (
	"os"
	"path/filepath"
	"slices"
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

// Section and keys of the starter's settings file that name the mods folder,
// the mods enabled in it and each mod's settings section.
const (
	ModsSection      = "mods"
	ModsDirKey       = "dir"
	ModsEnabledKey   = "enabled"
	ModSectionPrefix = "mod."
)

func ModsEnabledKeyOf(game string) string { return ModsEnabledKey + "-" + game }

func ModsPlainKeyOf(game string) string { return "plain-" + game }

// ModSettingValue is one mod setting as the player typed or chose it; the mod's
// declaration decides whether it holds.
type ModSettingValue struct {
	Mod, Key, Value string
}

// GameMods is what the starter's settings file says for one game.
type GameMods struct {
	On       []string
	Plain    bool
	Shared   bool // On is the old list both games had
	Settings []ModSettingValue
}

// Active is the mods the game runs with.
func (m GameMods) Active() []string {
	if m.Plain {
		return nil
	}
	return m.On
}

// Split narrows an old shared list by dropping the other game's mods.
func (m GameMods) Split(foreign func(id string) bool) GameMods {
	if m.Shared {
		m.Shared = false
		m.On = slices.DeleteFunc(slices.Clone(m.On), foreign)
		m.Settings = m.activeSettings(m.Settings)
	}
	return m
}

func (m GameMods) activeSettings(all []ModSettingValue) []ModSettingValue {
	active := m.Active()
	return slices.DeleteFunc(slices.Clone(all), func(st ModSettingValue) bool {
		return !slices.Contains(active, st.Mod)
	})
}

func ReadModSettings(f *ini.File) []ModSettingValue {
	var out []ModSettingValue
	for _, sec := range f.Sections() {
		id, ok := strings.CutPrefix(sec, ModSectionPrefix)
		if !ok || id == "" {
			continue
		}
		for _, k := range f.Keys(sec) {
			v, _ := f.Get(sec, k)
			out = append(out, ModSettingValue{Mod: id, Key: k, Value: v})
		}
	}
	return out
}

// ReadGameMods falls back to the old shared list when game's own key is absent.
func ReadGameMods(f *ini.File, game string) GameMods {
	var m GameMods
	if _, own := f.Get(ModsSection, ModsEnabledKeyOf(game)); own {
		m.On = modList(f, ModsEnabledKeyOf(game))
	} else {
		m.On = modList(f, ModsEnabledKey)
		m.Shared = len(m.On) > 0
	}
	plain, _ := f.Get(ModsSection, ModsPlainKeyOf(game))
	m.Plain = ParseBool(plain, false)
	m.Settings = m.activeSettings(ReadModSettings(f))
	return m
}

func modList(f *ini.File, key string) []string {
	v, _ := f.Get(ModsSection, key)
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// StarterGameMods is ReadGameMods of the starter.ini in the folder dir, empty
// when it cannot be read.
func StarterGameMods(dir, game string) GameMods {
	data, err := os.ReadFile(StarterINI(dir))
	if err != nil {
		return GameMods{}
	}
	f, _ := ini.Parse(data)
	return ReadGameMods(f, game)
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
