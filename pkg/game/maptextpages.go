package game

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"againrom/pkg/hostfile"
	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// exportPageTree is the page tree of the open map: the pages recorded in
// folder, those of its place in the open mod, of the folder beside its file and
// of the file itself, under the pages the editor holds.
func (s *mapInspectionEdits) exportPageTree(folder string, recorded []string) (map[string][]byte, error) {
	files := map[string][]byte{}
	// The record names the pages of every map of the mod. This map's lie under
	// the old test play root or beside the map own; a recorded file that is
	// gone from the disk has no page to give.
	readRecorded := func(dir, own string, names []string) error {
		roots := []string{testPlayTexts + "/", mod.MissionPlace{Map: own}.Pages("") + "/"}
		for _, name := range names {
			i := slices.IndexFunc(roots, func(root string) bool { return strings.HasPrefix(name, root) })
			if i < 0 {
				continue
			}
			rel := strings.TrimPrefix(name, roots[i])
			if !pageTreeName(rel) {
				continue
			}
			if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(name))); errors.Is(err, os.ErrNotExist) {
				continue
			}
			b, _, err := mod.ReadInside(dir, name)
			if err != nil {
				return err
			}
			files[rel] = b
		}
		return nil
	}
	if err := readRecorded(folder, s.place().Map, recorded); err != nil {
		return nil, err
	}
	x := s.inspector
	if x.mod != nil {
		if entry, ok := x.mod.entryFor(s.source); ok {
			if x.mod.owned {
				names, err := missionPackageOwnership(x.mod.dir, editorPackageRecord, nil)
				if err != nil {
					return nil, err
				}
				if err := readRecorded(x.mod.dir, entry.Map, names); err != nil {
					return nil, err
				}
			} else if entry.Texts != "" {
				root := entry.Texts
				if tail := filepath.Base(root); locale.Known(tail) {
					root = filepath.ToSlash(filepath.Dir(root))
				}
				if err := readPageTree(x.mod.dir, root, files, false, x.pageLanguage()); err != nil {
					return nil, err
				}
			}
		}
	}
	if source, ok := mapHostPath(ui.ParseMapSource(s.source), x.archives); ok {
		// Outside a mod the save swaps the folder whole, so a file it cannot
		// carry is named; in a mod, and with the pages inside the map, that file
		// stays where it is.
		_, inMod := modFolderOf(source)
		if err := readPageTree(filepath.Dir(source), filepath.Base(mapTextFolder(source)), files, !inMod && !s.TextsInside(), x.pageLanguage()); err != nil {
			return nil, err
		}
	}
	// The pages the map's own file holds inside come before its folder's, as
	// mod.Mission.ReadTexts reads them.
	inside, _, fromDraft, err := s.sourceTexts()
	if err != nil {
		return nil, err
	}
	maps.Copy(files, inside)
	maps.Copy(files, s.workspace.RecordPages)
	var saved editorWorkspaceState
	_ = json.Unmarshal(s.savedWorkspace, &saved)
	lang := x.pageLanguage()
	otherLang := locale.Other(lang)
	for name, b := range s.workspace.ownPages() {
		_, drafted := inside[lang+"/"+name]
		_, localized := files[lang+"/"+name]
		_, common := files[name]
		// An unchanged page from the other language's folder stays there.
		other, fromOther := files[otherLang+"/"+name]
		fromOther = fromOther && bytes.Equal(other, b)
		if before, exists := saved.Pages[name]; fromDraft && drafted || !exists || !bytes.Equal(before, b) || (!localized && !common && !fromOther) {
			files[lang+"/"+name] = bytes.Clone(b)
		}
	}
	s.removedPages(&saved, func(local string, was []byte) {
		if _, drafted := inside[local]; fromDraft && drafted || bytes.Equal(files[local], was) {
			delete(files, local)
		}
	})
	// A names page undone since the last save stays as an empty file, so the
	// one on disk loses its lines.
	for _, row := range placedNameRows {
		_, was := saved.Pages[row.page]
		if _, held := s.workspace.Pages[row.page]; was && !held {
			files[lang+"/"+row.page] = []byte{}
		}
	}
	for name, b := range files {
		if !pageTreeName(name) || len(b) > mod.MaxFileBytes {
			return nil, fmt.Errorf(words.For(lang).Text("editor.pages.invalid"), name)
		}
	}
	return files, nil
}

