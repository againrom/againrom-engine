package game

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

// recoveryRecordName is the file of a recovery folder that says whose work the
// copy holds, for the next start.
const recoveryRecordName = "copy.json"

// recoveryHoldName is the file of a recovery folder its editor holds while it
// runs: the work of an editor that still runs is not left work.
const recoveryHoldName = "open.lock"

// recoveryRecord names the file or mod folder a copy holds newer work of,
// empty for work that never had one, and the path that opens the copy.
type recoveryRecord struct {
	Target  string    `json:"target"`
	Open    string    `json:"open"`
	Written time.Time `json:"written"`
}

// recoveryState is the state of this editor's recovery copy. done answers the
// write under way, promised holds a copy the author was told of, which the
// clock does not remove. laid are the files its copies wrote, each under the
// folder of its copy.
type recoveryState struct {
	sum      [sha256.Size]byte
	written  time.Time // of the copy sum names
	done     chan error
	failed   error
	promised bool
	hold     io.Closer // of recoveryHoldName
	laid     map[string]bool
}

// holdRecovery holds the recovery folder of this editor. A folder that cannot
// be held is written all the same.
func (x *MapInspector) holdRecovery() {
	if x.copies.hold != nil || os.MkdirAll(x.recovery, 0o755) != nil {
		return
	}
	name := filepath.Join(x.recovery, recoveryHoldName)
	if replaceMapFile(x.recovery, name, []byte("\n")) != nil {
		return
	}
	if hold, err := hostfile.Hold(name); err == nil {
		x.copies.hold = hold
	}
}

// leaveRecovery ends this editor's work on its recovery folder; the copy stays.
func (x *MapInspector) leaveRecovery() {
	x.awaitCopy()
	if x.copies.hold != nil {
		_ = x.copies.hold.Close()
	}
	x.recovery, x.copies = "", recoveryState{}
}

// recoveryJob is one recovery copy made in memory and not yet written; gone
// are the files of the earlier copies that the work no longer holds.
type recoveryJob struct {
	run, folder string
	files       map[string][]byte
	gone        []string
	record      recoveryRecord
	grant       *runtimeProfileAccess
}

func (j recoveryJob) write() error {
	if err := os.MkdirAll(j.folder, 0o755); err != nil {
		return err
	}
	files := maps.Clone(j.files)
	for _, name := range j.gone {
		files[name] = nil
	}
	if err := writeProjectCopy(j.folder, files, j.grant); err != nil {
		return err
	}
	b, err := json.Marshal(j.record)
	if err != nil {
		return err
	}
	return replaceMapFile(j.run, filepath.Join(j.run, recoveryRecordName), b)
}

// sum tells one copy's content from another's; the time is not content.
func (j recoveryJob) sum() (out [sha256.Size]byte) {
	h := sha256.New()
	fmt.Fprintf(h, "%q%q", j.record.Target, j.record.Open)
	for _, name := range slices.Sorted(maps.Keys(j.files)) {
		fmt.Fprintf(h, "%q%d:", name, len(j.files[name]))
		h.Write(j.files[name])
	}
	h.Sum(out[:0])
	return out
}

// stageRecovery makes the recovery copy of the open work in memory.
func (s *mapInspectionEdits) stageRecovery() (recoveryJob, error) {
	x := s.inspector
	folder, grant := x.mapsFolder()
	if folder == "" {
		return recoveryJob{}, wordErr("editor.save.nomapsfolder")
	}
	if x.recovery == "" {
		x.recovery = filepath.Join(folder, editorRecoveryFolder, mod.RecoveryRun(time.Now(), os.Getpid()))
	}
	id, files, unread, err := s.recoveryFiles()
	if err != nil {
		return recoveryJob{}, err
	}
	j := recoveryJob{run: x.recovery, folder: filepath.Join(x.recovery, id), files: files, grant: grant}
	j.gone = x.copies.lay(id, files, unread...)
	j.record = recoveryRecord{Open: j.folder, Written: time.Now()}
	if x.mod != nil {
		j.record.Target = x.mod.dir
	} else if path, ok := mapHostPath(ui.ParseMapSource(s.source), x.archives); ok {
		j.record.Target = path
	}
	if own := s.ownMap(); s.model != nil && own != "" {
		for name := range files {
			if namefold.HostEqual(name, own) {
				j.record.Open = filepath.Join(j.folder, filepath.FromSlash(name))
				return j, nil
			}
		}
	}
	if held := s.recoveryMap(); len(held) > 0 {
		for _, name := range slices.Sorted(maps.Keys(files)) {
			if isMapExt(filepath.Ext(name), namefold.HostEqual) && string(files[name]) == string(held) {
				j.record.Open = filepath.Join(j.folder, filepath.FromSlash(name))
				break
			}
		}
	}
	return j, nil
}

