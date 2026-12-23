package game

import (
	"strconv"

	"againrom/pkg/herokind"
	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// maxDialogueReplies is the most replies one page offers, and the number of
// reply actions the notice seam carries.
const maxDialogueReplies = ui.MaxReplies

// replyActions are the notice actions that choose reply 1..4.
var replyActions = [maxDialogueReplies]ui.NoticeAction{ui.NoticeReply1, ui.NoticeReply2, ui.NoticeReply3, ui.NoticeReply4}

// dialogueFilePath is the address a mission's dialogue file is served at: the
// mission's text folder, then dialogs/<name>.toml.
func dialogueFilePath(mission int, name string) string {
	return missionPageDirSource.at(mission).path + "dialogs/" + name + ".toml"
}

// dialogueReply is one reply a page shows: the words in the install's
// alphabet, the node it pages to (0 closes the dialogue), the compiled
// instants its outcome runs, the script variable recording a once reply
// (-1 for none) and whether it is shown greyed and not choosable.
type dialogueReply struct {
	text     string
	next     int
	instants []int32
	mark     int32
	disabled bool
	node     int
	index    int
}

// interactiveDialogue is the open dialogue's own state: the parsed file, the
// node on show and the once replies chosen since it opened, whose variable
// the world writes only when it next steps.
type interactiveDialogue struct {
	file mod.Dialogue
	node int
	done map[[2]int]bool
}

// openInteractive opens dialogue idx of the mission's compiled list on its
// first node, and reports whether there was anything to show. A file that is
// not served or does not parse shows nothing, as an event text that does not
// ship does.
func (mw *mapWorld) openInteractive(idx int) bool {
	m := mw.mission
	name := strconv.Itoa(idx)
	if m.state != nil && idx >= 0 && idx < len(m.state.Dialogues) {
		name = m.state.Dialogues[idx]
	}
	if m.state == nil || idx < 0 || idx >= len(m.state.Dialogues) || !mod.ValidDialogueName(m.state.Dialogues[idx]) {
		return mw.openNotFound(idx, name)
	}
	path := dialogueFilePath(m.number, name)
	data, err := m.src.ReadFile(path)
	if err != nil {
		return mw.openNotFound(idx, name)
	}
	file, err := mod.ParseDialogue(path, data)
	if err != nil {
		return mw.openNotFound(idx, name)
	}
	return mw.openDialogueFile(file, idx)
}

// notFoundLine is the words of the window a missing dialogue or text opens.
const notFoundLine = "DIALOG NOT FOUND"

// openNotFound opens, through the interactive dialogue window, one page in
// the main hero's name that says which dialogue or text the map names and the
// game cannot find. Only a map authored in the extended script (never an
// installed one) gets it; any other map shows nothing, as the original does.
func (mw *mapWorld) openNotFound(event int, name string) bool {
	m := mw.mission
	if m.state == nil || m.state.Map == nil {
		return false
	}
	if sc, err := m.state.Map.Script(); err != nil || !sc.Extended {
		return false
	}
	src := "[[node]]\nid = 1\nspeaker = " + strconv.Itoa(int(m.files().heroSpeaker)) + "\nen = " + strconv.Quote(notFoundLine+" "+name) + "\n"
	file, err := mod.ParseDialogue("not-found", []byte(src))
	if err != nil {
		return false
	}
	return mw.openDialogueFile(file, event)
}

// openDialogueFile shows the first node of file, the dialogue raised as event.
func (mw *mapWorld) openDialogueFile(file mod.Dialogue, idx int) bool {
	m := mw.mission
	m.open, m.kind, m.payload, m.part = true, ui.NoticeDialogue, nil, 0
	m.dialogue = &interactiveDialogue{file: file, node: file.Nodes[0].ID, done: map[[2]int]bool{}}
	m.dialogueAudience = mw.eventAudience(idx)
	m.tips, m.portrait = 0, false
	mw.view.SetDialogue(mw.nodePage())
	return true
}

// dialogueNodePortrait reports that an interactive dialogue node is drawn with
// the portrait pane: only a node that names a speaker has a face to show, so a
// node with none takes the no-portrait layout whatever the other nodes of its
// file do. The game's page and the editor's preview box both ask it, and the
// original-format message files keep their own file-wide rule.
func dialogueNodePortrait(speaks bool) bool { return speaks }

// pageReplies is the one builder of the replies a dialogue page shows, on a
// map and in a town talk, and whether they take the button's place. test
// answers whether reply i is offered and whether its condition holds. A reply
// whose condition fails is left out or, when its file says so, shown greyed.
// Two or more shown replies are a choice; one enabled reply, or the next page
// of a page with none (index -1), is the button's own; none enabled answers
// no row, and the button closes the dialogue.
func pageReplies(node mod.DialogueNode, lang string, selector int, test func(i int, r mod.DialogueReply) (offered, holds bool)) (rows []dialogueReply, choice bool) {
	enabled := 0
	for i, r := range node.Replies {
		offered, holds := test(i, r)
		if !offered || !holds && !r.Disabled {
			continue
		}
		if holds {
			enabled++
		}
		rows = append(rows, dialogueReply{text: EncodeModText(r.Text.Words(lang), selector), next: r.Next, mark: -1, disabled: !holds, node: node.ID, index: i})
	}
	if len(node.Replies) == 0 && node.Next > 0 {
		// A page with no replies goes on to its next page at the button.
		return []dialogueReply{{next: node.Next, mark: -1, node: node.ID, index: -1}}, false
	}
	if enabled == 0 {
		return nil, false
	}
	return rows, len(rows) > 1
}

// nodePage is the push for the dialogue's current node: its words and the
// replies it offers (pageReplies). A once reply already chosen is not offered.
func (mw *mapWorld) nodePage() ui.Dialogue {
	m := mw.mission
	d := m.dialogue
	node, _ := d.file.Node(d.node)
	selector := LanguageSelector(m.src)
	lang := ""
	if l, ok := locale.BySelector(selector); ok {
		lang = l.Code
	}
	aud := m.dialogueAudience
	shown := ui.Dialogue{Text: EncodeModText(node.TextFor(lang, aud.HeroFemale, aud.HeroMage), selector), Portrait: dialogueNodePortrait(node.Speaks), Speaks: node.Speaks}
	if node.Speaks {
		shown.Face, shown.FaceWindow = m.speakerFace(node.Speaker)
	}
	rows, choice := pageReplies(node, lang, selector, func(i int, r mod.DialogueReply) (offered, holds bool) {
		if r.Once && (d.done[[2]int{node.ID, i}] || mw.world.ScriptRegister(int32(r.Mark)) != 0) {
			return false, false
		}
		return true, mw.replyHolds(r)
	})
	for k := range rows {
		if rows[k].index < 0 {
			continue
		}
		r := node.Replies[rows[k].index]
		if r.Once {
			rows[k].mark = int32(r.Mark)
		}
		for _, id := range r.Do {
			if in, ok := m.state.ActionOf[uint32(id)]; ok {
				rows[k].instants = append(rows[k].instants, in)
			}
		}
	}
	m.replies = rows
	if choice {
		shown.Replies, shown.RepliesOff = replyWords(rows)
	}
	return shown
}

// replyWords are the words of rows and which of them are greyed.
func replyWords(rows []dialogueReply) (words []string, off []bool) {
	for _, r := range rows {
		words, off = append(words, r.text), append(off, r.disabled)
	}
	return words, off
}

// replyHolds reports that every condition of r holds: a hero condition is
// tested on the starting hero of the dialogue's audience by the offer rows'
// hero sets, and a condition pair is asked of the world's one pair evaluator
// through the check subscripts the script compiled. A pair naming a condition
// node the script does not have does not hold.
func (mw *mapWorld) replyHolds(r mod.DialogueReply) bool {
	aud := mw.mission.dialogueAudience
	hero := herokind.Of(aud.HeroMage, aud.HeroFemale)
	for _, c := range r.When {
		if c.Hero != "" {
			if !heroSets[c.Hero].Holds(hero) {
				return false
			}
			continue
		}
		left, lok := mw.mission.state.CheckOf[uint32(c.Left)]
		right, rok := mw.mission.state.CheckOf[uint32(c.Right)]
		if !lok || !rok || !mw.world.ConditionHolds(sim.ScriptPair{Left: left, Right: right, Cmp: int32(c.Cmp), Used: true}) {
			return false
		}
	}
	return true
}

// chooseReply is the player's pick of reply k (from 1) of the open page. A
// disabled reply is not choosable. The outcome is queued as commands, one
// run-instant for each action and one set-variable for a once reply's mark,
// then the dialogue pages to the reply's node or closes.
func (mw *mapWorld) chooseReply(k int) {
	m := mw.mission
	if k < 1 || k > len(m.replies) || m.dialogue == nil || m.replies[k-1].disabled {
		return
	}
	r := m.replies[k-1]
	for _, in := range r.instants {
		mw.pending = append(mw.pending, sim.RunInstant(in))
	}
	if r.mark >= 0 {
		mw.pending = append(mw.pending, sim.SetVariable(r.mark, 1))
		m.dialogue.done[[2]int{r.node, r.index}] = true
	}
	if _, ok := m.dialogue.file.Node(r.next); ok && r.next > 0 {
		m.dialogue.node = r.next
		mw.view.PageDialogue(mw.nodePage())
		return
	}
	mw.raiseMissionTip()
	mw.settleNotices(messageAcknowledge)
}
