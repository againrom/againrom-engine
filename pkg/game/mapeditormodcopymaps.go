package game

import (
	"bytes"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
)

// copyModMapsKey is the package control that adds maps of another mod:
// its value is the mod's folder or packed file, then each map, by mission
// key or path in that mod, all joined by "|", which no path holds; no map
// named takes them all.
const copyModMapsKey = "copymaps"
const copyModMapsReplaceKey = "copymaps-replace"

// sourceModMap is a map of another mod as Add maps takes it: its files by
// their names beside the map, read from that mod, and the rows naming it.
type sourceModMap struct {
	entry mod.MapEntry
	add   mod.FolderMap
	dir   string
}

func sourceMapIndex(list []mod.MapEntry, name string) int {
	return slices.IndexFunc(list, func(e mod.MapEntry) bool {
		return namefold.ModTree(e.Path) == namefold.ModTree(name) || namefold.ModTree(e.Path) == namefold.ModTree(mod.MapsFolder+"/"+name) ||
			slices.ContainsFunc(e.Rows, func(r mod.Mission) bool { return r.Key != "" && r.Key == name })
	})
}

// copyModMaps adds the maps value names of another mod to w's project
// through Add maps, each with its pages, labels and dialogues, as one
// draft step. A map that replaces mission N there, by a row or by its file
// name, replaces N here, and a guest mission's map is a guest mission here
// by the Maps page's Make mission; any other map stays a draft. The
// speakers bound to the map or named in its texts or dialogues bring their
// pictures; a number the project holds for another record refuses.
func (s *mapInspectionEdits) copyModMaps(w *editorWorkspaceState, value string, replace bool) error {
	x, d := s.inspector, w.Project
	if d == nil {
		return wordErr("editor.mod.err.nomission")
	}
	parts := strings.Split(value, "|")
	folder, names := manifestFolder(strings.TrimSpace(parts[0])), parts[1:]
	entry := mod.Load(folder)
	if entry.Err != nil {
		return wordErr("editor.mod.err.folder", folder, entry.Err)
	}
	tree, err := mod.OpenTree(folder)
	if err != nil {
		return wordErr("editor.mod.err.folder", folder, err)
	}
	other, err := x.describedMod(entry.Dir, entry, tree, x.pageLanguage())
	if err != nil {
		return err
	}
	files := other.files
	list := mod.MapList(files, other.id, other.missions)
	if len(names) == 0 {
		// The mod alone names every map of it.
		for _, e := range list {
			if len(e.Files) > 0 && len(e.Languages) == 0 {
				names = append(names, e.Path)
			}
		}
	}
	var picked []sourceModMap
	for _, name := range names {
		at := sourceMapIndex(list, name)
		if at < 0 {
			return wordErr("editor.mod.err.copynomap", name, entry.Folder)
		}
		e := list[at]
		if strings.Contains(e.Path, "{") || len(e.Languages) > 0 {
			return wordErr("editor.mod.err.copylang", e.Path)
		}
		dir, base := path.Dir(e.Path), path.Base(e.Path)
		if slices.ContainsFunc(picked, func(p sourceModMap) bool { return namefold.ModTree(p.add.Name) == namefold.ModTree(base) }) {
			return wordErr("editor.mod.err.copynomap", name, entry.Folder)
		}
		add := mod.FolderMap{Name: base, Ext: path.Ext(base), Files: []string{base}}
		add.Stem = strings.TrimSuffix(base, add.Ext)
		place := mod.MissionPlace{Map: e.Path}
		for _, f := range files {
			if place.Companion(f) {
				add.Files = append(add.Files, strings.TrimPrefix(f, dir+"/"))
			}
		}
		picked = append(picked, sourceModMap{entry: e, add: add, dir: dir})
	}
	var folders []mod.FolderMap
	for _, p := range picked {
		folders = append(folders, p.add)
	}
	source := copyReferences(tree, files)
	var copied []*referenceFile
	at, err := s.addMaps(d, folders, func(name string) ([]byte, error) {
		for _, p := range picked {
			if slices.Contains(p.add.Files, name) {
				f := source.file(path.Join(p.dir, name))
				if f.err != nil {
					return nil, unreadRef(f.rel, f.err)
				}
				copied = append(copied, f)
				return f.data, nil
			}
		}
		return nil, wordErr("editor.mod.err.copynomap", name, entry.Folder)
	})
	if err != nil {
		return err
	}
	k := kindFiles{s: s.editsOver(w), w: w, replace: replace}
	var warnings []string
	err = k.collectQuestions(func(step kindFiles) error {
		for _, p := range picked {
			rel := at[p.add.Name]
			switch number := replacedNumber(p.entry); {
			case number != 0:
				if err = s.makeMission(w, strconv.Itoa(number)+"|"+rel); err == nil {
					w.Project.takePoint(w.Package.ID, other.missions, number)
				}
			case slices.ContainsFunc(p.entry.Rows, func(r mod.Mission) bool { return r.Kind == mod.MissionGuest }):
				err = s.makeMission(w, rel)
			}
			if err != nil {
				return err
			}
		}
		warnings, err = step.copyModSpeakers(source, entry.Folder, picked, at, copied)
		return err
	})
	if err == nil {
		s.pendingRefs.speakers = append(s.pendingRefs.speakers, warnings...)
	}
	return err
}

