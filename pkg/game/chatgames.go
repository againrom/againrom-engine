package game

import (
	"strings"
	"time"

	"againrom/pkg/formats/alm"
)

// chatKey names one debug-letter operation.
type chatKey uint8

const (
	chatKeyTurnTrace chatKey = iota + 1
	chatKeyScriptTrace
	chatKeySafeMode
	chatKeyHelp
	chatKeyLastTurn
	chatKeyUnits
)

// chatAdapter is one game's chat command adapter: its command table, the
// admission columns a command line passes before the table is searched, its
// debug letters and the rules the parser defers to. The parser holds no rule
// of either game.
type chatAdapter struct {
	commands []chatCommandRow
	// participantRule refuses every command on a map declaring more than one
	// participant (MENU-100).
	participantRule bool
	// hostOutsideCampaign tests only the host and latency commands outside
	// the campaign (R2-ENGINE-296).
	hostOutsideCampaign bool
	// unlockGate, when set, is the prefix a locked Player's line may only
	// unlock with; the unlock runs no command (R2-ENGINE-297).
	unlockGate string
	// trimsBlanks: the blanks after each token the parser takes off a command
	// line go with it (R2-ENGINE-295); those behind a count stay
	// (R2-ENGINE-6760).
	trimsBlanks bool
	keys        map[byte]chatKey
	help        []string
	// oneBlankRow: the empty rows of the unit statistics show as one blank row
	// (R2-ENGINE-5260).
	oneBlankRow bool
	maxStatUnit uint16
	// echo prints the debug letters' state lines.
	echo      bool
	replyTime time.Duration
	// letterTime is how long a debug letter's line stands.
	letterTime time.Duration
	// timeUnit is the unit the turn statistics print their times in.
	timeUnit time.Duration
	// launchLine is what the launch flag submits; unlockOnLoad also submits it
	// at a LOAD into a mission.
	launchLine   string
	unlockOnLoad bool
}

// chatGame is the adapter of the mission's campaign service. A session map
// takes the second game's in either game: outside the campaign it tests only
// the host and latency commands (R2-ENGINE-296, DIV-6711).
func (mw *mapWorld) chatGame() *chatAdapter {
	if mw.mission.session() {
		return &secondChat
	}
	return mw.mission.campaign().chat
}

// The first game's commands: MENU-099 through MENU-114, MENU-062 for the debug
// letters.
var firstChat = chatAdapter{
	commands: []chatCommandRow{
		{text: "#create ", effect: chatCreate, gate: chatUnlocked, refuse: 6, reply: 7, foldGold: true},
		{text: "#modify ", effect: chatModify, modifiers: []chatModifierRow{
			{text: "+god", op: chatModifyGod, reply: 7},
			{text: "+spell ", op: chatModifySpell, reply: 7, book: true},
			{text: "+spells", op: chatModifyAllSpells, reply: 7, spells: 28},
			{text: "+knowledge", op: chatModifyKnowledge, reply: 7},
		}},
		{text: "#summon ", effect: chatSummon, gate: chatUnlocked, refuse: 6, heroAlone: true},
		{text: "#killall", effect: chatKillHostile, gate: chatUnlocked, refuse: 6, reply: 7},
		{text: "#kill all", effect: chatKillHostile, gate: chatUnlocked, refuse: 6, reply: 7},
		{text: "#kill cheaters", effect: chatKillCheaters, gate: chatUnlocked, refuse: 6},
		{text: "#kill ", effect: chatKillNamed, gate: chatUnlocked, refuse: 6, reply: 7},
		{text: "#pickup all", effect: chatPickupAll, gate: chatUnlocked, refuse: 6, reply: 7, line: "All sacks picked up"},
		{text: "#show map", effect: chatShowMap, gate: chatUnlocked, refuse: 6, reply: 7},
		{text: "#hide map", effect: chatHideMap, gate: chatUnlocked, refuse: 6, reply: 7},
		{text: "#victory", effect: chatVictory, gate: chatUnlocked, refuse: 6},
		{text: "#event ", effect: chatEventDialogue},
		{text: "#Chicken", effect: chatUnlock, reply: 5, line: "Player %s enable cheating."},
	},
	keys: map[byte]chatKey{'D': chatKeyTurnTrace, 'T': chatKeyScriptTrace, 'Q': chatKeySafeMode, 'H': chatKeyHelp, 'I': chatKeyLastTurn, 'U': chatKeyUnits},
	help: []string{"<Alt-h> Help", "<Alt-q> Safe mode", "<Alt-t> Script tracing", "<Alt-i> Turn statistics", "<Alt-d> Turn tracing", "<Alt-u> Mission units stats"},
	echo: true, replyTime: 3 * time.Second, letterTime: 3 * time.Second, timeUnit: time.Millisecond, participantRule: true,
	launchLine: "#Chicken",
}

