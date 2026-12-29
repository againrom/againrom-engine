package game

import (
	"fmt"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
)

type documentReference struct {
	id      [2]int32
	trigger string
}
type documentUsage struct {
	byID   map[[2]int32][]string
	unread []error
}

func (one *mapReference) documentRefs() []documentReference {
	if one.documents != nil {
		return one.documents
	}
	one.documents = []documentReference{}
	for _, t := range one.script.Triggers {
		for _, id := range t.Acts {
			i := slices.IndexFunc(one.script.Actions, func(n alm.ScriptNode) bool { return n.ID == id })
			if i < 0 {
				continue
			}
			n := one.script.Actions[i]
			var key [2]int32
			switch n.Opcode {
			case scriptprofile.GiveFolderOp:
				key = [2]int32{int32(n.Value[1]), 0}
			case scriptprofile.AddEntryOp:
				key = [2]int32{int32(n.Value[0]), int32(n.Value[1])}
			default:
				continue
			}
			one.documents = append(one.documents, documentReference{key, t.Name})
		}
	}
	return one.documents
}

// documentUsers is where the open project gives each register's folder
// (entry 0) and adds each entry: the triggers of the mod's maps and the
// mission rows whose adjust gives them at the start. A place is named once.
func (r *modRefs) documentUsers() documentUsage {
	s, w := r.s, r.w
	out := map[[2]int32][]string{}
	users := documentUsage{byID: out}
	x := s.inspector
	if x.mod == nil || w == nil || w.Project == nil {
		return users
	}
	add := func(at [2]int32, place string) {
		if !slices.Contains(out[at], place) {
			out[at] = append(out[at], place)
		}
	}
	for _, one := range r.levels() {
		if err := one.scriptError(); err != nil {
			users.unread = append(users.unread, unreadRef(one.rel, err))
			continue
		}
		at := one.rel
		if name := s.warnedMission(one.rel); name != "" {
			at = name + " (" + one.rel + ")"
		}
		for _, ref := range one.documentRefs() {
			add(ref.id, fmt.Sprintf(x.word("editor.globals.use.trigger"), at, ref.trigger))
		}
	}
	for _, m := range w.Project.data().Missions.Missions {
		for _, a := range m.Adjust {
			for _, g := range a.Documents {
				if register, entry, ok := mod.DocumentGift(g); ok {
					add([2]int32{register, entry}, fmt.Sprintf(x.word("editor.documents.use.start"), m.Key, a.Character))
				}
			}
		}
	}
	return users
}

func (r *modRefs) placements(holds func(*alm.Map) bool) (used []string, unread []error) {
	last := -1
	for _, one := range r.levels() {
		if one.err != nil {
			unread = append(unread, unreadRef(one.rel, one.err))
			continue
		}
		if last != one.group && holds(one.level) {
			used = append(used, one.rel)
			last = one.group
		}
	}
	return
}
