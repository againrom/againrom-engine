package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"againrom/pkg/ini"
	"againrom/pkg/launch"
	"againrom/pkg/locale"
	"againrom/pkg/namefold"
)

// Section and key names of the settings file.
const (
	secStarter   = launch.StarterSection
	secBases     = launch.BasesSection
	secBaseGames = "base-games"
	secMods      = launch.ModsSection
	secOptions   = "options"

	// secModPrefix starts the name of a mod's own section: [mod.<id>] holds the
	// values of the mod's settings.
	secModPrefix = "mod."
)

// languageKey names the language of the starter's own words.
const languageKey = "language"

// lastOfKeys name each game's base used last in the starter's section.
var lastOfKeys = [frontGameCount]string{"last-rom1", "last-rom2"}

// gameKeys name each game in the folder games section.
var gameKeys = [frontGameCount]string{"rom1", "rom2"}

// Each game's own mods in the mods section: its list, and whether the game runs
// without them. The common list ModsEnabledKey holds what runs with the game
// selected last; the map editor and a starter of before read it.
var (
	enabledKeys = [frontGameCount]string{"enabled-rom1", "enabled-rom2"}
	plainKeys   = [frontGameCount]string{"plain-rom1", "plain-rom2"}
)

// modList is what one game runs with.
type modList struct {
	On    []string // the ticked mods, a set; mod.Order decides their load order
	Plain bool     // the game runs without them; the ticks stay
	// shared is set for a list read from the common one of an older file: it
	// may hold mods of the other game alone.
	shared bool
}

// active is what the game starts with.
func (l modList) active() []string {
	if l.Plain {
		return nil
	}
	return l.On
}

// modsOf is the list of ticked mods of the game i in the settings file f: its
// own, else the common one, and whether it was that.
func modsOf(f *ini.File, i int) (on []string, shared bool) {
	if _, own := f.Get(secMods, enabledKeys[i]); own {
		return launch.ModList(f, enabledKeys[i]), false
	}
	on = launch.EnabledMods(f)
	return on, len(on) > 0
}

// modSetting is the text of one mod setting as the starter keeps it: the value
// the player typed or chose, which the game checks against the mod's declaration.
type modSetting struct {
	Mod, Key, Value string
}

// base is one named game root.
type base = launch.NamedBase

// settings is everything the starter keeps between runs.
type settings struct {
	Againrom       string // path of the game executable; empty means beside this program
	CloseOnPlay    bool
	Language       string                 // locale code of the starter's own words, empty for the base's
	LastBase       string                 // key of the selected base
	LastOf         [frontGameCount]string // key of each game's base used last, by frontGames
	Bases          []base
	BaseGames      map[string]int          // game of each base key the starter has seen, by frontGames
	ModsDir        string                  // empty means the profile default
	Mods           [frontGameCount]modList // by frontGames
	Game           int                     // the game of the selected base, by frontGames; not kept
	AcceptUnmarked bool                    // pass -mods-accept-unmarked: load saves written without a mod mark
	ModSettings    []modSetting

	// The rows of launch.Settings, kept in [options]; optionViews binds each
	// to its field.
	Sound               string
	Volume              string // empty means the saved preference
	Movies              bool
	Video               string
	WindowFilter        string
	Markers             bool
	Chicken             bool
	SmoothRegen         bool
	NetworkMapDebug     bool
	Saves               string
	Mission             string // empty means the game's default
	Picker              bool
	Skill               string
	ShopStockMultiplier string
	Extra               string // free arguments, split like a command line
	// Windowed opens the game in a decorated window rather than over the
	// whole screen.
	Windowed       bool
	CursorInWindow bool
}

func defaultSettings() settings {
	var s settings
	for _, st := range launch.Settings {
		s.setOption(st, st.Load(""))
	}
	return s
}

