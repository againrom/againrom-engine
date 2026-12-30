package game

import (
	"bytes"
	"errors"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
)

// An index sees one draft. Only immutable answers about individual files
// survive a change of workspace, undo or tab.
type modRefs struct {
	s        *mapInspectionEdits
	w        *editorWorkspaceState
	view     draftView
	tree     mod.Tree
	treeErr  error
	verified map[string]*referenceFile
}

type referenceCache struct {
	townStamp fs.FileInfo
	townNames []string
	dir       string
	files     map[string]*referenceFile
	open      *mapReference
	names     []string
	mapRows   []mapDeclaration
	groups    [][]string
}

type mapDeclaration struct {
	key, rel, declared string
	number             int
	off                bool
}

func (r *modRefs) mapGroups() [][]string {
	cache := r.s.inspector.mod.refs
	d := r.w.Project
	declarations := make([]mapDeclaration, 0, len(d.Missions))
	for _, m := range d.Missions {
		declarations = append(declarations, mapDeclaration{m.RowID(), m.Map, m.DeclaredMap(), m.Number, m.Off})
	}
	if !slices.Equal(cache.names, r.view.names) || !slices.Equal(cache.mapRows, declarations) {
		list, _ := r.s.mapList(d)
		cache.names, cache.mapRows = r.view.names, declarations
		cache.groups = nil
		for _, e := range list {
			cache.groups = append(cache.groups, e.Files)
		}
	}
	return cache.groups
}

type referenceFile struct {
	art         []mod.TownArtFile
	artRead     bool
	artErr      error
	townsRead   bool
	townsErr    error
	rel         string
	data        []byte
	stamp       fs.FileInfo
	err         error
	dialogue    *mod.Dialogue
	dialogueErr error
	level       *mapReference
	speakers    map[int][]string
	speakerErr  error
	voices      []string
	marks       []uint32
	roster      *mod.SpeakerData
	rosterErr   error
	named       map[int]bool
	missionErr  error
	rows        []mod.RowReference
	rowErr      error
	rowsRead    bool
}

func (s *mapInspectionEdits) references(w *editorWorkspaceState) *modRefs {
	r := &modRefs{s: s, w: w}
	if w == nil || w.Project == nil {
		return r
	}
	var names []string
	if m := s.inspector.mod; m != nil {
		names = m.files
		r.tree, r.treeErr = mod.OpenTree(m.dir)
		if m.refs == nil || m.refs.dir != m.dir {
			m.refs = &referenceCache{dir: m.dir, files: map[string]*referenceFile{}}
		}
	}
	r.view = projectView(names, w.Project.Files)
	return r
}

// Before a destructive action also compare bytes. A file can be locked
// or replaced with another of the same size and timestamp.
func (r *modRefs) forChange() *modRefs {
	if r.verified == nil {
		r.verified = map[string]*referenceFile{}
	}
	return r
}

// A map import holds the exact bytes Add maps takes, including large maps.
// The other mod has no open workspace or shared cache.
func copyReferences(tree mod.Tree, names []string) *modRefs {
	return (&modRefs{tree: tree, view: projectView(names, nil)}).forChange()
}

// An absent optional file differs from a listed file that failed to read.
func (r *modRefs) optionalFile(rel string) *referenceFile {
	if b, held := r.view.Draft(rel); held && b == nil {
		return nil
	}
	listed := namesFile(rel, r.view.names...)
	if !listed && r.s == nil {
		return nil
	}
	f := r.file(rel)
	if !listed && errors.Is(f.err, fs.ErrNotExist) {
		return nil
	}
	return f
}

func (r *modRefs) file(rel string) *referenceFile {
	if r.s == nil {
		if f := r.verified[rel]; f != nil {
			return f
		}
		b, err := r.tree.ReadFile(rel)
		f := &referenceFile{rel: rel, data: b, err: err}
		r.verified[rel] = f
		return f
	}
	b, held := r.view.Draft(rel)
	return r.read(rel, b, held)
}

