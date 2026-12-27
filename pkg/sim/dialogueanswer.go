package sim

import (
	"slices"

	"againrom/pkg/scriptprofile"
)

// KindAnswerDialogue is Player's reply in the interactive dialogue X that a
// trigger raised on tick Group of a network session. Y not zero says that he
// cannot show it. A nonzero Spell shares a page number without taking the
// answer. The command applies before entity lookup.
const KindAnswerDialogue uint8 = 0x54

// KindReplyCondition asks a reply's condition again where its commands apply, so
// every computer judges the same data. Where it fails, those commands are dropped.
const KindReplyCondition uint8 = 0x55

// maxRaisedDialogues is how many raised dialogues a session keeps before the
// oldest one whose talk is over goes. One that waits for its answer and the last
// a player answered stay past it: each dialogue of the map waits once at most.
const maxRaisedDialogues = 64

// RaisedDialogue is one interactive dialogue a trigger raised in a network
// session. Who is the player whose unit set the trigger off and who answers it,
// 0 where any player may; Taken is the player whose reply was applied first, 0
// while it is unanswered. It is in no byte form and no digest, as the leave
// marks are; SessionWords carry it to a player who enters.
type RaisedDialogue struct {
	Event  int32
	Raised uint32
	Who    uint32
	Taken  uint32
	Page   uint16
}

// RaisedDialogues are the raised dialogues the session keeps, oldest first; an
// answered one stands where its answer came.
func (w *World) RaisedDialogues() []RaisedDialogue { return slices.Clone(w.dialogues) }

// RaisedDialogue is the dialogue event raised on tick raised as it stands now.
func (w *World) RaisedDialogue(event int32, raised uint32) (RaisedDialogue, bool) {
	if i := w.raisedAt(event, raised); i >= 0 {
		return w.dialogues[i], true
	}
	return RaisedDialogue{}, false
}

func (w *World) raisedAt(event int32, raised uint32) int {
	return slices.IndexFunc(w.dialogues, func(d RaisedDialogue) bool { return d.Event == event && d.Raised == raised })
}

// raiseDialogues keeps the interactive dialogues among the actions of t, which
// holds now, with the player who answers them.
func (w *World) raiseDialogues(t ScriptTrigger, group int32, owners []uint32) {
	for _, k := range t.actions() {
		if k != ScriptNone && w.raisesDialogue(w.script.instants[k]) {
			w.raiseDialogue(w.script.instants[k].Args[0], w.triggerPlayer(t, group, owners))
		}
	}
}

// raisesDialogue reports an action that raises an interactive dialogue of a
// network session now. One still unanswered is not raised again: a repeating
// trigger holds on every pass while its page is open.
func (w *World) raisesDialogue(in ScriptInstant) bool {
	return w.networkSession && w.script.Extended() &&
		in.Op == ScriptInstantMessage && scriptprofile.InteractiveDialogue(uint32(in.Op), in.Args[1]) &&
		!slices.ContainsFunc(w.dialogues, func(d RaisedDialogue) bool {
			return d.Event == in.Args[0] && (d.Taken == 0 || d.Raised == uint32(w.tick))
		})
}

// raiseDialogue keeps the dialogue event, raised now, for player who, 0 for any.
func (w *World) raiseDialogue(event int32, who uint32) {
	kept := slices.Clone(w.dialogues)
	for len(kept) >= maxRaisedDialogues {
		over := finishedDialogue(kept)
		if over < 0 {
			break
		}
		kept = slices.Delete(kept, over, over+1)
	}
	w.dialogues = append(kept, RaisedDialogue{Event: event, Raised: uint32(w.tick), Who: who})
}

// finishedDialogue is the first of rows whose talk is over, -1 for none. A player
// has one page open, so his talk goes on until he answers in another dialogue.
func finishedDialogue(rows []RaisedDialogue) int {
	for i, d := range rows {
		if d.Taken != 0 && slices.ContainsFunc(rows[i+1:], func(o RaisedDialogue) bool { return o.Taken == d.Taken }) {
			return i
		}
	}
	return -1
}

// triggerPlayer is the player whose unit set t off: the first that a condition
// of the group that holds names, 0 for none.
func (w *World) triggerPlayer(t ScriptTrigger, group int32, owners []uint32) uint32 {
	for _, p := range t.conditions() {
		if !p.Used || p.Group != group {
			continue
		}
		for _, k := range [2]int32{p.Left, p.Right} {
			if k >= 0 && int(k) < len(owners) && w.presentPlayer(owners[k]) {
				return owners[k]
			}
		}
	}
	return 0
}

// checkPlayer is the human player check k measures: the owner of a unit it
// names, or the player whose units it counts or whose nearest unit it finds.
func (w *World) checkPlayer(k int32) uint32 {
	if k < 0 || int(k) >= len(w.script.checks) {
		return 0
	}
	c := w.script.checks[k]
	if c.HasPlayer && (c.Op == ScriptCheckNearest || c.Op == ScriptCheckPopulation) && w.presentPlayer(c.Player) {
		return c.Player
	}
	if e, ok := w.scriptEntity(c.Unit, c.HasUnit); ok && w.presentPlayer(e.Owner) {
		return e.Owner
	}
	if e, ok := w.scriptEntity(c.Unit2, c.HasUnit2); ok && w.presentPlayer(e.Owner) {
		return e.Owner
	}
	return 0
}

// answerDialogue applies KindAnswerDialogue: the first reply of a player who
// may answer takes the dialogue, and the replies that follow in it are his
// alone. A player who cannot show it leaves it to the others.
func (w *World) answerDialogue(c Command) {
	i := w.raisedAt(c.X, c.Group)
	if i < 0 {
		return
	}
	d := w.dialogues[i]
	if d.Taken != 0 || d.Who != 0 && d.Who != c.Player {
		return
	}
	w.dialogues = slices.Clone(w.dialogues)
	if c.Y != 0 {
		w.dialogues[i].Who, w.dialogues[i].Page = 0, 0
		return
	}
	if c.Spell != 0 {
		if d.Who != 0 {
			w.dialogues[i].Page = c.Spell
		}
		return
	}
	d.Taken = c.Player
	w.dialogues = append(slices.Delete(w.dialogues, i, i+1), d)
}

// answerCounts reports whether c, which a reply gave (OfAnswer), comes from the
// player who took its dialogue. A command of no reply always counts.
func (w *World) answerCounts(c Command) bool {
	return c.Player == 0 || slices.ContainsFunc(w.dialogues, func(d RaisedDialogue) bool {
		return d.Raised == c.Group && uint16(d.Event) == c.Spell && d.Taken == c.Player
	})
}

// freeDialogues leaves the unanswered dialogues of player, who left, to the
// others.
func (w *World) freeDialogues(player uint32) {
	w.dialogues = slices.Clone(w.dialogues)
	for i := range w.dialogues {
		if d := &w.dialogues[i]; d.Who == player && d.Taken == 0 {
			d.Who, d.Page = 0, 0
		}
	}
}
