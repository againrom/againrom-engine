package game

import (
	"slices"
	"strconv"

	"againrom/pkg/herokind"
	"againrom/pkg/locale"
	"againrom/pkg/mapload"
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

// dialogueReply is one row of a page: the words in the install's alphabet,
// the node it leads to (0 ends the talk), whether it is shown greyed and not
// choosable, and its place in the node's replies, -1 for the next page of a
// page with none.
type dialogueReply struct {
	text     string
	next     int
	disabled bool
	index    int
}

// talkWalk is the one walk of a talk whose pages offer replies, on a map and
// in a town. Page n of the talk is nodes[n-1], the first node's page 1. The
// place gives its rules: holds tests one condition of a reply, spent that a
// once reply was chosen in an earlier opening, and chosen makes the changes
// of the reply the player takes.
type talkWalk struct {
	nodes    []mod.DialogueNode
	selector int
	lang     string
	holds    func(mod.DialogueCondition) bool
	spent    func(mod.DialogueReply) bool
	chosen   func(mod.DialogueReply)

	// at is the shown node, rows its replies as shown and choice whether
	// they take the button's place; seen are the nodes shown since the last
	// reply, so that pages without replies that lead round end the talk; shown
	// are all the nodes shown since it opened; done are the replies taken since
	// then, by node and place.
	at     int
	rows   []dialogueReply
	choice bool
	seen   map[int]bool
	shown  map[int]bool
	done   map[[2]int]bool

	// watch is a talk another player answers: a page that offers replies shows
	// none, and its button ends the talk. replied is that a reply was chosen,
	// answered that one was sent.
	watch, replied, answered bool
	// event is the dialogue the walk was opened for.
	event int32
}

// newTalkWalk is the walk of nodes in the language of src, before its place
// gives it rules.
func newTalkWalk(src entrySource, nodes []mod.DialogueNode) *talkWalk {
	w := &talkWalk{nodes: nodes, seen: map[int]bool{}, shown: map[int]bool{}, done: map[[2]int]bool{}}
	w.selector, w.lang = talkLanguage(src)
	return w
}

// talkLanguage is the text selector of an install and its language code.
func talkLanguage(src entrySource) (selector int, lang string) {
	selector = LanguageSelector(src)
	l, _ := locale.BySelector(selector)
	return selector, l.Code
}

// asks reports that some page of the talk offers replies.
func (w *talkWalk) asks() bool { return w != nil && nodesAsk(w.nodes) }

// nodesAsk is asks of a talk not opened yet.
func nodesAsk(nodes []mod.DialogueNode) bool {
	return slices.ContainsFunc(nodes, func(n mod.DialogueNode) bool { return len(n.Replies) != 0 })
}

// takes reports that a reply of the talk takes the mission of its row.
func (w *talkWalk) takes() bool {
	return w != nil && slices.ContainsFunc(w.nodes, mod.DialogueNode.Takes)
}

// show puts page n on show with its replies as the campaign or the map stands
// now. A reply whose condition fails is left out or, when its file says so,
// shown greyed; a once reply already taken is left out. Two or more shown
// replies are a choice; one enabled reply, or the next page of a page with
// none, is the button's own; none enabled leaves no row, and the button ends
// the talk.
func (w *talkWalk) show(n int) {
	w.rows, w.choice = nil, false
	if n < 1 || n > len(w.nodes) {
		return
	}
	w.at = n - 1
	node := w.nodes[w.at]
	w.seen[node.ID], w.shown[node.ID] = true, true
	if len(node.Replies) == 0 {
		if node.Next > 0 {
			w.rows = []dialogueReply{{next: node.Next, index: -1}}
		}
		return
	}
	if w.watch {
		return
	}
	enabled := false
	for i, r := range node.Replies {
		if w.used(node, i) {
			continue
		}
		holds := w.met(r)
		if holds || r.Disabled {
			enabled = enabled || holds
			w.rows = append(w.rows, dialogueReply{text: EncodeModLines(r.Text.Words(w.lang), w.selector), next: r.Next, disabled: !holds, index: i})
		}
	}
	if !enabled {
		w.rows = nil
	}
	w.choice = len(w.rows) > 1
}

// used reports that reply i of node was offered once and is taken.
func (w *talkWalk) used(node mod.DialogueNode, i int) bool {
	r := node.Replies[i]
	return r.Once && (w.done[[2]int{node.ID, i}] || w.spent(r))
}

// met reports that every condition of r holds.
func (w *talkWalk) met(r mod.DialogueReply) bool {
	return !slices.ContainsFunc(r.When, func(c mod.DialogueCondition) bool { return !w.holds(c) })
}

// trapped reports replies from which, as things stand, none leads to an end
// of the talk. A reply that changes something and was not taken yet may
// still open one, so the talk is not given up before it. The player leaves a
// trapped talk as he leaves a page without a choice, and it ends with no
// answer: nothing is done and no reply is marked as taken (DIV-4998).
func (w *talkWalk) trapped() bool {
	if w == nil || len(w.rows) == 0 || w.rows[0].index < 0 {
		return false
	}
	fresh := false
	ends := mod.Dialogue{Nodes: w.nodes}.CanEnd(w.nodes[w.at].ID, func(n mod.DialogueNode, i int) bool {
		r := n.Replies[i]
		if w.used(n, i) || !w.met(r) {
			return false
		}
		fresh = fresh || !w.done[[2]int{n.ID, i}] && (len(r.Do) > 0 || len(r.Set) > 0 || r.Take)
		return true
	})
	return !ends && !fresh
}

// words are the words of a page's choice and which of them are greyed, nil
// for a page the button leaves.
func (w *talkWalk) words() (words []string, off []bool) {
	if w == nil || !w.choice {
		return nil, nil
	}
	for _, r := range w.rows {
		words, off = append(words, r.text), append(off, r.disabled)
	}
	return words, off
}

// offers reports that the shown page is a choice whose row k (from 1) the
// player can take.
func (w *talkWalk) offers(k int) bool {
	return w != nil && w.choice && k >= 1 && k <= len(w.rows) && !w.rows[k-1].disabled
}

// follow takes row k (from 1) of the shown page, the button's being row 1,
// and answers the page it leads to, 0 for the end of the talk. The one reply of
// a trapped page is not taken back to a page the player has read: it ends the
// talk as Escape ends a trapped choice.
func (w *talkWalk) follow(k int) int {
	if k > len(w.rows) {
		return 0
	}
	row := w.rows[k-1]
	if !w.choice && w.shown[row.next] && w.trapped() {
		return 0
	}
	if row.index >= 0 {
		n := w.nodes[w.at]
		reply := n.Replies[row.index]
		// Asked at the click too: a page turn alone sends no command to ask it.
		if !w.met(reply) {
			return w.at + 1
		}
		clear(w.seen)
		w.done[[2]int{n.ID, row.index}] = true
		w.chosen(reply)
	}
	if row.next == 0 || w.seen[row.next] {
		return 0
	}
	return slices.IndexFunc(w.nodes, func(n mod.DialogueNode) bool { return n.ID == row.next }) + 1
}

// openInteractive opens dialogue idx of the mission's compiled list on its
// first node, and reports whether there was anything to show. A file that is
// not served or does not parse shows nothing, as an event text that does not
// ship does.
func (mw *mapWorld) openInteractive(idx int) bool {
	if !mw.takeRaise(mapload.InteractiveEvent(idx)) {
		return false
	}
	file, name, ok := mw.readInteractive(idx)
	if !ok {
		if d := mw.mission.turn.open; d.Event != 0 && d.Who == mw.localSlot {
			mw.pending = append(mw.pending, sim.PassDialogue(mw.localSlot, d))
		}
		return mw.openNotFound(idx, name)
	}
	return mw.openDialogueFile(file, idx)
}

// readInteractive reads dialogue idx of the mission's compiled list and its
// name. A multiplayer map is no mission: its dialogues lie beside it, where the
// editor saves them (mod.MissionPlace).
func (mw *mapWorld) readInteractive(idx int) (file mod.Dialogue, name string, ok bool) {
	m := mw.mission
	name = strconv.Itoa(idx)
	if m.state == nil || idx < 0 || idx >= len(m.state.Dialogues) {
		return file, name, false
	}
	if name = m.state.Dialogues[idx]; !mod.ValidDialogueName(name) {
		return file, name, false
	}
	src, path := m.src, dialogueFilePath(m.number, name)
	if m.session() && m.loose != nil {
		src, path = m.loose, mod.MissionPlace{Map: m.state.Address}.Dialogs()+"/"+name+".toml"
	}
	data, err := src.ReadFile(path)
	if err != nil {
		return file, name, false
	}
	file, err = mod.ParseDialogue(path, data)
	return file, name, err == nil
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
	m.dialogue = mw.mapWalk(file.Nodes)
	m.dialogue.event = mapload.InteractiveEvent(idx)
	m.dialogue.watch = mw.watches()
	m.dialogueAudience = mw.eventAudience(idx)
	if who := m.turn.open.Who; who != 0 && m.state != nil {
		if party, _ := partyOf(m.state, who); len(party) != 0 {
			m.dialogueAudience = partyAudience(party, mw.npcFaces)
		}
	}
	m.tips, m.portrait = 0, false
	page := 1
	if n := int(m.turn.open.Page); m.dialogue.watch && n > 0 && n <= len(file.Nodes) {
		page = n
	}
	mw.view.SetDialogue(mw.nodePage(page))
	return true
}

// dialogueNodePortrait reports that an interactive dialogue node is drawn with
// the portrait pane: only a node that names a speaker has a face to show, so a
// node with none takes the no-portrait layout whatever the other nodes of its
// file do. The game's page and the editor's preview box both ask it, and the
// original-format message files keep their own file-wide rule.
func dialogueNodePortrait(speaks bool) bool { return speaks }

// mapWalk is the walk of a dialogue of nodes on the mission's map: a hero
// condition is tested on the starting hero of the dialogue's audience as an
// offer row's is, and a condition pair is asked of the world's one pair
// evaluator through the check subscripts the script compiled, a pair naming a
// condition node the script does not have failing. A reply queues one
// run-instant for each action and one set-variable for a once reply's mark,
// behind its conditions (guardReply). In a session followReply shares a directed
// page turn without taking the answer. If the player leaves, another player can
// still answer.
func (mw *mapWorld) mapWalk(nodes []mod.DialogueNode) *talkWalk {
	m := mw.mission
	w := newTalkWalk(m.src, nodes)
	w.holds = func(c mod.DialogueCondition) bool {
		if c.Hero != "" {
			hero := herokind.Of(m.dialogueAudience.HeroMage, m.dialogueAudience.HeroFemale)
			return innState{audience: &offerAudience{hero: hero}}.holds(c.OfferCondition())
		}
		p, ok := mw.dialoguePair(c)
		return ok && mw.world.ConditionHolds(p)
	}
	w.spent = func(r mod.DialogueReply) bool {
		mark := int32(r.Mark)
		return mw.world.ScriptRegister(mark) != 0 || slices.ContainsFunc(mw.pending, func(c sim.Command) bool {
			return c.Kind == sim.KindSetVariable && c.X == mark && c.Y != 0
		})
	}
	w.chosen = func(r mod.DialogueReply) {
		defer mw.guardReply(w, r, len(mw.pending))
		send := func(c sim.Command) { mw.pending = append(mw.pending, c) }
		if d := m.turn.open; d.Event != 0 {
			w.replied = true
			if r.Next != 0 && !r.Once && len(r.Do) == 0 {
				return
			}
			w.answered = true
			send(sim.AnswerDialogue(mw.localSlot, d))
			send = func(c sim.Command) { mw.pending = append(mw.pending, sim.OfAnswer(c, mw.localSlot, d)) }
		}
		for _, id := range r.Do {
			if in, ok := m.state.ActionOf[uint32(id)]; ok {
				send(sim.RunInstant(in))
			}
		}
		if r.Once {
			send(sim.SetVariable(int32(r.Mark), 1))
		}
	}
	return w
}

// dialoguePair is the script pair of condition c, false where the script does
// not have a node it names.
func (mw *mapWorld) dialoguePair(c mod.DialogueCondition) (sim.ScriptPair, bool) {
	left, lok := mw.mission.state.CheckOf[uint32(c.Left)]
	right, rok := mw.mission.state.CheckOf[uint32(c.Right)]
	return sim.ScriptPair{Left: left, Right: right, Cmp: int32(c.Cmp), Used: true}, lok && rok
}

// guardReply puts the script conditions of r before the commands it queued from
// first on, so the world asks them again as they apply. A reply that queued
// nothing has nothing to hold back, and a hero condition cannot change.
func (mw *mapWorld) guardReply(w *talkWalk, r mod.DialogueReply, first int) {
	queued := len(mw.pending) - first
	if queued == 0 {
		return
	}
	var pairs []sim.ScriptPair
	for _, c := range r.When {
		if p, ok := mw.dialoguePair(c); ok && c.Hero == "" {
			pairs = append(pairs, p)
		}
	}
	guards := make([]sim.Command, len(pairs))
	for i, p := range pairs {
		guards[i] = sim.ReplyCondition(missionLocalSlot(mw), p, w.event, w.at+1, len(pairs)-1-i+queued)
	}
	mw.pending = slices.Insert(mw.pending, first, guards...)
}

// nodePage is the push for page n of the open dialogue: its words and the
// replies it offers.
func (mw *mapWorld) nodePage(n int) ui.Dialogue {
	m := mw.mission
	w, aud := m.dialogue, m.dialogueAudience
	w.show(n)
	node := w.nodes[w.at]
	shown := ui.Dialogue{Text: EncodeModLines(node.TextFor(w.lang, aud.HeroFemale, aud.HeroMage), w.selector), Portrait: dialogueNodePortrait(node.Speaks), Speaks: node.Speaks}
	if node.Speaks {
		shown.Face, shown.FaceWindow = m.speakerFace(node.Speaker)
	}
	shown.Replies, shown.RepliesOff = w.words()
	if w.watch && len(node.Replies) != 0 {
		shown.Text += "\n\n" + mw.answererLine("dialogue.answers", m.turn.open.Who, w.selector)
	}
	return shown
}

// followReply takes row k of the open dialogue's page and shows the page it
// leads to, or closes the dialogue.
func (mw *mapWorld) followReply(k int) {
	w, d := mw.mission.dialogue, mw.mission.turn.open
	if n := w.follow(k); n != 0 {
		if d.Who != 0 && d.Who == mw.localSlot && !w.answered && w.asks() {
			mw.pending = append(mw.pending, sim.ShowDialoguePage(mw.localSlot, d, uint16(n)))
		}
		mw.view.PageDialogue(mw.nodePage(n))
		return
	}
	mw.endDialogue()
}

// endDialogue closes the open dialogue.
func (mw *mapWorld) endDialogue() {
	mw.endTalk()
	mw.raiseMissionTip()
	mw.settleNotices(messageAcknowledge)
}
