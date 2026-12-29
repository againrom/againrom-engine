package game

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"againrom/pkg/hostfile"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// replacedMap is a map file a Save As writes over, with all that belongs to
// it: its texts, its dialogues and its labels.
type replacedMap struct {
	target  string            // the map file
	at      string            // the folder of the copy; empty when none was made
	why     error             // why the copy lacks a file, or was not made
	files   map[string][]byte // by slash path from the target's folder
	taken   []string          // the names clear removed
	beside  bool              // no map lies at target; files are those beside it
	grants  []*runtimeProfileAccess
	modPath string
	wrote   []byte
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
	// A tab holds its file whether or not Save may write over it in place.
	for _, t := range s.openEdits() {
		if t != s && ui.ParseMapSource(t.source).Kind == ui.SourceHost && sameSaveFile(target, t.source) {
			return nil, wordErr("editor.err.saveas.open", filepath.Base(target))
		}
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
	k := &replacedMap{target: target, files: map[string][]byte{}, grants: grants}
	names, err := folderNames(filepath.Dir(target))
	if err != nil {
		k.why, names = err, []string{filepath.Base(target)}
	}
	place := mod.MissionPlace{Map: filepath.Base(target)}
	for _, name := range names {
		if namefold.ModTree(name) != namefold.ModTree(place.Map) && !place.Companion(name) {
			continue
		}
		if b, err := os.ReadFile(k.path(name)); err != nil {
			k.why = err
		} else {
			k.files[name] = b
		}
	}
	// The save still goes ahead without a copy.
	if len(k.files) > 0 {
		if k.at, err = x.keepCopy(k.files); err != nil {
			k.why = err
		}
	}
	return k, nil
}

// keepBeside copies, where no map lies at to, the dialogue files beside it
// that the save writes over: a map of the same stem with another extension
// owns them. Nil when there are none.
func (s *mapInspectionEdits) keepBeside(to string, grants ...*runtimeProfileAccess) *replacedMap {
	x, root := s.inspector, ""
	if x.archives != nil {
		root = x.archives.Root
	}
	_, target, err := editedMapTarget(root, s.source, to, true, grants...)
	if err != nil || sameSaveName(target, s.source) {
		return nil
	}
	k := &replacedMap{target: target, files: map[string][]byte{}, grants: grants, beside: true}
	for name, b := range s.dialogueHeld() {
		file := dialogueFile(target, name)
		have, err := os.ReadFile(file)
		if b == nil || errors.Is(err, os.ErrNotExist) || err == nil && bytes.Equal(have, b) {
			continue
		}
		rel, relErr := filepath.Rel(filepath.Dir(target), file)
		if err = errors.Join(err, relErr); err != nil {
			k.why = err
		} else {
			k.files[filepath.ToSlash(rel)] = have
		}
	}
	if len(k.files) == 0 && k.why == nil {
		return nil
	}
	if len(k.files) > 0 {
		if k.at, err = x.keepCopy(k.files); err != nil {
			k.why = err
		}
	}
	return k
}

// keepCopy writes files into a folder of their own beside the recovery copies,
// reads them back and answers the folder.
func (x *MapInspector) keepCopy(files map[string][]byte) (string, error) {
	folder, grant := x.mapsFolder()
	if folder == "" {
		return "", wordErr("editor.save.nomapsfolder")
	}
	folder = filepath.Join(folder, editorRecoveryFolder)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	at, err := os.MkdirTemp(folder, mod.ReplacedRun(time.Now()))
	if err != nil {
		return "", err
	}
	err = writeProjectCopy(at, files, grant)
	for name, b := range files {
		if err == nil {
			err = checkWritten(filepath.Join(at, filepath.FromSlash(name)), b)
		}
	}
	if err != nil {
		_ = os.RemoveAll(at)
		return "", err
	}
	return at, nil
}

func (k *replacedMap) path(name string) string {
	return filepath.Join(filepath.Dir(k.target), filepath.FromSlash(name))
}

// clear removes what belonged to the replaced map from beside it, so that the
// new one takes nothing over. The map file stays until the new one is there.
// Nothing is removed that no copy holds.
func (k *replacedMap) clear() error {
	if k.at == "" {
		return nil
	}
	dir := filepath.Dir(k.target)
	remove := map[string][]byte{}
	seen := map[string][32]byte{}
	for name, b := range k.files {
		if !sameSaveName(k.path(name), k.target) {
			remove[name] = nil
			seen[namefold.ModTree(name)] = sha256.Sum256(b)
		}
	}
	taken, err := commitProjectFiles(dir, remove, seen, k.grants...)
	if err != nil {
		return err
	}
	k.taken = taken
	for _, name := range k.taken {
		file := k.path(name)
		for up := filepath.Dir(file); !sameSaveName(up, dir) && os.Remove(up) == nil; {
			up = filepath.Dir(up)
		}
	}
	return nil
}

func (k *replacedMap) cleared(file string) bool {
	return slices.ContainsFunc(k.taken, func(name string) bool {
		return sameSaveName(k.path(name), file)
	})
}

func (k *replacedMap) recordWrite(files map[string][]byte) {
	if k == nil {
		return
	}
	if b, ok := files[k.modPath]; ok {
		k.wrote = b
	}
}

// putBack restores missing files and the map the save wrote.
func (k *replacedMap) putBack() string {
	failed := ""
	restore := func(name string, expected []byte) {
		seen := map[string][32]byte{}
		if expected != nil {
			seen[namefold.ModTree(name)] = sha256.Sum256(expected)
		}
		files := map[string][]byte{name: k.files[name]}
		err := writeProjectOver(filepath.Dir(k.target), files, seen, k.grants...)
		if failed == "" && (err != nil || checkWritten(k.path(name), k.files[name]) != nil) {
			failed = k.path(name)
		}
	}
	for _, name := range k.taken {
		restore(name, nil)
	}
	for name, b := range k.files {
		if !sameSaveName(k.path(name), k.target) {
			continue
		}
		err := checkWritten(k.target, b)
		switch {
		case errors.Is(err, os.ErrNotExist):
			restore(name, nil)
		case err != nil && k.wrote != nil:
			restore(name, k.wrote)
		case err != nil:
			failed = k.target
		}
	}
	if failed == "" {
		k.forget()
	}
	return failed
}

func (k *replacedMap) forget() {
	if k != nil && k.at != "" {
		_ = os.RemoveAll(k.at)
	}
}

// draftClear is clear in the drafts of project d, whose map rel takes the
// place: what the new map does not write itself leaves the mod.
func (k *replacedMap) draftClear(d *editorModDocument, rel string) {
	if k == nil || k.at == "" {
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

// noteReplaced says that the save wrote over a file, where its copy is and
// what the copy lacks.
func (s *mapInspectionEdits) noteReplaced(k *replacedMap) {
	if k == nil {
		return
	}
	if k.at != "" {
		s.replaced = k.at
	}
	x, name := s.inspector, filepath.Base(k.target)
	switch {
	case k.why == nil && k.beside:
		s.addSaveNote(fmt.Sprintf(x.word("editor.save.replacedbeside"), name, k.at))
	case k.why == nil:
		s.addSaveNote(fmt.Sprintf(x.word("editor.save.replaced"), name, k.at))
	case k.beside:
		s.addSaveNote(fmt.Sprintf(x.word("editor.save.besidenocopy"), name, x.inLanguage(k.why)))
	case k.at != "":
		s.addSaveNote(fmt.Sprintf(x.word("editor.save.replacedpart"), name, x.inLanguage(k.why), k.at))
	default:
		s.addSaveNote(fmt.Sprintf(x.word("editor.save.replacednocopy"), name, x.inLanguage(k.why)))
	}
}

// ReplacedCopy is the folder that keeps the map file the last save wrote
// over; empty when it wrote over none but the map's own.
func (s *mapInspectionEdits) ReplacedCopy() string { return s.replaced }

// freeForm is a free name beside path for a save whose form takes the map into
// a file that another tab has open; empty when no tab has it, or the map keeps
// path. The other tab's file and its work stay as they are.
func (s *mapInspectionEdits) freeForm(path string) string {
	to := s.savePath(path)
	if to == path || !slices.ContainsFunc(s.openEdits(), func(t *mapInspectionEdits) bool {
		return t != s && ui.ParseMapSource(t.source).Kind == ui.SourceHost && sameSaveFile(to, t.source)
	}) {
		return ""
	}
	stem := strings.TrimSuffix(to, filepath.Ext(to))
	return namefold.Suffix{Join: "-", First: 2, Numbered: true}.Free(stem, func(candidate string) bool {
		_, err := os.Lstat(candidate + extendedMapExt)
		return err == nil
	}) + extendedMapExt
}

// saveOver is save to a path of no mod, over the file that lies there.
func (s *mapInspectionEdits) saveOver(path string) (string, error) {
	to := s.savePath(path)
	_, grant := s.inspector.mapsFolder()
	k, err := s.keepReplaced(to, grant)
	if err != nil {
		return "", err
	}
	if k == nil {
		beside := s.keepBeside(to, grant)
		target, err := s.save(path, false)
		if err == nil {
			s.noteReplaced(beside)
		}
		return target, err
	}
	s.over = k
	defer func() { s.over = nil }()
	// A map of the same name but another extension shares its texts folder
	// with the open one's file: the save writes that folder as its own.
	if !sameSaveName(mapTextFolder(k.target), mapTextFolder(s.source)) {
		if err := k.clear(); err != nil {
			return "", err
		}
	}
	target, err := s.save(path, true)
	if err != nil {
		if failed := k.putBack(); failed != "" && k.at != "" {
			return "", wordErr("editor.save.notputback", err, failed, k.at)
		}
		return "", err
	}
	s.noteReplaced(k)
	return target, nil
}
