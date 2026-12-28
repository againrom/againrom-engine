package game

import (
	"bytes"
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
	at, err := s.addMaps(d, folders, func(name string) ([]byte, error) {
		for _, p := range picked {
			if slices.Contains(p.add.Files, name) {
				return tree.ReadFile(path.Join(p.dir, name))
			}
		}
		return nil, wordErr("editor.mod.err.copynomap", name, entry.Folder)
	})
	if err != nil {
		return err
	}
	k := kindFiles{s: s.editsOver(w), w: w, replace: replace}
	return k.collectQuestions(func(step kindFiles) error {
		for _, p := range picked {
			rel := at[p.add.Name]
			switch number := replacedNumber(p.entry); {
			case number != 0:
				err = s.makeMission(w, strconv.Itoa(number)+"|"+rel)
			case slices.ContainsFunc(p.entry.Rows, func(r mod.Mission) bool { return r.Kind == mod.MissionGuest }):
				err = s.makeMission(w, rel)
			}
			if err != nil {
				return err
			}
		}
		if !namesFile(mod.SpeakersFile, files...) {
			return nil
		}
		return step.copyModSpeakers(tree, entry.Folder, picked, at)
	})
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
func (step kindFiles) copyModSpeakers(tree mod.Tree, id string, picked []sourceModMap, paths map[string]string) error {
	w := step.w
	src, err := tree.ReadFile(mod.SpeakersFile)
	if err != nil {
		return err
	}
	all, err := mod.ParseSpeakers(id, mod.SpeakersFile, src)
	if err != nil {
		return err
	}
	shown := map[int]bool{}
	for _, rel := range paths {
		scanSpeakerFile(rel, w.Project.Files[rel], func(_ string, speaker int) { shown[speaker] = true })
	}
	placed := map[string]string{}
	for _, p := range picked {
		placed[namefold.ModTree(p.entry.Path)] = paths[p.add.Name]
	}
	var come []mod.Speaker
	for _, r := range all.Speakers {
		rel := placed[namefold.ModTree(r.Map)]
		if r.Off || (rel == "" && !shown[int(r.ID)]) {
			continue
		}
		n := mod.NewSpeaker(r.ID, r.Name, r.Picture)
		if r.Bound && rel != "" {
			n.Bind(rel, r.Unit)
		} else if r.Picture == "" {
			return wordErr("editor.mod.why.speaker", strconv.Itoa(int(r.ID)))
		}
		come = append(come, n)
	}
	return step.importMapSpeakers(tree, come)
}

func (step kindFiles) importMapSpeakers(tree mod.Tree, come []mod.Speaker) error {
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
				b, err := tree.ReadFile(r.Picture)
				if err != nil {
					return err
				}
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
