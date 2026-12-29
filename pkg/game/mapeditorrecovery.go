package game

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/hostfile"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// editorRecoveryFolder is the folder of the maps folder that holds the
// recovery copies, one folder for each running editor's work.
const editorRecoveryFolder = mod.RecoveryFolder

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
	if err != nil && !s.saveOwes() {
		// Nothing the save was to write is unsaved: the refusal is the answer.
		s.startSave()
		return "", err
	}
	if err != nil {
		s.leftAll(err)
	}
	if err == nil && left == nil {
		if !s.anyDirty() {
			x.dropRecovery()
		} else {
			// What this save wrote is newer than the copy of the rest, and
			// the next start passes over such a copy: it is written again.
			x.awaitCopy()
			s.ClockCopy()
		}
		return target, nil
	}
	cause := err
	if cause == nil {
		cause = left
	}
	why := strings.TrimRight(x.inLanguage(cause).Error(), ".")
	at, copyErr := s.writeRecovery()
	s.leftCopy = at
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

// saveOwes reports that work the last save was to write is unsaved: the open
// map's, or of a save of the whole mod any.
func (s *mapInspectionEdits) saveOwes() bool {
	if s.savedWhole {
		return s.anyDirty()
	}
	return s.model != nil && s.MapDirty()
}

// SavedParts is what the last save wrote.
func (s *mapInspectionEdits) SavedParts() []ui.SavedPart { return s.savedParts }

