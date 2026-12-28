package ui

// GameMenuRows are a game's menu root rows per place; nil is the first game's.
type GameMenuRows struct {
	Mission, Town []GameMenuRowSpec
	// TownBottomMargin is the room under the town root's last row when the
	// engine's rows lengthen the panel; zero keeps the common margin.
	TownBottomMargin int
}

// GameMenuRowSpec is one root row: label word, key, action, and when it is
// listed and enabled.
type GameMenuRowSpec struct {
	word     menuWord
	fallback menuKey
	action   gameMenuAction
	shown    menuRowCondition
	enabled  menuRowCondition
}

// menuKey is a row's key letter; with menuKeyFixed the label's `~` does not
// replace it.
type menuKey uint16

const menuKeyFixed menuKey = 0x100

type menuWord int

const (
	menuWordSave menuWord = iota
	menuWordLoad
	menuWordDiplomacy
	menuWordGameOptions
	menuWordSoundOptions
	menuWordQuestObjectives
	menuWordEndQuest
	menuWordAbort
	menuWordReturn
	menuWordKeys
	menuWordRoundList
)

func (w Words) menuWord(k menuWord) string {
	switch k {
	case menuWordSave:
		return w.MenuSave
	case menuWordLoad:
		return w.MenuLoad
	case menuWordDiplomacy:
		return w.MenuDiplomacy
	case menuWordGameOptions:
		return w.MenuGameOptions
	case menuWordSoundOptions:
		return w.MenuSoundOptions
	case menuWordQuestObjectives:
		return w.MenuQuestObjectives
	case menuWordEndQuest:
		return w.MenuEndQuest
	case menuWordAbort:
		return w.MenuAbort
	case menuWordRoundList:
		return w.RoundList
	case menuWordKeys:
		return w.Engine.Text("menu.keys") // UTF-8; the flow converts it
	}
	return w.MenuReturn
}

type menuRowCondition int

const (
	menuRowAlways menuRowCondition = iota
	menuRowCampaign
	// menuRowNoLoad is a map whose menu lists no Load: a standalone map or a
	// multiplayer session.
	menuRowNoLoad
	menuRowCampaignSave
	menuRowCanLoad
	menuRowCanSound
	menuRowTownSave
	menuRowSaves
	menuRowCampaignSaves
	menuRowArena
	menuRowNoArena
)

type gameMenuRowState struct {
	campaign, canSave, canLoad, canSound bool
	// townSaveClosed is the town Save row's save point closed.
	townSaveClosed bool
	session        bool
	// arena is a session with a list of players by score.
	arena bool
}

func (s gameMenuRowState) holds(c menuRowCondition) bool {
	switch c {
	case menuRowCampaign:
		return s.campaign
	case menuRowNoLoad:
		return !s.campaign || s.session
	case menuRowCampaignSave:
		return s.campaign && s.canSave
	case menuRowCanLoad:
		return s.canLoad
	case menuRowCanSound:
		return s.canSound
	case menuRowTownSave:
		return !s.townSaveClosed
	case menuRowSaves:
		return !s.session
	case menuRowCampaignSaves:
		return s.campaign && !s.session
	case menuRowArena:
		return s.arena
	case menuRowNoArena:
		return !s.arena
	}
	return true
}

