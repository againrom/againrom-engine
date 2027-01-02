package game

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/hostfile"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// guestRow is the default guest row of mod id among the rows of d: Add and Make
// mission both build their guest from it, and name the map themselves.
func (s *mapInspectionEdits) guestRow(d *editorModDocument, id string) (mod.Mission, error) {
	c, err := s.inspector.installCampaign()
	if err != nil {
		return mod.Mission{}, err
	}
	desc := WorldMapDescriptionFor(s.inspector.archives.Base.Profile)
	m, err := defaultGuestMission(c, s.inspector.archives.Containers, desc)
	if err != nil {
		return mod.Mission{}, wordErr("editor.mod.err.noguest")
	}
	m.Mod = id
	// A new row after a win plays the main party as it stands.
	m.MainParty, m.Party = true, nil
	m.Guest, m.Chapter, m.Carry = 0, 0, ""
	limit := 65535
	if c.BankMissions > 0 {
		limit = c.BankMissions
	}
	for ; m.Number <= limit; m.Number++ {
		if !missionNumberHeld(d.Missions, m.Number) && admitGuestMission(c, s.inspector.archives.Containers, desc, m) == nil {
			break
		}
	}
	if m.Number > limit {
		return mod.Mission{}, wordErr("editor.mod.err.nonumber")
	}
	for i := len(d.Missions) - 1; i >= 0; i-- {
		if d.Missions[i].Kind == mod.MissionGuest && !d.Missions[i].Off {
			m.After = d.Missions[i].Number
			break
		}
	}
	return m, nil
}

// draftOpenMap drafts the open map, pages and labels into d at the path at,
// or, with it empty, at the free place of its stem, and answers that place.
func (s *mapInspectionEdits) draftOpenMap(d *editorModDocument, at string) (mod.MissionPlace, error) {
	place := mod.MissionPlace{Map: at}
	if at == "" {
		place = s.place().Free(s.projectFiles(d))
	}
	b, err := s.mapBytes(mapModFile)
	if err != nil {
		return place, err
	}
	pages, _ := s.pagesForSave()
	for name, b := range pages {
		d.Files[place.Pages("")+"/"+name] = bytes.Clone(b)
	}
	if labels := s.labelsForSave(); len(labels) > 0 {
		d.Files[place.Labels()] = labels
	}
	d.Files[place.Map] = b
	return place, nil
}

// mapList is the maps of project d: the one list over its files and rows.
func (s *mapInspectionEdits) mapList(d *editorModDocument) ([]mod.MapEntry, mod.MissionData) {
	data, _ := s.inspector.modMissions(s.inspector.mod.description(), d.Missions)
	return mod.MapList(s.projectFiles(d), "", data), data
}

// replaceNumbers are the campaign's mission numbers the install holds and no
// row of data replaces.
func (x *MapInspector) replaceNumbers(data mod.MissionData) []int {
	flow := x.installFlow()
	if flow == nil {
		return nil
	}
	c := flow.campaign
	return data.ReplaceNumbers(slices.Concat(c.Main, c.Side, c.Offered), x.missionAnswer())
}

// mapRefusal is a refusal of MakeMission in the editor's words.
func (x *MapInspector) mapRefusal(err error, rel string, n int) error {
	switch {
	case errors.Is(err, mod.ErrMapNamed):
		return wordErr("editor.mod.err.maptaken", rel)
	case errors.Is(err, mod.ErrNotByName):
		return wordErr("editor.mod.err.notbyname", rel)
	case errors.Is(err, mod.ErrNotCampaign):
		return wordErr("editor.mod.err.replacenumber", n)
	case errors.Is(err, mod.ErrReplaced):
		return wordErr("editor.mod.err.replacetaken", n)
	}
	return err
}

// replaceChoice is the choice that names mission n: its number, and its
// title where the game has one. A game with no mission titles file names the
// mission by its map's name when the map has one, else by its number alone.
func (x *MapInspector) replaceChoice(n int) ui.InspectionChoice {
	label := strconv.Itoa(n)
	if !x.installGame().Edition().HasRegistry() {
		if title, _ := x.graphMission(n); title != "" {
			label += ": " + title
		}
	}
	return x.textChoice(int64(n), label)
}

// replacePick is the choice of the campaign missions the mod does not yet
// replace, in number order; the map's button asks it before it acts.
func (x *MapInspector) replacePick(numbers []int) *ui.InspectionField {
	f := ui.InspectionField{Key: "makemission", Label: x.word("editor.mod.replace.title"), Meaning: x.word("editor.mod.replace.help"), Value: int64(numbers[0])}
	for _, n := range numbers {
		f.Choices = append(f.Choices, x.replaceChoice(n))
	}
	return &f
}

