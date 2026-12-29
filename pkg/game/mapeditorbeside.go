package game

import (
	"bytes"
	"crypto/sha256"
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

var asideSuffix = namefold.Suffix{Join: "-", First: 2}

func asideStem(path string) string {
	return path + ".disk-" + time.Now().Format("20060102-150405")
}

// freeAside is a free name beside path for the version a save sets aside.
func freeAside(path string) string {
	return asideSuffix.Free(asideStem(path), func(name string) bool {
		_, err := os.Lstat(name)
		return err == nil
	})
}

func copyPagesAside(stem string, pages map[string][]byte, grants ...*runtimeProfileAccess) (string, error) {
	var err error
	aside := asideSuffix.Free(stem, func(name string) bool {
		err = os.Mkdir(name, 0o755)
		return hostfile.IsCollision(err)
	})
	if err != nil {
		return "", err
	}
	if err := writeProjectCopy(aside, pages, grants...); err != nil {
		_ = os.RemoveAll(aside)
		return "", err
	}
	return aside, nil
}

// keptBeside are the copies a save made of files beside the map that another
// program changed.
type keptBeside []keptFile

type keptFile struct {
	file   string
	copies map[string]string // each copy by the name of its file
	undo   func()
}

func (k *keptBeside) add(file string, copies map[string]string, undo func()) {
	*k = append(*k, keptFile{file, copies, undo})
}

func (k keptBeside) drop() {
	for _, kept := range k {
		kept.undo()
	}
}

// settleBeside tells each copy whose file the save wrote over, and removes one
// whose file still stands as it was.
func (s *mapInspectionEdits) settleBeside(k keptBeside) {
	for _, kept := range k {
		for name, copy := range kept.copies {
			if b, err := os.ReadFile(copy); err == nil && checkWritten(kept.file, b) == nil {
				kept.undo()
				continue
			}
			s.tellDisk(s.inspector.diskCopyNote(name, copy))
		}
	}
}

// keepLabels looks at the labels file beside the map at path before a save
// writes or removes it. A version this editor has not read is kept as a copy
// where the map has labels to write, and stays where it has none.
func (s *mapInspectionEdits) keepLabels(path string, c *mapCompanions, kept *keptBeside) error {
	x, file := s.inspector, mod.MapLabelFile(path)
	_, key, ok := diskKey(file)
	if !ok || c.labels != nil && len(c.labels) == 0 {
		return nil
	}
	sum, known := x.disk[key]
	was := hostfile.State{Present: known, Sum: sum}
	now, lookErr := hostfile.Look(file)
	if lookErr != nil {
		// The write or the removal names the file it cannot take.
		now = &was
	}
	c.labelsWas = now
	switch {
	case lookErr != nil && (known || c.labels != nil):
		return nil
	case lookErr == nil && (!now.Present || *now == was || c.labels != nil && *now == *hostfile.StateOf(c.labels)):
		return nil
	case c.labels == nil:
		c.labels, s.labelsUnread = []byte{}, true
		s.tellDisk(fmt.Sprintf(x.word("editor.save.labelsleft"), file))
		return nil
	}
	copies, _, undo, err := x.keepLooseFile(file, c.labels, nil)
	kept.add(file, copies, undo)
	return err
}

// textsSeen is the texts folder of the open map as a save, or the open, left
// it: the sum of each page, zero for one that could not be read. A page here is
// told already; whether the author has seen it is pageKnown's to say.
type textsSeen struct {
	folder string
	sums   map[string][sha256.Size]byte // by namefold.ModTree of the page
}

// textsOnDisk are the pages in a texts folder, nil for one that cannot be
// read. No folder is a nil map.
func textsOnDisk(folder string) map[string][]byte {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil
	}
	out := map[string][]byte{}
	take := func(prefix string, entries []os.DirEntry) {
		for _, e := range entries {
			if rel := prefix + e.Name(); !e.IsDir() && pageTreeName(rel) {
				b, _, err := mod.ReadInside(filepath.Dir(folder), filepath.Base(folder)+"/"+rel)
				if err != nil {
					b = nil
				} else if b == nil {
					b = []byte{}
				}
				out[rel] = b
			}
		}
	}
	take("", entries)
	for _, e := range entries {
		if e.IsDir() {
			inside, _ := os.ReadDir(filepath.Join(folder, e.Name()))
			take(e.Name()+"/", inside)
		}
	}
	return out
}

// textsFolder is the texts folder of the open map, empty for a map that is no
// file of its own.
func (s *mapInspectionEdits) textsFolder() string {
	file, ok := mapHostPath(ui.ParseMapSource(s.source), s.inspector.archives)
	if !ok {
		return ""
	}
	return mapTextFolder(file)
}

// seeTexts takes the texts folder of the map as it lies when the map opens.
func (s *mapInspectionEdits) seeTexts() {
	folder := s.textsFolder()
	if folder == "" {
		return
	}
	s.texts = textsSeen{folder, map[string][sha256.Size]byte{}}
	for rel, b := range textsOnDisk(folder) {
		var sum [sha256.Size]byte
		if b != nil {
			sum = sha256.Sum256(b)
		}
		s.texts.sums[namefold.ModTree(rel)] = sum
	}
}

