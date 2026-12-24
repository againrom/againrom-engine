package game

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"againrom/pkg/hostfile"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// editorRecoveryFolder is the folder of the maps folder that holds the
// recovery copies, one folder for each running editor's work.
const editorRecoveryFolder = "recovery"

// settleSave ends every Save: target and err are its answer. Work the save
// could not put in its place, all of it when err is set and unwritten else,
// goes whole into a recovery copy, and the answer or the save's note says
// where the copy lies. The work stays unsaved in the window. A save after
// which nothing is unsaved drops the copy.
func (s *mapInspectionEdits) settleSave(target string, err error) (string, error) {
	left := s.unwritten
	s.unwritten = nil
	x := s.inspector
	s.savedParts = nil
	if err == nil {
		s.savedParts = s.writtenParts(target)
	}
	if errors.As(err, new(*ui.RecoveredSave)) {
		return target, err
	}
	if err == nil && left == nil {
		if !s.anyDirty() {
			x.dropRecovery()
		}
		return target, nil
	}
	cause := err
	if cause == nil {
		cause = left
	}
	why := strings.TrimRight(x.inLanguage(cause).Error(), ".")
	at, copyErr := s.writeRecovery()
	if err == nil {
		if copyErr == nil {
			s.addSaveNote(fmt.Sprintf(x.word("editor.save.part"), at))
		}
		return target, nil
	}
	if copyErr != nil {
		return "", &ui.RecoveredSave{Cause: err, Text: fmt.Sprintf(x.word("editor.save.norecovery"), why, x.inLanguage(copyErr))}
	}
	return "", &ui.RecoveredSave{Cause: err, Copy: at, Text: fmt.Sprintf(x.word("editor.save.recovered"), why, at)}
}

// followSaveAs makes the project hold the open map at target, a new file in
// the open mod's folder: the next save writes there, and the file the map
// was opened from keeps what the disk has.
func (s *mapInspectionEdits) followSaveAs(target string) {
	m := s.inspector.mod
	if m == nil || s.workspace == nil || s.workspace.Project == nil {
		return
	}
	rel, own := m.pathIn(target), s.workspace.Project.ownMap()
	if rel == "" || own == "" || namefold.ModTree(rel) == namefold.ModTree(own) {
		return
	}
	place := mod.MissionPlace{Map: own}
	follow := func(w *editorWorkspaceState) {
		if w.Project == nil {
			return
		}
		maps.DeleteFunc(w.Project.Files, func(name string, _ []byte) bool {
			return name == own || name == place.Labels() || strings.HasPrefix(name, place.Pages("")+"/") || strings.HasPrefix(name, place.Dialogs()+"/")
		})
		w.chooseHeldRow("", rel)
	}
	w := cloneWorkspace(s.workspace)
	follow(w)
	var saved editorWorkspaceState
	decodeWorkspace(s.savedWorkspace, &saved)
	follow(&saved)
	s.workspace, s.workspaceImage, s.savedWorkspace = w, workspaceBytes(w), workspaceBytes(&saved)
}

// SavedParts is what the last save wrote.
func (s *mapInspectionEdits) SavedParts() []ui.SavedPart { return s.savedParts }

// writtenParts are the parts of a save that answered target: the map, its
// texts folder and the mod that holds the map.
func (s *mapInspectionEdits) writtenParts(target string) (parts []ui.SavedPart) {
	if s.model != nil && isMapExt(filepath.Ext(s.source), namefold.HostEqual) {
		parts = append(parts, ui.SavedPart{Part: "map", Name: filepath.Base(s.source), Path: s.source})
		pages := mapTextFolder(s.source)
		if st, err := os.Stat(pages); err == nil && st.IsDir() && !s.TextsInside() {
			parts = append(parts, ui.SavedPart{Part: "texts", Name: filepath.Base(pages), Path: pages})
		}
	}
	m := s.inspector.mod
	if m == nil {
		return parts
	}
	if inside, err := pathWithin(m.dir, target); err == nil && inside {
		name := m.title
		if name == "" {
			name = m.id
		}
		parts = append(parts, ui.SavedPart{Part: "mod", Name: name, Path: m.dir})
	}
	return parts
}