// takePoint gives mission n of d, the project of mod id, the point the mod
// of from moves it to, when d gives it none.
func (d *editorModDocument) takePoint(id string, from mod.MissionData, n int) {
	at, _, ok := from.PointOf(n)
	if _, _, held := d.data().Missions.PointOf(n); !ok || held {
		return
	}
	d.Points = append(d.Points, mod.CloneMissionPoints([]mod.MissionPoint{{Mod: id, File: mod.MissionsFile, Number: n, MapPoint: at}})...)
}

// replacedNumber is the mission e replaces, by a replacing row or by its
// file name; 0 for none.
func replacedNumber(e mod.MapEntry) int {
	if e.ByName {
		return e.Number
	}
	for _, r := range e.Rows {
		if r.Kind == mod.MissionReplace {
			return r.Number
		}
	}
	return 0
}

// copyModSpeakers resolves bindings across all picked maps before comparing
// records. A message on one map may name a speaker bound to another.
func (step kindFiles) copyModSpeakers(source *modRefs, id string, picked []sourceModMap, paths map[string]string, copied []*referenceFile) ([]string, error) {
	x := step.s.inspector
	var warnings []string
	shown := map[int][]string{}
	for _, file := range copied {
		for speaker, places := range file.speakerRefs(x) {
			if modSpeakerNumber(speaker) {
				shown[speaker] = append(shown[speaker], places...)
			}
		}
		if err := file.speakerErr; err != nil {
			warnings = append(warnings, fmt.Sprintf(x.word("editor.refs.copy"), file.rel, x.nested(err)))
		}
	}
	all, err := source.speakerRows(id)
	if err != nil {
		return nil, err
	}
	placed := map[string]string{}
	for _, p := range picked {
		placed[namefold.ModTree(p.entry.Path)] = paths[p.add.Name]
	}
	var come []mod.Speaker
	for _, r := range all {
		rel := placed[namefold.ModTree(r.Map)]
		if r.Off || (rel == "" && len(shown[int(r.ID)]) == 0) {
			continue
		}
		n := mod.NewSpeaker(r.ID, r.Name, r.Picture)
		if r.Bound && rel != "" {
			n.Bind(rel, r.Unit)
		} else if r.Picture == "" {
			return nil, wordErr("editor.mod.why.speaker", strconv.Itoa(int(r.ID)))
		}
		delete(shown, int(r.ID))
		come = append(come, n)
	}
	for _, number := range slices.Sorted(maps.Keys(shown)) {
		places := shown[number]
		slices.Sort(places)
		warnings = append(warnings, fmt.Sprintf(x.word("editor.refs.absent"), strings.Join(slices.Compact(places), ", "), number))
	}
	return warnings, step.importMapSpeakers(source, come)
}

func (step kindFiles) importMapSpeakers(source *modRefs, come []mod.Speaker) error {
	s, w := step.s, step.w
	if len(come) == 0 {
		return nil
	}
	return s.editSpeakers(w, func(d *mod.SpeakerData) error {
		for _, r := range come {
			at := slices.IndexFunc(d.Speakers, func(o mod.Speaker) bool { return o.ID == r.ID })
			if at >= 0 {
				o := d.Speakers[at]
				if o.Off || o.Name != r.Name || o.Picture != r.Picture || o.Bound != r.Bound || o.Unit != r.Unit || !namesFile(o.Map, r.Map) {
					return wordErr("editor.mod.err.speakertaken", r.ID)
				}
			}
			if r.Picture != "" {
				file := source.file(r.Picture)
				if file.err != nil {
					return unreadRef(file.rel, file.err)
				}
				b := file.data
				if name, ok := s.heldModFile(r.Picture); !ok || !bytes.Equal(s.heldBytes(w.Project, name), b) {
					im := pageImport{files: []modDraftFile{{r.Picture, b}}}
					if err := step.importFiles(im); err != nil {
						return err
					}
				}
			}
			if at < 0 {
				d.Speakers = append(d.Speakers, r)
			}
		}
		return nil
	})
}