func (r *modRefs) read(rel string, b []byte, held bool) *referenceFile {
	m := r.s.inspector.mod
	if m == nil || m.refs == nil {
		return &referenceFile{rel: rel, data: b}
	}
	prev := m.refs.files[rel]
	var st fs.FileInfo
	if !held {
		if checked := r.verified[rel]; checked != nil {
			return checked
		}
		err := r.treeErr
		if err == nil {
			st, err = r.tree.Stat(rel)
		}
		if err != nil {
			delete(m.refs.files, rel)
			return &referenceFile{rel: rel, err: err}
		}
		same := prev != nil && prev.stamp != nil && prev.stamp.Size() == st.Size() && prev.stamp.ModTime().Equal(st.ModTime()) && prev.stamp.Mode() == st.Mode()
		if same && r.verified == nil {
			return prev
		}
		b, _, err = r.tree.ReadInside(rel)
		if err != nil {
			delete(m.refs.files, rel)
			return &referenceFile{rel: rel, err: err}
		}
		if same && bytes.Equal(prev.data, b) {
			r.verified[rel] = prev
			return prev
		}
	} else if prev != nil && prev.stamp == nil && bytes.Equal(prev.data, b) {
		return prev
	} else {
		b = bytes.Clone(b)
	}
	f := &referenceFile{rel: rel, data: b, stamp: st}
	m.refs.files[rel] = f
	if !held && r.verified != nil {
		r.verified[rel] = f
	}
	return f
}

func unreadRef(rel string, err error) error {
	if err == nil {
		return nil
	}
	return wordErr("editor.refs.unread", rel, err)
}

type mapReference struct {
	rel       string
	group     int
	open      bool
	model     *mapedit.Editor
	level     *alm.Map
	err       error
	script    alm.Script
	scriptErr error
	globals   []globalUse
	loose     []globalNode
	replies   []*mod.Dialogue
	indexed   bool
	documents map[uint32][2]int32
}

func (f *referenceFile) closedMap(x *MapInspector) *mapReference {
	if f.level == nil {
		one := &mapReference{rel: f.rel, err: f.err}
		if one.err == nil {
			one.model, one.err = x.openModel(f.data)
			if one.err != nil && len(f.data) < alm.FileHeaderSize {
				one.err = wordCause(one.err, "editor.refs.shortmap", len(f.data))
			}
		}
		if one.err == nil {
			one.level, one.err = one.model.View()
		}
		f.level = one
	}
	return f.level
}

func (s *mapInspectionEdits) openReference(rel string, model *mapedit.Editor) *mapReference {
	level, err := model.View()
	var cache *referenceCache
	if s.inspector != nil && s.inspector.mod != nil {
		cache = s.inspector.mod.refs
	}
	if cache != nil {
		if one := cache.open; err == nil && one != nil && one.level == level && one.rel == rel && one.model == model {
			return one
		}
	}
	one := &mapReference{rel: rel, open: true, model: model, level: level, err: err}
	if cache != nil {
		cache.open = one
	}
	return one
}

func (one *mapReference) indexScript() {
	if !one.indexed && one.err == nil {
		one.script, one.scriptErr = one.level.Script()
		one.indexed = true
	}
}

func (r *modRefs) levels() []*mapReference {
	if r.w == nil || r.w.Project == nil || r.s.inspector.mod == nil {
		return nil
	}
	own := namefold.ModTree(r.s.ownMap())
	list := r.mapGroups()
	var out []*mapReference
	for i, files := range list {
		for _, rel := range files {
			open := own != "" && namefold.ModTree(rel) == own && r.s.model != nil
			var one *mapReference
			if open {
				one = r.s.openReference(rel, r.s.model)
			} else {
				one = r.file(rel).closedMap(r.s.inspector)
			}
			one.group = i
			one.indexScript()
			out = append(out, one)
		}
	}
	return out
}

func (one *mapReference) scriptError() error {
	if one.err != nil {
		return one.err
	}
	return one.scriptErr
}

func (f *referenceFile) parseDialogue() (*mod.Dialogue, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.dialogue == nil {
		d, err := mod.ParseDialogue(path.Base(f.rel), f.data)
		f.dialogue, f.dialogueErr = &d, err
	}
	return f.dialogue, f.dialogueErr
}