func (s *mapInspectionEdits) removedPages(saved *editorWorkspaceState, remove func(string, []byte)) {
	for name, was := range saved.ownPages() {
		if _, held := s.workspace.Pages[name]; !held && !placedNamePage(name) && missionPageName(name) {
			remove(s.inspector.pageLanguage()+"/"+name, was)
		}
	}
}

func pageTreeName(name string) bool {
	parts := strings.Split(name, "/")
	return (len(parts) == 1 || len(parts) == 2 && editorOrdinaryFilename(parts[0])) && missionPageName(parts[len(parts)-1]) && editorOrdinaryFilename(parts[len(parts)-1])
}

func readPageTree(dir, root string, files map[string][]byte, strict bool, lang string) error {
	read := func(relative, prefix string) ([]os.DirEntry, error) {
		entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(relative)))
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		entries = slices.DeleteFunc(entries, func(e os.DirEntry) bool { return mod.Kept(relative+"/"+e.Name(), e.IsDir()) })
		count := 0
		for _, e := range entries {
			if e.IsDir() {
				if strict && (prefix != "" || !locale.Known(e.Name())) {
					return nil, fmt.Errorf(words.For(lang).Text("editor.pages.invalid"), filepath.Join(dir, filepath.FromSlash(relative), e.Name()))
				}
				continue
			}
			name := prefix + e.Name()
			if !pageTreeName(name) {
				if !strict {
					continue
				}
				return nil, fmt.Errorf(words.For(lang).Text("editor.pages.invalid"), filepath.Join(dir, filepath.FromSlash(relative), e.Name()))
			}
			count++
			if count > mod.MaxMissionTexts {
				return nil, fmt.Errorf(words.For(lang).Text("editor.err.pages.many"), relative, mod.MaxMissionTexts)
			}
			b, _, err := mod.ReadInside(dir, relative+"/"+e.Name())
			if err != nil {
				return nil, err
			}
			files[name] = b
		}
		return entries, nil
	}
	entries, err := read(root, "")
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() && editorOrdinaryFilename(e.Name()) {
			if _, err := read(root+"/"+e.Name(), e.Name()+"/"); err != nil {
				return err
			}
		}
	}
	return nil
}

func (x *MapInspector) pageLanguage() string {
	if x.archives == nil {
		return locale.Fallback
	}
	return words.Language(x.archives.Base.Profile.Language)
}

func mapTextFolder(path string) string { return mod.MissionPlace{Map: path}.Pages("") }

// editorPages is the pages the editor shows for the map at source: the
// install's pages of its mission, then the mod entry's, then the map's own
// folder, resolved by mod.ResolvePages. keep is mod.Mission.ReadTexts' own.
func (x *MapInspector) editorPages(source string, keep ...func(string) bool) *mod.MissionPages {
	return (&mapInspectionEdits{inspector: x, source: source}).editorPages(keep...)
}

func (s *mapInspectionEdits) editorPages(keep ...func(string) bool) *mod.MissionPages {
	x, source, draft := s.inspector, s.source, s.textMapDraft()
	p := &mod.MissionPages{ID: filepath.Base(source)}
	lang := x.pageLanguage()
	var layers []mod.PageLayer
	n := sourceMission(source)
	if x.mod != nil {
		if entry, ok := x.mod.entryFor(source); ok {
			p.ID, p.Entry = x.mod.id, entry
			if entry.Kind == mod.MissionReplace {
				n = entry.Number
			}
		}
	}
	if n > 0 {
		if p.Entry.Kind == "" {
			p.Entry = mod.Mission{Kind: mod.MissionReplace, Number: n}
		}
		if x.archives != nil && x.archives.Containers != nil {
			files, err := x.installKeep.pages(x.archives.Containers, n)
			if err != nil {
				p.Err = err
				p.Pages = mod.ResolvePages(missionPageName)
				return p
			}
			layers = append(layers, mod.PageLayer{Source: mod.PageInstall, Lang: lang, Files: files})
		}
	}
	if x.mod != nil {
		if entry, ok := x.mod.entryFor(source); ok {
			p.ID, p.Entry = x.mod.id, entry
			if draft != nil {
				entry.MapBytes = draft
			}
			layer, err := entry.ReadPageLayer(mod.PageMod, x.mod.dir, lang, keep...)
			if err != nil {
				p.Err = err
				p.Pages = mod.ResolvePages(missionPageName, layers...)
				return p
			}
			layers = append(layers, layer)
		}
	}
	if path, ok := mapHostPath(ui.ParseMapSource(source), x.archives); ok {
		layer, err := mod.Mission{Map: filepath.Base(path), MapBytes: draft}.ReadPageLayer(mod.PageMap, filepath.Dir(path), lang, keep...)
		if err != nil {
			p.Err = err
			p.Pages = mod.ResolvePages(missionPageName, layers...)
			return p
		}
		layers = append(layers, layer)
	}
	p.Pages = mod.ResolvePages(missionPageName, layers...)
	if len(p.Pages) > 0 && p.Entry.Map == "" {
		p.Entry.Map = missionPlace(source, false).Map
	}
	return p
}

