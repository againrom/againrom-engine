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

// townTalkRoute is the way through a town talk whose pages offer replies.
// Part n of the talk's text is pages[n-1], the first node's part 1. holds
// tests a reply's conditions and set makes its changes to the globals. give
// takes the row's mission, once, at a reply that takes it; takes says the
// talk has such a reply.
type townTalkRoute struct {
	pages    []mod.DialogueNode
	selector int
	lang     string
	holds    func(mod.DialogueReply) bool
	set      func(mod.DialogueReply)
	give     func()
	takes    bool
	// keepSeat runs a reply's changes and leaves the chosen seat on the
	// person it stood on.
	keepSeat func(change func())

	// at is the shown page; seen are the nodes shown since the last reply,
	// so pages without replies that lead round end the talk as a talk
	// without choices does.
	at     int
	seen   map[int]bool
	rows   []dialogueReply
	choice bool
}

// newTalkRoute is the route of the talk of pages of mod modID over the
// campaign the screen shows.
func (t *townScreen) newTalkRoute(book *townBook, modID string, pages []mod.DialogueNode, takes bool) *townTalkRoute {
	r := &townTalkRoute{pages: pages, takes: takes, seen: map[int]bool{}, keepSeat: t.keepSeat}
	r.selector, r.lang = t.talkLanguage()
	r.holds = func(reply mod.DialogueReply) bool {
		at := t.campaignTown().offerState()
		return !slices.ContainsFunc(replyConditions(reply, modID, book.member), func(c town.OfferCondition) bool { return !at.holds(c) })
	}
	r.set = func(reply mod.DialogueReply) {
		for _, g := range reply.Set {
			t.sess.Town.changeGlobal(book, modID, g)
		}
	}
	return r
}

// takeAtReply is what the reply that takes the mission of talk req does, nil
// for a talk with none: the companion of the talk joins, and the mission is
// registered at once, so that a SAVE in the room holds it with the globals
// the reply sets.
func (t *townScreen) takeAtReply(p innProfile, req innTalkRequest) func() {
	switch {
	case req.route == nil || !req.route.takes:
		return nil
	case p.applyTalk && req.word != nil:
		word := *req.word
		return func() {
			t.state().talkTo(word)
			t.endInnTalk(word)
		}
	case p.queueOffers && req.offer.Mission > 0 && req.offer.Index >= 0:
		return func() {
			t.joinAtOpen(p, req)
			if t.sess.Town.registerInnMission(req.offer.Mission) {
				t.markWorldSelected(req.offer.Mission)
			}
		}
	}
	return nil
}

// joinAtOpen adds the companions of the tavern talk req to the party.
func (t *townScreen) joinAtOpen(p innProfile, req innTalkRequest) {
	if !req.plain && p.joinOnOpen && req.building == TownTavern && req.candidate == 0 && t.sess.joinAtTalk(t.in.townInstall(), req.offer.NPC) {
		t.composeShopFaces()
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

// replyConditions are the conditions of a talk's reply as an offer row's, a
// global's of mod modID and a companion's by its registry key.
func replyConditions(r mod.DialogueReply, modID string, member func(string) (string, bool)) []town.OfferCondition {
	var out []town.OfferCondition
	for _, w := range r.When {
		c := w.Offer
		if w.Hero != "" {
			c = town.OfferCondition{Hero: w.Hero}
		}
		if c.Global.Set() {
			c.Global.Mod = modID
		}
		if c.Companion != "" {
			c.Member, _ = conditionMember(c.Companion, member)
		}
		out = append(out, c)
	}
	return out
}

// show puts part on show: its replies as the campaign stands now.
func (r *townTalkRoute) show(part int) {
	r.rows, r.choice = nil, false
	if part < 1 || part > len(r.pages) {
		return
	}
	r.at = part - 1
	n := r.pages[r.at]
	r.seen[n.ID] = true
	r.rows, r.choice = pageReplies(n, r.lang, r.selector, func(_ int, reply mod.DialogueReply) (offered, holds bool) { return true, r.holds(reply) })
}

// follow takes row k (from 1) of the shown page and answers the part it
// leads to, 0 for the end of the talk. A page with no row ends it.
func (r *townTalkRoute) follow(k int) int {
	if k > len(r.rows) {
		return 0
	}
	row := r.rows[k-1]
	if row.index >= 0 {
		reply := r.pages[r.at].Replies[row.index]
		clear(r.seen)
		// The mission comes first: a global the reply sets may take the row
		// that gives it off the list.
		r.keepSeat(func() {
			if reply.Take && r.give != nil {
				r.give()
				r.give = nil
			}
			r.set(reply)
		})
	}
	if row.next == 0 || r.seen[row.next] {
		return 0
	}
	return slices.IndexFunc(r.pages, func(n mod.DialogueNode) bool { return n.ID == row.next }) + 1
}
