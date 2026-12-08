package ui

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"againrom/pkg/locale"
)

// The dialogue tools read and write a dialogue file as data. A node's text
// keys are the file's: a language code, or a language code and a hero
// variant key joined by an underscore. A reply links to the map's actions
// by number (do) and to condition pairs by their node numbers (when); new
// conditions and actions are written as write_trigger rows, as the window's
// new-action route writes them.

// dialogueArgs is one dialogue as the tools read and write it.
type dialogueArgs struct {
	Name  string             `json:"name"`
	Nodes []dialogueNodeArgs `json:"nodes"`
}

type dialogueNodeArgs struct {
	ID      int               `json:"id,omitempty"`
	Name    string            `json:"name,omitempty"`
	Text    map[string]string `json:"text"`
	Speaker *int              `json:"speaker,omitempty"`
	// SpeakerUnit is write_dialogue's speaker given as a unit; a read gives
	// the record number.
	SpeakerUnit *int                `json:"speaker_unit,omitempty"`
	Next        int                 `json:"next,omitempty"`
	Voice       string              `json:"voice,omitempty"`
	Replies     []dialogueReplyArgs `json:"replies,omitempty"`
}

type dialogueReplyArgs struct {
	Text        map[string]string `json:"text"`
	Next        int               `json:"next,omitempty"`
	Once        bool              `json:"once,omitempty"`
	Mark        int               `json:"mark,omitempty"`
	Unavailable string            `json:"unavailable,omitempty"`
	When        []dialogueWhen    `json:"when,omitempty"`
	Do          []uint32          `json:"do,omitempty"`
	Conditions  []triggerRowArgs  `json:"conditions,omitempty"`
	Actions     []triggerRowArgs  `json:"actions,omitempty"`
}

type dialogueWhen struct {
	Left  uint32 `json:"left"`
	Right uint32 `json:"right"`
	Cmp   uint32 `json:"cmp"`
}

// dialogueLimit is the largest node number, speaker and next a file takes.
const dialogueLimit = 1 << 20