// Town talks can be added on disk without opening another map.
func (r *modRefs) dialogueNames() ([]string, error) {
	m := r.s.inspector.mod
	if m == nil || m.dir == "" {
		return r.view.names, nil
	}
	if r.treeErr != nil {
		return nil, unreadRef(mod.ModDialogs, r.treeErr)
	}
	stamp, err := r.tree.Stat(mod.ModDialogs)
	if errors.Is(err, fs.ErrNotExist) {
		m.refs.townStamp = nil
		return r.view.names, nil
	}
	if err != nil {
		return nil, unreadRef(mod.ModDialogs, err)
	}
	if old := m.refs.townStamp; old == nil || !old.ModTime().Equal(stamp.ModTime()) || r.verified != nil {
		entries, err := r.tree.ReadDir(mod.ModDialogs)
		if err != nil {
			return nil, unreadRef(mod.ModDialogs, err)
		}
		m.refs.townNames = nil
		for _, e := range entries {
			if !e.IsDir() {
				m.refs.townNames = append(m.refs.townNames, mod.ModDialogs+"/"+e.Name())
			}
		}
		m.refs.townStamp = stamp
	}
	names := slices.Clip(r.view.names)
	known := map[string]bool{}
	for _, rel := range names {
		known[namefold.ModTree(rel)] = true
	}
	for _, rel := range m.refs.townNames {
		if _, draft := r.view.Draft(rel); !draft && !known[namefold.ModTree(rel)] {
			names = append(names, rel)
		}
	}
	return names, nil
}

func (r *modRefs) dialogues(townOnly bool) ([]*referenceFile, []error) {
	var unread []error
	files := map[string]*referenceFile{}
	own := r.s.ownMap()
	if own == "" {
		own = r.w.Project.ownMap()
	}
	folder := mod.MissionPlace{Map: own}.Dialogs()
	add := func(rel string, data []byte, held bool) {
		key := namefold.ModTree(rel)
		if held && data == nil {
			delete(files, key)
			return
		}
		files[key] = r.read(rel, data, held)
	}
	names, err := r.dialogueNames()
	if err != nil {
		unread = append(unread, err)
		names = r.view.names
	}
	for _, rel := range names {
		low := namefold.ModTree(rel)
		if path.Dir(low) != mod.ModDialogs && (townOnly || !mod.IsDialogueFile(low)) {
			continue
		}
		if _, ok := mod.DialogueName(path.Base(rel)); !ok {
			continue
		}
		if !townOnly && namefold.ModTree(folder) == path.Dir(low) {
			if _, set := r.w.Dialogues[strings.TrimSuffix(path.Base(rel), ".toml")]; set {
				continue
			}
		}
		b, held := r.view.Draft(rel)
		add(rel, b, held)
	}
	if !townOnly {
		for name, b := range r.w.Dialogues {
			add(path.Join(folder, name+".toml"), b, true)
		}
	}
	out := make([]*referenceFile, 0, len(files))
	for _, key := range slices.Sorted(maps.Keys(files)) {
		f := files[key]
		if _, err := f.parseDialogue(); err != nil {
			unread = append(unread, unreadRef(f.rel, err))
			continue
		}
		out = append(out, f)
	}
	return out, unread
}

// Reply edits must leave the parsed file intact even on refusal or preview.
func (r *modRefs) changeTalks(change func(file string, reply mod.DialogueReply) (bool, error)) (map[string][]byte, error) {
	files, unread := r.dialogues(true)
	if len(unread) != 0 {
		return nil, unread[0]
	}
	out := map[string][]byte{}
	for _, f := range files {
		d := *f.dialogue
		d.Nodes = slices.Clone(d.Nodes)
		moved := false
		for i := range d.Nodes {
			n := &d.Nodes[i]
			n.Replies = slices.Clone(n.Replies)
			for j := range n.Replies {
				reply := &n.Replies[j]
				reply.When = slices.Clone(reply.When)
				reply.Set = slices.Clone(reply.Set)
				changed, err := change(d.File, *reply)
				if err != nil {
					return nil, err
				}
				moved = moved || changed
			}
		}
		if moved {
			name := strings.TrimSuffix(d.File, ".toml")
			var err error
			if out[name], err = mod.WriteDialogue(d, f.data); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func (r *modRefs) townsError() error {
	d := r.w.Project
	if len(d.TownsSource) == 0 || len(d.TownsOriginal)+len(d.TownRecordsOriginal) > 0 {
		return nil
	}
	f := r.read(mod.TownsFile, d.TownsSource, true)
	if !f.townsRead {
		_, _, f.townsErr = mod.ParseTowns("", mod.TownsFile, f.data)
		f.townsRead = true
	}
	return unreadRef(mod.TownsFile, f.townsErr)
}
