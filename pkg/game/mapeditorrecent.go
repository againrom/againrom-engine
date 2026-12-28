package game

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// The host's side of the last maps and mods in File. The profile
// keeps the lists (ui.RecentEntry); where an entry belongs is read from the
// disk each time, by the folder it lies in.

// absolutePath is path from the root of its drive, as the lists keep it.
func absolutePath(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

// OpenNow names the map these edits hold, one of the install with its game, and
// the open mod, "" for none.
func (s *mapInspectionEdits) OpenNow() (file, modDir string) {
	if s.model != nil {
		if file = s.source; ui.ParseMapSource(file).Kind == ui.SourceHost {
			file = absolutePath(file)
		}
		file = s.inspector.listedSource(file)
	}
	return file, absolutePath(s.inspector.modFolder())
}

// RecentOpen is the open mod and the open map as entries of the lists. A map
// with no file of its own yet, new or drafted, is none.
func (s *mapInspectionEdits) RecentOpen() []ui.RecentEntry {
	x := s.inspector
	file, dir := s.OpenNow()
	var out []ui.RecentEntry
	if dir != "" {
		out = append(out, ui.RecentEntry{Mod: true, Path: dir, Name: modTitleOf(mod.Load(dir))})
	}
	if s.model == nil {
		return out
	}
	src := ui.ParseMapSource(file)
	r := ui.RecentEntry{Path: file}
	switch src.Kind {
	case ui.SourceNew:
		return out
	case ui.SourceHost:
		if !isFile(file) {
			return out
		}
		if r.Dir = modOfMap(file); r.Dir != "" {
			r.Home = modTitleOf(mod.Load(r.Dir))
		}
	default:
		for _, e := range x.Maps {
			if e.Source == src.Path && e.FromArchive == (src.Kind == ui.SourceScenario) {
				r.Name = x.mapTitle(MapEntry{Source: e.Source, FromArchive: e.FromArchive, Name: x.listedMapName(e.Name)})
			}
		}
	}
	if m, err := s.model.View(); err == nil && r.Name == "" {
		r.Name = strings.TrimSpace(s.model.TextField(alm.MapNameText).Decode([]byte(m.Name)))
	}
	if r.Name == "" {
		name := path.Base(filepath.ToSlash(src.Path))
		if src.Kind == ui.SourceHost {
			name = filepath.Base(file)
		}
		r.Name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	return append(out, r)
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// modTitleOf is the title of the mod e, its folder's name when it has none.
func modTitleOf(e mod.Entry) string {
	if e.Manifest.Title != "" {
		return e.Manifest.Title
	}
	return e.Folder
}

// RecentState is what the disk holds of r now. It runs beside the window, so
// it reads nothing an edit or an open mod changes.
func (s *mapInspectionEdits) RecentState(r ui.RecentEntry) ui.RecentState {
	x := s.inspector
	out := ui.RecentState{Name: r.Name}
	gone := func(why string) ui.RecentState {
		out.Home, out.Gone = ui.PlainMapSource(r.Path), why
		return out
	}
	if r.Mod {
		if _, err := os.Stat(r.Path); err != nil {
			return gone(fmt.Sprintf(x.word("editor.start.gone.moddir"), r.Name, r.Path))
		}
		e := mod.Load(r.Path)
		if e.Err != nil && e.Manifest.ID == "" {
			return gone(fmt.Sprintf(x.word("editor.start.gone.nomod"), r.Path))
		}
		out.Name, out.Home = modTitleOf(e), x.modContents(e)
		return out
	}
	src := ui.ParseMapSource(r.Path)
	if name := x.otherGameName(src); name != "" {
		// The install of the other game is read when the map opens.
		out.Home = name
		return out
	}
	if src.Kind != ui.SourceHost {
		if !slices.ContainsFunc(x.Maps, func(e MapEntry) bool {
			return e.Source == src.Path && e.FromArchive == (src.Kind == ui.SourceScenario)
		}) {
			return gone(fmt.Sprintf(x.word("editor.start.gone.game"), r.Name))
		}
		out.Home = x.word("editor.start.home.game")
		return out
	}
	if !isFile(r.Path) {
		if _, err := os.Stat(r.Dir); r.Dir != "" && err != nil {
			return gone(fmt.Sprintf(x.word("editor.start.gone.home"), r.Home, r.Dir))
		}
		return gone(fmt.Sprintf(x.word("editor.start.gone.map"), r.Path))
	}
	switch dir := modOfMap(r.Path); {
	case dir != "":
		out.Home = fmt.Sprintf(x.word("editor.start.home.mod"), modTitleOf(mod.Load(dir)))
	case r.Dir != "":
		out.Home, out.Path = fmt.Sprintf(x.word("editor.start.home.left"), r.Home), r.Path
		out.Note = fmt.Sprintf(x.word("editor.start.note.left"), r.Home)
	default:
		out.Home, out.Path = x.word("editor.start.home.none"), r.Path
	}
	return out
}

// modContents counts what the mod e holds, in one line. A file that does not
// read counts nothing: the page never refuses a mod for its contents.
func (x *MapInspector) modContents(e mod.Entry) string {
	id, lang := e.Manifest.ID, x.pageLanguage()
	missions, _, _ := mod.DescribeMissions(e.Dir, id, lang, true)
	var files []string
	var held mod.Data
	if tree, err := mod.OpenTree(e.Dir); err == nil {
		files, _ = tree.Draft().Files()
		// A text key stands for itself: only the rows are counted.
		r := mod.DataReader{Mod: id, Dir: e.Dir, Lang: lang, Text: func(key string) (string, bool) { return key, true }}
		for _, rel := range []string{mod.CreaturesFile, mod.ItemsFile, mod.CharactersFile} {
			if b, _, err := tree.ReadInside(rel); err == nil {
				_ = readHeldRows(r, &held, map[string][]byte{rel: b}, rel)
			}
		}
	}
	parts := []string{x.word("editor.start.count.nomaps")}
	count := func(word string, n int) {
		if n > 0 {
			parts = append(parts, fmt.Sprintf(word, n))
		}
	}
	if n := len(mod.MapList(files, "", missions)); n > 0 {
		parts = parts[:0]
		count(x.word("editor.start.count.maps"), n)
	}
	count(x.word("editor.start.count.missions"), len(missions.Missions))
	count(x.word("editor.start.count.creatures"), len(held.Creatures.Creatures))
	count(x.word("editor.start.count.items"), len(held.Items.Rows)+len(held.Items.Changes))
	count(x.word("editor.start.count.characters"), len(held.Characters.Rows))
	return strings.Join(parts, ", ")
}
