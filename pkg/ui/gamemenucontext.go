package ui

// GameMenuRelation is one live roster slot as the Diplomacy Settings window
// presents it: the Player's name and the local Player's mark of each column
// kind toward it. The Client does not duplicate the simulation relation bit
// masks. Score is his points as text, empty when the session keeps none;
// Removable says that the local Player may put him out of the session.
type GameMenuRelation struct {
	Slot      uint32
	Name      string
	Score     string
	Marks     [DiplomacyColumnKinds]bool
	Removable bool
	// Entry tells the player from one who had the slot before him.
	Entry uint32
}

// DiplomacyColumn is what one column of the Diplomacy Settings window marks.
type DiplomacyColumn uint8

const (
	DiplomacyEnemy DiplomacyColumn = iota
	DiplomacyAlliance
	DiplomacyVisible
	DiplomacySilent
	DiplomacyColumnKinds
)

// GameMenuDiplomacy takes the relations the Diplomacy Settings window's OK
// keeps.
type GameMenuDiplomacy func([]GameMenuRelation) bool

// QuestObjective is one shown row of the objectives window: its text and the
// subobj.256 frame its state selects, NoObjectiveMark for none
// (R2-ENGINE-888, R2-ENGINE-889).
type QuestObjective struct {
	Text string
	Mark int
}

const NoObjectiveMark = -1

// GameMenuExit says what the menu's exit row does on a map. The zero value
// takes no exit of its own.
type GameMenuExit uint8

const (
	// GameMenuExitToMain takes no exit of its own: the row goes on to the main menu.
	GameMenuExitToMain GameMenuExit = iota
	// GameMenuExitLeavesMap ends a multiplayer session's map through the advance
	// seam, taken when that answers a page.
	GameMenuExitLeavesMap
)

// take is the one exit body. It is given the map's advance seam and the exit's
// action, and reports whether it took the exit, with the destination reached.
func (x GameMenuExit) take(advance MapAdvance, action NoticeAction) (dest NoticeDest, msg string, open MapOpener, taken bool) {
	if x != GameMenuExitLeavesMap {
		return 0, "", nil, false
	}
	dest, msg, open = advance(action)
	return dest, msg, open, dest != NoticeStay
}

// GameMenuContext is the campaign/session projection read when the in-game menu
// opens. Campaign selects the decoded Load/Diplomacy and Quest gates. Objective
// and Relations supply the two owner-directed information pages; Objectives
// are the objectives window's rows below the briefing.
type GameMenuContext struct {
	Campaign bool
	// CampaignVictory selects the decoded phase-2 End Quest constructor.
	// Hand-built viewers can retain the historical campaign root without
	// claiming they own the live completion seam.
	CampaignVictory  bool
	VictoryAvailable bool
	// LeaveToTown says the running mission was entered from the town and is
	// still undecided, so a mod entry may abandon or restart it.
	LeaveToTown bool
	Exit        GameMenuExit
	Objective   string
	Objectives  []QuestObjective
	Relations   []GameMenuRelation
	// live are Relations as the map gave them, without what OK kept since.
	live []GameMenuRelation
	// Teams are the lines of a team session's sides, shown in the Diplomacy
	// window's bars after the players.
	Teams []string
	// Diplomacy keeps the window's relations; nil shows them unchangeable.
	Diplomacy GameMenuDiplomacy
	// Disconnect puts a Removable player out of the session: the one of slot and
	// entry, not one who has the slot since.
	Disconnect func(slot, entry uint32)
}

// Session says the map is a multiplayer session: no save, no load.
func (c GameMenuContext) Session() bool { return c.Exit == GameMenuExitLeavesMap }

// GameMenuContextSource reads the current live game. A function is used so a
// relation changed by a mission script is read at menu open rather than copied
// when the map was loaded.
type GameMenuContextSource func() GameMenuContext

// GameMenuTipsSource and GameMenuTipsSink expose the existing persistent Tips
// Mode preference without making the Client know where it is stored.
type GameMenuTipsSource func() bool
type GameMenuTipsSink func(bool)

// GameMenuSoundSource and GameMenuSoundSink expose this process's current audio
// settings. available distinguishes a configurable device/archive pair from a
// silent installation. A sink error means the live change could not be saved.
type GameMenuSoundSource func() (enabled bool, volume int, available bool)
type GameMenuSoundSink func(enabled bool, volume int) error

// SetGameMenuContext installs the source associated with this map viewer.
func (v *Viewer) SetGameMenuContext(src GameMenuContextSource) {
	if v != nil {
		v.gameMenuContext = src
	}
}

// SetNetChangeMap installs the Change Map transition for a network session.
func (v *Viewer) SetNetChangeMap(fn func(initiate bool) (NetGame, string, error)) {
	if v != nil {
		v.netChangeMap = fn
	}
}

