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

func (s *mapInspectionEdits) ModTarget() string {
	if s.inspector == nil {
		return ""
	}
	if m := s.inspector.mod; m != nil {
		return m.id
	}
	id, _ := s.autoModName()
	return id
}

// autoModName is the mod an install map is saved into; empty if none.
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

func (s *mapInspectionEdits) ensureMod() error {
	x := s.inspector
	if x.mod != nil && !x.mod.packed {
		return nil
	}
	if x.mod != nil {
		return s.unpackBeside()
	}
	id, _ := s.autoModName()
	if id == "" {
		return errors.New(x.word("editor.mod.err.nomodsfolder"))
	}
	if err := s.prepareWorkspace(); err != nil {
		return err
	}
	s.workspace.Package.ID, s.workspace.Package.Title = id, id
	from, allowed := ui.ParseMapSource(s.source), s.errorsAllowed
	if _, err := s.createNewMod(); err != nil {
		return err
	}
	s.errorsAllowed = allowed // one answer covers the whole save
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
			return err
		}
		if _, err := s.SaveIntoMod(); err != nil {
			return err
		}
	}
	return nil
}

func (s *mapInspectionEdits) unpackBeside() error {
	x := s.inspector
	old := x.mod
	target := filepath.Join(filepath.Dir(old.dir), old.id)
	if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) {
		if err := s.copyPacked(target, false); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	entry, had := old.entryFor(s.source)
	if err := x.SetMod(target); err != nil {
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
	s.saveNote = x.word("editor.mod.unpacked") + " " + target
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
