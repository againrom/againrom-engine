package launch

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"againrom/pkg/hostfile"
	"againrom/pkg/ini"
	"againrom/pkg/namefold"
)

// Section and key names of the starter's settings file that name the game
// roots; the starter writes them and every program that wants the selected
// root reads them through ReadBases and SelectedBase.
const (
	StarterSection = "starter"
	BasesSection   = "bases"
	LastBaseKey    = "last-base"
	// BaseGamesSection names the game of each key of BasesSection.
	BaseGamesSection = "base-games"
)

// LastBaseKeyOf is the key of the root game was started from last.
func LastBaseKeyOf(game string) string { return "last-" + game }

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
		if len(sec) < len(ModSectionPrefix) || !namefold.HostEqual(sec[:len(ModSectionPrefix)], ModSectionPrefix) {
			continue
		}
		id := namefold.Host(sec[len(ModSectionPrefix):])
		if id == "" {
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
		if p = strings.TrimSpace(p); p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// StarterMods keeps one reading of the folder, enabled mods and values.
type StarterMods struct {
	GameMods
	Folder string
	Err    error
}

func StarterGameMods(programDir, game string) StarterMods {
	data, err := os.ReadFile(StarterFile(programDir))
	if errors.Is(err, os.ErrNotExist) {
		return StarterMods{}
	}
	if err != nil {
		return StarterMods{Err: err}
	}
	f, _ := ini.Parse(data)
	dir, _ := f.Get(ModsSection, ModsDirKey)
	m := StarterMods{Folder: dir}
	if game != "" {
		m.GameMods = ReadGameMods(f, game)
	}
	return m
}

// ModsFolder chooses the named folder or the mods folder beside the programs.
func ModsFolder(named, programDir string) string {
	if d := strings.TrimSpace(named); d != "" {
		return d
	}
	return filepath.Join(programDir, "mods")
}

// StarterModsDir is the mods folder the StarterFile of the programs in
// programDir names, blank when it names none or cannot be read.
func StarterModsDir(programDir string) string {
	return StarterGameMods(programDir, "").Folder
}

// ProgramModsFolder is ModsFolder for a program the starter did not start
// with a folder: the folder its own flag names, else the one StarterFile
// names.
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

// SameBaseKey reports whether two keys of BasesSection name the same root, as
// the settings file reads them.
func SameBaseKey(a, b string) bool { return a != "" && strings.EqualFold(a, b) }

// SelectedKey is the key of the selected base: last when a base carries that
// key, else the first base's key, else last unchanged when there is no base.
func SelectedKey(bases []NamedBase, last string) string {
	for _, b := range bases {
		if SameBaseKey(b.Key, last) {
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
		if SameBaseKey(b.Key, key) {
			return b.Path, true
		}
	}
	return "", false
}

// StarterBase is the selected base of the StarterFile of the programs in
// programDir. A missing or unreadable file, and a file with no base, answer
// false.
func StarterBase(programDir string) (string, bool) {
	bases, last := StarterBases(programDir)
	return SelectedBase(bases, last)
}

// StarterBases is ReadBases of the StarterFile of the programs in programDir;
// none when it cannot be read.
func StarterBases(programDir string) (bases []NamedBase, last string) {
	data, err := os.ReadFile(StarterFile(programDir))
	if err != nil {
		return nil, ""
	}
	f, _ := ini.Parse(data)
	return ReadBases(f)
}

// BaseOfGame is the root a game starts from among the bases of accepts: the
// selected one, else lastOf, the one that game used last, else the first.
func BaseOfGame(bases []NamedBase, last, lastOf string, of func(NamedBase) bool) (NamedBase, bool) {
	for _, key := range []string{last, lastOf, ""} {
		for _, b := range bases {
			if (key == "" || SameBaseKey(b.Key, key)) && of(b) {
				return b, true
			}
		}
	}
	return NamedBase{}, false
}

// StarterINIEnv is the full path of the settings file of the starter that runs;
// the starter sets it for the programs it starts.
const StarterINIEnv = "AGAINROM_STARTER_INI"

// StarterFile is the settings file of the starter beside the programs in
// programDir: the one the starter that started this program names, else the
// profile's when that holds one, else the one in programDir.
func StarterFile(programDir string) string {
	if file := os.Getenv(StarterINIEnv); file != "" {
		return file
	}
	if dir := os.Getenv(ProfileEnv); dir != "" {
		if _, err := os.Stat(StarterINI(dir)); !errors.Is(err, os.ErrNotExist) {
			return StarterINI(dir)
		}
	}
	return StarterINI(programDir)
}

// StarterBaseOf is the root the starter beside the programs in programDir
// starts game from, among the folders holds accepts.
func StarterBaseOf(programDir, game string, holds func(path string) bool) (string, bool) {
	data, err := os.ReadFile(StarterFile(programDir))
	if err != nil {
		return "", false
	}
	f, _ := ini.Parse(data)
	bases, last := ReadBases(f)
	lastOf, _ := f.Get(StarterSection, LastBaseKeyOf(game))
	b, ok := BaseOfGame(bases, last, lastOf, func(b NamedBase) bool { return holds(b.Path) })
	return b.Path, ok
}

// KeepStarterBase adds the root path of game to the folders of the starter
// beside the programs in programDir, as the starter itself records an added
// folder. A folder listed already changes nothing, and no other key does.
func KeepStarterBase(programDir, game, path string) error {
	file := StarterFile(programDir)
	data, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	was := hostfile.NoFile()
	if err == nil {
		was = hostfile.StateOf(data)
	}
	f, _ := ini.Parse(data)
	bases, _ := ReadBases(f)
	added, key := AddBase(bases, path)
	if len(added) == len(bases) {
		return nil
	}
	f.Set(BasesSection, key, path)
	f.Set(BaseGamesSection, key, game)
	return WriteStarterINI(file, f, was)
}

// WriteStarterINI is the one writer of the starter's settings file: a new file
// takes its place whole, where a link at path points and with its access. was
// is the file f was read from: one that another program wrote since is not
// replaced.
func WriteStarterINI(path string, f *ini.File, was *hostfile.State) error {
	perm := os.FileMode(0o644)
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	_, err := hostfile.Commit(hostfile.Set{
		Files: []hostfile.File{{Path: path, Data: f.Bytes(), Perm: perm, Overwrite: hostfile.Replace, Was: was}},
		Temp:  ".starter-ini-*", Sync: true,
	})
	return err
}

// SameFolder reports whether two spellings name the same folder, whatever
// slashes and "." parts they carry and the letter case of the host.
func SameFolder(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	return namefold.HostEqual(filepath.Clean(a), filepath.Clean(b))
}

// AddBase records path under a key made from its last folder name, adding a
// numeric suffix when the key is taken. An existing entry with the same path is
// reused. It returns the key.
func AddBase(bases []NamedBase, path string) ([]NamedBase, string) {
	for _, b := range bases {
		if SameFolder(b.Path, path) {
			return bases, b.Key
		}
	}
	key := BaseKey(path)
	unique := key
	for n := 2; slices.ContainsFunc(bases, func(b NamedBase) bool { return SameBaseKey(b.Key, unique) }); n++ {
		unique = key + "-" + strconv.Itoa(n)
	}
	return append(slices.Clone(bases), NamedBase{Key: unique, Path: path}), unique
}

// BaseKey turns the last folder of path into an ini key.
func BaseKey(path string) string {
	name := namefold.Host(filepath.Base(filepath.Clean(path)))
	var b strings.Builder
	for _, r := range name {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_') {
			b.WriteRune(r)
		} else if r == '.' || r == ' ' {
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "base"
	}
	return b.String()
}
