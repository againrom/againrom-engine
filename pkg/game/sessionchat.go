package game

import (
	"slices"

	"againrom/pkg/ui"
)

// sendSessionChat sends the local player's ordinary chat line to the other
// players of a running session.
func (mw *mapWorld) sendSessionChat(line string) {
	if mw.lockstep == nil {
		return
	}
	t, ok := mw.lockstep.transport.(chatCarrier)
	if !ok {
		return
	}
	// A failed send ends the transport, which the session's next turn tells.
	_ = sendChat(t, newChatLine(mw.localSlot, line), "")
}

// takeSessionChat posts the other players' lines on the message line, each in
// its sender's colour with the sound of slot 15 (TEXT-206, ANIM-439). A
// sender the local player silences posts nothing.
func (mw *mapWorld) takeSessionChat() {
	if mw.lockstep == nil || mw.view == nil {
		return
	}
	t, ok := mw.lockstep.transport.(chatCarrier)
	if !ok {
		return
	}
	for _, line := range drainChats(t, mw.localSlot) {
		from := line.from
		if !slices.Contains(mw.lockstep.players, from) ||
			mw.world.Relations().Byte(mw.localSlot, from)&silentRelation != 0 {
			continue
		}
		mw.view.PostPlayerMessage(mw.cheatDisplayPlayerName(from)+": "+EncodeInstallText(line.text, mw.view.TextSelector()), from, consoleLineLife)
		mw.view.PlayUISound(ui.UISoundQuestNotice)
	}
}
