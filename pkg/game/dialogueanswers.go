package game

import (
	"fmt"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// Who answers an interactive dialogue of a network game. The World names him,
// the player whose unit set the trigger off, and takes his reply alone
// (sim.RaisedDialogue); the others read the same words without the choice. A
// dialogue no player's unit raised is open to all, and the first reply counts.

// raiseKey names one raise of a dialogue.
type raiseKey struct {
	event  int32
	raised uint32
}

// dialogueTurn is the driver's part of it: open is the raise of the open
// dialogue, zero for one no session keeps; shown are the raises not to be shown
// here again; left are those closed here without the right to answer.
type dialogueTurn struct {
	open  sim.RaisedDialogue
	shown map[raiseKey]bool
	left  []sim.RaisedDialogue
}

// takeRaise makes the unanswered raise of event the open one, and reports false
// where it was shown here already or every raise the session keeps is answered.
func (mw *mapWorld) takeRaise(event int32) bool {
	turn := &mw.mission.turn
	turn.open = sim.RaisedDialogue{}
	if mw.lockstep == nil {
		return true
	}
	kept := false
	for _, d := range mw.world.RaisedDialogues() {
		if d.Event != event {
			continue
		}
		kept = true
		if key := (raiseKey{event, d.Raised}); d.Taken == 0 && !turn.shown[key] {
			if turn.shown == nil {
				turn.shown = map[raiseKey]bool{}
			}
			turn.shown[key], turn.open = true, d
			return true
		}
	}
	return !kept
}

// watches reports that the player of the open dialogue is another.
func (mw *mapWorld) watches() bool {
	d := mw.mission.turn.open
	return d.Event != 0 && d.Who != 0 && d.Who != mw.localSlot
}

// asks reports that some page of the talk offers replies.
func (w *talkWalk) asks() bool {
	return w != nil && slices.ContainsFunc(w.nodes, func(n mod.DialogueNode) bool { return len(n.Replies) != 0 })
}

// answererLine says under a page's words who answers it, in the install's
// alphabet.
func (mw *mapWorld) answererLine(id string, who uint32, selector int) string {
	return fmt.Sprintf(EncodeModText(mw.view.Words().Engine.Text(id), selector), mw.cheatDisplayPlayerName(who))
}

// endTalk tells the session of a talk that ends here with no reply chosen: the
// player who answers ends it for all, one who only read it may still get to
// answer it, and a talk open to all or without replies may be shown again.
func (mw *mapWorld) endTalk() {
	m := mw.mission
	d, w := m.turn.open, m.dialogue
	switch {
	case d.Event == 0:
	case !w.asks() || d.Who == 0 && !w.answered:
		delete(m.turn.shown, raiseKey{d.Event, d.Raised})
	case w.answered:
	case w.watch:
		m.turn.left = append(m.turn.left, d)
	default:
		mw.pending = append(mw.pending, sim.AnswerDialogue(mw.localSlot, d))
	}
}

// settleAnswers closes the open dialogue another player has answered, and gives
// the choice to a player once the one who had it has left.
func (mw *mapWorld) settleAnswers() {
	m := mw.mission
	if m == nil || mw.lockstep == nil {
		return
	}
	if w := m.dialogue; m.open && w.asks() && m.turn.open.Event != 0 {
		if now, ok := mw.world.RaisedDialogue(m.turn.open.Event, m.turn.open.Raised); ok {
			m.turn.open = now
			switch {
			case now.Taken != 0 && now.Taken != mw.localSlot:
				mw.view.PostMessage(mw.answererLine("dialogue.answered", now.Taken, w.selector), ui.MessageWhite, sessionNoticeLife)
				mw.settleNotices(messageAcknowledge)
			case w.watch && !mw.watches():
				w.watch = false
				mw.view.PageDialogue(mw.nodePage(w.at + 1))
			}
		}
	}
	m.turn.left = slices.DeleteFunc(m.turn.left, func(d sim.RaisedDialogue) bool {
		now, ok := mw.world.RaisedDialogue(d.Event, d.Raised)
		if ok && now.Taken == 0 && now.Who != 0 {
			return false
		}
		if ok && now.Taken == 0 {
			delete(m.turn.shown, raiseKey{d.Event, d.Raised})
			m.pendingMessages = append(m.pendingMessages, d.Event)
		}
		return true
	})
}

// askAgain raises for a player who enters a running map the dialogues no one
// has answered yet.
func (mw *mapWorld) askAgain() {
	for _, d := range mw.world.RaisedDialogues() {
		idx, ok := mapload.InteractiveIndex(d.Event)
		if !ok || d.Taken != 0 {
			continue
		}
		if file, _, ok := mw.readInteractive(idx); ok && (&talkWalk{nodes: file.Nodes}).asks() {
			mw.mission.pendingMessages = append(mw.mission.pendingMessages, d.Event)
		}
	}
}