// load reads settings from f; a missing or unrecognised value keeps its default.
func loadSettings(f *ini.File) settings {
	s := defaultSettings()
	get := func(sec, key string) string { v, _ := f.Get(sec, key); return v }
	s.Againrom = get(secStarter, "againrom")
	s.CloseOnPlay = launch.ParseBool(get(secStarter, "close-on-play"), false)
	s.Bases, s.LastBase = launch.ReadBases(f)
	for i, key := range lastOfKeys {
		s.LastOf[i] = get(secStarter, key)
	}
	for _, key := range f.Keys(secBaseGames) {
		game, _ := f.Get(secBaseGames, key)
		for i, name := range gameKeys {
			if game == name {
				s.rememberBase(key, i)
				break
			}
		}
	}
	for _, l := range locale.All() {
		if get(secStarter, languageKey) == l.Code {
			s.Language = l.Code
		}
	}
	s.ModsDir = get(secMods, launch.ModsDirKey)
	for i := range s.Mods {
		s.Mods[i].On, s.Mods[i].shared = modsOf(f, i)
		s.Mods[i].Plain = launch.ParseBool(get(secMods, plainKeys[i]), false)
	}
	s.AcceptUnmarked = launch.ParseBool(get(secMods, "accept-unmarked"), false)
	for _, sec := range f.Sections() {
		id, ok := strings.CutPrefix(sec, secModPrefix)
		if !ok || id == "" {
			continue
		}
		for _, k := range f.Keys(sec) {
			v, _ := f.Get(sec, k)
			s.ModSettings = append(s.ModSettings, modSetting{id, k, v})
		}
	}
	for _, st := range launch.Settings {
		s.setOption(st, st.Load(get(secOptions, st.Key)))
	}
	return s
}

// store writes s into f, leaving every key it does not own untouched. A base
// that was removed is deleted from [bases] and from the folder games.
func (s settings) store(f *ini.File) {
	f.Set(secStarter, "againrom", s.Againrom)
	f.Set(secStarter, "close-on-play", launch.FormatBool(s.CloseOnPlay))
	f.Set(secStarter, launch.LastBaseKey, s.LastBase)
	for i, key := range lastOfKeys {
		if s.LastOf[i] != "" {
			f.Set(secStarter, key, s.LastOf[i])
		}
	}
	if s.Language != "" {
		f.Set(secStarter, languageKey, s.Language)
	}
	keep := map[string]bool{}
	keepGames := map[string]bool{}
	for _, b := range s.Bases {
		keep[strings.ToLower(b.Key)] = true
		f.Set(secBases, b.Key, b.Path)
		if i, ok := s.baseGame(b.Key); ok && i >= 0 && i < frontGameCount {
			keepGames[namefold.Host(b.Key)] = true
			f.Set(secBaseGames, b.Key, gameKeys[i])
		}
	}
	for _, k := range f.Keys(secBases) {
		if !keep[strings.ToLower(k)] {
			f.Delete(secBases, k)
		}
	}
	for _, k := range f.Keys(secBaseGames) {
		if !keepGames[namefold.Host(k)] {
			f.Delete(secBaseGames, k)
		}
	}
	f.Set(secMods, launch.ModsDirKey, s.ModsDir)
	s.storeEnabled(f)
	for i, l := range s.Mods {
		f.Set(secMods, enabledKeys[i], strings.Join(l.On, ","))
		f.Set(secMods, plainKeys[i], launch.FormatBool(l.Plain))
	}
	f.Set(secMods, "accept-unmarked", launch.FormatBool(s.AcceptUnmarked))
	kept := map[string]bool{}
	for _, m := range s.ModSettings {
		kept[strings.ToLower(secModPrefix+m.Mod+"\x00"+m.Key)] = true
		f.Set(secModPrefix+m.Mod, m.Key, m.Value)
	}
	for _, sec := range f.Sections() {
		if id, ok := strings.CutPrefix(sec, secModPrefix); ok && id != "" {
			for _, k := range f.Keys(sec) {
				if !kept[strings.ToLower(sec+"\x00"+k)] {
					f.Delete(sec, k)
				}
			}
		}
	}
	for _, st := range launch.Settings {
		f.Set(secOptions, st.Key, s.option(st))
	}
}

func (s settings) storeEnabled(f *ini.File) {
	f.Set(secMods, launch.ModsEnabledKey, strings.Join(s.Mods[s.Game].active(), ","))
}

// file is s alone as a settings file.
func (s settings) file() *ini.File {
	f, _ := ini.Parse(nil)
	s.store(f)
	return f
}