// anyDirty reports unsaved work in any open map or in the mod.
func (s *mapInspectionEdits) anyDirty() bool {
	for _, t := range s.openEdits() {
		if t.Dirty() || t.MapDirty() {
			return true
		}
	}
	return false
}

// WriteRecovery writes the recovery copy of all unsaved work and answers its
// folder.
func (s *mapInspectionEdits) WriteRecovery() (_ string, said error) {
	defer s.worded(&said)
	return s.writeRecovery()
}

// writeRecovery writes the open work as a mod folder that opens by itself:
// the open mod's files with everything the editor holds over them, or, with
// no mod open, a mod of the one map. It is the mod writer's set
// (editorProjectSet) over another folder: new files are swapped in, and one
// that breaks leaves the older copy whole.
func (s *mapInspectionEdits) writeRecovery() (string, error) {
	x := s.inspector
	maps, grant := x.mapsFolder()
	if maps == "" {
		return "", wordErr("editor.save.nomapsfolder")
	}
	if x.recovery == "" {
		x.recovery = filepath.Join(maps, editorRecoveryFolder, fmt.Sprintf("%s-%d", time.Now().Format("20060102-150405"), os.Getpid()))
	}
	id, files := s.recoveryFiles()
	folder := filepath.Join(x.recovery, id)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	set, cleanup, err := editorProjectSet(folder, files, nil, grant)
	if err != nil {
		return "", err
	}
	defer cleanup()
	if _, err := hostfile.Commit(set); err != nil {
		return "", err
	}
	return folder, nil
}

// dropRecovery removes this editor's recovery copy.
func (x *MapInspector) dropRecovery() {
	if x.recovery != "" {
		_ = os.RemoveAll(x.recovery)
		x.recovery = ""
	}
}

// recoveryFiles is the open work as the files of a mod, and the mod's id.
// Nothing here refuses: a part that cannot take its own form goes in as the
// editor holds it.
func (s *mapInspectionEdits) recoveryFiles() (string, map[string][]byte) {
	x, was := s.inspector, s.workspace
	defer func() { s.workspace = was }()
	if s.prepareWorkspace() != nil || s.workspace == nil {
		s.workspace = &editorWorkspaceState{Pages: map[string][]byte{}, Package: editorPackageSpec{Kind: mod.MissionGuest, Manifest: defaultPackageManifest(x.installGame())}}
	}
	was = s.workspace
	w := cloneWorkspace(was)
	s.workspace = w
	if x.checkModID(w.Package.ID) != nil {
		w.Package.ID = "recovered"
	}
	if strings.TrimSpace(w.Package.Title) == "" {
		w.Package.Title = w.Package.ID
	}
	w.Package.Manifest.ID, w.Package.Manifest.Title = w.Package.ID, w.Package.Title
	files := map[string][]byte{}
	if x.mod != nil {
		if tree, err := mod.OpenTree(x.mod.dir); err == nil {
			for _, rel := range x.mod.files {
				if b, err := tree.ReadFile(rel); err == nil && rel != editorPackageRecord {
					files[rel] = b
				}
			}
		}
	}
	lay := func(over map[string][]byte) {
		for name, b := range over {
			for held := range files {
				if held != name && namefold.ModTree(held) == namefold.ModTree(name) {
					delete(files, held)
				}
			}
			if files[name] = bytes.Clone(b); b == nil {
				delete(files, name)
			}
		}
	}
	d := w.Project
	b := s.recoveryMap()
	switch {
	case d == nil && s.model != nil:
		m := w.Package.mission(b, w.ownPages(), s.place())
		m.DialogueFiles = w.dialogueFiles()
		lay(missionPackageFiles(w.Package.Title, w.Package.Manifest.Description, m, x.installGame(), x.pageLanguage(), s.labelsForSave(), s.recoveryPages()))
		if rel, text, edited := s.editedSection(w); edited {
			lay(map[string][]byte{rel: text})
		}
	case d != nil:
		place := ""
		if s.model != nil && s.unplacedMap() {
			place = s.place().Free(s.projectFiles(d)).Map
			d.Selected, d.Loose = -1, place
		}
		done := false
		if s.model == nil || len(b) > 0 {
			left := map[string][]byte{}
			held, _, _, _, err := s.retainedPackageFiles(b, func(d *editorModDocument, rel string, err error) {
				name, b := d.unfinishedRows(rel, err)
				left[name] = b
			})
			if err == nil {
				lay(held)
				lay(left)
				done = true
			}
		}
		if !done {
			lay(d.Files)
			if own := d.ownMap(); own != "" && len(b) > 0 {
				lay(map[string][]byte{own: b})
			}
		}
		if place != "" {
			lay(s.recoveryCompanions(place))
		}
		for _, t := range s.openEdits() {
			if t == s || t.model == nil || !t.unplacedMap() {
				continue
			}
			names := make([]string, 0, len(files))
			for name := range files {
				names = append(names, name)
			}
			at := t.place().Free(names).Map
			lay(map[string][]byte{at: t.recoveryMap()})
			lay(t.recoveryCompanions(at))
		}
	}
	var source []byte
	if d != nil {
		source = d.Manifest
	}
	manifest, err := w.Package.manifestBytes(source)
	if err != nil {
		manifest, _ = editorPackageSpec{ID: w.Package.ID, Title: w.Package.ID, Manifest: defaultPackageManifest(x.installGame())}.manifestBytes(nil)
	}
	files[mod.ManifestName] = manifest
	return w.Package.ID, files
}