// ModMapActions are the mod's maps that a mission can be made of: an unused
// map, and a map that replaces a mission by its file name.
func (s *mapInspectionEdits) ModMapActions() ([]ui.ModMapAction, bool) {
	d := s.project0()
	if d == nil {
		return nil, false
	}
	x := s.inspector
	list, data := s.mapList(d)
	// A guest mission needs a campaign mission a guest can join; without one
	// the button would only refuse.
	_, noGuest := s.guestRow(d, "")
	var out []ui.ModMapAction
	for _, e := range list {
		name := strings.TrimPrefix(e.Path, mod.MapsFolder+"/")
		a := ui.ModMapAction{Label: name + ": " + strings.Join(x.mapRoles(e), ", ")}
		switch e.Role() {
		case mod.MapUnused:
			a.Label = fmt.Sprintf(x.word("editor.mod.mapact.unused"), name)
			if noGuest == nil {
				a.Buttons = []ui.ModMapButton{{Caption: x.word("editor.mod.makemission"), Key: "makemission", Value: e.Path, Tip: x.word("editor.mod.makemission.tip")}}
			}
			if numbers := x.replaceNumbers(data); len(numbers) > 0 {
				a.Buttons = append(a.Buttons, ui.ModMapButton{Caption: x.word("editor.mod.makereplace"), Key: "makemission", Value: e.Path, Tip: x.word("editor.mod.makereplace.tip"), Pick: x.replacePick(numbers)})
			}
		default:
			continue
		}
		out = append(out, a)
	}
	return out, true
}

// mapOf is the entry of list at path rel.
func (s *mapInspectionEdits) mapOf(list []mod.MapEntry, rel string) (mod.MapEntry, error) {
	if i := mapEntryOf(list, rel); i >= 0 {
		return list[i], nil
	}
	return mod.MapEntry{}, wordErr("editor.mod.err.mapunknown", rel)
}

// makeMission makes the unused map of value, a path or "N|path" for a
// replacement of mission N, a mission row of w's project.
func (s *mapInspectionEdits) makeMission(w *editorWorkspaceState, value string) error {
	x, d := s.inspector, w.Project
	if d == nil {
		return wordErr("editor.mod.err.nomission")
	}
	replace := 0
	if head, tail, ok := strings.Cut(value, "|"); ok {
		n, err := strconv.Atoi(head)
		if err != nil {
			return wordErr("editor.mod.err.mapunknown", value)
		}
		replace, value = n, tail
	}
	list, data := s.mapList(d)
	e, err := s.mapOf(list, value)
	if err != nil {
		return err
	}
	if e.ByName && len(missionRowsOfMap(d.Missions, e.Path)) == 0 {
		e.ByName = false // its row is gone: the file's name alone declares it
	}
	if e.Role() != mod.MapUnused {
		return x.mapRefusal(mod.ErrMapNamed, e.Path, 0)
	}
	var guest mod.Mission
	if replace == 0 {
		if guest, err = s.guestRow(d, w.Package.ID); err != nil {
			return err
		}
	}
	row, err := mod.MakeMission(w.Package.ID, data, e, guest, mod.ReplaceTarget{Number: replace}, x.pageLanguage(), x.missionAnswer())
	if err != nil {
		return x.mapRefusal(err, e.Path, replace)
	}
	d.Missions = append(d.Missions, row)
	if d.Selected < 0 && namefold.ModTree(d.Loose) == namefold.ModTree(row.Map) {
		d.Selected, d.Loose = len(d.Missions)-1, ""
		w.Package = modPackageSpec(row, w.Package)
	}
	return nil
}

// makeRow is mission at of w for writing its fields. A mission its map file
// alone declares gets its row first: a save keeps no field without one.
func (s *mapInspectionEdits) makeRow(w *editorWorkspaceState, at int) (*mod.Mission, error) {
	x, d := s.inspector, w.Project
	if d == nil || at < 0 || at >= len(d.Missions) {
		return nil, wordErr("editor.mod.err.nomission")
	}
	m := &d.Missions[at]
	if !m.ByFileName() {
		return m, nil
	}
	if x.mod == nil {
		return nil, wordErr("editor.mod.err.filemission", m.Map)
	}
	list, data := s.mapList(d)
	e, err := s.mapOf(list, m.Map)
	if err != nil {
		return nil, err
	}
	row, err := mod.MakeMission(w.Package.ID, data, e, mod.Mission{}, mod.ReplaceTarget{ByName: true}, x.pageLanguage(), x.missionAnswer())
	if err != nil {
		return nil, x.mapRefusal(err, m.Map, m.Number)
	}
	row.MapBytes = m.MapBytes
	if *m = row; at == d.Selected {
		w.Package = modPackageSpec(row, w.Package)
	}
	return m, nil
}