// writtenParts are the parts of a save that answered target: the map, its
// texts folder and the mod that holds the map.
func (s *mapInspectionEdits) writtenParts(target string) (parts []ui.SavedPart) {
	if s.copied != "" {
		return []ui.SavedPart{{Part: "map", Name: filepath.Base(s.copied), Path: s.copied}}
	}
	mapLeft := slices.ContainsFunc(s.left, func(p ui.LeftPart) bool { return p.Map == s.source })
	if s.model != nil && !mapLeft && isMapExt(filepath.Ext(s.source), namefold.HostEqual) {
		parts = append(parts, ui.SavedPart{Part: "map", Name: filepath.Base(s.source), Path: s.source})
		pages := mapTextFolder(s.source)
		if st, err := os.Stat(pages); err == nil && st.IsDir() && !s.TextsInside() {
			parts = append(parts, ui.SavedPart{Part: "texts", Name: filepath.Base(pages), Path: pages})
		}
	}
	for _, source := range s.others {
		parts = append(parts, ui.SavedPart{Part: "map", Name: filepath.Base(source), Path: source})
	}
	m := s.inspector.mod
	if m == nil || !s.savedWhole {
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
		if t == s && t.Dirty() || t.MapDirty() {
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
// (writeProjectCopy) over another folder: new files are swapped in, and one
// that breaks leaves the older copy whole.
func (s *mapInspectionEdits) writeRecovery() (string, error) {
	x := s.inspector
	x.awaitCopy()
	j, err := s.stageRecovery()
	if err == nil {
		x.holdRecovery()
		err = j.write()
	}
	if err != nil {
		return "", err
	}
	x.copies.sum, x.copies.written, x.copies.promised = j.sum(), j.record.Written, true
	return j.folder, nil
}

// dropRecovery removes this editor's recovery copy.
func (x *MapInspector) dropRecovery() {
	x.awaitCopy()
	if at := x.recovery; at != "" {
		x.leaveRecovery()
		_ = os.RemoveAll(at)
	}
}

// recoveryFiles is the open work as the files of a mod, and the mod's id.
// A gone file is left out; unread names other failed reads.
func (s *mapInspectionEdits) recoveryFiles() (id string, files map[string][]byte, unread []string, err error) {
	x, was := s.inspector, s.workspace
	defer func() { s.workspace = was }()
	if err := s.prepareWorkspace(); err != nil && x.mod != nil {
		return "", nil, nil, err
	} else if err != nil || s.workspace == nil {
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
	files = map[string][]byte{}
	if x.mod != nil {
		tree, err := mod.OpenTree(x.mod.dir)
		if err != nil {
			return "", nil, nil, err
		}
		// Some inventory drafts exist only in memory.
		var view draftView
		if w.Project != nil {
			view = projectView(nil, w.Project.Files)
		}
		for _, rel := range x.mod.files {
			if _, drafted := view.Draft(rel); drafted || rel == editorPackageRecord {
				continue
			}
			b, err := tree.ReadFile(rel)
			switch {
			case err == nil:
				files[rel] = b
			case !errors.Is(err, fs.ErrNotExist):
				unread = append(unread, rel)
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
		p := w.Package
		if n := sourceMission(s.source); w.hasSections() && n > 0 && p.Number != n {
			p.Kind, p.Number, p.After = mod.MissionReplace, n, 0
		}
		m := p.mission(b, w.ownPages(), s.place())
		m.DialogueFiles = w.dialogueFiles()
		pages, _ := s.pagesForSave()
		// Keep the map, its pages and any unfinished rows even on a writer error.
		partial, _ := p.missionPackageFiles(m, x.pageLanguage(), s.labelsForSave(), pages)
		lay(partial)
		if rel, text, edited := s.editedSection(w); edited {
			lay(map[string][]byte{rel: text})
		}
	case d != nil:
		for _, t := range s.openEdits() {
			if t == s || t.model == nil {
				continue
			}
			m, ok := t.ownMission(d)
			if !ok || m.Map != "" || !t.MapDirty() {
				continue
			}
			at := t.place().Free(s.projectFiles(d)).Map
			d.placeDrafts(m, at)
			d.Files[at] = t.recoveryMap()
			for i := range d.Missions {
				if d.Missions[i].RowID() == m.RowID() {
					d.Missions[i].Map = at
					break
				}
			}
		}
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
			s.unfoldProjectTexts(d, b)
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
	} else if x.mod != nil && x.checkModID(x.mod.id) == nil {
		files[mod.ManifestName] = bytes.Clone(x.mod.manifest)
		return x.mod.id, files, unread, nil
	}
	manifest, err := w.Package.manifestBytes(source)
	if err != nil {
		if original, bad := mod.ParseManifest(source); bad == nil && original.ID == w.Package.ID {
			manifest = bytes.Clone(source)
		} else {
			manifest, _ = editorPackageSpec{ID: w.Package.ID, Title: w.Package.ID, Manifest: defaultPackageManifest(x.installGame())}.manifestBytes(nil)
		}
	}
	files[mod.ManifestName] = manifest
	return w.Package.ID, files, unread, nil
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

// recoveryCompanions is the open map's pages, labels and dialogues beside its
// path rel in a mod.
func (s *mapInspectionEdits) recoveryCompanions(rel string) map[string][]byte {
	place := mod.MissionPlace{Map: rel}
	out := map[string][]byte{}
	pages, _ := s.pagesForSave()
	for name, b := range pages {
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
// is each copy by its file; drop takes them back when the save then fails. A
// map file with sacks that do not read is kept too: the save writes it
// without them.
func (m *editorMod) keepDiskFiles(files map[string][]byte, changedOnly bool, savedMap string) (copies map[string]string, drop func(), err error) {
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
		if changedOnly && leftAlone(m.snapshot, rel, data, savedMap) {
			continue // the save leaves this file alone
		}
		name := filepath.Join(m.dir, filepath.FromSlash(rel))
		if st, err := os.Lstat(name); err == nil && !hostfile.IsFile(st) {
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
		if known && sha256.Sum256(disk) == prior && !damagedSacks(disk) {
			continue
		}
		if data == nil || !bytes.Equal(disk, data) {
			dir := filepath.Dir(name)
			copy, err := writeDiskCopy(dir, filepath.Base(name), disk)
			if err != nil {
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

// damagedSacks reports that b is a map file with sacks that do not read.
func damagedSacks(b []byte) bool {
	b, _ = alm.WithoutTextsRecord(b)
	_, cut := alm.ReadableLoot(b, alm.FormatOf(b))
	return cut
}

// diskCopyNote says why the earlier file name lies kept as copy.
func (x *MapInspector) diskCopyNote(name, copy string) string {
	if b, err := os.ReadFile(copy); err == nil && damagedSacks(b) {
		return fmt.Sprintf(x.word("editor.save.sackscopy"), name, copy)
	}
	return fmt.Sprintf(x.word("editor.save.diskcopy"), name, copy)
}

// takeRecord reads the mod's ownership record again. A mod whose record is
// gone from the disk is one the editor has no record of.
func (m *editorMod) takeRecord() error {
	if !m.owned {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(m.dir, editorPackageRecord))
	if errors.Is(err, os.ErrNotExist) {
		m.owned, m.ownershipRecord = false, nil
		delete(m.snapshot, editorPackageRecord)
		return nil
	}
	if err == nil {
		m.ownershipRecord, m.snapshot[editorPackageRecord] = b, sha256.Sum256(b)
	}
	return err
}

// noteWrote takes files a save of the open map alone wrote into the mod's
// folder as the mod's own state, so the next save does not hold them for
// another program's.
func (m *editorMod) noteWrote(files map[string][]byte) {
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
		return mod.Unfinished(rel), refused.Out
	}
	b, _ := json.MarshalIndent(d.data(), "", "  ")
	return mod.Unfinished(rel), b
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