// recoveryMap is the open map's bytes: the save form, or the bytes the
// editor holds when the map does not take it.
func (s *mapInspectionEdits) recoveryMap() []byte {
	if s.model == nil {
		return nil
	}
	if b, err := s.mapBytes(mapSaveBare); err == nil {
		return b
	}
	return s.model.Bytes()
}

// recoveryPages is the open map's page tree, or, when its folder cannot be
// read, the pages the editor holds over those its own file holds inside.
func (s *mapInspectionEdits) recoveryPages() map[string][]byte {
	if pages, err := s.exportPageTree("", nil); err == nil {
		return pages
	}
	pages, _, _ := s.sourceTexts()
	out := map[string][]byte{}
	for name, b := range pages {
		out[name] = b
	}
	if s.workspace != nil {
		for name, b := range s.workspace.ownPages() {
			out[s.inspector.pageLanguage()+"/"+name] = b
		}
	}
	return out
}

// recoveryCompanions is the open map's pages, labels and dialogues beside its
// path rel in a mod.
func (s *mapInspectionEdits) recoveryCompanions(rel string) map[string][]byte {
	place := mod.MissionPlace{Map: rel}
	out := map[string][]byte{}
	for name, b := range s.recoveryPages() {
		out[place.Pages("")+"/"+name] = b
	}
	if labels := s.labelsForSave(); len(labels) > 0 {
		out[place.Labels()] = labels
	}
	for name, b := range s.dialogueHeld() {
		if b != nil {
			out[place.Dialogs()+"/"+name+".toml"] = b
		}
	}
	return out
}

// checkWritten refuses a save whose file at path does not read back as b.
func checkWritten(path string, b []byte) error {
	got, err := os.ReadFile(path)
	if err == nil && !bytes.Equal(got, b) {
		err = wordErr("editor.save.readback", path)
	}
	return err
}

