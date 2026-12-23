package game

import (
	"slices"

	"againrom/pkg/ui"
)

// chatCarrier is a turn transport that also carries chat lines outside the
// turn schedule.
type chatCarrier interface {
	Send(pkt TurnPacket) error
	takeChats() []TurnPacket
}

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
	_ = t.Send(TurnPacket{Player: mw.localSlot, Chat: &NetChat{Text: trimUTF8Bytes(line, netChatTextLimit)}})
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
	for _, p := range t.takeChats() {
		from := p.Player
		if p.Chat == nil || from == mw.localSlot || !slices.Contains(mw.lockstep.players, from) ||
			mw.silent[from] || mw.world.Relations().Byte(mw.localSlot, from)&silentRelation != 0 {
			continue
		}
		mw.view.PostPlayerMessage(mw.cheatDisplayPlayerName(from)+": "+EncodeInstallText(p.Chat.Text, mw.view.TextSelector()), from, consoleLineLife)
		mw.view.PlayUISound(ui.UISoundQuestNotice)
	}
}
