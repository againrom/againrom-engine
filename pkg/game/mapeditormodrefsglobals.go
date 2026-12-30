package game

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
)

func (r *modRefs) dialogueFolders() (map[string][]*mod.Dialogue, []error) {
	dialogues, unread := r.dialogues(false)
	folders := map[string][]*mod.Dialogue{}
	for _, f := range dialogues {
		key := namefold.ModTree(path.Dir(f.rel))
		folders[key] = append(folders[key], f.dialogue)
	}
	return folders, unread
}

func (one *mapReference) repliesIn(folders map[string][]*mod.Dialogue) []*mod.Dialogue {
	return folders[namefold.ModTree(mod.MissionPlace{Map: one.rel}.Dialogs())]
}

func (one *mapReference) replyFiles(replies []*mod.Dialogue) map[string]*mod.Dialogue {
	held := map[string]*mod.Dialogue{}
	for _, d := range replies {
		name := d.File
		if !one.open {
			name = strings.TrimSuffix(name, ".toml")
		}
		held[name] = d
	}
	return held
}

func (one *mapReference) globalUses(replies []*mod.Dialogue) ([]globalUse, []globalNode) {
	if one.replies == nil || !slices.Equal(one.replies, replies) {
		one.globals, one.loose = scriptGlobalUses(one.model.Profile(), one.script, one.replyFiles(replies))
		one.replies = append([]*mod.Dialogue{}, replies...)
	}
	return one.globals, one.loose
}

func (one *mapReference) useLabel(x *MapInspector, at string, u scriptPlace) string {
	if u.Trigger >= 0 {
		return fmt.Sprintf(x.word("editor.globals.use.trigger"), at, one.script.Triggers[u.Trigger].Name)
	}
	return fmt.Sprintf(x.word("editor.globals.use.reply"), at, u.File, u.Node, u.Reply)
}

type globalUsage struct {
	byID    map[int32][]string
	scripts []*mapReference
	err     error
}

// globalUsers lists each place once per id and keeps the same maps for a move.
func (r *modRefs) globalUsers() globalUsage {
	s, w := r.s, r.w
	out := map[int32][]string{}
	scan := globalUsage{byID: out, scripts: r.levels()}
	x := s.inspector
	if x.mod == nil || w == nil || w.Project == nil {
		return scan
	}
	if err := r.townsError(); err != nil {
		scan.err = err
		return scan
	}
	d := w.Project
	folders, unread := r.dialogueFolders()
	if len(unread) != 0 {
		scan.err = unread[0]
		return scan
	}
	for _, one := range scan.scripts {
		err := one.scriptError()
		if err != nil {
			scan.err = wordErr("editor.globals.err.unread", one.rel, err)
			return scan
		}
		rel := one.rel
		at := rel
		if name := s.warnedMission(rel); name != "" {
			at = name + " (" + rel + ")"
		}
		uses, loose := one.globalUses(one.repliesIn(folders))
		for _, n := range loose {
			key := "editor.globals.use.action"
			if n.Condition {
				key = "editor.globals.use.condition"
			}
			if place := fmt.Sprintf(x.word(key), at, n.Index); !slices.Contains(out[n.ID], place) {
				out[n.ID] = append(out[n.ID], place)
			}
		}
		for _, u := range uses {
			place := one.useLabel(x, at, u.scriptPlace)
			if !slices.Contains(out[u.ID], place) {
				out[u.ID] = append(out[u.ID], place)
			}
		}
	}
	for _, r := range d.Towns {
		if r.Off {
			continue
		}
		place := fmt.Sprintf(x.word("editor.globals.use.offer"), mod.TownsFile, r.Table, r.Key())
		for _, c := range r.Row.Globals() {
			if g := c.Global; g.Mod == "" || g.Mod == x.mod.id {
				if !slices.Contains(out[g.ID], place) {
					out[g.ID] = append(out[g.ID], place)
				}
			}
		}
	}
	for _, file := range folders[mod.ModDialogs] {
		for _, n := range file.Nodes {
			for i, r := range n.Replies {
				place := fmt.Sprintf(x.word("editor.globals.use.reply"), mod.ModDialogs, file.File, n.ID, i+1)
				eachTalkGlobal(r, func(id *int32) {
					if !slices.Contains(out[*id], place) {
						out[*id] = append(out[*id], place)
					}
				})
			}
		}
	}
	return scan
}

// eachTalkGlobal visits the number of each global a town talk's reply reads
// or changes.
func eachTalkGlobal(r mod.DialogueReply, visit func(id *int32)) {
	for i := range r.When {
		if g := &r.When[i].Offer.Global; g.Set() {
			visit(&g.ID)
		}
	}
	for i := range r.Set {
		visit(&r.Set[i].ID)
	}
}

// movedTalkGlobal are the mod's own dialogue files that name global from in
// the draft w, rewritten to name to.
func (r *modRefs) movedTalkGlobal(from, to int) (map[string][]byte, error) {
	return r.changeTalks(func(_ string, r mod.DialogueReply) (moved bool, err error) {
		eachTalkGlobal(r, func(id *int32) {
			if int(*id) == from {
				*id, moved = int32(to), true
			}
		})
		return moved, nil
	})
}