// keepDiskFiles looks at the files a save is about to write for ones another
// program changed since the mod was opened: each is kept beside its place as
// a copy with a name no reader takes, and the save writes over it. The answer
// is each copy by its file; drop takes them back when the save then fails.
func (m *editorMod) keepDiskFiles(files map[string][]byte) (copies map[string]string, drop func(), err error) {
	copies = map[string]string{}
	was, record := maps.Clone(m.snapshot), m.ownershipRecord
	drop = func() {
		for _, name := range copies {
			_ = os.Remove(name)
		}
		m.snapshot, m.ownershipRecord = was, record
	}
	for _, rel := range slices.Sorted(maps.Keys(files)) {
		data, key := files[rel], namefold.ModTree(rel)
		prior, known := m.snapshot[key]
		if known && data != nil && sha256.Sum256(data) == prior || !known && data == nil {
			continue // the save leaves this file alone
		}
		name := filepath.Join(m.dir, filepath.FromSlash(rel))
		if st, err := os.Lstat(name); err == nil && !st.Mode().IsRegular() {
			continue
		}
		disk, err := os.ReadFile(name)
		if errors.Is(err, os.ErrNotExist) {
			delete(m.snapshot, key)
			continue
		}
		if err != nil {
			return copies, drop, err
		}
		if known && sha256.Sum256(disk) == prior {
			continue
		}
		if !bytes.Equal(disk, data) {
			copy := name + ".disk-" + time.Now().Format("20060102-150405")
			if _, err := hostfile.Commit(hostfile.Set{Files: []hostfile.File{{Path: copy, Data: disk, Perm: 0o644, Overwrite: hostfile.Replace}}}); err != nil {
				return copies, drop, err
			}
			copies[rel] = copy
			if err := checkWritten(copy, disk); err != nil {
				return copies, drop, err
			}
		}
		m.snapshot[key] = sha256.Sum256(disk)
	}
	return copies, drop, m.takeRecord()
}

// takeRecord reads the mod's ownership record again.
func (m *editorMod) takeRecord() error {
	if !m.owned {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(m.dir, editorPackageRecord))
	if err == nil {
		m.ownershipRecord, m.snapshot[editorPackageRecord] = b, sha256.Sum256(b)
	}
	return err
}

// noteWrote takes files a save of a map wrote into the folder of the open
// mod as the mod's own state, so the next save does not hold them for
// another program's.
func (x *MapInspector) noteWrote(folder string, files map[string][]byte) {
	m := x.mod
	if m == nil || !sameSaveName(m.dir, folder) {
		return
	}
	for rel, b := range files {
		key := namefold.ModTree(rel)
		m.files = slices.DeleteFunc(m.files, func(name string) bool { return namefold.ModTree(name) == key })
		if b == nil {
			delete(m.snapshot, key)
			continue
		}
		m.snapshot[key] = sha256.Sum256(b)
		m.files = append(m.files, rel)
	}
	slices.Sort(m.files)
	_ = m.takeRecord()
	if tree, err := mod.OpenTree(m.dir); err == nil {
		if digest, err := tree.Draft().Digest(); err == nil {
			m.digest = digest
		}
	}
}

// unfinishedRows is the form a recovery copy keeps a row file in whose rows
// the game's reader refuses: the file as it would be, under a name no reader
// takes.
func (d *editorModDocument) unfinishedRows(rel string, err error) (string, []byte) {
	var refused *mod.RowsRefused
	if errors.As(err, &refused) {
		return rel + ".unfinished", refused.Out
	}
	b, _ := json.MarshalIndent(d.data(), "", "  ")
	return rel + ".unfinished", b
}

// checkWritten is checkWritten over the files a save of the mod wrote, by the
// digests the mod was opened with again.
func (m *editorMod) checkWritten(files map[string][]byte) error {
	for rel, b := range files {
		held, ok := m.snapshot[namefold.ModTree(rel)]
		if ok != (b != nil) || ok && held != sha256.Sum256(b) {
			return wordErr("editor.save.readback", filepath.Join(m.dir, filepath.FromSlash(rel)))
		}
	}
	return nil
}