// SetUnstored states why the session's character was not stored whole, for the
// page after the map to show; an empty line takes it back.
func (v *Viewer) SetUnstored(line string) {
	if v != nil {
		v.unstored = line
	}
}

func (v *Viewer) unstoredLine() string {
	if v == nil {
		return ""
	}
	return v.unstored
}

// leaveTo leaves the map for then's page. A character not stored whole is told
// first, in the notice window over the session's character list.
func (f *flow) leaveTo(then func()) {
	line, list := f.viewer.unstoredLine(), f.loadUI.session
	f.leaveMap()
	if line == "" || list == nil || f.menuFont == nil {
		then()
		return
	}
	list("")
	f.showUnstored(line, then)
}

// showUnstored puts line in the open list page's notice window; then runs as
// it closes.
func (f *flow) showUnstored(line string, then func()) {
	if line == "" {
		return
	}
	if f.menuFont == nil {
		f.sayEngine(line)
		return
	}
	w := &dialogRun{}
	w.Title, w.Answers = f.word("characters.title"), dialogAnswers(f.word("load.mods.ok"))
	w.Runs = []noticeRow{{{Text: line}}}
	f.loadUI.resetPointer()
	f.loadUI.mismatch, f.loadUI.closed = w, then
}

// SetNetPoll installs the packet poll run each frame of a network session,
// whatever screen stands over its map.
func (v *Viewer) SetNetPoll(fn func()) {
	if v != nil {
		v.netPoll = fn
	}
}

// NetEnd is what the end of a network session does to the front end.
type NetEnd uint8

const (
	netRuns NetEnd = iota
	// NetEndNotice shows the map, whose notice names the session's end or the
	// mission's outcome.
	NetEndNotice
	// NetEndChangeMap goes to Select map to play over the same connection.
	NetEndChangeMap
	// NetEndOut closes the map of a player taken off it, with no notice.
	NetEndOut
)

// RequestNetEnd tells the front end that the network session ended.
func (v *Viewer) RequestNetEnd(end NetEnd) {
	if v != nil {
		v.netEnd = end
	}
}

// stepNetSession polls the running network session and acts on its end, on
// every screen alike; it reports whether the end took the frame.
func (f *flow) stepNetSession() bool {
	v := f.viewer
	if v == nil {
		return false
	}
	if v.netPoll != nil {
		v.netPoll()
	}
	end := v.netEnd
	v.netEnd = netRuns
	switch end {
	case NetEndNotice:
		f.closeMapPages()
		return true
	case NetEndChangeMap:
		f.changeSessionMap(false)
		return true
	case NetEndOut:
		f.closeMapPages()
		if f.advance != nil {
			f.takeNoticeAction(NoticeLeave)
		}
		return true
	}
	return f.showRoundResult()
}

// closeMapPages brings the running map back to the front, whatever stands
// over it: the Shop or Inn page and the documents by their cover row, a list
// page by its Cancel, the game menu by the menu's own close. What the map
// screen draws itself goes with its viewer (R2-ENGINE-5617).
func (f *flow) closeMapPages() {
	if f.viewer != nil {
		f.viewer.coverRequests = 0
	}
	if f.cover.up {
		f.closeCover()
	}
	if _, open := f.openPage(); open {
		f.closeLoad()
	}
	if f.screen != ScreenMap {
		f.closeGameMenu()
		f.setScreen(ScreenMap)
	}
}

func (v *Viewer) readGameMenuContext() GameMenuContext {
	if v == nil || v.gameMenuContext == nil {
		// A hand-built viewer has no campaign completion seam. It retains the
		// historical campaign menu root, but cannot claim the phase-2 Victory
		// constructor; production map doors always install an explicit source.
		return GameMenuContext{Campaign: true}
	}
	c := v.gameMenuContext()
	c.Relations = append([]GameMenuRelation(nil), c.Relations...)
	c.live = c.Relations
	c.Objectives = append([]QuestObjective(nil), c.Objectives...)
	return c
}

// leaveSessionMap ends a multiplayer session's map through the exit the game
// menu takes, so closing the program writes the character as leaving does,
// whatever page stands over the map.
func (f *flow) leaveSessionMap() {
	if f == nil || f.viewer == nil || f.advance == nil {
		return
	}
	if f.viewer.readGameMenuContext().Exit == GameMenuExitLeavesMap {
		GameMenuExitLeavesMap.take(f.advance, NoticeLeave)
	}
}

func (f *flow) closeSession() bool {
	f.leaveSessionMap()
	if f.viewer.unstoredLine() == "" {
		return true
	}
	f.closeMapPages()
	f.leaveTo(func() { f.menuExit = true })
	return f.takeMenuExit()
}
