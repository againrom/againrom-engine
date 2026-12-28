package mod

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/locale"
	"againrom/pkg/town"
)

// WriteDialogue is d as a dialogue file ParseDialogue reads back equal. A
// dialogue the file cannot hold is refused with the check's first issue.
func WriteDialogue(d Dialogue, source ...[]byte) ([]byte, error) {
	if issues := CheckDialogue(d, d.NamedNodes()); len(issues) != 0 {
		return nil, refuseWords("dlg.writeissue", "dialogue %s: %s", d.File, issues[0].Text())
	}
	return writeRowFile(nil, d, rowFile[Dialogue]{
		parse: func(data []byte) (Dialogue, error) { return ParseDialogue(d.File, data) },
		rows:  func(x Dialogue) ([]sourceRow, error) { return dialogueRows(x), nil },
		wrap: func(err error) error {
			return refuseIn("editor.mod.wrap.dialoguewhole", fmt.Errorf("dialogue %s: %w", d.File, err), err, d.File)
		},
		plan: func([]byte) ([]sourceRow, []sourceRow, error) {
			return nil, dialogueRows(d), nil
		},
		write: func(_ []byte, _, rows []sourceRow) ([]byte, error) {
			if len(source) == 0 || len(source[0]) == 0 {
				return layDialogue(d)
			}
			tables, err := rowTables(d.File, source[0], "[[node]]", "[[reply]]")
			if err != nil {
				return nil, err
			}
			if len(tables) != len(rows) {
				return nil, fmt.Errorf("dialogue has %d tables, expected %d", len(tables), len(rows))
			}
			replies := make([]*DialogueReply, 0, len(rows))
			for ni := range d.Nodes {
				replies = append(replies, nil)
				for ri := range d.Nodes[ni].Replies {
					replies = append(replies, &d.Nodes[ni].Replies[ri])
				}
			}
			var edits []ValueEdit
			for i, t := range tables {
				values := pairMap(rows[i])
				r := replies[i]
				for _, p := range t.pairs {
					lang, _, _ := strings.Cut(p.key, "_")
					if locale.Known(lang) && values[p.key] != p.val.str {
						edits = append(edits, ValueEdit{Line: p.line, Value: values[p.key]})
						continue
					}
					if r == nil || t.name != "reply" {
						continue
					}
					switch p.key {
					case "mark":
						if r.Once {
							edits = append(edits, ValueEdit{Line: p.line, Value: strconv.Itoa(r.Mark), Raw: true})
						}
					case "when":
						edits = append(edits, ValueEdit{Line: p.line, Value: r.WhenText(), Raw: true})
					case "set":
						edits = append(edits, ValueEdit{Line: p.line, Value: r.SetText(), Raw: true})
					}
				}
			}
			return RewriteValues(source[0], edits)
		},
	})
}

// dialogueRows is d as the row shell sees it: a table per node and per reply
// in file order, each with the values the file holds for it. A speaker is a
// value of a node that speaks, a mark of a reply that is once.
func dialogueRows(d Dialogue) []sourceRow {
	var out []sourceRow
	text := func(suffix string, t DialogueText, p []missionPair) []missionPair {
		for _, l := range locale.All() {
			if s, ok := t[l.Code]; ok {
				p = append(p, missionPair{l.Code + suffix, s})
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
			p = text("_"+key, n.Variants[key], p)
		}
		out = append(out, sourceRow{table: "node", pairs: p})
		for _, r := range n.Replies {
			p := []missionPair{{"next", strconv.Itoa(r.Next)}, {"once", strconv.FormatBool(r.Once)}, {"disabled", strconv.FormatBool(r.Disabled)},
				{"when", fmt.Sprint(r.When)}, {"do", fmt.Sprint(r.Do)}, {"take", strconv.FormatBool(r.Take)}, {"set", fmt.Sprint(r.Set)}}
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
				b.WriteString("when = " + r.WhenText() + "\n")
			}
			if len(r.Set) != 0 {
				b.WriteString("set = " + r.SetText() + "\n")
			}
			if r.Take {
				b.WriteString("take = true\n")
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

// WhenText is r's when list as the file writes it.
func (r DialogueReply) WhenText() string {
	parts := make([]string, len(r.When))
	for k, c := range r.When {
		if c.mapPair() {
			parts[k] = fmt.Sprintf("{ left = %d, right = %d, cmp = %d }", c.Left, c.Right, c.Cmp)
			continue
		}
		list := writeConditions(town.FormWhen, []town.OfferCondition{c.OfferCondition()})
		parts[k] = strings.TrimSuffix(strings.TrimPrefix(list, "["), "]")
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// SetText is r's set list as the file writes it.
func (r DialogueReply) SetText() string {
	parts := make([]string, len(r.Set))
	for k, g := range r.Set {
		key := "value"
		if g.Add {
			key = "add"
		}
		parts[k] = fmt.Sprintf("{ global = %d, %s = %d }", g.ID, key, g.Value)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// ReadReplyLists reads a when and a set list as WhenText and SetText write
// them, an empty text an empty list, through the file's one reader.
func ReadReplyLists(when, set string) (DialogueReply, error) {
	src := "[[node]]\nid = 1\nen = \"-\"\n\n[[reply]]\nen = \"-\"\n"
	for _, list := range [][2]string{{"when", when}, {"set", set}} {
		if text := strings.TrimSpace(list[1]); text != "" {
			src += list[0] + " = " + text + "\n"
		}
	}
	d, err := ParseDialogue(ModDialogs, []byte(src))
	if err != nil {
		return DialogueReply{}, err
	}
	r := d.Nodes[0].Replies[0]
	return DialogueReply{When: r.When, Set: r.Set}, nil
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
)

// DialogueIssue is one refusal of CheckDialogue. Node is the node's name,
// Reply the reply's number from 1 (0 for the node), Other the next node's id.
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
	}
	return fmt.Sprintf("node %s reply %d has no text", i.Node, i.Reply)
}

// CheckDialogue lists what keeps d from being written: no node, a fifth
// reply, a next node that does not exist, an empty (when names) or repeated
// node name, or a node or reply with no text. A node with no name is shown by
// its id.
func CheckDialogue(d Dialogue, names bool) []DialogueIssue {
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
		}
	}
	return out
}

// NamedNodes reports that some node of d carries a name, so every node must.
func (d Dialogue) NamedNodes() bool {
	return slices.ContainsFunc(d.Nodes, func(n DialogueNode) bool { return n.Name != "" })
}
