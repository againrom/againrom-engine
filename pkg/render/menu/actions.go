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
// EscapeStays makes Escape on the menu do nothing instead of ending the
// program.
// CaptionAfterMove shows no button under a resting pointer after a return to
// the menu until the pointer moves (R2-ENGINE-565). CreditsCatchUp keeps what
// a tick leaves of the credits' gap, so the roll rises one pixel per 23 ms at
// our tick rate too, never two at once (R2-ENGINE-6062).
type Actions struct {
	Buttons          [ButtonCount]Button
	EscapeStays      bool
	CaptionAfterMove bool
	CreditsCatchUp   bool
	DragLatches      bool // Selection.Drag follows a held press (MENU-364, R2-ENGINE-6064)
	// CreditsKeepModifiers: Shift, Ctrl and Pause leave the credits open
	// (R2-ENGINE-6062); off, any key closes them (FAME-031).
	CreditsKeepModifiers bool
	// FilmsListedAtOnce lists a film before it plays, skipped or missing, and
	// the intro always (R2-ENGINE-423); off, its first frame lists it.
	FilmsListedAtOnce bool
	BlackAfterReplay  bool // Return to the list on black (MENU-ROUTE-163).
}

// FirstActions binds the first game's eight buttons.
var FirstActions = func() Actions {
	t := Actions{}
	t.Buttons[NewGameButton-1] = Button{ActionNewGame, "new game"}
	t.Buttons[MultiplayerButton-1] = Button{ActionMultiplayer, "multi player"}
	t.Buttons[LoadGameButton-1] = Button{ActionLoad, "load game"}
	t.Buttons[HallOfFameButton-1] = Button{ActionHallOfFame, "hall of fame"}
	t.Buttons[CutscenesButton-1] = Button{ActionCutscenes, "cutscenes"}
	t.Buttons[CreditsButton-1] = Button{ActionCredits, "credits"}
	t.Buttons[ServerButton-1] = Button{ActionServer, "server"}
	t.Buttons[ExitButton-1] = Button{ActionExit, "exit"}
	t.DragLatches = true
	t.BlackAfterReplay = true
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
	EscapeStays:          true,
	CaptionAfterMove:     true,
	CreditsCatchUp:       true,
	DragLatches:          true,
	CreditsKeepModifiers: true,
	FilmsListedAtOnce:    true,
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
	return a != nil && !hasSave && a.Binding(b).Action == ActionLoad
}