// lay notes files as written in the copy folder id and answers those of an
// earlier copy there that files and unread lack, by host name comparison.
func (c *recoveryState) lay(id string, files map[string][]byte, unread ...string) (gone []string) {
	if c.laid == nil {
		c.laid = map[string]bool{}
	}
	held := map[string]bool{}
	for name := range files {
		held[namefold.Host(name)] = true
	}
	for _, name := range unread {
		held[namefold.Host(name)] = true
	}
	for at := range c.laid {
		if name, in := strings.CutPrefix(at, id+"/"); in && !held[namefold.Host(name)] {
			gone = append(gone, name)
		}
	}
	for name := range files {
		c.laid[id+"/"+name] = true
	}
	return gone
}

// awaitCopy waits for the write under way and keeps its failure.
func (x *MapInspector) awaitCopy() {
	c := &x.copies
	if c.done == nil {
		return
	}
	if err := <-c.done; err != nil {
		c.failed, c.sum = err, [sha256.Size]byte{}
	}
	c.done = nil
}

// ClockCopy starts the recovery copy of the unsaved work. The work is read
// here and written beside the frames; unchanged work writes nothing.
func (s *mapInspectionEdits) ClockCopy() {
	x := s.inspector
	if c := &x.copies; c.done != nil && len(c.done) == 0 {
		return
	}
	x.awaitCopy()
	j, err := s.stageRecovery()
	if err != nil {
		x.copies.failed = err
		return
	}
	sum := j.sum()
	// Unchanged work is written again only when its file is newer than the
	// copy, which the next start would pass over.
	if _, err := os.Stat(filepath.Join(j.run, recoveryRecordName)); err == nil && sum == x.copies.sum &&
		!newestChange(j.record.Target).After(x.copies.written) {
		return
	}
	x.holdRecovery()
	done := make(chan error, 1)
	x.copies.sum, x.copies.written, x.copies.done = sum, j.record.Written, done
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("%v", r)
			}
		}()
		done <- j.write()
	}()
}

// ClockCopyError answers, once, why a clock copy was not written.
func (s *mapInspectionEdits) ClockCopyError() (said error) {
	defer s.worded(&said)
	x := s.inspector
	if c := &x.copies; c.done != nil && len(c.done) > 0 {
		x.awaitCopy()
	}
	said, x.copies.failed = x.copies.failed, nil
	return said
}

// DropClockCopy removes the copy of work that is no longer unsaved. A copy the
// author was told of stays, and is written to its end first: the end of the
// editor calls this, and the program ends after it.
func (s *mapInspectionEdits) DropClockCopy() {
	x := s.inspector
	x.awaitCopy()
	if !x.copies.promised {
		x.dropRecovery()
	}
}

// newestChange ignores editor copies inside the target folder.
func newestChange(path string) (at time.Time) {
	_ = filepath.WalkDir(path, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if file != path {
			rel, _ := filepath.Rel(path, file)
			if mod.Kept(filepath.ToSlash(rel), d.IsDir()) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
		}
		if d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().After(at) {
			at = info.ModTime()
		}
		return nil
	})
	return at
}