func dialogueNodesArg() map[string]any {
	text := map[string]any{"type": "object", "description": "Text by language code (ru, en); a node also by language and hero variant (ru_woman, ru_man, ru_mage, ru_fighter, ru_woman_mage ...), one variant family per node",
		"additionalProperties": map[string]any{"type": "string"}}
	when := map[string]any{"type": "array", "description": "Existing condition pairs by node number: left, right and cmp 0..5",
		"items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"left", "right", "cmp"},
			"properties": map[string]any{"left": intArg("Left condition node"), "right": intArg("Right condition node"), "cmp": intArg("Comparison 0..5")}}}
	reply := map[string]any{
		"text":        text,
		"next":        intArg("Node number the reply leads to; 0 ends the dialogue"),
		"once":        boolArg("The reply is offered once"),
		"mark":        intArg("The once reply's script variable; 0 takes a free one"),
		"unavailable": textArg("A reply whose conditions fail is hidden or shown disabled; default hidden", "hidden", "disabled"),
		"when":        when,
		"do":          map[string]any{"type": "array", "description": "Existing map actions the reply runs, by action number", "items": map[string]any{"type": "integer"}},
		"conditions":  triggerRowsArg(true),
		"actions":     triggerRowsArg(false),
	}
	delete(reply["actions"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any), "parts")
	node := map[string]any{
		"id":           intArg("Node number, unique; default the lowest free one"),
		"name":         textArg("Node name"),
		"text":         text,
		"speaker":      intArg("Speaker record the page shows"),
		"speaker_unit": unitSpeakerArg(),
		"next":         intArg("For a page with no replies, the node that follows; 0 ends"),
		"voice":        textArg("Install path of the sound the page speaks"),
		"replies":      map[string]any{"type": "array", "maxItems": 4, "items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"text"}, "properties": reply}},
	}
	return map[string]any{"type": "array", "minItems": 1, "description": "The nodes in file order, the first one starting",
		"items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"text"}, "properties": node}}
}

// dialogueTextKey splits a text key into its language and hero variant.
func dialogueTextKey(key string, variants bool) (lang, variant string, ok bool) {
	if locale.Known(key) {
		return key, "", true
	}
	lang, variant, cut := strings.Cut(key, "_")
	if !cut || !variants || !locale.Known(lang) {
		return "", "", false
	}
	for _, h := range dialogueHeroKeys {
		if h.key == variant {
			return lang, variant, true
		}
	}
	return "", "", false
}

// dialogueVariantFamily is the family of a hero variant key: sex, class or both.
func dialogueVariantFamily(variant string) int {
	switch {
	case strings.Contains(variant, "_"):
		return 3
	case variant == "woman" || variant == "man":
		return 1
	}
	return 2
}

// dialogueFromArgs is a as the host's dialogue data, its new rows planned as
// the window plans a reply's rows.
func (e *MapEditor) dialogueFromArgs(a dialogueArgs) (DialogueData, error) {
	var data DialogueData
	if !validDialogueName(a.Name) {
		return data, fmt.Errorf("a dialogue name is 1 to 32 of a-z, 0-9 and _")
	}
	if len(a.Nodes) == 0 {
		return data, fmt.Errorf("a dialogue has at least one node")
	}
	used := map[int]bool{}
	for k, n := range a.Nodes {
		if n.ID < 0 || n.ID > dialogueLimit {
			return data, fmt.Errorf("node %d: number %d is not 1..%d", k+1, n.ID, dialogueLimit)
		}
		if n.ID != 0 && used[n.ID] {
			return data, fmt.Errorf("node %d: number %d is used twice", k+1, n.ID)
		}
		used[n.ID] = true
	}
	free := 1
	for k, n := range a.Nodes {
		node := DialogueNodeData{ID: n.ID, Name: n.Name, Next: n.Next, Voice: n.Voice}
		for node.ID == 0 {
			if !used[free] {
				node.ID, used[free] = free, true
			}
			free++
		}
		family := 0
		for key, s := range n.Text {
			lang, variant, ok := dialogueTextKey(key, true)
			if !ok {
				return data, fmt.Errorf("node %d: text key %q is not a language code, or a language code and a hero variant", k+1, key)
			}
			if variant == "" {
				if node.Text == nil {
					node.Text = map[string]string{}
				}
				node.Text[lang] = s
				continue
			}
			f := dialogueVariantFamily(variant)
			if family != 0 && f != family {
				return data, fmt.Errorf("node %d: hero variants of different kinds (woman and man, mage and fighter, or the four of both)", k+1)
			}
			family = f
			if node.Variants == nil {
				node.Variants = map[string]map[string]string{}
			}
			if node.Variants[variant] == nil {
				node.Variants[variant] = map[string]string{}
			}
			node.Variants[variant][lang] = s
		}
		if n.Speaker != nil {
			if *n.Speaker < 0 || *n.Speaker > dialogueLimit {
				return data, fmt.Errorf("node %d: speaker %d is not 0..%d", k+1, *n.Speaker, dialogueLimit)
			}
			node.Speaks, node.Speaker = true, *n.Speaker
		}
		// A unit's record is known only when the write binds it; until then
		// the node speaks with record 0.
		if _, byUnit, err := e.unitSpeakerOf(n.Speaker != nil, n.SpeakerUnit); err != nil {
			return data, fmt.Errorf("node %d: %w", k+1, err)
		} else if byUnit {
			node.Speaks = true
		}
		if n.Voice != "" && !slices.Contains(e.dialogueVoices(), n.Voice) {
			return data, fmt.Errorf("node %d: the open mod has no sound %q", k+1, n.Voice)
		}
		for j, r := range n.Replies {
			reply, err := e.dialogueReplyFromArgs(r)
			if err != nil {
				return data, fmt.Errorf("node %d reply %d: %w", k+1, j+1, err)
			}
			node.Replies = append(node.Replies, reply)
		}
		data.Nodes = append(data.Nodes, node)
	}
	return data, nil
}

func (e *MapEditor) dialogueVoices() []string {
	if h, ok := e.dialogueHost(); ok {
		return h.DialogueVoices()
	}
	return nil
}

func (e *MapEditor) dialogueReplyFromArgs(r dialogueReplyArgs) (DialogueReplyData, error) {
	reply := DialogueReplyData{Next: r.Next, Once: r.Once, Mark: r.Mark}
	for key, s := range r.Text {
		if _, _, ok := dialogueTextKey(key, false); !ok {
			return reply, fmt.Errorf("text key %q is not a language code", key)
		}
		if reply.Text == nil {
			reply.Text = map[string]string{}
		}
		reply.Text[key] = s
	}
	switch r.Unavailable {
	case "", "hidden":
	case "disabled":
		reply.Disabled = true
	default:
		return reply, fmt.Errorf("unavailable is hidden or disabled")
	}
	if r.Mark != 0 && !r.Once {
		return reply, fmt.Errorf("a mark goes on a once reply")
	}
	known := func(nodes []InspectionScriptNode, id uint32) bool {
		return slices.ContainsFunc(nodes, func(n InspectionScriptNode) bool { return n.ID == id })
	}
	sc := e.doc.Script
	for _, w := range r.When {
		if w.Cmp > 5 {
			return reply, fmt.Errorf("cmp %d is not 0..5", w.Cmp)
		}
		if sc == nil || !known(sc.Conditions, w.Left) || !known(sc.Conditions, w.Right) {
			return reply, fmt.Errorf("the map has no condition pair %d, %d", w.Left, w.Right)
		}
		reply.Pairs = append(reply.Pairs, WizardPair{Left: WizardNode{ID: w.Left, Keep: true}, Right: WizardNode{ID: w.Right, Keep: true}, Cmp: w.Cmp})
	}
	for _, id := range r.Do {
		if sc == nil || !known(sc.Actions, id) {
			return reply, fmt.Errorf("the map has no action %d", id)
		}
		reply.Actions = append(reply.Actions, WizardNode{ID: id, Keep: true})
	}
	var rows []wizRow
	for _, list := range []struct {
		condition bool
		rows      []triggerRowArgs
	}{{true, r.Conditions}, {false, r.Actions}} {
		for _, a := range list.rows {
			if a.Parts != nil {
				return reply, fmt.Errorf("a reply's action row takes no parts")
			}
			row, err := e.commandWizardRow(list.condition, a)
			if err != nil {
				return reply, err
			}
			rows = append(rows, row)
		}
	}
	plan, err := e.rowsPlan(WizardTrigger{}, rows)
	if err != nil {
		return reply, err
	}
	reply.Pairs = append(reply.Pairs, plan.Pairs...)
	reply.Actions = append(reply.Actions, plan.Actions...)
	return reply, nil
}

// dialogueToArgs is d as the tools read it.
func dialogueToArgs(name string, d DialogueData) dialogueArgs {
	out := dialogueArgs{Name: name, Nodes: []dialogueNodeArgs{}}
	for _, n := range d.Nodes {
		node := dialogueNodeArgs{ID: n.ID, Name: n.Name, Text: maps.Clone(n.Text), Next: n.Next, Voice: n.Voice}
		if node.Text == nil {
			node.Text = map[string]string{}
		}
		for variant, texts := range n.Variants {
			for lang, s := range texts {
				node.Text[lang+"_"+variant] = s
			}
		}
		if n.Speaks {
			node.Speaker = &n.Speaker
		}
		for _, r := range n.Replies {
			reply := dialogueReplyArgs{Text: maps.Clone(r.Text), Next: r.Next, Once: r.Once, Mark: r.Mark}
			if r.Disabled {
				reply.Unavailable = "disabled"
			}
			for _, p := range r.Pairs {
				reply.When = append(reply.When, dialogueWhen{Left: p.Left.ID, Right: p.Right.ID, Cmp: p.Cmp})
			}
			for _, a := range r.Actions {
				reply.Do = append(reply.Do, a.ID)
			}
			node.Replies = append(node.Replies, reply)
		}
		out.Nodes = append(out.Nodes, node)
	}
	return out
}

func (e *MapEditor) decodeWriteDialogue(raw json.RawMessage) (dialogueWrite, error) {
	a, err := decodeArgs[dialogueArgs](raw, editorCommandArgs("write_dialogue"))
	if err != nil {
		return dialogueWrite{}, err
	}
	h, ok := e.dialogueHost()
	if !ok {
		return dialogueWrite{}, fmt.Errorf("this map keeps no dialogues: open it in a mod")
	}
	data, err := e.dialogueFromArgs(a)
	if err != nil {
		return dialogueWrite{}, err
	}
	if err := e.onceMarks(h, &data, func(int, int) bool { return false }); err != nil {
		return dialogueWrite{}, err
	}
	w := dialogueWrite{Name: a.Name, Data: data}
	for k, n := range a.Nodes {
		if n.SpeakerUnit != nil {
			if w.Units == nil {
				w.Units = map[int]int{}
			}
			w.Units[k] = *n.SpeakerUnit
		}
	}
	return w, nil
}

func (e *MapEditor) decodeDeleteDialogue(raw json.RawMessage) (string, error) {
	a, err := decodeArgs[struct{ Name string }](raw, editorCommandArgs("delete_dialogue"))
	if err != nil {
		return "", err
	}
	if !e.dialogueExists(a.Name) {
		return "", fmt.Errorf("the map has no dialogue %q; dialogues lists them", a.Name)
	}
	return a.Name, nil
}

// readDialogues lists the map's dialogues: each name, its node count and the
// triggers that start it with their starting actions.
func (e *MapEditor) readDialogues(raw json.RawMessage) (any, error) {
	if _, err := decodeArgs[struct{}](raw, nil); err != nil {
		return nil, err
	}
	h, ok := e.dialogueHost()
	if !ok {
		return nil, fmt.Errorf("this map keeps no dialogues: open it in a mod")
	}
	out := []map[string]any{}
	for _, name := range h.DialogueNames() {
		row := map[string]any{"name": name, "started_by": dialogueUsersOut(h.DialogueUsers(name))}
		if d, err := h.ReadDialogue(name); err == nil {
			row["nodes"] = len(d.Nodes)
		} else {
			row["error"] = e.mcpDisplay(err.Error())
		}
		out = append(out, row)
	}
	return map[string]any{"dialogues": out}, nil
}

func dialogueUsersOut(users []DialogueUser) []DialogueUser {
	if users == nil {
		return []DialogueUser{}
	}
	return users
}

// readDialogue is one dialogue as write_dialogue takes it, with the triggers
// that start it.
func (e *MapEditor) readDialogue(raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct{ Name string }](raw, editorCommandArgs("read_dialogue"))
	if err != nil {
		return nil, err
	}
	h, ok := e.dialogueHost()
	if !ok {
		return nil, fmt.Errorf("this map keeps no dialogues: open it in a mod")
	}
	if !e.dialogueExists(a.Name) {
		return nil, fmt.Errorf("the map has no dialogue %q; dialogues lists them", a.Name)
	}
	d, err := h.ReadDialogue(a.Name)
	if err != nil {
		return nil, fmt.Errorf("%s", e.mcpDisplay(err.Error()))
	}
	args := dialogueToArgs(a.Name, d)
	return map[string]any{"name": args.Name, "nodes": args.Nodes, "started_by": dialogueUsersOut(h.DialogueUsers(a.Name))}, nil
}
