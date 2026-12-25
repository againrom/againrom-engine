package game

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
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
	target string            // the map file
	at     string            // the folder of the copy; empty when none was made
	why    error             // why the copy lacks a file, or was not made
	files  map[string][]byte // by slash path from the target's folder
	taken  []string          // the names clear removed
	beside bool              // no map lies at target; files are those beside it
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
	// A tab holds its file whether or not Save may write over it in place.
	for _, t := range s.openEdits() {
		if t != s && ui.ParseMapSource(t.source).Kind == ui.SourceHost && sameSaveFile(target, t.source) {
			return nil, wordErr("editor.err.saveas.open", filepath.Base(target))
		}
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
	// A copy that cannot be made does not stop the save: the note says why.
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
	at, err := os.MkdirTemp(folder, time.Now().Format("20060102-150405")+"-replaced-*")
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

// keepModFolder is keepCopy of every file of the mod folder dir, hidden ones
// too, under the folder's own name, so the copy opens as the mod it was. A dir
// that is a link is read through it; a linked folder inside is not. why is what
// the copy lacks, and at is empty when no copy was made.
func (x *MapInspector) keepModFolder(dir string) (at string, why error) {
	files := map[string][]byte{}
	// The walk of an fs.FS follows a linked root, filepath.WalkDir does not.
	_ = fs.WalkDir(os.DirFS(dir), ".", func(rel string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			var b []byte
			if b, err = readKept(filepath.Join(dir, filepath.FromSlash(rel)), rel); err == nil {
				files[path.Join(filepath.Base(dir), rel)] = b
			}
		}
		if err != nil {
			why = err
		}
		return nil
	})
	if len(files) == 0 {
		return "", why
	}
	at, err := x.keepCopy(files)
	if err != nil {
		return "", err
	}
	return at, why
}

// readKept reads the entry rel of a folder being copied, at name.
func readKept(name, rel string) ([]byte, error) {
	st, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	if st.IsDir() || st.Mode()&(fs.ModeNamedPipe|fs.ModeSocket|fs.ModeDevice) != 0 {
		return nil, wordErr("editor.mod.nocopy.link", rel)
	}
	return os.ReadFile(name)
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

// noteFolderBeside is what the next save says of the folder a packed mod is
// saved into: the link it is, and the copy of the files it held.
func (s *mapInspectionEdits) noteFolderBeside(dir, at string, why error) {
	x := s.inspector
	var notes []string
	if st, err := os.Lstat(dir); err == nil && st.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
		if to, err := os.Readlink(dir); err == nil {
			if !filepath.IsAbs(to) {
				to = filepath.Join(filepath.Dir(dir), to)
			}
			notes = append(notes, fmt.Sprintf(x.word("editor.mod.folderlink"), dir, to))
		}
	}
	switch {
	case why == nil && at != "":
		notes = append(notes, fmt.Sprintf(x.word("editor.mod.folderkept"), dir, at))
	case why != nil && at != "":
		notes = append(notes, fmt.Sprintf(x.word("editor.mod.folderpartkept"), dir, x.inLanguage(why), at))
	case why != nil:
		notes = append(notes, fmt.Sprintf(x.word("editor.mod.foldernocopy"), dir, x.inLanguage(why)))
	}
	s.folderKept, s.folderNote = at, strings.Join(notes, ". ")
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