// secondUnlock is the prefix R2-ENGINE-297's check accepts.
const secondUnlock = "##Cowar"

// The second game's commands: R2-ENGINE-295 (texts and order), R2-ENGINE-296
// (campaign only; host and latency commands outside it), R2-ENGINE-297 (the
// unlock gate), R2-ENGINE-298 (replies), R2-ENGINE-299 to R2-ENGINE-303 (the
// commands), R2-ENGINE-304 and R2-ENGINE-5260 (debug letters). DIV-2774,DIV-2776.
var secondChat = chatAdapter{
	commands: []chatCommandRow{
		{text: "#kick ", effect: chatKick, gate: chatHost},
		{text: "#disconnect ", effect: chatDisconnect, gate: chatHost, fold: true},
		{text: "#locate ", effect: chatLocate, gate: chatHost},
		{text: "#set latency ", gate: chatHost},
		{text: "#show latency", gate: chatHost},
		{text: "#ready", effect: chatReady, gate: chatHost},
		{text: "#create ", effect: chatCreate, reply: 7, foldGold: true},
		{text: "#modify ", effect: chatModify, modifiers: []chatModifierRow{
			{text: "+god", op: chatModifyGod, reply: 7},
			{text: "+spell ", op: chatModifySpell, reply: 7, book: true},
			{text: "+spells", op: chatModifyAllSpells, reply: 7, spells: 29, book: true},
			{text: "+knowledge", op: chatModifyNothing},
		}},
		{text: "#summon ", effect: chatSummon},
		{text: "#killall", effect: chatKillHostile, reply: 7},
		{text: "#kill all", effect: chatKillHostile, reply: 7},
		{text: "#kill cheaters", effect: chatKillCheaters},
		{text: "#kill ", effect: chatKillNamed, reply: 7},
		{text: "#pickup all", effect: chatPickupAll, reply: 7},
		{text: "#show map", effect: chatShowMap, reply: 7},
		{text: "#hide map", effect: chatHideMap, reply: 7},
		{text: "#victory", effect: chatVictory},
		{text: "#event ", effect: chatEventMessage},
	},
	hostOutsideCampaign: true, unlockGate: secondUnlock, trimsBlanks: true,
	keys:      map[byte]chatKey{'D': chatKeyTurnTrace, 'T': chatKeyScriptTrace, 'Q': chatKeySafeMode, 'H': chatKeyHelp, 'I': chatKeyLastTurn, 'U': chatKeyUnits},
	help:      []string{"<Alt-h> This help", "<Alt-q> Safe mode on/off", "<Alt-t> Script tracing on/off", "<Alt-i> Last turn full info", "<Alt-d> Turn timings debug", "<Alt-u> XP statistics"},
	replyTime: 5 * time.Second, letterTime: 10 * time.Second, timeUnit: time.Microsecond, oneBlankRow: true, maxStatUnit: 10000,
	launchLine: secondUnlock, unlockOnLoad: true,
}

// after is what stands behind the first n bytes of a command line or argument.
func (g *chatAdapter) after(s string, n int) string {
	if s = s[n:]; g.trimsBlanks {
		s = strings.TrimLeft(s, " \t\r\n")
	}
	return s
}

// admit is the one admission of a command line, read from the adapter's
// columns in order: the participant rule, the campaign's command set, the
// unlock gate.
func (g *chatAdapter) admit(mw *mapWorld, line string) chatAdmission {
	if g.participantRule && mw.mission.state != nil && mw.mission.state.Map != nil && alm.SessionMode(mw.mission.state.Map.Meta.Word70) {
		return chatEnds
	}
	if g.hostOutsideCampaign && !mw.cheats.campaign {
		return chatHostCommands
	}
	if g.unlockGate == "" || mw.cheats.privilege[mw.localSlot] > 50 {
		return chatCommands
	}
	if strings.HasPrefix(line, g.unlockGate) {
		mw.chatUnlock("", 5)
	}
	return chatEnds
}
