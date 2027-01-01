package game

import (
	"slices"
	"time"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

type missionMessageSource uint8

const (
	messageLatches missionMessageSource = iota
	messageReport
)

type missionMessagePolicy struct {
	source     missionMessageSource
	retain     bool
	immediate  bool
	specials   int
	deathOrder bool
	// defeatAtOnce puts a defeat's report up over an open dialogue and before
	// the messages that wait (R2-ENGINE-5824).
	defeatAtOnce bool
	// deathLines makes the install's character-dead lines the return offer of a
	// session map; a campaign map posts none (R2-ENGINE-5484, AI-1559).
	deathLines bool
	// objectives makes the objective events (253, 254) of the script report
	// act as the second game's rows do, though the policy reads latches.
	objectives bool
}

// The delivery rows the games' file rows name in their messagePolicy column.
// Latches reduce the ordered report pipeline by discarding raises while a
// notice owns the screen.
var (
	latchMessagePolicy  = missionMessagePolicy{source: messageLatches, retain: false, immediate: false, specials: 0, objectives: true}
	reportMessagePolicy = missionMessagePolicy{source: messageReport, retain: true, immediate: true, specials: 1, deathOrder: true, deathLines: true, defeatAtOnce: true}
)

type missionMessageEffect uint8

const (
	messageDialogue missionMessageEffect = iota
	messageLoss
	messageComplete
	messageFailed
	messageNewMission
)

var missionMessageSpecials = [...]struct {
	number  int32
	effects [2]missionMessageEffect
}{
	{250, [2]missionMessageEffect{messageDialogue, messageNewMission}},
	{sim.ObjectiveEventDone, [2]missionMessageEffect{messageDialogue, messageComplete}},
	{sim.ObjectiveEventMode4, [2]missionMessageEffect{messageDialogue, messageFailed}},
	{ReservedMessageNumber, [2]missionMessageEffect{messageLoss, messageLoss}},
}

// sessionMessagePolicy is the delivery row of a session map in either game:
// the ordered report with hold, its specials and death rows (DIV-6572,
// DIV-6710). The source stays the campaign's, the channel its script raises on,
// and so do the death lines, which only one game's install holds.
var sessionMessagePolicy = missionMessagePolicy{source: messageReport, retain: true, immediate: true, specials: 1,
	deathOrder: true, objectives: true}

// messagePolicy is the game's delivery row, or on a session map the
// session row over the game's source and death lines.
func (m *missionNotices) messagePolicy() missionMessagePolicy {
	p := m.files().messagePolicy
	if m.session() {
		game := p
		p = sessionMessagePolicy
		p.source, p.deathLines = game.source, game.deathLines
	}
	return p
}

func (mw *mapWorld) observeScriptMessages(messages []int32) {
	mw.acceptMissionMessages(messages, messageReport)
}

func (mw *mapWorld) acceptMissionMessages(messages []int32, source missionMessageSource) {
	m := mw.mission
	if m == nil {
		return
	}
	p := m.messagePolicy()
	// Extended maps also raise messages from replies without a trigger latch.
	if mw.world != nil && mw.world.Script().Extended() {
		p.source = messageReport
	}
	dropped := !p.retain && m.open
	for _, event := range messages {
		objective := source == messageReport && p.objectives && (event == sim.ObjectiveEventDone || event == sim.ObjectiveEventMode4)
		if source != p.source && !objective {
			continue
		}
		// The lost-mission number is read before the test of an open dialogue
		// (DLG-MSGNUM-025).
		if (p.immediate || objective || event == ReservedMessageNumber) && mw.applyMissionMessage(event) {
			continue
		}
		if !dropped && !mw.openAbovePage(event) {
			mw.queueMessage(event)
		}
	}
}

// queueMessage puts event behind the messages that wait for the screen.
func (mw *mapWorld) queueMessage(event int32) {
	m := mw.mission
	if _, interactive := mapload.InteractiveIndex(event); interactive && mw.playersMap() {
		d, ok := mw.waitingRaise(event)
		if !ok {
			return
		}
		if tick, queued := m.turn.queued[event]; queued {
			if tick == d.Raised {
				return
			}
			m.pendingMessages = slices.DeleteFunc(m.pendingMessages, func(n int32) bool { return n == event })
		}
		if m.turn.queued == nil {
			m.turn.queued = map[int32]uint32{}
		}
		m.turn.queued[event] = d.Raised
	}
	m.pendingMessages = append(m.pendingMessages, event)
}

// takeMessages puts events that waited in a save behind the waiting ones.
func (m *missionNotices) takeMessages(events []int32) {
	m.pendingMessages = append(m.pendingMessages, events...)
}

// effect is what delivering message number event does under p.
func (p missionMessagePolicy) effect(event int32) missionMessageEffect {
	for _, row := range missionMessageSpecials {
		if event == row.number {
			column := p.specials
			if p.objectives && (event == sim.ObjectiveEventDone || event == sim.ObjectiveEventMode4) {
				column = reportMessagePolicy.specials
			}
			return row.effects[column]
		}
	}
	return messageDialogue
}

func (mw *mapWorld) applyMissionMessage(event int32) bool {
	switch mw.mission.messagePolicy().effect(event) {
	case messageDialogue:
		return false
	case messageLoss:
		mw.recordMissionOutcome(sim.OutcomeLost, lossCause{})
	case messageNewMission:
		mw.view.PlayUISoundIdle(ui.UISoundMissionComplete)
		if line := mw.view.Words().NewMission; line != "" {
			mw.view.PostMessage(line, ui.MessageWhite, 30*time.Second)
		}
	case messageComplete:
		mw.view.PlayUISoundIdle(ui.UISoundMissionComplete)
	case messageFailed:
		mw.view.PlayUISoundIdle(ui.UISoundMissionFailed)
	}
	return true
}

func (mw *mapWorld) recordMissionOutcome(outcome sim.Outcome, cause lossCause) {
	m := mw.mission
	if m.outcome != outcome && m.outcomeShown {
		mw.closeNotice()
		m.outcomeShown, m.delayedVictory = false, false
	}
	mw.latchOutcome(outcome, cause)
}

// openAbovePage shows a message that comes under an open Shop or Inn page above
// it at once. One that comes under a box over the page waits until the page is
// left (R2-ENGINE-6261, MISSION-241).
func (mw *mapWorld) openAbovePage(event int32) bool {
	m := mw.mission
	if !mw.shop.open || m.open || m.announced && !m.outcomeShown || mw.visit.boxOpen() || !mw.openDialogue(int(event)) {
		return false
	}
	if mw.visit != nil {
		mw.visit.screen.talkWindow.Open(false)
	}
	return true
}

type missionMessageStage uint8

const (
	messageStep missionMessageStage = iota
	messageAcknowledge
	messageDrain
)

// replyPending reports an order of this machine the World has not run that
// answers a dialogue; a map of several players has none of its own.
func (mw *mapWorld) replyPending() bool {
	if mw.playersMap() {
		return false
	}
	pending := false
	mw.eachQueued(func(commands []sim.Command, _ []bool) {
		if !pending {
			pending = slices.ContainsFunc(commands, func(c sim.Command) bool {
				return c.Kind == sim.KindRunInstant || c.Kind == sim.KindSetVariable
			})
		}
	})
	return pending
}

func (m *missionNotices) victoryContinued() bool {
	return m != nil && m.delayedVictory && !m.victoryTaken && m.outcome == sim.OutcomeWon
}

func (mw *mapWorld) continuedVictoryReady() bool {
	return mw.mission.victoryContinued() && !mw.replyPending()
}

// settleNotices samples every step, even while a notice is open. Outcomes
// latch before delivery and show after it, but for a defeat the policy puts up
// at once. Acknowledgement drains retained
// messages without resampling latches or deciding another outcome.
func (mw *mapWorld) settleNotices(stage missionMessageStage) {
	m := mw.mission
	if m == nil {
		return
	}
	p := m.messagePolicy()
	if !p.retain {
		defer func() {
			clear(m.pendingMessages)
			m.pendingMessages = nil
		}()
	}
	if stage == messageStep {
		if !m.announced || m.outcome == sim.OutcomeWon {
			// A guarded death takes precedence over this step's script report.
			// A character still dying or healable stays in play (DIV-219).
			o := sim.OutcomeUndecided
			var cause lossCause
			if id, lost := mw.guardedCharacterLost(); lost {
				o, cause = sim.OutcomeLost, lossCause{fallen: id, fell: true}
			}
			// Only the simulation decides when the counters report a result.
			if o == sim.OutcomeUndecided {
				o = mw.world.Outcome()
			}
			if o != sim.OutcomeUndecided {
				mw.recordMissionOutcome(o, cause)
			}
		}

		raised := m.ann.Sample(mw.world)
		mw.acceptMissionMessages(raised, messageLatches)
		atOnce := p.defeatAtOnce || p.source == messageLatches && slices.Contains(raised, ReservedMessageNumber)
		if atOnce && m.announced && m.outcome == sim.OutcomeLost && !m.outcomeShown {
			if m.open {
				mw.closeNotice()
			}
			mw.showOutcome()
			return
		}
	} else if stage == messageAcknowledge && p.retain {
		mw.closeNotice()
	} else if stage == messageAcknowledge {
		if m.announced && !m.outcomeShown {
			mw.showOutcome()
		} else {
			mw.closeNotice()
		}
		return
	}
	if m.open {
		return
	}
	if mw.shop.open {
		// A message still queued waits for the page's end; an outcome closes the page.
		if !m.announced || m.outcomeShown {
			return
		}
		mw.view.RequestNetEnd(ui.NetEndNotice)
	}
	// Retained messages keep emission order (R2-ENGINE-5138).
	for len(m.pendingMessages) > 0 {
		event := m.pendingMessages[0]
		m.pendingMessages[0] = 0
		m.pendingMessages = m.pendingMessages[1:]
		if !p.immediate && mw.applyMissionMessage(event) {
			continue
		}
		if mw.openDialogue(int(event)) {
			return
		}
	}
	if m.announced && !m.outcomeShown {
		mw.showOutcome()
	}
}
