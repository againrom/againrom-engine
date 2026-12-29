package game

import (
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// dialogueCopier gives each custom dialogue a copied trigger starts a copy
// under a new name. A dialogue is copied once however many actions start it;
// a reply that starts another custom dialogue gets a new action node naming
// that dialogue's copy, and that dialogue is copied too; a reply that shows a
// message gets a new action node showing a new page of the same text.
type dialogueCopier struct {
	s     *mapInspectionEdits
	held  map[string][]byte // the dialogues of the copied trigger's map
	taken map[string][]byte // the dialogues of the map the copy is in
	from  *triggerSource    // the other open map copied from; nil in place
	to    map[string]string // each copied dialogue's name -> its copy's name
	order []string          // the copied dialogues, in the order first met
	marks map[int]int       // each once mark of the other map -> its number here
	given map[uint32]bool   // the numbers of marks
}

// newDialogueCopier is the copier of a copy in progress, from another open
// map when from is set; nil when the copied trigger's map has no dialogue
// file or no change is staged.
func (s *mapInspectionEdits) newDialogueCopier(from *triggerSource) *dialogueCopier {
	taken, read := s.dialogueHeld(), s
	if from != nil {
		read = from.host
	}
	if s.stage == nil || len(read.DialogueNames()) == 0 {
		return nil
	}
	return &dialogueCopier{s: s, held: read.dialogueHeld(), taken: taken, from: from, to: map[string]string{},
		marks: map[int]int{}, given: map[uint32]bool{}}
}

// freeName is name, or name with the smallest numeric suffix "_2", "_3" and
// on, that names no dialogue of the map the copy is in and no copy made
// here, cut at the front to fit the dialogue name check.
func (c *dialogueCopier) freeName(name string) string {
	taken := map[string]bool{}
	for _, n := range c.to {
		taken[n] = true
	}
	return namefold.Suffix{Join: "_", First: 2, MaxBytes: 32}.Free(name, func(candidate string) bool {
		return c.taken[candidate] != nil || taken[candidate] || candidate != name && !mod.ValidDialogueName(candidate)
	})
}

// rename is the copy's name of the custom dialogue name; a built-in dialogue
// and a name the map has no file for stay as they are.
func (c *dialogueCopier) rename(name string) string {
	if c.held[name] == nil {
		return name
	}
	if copied, ok := c.to[name]; ok {
		return copied
	}
	copied := c.freeName(name)
	c.to[name] = copied
	c.order = append(c.order, name)
	return copied
}

// action points the copy of a dialogue-starting action node at its
// dialogue's copy.
func (c *dialogueCopier) action(n *alm.ScriptNode) error {
	if n.InteractiveMessage() {
		n.Label = c.rename(n.Label)
	}
	return nil
}

// write stores every copied dialogue under its new name through the one
// dialogue writer, with its reads of the stored file.
func (c *dialogueCopier) write(m *mapedit.Editor) error {
	st, err := c.s.stage.workspace()
	if err != nil {
		return err
	}
	read, model := c.s, m
	var source *modRefs
	if c.from != nil {
		read, model = c.from.host, c.from.model
		source = read.references(read.workspace)
	}
	for i := 0; i < len(c.order); i++ {
		var d ui.DialogueData
		if c.from != nil {
			d, err = source.clipDialogue(c.held, c.order[i]).dialogueData()
			d = c.from.vars.marks(d)
		} else {
			d, err = read.ReadDialogue(c.order[i])
		}
		if err != nil {
			return err
		}
		_, sc, err := wizardScript(model)
		if err != nil {
			return err
		}
		for _, n := range d.Nodes {
			for _, r := range n.Replies {
				if c.from != nil {
					if err := c.ownNodes(sc, r); err != nil {
						return err
					}
					continue
				}
				for k, a := range r.Actions {
					at := nodeIndex(sc.Actions, a.ID)
					if at < 0 {
						continue
					}
					node := sc.Actions[at]
					if err := c.s.copyMessagePage(c.s, &node); err != nil {
						return err
					}
					if err := c.action(&node); err != nil {
						return err
					}
					if node.Value == sc.Actions[at].Value && node.Label == sc.Actions[at].Label {
						continue
					}
					r.Actions[k] = ui.WizardNode{Opcode: node.Opcode, Types: node.Type, Values: node.Value, Label: node.Label}
				}
			}
		}
		if c.from != nil {
			c.ownMarks(sc, d)
		}
		if err := writeDialogueInto(m, c.s.numbers(), st, c.to[c.order[i]], d); err != nil {
			return err
		}
	}
	return nil
}

// ownMarks gives each once mark of d whose number this map has another
// number, one that no node of the other map's script sc names: a reply not
// yet shown here is not to be gone. A mark sc names stays its variable, and
// a mark of this map with that number goes aside.
func (c *dialogueCopier) ownMarks(sc alm.Script, d ui.DialogueData) {
	here := c.s.numbers()
	shared := map[int]bool{}
	// A number sc names is taken before any mark gets a new one.
	variableSlots(sc, func(_ mapedit.Kind, _, _ int, number uint32) { shared[int(number)], c.given[number] = true, true })
	for _, n := range d.Nodes {
		for k := range n.Replies {
			r := &n.Replies[k]
			if !r.Once {
				continue
			}
			if shared[r.Mark] && here != nil {
				if here.replyOnly(uint32(r.Mark)) && !here.shared[uint32(r.Mark)] {
					here.aside(uint32(r.Mark), nil)
				}
				here.shared[uint32(r.Mark)] = true
				continue
			}
			mark, met := c.marks[r.Mark]
			if !met {
				if mark = r.Mark; here.has(uint32(mark)) || c.given[uint32(mark)] {
					if fresh, ok := here.fresh(c.given); ok {
						mark = int(fresh)
					}
				}
				c.marks[r.Mark], c.given[uint32(mark)] = mark, true
			}
			r.Mark = mark
		}
	}
}

// ownNodes makes each node reply r names in the other map's script sc a new
// node of the map the copy is in: its operation and values, renamed as the
// copied trigger's nodes are, a dialogue it starts pointed at its copy.
func (c *dialogueCopier) ownNodes(sc alm.Script, r ui.DialogueReplyData) error {
	own := func(condition bool, w *ui.WizardNode) error {
		nodes := sc.Actions
		if condition {
			nodes = sc.Conditions
		}
		at := nodeIndex(nodes, w.ID)
		if w.ID == 0 || at < 0 {
			return nil
		}
		n := nodes[at]
		if err := c.from.rename(condition, &n); err != nil {
			return err
		}
		if !condition {
			if err := c.s.copyMessagePage(c.from.host, &n); err != nil {
				return err
			}
			if n.InteractiveMessage() && c.held[n.Label] != nil {
				n.Label = c.rename(n.Label)
			}
		}
		*w = ui.WizardNode{Opcode: n.Opcode, Types: n.Type, Values: n.Value, Label: n.Label}
		return nil
	}
	for k := range r.Pairs {
		if err := own(true, &r.Pairs[k].Left); err != nil {
			return err
		}
		if err := own(true, &r.Pairs[k].Right); err != nil {
			return err
		}
	}
	for k := range r.Actions {
		if err := own(false, &r.Actions[k]); err != nil {
			return err
		}
	}
	return nil
}
