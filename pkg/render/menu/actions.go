package menu

// Action is what releasing a main-menu button does. The front end binds each
// action to one screen; ActionNone draws the button and does nothing.
type Action uint8

const (
	ActionNone Action = iota
	ActionNewGame
	ActionLoad
	ActionHallOfFame
	ActionCutscenes
	ActionCredits
	ActionExit
	// ActionMultiplayer opens the character list page (MENU-168,
	// R2-ENGINE-1844).
	ActionMultiplayer
	// ActionServer opens the same page with the answer Create already given:
	// the game its character hosts (DIV-2369).
	ActionServer
)

// MultiplayerButton is the first game's Multiplayer button: button 2 posts
// the message that shows the character page (MENU-168, MENU-ROUTE-163).
// ServerButton is its Server (MENU-172).
const (
	MultiplayerButton = 2
	ServerButton      = 6
)

// Button is one main-menu button's binding: its action and the scenario word
// that names it, or none.
type Button struct {
	Action Action
	Name   string
}

// Actions is one game's main-menu binding table, indexed by button 1..8 at
// [0..7].
//
// LoadNeedsSave locks every ActionLoad button while the front end reports no
// save file. A locked button shows its hover but a release on it posts
// nothing. EscapeStays makes Escape on the menu do nothing instead of ending
// the program, HallKeepsEscape makes the Hall of Fame the menu opens ignore
// Escape, and EndingKeepsEscape the hall that ends a campaign.
// CaptionAfterMove shows no button under a resting pointer after a return to
// the menu until the pointer moves. CreditsCatchUp makes the credits roll
// take every one-pixel step the elapsed time holds, so it rises one pixel per
// 23 ms whatever the tick rate (R2-ENGINE-565).
type Actions struct {
	Buttons           [ButtonCount]Button
	LoadNeedsSave     bool
	EscapeStays       bool
	HallKeepsEscape   bool
	EndingKeepsEscape bool
	CaptionAfterMove  bool
	CreditsCatchUp    bool
	DragLatches       bool // Selection.Drag follows a held press (MENU-364)
}

// FirstActions binds the first game's eight buttons. An Escape key-down with
// a hall open posts nothing (MISSION-181).
var FirstActions = func() Actions {
	t := Actions{HallKeepsEscape: true, EndingKeepsEscape: true}
	t.Buttons[NewGameButton-1] = Button{ActionNewGame, "new game"}
	t.Buttons[MultiplayerButton-1] = Button{ActionMultiplayer, "multi player"}
	t.Buttons[LoadGameButton-1] = Button{ActionLoad, "load game"}
	t.Buttons[HallOfFameButton-1] = Button{ActionHallOfFame, "hall of fame"}
	t.Buttons[CutscenesButton-1] = Button{ActionCutscenes, "cutscenes"}
	t.Buttons[CreditsButton-1] = Button{ActionCredits, "credits"}
	t.Buttons[ServerButton-1] = Button{ActionServer, "server"}
	t.Buttons[ExitButton-1] = Button{ActionExit, "exit"}
	t.DragLatches = true
	return t
}()

// SecondActions is the second game's table in mask order (R2-ENGINE-436,
// R2-ENGINE-437): button i+1 answers mask value 0x80+0x10*i. Button 2 (0x426,
// read as multiplayer) opens the character list (R2-ENGINE-1844); button 6
// is 0x487, the web server list (DIV-2369). Load is locked while
// no game*.sav exists. Escape changes nothing on the menu or on the Hall of
// Fame, and a return to the menu shows no caption until the pointer moves
// (R2-ENGINE-565).
var SecondActions = Actions{
	Buttons: [ButtonCount]Button{
		{ActionNewGame, "new game"},
		{ActionMultiplayer, "multi player"},
		{ActionCutscenes, "cutscenes"},
		{ActionCredits, "credits"},
		{ActionLoad, "load game"},
		{ActionServer, "server"},
		{ActionHallOfFame, "hall of fame"},
		{ActionExit, "exit"},
	},
	LoadNeedsSave:    true,
	EscapeStays:      true,
	HallKeepsEscape:  true,
	CaptionAfterMove: true,
	CreditsCatchUp:   true,
}

// Binding is button b's binding, or the zero Button outside 1..8 or without
// assets.
func (a *Assets) Binding(b int) Button {
	if a == nil || b < 1 || b > ButtonCount {
		return Button{}
	}
	return a.Layout.Actions.Buttons[b-1]
}

// Bindings is the whole table the assets were loaded with.
func (a *Assets) Bindings() Actions {
	if a == nil {
		return Actions{}
	}
	return a.Layout.Actions
}

// Locked reports whether button b is locked while the front end reports
// hasSave.
func (a *Assets) Locked(b int, hasSave bool) bool {
	return a != nil && a.Layout.Actions.LoadNeedsSave && !hasSave && a.Binding(b).Action == ActionLoad
}
