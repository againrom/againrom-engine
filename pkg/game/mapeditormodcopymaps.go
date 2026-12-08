package game

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
)

// copyModMapsKey is the package control that adds maps of another mod:
// its value is the mod's folder or packed file, then each map, by mission
// key or path in that mod, all joined by "|", which no path holds.
const copyModMapsKey = "copymaps"

// sourceModMap is a map of another mod as Add maps takes it: its files by
// their names beside the map, read from that mod, and the rows naming it.
type sourceModMap struct {
	entry mod.MapEntry
	add   mod.FolderMap
	dir   string
}

// copyModMaps adds the maps value names of another mod to w's project
// through Add maps, each with its pages, labels and dialogues, as one
// draft step. A map that replaces mission N there, by a row or by its file
// name, replaces N here, and a guest mission's map is a guest mission here
// by the Missions page's Make mission; any other map stays a draft. The
// speaker records the map is bound to or its dialogues show come with their
// pictures; a number the project holds for another record refuses.
func (s *mapInspectionEdits) copyModMaps(w *editorWorkspaceState, value string) error {
	x, d := s.inspector, w.Project
	if d == nil {
		return errors.New(x.word("editor.mod.err.nomission"))
	}
	parts := strings.Split(value, "|")
	folder, names := strings.TrimSpace(parts[0]), parts[1:]
	entry := mod.Load(folder)
	if entry.Err != nil {
		return fmt.Errorf(x.word("editor.mod.err.folder"), folder, entry.Err)
	}
	tree, err := mod.OpenTree(folder)
	if err != nil {
		return fmt.Errorf(x.word("editor.mod.err.folder"), folder, err)
	}
	files, err := tree.Files()
	if err != nil {
		return fmt.Errorf(x.word("editor.mod.err.folder"), folder, err)
	}
	var data mod.MissionData
	if b, err := tree.ReadFile(mod.MissionsFile); err == nil {
		none := func(string) (string, bool) { return "", false }
		if data, err = mod.ParseMissions(entry.Folder, mod.MissionsFile, b, none, x.pageLanguage()); err != nil {
			return fmt.Errorf(x.word("editor.mod.err.folder"), folder, err)
		}
	}
	list := mod.MapList(files, entry.Folder, data)
	var picked []sourceModMap
	for _, name := range names {
		at := slices.IndexFunc(list, func(e mod.MapEntry) bool {
			return namefold.ModTree(e.Path) == namefold.ModTree(name) || namefold.ModTree(e.Path) == namefold.ModTree(mod.MapsFolder+"/"+name) ||
				slices.ContainsFunc(e.Rows, func(r mod.Mission) bool { return r.Key != "" && r.Key == name })
		})
		if at < 0 {
			return fmt.Errorf(x.word("editor.mod.err.copynomap"), name, entry.Folder)
		}
		e := list[at]
		if strings.Contains(e.Path, "{") || len(e.Languages) > 0 {
			return fmt.Errorf(x.word("editor.mod.err.copylang"), e.Path)
		}
		dir, base := path.Dir(e.Path), path.Base(e.Path)
		if slices.ContainsFunc(picked, func(p sourceModMap) bool { return namefold.ModTree(p.add.Name) == namefold.ModTree(base) }) {
			return fmt.Errorf(x.word("editor.mod.err.copynomap"), name, entry.Folder)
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
		return nil, fmt.Errorf(x.word("editor.mod.err.copynomap"), name, entry.Folder)
	})
	if err != nil {
		return err
	}
	for _, p := range picked {
		rel := at[p.add.Name]
		switch number := replacedNumber(p.entry); {
		case number != 0:
			err = s.makeMission(w, strconv.Itoa(number)+"|"+rel)
		case slices.ContainsFunc(p.entry.Rows, func(r mod.Mission) bool { return r.Kind == mod.MissionGuest }):
			err = s.makeMission(w, rel)
		}
		if err == nil {
			err = s.copyModSpeakers(w, tree, entry.Folder, p, rel)
		}
		if err != nil {
			return err
		}
	}
	return nil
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

// copyModSpeakers adds to w's speakers file the records of tree's that are
// bound to map p or that its dialogues show, bound to rel, the map's path
// here, with their pictures.
func (s *mapInspectionEdits) copyModSpeakers(w *editorWorkspaceState, tree mod.Tree, id string, p sourceModMap, rel string) error {
	x := s.inspector
	src, err := tree.ReadFile(mod.SpeakersFile)
	if err != nil {
		return nil
	}
	all, err := mod.ParseSpeakers(id, mod.SpeakersFile, src)
	if err != nil {
		return err
	}
	shown := map[int]bool{}
	dialogs := namefold.ModTree(mod.MissionPlace{Map: p.entry.Path}.Dialogs()) + "/"
	for _, f := range p.add.Files {
		full := path.Join(p.dir, f)
		if !strings.HasPrefix(namefold.ModTree(full), dialogs) || !mod.IsDialogueFile(namefold.ModTree(full)) {
			continue
		}
		b, err := tree.ReadFile(full)
		if err != nil {
			return err
		}
		if dl, err := mod.ParseDialogue(full, b); err == nil {
			for _, n := range dl.Nodes {
				if n.Speaks {
					shown[n.Speaker] = true
				}
			}
		}
	}
	var come []mod.Speaker
	for _, r := range all.Speakers {
		bound := r.Bound && namefold.ModTree(r.Map) == namefold.ModTree(p.entry.Path)
		if !r.Off && (bound || shown[int(r.ID)]) {
			come = append(come, r)
		}
	}
	if len(come) == 0 {
		return nil
	}
	held := s.projectFiles(w.Project)
	return s.editSpeakers(w, func(d *mod.SpeakerData) error {
		for _, r := range come {
			if at := slices.IndexFunc(d.Speakers, func(o mod.Speaker) bool { return o.ID == r.ID }); at >= 0 {
				if o := d.Speakers[at]; o.Name != r.Name || o.Picture != r.Picture {
					return fmt.Errorf(x.word("editor.mod.err.speakertaken"), r.ID)
				}
				continue
			}
			if r.Picture != "" {
				b, err := tree.ReadFile(r.Picture)
				if err != nil {
					return err
				}
				if own, ok := w.Project.Files[r.Picture]; ok && !bytes.Equal(own, b) || !ok && slices.ContainsFunc(held, func(h string) bool { return namefold.ModTree(h) == namefold.ModTree(r.Picture) }) {
					return fmt.Errorf(x.word("editor.mod.err.filetaken"), r.Picture)
				}
				w.Project.Files[r.Picture] = b
			}
			n := mod.NewSpeaker(r.ID, r.Name, r.Picture)
			if r.Bound && namefold.ModTree(r.Map) == namefold.ModTree(p.entry.Path) {
				n.Bind(rel, r.Unit)
			}
			d.Speakers = append(d.Speakers, n)
		}
		return nil
	})
}
