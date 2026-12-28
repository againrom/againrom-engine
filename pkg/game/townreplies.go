package game

import (
	"slices"

	"againrom/pkg/mod"
	"againrom/pkg/town"
)

// speakerStandIn is the speaker record that speaks for NPC record npc in an
// install's talk text; speaker 0 leaves the record itself.
type speakerStandIn struct{ npc, speaker int }

func (s speakerStandIn) of(speaker int) int {
	if s.speaker != 0 && speaker == s.npc {
		return s.speaker
	}
	return speaker
}

// newTownWalk is the walk of the town talk of pages of mod modID over the
// campaign the screen shows. A reply's conditions are an offer row's and its
// changes the globals'; a talk in a town marks no reply as spent.
func (t *townScreen) newTownWalk(book *townBook, modID string, pages []mod.DialogueNode) *talkWalk {
	w := newTalkWalk(t.in.Archives.Containers, pages)
	w.holds = func(c mod.DialogueCondition) bool {
		return t.campaignTown().stageState().holds(replyCondition(c, modID, book.member))
	}
	w.spent = func(mod.DialogueReply) bool { return false }
	type counter struct {
		gate town.OfferGlobal
		best int64
	}
	var counters []counter
	for _, page := range pages {
		for _, reply := range page.Replies {
			for _, c := range reply.When {
				if g := replyCondition(c, modID, book.member).Global; g.Set() {
					counters = append(counters, counter{g, 1 << 32})
				}
			}
		}
	}
	// A repeated step must come closer to a locked reply than before.
	// Resetting a counter cannot keep the loop alive.
	closer := func(r mod.DialogueReply, record bool) bool {
		values := book.globalsOver(t.sess.Town.globals)
		for i, c := range counters {
			g := c.gate
			if !slices.ContainsFunc(r.Set, func(set mod.DialogueGlobal) bool { return set.ID == g.ID }) {
				continue
			}
			v := values.value(modID, g.ID)
			d := int64(max(v, g.Value)) - int64(min(v, g.Value))
			if record {
				counters[i].best = min(c.best, d)
			} else if d < c.best && !values.holds(g) {
				return true
			}
		}
		return false
	}
	w.progress = func(r mod.DialogueReply) bool { return closer(r, false) }
	w.chosen = func(r mod.DialogueReply) {
		if len(r.Set) > 0 {
			closer(r, true)
		}
		for _, g := range r.Set {
			t.sess.Town.changeGlobal(book, modID, g)
		}
	}
	return w
}

// giveAtReply has the first reply of w that takes the mission run give, nil
// for none, before its own changes: a global it sets may take the row that
// gives the mission off the list. The chosen seat stays on its person.
func (t *townScreen) giveAtReply(w *talkWalk, give func()) {
	change := w.chosen
	w.chosen = func(r mod.DialogueReply) {
		t.keepSeat(func() {
			if r.Take && give != nil {
				give()
				give = nil
			}
			change(r)
		})
	}
}

// keepSeat runs change, which may take people off the inn's list, and moves
// the chosen seat to where its person now sits; a person who left leaves no
// seat chosen.
func (t *townScreen) keepSeat(change func()) {
	seat := -1
	var person innOffer
	if t.composed != nil {
		if seats, _ := t.innPageSeats(); t.composed.seat >= 0 && t.composed.seat < len(seats) {
			seat, person = t.composed.seat, seats[t.composed.seat].word
		}
	}
	change()
	if seat < 0 {
		return
	}
	seats, _ := t.innPageSeats()
	t.composed.seat = slices.IndexFunc(seats, func(s innSeat) bool {
		return s.word.npc == person.npc && s.word.topic == person.topic && s.word.kind == person.kind
	})
}

// replyCondition is condition w of a talk's reply as an offer row's, a
// global's of mod modID and a companion's by its registry key.
func replyCondition(w mod.DialogueCondition, modID string, member func(string) (string, bool)) town.OfferCondition {
	c := w.OfferCondition()
	if c.Global.Set() {
		c.Global.Mod = modID
	}
	if c.Companion != "" {
		c.Member, _ = conditionMember(c.Companion, member)
	}
	return c
}