// storeChanges writes into f, the settings file as it is now, what s changed
// since was, the settings as this window last read or wrote them. What another
// window or an editor wrote meanwhile stays; a plain key f lacks is added.
func (s settings) storeChanges(f, was *ini.File, disk settings) {
	for i := range s.Mods {
		before, _ := modsOf(was, i)
		for _, id := range slices.Concat(before, s.Mods[i].On) {
			if on := s.modEnabled(i, id); on != slices.Contains(before, id) && on != disk.modEnabled(i, id) {
				disk.toggleMod(i, id)
			}
		}
		s.Mods[i].On = disk.Mods[i].On
	}
	now := s.file()
	for _, sec := range now.Sections() {
		list := sec == secBases || sec == secBaseGames || strings.HasPrefix(sec, secModPrefix)
		for _, k := range now.Keys(sec) {
			v, _ := now.Get(sec, k)
			old, had := was.Get(sec, k)
			_, there := f.Get(sec, k)
			if !had || old != v || !there && !list {
				f.Set(sec, k, v)
			}
		}
	}
	for _, sec := range was.Sections() {
		for _, k := range was.Keys(sec) {
			if _, ok := now.Get(sec, k); ok {
				continue
			}
			// The key of a removed base may name a base another window added.
			if sec == secBaseGames {
				path, _ := was.Get(secBases, k)
				if other, ok := f.Get(secBases, k); ok && other != path {
					continue
				}
			}
			old, _ := was.Get(sec, k)
			if v, _ := f.Get(sec, k); (sec != secBases && sec != secBaseGames) || v == old {
				f.Delete(sec, k)
			}
		}
	}
	// The editor reads one list. A second window can change the selected
	// game or its list before this one saves.
	merged := loadSettings(f)
	if game, ok := merged.baseGame(launch.SelectedKey(merged.Bases, merged.LastBase)); ok {
		merged.Game = game
		merged.storeEnabled(f)
	}
}

// basePath returns the path of the base with key.
func (s settings) basePath(key string) (string, bool) {
	for _, b := range s.Bases {
		if sameKey(b.Key, key) {
			return b.Path, true
		}
	}
	return "", false
}

// sameFolder reports whether two spellings name the same folder, whatever
// slashes and "." parts they carry and the letter case of the host.
func sameFolder(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	return namefold.HostEqual(filepath.Clean(a), filepath.Clean(b))
}

// rememberBase notes the game of the base key; true when it is new or changed.
func (s *settings) rememberBase(key string, game int) bool {
	if key == "" || game < 0 || game >= frontGameCount {
		return false
	}
	k := namefold.Host(key)
	if had, ok := s.BaseGames[k]; ok && had == game {
		return false
	}
	if s.BaseGames == nil {
		s.BaseGames = map[string]int{}
	}
	s.BaseGames[k] = game
	return true
}

// baseGame is the game the starter has seen for the base key.
func (s settings) baseGame(key string) (int, bool) {
	game, ok := s.BaseGames[namefold.Host(key)]
	return game, ok
}

// hasPath reports whether a base names the folder path.
func (s settings) hasPath(path string) bool {
	return slices.ContainsFunc(s.Bases, func(b base) bool { return sameFolder(b.Path, path) })
}

// addBase records path under a key made from its last folder name, adding a
// numeric suffix when the key is taken. An existing entry with the same path is
// reused. It returns the key.
func (s *settings) addBase(path string) string {
	for _, b := range s.Bases {
		if sameFolder(b.Path, path) {
			return b.Key
		}
	}
	key := baseKey(path)
	unique := key
	for n := 2; ; n++ {
		if _, taken := s.basePath(unique); !taken {
			break
		}
		unique = key + "-" + strconv.Itoa(n)
	}
	s.Bases = append(s.Bases, base{Key: unique, Path: path})
	return unique
}

