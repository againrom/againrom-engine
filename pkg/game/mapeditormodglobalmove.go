package game

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// globalMoveMap is a map file and its nodes that name the moved global.
type globalMoveMap struct {
	one   *mapReference
	nodes []globalNode
}

// RenumberModGlobal moves global from to number to: the page row, every
// map node naming it (the open map's in the editor, the others' drafts)
// and every hand-out naming it, as one undo step; dry changes nothing.
func (s *mapInspectionEdits) RenumberModGlobal(from, to int, dry bool) (_ ui.GlobalMove, _ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	var move ui.GlobalMove
	x := s.inspector
	if err := s.prepareWorkspace(); err != nil {
		return move, nil, err
	}
	if x.mod == nil || s.workspace.Project == nil {
		return move, nil, wordErr("editor.graph.readonly")
	}
	if err := s.modPageGate(); err != nil {
		return move, nil, err
	}
	if to < mod.FirstGlobal || to > mod.LastGlobal {
		return move, nil, wordErr("editor.globals.err.range", to, mod.FirstGlobal, mod.LastGlobal)
	}
	list := x.modGlobalList(s.workspace)
	at := slices.IndexFunc(list, func(g mod.Global) bool { return int(g.ID) == from })
	if at < 0 {
		return move, nil, wordErr("editor.globals.err.none", from)
	}
	if i := slices.IndexFunc(list, func(g mod.Global) bool { return int(g.ID) == to }); i >= 0 {
		return move, nil, wordErr("editor.globals.err.taken", to, list[i].Name)
	}
	refs := s.references(s.workspace).forChange()
	users := refs.globalUsers()
	if users.err != nil {
		return move, nil, users.err
	}
	if places := users.byID[int32(to)]; len(places) > 0 {
		return move, nil, wordErr("editor.globals.err.takenmap", to, strings.Join(places, "; "))
	}
	move.Name = list[at].Name
	var plans []globalMoveMap
	for _, one := range users.scripts {
		var nodes []globalNode
		for _, n := range globalNodes(one.model.Profile(), one.script) {
			if !n.Plain {
				key := "editor.globals.err.slotaction"
				if n.Condition {
					key = "editor.globals.err.slotcondition"
				}
				return move, nil, wordErr(key, one.rel, n.Index, n.Node, n.Slot)
			}
			if int(n.ID) == from {
				nodes = append(nodes, n)
			}
		}
		if len(nodes) == 0 {
			continue
		}
		if t := s.openMapAt(one.rel); !one.open && t != nil && t != s {
			return move, nil, wordErr("editor.globals.err.tab", one.rel, from)
		}
		plans = append(plans, globalMoveMap{one, nodes})
		move.Maps = append(move.Maps, ui.GlobalMoveMap{Map: one.rel, Nodes: len(nodes), Open: one.open})
	}
	var offers []town.OfferKey
	for _, r := range s.workspace.Project.Towns {
		if !r.Off && slices.ContainsFunc(r.Row.Globals(), func(c town.OfferCondition) bool {
			return (c.Global.Mod == "" || c.Global.Mod == x.mod.id) && int(c.Global.ID) == from
		}) {
			offers = append(offers, r.Key())
			move.Offers = append(move.Offers, fmt.Sprintf(x.word("editor.globals.use.offer"), mod.TownsFile, r.Table, r.Key()))
		}
	}
	talks, err := refs.movedTalkGlobal(from, to)
	if err != nil {
		return move, nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(talks)) {
		move.Offers = append(move.Offers, mod.ModDialogs+"/"+name+".toml")
	}
	if dry {
		return move, nil, nil
	}
	var closed []closedTextFile
	saved := *s
	saved.undoWorkspace = slices.Clone(s.undoWorkspace)
	steps := s.undoMark()
	for _, p := range plans {
		if p.one.open {
			if _, err := s.change(func(m *mapedit.Editor) (bool, error) { return s.moveGlobalNodes(m, p.nodes, to) }); err != nil {
				return move, nil, err
			}
		}
	}
	doc, err := s.editKind(func(k kindFiles) error {
		err := s.editGlobals(k.w, func(d *mod.GlobalData) error {
			i := slices.IndexFunc(d.Globals, func(g mod.Global) bool { return int(g.ID) == from })
			if i < 0 {
				return wordErr("editor.globals.err.none", from)
			}
			d.Globals[i].ID = int32(to)
			return nil
		})
		if err != nil {
			return err
		}
		for _, p := range plans {
			if p.one.open {
				continue
			}
			model := p.one.model.Clone()
			if _, err := s.moveGlobalNodes(model, p.nodes, to); err != nil {
				return fmt.Errorf("%s: %w", p.one.rel, err)
			}
			k.w.Project.Files[p.one.rel] = model.Bytes()
			before, _ := alm.WithoutTextsRecord(p.one.model.Bytes())
			after, _ := alm.WithoutTextsRecord(model.Bytes())
			closed = append(closed, closedTextFile{mapPath: p.one.rel, name: p.one.rel, changes: []closedTextChange{{before: before, after: after}}})
		}
		// The rows are rewritten in one pass: the draft's check reads the
		// mod's loaded globals, which still hold the old number.
		for i := range k.w.Project.Towns {
			rec := &k.w.Project.Towns[i]
			if !slices.Contains(offers, rec.Key()) || rec.Off {
				continue
			}
			rec.Row.When = slices.Clone(rec.Row.When)
			for j := range rec.Row.When {
				c := &rec.Row.When[j]
				if !c.Global.Set() || int(c.Global.ID) != from || c.Global.Mod != "" && c.Global.Mod != x.mod.id {
					continue
				}
				c.Global.ID = int32(to)
				name := "global"
				if c.Form == town.FormWhen {
					name = "when"
				}
				if rec.Fields != nil && !slices.ContainsFunc(rec.Fields, func(f mod.PatchField) bool { return f.Name == name }) {
					rec.Fields = append(slices.Clone(rec.Fields), mod.PatchField{Name: name})
				}
			}
		}
		if len(talks) > 0 {
			s.syncDialogueDrafts(k.w.Project, mod.ModDialogs, talks)
		}
		return nil
	})
	if err != nil {
		*s = saved
		return move, nil, err
	}
	s.joinUndo(steps, steps+1)
	s.undoWorkspace[len(s.undoWorkspace)-1].closedTexts = closed
	return move, doc, nil
}

// moveGlobalNodes writes to into each node's first slot through the Script
// panel's value field, as one edit of m.
func (s *mapInspectionEdits) moveGlobalNodes(m *mapedit.Editor, nodes []globalNode, to int) (bool, error) {
	mark, changed := m.Mark(), false
	for _, n := range nodes {
		kind, k := ui.KindAction, mapedit.KindAction
		if n.Condition {
			kind, k = ui.KindCondition, mapedit.KindCondition
		}
		c, err := s.setFieldOn(m, kind, k, n.Index, "value0", int64(to))
		if err != nil {
			return false, err
		}
		changed = changed || c
	}
	m.Squash(mark)
	return changed, nil
}