// leftWork is the newest recovery copy that an earlier run left and that is
// newer than its file, nil when there is none. The copy of an editor that still
// runs is passed over: that editor writes and removes it.
func (x *MapInspector) leftWork() *ui.LeftWork {
	folder, _ := x.mapsFolder()
	if folder == "" {
		return nil
	}
	root := filepath.Join(folder, editorRecoveryFolder)
	runs, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var found []recoveryRecord
	var records []string
	for _, run := range runs {
		name := filepath.Join(root, run.Name(), recoveryRecordName)
		var r recoveryRecord
		b, err := os.ReadFile(name)
		if err != nil || json.Unmarshal(b, &r) != nil || sameSaveName(filepath.Dir(name), x.recovery) {
			continue
		}
		held, err := hostfile.Hold(filepath.Join(filepath.Dir(name), recoveryHoldName))
		if errors.Is(err, hostfile.ErrHeld) {
			continue
		}
		if err == nil {
			_ = held.Close()
		}
		if _, err := os.Stat(r.Open); err != nil || r.Target != "" && newestChange(r.Target).After(r.Written) {
			continue
		}
		found, records = append(found, r), append(records, name)
	}
	if len(found) == 0 {
		return nil
	}
	r := slices.MaxFunc(found, func(a, b recoveryRecord) int { return a.Written.Compare(b.Written) })
	title := filepath.Base(r.Target)
	if r.Target == "" {
		title = filepath.Base(r.Open)
	}
	if title == mod.ManifestName {
		title = filepath.Base(filepath.Dir(r.Target))
	}
	return &ui.LeftWork{Name: title, At: r.Written, Open: r.Open, More: len(found) - 1, Forget: func() {
		for _, name := range records {
			_ = os.Remove(name)
		}
	}}
}

// diskKey is the name a map file's last seen content is kept under.
func diskKey(path string) (abs, key string, ok bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "", false
	}
	dir, err := editorPhysicalDirectory(filepath.Dir(abs))
	if err != nil {
		return "", "", false
	}
	abs = filepath.Join(dir, filepath.Base(abs))
	return abs, namefold.ModTree(filepath.ToSlash(abs)), true
}

// noteDisk takes b as what the editor last read or wrote at path.
func (x *MapInspector) noteDisk(path string, b []byte) {
	if _, key, ok := diskKey(path); ok {
		if x.disk == nil {
			x.disk = map[string][sha256.Size]byte{}
		}
		x.disk[key] = sha256.Sum256(b)
	}
}

// seeAfresh runs when the map source names opens with the bytes b, before
// anything beside it is read: what the editor remembers of those files becomes
// what an open in a new session holds. A version written earlier, or one of a
// file gone since, is not taken for this editor's own. Outside a mod the memory
// is dropped and the open's reads fill it. The open mod's digests of the files
// the open reads are taken again from the folder, the map's when b is read from
// its file. inside says that the map holds its pages itself, so no page file
// is read; store is that of a game that keeps pages in an event text file.
//
// An open map's project keeps the copy of a file it saved. That copy is no
// draft and is dropped, so no save writes it over the version read now. A file
// with an unsaved draft keeps the digest its draft was made over.
func (x *MapInspector) seeAfresh(source string, b []byte, inside bool, store messageStore) {
	file, host := mapHostPath(ui.ParseMapSource(source), x.archives)
	if _, key, ok := diskKey(file); host && ok {
		place := mod.MissionPlace{Map: key}
		maps.DeleteFunc(x.disk, func(k string, _ [sha256.Size]byte) bool { return place.Companion(k) })
	}
	m := x.mod
	if m == nil || m.packed {
		return
	}
	rel, texts, fromFile := "", "", false
	if host {
		rel = m.pathIn(file)
		disk, err := os.ReadFile(file)
		fromFile = err == nil && bytes.Equal(disk, b)
	}
	if e, ok := m.entryFor(source); ok {
		if rel == "" {
			rel = e.Map
		}
		if t := strings.ReplaceAll(e.Texts, "{lang}", x.pageLanguage()); t != "" {
			texts = namefold.ModTree(path.Clean(t))
		}
	}
	if rel == "" {
		return
	}
	tree, err := mod.OpenTree(m.dir)
	if err != nil {
		return
	}
	text := map[string]bool{}
	if host {
		text = x.eventTextReads(tree, source, file, store)
	}
	place := mod.MissionPlace{Map: rel}
	read := func(name string) bool {
		key := namefold.ModTree(name)
		if key == namefold.ModTree(rel) {
			return fromFile
		}
		if text[key] || key == namefold.ModTree(place.Labels()) ||
			strings.HasPrefix(key, namefold.ModTree(place.Dialogs())+"/") {
			return true
		}
		// Pages of another language are not read, so their digests stay.
		folder, pages := path.Dir(key), namefold.ModTree(place.Pages(""))
		return !inside && (folder == pages || folder == pages+"/"+namefold.ModTree(x.pageLanguage()) || texts != "" && folder == texts)
	}
	drafted := map[string]bool{}
	for _, t := range x.openMaps {
		if t.workspace != nil && t.workspace.Project != nil {
			for name, held := range t.workspace.Project.Files {
				key := namefold.ModTree(name)
				prior, known := m.snapshot[key]
				if read(name) && !sameProjectFile(prior, known, held) {
					drafted[key] = true
				}
			}
		}
		t.dropSavedCopies(read, m.snapshot)
	}
	beside := func(name string) bool { return !drafted[namefold.ModTree(name)] && read(name) }
	if m.snapshot == nil {
		m.snapshot = map[string][sha256.Size]byte{}
	}
	maps.DeleteFunc(m.snapshot, func(k string, _ [sha256.Size]byte) bool { return beside(k) })
	_ = tree.WalkVisible(func(name string, d fs.DirEntry) error {
		if !d.IsDir() && beside(name) {
			// One that cannot be read stays unknown.
			if b, err := tree.ReadFile(name); err == nil {
				m.snapshot[namefold.ModTree(name)] = sha256.Sum256(b)
			}
		}
		return nil
	})
}

