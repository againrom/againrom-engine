package game

import (
	"strconv"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// dialogueCopier gives each custom dialogue a copied trigger starts a copy
// under a new name. A dialogue is copied once however many actions start it;
// a reply that starts another custom dialogue gets a new action node naming
// that dialogue's copy, and that dialogue is copied too; a reply that shows a
// message gets a new action node showing a new page of the same text.
type dialogueCopier struct {
	s       *mapInspectionEdits
	untyped bool
	held    map[string][]byte
	to      map[string]string // each copied dialogue's name -> its copy's name
	order   []string          // the copied dialogues, in the order first met
}

// newDialogueCopier is the copier of a copy in progress; nil when the map has
// no dialogue file or no change is staged.
func (s *mapInspectionEdits) newDialogueCopier(untypedAsInt bool) *dialogueCopier {
	held := s.dialogueHeld()
	if s.stage == nil || len(s.DialogueNames()) == 0 {
		return nil
	}
	return &dialogueCopier{s: s, untyped: untypedAsInt, held: held, to: map[string]string{}}
}

// freeName is name with the smallest numeric suffix "_2", "_3" and on that
// names no dialogue of the map and no copy made here, cut at the front to fit
// the dialogue name check.
func (c *dialogueCopier) freeName(name string) string {
	taken := map[string]bool{}
	for _, n := range c.to {
		taken[n] = true
	}
	for k := 2; ; k++ {
		suffix := "_" + strconv.Itoa(k)
		base := name
		if len(base)+len(suffix) > 32 {
			base = base[:32-len(suffix)]
		}
		if copied := base + suffix; mod.ValidDialogueName(copied) && c.held[copied] == nil && !taken[copied] {
			return copied
		}
	}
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
	if n.InteractiveMessage(c.untyped) {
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
	for i := 0; i < len(c.order); i++ {
		d, err := c.s.ReadDialogue(c.order[i])
		if err != nil {
			return err
		}
		_, sc, err := wizardScript(m)
		if err != nil {
			return err
		}
		for _, n := range d.Nodes {
			for _, r := range n.Replies {
				for k, a := range r.Actions {
					at := nodeIndex(sc.Actions, a.ID)
					if at < 0 {
						continue
					}
					node := sc.Actions[at]
					if err := c.s.copyMessagePage(&node); err != nil {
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
		if err := writeDialogueInto(m, st, c.to[c.order[i]], d); err != nil {
			return err
		}
	}
	return nil
}
