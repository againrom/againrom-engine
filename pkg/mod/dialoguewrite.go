package mod

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/locale"
)

// WriteDialogue is d as a dialogue file ParseDialogue reads back equal. A
// dialogue the file cannot hold is refused with the check's first issue.
func WriteDialogue(d Dialogue) ([]byte, error) {
	if issues := CheckDialogue(d, 0, 0, d.NamedNodes()); len(issues) != 0 {
		return nil, refuseWords("dlg.writeissue", "dialogue %s: %s", d.File, issues[0].Text())
	}
	return writeRowFile(nil, d, rowFile[Dialogue]{
		parse:    func(data []byte) (Dialogue, error) { return ParseDialogue(d.File, data) },
		rows:     func(x Dialogue) ([]sourceRow, error) { return dialogueRows(x), nil },
		mismatch: "written file does not read back as given",
		wrap: func(err error) error {
			return refuseIn("editor.mod.wrap.dialoguewhole", fmt.Errorf("dialogue %s: %w", d.File, err), err, d.File)
		},
		plan: func([]byte) ([]sourceRow, []sourceRow, error) {
			return nil, dialogueRows(d), nil
		},
		write: func([]byte, []sourceRow, []sourceRow) ([]byte, error) { return layDialogue(d) },
	})
}

// dialogueRows is d as the row shell sees it: a table per node and per reply
// in file order, each with the values the file holds for it. A speaker is a
// value of a node that speaks, a mark of a reply that is once.
func dialogueRows(d Dialogue) []sourceRow {
	var out []sourceRow
	text := func(prefix string, t DialogueText, p []missionPair) []missionPair {
		for _, l := range locale.All() {
			if s, ok := t[l.Code]; ok {
				p = append(p, missionPair{prefix + l.Code, s})
			}
		}
		return p
	}
	for _, n := range d.Nodes {
		p := []missionPair{{"id", strconv.Itoa(n.ID)}, {"name", n.Name}, {"next", strconv.Itoa(n.Next)}, {"voice", n.Voice}}
		if n.Speaks {
			p = append(p, missionPair{"speaker", strconv.Itoa(n.Speaker)})
		}
		p = text("", n.Text, p)
		for _, key := range DialogueVariantKeys() {
			p = text(key+"_", n.Variants[key], p)
		}
		out = append(out, sourceRow{table: "node", pairs: p})
		for _, r := range n.Replies {
			p := []missionPair{{"next", strconv.Itoa(r.Next)}, {"once", strconv.FormatBool(r.Once)}, {"disabled", strconv.FormatBool(r.Disabled)},
				{"when", fmt.Sprint(r.When)}, {"do", fmt.Sprint(r.Do)}}
			if r.Once {
				p = append(p, missionPair{"mark", strconv.Itoa(r.Mark)})
			}
			out = append(out, sourceRow{table: "reply", pairs: text("", r.Text, p)})
		}
	}
	return out
}

// layDialogue is the text of d in the file's layout.
func layDialogue(d Dialogue) ([]byte, error) {
	var b strings.Builder
	for i, n := range d.Nodes {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("[[node]]\nid = " + strconv.Itoa(n.ID) + "\n")
		if n.Name != "" {
			q, err := writeString(n.Name)
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.dialogue", fmt.Errorf("dialogue %s: name: %w", d.File, err), err, d.File, "name")
			}
			b.WriteString("name = " + q + "\n")
		}
		if n.Speaks {
			b.WriteString("speaker = " + strconv.Itoa(n.Speaker) + "\n")
		}
		if n.Next != 0 {
			b.WriteString("next = " + strconv.Itoa(n.Next) + "\n")
		}
		if n.Voice != "" {
			q, err := writeString(n.Voice)
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.dialogue", fmt.Errorf("dialogue %s: voice: %w", d.File, err), err, d.File, "voice")
			}
			b.WriteString("voice = " + q + "\n")
		}
		if err := writeDialogueText(&b, n.Text); err != nil {
			return nil, refuseIn("editor.mod.wrap.dialoguewhole", fmt.Errorf("dialogue %s: %w", d.File, err), err, d.File)
		}
		for _, key := range DialogueVariantKeys() {
			for _, l := range locale.All() {
				if s, ok := n.Variants[key][l.Code]; ok {
					q, err := writeString(s)
					if err != nil {
						return nil, refuseIn("editor.mod.wrap.dialogue", fmt.Errorf("dialogue %s: %s_%s: %w", d.File, l.Code, key, err), err, d.File, l.Code+"_"+key)
					}
					b.WriteString(l.Code + "_" + key + " = " + q + "\n")
				}
			}
		}
		for _, r := range n.Replies {
			b.WriteString("\n[[reply]]\n")
			if err := writeDialogueText(&b, r.Text); err != nil {
				return nil, refuseIn("editor.mod.wrap.dialoguewhole", fmt.Errorf("dialogue %s: %w", d.File, err), err, d.File)
			}
			if r.Next != 0 {
				b.WriteString("next = " + strconv.Itoa(r.Next) + "\n")
			}
			if r.Once {
				b.WriteString("once = true\nmark = " + strconv.Itoa(r.Mark) + "\n")
			}
			if r.Disabled {
				b.WriteString("unavailable = \"disabled\"\n")
			}
			if len(r.When) != 0 {
				parts := make([]string, len(r.When))
				for k, c := range r.When {
					if c.Hero != "" {
						parts[k] = fmt.Sprintf("{ hero = %q }", c.Hero)
					} else {
						parts[k] = fmt.Sprintf("{ left = %d, right = %d, cmp = %d }", c.Left, c.Right, c.Cmp)
					}
				}
				b.WriteString("when = [" + strings.Join(parts, ", ") + "]\n")
			}
			if len(r.Do) != 0 {
				parts := make([]string, len(r.Do))
				for k, id := range r.Do {
					parts[k] = strconv.Itoa(id)
				}
				b.WriteString("do = [" + strings.Join(parts, ", ") + "]\n")
			}
		}
	}
	return []byte(b.String()), nil
}