// mapLabelsFile is the labels file: one entry per kept variable, in register
// order.
type mapLabelsFile struct {
	Variables []mapLabelEntry `json:"variables"`
}

// mapLabelEntry is a variable's cell and name, and its number where that is
// not the cell.
type mapLabelEntry struct {
	Register uint32  `json:"register"`
	Number   *uint32 `json:"number,omitempty"`
	Label    string  `json:"label,omitempty"`
}

const (
	maxLabelFileBytes = 1 << 20
	maxLabelRunes     = 64
)

// labelAllowed says whether text can be a variable label: 1 to maxLabelRunes
// characters of UTF-8 with no control character and not only spaces.
func labelAllowed(text string) bool {
	if !utf8.ValidString(text) || strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > maxLabelRunes {
		return false
	}
	return !strings.ContainsFunc(text, unicode.IsControl)
}

// mapLabels reads the labels file beside the map source names. No file is no
// labels; a file that is not a labels file is an error and no labels.
func (x *MapInspector) mapLabels(source string) (mapVariables, error) {
	path, ok := mapHostPath(ui.ParseMapSource(source), x.archives)
	if !ok {
		return nil, nil
	}
	name := mod.MapLabelFile(path)
	fi, err := os.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !hostfile.IsFile(fi) || fi.Size() > maxLabelFileBytes {
		return nil, wordErr("editor.err.labels.file", name, maxLabelFileBytes)
	}
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	labels, err := decodeMapLabels(name, b)
	if err == nil {
		x.noteDisk(name, b)
	}
	return labels, err
}

// decodeMapLabels reads the labels file name holding b.
func decodeMapLabels(name string, b []byte) (mapVariables, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var f mapLabelsFile
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, wordErr("editor.err.labels.trailing", name)
	}
	out, cells := mapVariables{}, map[uint32]bool{}
	for _, v := range f.Variables {
		number := v.Register
		if v.Number != nil {
			number = *v.Number
		}
		// The bound is the extended array's; openVariables fits the cells to
		// the map's form.
		if _, twice := out[number]; twice || cells[v.Register] || number > math.MaxInt32 || v.Register >= scriptprofile.ExtendedVariables || v.Label != "" && !labelAllowed(v.Label) {
			return nil, wordErr("editor.err.labels.register", name, v.Register)
		}
		out[number], cells[v.Register] = mapVariable{Cell: v.Register, Label: v.Label}, true
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// encodeMapLabels is the labels file of variables; nil when there are none.
func encodeMapLabels(variables mapVariables) []byte {
	if len(variables) == 0 {
		return nil
	}
	var f mapLabelsFile
	for n, v := range variables {
		entry := mapLabelEntry{Register: v.Cell, Label: v.Label}
		if n != v.Cell {
			entry.Number = &n
		}
		f.Variables = append(f.Variables, entry)
	}
	slices.SortFunc(f.Variables, func(a, b mapLabelEntry) int { return cmp.Compare(a.Register, b.Register) })
	b, _ := json.MarshalIndent(f, "", "  ")
	return append(b, '\n')
}

// labelsUnwritten is a save whose map is written and whose labels file is
// not.
type labelsUnwritten struct{ err error }

func (e labelsUnwritten) Error() string { return e.err.Error() }
func (e labelsUnwritten) Unwrap() error { return e.err }
