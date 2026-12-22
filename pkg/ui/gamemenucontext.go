package ui

// GameMenuRelation is one live roster slot as the Diplomacy Settings window
// presents it: the Player's name and the local Player's mark of each column
// kind toward it. The Client does not duplicate the simulation relation bit
// masks.
type GameMenuRelation struct {
	Slot  uint32
	Name  string
	Marks [DiplomacyColumnKinds]bool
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
	// seam, taken when that answers the character list.
	GameMenuExitLeavesMap
)

// take is the one exit body. It is given the map's advance seam and reports
// whether it took the exit, with the notice destination it reached.
func (x GameMenuExit) take(advance MapAdvance) (dest NoticeDest, msg string, open MapOpener, taken bool) {
	if x != GameMenuExitLeavesMap {
		return 0, "", nil, false
	}
	dest, msg, open = advance(NoticeLeave)
	return dest, msg, open, dest == NoticeToCharacters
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
	// Diplomacy keeps the window's relations; nil shows them unchangeable.
	Diplomacy GameMenuDiplomacy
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
func (v *Viewer) SetNetChangeMap(fn func(initiate bool) (NetGame, string)) {
	if v != nil {
		v.netChangeMap = fn
	}
}

// SetNetPoll installs the packet poll run while an in-game menu holds the map.
func (v *Viewer) SetNetPoll(fn func()) {
	if v != nil {
		v.netPoll = fn
	}
}

// RequestNetChangeMap marks that the remote peer asked for Change Map.
func (v *Viewer) RequestNetChangeMap() {
	if v != nil {
		v.netChangePending = true
	}
}

// TakeNetChangeMap reports and clears a remote Change Map request.
func (v *Viewer) TakeNetChangeMap() bool {
	if v == nil || !v.netChangePending {
		return false
	}
	v.netChangePending = false
	return true
}

func (v *Viewer) pollNet() {
	if v != nil && v.netPoll != nil {
		v.netPoll()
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
	c.Objectives = append([]QuestObjective(nil), c.Objectives...)
	return c
}

// leaveSessionMap ends a multiplayer session's map through the exit the game
// menu takes, so closing the program writes the character as leaving does.
func (f *flow) leaveSessionMap() {
	if f == nil || f.viewer == nil || f.advance == nil || (f.screen != ScreenMap && f.screen != ScreenGameMenu) {
		return
	}
	if f.viewer.readGameMenuContext().Exit == GameMenuExitLeavesMap {
		GameMenuExitLeavesMap.take(f.advance)
	}
}