// writeDialogueText writes the languages of t in the table's order.
func writeDialogueText(b *strings.Builder, t DialogueText) error {
	for _, l := range locale.All() {
		if s, ok := t[l.Code]; ok {
			q, err := writeString(s)
			if err != nil {
				return refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %w", l.Code, err), err, l.Code)
			}
			b.WriteString(l.Code + " = " + q + "\n")
		}
	}
	return nil
}

// DialogueRule names a check of CheckDialogue.
type DialogueRule uint8

const (
	// RuleNoNode: the file has no node.
	RuleNoNode DialogueRule = iota + 1
	// RuleReplies: a node offers more than MaxDialogueReplies replies.
	RuleReplies
	// RuleNextMissing: a reply's next names no node of the file.
	RuleNextMissing
	// RuleNameEmpty: a node has no name.
	RuleNameEmpty
	// RuleNameTwice: two nodes have one name.
	RuleNameTwice
	// RuleNoText: a node or reply has no text in any language.
	RuleNoText
	// RuleMarkPast: a once reply's mark is not one of the map's variables.
	RuleMarkPast
	// RuleMarkClock: a once reply's mark is the variable the script pass
	// counts in, which is never 0 in play.
	RuleMarkClock
)

// DialogueIssue is one refusal of CheckDialogue. Node is the node's name,
// Reply the reply's number from 1 (0 for the node), Other the next node's id
// or the mark.
type DialogueIssue struct {
	Rule  DialogueRule
	Node  string
	Reply int
	Other int
}

// Text is the issue in plain English, for logs; the editor words it itself.
func (i DialogueIssue) Text() string {
	switch i.Rule {
	case RuleNoNode:
		return "no node"
	case RuleReplies:
		return fmt.Sprintf("node %s offers more than %d replies", i.Node, MaxDialogueReplies)
	case RuleNextMissing:
		if i.Reply == 0 {
			return fmt.Sprintf("node %s: next node %d does not exist", i.Node, i.Other)
		}
		return fmt.Sprintf("node %s reply %d: next node %d does not exist", i.Node, i.Reply, i.Other)
	case RuleNameEmpty:
		return "a node has no name"
	case RuleNameTwice:
		return fmt.Sprintf("node name %s is used twice", i.Node)
	case RuleNoText:
		return fmt.Sprintf("node %s reply %d has no text", i.Node, i.Reply)
	case RuleMarkClock:
		return fmt.Sprintf("node %s reply %d: variable %d counts the script passes", i.Node, i.Reply, i.Other)
	}
	return fmt.Sprintf("node %s reply %d: variable %d is not a variable of the map", i.Node, i.Reply, i.Other)
}

// CheckDialogue lists what keeps d from being written: no node, a fifth
// reply, a next node that does not exist, an empty (when names) or repeated
// node name, a node or reply with no text, and, when variables is not 0, a
// once reply whose mark is not below it or is clock, the variable the script
// pass counts in. A node with no name is shown by its id.
func CheckDialogue(d Dialogue, variables, clock int, names bool) []DialogueIssue {
	var out []DialogueIssue
	if len(d.Nodes) == 0 {
		return []DialogueIssue{{Rule: RuleNoNode}}
	}
	seen := map[string]bool{}
	for _, n := range d.Nodes {
		label := n.Name
		if label == "" {
			label = "#" + strconv.Itoa(n.ID)
		}
		switch {
		case n.Name == "" && names:
			out = append(out, DialogueIssue{Rule: RuleNameEmpty, Node: label})
		case seen[n.Name] && n.Name != "":
			out = append(out, DialogueIssue{Rule: RuleNameTwice, Node: label})
		}
		seen[n.Name] = true
		if len(n.Text) == 0 {
			out = append(out, DialogueIssue{Rule: RuleNoText, Node: label})
		}
		if len(n.Replies) > MaxDialogueReplies {
			out = append(out, DialogueIssue{Rule: RuleReplies, Node: label})
		}
		if _, ok := d.Node(n.Next); n.Next != 0 && !ok {
			out = append(out, DialogueIssue{Rule: RuleNextMissing, Node: label, Other: n.Next})
		}
		for k, r := range n.Replies {
			if len(r.Text) == 0 {
				out = append(out, DialogueIssue{Rule: RuleNoText, Node: label, Reply: k + 1})
			}
			if _, ok := d.Node(r.Next); r.Next != 0 && !ok {
				out = append(out, DialogueIssue{Rule: RuleNextMissing, Node: label, Reply: k + 1, Other: r.Next})
			}
			if r.Once && variables != 0 && r.Mark >= variables {
				out = append(out, DialogueIssue{Rule: RuleMarkPast, Node: label, Reply: k + 1, Other: r.Mark})
			}
			if r.Once && variables != 0 && r.Mark == clock {
				out = append(out, DialogueIssue{Rule: RuleMarkClock, Node: label, Reply: k + 1, Other: r.Mark})
			}
		}
	}
	return out
}

// NamedNodes reports that some node of d carries a name, so every node must.
func (d Dialogue) NamedNodes() bool {
	return slices.ContainsFunc(d.Nodes, func(n DialogueNode) bool { return n.Name != "" })
}