// firstGameMenuRows: the mission (MENU-ITEM-011) shows Load or Diplomacy by
// the campaign boolean (the pair is exclusive, R2-ENGINE-2712), and a
// multiplayer session Diplomacy, as the second game's session menu shows it;
// quest objectives keeps the inert immediate M
// behind its `~Q` and gives its place to the arena's list with the key C
// (R2-ENGINE-6259), and the town's Abort Game the immediate E (MENU-KEY-013).
// The town (MENU-ITEM-012) puts Save before Load. Keys is the engine's row
// (DIV-4939); the second game's mission shares these rows.
var firstGameMenuRows = GameMenuRows{
	Mission: []GameMenuRowSpec{
		{menuWordSave, 'S', gameMenuSave, menuRowSaves, menuRowCampaignSave},
		{menuWordLoad, 'L', gameMenuLoad, menuRowCampaignSaves, menuRowCanLoad},
		{menuWordDiplomacy, 'D', gameMenuDiplomacy, menuRowNoLoad, menuRowAlways},
		{menuWordGameOptions, 'O', gameMenuGameOptions, menuRowAlways, menuRowAlways},
		{menuWordSoundOptions, 'N', gameMenuSoundOptions, menuRowAlways, menuRowCanSound},
		{menuWordKeys, 'K', gameMenuKeys, menuRowAlways, menuRowAlways},
		{menuWordQuestObjectives, 'M', gameMenuQuestObjectives, menuRowNoArena, menuRowCampaign},
		{menuWordRoundList, menuKeyFixed | 'C', gameMenuShowRoundList, menuRowArena, menuRowAlways},
		{menuWordEndQuest, 'E', gameMenuEndQuest, menuRowAlways, menuRowAlways},
		{menuWordReturn, 'R', gameMenuReturn, menuRowAlways, menuRowAlways},
	},
	Town: []GameMenuRowSpec{
		{menuWordSave, 'S', gameMenuSave, menuRowSaves, menuRowTownSave},
		{menuWordLoad, 'L', gameMenuLoad, menuRowSaves, menuRowAlways},
		{menuWordGameOptions, 'O', gameMenuGameOptions, menuRowAlways, menuRowAlways},
		{menuWordSoundOptions, 'N', gameMenuSoundOptions, menuRowAlways, menuRowAlways},
		{menuWordAbort, 'E', gameMenuAbortGame, menuRowAlways, menuRowAlways},
		{menuWordReturn, 'R', gameMenuReturn, menuRowAlways, menuRowAlways},
	},
}

// SecondGameMenuRows: the town statue's popup is the five buttons of
// R2-ENGINE-441 and R2-ENGINE-569, dialogs.txt rows 34, 35, 37, 77 and 40
// with the keys S, L, N, E and R read from a data block, not from the row
// text, and Game Options, which the engine adds in the town of both games
// (DIV-2126) with the mission row's key; the mission keeps the first game's
// rows.
var SecondGameMenuRows = GameMenuRows{
	TownBottomMargin: 34,
	Town: []GameMenuRowSpec{
		{menuWordSave, menuKeyFixed | 'S', gameMenuSave, menuRowSaves, menuRowTownSave},
		{menuWordLoad, menuKeyFixed | 'L', gameMenuLoad, menuRowSaves, menuRowAlways},
		{menuWordGameOptions, 'O', gameMenuGameOptions, menuRowAlways, menuRowAlways},
		{menuWordSoundOptions, menuKeyFixed | 'N', gameMenuSoundOptions, menuRowAlways, menuRowAlways},
		{menuWordAbort, menuKeyFixed | 'E', gameMenuAbortGame, menuRowAlways, menuRowAlways},
		{menuWordReturn, menuKeyFixed | 'R', gameMenuReturn, menuRowAlways, menuRowAlways},
	},
}

func (p GameMenuProfile) rowsAt(s gameMenuSurface) []GameMenuRowSpec {
	rows, first := p.Rows.Mission, firstGameMenuRows.Mission
	if s == gameMenuTown {
		rows, first = p.Rows.Town, firstGameMenuRows.Town
	}
	if rows == nil {
		return first
	}
	return rows
}

// gameMenuRootRows builds one place's root rows from its data.
func gameMenuRootRows(specs []GameMenuRowSpec, w Words, s gameMenuRowState) []gameMenuRow {
	rows := make([]gameMenuRow, 0, len(specs))
	for _, r := range specs {
		if !s.holds(r.shown) {
			continue
		}
		rows = append(rows, gameMenuRow{Label: w.menuWord(r.word), Fallback: byte(r.fallback), FixedKey: r.fallback&menuKeyFixed != 0,
			Action: r.action, Enabled: s.holds(r.enabled)})
	}
	return rows
}
