package game

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// ModTarget is the mod the open map is a map of, empty for a map of none.
func (s *mapInspectionEdits) ModTarget() string {
	if s.inspector == nil || !s.inModHome() {
		return ""
	}
	return s.inspector.mod.id
}

// autoModName is the mod MakeMod makes of the open map; empty if none.
func (s *mapInspectionEdits) autoModName() (id, dir string) {
	x := s.inspector
	if x.mod != nil || s.model == nil {
		return "", ""
	}
	src := ui.ParseMapSource(s.source)
	file := ""
	switch src.Kind {
	case ui.SourceScenario, ui.SourceLoose:
		file = path.Base(src.Path)
	case ui.SourceHost:
		file = filepath.Base(src.Path)
	case ui.SourceNew:
	default:
		return "", ""
	}
	var name strings.Builder
	for _, r := range namefold.Host(strings.TrimSuffix(file, path.Ext(file))) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			name.WriteRune(r)
		}
	}
	base := "map"
	if name.Len() > 0 {
		base += "-" + name.String()
	}
	for n := 1; n < 1000; n++ {
		id := base
		if n > 1 {
			id += "-" + strconv.Itoa(n)
		}
		dir := x.proposedModFolder(id)
		if dir == "" {
			return "", ""
		}
		if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
			return id, dir
		}
	}
	return "", ""
}

// makeMod makes the mod autoModName names of the open map and its mission;
// made takes the folders it made.
func (s *mapInspectionEdits) makeMod(made *madeFolders) (string, error) {
	id, _ := s.autoModName()
	if id == "" {
		return "", wordErr("editor.mod.err.nomodsfolder")
	}
	if err := s.prepareWorkspace(); err != nil {
		return "", err
	}
	s.workspace.Package.ID, s.workspace.Package.Title = id, id
	from := ui.ParseMapSource(s.source)
	if _, err := s.newModFolder(made); err != nil {
		return "", err
	}
	if d := s.workspace.Project; d != nil && d.Selected < 0 && d.Loose != "" {
		value := d.Loose
		if from.Kind == ui.SourceScenario && from.HasNumber {
			value = strconv.Itoa(from.Number) + "|" + value
		}
		make := func(v string) error {
			_, err := s.changeWorkspace(func(w *editorWorkspaceState) error { return s.makeMission(w, v) })
			return err
		}
		if err := make(value); err != nil && (value == d.Loose || make(d.Loose) != nil) {
			return "", err
		}
		if _, err := s.saveIntoMod(false); err != nil {
			return "", err
		}
	}
	return s.source, nil
}

// unpackBeside makes the folder beside the open packed mod the open mod. A
// folder of that name that is there already may hold the author's own newer
// work: its files are copied first, and the next save says where they are, or
// why there is no copy.
func (s *mapInspectionEdits) unpackBeside() error {
	x := s.inspector
	old, kept, beside := x.mod, "", false
	var lacks error
	target := filepath.Join(filepath.Dir(old.dir), old.id)
	if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) {
		if err := s.copyPacked(target, false); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else {
		beside = true
		kept, lacks = x.keepModFolder(target)
	}
	entry, had := old.entryFor(s.source)
	if err := x.SetMod(target); err != nil {
		if kept != "" {
			_ = os.RemoveAll(kept)
		}
		return err
	}
	s.joinMod()
	if had {
		x.mod.selected = entry.RowID()
		if _, ok := x.mod.entryFor(s.source); !ok && entry.Map != "" {
			s.source = filepath.Join(target, filepath.FromSlash(entry.Map))
		}
	} else if rel := old.pathIn(s.source); rel != "" {
		s.source = filepath.Join(target, filepath.FromSlash(rel))
	}
	s.folderKept, s.folderNote = "", ""
	if beside {
		s.noteFolderBeside(target, kept, lacks)
	}
	if s.folderNote == "" {
		s.saveNote = x.word("editor.mod.unpacked") + " " + target
	}
	return nil
}

func (s *mapInspectionEdits) copyPacked(target string, replace bool) error {
	x := s.inspector
	tree, err := mod.OpenTree(x.mod.dir)
	if err != nil {
		return err
	}
	files := map[string][]byte{}
	err = tree.WalkVisible(func(rel string, d fs.DirEntry) error {
		if d.IsDir() {
			return nil
		}
		data, err := tree.ReadFile(rel)
		if err != nil {
			return err
		}
		files[rel] = data
		return nil
	})
	if err != nil {
		return err
	}
	folder, _, err := x.admitModFolder(modFolderTarget{Dir: target, ID: x.mod.id, Replace: replace})
	if err != nil {
		return err
	}
	plan := missionPackagePlan{Check: x.admitMissionPackage, Word: x.word, ReplaceAll: replace}
	return x.writeEditorProject(folder, x.mod.id, nil, files, plan, replace)
}

func (s *mapInspectionEdits) writableMod() error {
	if m := s.inspector.mod; m != nil && m.packed {
		return s.unpackBeside()
	}
	return nil
}