// dropSavedCopies forgets saved bytes in each state that undo can restore.
func (s *mapInspectionEdits) dropSavedCopies(read func(string) bool, snapshot map[string][32]byte) {
	clean := func(w *editorWorkspaceState) *editorWorkspaceState {
		if w == nil || w.Project == nil {
			return w
		}
		next := w
		for name, held := range w.Project.Files {
			if !read(name) {
				continue
			}
			prior, known := snapshot[namefold.ModTree(name)]
			if sameProjectFile(prior, known, held) {
				if next == w {
					copy, project := *w, *w.Project
					project.Files = maps.Clone(project.Files)
					copy.Project = &project
					next = &copy
				}
				delete(next.Project.Files, name)
			}
		}
		return next
	}
	s.restate(clean)
}

// restate puts change's answer in place of each state undo can restore; an
// answer that is the state itself leaves it.
func (s *mapInspectionEdits) restate(change func(*editorWorkspaceState) *editorWorkspaceState) {
	if w := change(s.workspace); w != s.workspace {
		s.workspace, s.workspaceImage = w, workspaceBytes(w)
	}
	var saved editorWorkspaceState
	decodeWorkspace(s.savedWorkspace, &saved)
	if w := change(&saved); w != &saved {
		s.savedWorkspace = workspaceBytes(w)
	}
	for _, steps := range [][]editorWorkspaceSnapshot{s.undoWorkspace, s.redoWorkspace} {
		for i := range steps {
			step := &steps[i]
			step.workspace, step.departed = change(step.workspace), change(step.departed)
			for j := range step.linked {
				link := &step.linked[j]
				link.workspace = change(link.workspace)
			}
		}
	}
}

// readHere reports that b is what the editor last read or wrote at path.
func (x *MapInspector) readHere(path string, b []byte) bool {
	_, key, ok := diskKey(path)
	sum, known := x.disk[key]
	return ok && known && sum == sha256.Sum256(b)
}

// keepLooseFile is keepDiskFiles for a map file outside the open mod that is
// about to take b. was is the file it has seen there, nil when it did not look.
func (x *MapInspector) keepLooseFile(path string, b []byte, baseline ...[]byte) (copies map[string]string, was *hostfile.State, drop func(), err error) {
	none := func() {}
	abs, key, ok := diskKey(path)
	if !ok || x.mod != nil && x.mod.pathIn(abs) != "" {
		return nil, nil, none, nil
	}
	prior, known := x.disk[key]
	if len(baseline) != 0 {
		prior, known = sha256.Sum256(baseline[0]), baseline[0] != nil
	} else if !known {
		return nil, nil, none, nil
	}
	name := filepath.Base(abs)
	// A loose save replaces its file even when this map still matches the
	// bytes the editor read on opening it.
	m := &editorMod{dir: filepath.Dir(abs), snapshot: map[string][sha256.Size]byte{}}
	if known {
		m.snapshot[namefold.ModTree(name)] = prior
	}
	copies, drop, err = m.keepDiskFiles(map[string][]byte{name: b}, false, "")
	sum, held := m.snapshot[namefold.ModTree(name)]
	return copies, &hostfile.State{Present: held, Sum: sum}, drop, err
}