// baseKey turns the last folder of path into an ini key.
func baseKey(path string) string {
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

// removeBase deletes the base with key.
func (s *settings) removeBase(key string) {
	var kept []base
	for _, b := range s.Bases {
		if !sameKey(b.Key, key) {
			kept = append(kept, b)
		}
	}
	s.Bases = kept
	delete(s.BaseGames, namefold.Host(key))
}

// moveBase moves what is remembered of a base whose key changed.
func (s *settings) moveBase(from, to string) {
	if from == "" || to == "" || namefold.Host(from) == namefold.Host(to) {
		return
	}
	if game, ok := s.baseGame(from); ok {
		delete(s.BaseGames, namefold.Host(from))
		s.rememberBase(to, game)
	}
}

// sameKey reports whether two keys name the same folder, as the settings file
// reads them.
func sameKey(a, b string) bool { return a != "" && strings.EqualFold(a, b) }

// toggleMod ticks the mod id for a game, or takes the tick away.
func (s *settings) toggleMod(game int, id string) {
	on := &s.Mods[game].On
	if i := slices.Index(*on, id); i >= 0 {
		*on = slices.Concat((*on)[:i], (*on)[i+1:])
		return
	}
	*on = append(slices.Clip(*on), id)
}

// modValue returns the stored text of a mod setting, and whether there is one.
func (s settings) modValue(id, key string) (string, bool) {
	for _, m := range s.ModSettings {
		if m.Mod == id && m.Key == key {
			return m.Value, true
		}
	}
	return "", false
}

// modValuePtr returns the stored text of a mod setting for editing, adding an
// entry that holds def when there is none.
func (s *settings) modValuePtr(id, key, def string) *string {
	for i := range s.ModSettings {
		if s.ModSettings[i].Mod == id && s.ModSettings[i].Key == key {
			return &s.ModSettings[i].Value
		}
	}
	s.ModSettings = append(s.ModSettings, modSetting{id, key, def})
	return &s.ModSettings[len(s.ModSettings)-1].Value
}

// dropModValue forgets the stored text of a mod setting.
func (s *settings) dropModValue(id, key string) {
	s.ModSettings = slices.DeleteFunc(slices.Clone(s.ModSettings), func(m modSetting) bool { return m.Mod == id && m.Key == key })
}

// resetMod forgets the stored settings of a mod, so its defaults apply.
func (s *settings) resetMod(id string) {
	var kept []modSetting
	for _, m := range s.ModSettings {
		if m.Mod != id {
			kept = append(kept, m)
		}
	}
	s.ModSettings = kept
}

// modEnabled reports whether the mod id is ticked for a game.
func (s settings) modEnabled(game int, id string) bool { return slices.Contains(s.Mods[game].On, id) }

// gameLaunch is what one start of the game takes besides the settings: Base
// is the detected profile id or empty, Mods the mods to load, ModSettings
// mod.SettingFlag texts.
type gameLaunch struct {
	Root, Base, ModsDir string
	Mods                []string
	// Mission, when not blank, is the mission Start names; it stands in for
	// the mission setting.
	Mission     string
	ModSettings []string
	Check       bool
}

// launchArgs is the argument list that starts the game for g, built from the
// rows of launch.Table. Options left at their defaults add no argument, so the
// game's saved preferences keep applying.
func (s settings) launchArgs(g gameLaunch) ([]string, error) {
	if strings.TrimSpace(g.Root) == "" {
		return nil, captionErr(cNoBaseSelected)
	}
	args, err := launch.Build(func(st launch.Setting) []string {
		switch st.Key {
		case launch.Assets.Key:
			return []string{g.Root}
		case launch.Base.Key:
			return []string{g.Base}
		case launch.Mods.Key:
			return []string{strings.Join(g.Mods, ",")}
		case launch.ModsDir.Key:
			return []string{g.ModsDir}
		case launch.ModSetting.Key:
			return g.ModSettings
		case launch.ModsAcceptUnmarked.Key:
			return []string{launch.FormatBool(s.AcceptUnmarked)}
		case launch.Check.Key:
			return []string{launch.FormatBool(g.Check)}
		case launch.Version.Key, launch.Hero.Key, launch.TraceRules.Key:
			return nil
		case launch.Mission.Key:
			if g.Mission != "" {
				return []string{g.Mission}
			}
		}
		return []string{s.option(st)}
	})
	if err != nil {
		return nil, refusalErr(err)
	}
	return args, nil
}

// defaultINIPath is the settings file beside the starter executable.
func defaultINIPath(selfDir string) string {
	return launch.StarterINI(selfDir)
}

// modsDir is the directory mods are read from, by the one resolver: the
// configured one, else the mods folder beside the starter executable.
func (s settings) modsDir(selfDir string) string {
	return launch.ModsFolder(s.ModsDir, selfDir)
}

func starterPath(path string) string {
	if path == "" {
		return ""
	}
	if !filepath.IsAbs(path) {
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
	}
	return filepath.Clean(path)
}

// gameExecutable is the program Play starts: the configured path, else the
// game beside this program.
func (s settings) gameExecutable(self, goos string) string {
	if p := strings.TrimSpace(s.Againrom); p != "" {
		return starterPath(p)
	}
	return launch.Beside(self, "againrom", goos)
}

// editorExecutable is the program that holds the map editor the starter opens:
// the game beside this program, on every platform, run in its editor mode.
func editorExecutable(self, goos string) string {
	return launch.Beside(self, "againrom", goos)
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}
