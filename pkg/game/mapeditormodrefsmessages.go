package game

import (
	"cmp"
	"path"
	"slices"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

// The pages window shows only actions on the map being edited.
func (s *mapInspectionEdits) messageMap() *mapReference {
	model := s.model
	if s.batch != nil {
		model = s.batch
	}
	if model == nil {
		return nil
	}
	rel := cmp.Or(s.ownMap(), s.source)
	if rel == "" && s.inspector != nil {
		rel = s.inspector.word("editor.newmap.name")
	}
	return s.openReference(rel, model)
}

func (one *mapReference) eachMessage(visit func(index int, page uint32)) error {
	if one == nil {
		return nil
	}
	one.indexScript()
	if err := one.scriptError(); err != nil {
		return unreadRef(one.rel, err)
	}
	for i, n := range one.script.Actions {
		if scriptprofile.ShowsText(false, n.Opcode, n.Type, 0) {
			visit(i, n.Value[0])
		}
	}
	return nil
}

func (r *modRefs) messageNumbers(owner ...ui.InspectionMessageOwner) (map[uint32]bool, []error) {
	var unread []error
	taken := map[uint32]bool{}
	replace := -1
	if len(owner) != 0 {
		o := owner[0]
		if o.Trigger != nil {
			for i, a := range o.Trigger.Actions {
				if i != o.Action && !a.Keep && scriptprofile.ShowsText(false, a.Opcode, a.Types, 0) {
					taken[a.Values[0]] = true
				}
			}
		} else if o.Kind == ui.KindAction {
			replace = o.Index
		}
	}
	if err := r.s.messageMap().eachMessage(func(i int, page uint32) {
		if i != replace {
			taken[page] = true
		}
	}); err != nil {
		unread = append(unread, err)
	}
	if r.w.Project != nil {
		unread = append(unread, r.sharedMessages(taken)...)
	}
	return taken, unread
}

// Check the page destination before opening any other map.
func (r *modRefs) sharedMessages(taken map[uint32]bool) []error {
	var unread []error
	d := r.w.Project
	x := r.s.inspector
	own, _, err := d.current(r.w.Package, x.word)
	if err != nil || own.Off {
		return nil
	}
	lang, st := x.pageLanguage(), r.s.row().messages
	folder := draftPageFolder(own, lang)
	if !r.w.hasSections() {
		// A page drafted by another tab may not yet be in the open list.
		for _, rel := range r.view.names {
			if namesFile(path.Dir(rel), path.Clean(folder)) {
				if n, ok := st.number(namefold.ModTree(path.Base(rel))); ok {
					taken[n] = true
				}
			}
		}
	}
	list, _ := r.s.mapList(d)
	for _, e := range list {
		files := e.Files
		if len(files) == 0 {
			files = []string{e.File(lang)}
		}
		rows := e.Rows
		if len(rows) == 0 && (e.ByName || !r.w.hasSections()) {
			rows = []mod.Mission{{Number: e.Number}}
		}
		for _, rel := range files {
			if namesFile(rel, own.Map) {
				continue
			}
			if !slices.ContainsFunc(rows, func(m mod.Mission) bool {
				if r.w.hasSections() {
					return r.w.sharesSections(st, m.Number)
				}
				m.Map = rel
				return m.ReadsPageFolder(folder, lang)
			}) {
				continue
			}
			var one *mapReference
			if _, drafted := r.view.Draft(rel); !drafted {
				if tab := r.s.openMapAt(rel); tab != nil && tab != r.s {
					one = tab.messageMap()
				}
			}
			if one == nil {
				one = r.file(rel).closedMap(x)
			}
			if err := one.eachMessage(func(_ int, page uint32) { taken[page] = true }); err != nil {
				unread = append(unread, err)
			}
		}
	}
	return unread
}
