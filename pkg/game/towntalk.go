package game

import (
	"image"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// talkCursor is the page cursor of a town conversation in either game: the
// text it reads and the part it has reached, counted from 1. key is the
// section the text was cut from, "" for a whole file.
type talkCursor struct {
	payload []byte
	part    int
	key     string
}

func (c *talkCursor) open(payload []byte) { c.payload, c.part, c.key = payload, 1, "" }

// openSection opens the text of section key.
func (c *talkCursor) openSection(key string, payload []byte) { c.open(payload); c.key = key }

// rewind returns the cursor to before its first part; a screen with no town
// holds no cursor.
func (c *talkCursor) rewind() {
	if c != nil {
		c.part = 0
	}
}

func (c *talkCursor) close() { c.payload, c.part, c.key = nil, 0, "" }

// next is the page turn: the cursor moves to the following part.
func (c *talkCursor) next() { c.part++ }

// read is the current part through the one part reader.
func (c *talkCursor) read(audience EventAudience, candidate func(tag string)) dialogueRead {
	return readDialoguePart(c.payload, c.part, audience, candidate)
}

// townTalkProfile is one game's town talk as data.
type townTalkProfile struct {
	window ui.TownTalkProfile
	// trim cuts the blank space around the part's words.
	trim bool
	// openBeforePart shows the default words before a part reads.
	openBeforePart bool
	// standingFace takes the speaker from every tag naming the part and keeps
	// the face on a part naming nobody; without it the accepted tag does and
	// such a part shows no face.
	standingFace bool
	// mercenaryFaces shows a mercenary candidate or a platoon unit picture.
	mercenaryFaces bool
	// speech names the recording each page asks for.
	speech townSpeechNames
	// gateText is the town text section the closed gate shows; empty opens
	// the gate's town dialogue instead.
	gateText string
}

// firstTownTalkProfile and secondTownTalkProfile are the two rows of the
// talk profiles; both name every field.
var firstTownTalkProfile = townTalkProfile{
	window:         ui.TownTalkProfile{CountShows: true, NeedsFont: true, ExposesFrame: true, ButtonNeedsArea: true},
	trim:           false,
	openBeforePart: true,
	standingFace:   true,
	mercenaryFaces: true,
	speech: townSpeechNames{
		leaf:         true,
		leafDirs:     []string{"inn", "shop", "training"},
		families:     nil,
		heroNPC:      0,
		heroLetters:  "",
		plainLetter:  0,
		heroFallback: false,
	},
	gateText: "",
}

// secondTownTalkProfile's speech is R2-ENGINE-802's: the families and their
// formats, the hero's letters and the plain letter.
var secondTownTalkProfile = townTalkProfile{
	window:         ui.TownTalkProfile{CountShows: false, NeedsFont: false, ExposesFrame: false, ButtonNeedsArea: false},
	trim:           true,
	openBeforePart: true,
	standingFace:   true,
	mercenaryFaces: false,
	speech: townSpeechNames{
		leaf:         false,
		leafDirs:     nil,
		families:     []townSpeechFamily{{"talk", "talk", ""}, {"about", "about", "t000"}, {"accept", "accept", ""}, {"reject", "reject", ""}, {"keeper", "town", ""}, {"man", "town", ""}, {"guard", "town", ""}},
		heroNPC:      21,
		heroLetters:  "fams",
		plainLetter:  't',
		heroFallback: true,
	},
	gateText: secondGateText,
}

// townTalkRules is each host talk rule's profile; an unnamed rule takes the
// first game's.
var townTalkRules = map[town.TalkMode]townTalkProfile{town.TalkBuilding: firstTownTalkProfile, town.TalkSection: secondTownTalkProfile}

// townTalkRule is the profile row the host talk rule mode names.
func townTalkRule(mode town.TalkMode) townTalkProfile {
	if p, ok := townTalkRules[mode]; ok {
		return p
	}
	return firstTownTalkProfile
}

// townTalkHost is what the town talk reads of its screen.
type townTalkHost interface {
	campaignTalk() *talkCursor
	talkOpen() bool
	endTalk()
	talkAudience() EventAudience
	talkFace(speaker int) (*image.RGBA, image.Rectangle, bool)
	talkArt() ui.TownTalkArt
	talkProfile() townTalkProfile
}

// townTalkSeat is the town talk a town screen embeds. A seat with no host is
// a closed window.
type townTalkSeat struct {
	talkWindow ui.TownTalk
	talkHost   townTalkHost
	dialogue   townDialogueState
	// talkDiagnostic replaces the words; the next turn ends the talk.
	talkDiagnostic string
	// route leads through the open talk's replies, nil for pages shown one
	// after another; standIn speaks for a record of the install's text.
	route   *talkWalk
	standIn speakerStandIn
	// above is the mission whose dialogue the window shows over a visit's page,
	// nil in a town.
	above *mapWorld
}

// missionTalk is the mission's open dialogue over a visit's page.
func (s *townTalkSeat) missionTalk() (ui.Dialogue, bool) {
	if s.above == nil {
		return ui.Dialogue{}, false
	}
	return s.above.view.ShownDialogue()
}

// answerMission gives the mission's dialogue the player's answer.
func (s *townTalkSeat) answerMission(action ui.NoticeAction) ui.TownAction {
	return s.talkWindow.Advance(func() bool {
		s.above.advanceNotice(action)
		return true
	})
}

func (s *townTalkSeat) bindTalk(host townTalkHost) { s.talkHost = host }

// openTalk records the window's opening and reads the first part; standFace
// is the face a building's line shows where its text names no speaker.
func (s *townTalkSeat) openTalk(host townTalkHost, payload []byte, wasOpen bool, standFace int) bool {
	s.bindTalk(host)
	s.talkWindow.Open(wasOpen)
	s.dialogue, s.talkDiagnostic = newTownDialogue(payload), ""
	s.dialogue.standFace = standFace
	return s.readTalk()
}

// readTalk reads the cursor's part and its speaker's face.
func (s *townTalkSeat) readTalk() bool {
	c := s.talkHost.campaignTalk()
	if c == nil || !s.dialogue.lookup(*c, s.talkHost.talkAudience(), s.talkHost.talkProfile()) {
		return false
	}
	if s.dialogue.portrait {
		s.dialogue.face, s.dialogue.faceWindow, _ = s.talkHost.talkFace(s.dialogue.speaker)
	}
	return true
}

// view is the one producer of the town talk view of both games.
func (s *townTalkSeat) view() ui.TownTalkView {
	if s.talkHost == nil {
		return ui.TownTalkView{}
	}
	p := s.talkHost.talkProfile()
	if d, ok := s.missionTalk(); ok {
		return ui.TownTalkView{Profile: ui.TownTalkProfile{NeedsFont: true, ExposesFrame: true}, Open: true, Art: s.talkHost.talkArt(),
			Page: ui.TownTalkPage{Text: d.Text, Face: d.Face, FaceWindow: d.FaceWindow, Portrait: d.Portrait, Replies: d.Replies, RepliesOff: d.RepliesOff}}
	}
	if !s.talkHost.talkOpen() || !s.dialogue.shown && !p.openBeforePart {
		return ui.TownTalkView{Profile: p.window}
	}
	text := s.dialogue.text
	switch {
	case s.talkDiagnostic != "":
		text = s.talkDiagnostic
	case p.trim:
		text = strings.TrimSpace(text)
	}
	page := ui.TownTalkPage{Text: text, Face: s.dialogue.face, FaceWindow: s.dialogue.faceWindow, Portrait: s.dialogue.hasPortrait}
	page.Replies, page.RepliesOff = s.route.words()
	return ui.TownTalkView{Profile: p.window, Open: true, Page: page, Art: s.talkHost.talkArt()}
}

// turnTownTalk is the one page turn of both games; past the last part or a
// diagnostic it ends the talk. A page that shows a choice of replies is left
// only by a reply, unless no reply can end the talk.
func (s *townTalkSeat) turnTownTalk() bool {
	if s.talkHost == nil {
		return false
	}
	c := s.talkHost.campaignTalk()
	if c == nil {
		return false
	}
	switch {
	case s.route == nil:
		c.next()
	case s.route.choice && !s.route.trapped():
		return false
	case s.route.choice:
		c.part = 0
	default:
		c.part = s.route.follow(1)
	}
	return s.showTalkPart()
}

// showTalkPart shows the cursor's part, or ends the talk when there is none.
func (s *townTalkSeat) showTalkPart() bool {
	if s.talkDiagnostic == "" && s.readTalk() {
		if s.route != nil {
			s.route.show(s.talkHost.campaignTalk().part)
		}
		return true
	}
	s.dialogue.closeTips = s.dialogue.tips
	s.talkDiagnostic, s.route = "", nil
	s.talkHost.endTalk()
	return true
}

// ChooseTownReply is the player's pick of reply k (from 1) of the open page;
// a greyed reply is not choosable.
func (s *townTalkSeat) ChooseTownReply(k int) ui.TownAction {
	if _, ok := s.missionTalk(); ok && k >= 1 && k <= len(replyActions) {
		return s.answerMission(replyActions[k-1])
	}
	if s.talkHost == nil || !s.route.offers(k) {
		return ui.TownAction{}
	}
	c := s.talkHost.campaignTalk()
	if c == nil {
		return ui.TownAction{}
	}
	return s.talkWindow.Advance(func() bool {
		c.part = s.route.follow(k)
		return s.showTalkPart()
	})
}

func (s *townTalkSeat) TownReplies() ui.TownReplies { return s.talkWindow.Replies(s.view()) }

func (s *townTalkSeat) MarkTownReply(lit, held int) { s.talkWindow.MarkReply(lit, held) }

func (s *townTalkSeat) TownDialogueRevision() uint64 { return s.talkWindow.Revision() }

func (s *townTalkSeat) TakeMusicTune() (int, bool) {
	if s.above != nil {
		return s.above.view.TakeMusicTune()
	}
	return s.dialogue.TakeMusicTune()
}

func (s *townTalkSeat) TownDialogueButtonState() ui.DialogueButtonState {
	return s.talkWindow.ButtonState()
}

func (s *townTalkSeat) TownDialogueVisual(state ui.DialogueButtonState, policy ui.DialogueBackdrop) {
	s.talkWindow.SetVisual(state, policy)
}

func (s *townTalkSeat) TownDialogueShows() uint64 { return s.talkWindow.Shows(s.view()) }

func (s *townTalkSeat) TownDialogue() (*image.RGBA, bool) {
	return s.talkWindow.Picture(s.view())
}

func (s *townTalkSeat) TownDialogueFrame() (*ui.DialogFrame, image.Rectangle) {
	return s.talkWindow.Frame(s.view())
}

func (s *townTalkSeat) TownDialogueButton() (image.Rectangle, bool) {
	return s.talkWindow.Button(s.view())
}

// AdvanceTownDialogue is the one answer to Enter, Escape and a click on the
// button: the page turn, which on the last page ends the conversation.
func (s *townTalkSeat) AdvanceTownDialogue() ui.TownAction {
	if _, ok := s.missionTalk(); ok {
		return s.answerMission(ui.NoticeAdvance)
	}
	return s.talkWindow.Advance(s.turnTownTalk)
}

func (t *townScreen) campaignTalk() *talkCursor {
	if !t.campaignTown().talkSeated() {
		return nil
	}
	return t.talkPage()
}
func (t *townScreen) talkOpen() bool { return t.campaignTown().talking() }
func (t *townScreen) endTalk()       { t.campaignTown().endTalk() }

func (t *townScreen) talkProfile() townTalkProfile {
	return townTalkRule(t.hostRules().Talk)
}

func (t *townScreen) talkAudience() EventAudience {
	audience := partyAudience(t.sess.Carried, nil)
	audience.tags = t.tags
	return audience
}

func (t *townScreen) talkArt() ui.TownTalkArt {
	var frame *ui.DialogFrame
	if t.art != nil {
		frame = t.art.menuFrame()
	}
	return ui.TownTalkArt{Words: t.in.Words, Frame: frame, Font: t.in.Font.Value()}
}

// talkFace is the town talk's speaker face in both games: the mission
// notice's speaker resolver, or under mercenary faces a candidate or platoon
// picture in the record's window.
func (t *townScreen) talkFace(speaker int) (*image.RGBA, image.Rectangle, bool) {
	speaker = t.standIn.of(speaker)
	if t.talkProfile().mercenaryFaces {
		rec := t.in.NPCFaces[int32(speaker)]
		// A mod's own hire has no record, and other records may speak with him.
		own := mapload.OwnHire(t.mercenaryTalk)
		his := own && speaker == t.mercenaryTalk
		var win image.Rectangle
		if rec.HasWindow && !his {
			win = ui.NoticeFaceWindow(rec.WindowX, rec.WindowY)
		}
		switch {
		case t.mercenaryTalk != 0 && (!own || his):
			pic, ok := t.mercenaryTalkPicture(t.mercenaryTalk)
			return pic, win, ok
		case rec.Tokens.Has(data.NPCTokenPlatoon):
			pic, ok := t.platoonTalkPicture(speaker)
			return pic, win, ok
		}
	}
	return t.resolver.SpeakerFace(speaker)
}
