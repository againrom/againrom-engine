package game

import (
	"fmt"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
)

type documentUsage struct {
	byID   map[[2]int32][]string
	unread []error
}

func (one *mapReference) documentRefs() map[uint32][2]int32 {
	if one.documents == nil {
		one.documents = map[uint32][2]int32{}
		for _, n := range one.script.Actions {
			switch n.Opcode {
			case scriptprofile.GiveFolderOp:
				one.documents[n.ID] = [2]int32{int32(n.Value[1]), 0}
			case scriptprofile.AddEntryOp:
				one.documents[n.ID] = [2]int32{int32(n.Value[0]), int32(n.Value[1])}
			}
		}
	}
	return one.documents
}

// documentUsers lists triggers, replies and starting gifts once per place.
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
	folders, unread := r.dialogueFolders()
	users.unread = unread
	for _, one := range r.levels() {
		if err := one.scriptError(); err != nil {
			users.unread = append(users.unread, unreadRef(one.rel, err))
			continue
		}
		at := one.rel
		if name := s.warnedMission(one.rel); name != "" {
			at = name + " (" + one.rel + ")"
		}
		refs := one.documentRefs()
		if len(refs) == 0 {
			continue
		}
		scriptNodeUsers(one.script, one.replyFiles(one.repliesIn(folders)), func(place scriptPlace, _ []uint32, acts []uint32) {
			for _, id := range acts {
				if key, ok := refs[id]; ok {
					add(key, one.useLabel(x, at, place))
				}
			}
		})
	}
	for _, m := range w.Project.data().Missions.Missions {
		for _, a := range m.Adjust {
			for _, g := range a.Documents {
				if register, entry, ok := mod.DocumentGift(g); ok {
					add([2]int32{register, entry}, fmt.Sprintf(x.word("editor.documents.use.start"), m.Key, a.Character+x.mainHeroSuffix(a.MainClass, a.MainSex)))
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
