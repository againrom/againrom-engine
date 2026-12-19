package game

import (
	"fmt"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

// modMapGlobals is what the global rule reads of a mod's mission: the mod,
// the ids it declares and the mission's dialogue files, whose replies name
// script nodes too.
type modMapGlobals struct {
	mod       string
	declared  mod.GlobalData
	dialogues map[string][]byte
}

// modMapGlobals is the global rule's view of mission m: the draft of w for the
// open mod, else the table's; nil when neither can say.
func (x *MapInspector) modMapGlobals(m mod.Mission, w *editorWorkspaceState) *modMapGlobals {
	if x == nil || m.Mod == "" {
		return nil
	}
	if w != nil && x.mod != nil && x.mod.id == m.Mod {
		return &modMapGlobals{mod: m.Mod, declared: mod.GlobalData{Globals: x.modGlobalList(w)}, dialogues: m.DialogueFiles}
	}
	if x.table == nil || !slices.ContainsFunc(x.table.Mods.Set.Mods, func(e mod.SetEntry) bool { return e.ID == m.Mod }) {
		return nil
	}
	return &modMapGlobals{mod: m.Mod, declared: x.table.Mods.Globals, dialogues: m.DialogueFiles}
}

// globalUse is one place a script names a global: a trigger (Trigger >= 0)
// or reply Reply of node Node in dialogue file File.
type globalUse struct {
	ID      int32
	Trigger int
	File    string
	Node    int
	Reply   int
}

// globalNode is a node that names a global by its first slot; Plain when
// that slot is a plain number (int, constant, X or Y), which the script
// loader binds as an argument and the runtime reads as the id. A slot of
// another type is bound as a reference, so the id it names is not known;
// Slot is that slot's type.
type globalNode struct {
	Condition bool
	Index     int
	ID        int32
	Node      uint32
	Plain     bool
	Slot      uint32
}

// globalNodes is every node of the script that names a global.
func globalNodes(p scriptprofile.Profile, script alm.Script) []globalNode {
	var out []globalNode
	for _, side := range []struct {
		condition bool
		nodes     []alm.ScriptNode
	}{{true, script.Conditions}, {false, script.Actions}} {
		for i, n := range side.nodes {
			if scriptprofile.AddressesGlobal(side.condition, n.Opcode) {
				t := scriptprofile.SlotTypes(p, side.condition, n.Opcode, n.Type)[0]
				plain := t == mapload.ScriptInt || t == mapload.ScriptConst || t == mapload.ScriptX || t == mapload.ScriptY
				out = append(out, globalNode{Condition: side.condition, Index: i, ID: int32(n.Value[0]), Node: n.ID, Plain: plain, Slot: t})
			}
		}
	}
	return out
}

// scriptGlobalUses is every global the script's triggers and the dialogues'
// replies name, each place once per global, and the global nodes none of
// them names. It is the one reader of what names a global: the map check,
// the Globals page's users and renumber ask it (globalNodes).
func scriptGlobalUses(p scriptprofile.Profile, script alm.Script, dialogues map[string][]byte) (uses []globalUse, loose []globalNode) {
	nodes := globalNodes(p, script)
	if len(nodes) == 0 {
		return nil, nil
	}
	checks, actions := map[uint32]int32{}, map[uint32]int32{}
	for _, n := range nodes {
		if n.Condition {
			checks[n.Node] = n.ID
		} else {
			actions[n.Node] = n.ID
		}
	}
	type nodeKey struct {
		condition bool
		id        uint32
	}
	named := map[nodeKey]bool{}
	name := func(condition bool, node uint32) (int32, bool) {
		t := actions
		if condition {
			t = checks
		}
		id, ok := t[node]
		if ok {
			named[nodeKey{condition, node}] = true
		}
		return id, ok
	}
	for i, t := range script.Triggers {
		var ids []int32
		for k := range t.Pairs() {
			left, right, _ := t.Pair(k)
			for _, node := range []uint32{left, right} {
				if id, ok := name(true, node); ok && !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
		}
		for _, node := range t.Acts {
			if id, ok := name(false, node); ok && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		for _, id := range ids {
			uses = append(uses, globalUse{ID: id, Trigger: i})
		}
	}
	files := make([]string, 0, len(dialogues))
	for file := range dialogues {
		files = append(files, file)
	}
	slices.Sort(files)
	for _, file := range files {
		d, err := mod.ParseDialogue(file, dialogues[file])
		if err != nil {
			continue
		}
		for _, n := range d.Nodes {
			for r, reply := range n.Replies {
				var ids []int32
				for _, w := range reply.When {
					if w.Hero != "" {
						continue
					}
					for _, node := range []int{w.Left, w.Right} {
						if id, ok := name(true, uint32(node)); ok && !slices.Contains(ids, id) {
							ids = append(ids, id)
						}
					}
				}
				for _, node := range reply.Do {
					if id, ok := name(false, uint32(node)); ok && !slices.Contains(ids, id) {
						ids = append(ids, id)
					}
				}
				for _, id := range ids {
					uses = append(uses, globalUse{ID: id, Trigger: -1, File: file, Node: n.ID, Reply: r + 1})
				}
			}
		}
	}
	for _, n := range nodes {
		if !named[nodeKey{n.Condition, n.Node}] {
			loose = append(loose, n)
		}
	}
	return uses, loose
}

// globalUndeclared: DIV-5108. A node naming a global its mod does not
// declare reads 0 and writes nothing; the check refuses it at each trigger
// and reply that names the node, and at the node when none does.
func (c *mapCheck) globalUndeclared() []mapHit {
	g := c.globals
	if g == nil || c.scriptErr != nil {
		return nil
	}
	uses, loose := scriptGlobalUses(c.model.Profile(), c.script, g.dialogues)
	var out []mapHit
	for _, u := range uses {
		switch {
		case g.declared.Declares(g.mod, u.ID):
		case u.Trigger >= 0:
			out = append(out, mapHit{Kind: ui.KindTrigger, Index: u.Trigger, Text: fmt.Sprintf(c.x.word("editor.message.globaltrigger"), u.ID, g.mod)})
		default:
			out = append(out, mapHit{Text: fmt.Sprintf(c.x.word("editor.message.globalreply"), u.File, u.Node, u.Reply, u.ID, g.mod)})
		}
	}
	for _, n := range loose {
		if g.declared.Declares(g.mod, n.ID) {
			continue
		}
		kind := ui.KindAction
		if n.Condition {
			kind = ui.KindCondition
		}
		out = append(out, mapHit{Kind: kind, Index: n.Index, Text: fmt.Sprintf(c.x.word("editor.message.globalnode"), n.ID, g.mod)})
	}
	return out
}
