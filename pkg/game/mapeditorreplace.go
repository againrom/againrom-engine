package game

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"time"

	"againrom/pkg/hostfile"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
)

// replacedMap is a map file a Save As writes over, with all that belongs to
// it: its texts, its dialogues and its labels.
type replacedMap struct {
	target string            // the map file
	at     string            // the folder of the copy, beside the recovery copies
	files  map[string][]byte // by slash path from the target's folder
	taken  []string          // the names clear removed
	grants []*runtimeProfileAccess
}

// keepReplaced copies the map file at to, and all that belongs to it, into a
// folder of its own beside the recovery copies (DIV-7331). It is nil when no
// file is there, and when the fence refuses to: the map's own write names
// that. A map open in another tab is not replaced under it.
func (s *mapInspectionEdits) keepReplaced(to string, grants ...*runtimeProfileAccess) (*replacedMap, error) {
	x, root := s.inspector, ""
	if x.archives != nil {
		root = x.archives.Root
	}
	_, target, err := editedMapTarget(root, s.source, to, true, grants...)
	if err != nil {
		return nil, nil
	}
	st, err := os.Lstat(target)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	case !hostfile.IsFile(st):
		return nil, wordErr("editor.err.saveplain", filepath.Base(target))
	}
	for _, t := range s.openEdits() {
		if own, ok := t.OwnFile(); ok && t != s && sameSaveFile(target, own) {
			return nil, wordErr("editor.err.saveas.open", filepath.Base(target))
		}
	}
	folder, grant := x.mapsFolder()
	if folder == "" {
		return nil, wordErr("editor.save.nomapsfolder")
	}
	k := &replacedMap{target: target, files: map[string][]byte{}, grants: grants}
	names, err := folderNames(filepath.Dir(target))
	if err != nil {
		return nil, err
	}
	place := mod.MissionPlace{Map: filepath.Base(target)}
	for _, name := range names {
		if namefold.ModTree(name) != namefold.ModTree(place.Map) && !place.Companion(name) {
			continue
		}
		if k.files[name], err = os.ReadFile(k.path(name)); err != nil {
			return nil, err
		}
	}
	folder = filepath.Join(folder, editorRecoveryFolder)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return nil, err
	}
	if k.at, err = os.MkdirTemp(folder, time.Now().Format("20060102-150405")+"-replaced-*"); err != nil {
		return nil, err
	}
	err = writeProjectCopy(k.at, k.files, grant)
	for name, b := range k.files {
		if err == nil {
			err = checkWritten(filepath.Join(k.at, filepath.FromSlash(name)), b)
		}
	}
	if err != nil {
		k.forget()
		return nil, err
	}
	return k, nil
}

func (k *replacedMap) path(name string) string {
	return filepath.Join(filepath.Dir(k.target), filepath.FromSlash(name))
}

// clear removes what belonged to the replaced map from beside it, so that the
// new one takes nothing over. The map file stays until the new one is there.
func (k *replacedMap) clear() error {
	dir := filepath.Dir(k.target)
	for _, name := range slices.Sorted(maps.Keys(k.files)) {
		file := k.path(name)
		if sameSaveName(file, k.target) {
			continue
		}
		if err := os.Remove(file); err != nil {
			return err
		}
		k.taken = append(k.taken, name)
		for up := filepath.Dir(file); !sameSaveName(up, dir) && os.Remove(up) == nil; {
			up = filepath.Dir(up)
		}
	}
	return nil
}

// putBack writes again what clear removed, and the map file when a save that
// failed left another there. The copy goes only when all of it is back.
func (k *replacedMap) putBack() {
	files := map[string][]byte{}
	for _, name := range k.taken {
		files[name] = k.files[name]
	}
	for name, b := range k.files {
		if sameSaveName(k.path(name), k.target) && checkWritten(k.target, b) != nil {
			files[name] = b
		}
	}
	if len(files) == 0 || writeProjectCopy(filepath.Dir(k.target), files, k.grants...) == nil {
		k.forget()
	}
}

func (k *replacedMap) forget() {
	if k != nil {
		_ = os.RemoveAll(k.at)
	}
}

// draftClear is clear in the drafts of project d, whose map rel takes the
// place: what the new map does not write itself leaves the mod.
func (k *replacedMap) draftClear(d *editorModDocument, rel string) {
	if k == nil {
		return
	}
	held := map[string]bool{}
	for name := range d.Files {
		held[namefold.ModTree(name)] = true
	}
	for name := range k.files {
		if at := path.Join(path.Dir(rel), name); !held[namefold.ModTree(at)] {
			d.Files[at] = nil
		}
	}
}

// noteReplaced says that the save wrote over a file and where its copy is.
func (s *mapInspectionEdits) noteReplaced(k *replacedMap) {
	if k != nil {
		s.replaced = k.at
		s.addSaveNote(fmt.Sprintf(s.inspector.word("editor.save.replaced"), filepath.Base(k.target), k.at))
	}
}

// ReplacedCopy is the folder that keeps the map file the last save wrote
// over; empty when it wrote over none but the map's own.
func (s *mapInspectionEdits) ReplacedCopy() string { return s.replaced }

// saveOver is save to a path of no mod, over the file that lies there.
func (s *mapInspectionEdits) saveOver(path string) (string, error) {
	to := s.savePath(path)
	_, grant := s.inspector.mapsFolder()
	k, err := s.keepReplaced(to, grant)
	if err != nil {
		return "", err
	}
	if k == nil {
		return s.save(path, false)
	}
	s.over = to
	defer func() { s.over = "" }()
	// A map of the same name but another extension shares its texts folder
	// with the open one's file: the save writes that folder as its own.
	if !sameSaveName(mapTextFolder(k.target), mapTextFolder(s.source)) {
		err = k.clear()
	}
	target := ""
	if err == nil {
		target, err = s.save(path, true)
	}
	if err != nil {
		k.putBack()
		return "", err
	}
	s.noteReplaced(k)
	return target, nil
}