// addOpenMap copies the open map into the mod as a draft no row names. While
// the open map is nowhere in the mod, the draft becomes the map the edits
// hold, so the next save writes it at its place.
func (s *mapInspectionEdits) addOpenMap(w *editorWorkspaceState, at string) error {
	d := w.Project
	if d == nil || s.model == nil {
		return wordErr("editor.mod.err.nomaptoadd")
	}
	place, err := s.draftOpenMap(d, at)
	if err == nil && d.Selected < 0 && d.Loose == "" {
		d.Loose = place.Map
	}
	return err
}

// folderNames are the files of dir that can belong to a map, as slash paths.
func folderNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		switch {
		case mod.Kept(e.Name(), e.IsDir()):
			continue
		case hostfile.IsFileEntry(e):
			names = append(names, e.Name())
		case e.IsDir() && mod.IsSideFolder(e.Name()):
			root := filepath.Join(dir, e.Name())
			err := filepath.WalkDir(root, func(p string, de fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				rel, err := filepath.Rel(dir, p)
				if err != nil {
					return err
				}
				rel = filepath.ToSlash(rel)
				if mod.Kept(rel, de.IsDir()) {
					if de.IsDir() {
						return fs.SkipDir
					}
					return nil
				}
				if hostfile.IsFileEntry(de) && !strings.HasPrefix(de.Name(), ".") {
					names = append(names, rel)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
	}
	return names, nil
}

// addFolderMaps adds every map of folder, with pages and labels, as drafts of
// w's project, placed by the mod's one placement rule.
func (s *mapInspectionEdits) addFolderMaps(w *editorWorkspaceState, folder string) error {
	x, d := s.inspector, w.Project
	if d == nil {
		return wordErr("editor.mod.err.nomission")
	}
	folder = strings.TrimSpace(folder)
	// A map file adds that map alone, with its pages and labels.
	only := ""
	if st, err := os.Stat(folder); err == nil && hostfile.IsFile(st) {
		folder, only = filepath.Dir(folder), filepath.Base(folder)
	}
	names, err := folderNames(folder)
	if err != nil {
		return wordErr("editor.mod.err.mapsfolder", folder)
	}
	maps := mod.FolderMaps(names)
	if only != "" {
		maps = slices.DeleteFunc(maps, func(m mod.FolderMap) bool { return namefold.ModTree(m.Name) != namefold.ModTree(only) })
	}
	if len(maps) == 0 {
		return wordErr("editor.mod.err.foldernomaps", folder)
	}
	_, err = s.addMaps(d, maps, func(name string) ([]byte, error) {
		host := filepath.Join(folder, filepath.FromSlash(name))
		if st, err := os.Stat(host); err != nil {
			return nil, x.hostFileError(host, err)
		} else if st.Size() > mod.MaxFileBytes {
			return nil, wordErr("editor.mod.err.filebig", name, mod.MaxFileBytes)
		}
		b, err := os.ReadFile(host)
		if err != nil {
			return nil, x.hostFileError(host, err)
		}
		return b, nil
	})
	return err
}

// addMaps adds maps, each file's bytes as read answers them, as drafts of
// project d, placed by the mod's one placement rule. It answers the path in
// the mod of each file it added, by the file's name among maps.
func (s *mapInspectionEdits) addMaps(d *editorModDocument, maps []mod.FolderMap, read func(name string) ([]byte, error)) (map[string]string, error) {
	places := mod.PlaceFolderMaps(s.projectFiles(d), maps)
	drafts, at := map[string][]byte{}, map[string]string{}
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for k := range places {
			if !yield(k) {
				return
			}
		}
	}) {
		rel, err := mod.MissionMap.Path(places[name])
		if err != nil {
			return nil, wordErr("editor.mod.err.foldermapname", name)
		}
		b, err := read(name)
		if err != nil {
			return nil, err
		}
		drafts[rel], at[name] = b, rel
	}
	for rel, b := range drafts {
		d.Files[rel] = b
	}
	return at, nil
}
