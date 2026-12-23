package game

import (
	"bytes"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// The map's interactive dialogues. The workspace holds each dialogue file's
// bytes; the project's drafts and every save follow it as they follow the
// labels. A reply's condition and outcome are nodes of the map's script that
// no trigger names: the dialogue file names them, so a write keeps them and
// a rewrite deletes the ones it leaves unnamed.

// dialogueFiles is the live dialogue files of w by name.
func (w *editorWorkspaceState) dialogueFiles() map[string][]byte {
	if w == nil {
		return nil
	}
	var out map[string][]byte
	for name, b := range w.Dialogues {
		if b == nil {
			continue
		}
		if out == nil {
			out = map[string][]byte{}
		}
		out[name] = bytes.Clone(b)
	}
	return out
}

// modDiskBytes is the file rel of the open mod's folder, nil when there is none.
func (s *mapInspectionEdits) modDiskBytes(rel string) []byte {
	if s.inspector == nil || s.inspector.mod == nil {
		return nil
	}
	b, _, err := mod.ReadInside(s.inspector.mod.dir, rel)
	if err != nil {
		return nil
	}
	return b
}

// syncDialogueDrafts puts each dialogue of dialogues into the project's
// drafts under folder, a draft that equals the file in the mod folder left
// out, and a removed dialogue as a removal when the mod folder holds it.
func (s *mapInspectionEdits) syncDialogueDrafts(d *editorModDocument, folder string, dialogues map[string][]byte) {
	for name, b := range dialogues {
		rel := path.Join(folder, name+".toml")
		disk := s.modDiskBytes(rel)
		switch {
		case b == nil && disk != nil:
			d.Files[rel] = nil
		case b == nil:
			delete(d.Files, rel)
		case bytes.Equal(disk, b):
			delete(d.Files, rel)
		case !bytes.Equal(d.Files[rel], b):
			d.Files[rel] = bytes.Clone(b)
		}
	}
}

// openDialogues reads the dialogue files of the map of source into w: the
// folder next to the map file on the host, under the project's drafts filed
// at the open map's own place (editorModDocument.ownMap), through the one
// reader of a dialogue folder (mod.DialogueFolder). A draft of another
// mission's place never enters; a folder that cannot be read leaves a note.
func (s *mapInspectionEdits) openDialogues(w *editorWorkspaceState, source string) {
	x := s.inspector
	var dir, folder, under string
	if p, ok := mapHostPath(ui.ParseMapSource(source), x.archives); ok && source != "" {
		at := mod.MissionPlace{Map: p}.Dialogs()
		dir, folder = filepath.Dir(at), filepath.Base(at)
	}
	var drafts map[string][]byte
	if d := w.Project; d != nil {
		if own := d.ownMap(); own != "" {
			drafts, under = d.Files, mod.MissionPlace{Map: own}.Dialogs()
		}
	}
	if folder == "" && under == "" {
		return
	}
	files, err := mod.DialogueFolder(dir, folder, drafts, under, folder, 0)
	if err != nil {
		s.openNote = fmt.Sprintf(words.For(x.pageLanguage()).Text("editor.dialogues.unread"), x.inLanguage(err))
	}
	w.Dialogues = nil
	for name, b := range files {
		if w.Dialogues == nil {
			w.Dialogues = map[string][]byte{}
		}
		w.Dialogues[name] = bytes.Clone(b)
	}
}

// dialogueHeld is the dialogues a read or a write sees: the stage's while a
// change is under way, else the workspace's.
func (s *mapInspectionEdits) dialogueHeld() map[string][]byte {
	if s.stage != nil && s.stage.next != nil {
		return s.stage.next.Dialogues
	}
	if s.prepareWorkspace() != nil || s.workspace == nil {
		return nil
	}
	return s.workspace.Dialogues
}

// DialogueNames are the dialogues of the map, in name order.
func (s *mapInspectionEdits) DialogueNames() []string {
	var out []string
	for name, b := range s.dialogueHeld() {
		if b != nil {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// DialogueVoices are the install paths of the open mod's WAV files under
// files/, each once, sorted; the project's drafts and removals count.
func (s *mapInspectionEdits) DialogueVoices() []string {
	x := s.inspector
	if x == nil || x.mod == nil {
		return nil
	}
	d, err := s.projectOrOpen()
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for name, b := range d.Files {
		rest, ok := strings.CutPrefix(name, mod.FilesDir+"/")
		_, address, two := strings.Cut(rest, "/")
		if kind, sound := mod.InstallFileKind(address); !ok || !two || b == nil || !sound || kind != mod.FileSound || !mod.ValidVoice(address) || seen[mod.FoldAddress(address)] {
			continue
		}
		seen[mod.FoldAddress(address)] = true
		out = append(out, address)
	}
	slices.Sort(out)
	return out
}

// ImportVoice imports the host file source as a sound of the open mod's
// files under sfx/voice, in the common folder, and answers its install
// path: the Files page's one import writes it as one step of the mod.
func (s *mapInspectionEdits) ImportVoice(source string) (_ string, _ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	x := s.inspector
	if err := s.prepareWorkspace(); err != nil {
		return "", nil, err
	}
	if err := s.modPageGate(); err != nil {
		return "", nil, err
	}
	source = strings.TrimSpace(source)
	if x.mod == nil || source == "" {
		return "", nil, wordErr("editor.dialogue.err.novoice")
	}
	address := mod.VoiceFolder + modAssetName(source)
	if !mod.ValidVoice(address) {
		return "", nil, wordErr("editor.dialogue.err.novoice")
	}
	rel := mod.FilesDir + "/" + mod.CommonFiles + "/" + address
	check := func(data []byte) error {
		if _, err := mod.DraftInstallFile(x.mod.id, rel, data); err != nil {
			return err
		}
		return modSoundError(data)
	}
	data, err := x.hostFileBytes(source, mod.MaxInstallFileBytes, check, wordErr("editor.dialogue.err.novoicefile", source))
	if err != nil {
		return "", nil, err
	}
	im := pageImport{files: []modDraftFile{{rel, data}}}
	rels, doc, err := s.importModFiles(nil, im, false, func() (*ui.InspectionDocument, error) {
		_, d, err := s.ImportVoice(source)
		return d, err
	})
	if err != nil || len(rels) == 0 {
		return "", nil, err
	}
	if address = voiceAddress(rels[0]); address == "" {
		return "", nil, wordErr("editor.dialogue.err.novoice")
	}
	return address, doc, nil
}

// voiceAddress is the install path of a file of the mod under files/, "" for
// a file outside it.
func voiceAddress(rel string) string {
	rest, ok := strings.CutPrefix(rel, mod.FilesDir+"/")
	if !ok {
		return ""
	}
	_, address, two := strings.Cut(rest, "/")
	if !two {
		return ""
	}
	return address
}

// ReadDialogue is dialogue name; every node a reply names is kept as it stands.
func (s *mapInspectionEdits) ReadDialogue(name string) (_ ui.DialogueData, said error) {
	defer s.worded(&said)
	d, err := readDialogue(s.dialogueHeld(), name)
	return s.numbers().marks(d), err
}

// readDialogue is dialogue name of the held dialogue files.
func readDialogue(held map[string][]byte, name string) (ui.DialogueData, error) {
	b := held[name]
	if b == nil {
		return ui.DialogueData{}, wordErr("editor.dialogue.err.missing", name)
	}
	f, err := mod.ParseDialogue(name+".toml", b)
	if err != nil {
		return ui.DialogueData{}, err
	}
	var out ui.DialogueData
	for _, n := range f.Nodes {
		node := ui.DialogueNodeData{ID: n.ID, Name: n.Name, Text: maps.Clone(n.Text), Speaks: n.Speaks, Speaker: n.Speaker, Next: n.Next, Voice: n.Voice}
		for k, v := range n.Variants {
			if node.Variants == nil {
				node.Variants = map[string]map[string]string{}
			}
			node.Variants[k] = maps.Clone(v)
		}
		for _, r := range n.Replies {
			reply := ui.DialogueReplyData{Text: maps.Clone(r.Text), Next: r.Next, Once: r.Once, Mark: r.Mark, Disabled: r.Disabled}
			for _, c := range r.When {
				if c.Hero != "" {
					reply.Pairs = append(reply.Pairs, ui.WizardPair{Hero: c.Hero})
					continue
				}
				reply.Pairs = append(reply.Pairs, ui.WizardPair{Left: ui.WizardNode{ID: uint32(c.Left), Keep: true},
					Right: ui.WizardNode{ID: uint32(c.Right), Keep: true}, Cmp: uint32(c.Cmp)})
			}
			for _, id := range r.Do {
				reply.Actions = append(reply.Actions, ui.WizardNode{ID: uint32(id), Keep: true})
			}
			node.Replies = append(node.Replies, reply)
		}
		out.Nodes = append(out.Nodes, node)
	}
	return out, nil
}

// dialogueRefs counts the node ids the dialogue files name: conditions by
// the pairs, actions by the outcomes.
func dialogueRefs(files map[string][]byte, skip string) (conds, acts map[uint32]int) {
	conds, acts = map[uint32]int{}, map[uint32]int{}
	for name, b := range files {
		if name == skip || b == nil {
			continue
		}
		f, err := mod.ParseDialogue(name+".toml", b)
		if err != nil {
			continue
		}
		for _, n := range f.Nodes {
			for _, r := range n.Replies {
				for _, c := range r.When {
					if c.Hero != "" {
						continue
					}
					conds[uint32(c.Left)]++
					conds[uint32(c.Right)]++
				}
				for _, id := range r.Do {
					acts[uint32(id)]++
				}
			}
		}
	}
	return conds, acts
}

// dialogueGone are the nodes file f names.
func dialogueGone(f mod.Dialogue) []goneNode {
	var out []goneNode
	for _, n := range f.Nodes {
		for _, r := range n.Replies {
			for _, c := range r.When {
				if c.Hero != "" {
					continue
				}
				out = append(out, goneNode{true, uint32(c.Left)}, goneNode{true, uint32(c.Right)})
			}
			for _, id := range r.Do {
				out = append(out, goneNode{false, uint32(id)})
			}
		}
	}
	return out
}

// toFile is d as a dialogue file with ids for its nodes' references already
// written: pairs and actions are the ids their nodes have now.
func toDialogue(name string, d ui.DialogueData, pairs [][][]mod.DialogueCondition, outs [][][]int) mod.Dialogue {
	f := mod.Dialogue{File: name + ".toml"}
	for i, n := range d.Nodes {
		node := mod.DialogueNode{ID: n.ID, Name: n.Name, Text: mod.DialogueText(maps.Clone(n.Text)), Speaks: n.Speaks, Speaker: n.Speaker, Next: n.Next, Voice: n.Voice}
		for k, v := range n.Variants {
			if node.Variants == nil {
				node.Variants = map[string]mod.DialogueText{}
			}
			node.Variants[k] = mod.DialogueText(maps.Clone(v))
		}
		for k, r := range n.Replies {
			reply := mod.DialogueReply{Text: mod.DialogueText(maps.Clone(r.Text)), Next: r.Next, Once: r.Once, Mark: r.Mark, Disabled: r.Disabled}
			if pairs != nil {
				reply.When, reply.Do = pairs[i][k], outs[i][k]
			}
			node.Replies = append(node.Replies, reply)
		}
		f.Nodes = append(f.Nodes, node)
	}
	return f
}

// dialogueIssueWords is the word key of each check's refusal.
var dialogueIssueWords = map[mod.DialogueRule]string{
	mod.RuleNoNode:      "editor.dialogue.check.nonode",
	mod.RuleReplies:     "editor.dialogue.check.five",
	mod.RuleNextMissing: "editor.dialogue.check.next",
	mod.RuleNameEmpty:   "editor.dialogue.check.nameempty",
	mod.RuleNameTwice:   "editor.dialogue.check.nametwice",
	mod.RuleNoText:      "editor.dialogue.check.notext",
}

// DialogueIssues are the file checks of d; a once mark is any number, for
// which the write finds a cell.
func (s *mapInspectionEdits) DialogueIssues(d ui.DialogueData) []ui.DialogueIssue {
	return replyIssues(dialogueIssues(d), d, "editor.dialogue.check.maptalk", func(r ui.DialogueReplyData) bool { return r.Talk != (ui.DialogueTalkReply{}) })
}

// replyIssues is out with rule broken at each node of d with a reply that is
// foreign to the dialogue's folder.
func replyIssues(out []ui.DialogueIssue, d ui.DialogueData, rule string, foreign func(ui.DialogueReplyData) bool) []ui.DialogueIssue {
	for _, n := range d.Nodes {
		if slices.ContainsFunc(n.Replies, foreign) {
			label := n.Name
			if label == "" {
				label = "#" + strconv.Itoa(n.ID)
			}
			out = append(out, ui.DialogueIssue{Rule: rule, Node: label})
		}
	}
	return out
}

// dialogueIssues are the file checks of d.
func dialogueIssues(d ui.DialogueData) []ui.DialogueIssue {
	var out []ui.DialogueIssue
	f := toDialogue("", d, nil, nil)
	for _, i := range mod.CheckDialogue(f, f.NamedNodes()) {
		out = append(out, ui.DialogueIssue{Rule: dialogueIssueWords[i.Rule], Node: i.Node, Reply: i.Reply, Other: i.Other})
	}
	return out
}

// FreeMark is a number that neither the map nor d, which is being written,
// names, -1 when no cell is left for one more.
func (s *mapInspectionEdits) FreeMark(d ui.DialogueData) int {
	v := s.numbers()
	if v == nil {
		return -1
	}
	if mark, ok := v.fresh(dialogueNumbers(d)); ok {
		return int(mark)
	}
	return -1
}

// DialogueUsers are the names of the triggers whose actions start the
// dialogue, a trigger with no name by its number.
func (s *mapInspectionEdits) DialogueUsers(name string) []ui.DialogueUser {
	if s.model == nil {
		return nil
	}
	_, sc, err := wizardScript(s.model)
	if err != nil {
		return nil
	}
	return dialogueUsers(sc, name, s.model.Profile().UntypedAsInt)
}

func dialogueUsers(sc alm.Script, name string, untypedAsInt bool) []ui.DialogueUser {
	starts := map[uint32]bool{}
	for _, a := range sc.Actions {
		if a.InteractiveMessage(untypedAsInt) && a.Label == name {
			starts[a.ID] = true
		}
	}
	var out []ui.DialogueUser
	for i, t := range sc.Triggers {
		var acts []uint32
		for _, id := range t.Acts {
			if starts[id] && !slices.Contains(acts, id) {
				acts = append(acts, id)
			}
		}
		if len(acts) > 0 {
			label := t.Name
			if label == "" {
				label = "#" + strconv.Itoa(i+1)
			}
			out = append(out, ui.DialogueUser{Trigger: label, Index: i, Actions: acts})
		}
	}
	return out
}

// WriteDialogue writes dialogue name and every node its replies name as one
// edit; the file reads back equal through the loader.
func (s *mapInspectionEdits) WriteDialogue(name string, d ui.DialogueData) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	return s.writeDialogue(nil, name, d)
}

// WriteDialogueFor writes the dialogue as WriteDialogue does and the owner's
// trigger as the plan holds it, whose action starts the dialogue, as one edit.
func (s *mapInspectionEdits) WriteDialogueFor(owner ui.InspectionMessageOwner, name string, d ui.DialogueData) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	plan := owner.Trigger
	if plan == nil || owner.Kind != ui.KindTrigger || owner.Action < 0 || owner.Action >= len(plan.Actions) {
		return nil, wordErr("editor.message.unavailable")
	}
	return s.writeDialogue(plan, name, d)
}

func (s *mapInspectionEdits) writeDialogue(plan *ui.WizardTrigger, name string, d ui.DialogueData) (*ui.InspectionDocument, error) {
	if err := s.admitDialogue(s.dialogueHeld(), name, d, s.DialogueIssues(d)); err != nil {
		return nil, err
	}
	return s.change(func(m *mapedit.Editor) (bool, error) {
		st, err := s.stage.workspace()
		if err != nil {
			return false, err
		}
		mark := m.Mark()
		if err := writeDialogueInto(m, s.numbers(), st, name, d); err != nil {
			return false, err
		}
		if plan != nil {
			if err := writeWizardTrigger(m, s.numbers(), *plan); err != nil {
				return false, err
			}
		}
		m.Squash(mark)
		return m.Mark() != mark, nil
	})
}

// admitDialogue is the one check of a dialogue write into either folder: the
// name, the folder's file checks (issues) and the boxes; held are the
// folder's files.
func (s *mapInspectionEdits) admitDialogue(held map[string][]byte, name string, d ui.DialogueData, issues []ui.DialogueIssue) error {
	if !mod.ValidDialogueName(name) {
		return wordErr("editor.dialogue.err.name")
	}
	if len(issues) != 0 {
		return wordErr("editor.dialogue.err.refused")
	}
	return s.dialogueFit(held, name, d)
}

// dialogueFit refuses d when a text of a node, in the editor's language, needs
// more lines than the box the game draws that node in: the speaker's pane when
// any node of the file has a speaker, and the node's replies under the text.
// A node left as the stored file holds it, in a box that stands, is not the
// author's change to refuse. held are the files of d's folder.
func (s *mapInspectionEdits) dialogueFit(held map[string][]byte, name string, d ui.DialogueData) error {
	if s.inspector == nil || s.inspector.font == nil {
		return nil
	}
	lang := words.For(s.inspector.pageLanguage()).Lang()
	var stored ui.DialogueData
	if _, ok := held[name]; ok {
		stored, _ = readDialogue(held, name)
	}
	boxOf := func(data ui.DialogueData, n ui.DialogueNodeData) ui.MessageBox {
		box := ui.MessageBox{Portrait: dialogueNodePortrait(n.Speaks)}
		if len(n.Replies) > 0 {
			for _, r := range n.Replies {
				box.Replies = append(box.Replies, r.Text[lang])
			}
		}
		return box
	}
	for _, n := range d.Nodes {
		box := boxOf(d, n)
		var old *ui.DialogueNodeData
		for k := range stored.Nodes {
			if stored.Nodes[k].ID == n.ID {
				old = &stored.Nodes[k]
			}
		}
		texts := map[string]string{"": n.Text[lang]}
		for key, v := range n.Variants {
			texts[key] = v[lang]
		}
		keys := make([]string, 0, len(texts))
		for key := range texts {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			if old != nil {
				was := old.Text[lang]
				if key != "" {
					was = old.Variants[key][lang]
				}
				if partUnchanged(reflect.DeepEqual(boxOf(stored, *old), box), []string{was}, texts[key]) {
					continue
				}
			}
			measured := box
			measured.Replies = nil
			for _, r := range box.Replies {
				measured.Replies = append(measured.Replies, s.inspector.faceEncode(r))
			}
			if used, limit := ui.MessageBoxFit(s.inspector.font, s.inspector.faceEncode(texts[key]), measured); used > limit && limit > 0 {
				label := n.Name
				if label == "" {
					label = "#" + strconv.Itoa(n.ID)
				}
				return wordErr("editor.dialogue.err.toolong", label, used, limit)
			}
		}
	}
	return nil
}

// writeDialogueInto writes the nodes of d into m and the file, whose once
// marks are the cells of the numbers d has, into st.
func writeDialogueInto(m *mapedit.Editor, vars *variableNumbers, st *editorWorkspaceState, name string, d ui.DialogueData) error {
	_, sc, err := wizardScript(m)
	if err != nil {
		return err
	}
	condRefs, actRefs := wizardRefs(sc)
	otherConds, otherActs := dialogueRefs(st.Dialogues, name)
	for id, n := range otherConds {
		condRefs[id] += n
	}
	for id, n := range otherActs {
		actRefs[id] += n
	}
	planned := map[[2]uint32]int{}
	var gone []goneNode
	if old := st.Dialogues[name]; old != nil {
		if f, err := mod.ParseDialogue(name+".toml", old); err == nil {
			gone = dialogueGone(f)
			for _, g := range gone {
				family := uint32(0)
				if g.condition {
					family = 1
				}
				planned[[2]uint32{family, g.id}] += 0x100
				if g.condition {
					condRefs[g.id]++
				} else {
					actRefs[g.id]++
				}
			}
		}
	}
	for _, n := range d.Nodes {
		for _, r := range n.Replies {
			for _, p := range r.Pairs {
				if p.Hero != "" {
					continue
				}
				planned[[2]uint32{1, p.Left.ID}]++
				planned[[2]uint32{1, p.Right.ID}]++
			}
			for _, a := range r.Actions {
				planned[[2]uint32{0, a.ID}]++
			}
		}
	}
	pairs := make([][][]mod.DialogueCondition, len(d.Nodes))
	outs := make([][][]int, len(d.Nodes))
	for i, n := range d.Nodes {
		pairs[i], outs[i] = make([][]mod.DialogueCondition, len(n.Replies)), make([][]int, len(n.Replies))
		for k, r := range n.Replies {
			if most := scriptprofile.Extended; len(r.Pairs) > most.Pairs || len(r.Actions) > most.Actions {
				return wordErr("editor.dialogue.err.rows", most.Pairs, most.Actions)
			}
			for j, p := range r.Pairs {
				if p.Hero != "" {
					pairs[i][k] = append(pairs[i][k], mod.DialogueCondition{Hero: p.Hero})
					continue
				}
				var ids [2]uint32
				for side, n := range []ui.WizardNode{p.Left, p.Right} {
					if ids[side], err = wizardNode(m, vars, true, n, condRefs, planned); err != nil {
						return wordErr("editor.err.condition", j+1, err)
					}
				}
				pairs[i][k] = append(pairs[i][k], mod.DialogueCondition{Left: int(ids[0]), Right: int(ids[1]), Cmp: int(p.Cmp)})
			}
			for j, a := range r.Actions {
				id, err := wizardNode(m, vars, false, a, actRefs, planned)
				if err != nil {
					return wordErr("editor.err.action", j+1, err)
				}
				outs[i][k] = append(outs[i][k], int(id))
			}
		}
	}
	f := toDialogue(name, d, pairs, outs)
	for i := range f.Nodes {
		for k := range f.Nodes[i].Replies {
			if r := &f.Nodes[i].Replies[k]; r.Once {
				cell, err := vars.take(uint32(r.Mark), vars.room(vars.was, vars.limits))
				if err != nil {
					return err
				}
				r.Mark = int(cell)
			}
		}
	}
	b, err := mod.WriteDialogue(f)
	if err != nil {
		return err
	}
	if st.Dialogues == nil {
		st.Dialogues = map[string][]byte{}
	}
	st.Dialogues[name] = b
	return dropDialogueNodes(m, vars, st, gone)
}

// dropDialogueNodes deletes the nodes of gone that no trigger and no
// dialogue of st names now.
func dropDialogueNodes(m *mapedit.Editor, vars *variableNumbers, st *editorWorkspaceState, gone []goneNode) error {
	conds, acts := dialogueRefs(st.Dialogues, "")
	return dropNodes(m, vars, gone, func(g goneNode) bool {
		if g.condition {
			return conds[g.id] != 0
		}
		return acts[g.id] != 0
	})
}

// RemoveDialogue deletes dialogue name and the nodes only it names; a
// dialogue a trigger starts is refused, naming the triggers.
func (s *mapInspectionEdits) RemoveDialogue(name string) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	if users := s.DialogueUsers(name); len(users) != 0 {
		return nil, wordErr("editor.dialogue.err.used", name, ui.DialogueUsersText(users))
	}
	return s.change(func(m *mapedit.Editor) (bool, error) {
		st, err := s.stage.workspace()
		if err != nil {
			return false, err
		}
		old := st.Dialogues[name]
		if old == nil {
			return false, nil
		}
		var gone []goneNode
		if f, err := mod.ParseDialogue(name+".toml", old); err == nil {
			gone = dialogueGone(f)
		}
		st.Dialogues[name] = nil
		mark := m.Mark()
		if err := dropDialogueNodes(m, s.numbers(), st, gone); err != nil {
			return false, err
		}
		m.Squash(mark)
		return m.Mark() != mark, nil
	})
}

// DialogueFolder is the dialogue host of the open mod's own dialogue folder
// (mod.ModDialogs), whose files are the talks of the towns file's tavern
// rows; a mod folder open and ready holds it.
func (s *mapInspectionEdits) DialogueFolder(folder string) (ui.InspectionDialogues, bool) {
	if folder != mod.ModDialogs || !s.modPageHolds() || s.workspace.Project == nil {
		return nil, false
	}
	return modTalkFolder{s}, true
}

// modTalkFolder is the mod's own dialogue folder as the dialogue window and
// tools edit it: read through the one reader of a dialogue folder with the
// project's drafts over it, written as the project's drafts
// (syncDialogueDrafts) in one step of the mod workspace. Its replies are a
// town talk's (ui.InspectionTalkReplies); the offer rows that name a
// dialogue are its users.
type modTalkFolder struct{ s *mapInspectionEdits }

// talkFiles are the files of the mod's own dialogue folder in the draft w.
func (s *mapInspectionEdits) talkFiles(w *editorWorkspaceState) (map[string][]byte, error) {
	if s.inspector.mod == nil || w == nil || w.Project == nil {
		return nil, nil
	}
	return mod.DialogueFolder(s.inspector.mod.dir, mod.ModDialogs, w.Project.Files, mod.ModDialogs, mod.ModDialogs, 0)
}

// talkNames are the names of the files of the mod's own dialogue folder in
// the draft w, sorted.
func (s *mapInspectionEdits) talkNames(w *editorWorkspaceState) []string {
	files, _ := s.talkFiles(w)
	return slices.Sorted(maps.Keys(files))
}

// held is the folder's files as a write sees them.
func (f modTalkFolder) held() (map[string][]byte, error) {
	if err := f.s.prepareWorkspace(); err != nil {
		return nil, err
	}
	return f.s.talkFiles(f.s.workspace)
}

func (f modTalkFolder) DialogueNames() []string {
	if f.s.prepareWorkspace() != nil {
		return nil
	}
	return f.s.talkNames(f.s.workspace)
}

func (f modTalkFolder) ReadDialogue(name string) (ui.DialogueData, error) {
	files, err := f.held()
	if err != nil {
		return ui.DialogueData{}, err
	}
	d, err := readDialogue(files, name)
	if err != nil {
		return d, err
	}
	file, err := mod.ParseDialogue(name+".toml", files[name])
	if err != nil {
		return d, err
	}
	for i, n := range file.Nodes {
		for k, r := range n.Replies {
			d.Nodes[i].Replies[k].Pairs, d.Nodes[i].Replies[k].Talk = nil, talkReplyData(r)
		}
	}
	return d, nil
}

// talkReplyData is the town talk's part of r as the dialogue window and the
// tools hold it.
func talkReplyData(r mod.DialogueReply) ui.DialogueTalkReply {
	t := ui.DialogueTalkReply{Take: r.Take}
	if len(r.When) > 0 {
		t.When = r.WhenText()
	}
	if len(r.Set) > 0 {
		t.Set = r.SetText()
	}
	return t
}

func (f modTalkFolder) WriteDialogue(name string, d ui.DialogueData) (_ *ui.InspectionDocument, said error) {
	s := f.s
	defer s.worded(&said)
	files, err := f.held()
	if err != nil {
		return nil, err
	}
	if err := s.admitDialogue(files, name, d, f.DialogueIssues(d)); err != nil {
		return nil, err
	}
	file := toDialogue(name, d, nil, nil)
	for i, n := range d.Nodes {
		for k, r := range n.Replies {
			held, err := mod.ReadReplyLists(r.Talk.When, r.Talk.Set)
			if err != nil {
				return nil, err
			}
			to := &file.Nodes[i].Replies[k]
			to.Take, to.When, to.Set = r.Talk.Take, held.When, held.Set
		}
	}
	b, err := mod.WriteDialogue(file)
	if err != nil {
		return nil, err
	}
	return f.put(name, b)
}

// put makes the folder's file name b, nil none, as one step of the mod.
func (f modTalkFolder) put(name string, b []byte) (*ui.InspectionDocument, error) {
	return f.s.changeWorkspace(func(w *editorWorkspaceState) error {
		f.s.syncDialogueDrafts(w.Project, mod.ModDialogs, map[string][]byte{name: b})
		return nil
	})
}

func (f modTalkFolder) WriteDialogueFor(ui.InspectionMessageOwner, string, ui.DialogueData) (_ *ui.InspectionDocument, said error) {
	defer f.s.worded(&said)
	return nil, wordErr("editor.message.unavailable")
}

func (f modTalkFolder) RemoveDialogue(name string) (_ *ui.InspectionDocument, said error) {
	defer f.s.worded(&said)
	if users := f.DialogueUsers(name); len(users) != 0 {
		rows := make([]string, len(users))
		for i, u := range users {
			rows[i] = u.Trigger
		}
		return nil, wordErr("editor.dialogue.err.talkused", name, strings.Join(rows, ", "))
	}
	return f.put(name, nil)
}

// DialogueUsers are the tavern rows that name the dialogue as their talk,
// each by its row key on the Towns page.
func (f modTalkFolder) DialogueUsers(name string) []ui.DialogueUser {
	s := f.s
	book := s.townsBook()
	if book == nil || s.prepareWorkspace() != nil {
		return nil
	}
	offers, err := s.townOffers(s.workspace)
	if err != nil {
		return nil
	}
	var out []ui.DialogueUser
	for _, r := range offers.shown {
		if r.Talk.Name == name {
			key := strings.TrimSuffix(townsOfferName(book.offerTable().Key(r)), ".")
			out = append(out, ui.DialogueUser{Trigger: key, Index: -1, Actions: []uint32{}})
		}
	}
	return out
}

// DialogueIssues are the file checks of d and each page whose replies use a
// map's script, which a talk in town has not.
func (f modTalkFolder) DialogueIssues(d ui.DialogueData) []ui.DialogueIssue {
	return replyIssues(dialogueIssues(d), d, "editor.dialogue.check.talkmap", func(r ui.DialogueReplyData) bool {
		return r.Once || len(r.Pairs) > 0 || len(r.Actions) > 0
	})
}

func (f modTalkFolder) FreeMark(ui.DialogueData) int { return -1 }

func (f modTalkFolder) DialogueVoices() []string { return f.s.DialogueVoices() }

func (f modTalkFolder) ImportVoice(source string) (string, *ui.InspectionDocument, error) {
	return f.s.ImportVoice(source)
}
