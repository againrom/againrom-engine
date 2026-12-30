package game

import (
	"fmt"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/town"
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

// modMapGlobals is the global rule's view of mission m: the globals its mod
// declares (declaredGlobals, the draft of w for the open mod); nil when
// nothing can say.
func (x *MapInspector) modMapGlobals(m mod.Mission, w *editorWorkspaceState) *modMapGlobals {
	declared, ok := x.declaredGlobals(m.Mod, w, false)
	if !ok {
		return nil
	}
	return &modMapGlobals{mod: m.Mod, declared: declared, dialogues: m.DialogueFiles}
}

type globalUse struct {
	ID int32
	scriptPlace
}

type scriptPlace struct {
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

func plainScriptID(t uint32) bool {
	return t == mapload.ScriptInt || t == mapload.ScriptConst || t == mapload.ScriptX || t == mapload.ScriptY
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
				plain := plainScriptID(t)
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
func scriptGlobalUses(p scriptprofile.Profile, script alm.Script, dialogues map[string]*mod.Dialogue) (uses []globalUse, loose []globalNode) {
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
	scriptNodeUsers(script, dialogues, func(place scriptPlace, conds, acts []uint32) {
		var ids []int32
		for _, node := range conds {
			if id, ok := name(true, node); ok && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		for _, node := range acts {
			if id, ok := name(false, node); ok && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		for _, id := range ids {
			uses = append(uses, globalUse{ID: id, scriptPlace: place})
		}
	})
	for _, n := range nodes {
		if !named[nodeKey{n.Condition, n.Node}] {
			loose = append(loose, n)
		}
	}
	return uses, loose
}

// Each trigger and each reply can name nodes, even in a dialogue no trigger starts.
func scriptNodeUsers(script alm.Script, dialogues map[string]*mod.Dialogue, visit func(scriptPlace, []uint32, []uint32)) {
	for i, t := range script.Triggers {
		visit(scriptPlace{Trigger: i}, conditionIDs(t), t.Acts)
	}
	files := make([]string, 0, len(dialogues))
	for file := range dialogues {
		files = append(files, file)
	}
	slices.Sort(files)
	for _, file := range files {
		for _, n := range dialogues[file].Nodes {
			for r, reply := range n.Replies {
				var conds, acts []uint32
				for _, w := range reply.When {
					if w.OfferCondition() == (town.OfferCondition{}) {
						conds = append(conds, uint32(w.Left), uint32(w.Right))
					}
				}
				for _, node := range reply.Do {
					acts = append(acts, uint32(node))
				}
				visit(scriptPlace{Trigger: -1, File: file, Node: n.ID, Reply: r + 1}, conds, acts)
			}
		}
	}
}

func parsedDialogues(files map[string][]byte) map[string]*mod.Dialogue {
	dialogues := map[string]*mod.Dialogue{}
	for file, b := range files {
		if d, err := mod.ParseDialogue(file, b); err == nil {
			dialogues[file] = &d
		}
	}
	return dialogues
}

// globalUndeclared: DIV-5108. A node naming a global its mod does not
// declare reads 0 and writes nothing; the check refuses it at each trigger
// and reply that names the node, and at the node when none does.
func (c *mapCheck) globalUndeclared() []mapHit {
	g := c.globals
	if g == nil || c.scriptErr != nil {
		return nil
	}
	uses, loose := scriptGlobalUses(c.model.Profile(), c.script, parsedDialogues(g.dialogues))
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