// outsideTexts looks at the texts folder before a save writes. The answer,
// called with the file the save wrote, tells each page that only another
// program changed and that the save left or carried over, once for a version,
// and takes the folder as told. It does not take a page as seen.
func (s *mapInspectionEdits) outsideTexts() func(target string) {
	folder := s.textsFolder()
	before := textsOnDisk(folder)
	var saved editorWorkspaceState
	decodeWorkspace(s.savedWorkspace, &saved)
	known := s.pageKnown(folder, &saved)
	told := map[string]bool{}
	if s.texts.folder != "" && sameSaveName(s.texts.folder, folder) {
		mine := map[string][]byte{}
		if s.workspace != nil {
			mine = s.workspace.ownPages()
		}
		for rel, b := range before {
			was, there := s.texts.sums[namefold.ModTree(rel)]
			own, held := mine[path.Base(rel)]
			if b == nil || there && (was == [sha256.Size]byte{} || was == sha256.Sum256(b)) || known(rel, b) ||
				held && rel == s.inspector.pageLanguage()+"/"+path.Base(rel) && bytes.Equal(own, b) {
				continue
			}
			told[rel] = true
		}
	}
	return func(target string) {
		at := mapTextFolder(target)
		same := before != nil && sameSaveName(at, folder)
		seen := textsSeen{at, map[string][sha256.Size]byte{}}
		var names []string
		now := textsOnDisk(at)
		for _, rel := range slices.Sorted(maps.Keys(now)) {
			b, key := now[rel], namefold.ModTree(rel)
			was, read := before[rel]
			asBefore := read && was != nil && bytes.Equal(was, b)
			if b == nil || same && read && !asBefore && !known(rel, b) {
				// Changed under the save, or not to be read: for the next one.
				if sum, there := s.texts.sums[key]; there && same {
					seen.sums[key] = sum
				}
				continue
			}
			seen.sums[key] = sha256.Sum256(b)
			if told[rel] && asBefore {
				names = append(names, rel)
			}
		}
		s.texts = seen
		if len(names) == 0 {
			return
		}
		list := strings.Join(names[:min(len(names), 5)], ", ")
		if more := len(names) - 5; more > 0 {
			list += " " + fmt.Sprintf(s.inspector.word("editor.marks.more"), more)
		}
		s.tellDisk(fmt.Sprintf(s.inspector.word("editor.save.textstaken"), at, list))
	}
}

// pageKnown answers whether b, on the disk at rel in the texts folder, is a
// version of the page this map has read or written.
func (s *mapInspectionEdits) pageKnown(folder string, saved *editorWorkspaceState) func(rel string, b []byte) bool {
	own, lang := saved.ownPages(), s.inspector.pageLanguage()
	return func(rel string, b []byte) bool {
		if s.inspector.readHere(filepath.Join(folder, filepath.FromSlash(rel)), b) {
			return true
		}
		was, held := own[path.Base(rel)]
		return held && (rel == path.Base(rel) || rel == lang+"/"+path.Base(rel)) && bytes.Equal(was, b)
	}
}

// keepEarlierTexts answers what a save does with the texts folder that pages
// took the place of: it is removed, or, when it holds a page this map has not
// read, kept whole beside the new one and told.
func (s *mapInspectionEdits) keepEarlierTexts(folder string, pages map[string][]byte, saved *editorWorkspaceState) func(earlier string) {
	return func(earlier string) {
		known, foreign, held := s.pageKnown(folder, saved), false, map[string][]byte{}
		err := filepath.WalkDir(earlier, func(at string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(earlier, at)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			b, err := os.ReadFile(at)
			if err != nil {
				return err
			}
			held[rel] = b
			if page, written := pages[rel]; !(written && bytes.Equal(page, b)) && !known(rel, b) {
				foreign = true
			}
			return nil
		})
		// A page the save only carried over is still one nobody here has read.
		for rel, b := range pages {
			if was, there := held[rel]; !there || !bytes.Equal(was, b) {
				s.inspector.noteDisk(filepath.Join(folder, filepath.FromSlash(rel)), b)
			}
		}
		if err == nil && !foreign {
			_ = os.RemoveAll(earlier)
			return
		}
		aside := freeAside(folder)
		if moveTextsFolder(earlier, aside) != nil {
			aside = earlier
		}
		s.tellDisk(fmt.Sprintf(s.inspector.word("editor.save.textsdisk"), folder, aside))
	}
}

// writePagesOver writes pages one by one into folder. A version of a page this
// map has not read stays where the map holds no change of that page, and is
// kept in a folder beside this one otherwise.
func (s *mapInspectionEdits) writePagesOver(folder string, pages map[string][]byte, saved *editorWorkspaceState, grants ...*runtimeProfileAccess) error {
	x, known, own := s.inspector, s.pageKnown(folder, saved), saved.ownPages()
	// Pages the map's file held inside must reach the folder, changed or not.
	source := !s.savedInside && sameSaveFile(folder, mapTextFolder(s.source))
	foreign, snapshot := map[string][]byte{}, map[string][32]byte{}
	for _, rel := range slices.Sorted(maps.Keys(pages)) {
		disk, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(rel)))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		snapshot[namefold.ModTree(rel)] = hostfile.StateOf(disk).Sum
		b, name := pages[rel], path.Base(rel)
		if b != nil && bytes.Equal(disk, b) || known(rel, disk) {
			continue
		}
		if was, held := own[name]; source && held && b != nil && rel == x.pageLanguage()+"/"+name && bytes.Equal(was, b) {
			delete(pages, rel)
			continue
		}
		foreign[rel] = disk
	}
	aside := ""
	if len(foreign) != 0 {
		var err error
		aside, err = copyPagesAside(asideStem(folder), foreign, grants...)
		if err != nil {
			return err
		}
	}
	if err := writeProjectOver(folder, pages, snapshot, grants...); err != nil {
		if aside != "" {
			_ = os.RemoveAll(aside)
		}
		return err
	}
	for rel, b := range pages {
		if b != nil {
			x.noteDisk(filepath.Join(folder, filepath.FromSlash(rel)), b)
		}
	}
	if aside != "" {
		s.tellDisk(fmt.Sprintf(x.word("editor.save.textsdisk"), folder, aside))
	}
	return nil
}
