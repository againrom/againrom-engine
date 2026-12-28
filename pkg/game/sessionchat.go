package game

import (
	"slices"
	"strings"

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
	_ = sendChat(t, newChatLine(mw.localSlot, line), "", mw.lockstep.gen, false)
}

// takeSessionChat posts the other players' lines on the message line, each in
// its sender's colour with the sound of slot 15 (TEXT-206, ANIM-439). A
// sender the local player silences posts nothing; a sender no player carries
// is showUnknownChat's.
func (mw *mapWorld) takeSessionChat() {
	if mw.lockstep == nil || mw.view == nil {
		return
	}
	t, ok := mw.lockstep.transport.(chatCarrier)
	if !ok {
		return
	}
	for _, line := range drainChats(t, mw.localSlot, mw.lockstep.gen, false) {
		from := line.from
		if !slices.Contains(mw.lockstep.players, from) {
			mw.showUnknownChat(line.text)
			continue
		}
		if mw.world.Relations().Byte(mw.localSlot, from)&silentRelation != 0 {
			continue
		}
		if mw.showChat(from, line.text) {
			mw.view.PlayUISound(ui.UISoundQuestNotice)
		}
	}
}

// showUnknownChat posts a line whose sender is no player of the session: the
// second game shows its raw text in white, with no name and no sound, and the
// first game drops it (R2-ENGINE-6053).
func (mw *mapWorld) showUnknownChat(line string) {
	if !mw.files().unknownChatRaw {
		return
	}
	if text := EncodeInstallText(line, mw.view.TextSelector()); text != "" {
		mw.view.PostMessage(text, ui.MessageWhite, consoleLineLife)
	}
}

// showChat posts the line of the player in slot from when the local player
// hears it.
func (mw *mapWorld) showChat(from uint32, line string) bool {
	text, kind := mw.heardChat(from, EncodeInstallText(line, mw.view.TextSelector()))
	if kind == 0 {
		return false
	}
	mw.view.PostPlayerMessage(mw.cheatDisplayPlayerName(from)+": "+text, from, kind, consoleLineLife)
	return true
}

// heardChat is what the local player reads of a session line and its kind, zero
// for a line he does not hear: all hear a plain one and =text, -text the
// speaker's allies, -nametext the first player so named; the speaker hears
// each (R2-ENGINE-6053). No server setting shortens the reach of a plain line
// or spaces the shouts.
func (mw *mapWorld) heardChat(from uint32, line string) (string, ui.ChatKind) {
	heardAs := func(kind ui.ChatKind, text string, heard bool) (string, ui.ChatKind) {
		if text == "" || !heard {
			kind = 0
		}
		return text, kind
	}
	if mw.lockstep == nil || line == "" {
		return heardAs(ui.ChatPlain, line, true)
	}
	switch line[0] {
	case '=':
		return heardAs(ui.ChatShout, line[1:], true)
	case '-':
		text, own := line[1:], from == mw.localSlot
		for _, slot := range mw.lockstep.players {
			name := mw.cheatDisplayPlayerName(slot)
			if rest, named := strings.CutPrefix(text, name); named && name != "" {
				return heardAs(ui.ChatOne, rest, own || slot == mw.localSlot)
			}
		}
		return heardAs(ui.ChatAllies, text, own || mw.world.Relations().Byte(from, mw.localSlot)&alliedRelation != 0)
	}
	return heardAs(ui.ChatPlain, line, true)
}
