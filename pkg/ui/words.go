package ui

import (
	"slices"

	"againrom/pkg/words"
)

// Words is the set of program-chosen words this build resolves from the
// install.
//
// A FIELD PER SCALAR WORD OR ONE INDEXED TABLE PER DECODED TABLE. AuthoredWords
// fills the production positions with English fallback strings, and resolution
// overwrites fields the install states a line for. An unresolved word is a
// visible default rather than a missing key that draws as nothing.
//
// Installed fields have a decoded index or finite table. The few owner-authored
// controls and units are named explicitly; this is not a general translation
// table for arbitrary prose or unidentified callback targets.
type Words struct {
	// TEXT-HOVERCHAR-050 / TEXT-HOVERROOM-051 / TEXT-HOVERTEXT-052:
	// finite main.txt table, indexed by the confirmed hover consumers.
	// Missing installed entries stay empty and suppress that tooltip.
	// Slots 285..357 are the map Inn page's quest card lines, map regions
	// and captions; the engine's words fill those the install lacks.
	Hover [358]string
	// CardHints: the attribute and combat rows of the hero sheet give their
	// hint by the original's columns (R2-ENGINE-6056).
	CardHints bool
	SiteHints [19]string // TEXT-HOVERTEXT-052, sites.txt local marker indices.
	// The dialogue and legacy single-button panel control, global slot 77
	// (`MENU-STRTAB-008`, L06181). Success and failure use their own
	// decoded two-control labels below.
	NoticeButton string

	// The mission-outcome panels, global slots 140 and 141
	// (`MENU-STRTAB-008`, L06182 and L06183).
	MissionWon  string
	MissionLost string

	// The `Pause` key's own modal text, global slot 119 (`AI-KEY-125`, and its
	// evidence `keyboard.tsv` row 20: "Pause | map | campaign phase 2 | show
	// modal text main.txt[119]"). The index is the claim's, which is this
	// type's membership rule exactly.
	PauseNotice string

	// NoHeroSelected is global slot 51: the line the original centres on an
	// empty spellbook strip while no hero is selected (DIV-2264). It has no
	// authored fallback: an install without the string draws the strip empty.
	NoHeroSelected string

	// HelpText is `text/help.txt` whole, as shipped (TEXT-086), shown by
	// the F1 panel. It has no authored fallback: an install without the file
	// opens no panel.
	HelpText string

	// The floating tip panel's two captioned controls, global main.txt slots
	// 127 and 128 (`TOWN-206`). They belong to the same install-resolved word
	// set as every other program-chosen caption; the tip body remains the
	// separate text/tips payload selected by its screen.
	TipClose    string
	TipShowNext string

	MenuSave            string
	MenuLoad            string
	MenuDiplomacy       string
	MenuGameOptions     string
	MenuSoundOptions    string
	MenuQuestObjectives string
	QuestHeading        string
	MenuEndQuest        string
	MenuReturn          string
	MenuAbort           string
	MenuChangeMap       string
	MenuVictory         string
	// OutcomeContinue is dialogs.txt's local string 154, the second control on
	// the campaign-success panel (MISSION-VICTORY-029).
	OutcomeContinue string
	// NewMission is patch.txt row 0x61, the line the second game's script
	// event 250 posts (R2-ENGINE-891).
	NewMission string
	// RestartLastMission is patch.txt row 55, the label of the second
	// game's mission-start save (R2-ENGINE-271, R2-ENGINE-571).
	RestartLastMission string
	// AbortToTown is patch.txt row 95, the label of the second game's
	// town-leave save (R2-ENGINE-271).
	AbortToTown string
	// QuestAccepted is patch.txt row 0x58, the line a quest taken at a map
	// Inn posts (owner observation, DIV-5310).
	QuestAccepted string
	// CharacterDead is patch.txt rows 68 and 69, the two lines the second
	// game shows on a multiplayer map when the player's character dies.
	CharacterDead [2]string
	// MapChangeIn is patch.txt rows 0xca and 0xcc, the minutes and the seconds
	// before a network session's map changes, and RoundOver rows 0xd2 and 0xd3,
	// an arena round ended by its score limit and by its time
	// (R2-ENGINE-5617).
	MapChangeIn [2]string
	RoundOver   [2]string
	// SessionScore is patch.txt rows 0xb4 to 0xba, the words of the score panel
	// by SessionScoreRow, RoundList row 0xd1, the title of the arena's list
	// (R2-ENGINE-6144), and RuneNotices rows 0xc2 to 0xc9, a rune's four
	// changes for the red and the blue side (R2-ENGINE-6145).
	SessionScore [ScoreRowCount]string
	RoundList    string
	RuneNotices  [8]string
	// QuestDone, QuestFailed and QuestLost are patch.txt rows 0x59, 0x5b and
	// 0x5c, the lines a finished quest, a failed one and one that can no
	// longer be completed post (R2-ENGINE-4523). QuestReward is its payment's
	// line, with gold, experience and the item count (DIV-5310).
	QuestDone   string
	QuestFailed string
	QuestLost   string
	QuestReward string
	// QuestCancel is patch.txt row 0x60, the first button of a map Inn over an
	// open quest (R2-ENGINE-3931).
	QuestCancel string
	// MapLevels are patch.txt rows 0x62 to 0x65, the words of a map's level in
	// Select map to play; empty keeps the engine's (R2-ENGINE-5859).
	MapLevels [4]string
	// QuestNone is the one line of the QUESTS card with no quest; QuestReturn
	// the line posted once a quest is done and its reward not taken.
	QuestNone       string
	QuestReturn     string
	MenuExitMain    string
	MenuExitWindows string
	// The Diplomacy Settings window's words, dialogs.txt rows 145 (its
	// title), 79 (its header: Player, then one word over each column), 0 and
	// 1 (OK and Cancel).
	DiplomacyTitle  string
	DiplomacyHeader string
	MenuOK          string
	MenuCancel      string

	// The shop's four command-button captions, global slots 72, 70, 71 and 73
	// (`SHOP-050`, `0x48`/`0x46`/`0x47`/`0x49`), in the panel's own button
	// order (SHOP-SCREEN-035): clear-table, buy, sell, leave.
	ShopUndo string
	ShopBuy  string
	ShopSell string
	ShopExit string

	// The school's two caption sources, main.txt global slots 231 and 232
	// (TOWN-383). Prices are separate per-paint values, not these strings.
	SchoolTrain string
	SchoolExit  string

	// TOWN-391/392: active tavern captions use main.txt slots 258/259
	// for hire/fire, 242 for talk and 232 for exit. Activation replaces the
	// constructor's combined slot 243 before painting.
	TavernHire  string
	TavernHired string
	TavernFire  string
	TavernTalk  string
	TavernExit  string
	TavernSleep string

	// The command panel's own eight cell labels, main.txt global slots 0-7 in
	// the panel's own cell order — Attack, Move, Guard, Defend, Cast, Swarm,
	// Stand Ground, Retreat (`MENU-COMBAT-019`; docs/story/1001_1100/1028-command-panel
	// contract B1). AN ARRAY AND NOT EIGHT NAMED FIELDS, unlike every other
	// member of this struct: the eight are one homogeneous vocabulary
	// indexed identically to the panel's own cell constants
	// (commandpanel.go's commandCellAttack..commandCellRetreat), so the
	// array index IS the decoded index and no second mapping between a name
	// and a slot number is needed. It is still one statically-known field
	// per decoded index, which is the membership rule above; it is grouped
	// because the eight are read together, by cell, rather than by name.
	Command [8]string

	// UnitNames holds every loaded unitname.txt line; indexes outside that
	// table have no label. PanelCaptions holds the separate main.txt indexes.
	UnitNames []string
	// NPCNames holds every loaded npcnames.txt line; a unit's NPC word w
	// names line w-1 (NPCName).
	NPCNames []string
	// BuildingNames is building.txt indexed by structure class ID (line ID-1);
	// an empty entry leaves the registry's own name text.
	BuildingNames [256]string
	PanelCaptions [192]string

	// ItemStats is stats.txt's local index space. The production formatter
	// reads only the positions named by an item effect, but retaining the
	// finite table here keeps every one of its three accessor sites on this
	// same install-word value.
	ItemStats [50]string
	ItemMagic string
	// ItemCasts, ItemDamage, ItemRange and ItemRays are the weapon-borne spell
	// lines of the item description; the install states them for its own language.
	ItemCasts  string
	ItemDamage string
	ItemRange  string
	ItemRays   string
	// ItemOnKill states a weapon's spell cast on the one it kills.
	ItemOnKill string
	// ItemOnStruck states a weapon's spell put on the struck unit alone.
	ItemOnStruck string
	// ItemChance states the per cent chance a weapon's blow casts its spell.
	ItemChance string
	// ItemSpellOf and ItemSpellOfSuffix are the two words the item formatter puts
	// round a spell name on the name line of a book (main.txt lines 90 and 91).
	ItemSpellOf       string
	ItemSpellOfSuffix string
	ItemSpellNames    [30]string // spell.txt, indexed by spell ID (1..29)
	// DurationUnit is authored UI copy for nominal game seconds. The install
	// names the duration caption, while its language selector chooses this unit.
	DurationUnit string
	// ItemModes is the note of an item effect that does not last, by the
	// effect's mode: 1, 2 and 4 take their count, 8 has none.
	ItemModes [9]string

	// SpellBookNames maps spells.txt book cells to spell IDs for the shipped catalog.
	// A row joins name and description with '#'; only the name is kept.
	SpellBookNames [29]string

	// MapListSize is the map-selection list's size-column caption,
	// dialogs.txt local slot134, and MapListColumns the captions of the two
	// record-word columns, slots135 and 136 (TEXT-083).
	MapListSize    string
	MapListColumns [2]string

	SaveAcknowledgement string
	// SaveDialog is authored player copy for the explicit save choices. Unlike
	// installed table fields, its strings are UTF-8 and encoded when drawn.
	SaveDialog SaveDialogWords
	// Engine is the engine's own words in the install's language. The zero
	// Book is English.
	Engine          words.Book
	WorldHomeTitle  string
	WorldHomeDetail string
	WorldPayment    string
	SelectionStatus [4]string

	// GoldLabels are dialogs.txt entries 48 and 49, the Drop Gold dialog's two
	// labels; GoldButtons entries 0 and 1, its buttons' captions; GoldHints
	// entries 46 and 47, their hover hints (MENU-321).
	GoldLabels, GoldButtons, GoldHints [2]string

	// SkillRaised is main.txt global slots 130..139: the weapon-skill raise
	// lines Blade to Shooting, then the spell-school lines Fire to Astral, each
	// run in skill-slot order 1..5. No claim names their consumer (DIV-1449).
	SkillRaised [10]string

	// PickedUp, PickedUpNow and PickedUpPieces are main.txt global slots 85,
	// 86 and 87: the pickup line states 85 and an Item's name, then in
	// parentheses 86, the Item's count and 87 when that count is above one.
	// PickedUpGold and PickedUpGoldUnit are slots 88 and 89, around a purse
	// gain in the gold line (ITEM-PICKTEXT-145).
	PickedUp         string
	PickedUpNow      string
	PickedUpPieces   string
	PickedUpGold     string
	PickedUpGoldUnit string
	// Received is the engine's own lead of the line an Item or gold given by a
	// mission script or the cheat states, in the install's language
	// (DIV-3766, DIV-3767).
	Received string
	// ZoomNotice is the engine's own format of the line a wheel notch posts
	// when it changes the map zoom, in the install's language; its one %d is
	// the zoom in percent (DIV-4877).
	ZoomNotice string

	// SettingNotice is main.txt global slots 94..116 and 218..220 at their own
	// subscripts: the line a settings key posts for its new state (retreat
	// 94..96, formation 97..99, show health 100..101, flying damage 102..103,
	// day/night 104..105, smoothing 106..107, autohealing 218..220), the names
	// over units 367..368 of the second game's longer table, and the line the
	// speed step posts (108..116). Every other entry is empty, and an empty
	// entry posts nothing (MENU-057, MENU-058, R2-ENGINE-1180).
	SettingNotice [369]string

	// MessageColours is patch.txt rows 85 and 86: the line Ctrl+C posts for the
	// standard and the alternative message colours. The first game's table
	// ends before them.
	MessageColours [2]string
}

// authoredSkillRaised is the EN root's own main.txt[130..139], the authored
// fallback on the shop words' rule in AuthoredWords.
func authoredSkillRaised() [10]string {
	return [10]string{
		"Blade skill improved", "Axe skill improved", "Bludgeon skill improved",
		"Pike skill improved", "Shooting skill improved",
		"Fire skill improved", "Water skill improved", "Air skill improved",
		"Earth skill improved", "Astral skill improved",
	}
}

// SkillRaisedLine is the raise line for skill slot 1..5: the weapon skill's
// for a fighter, the spell school's for a mage. Slot 0 and a slot outside
// 1..5 have no line. An empty word is no word and takes the authored line.
func (w *Words) SkillRaisedLine(mage bool, slot int) (string, bool) {
	if slot < 1 || slot > 5 {
		return "", false
	}
	i := slot - 1
	if mage {
		i += 5
	}
	if w.SkillRaised[i] != "" {
		return w.SkillRaised[i], true
	}
	return authoredSkillRaised()[i], true
}

// The authored English words are the fallback for an install that does not
// state a line and the whole word set for a build with no install behind it
// — the standalone developer viewer, and every test that assembles a
// viewer by hand.
const (
	// AuthoredNoticeButton is the dialogue and outcome notices' button word.
	AuthoredNoticeButton = "OK"

	// MissionWonText and MissionLostText are the two endings. They moved here
	// from pkg/game with 0168 so that the authored words sit together;
	// pkg/game keeps exported aliases, so the names a caller already used still
	// name these values.
	MissionWonText  = "MISSION COMPLETE"
	MissionLostText = "MISSION FAILED"

	// AuthoredPauseNotice is the EN root's own resolved `main.txt[119]`,
	// legitimate as the authored fallback exactly like the four shop words and
	// the eight command labels below. It names the notice window's own button
	// word, which is why the `Pause` key reaches that window and not a second
	// display path.
	AuthoredPauseNotice = "Game paused. Click OK to continue."

	// The EN install's exact tip-control captions. They are visible fallbacks
	// for a standalone viewer or an incomplete install, on every other scalar
	// word's rule in AuthoredWords.
	AuthoredTipClose    = "Close"
	AuthoredTipShowNext = "Show tips next time"
)

// AuthoredWords is this build's own English word set.
//
// It is a FUNCTION and not a package variable, on AuthoredPanelLayout's own
// rule: a variable is writable from anywhere, and "two viewers show the same
// words" would then be true by mutation rather than by construction.
func AuthoredWords() Words {
	var english words.Book
	out := Words{
		NoticeButton: AuthoredNoticeButton,
		MissionWon:   MissionWonText,
		MissionLost:  MissionLostText,
		ItemMagic:    english.Text("item.magic"),
		ItemCasts:    "Casts",
		ItemDamage:   "Damage",
		ItemRange:    "Range",
		ItemRays:     english.Text("item.rays"),
		ItemOnKill:   english.Text("item.on_kill"),
		ItemOnStruck: english.Text("item.on_struck"),
		ItemChance:   english.Text("item.chance"),
		ItemSpellOf:  english.Text("item.spell_of"),
		DurationUnit: english.Text("item.duration_unit"),
		ItemModes:    ItemModeNotes(english.Text),
		PauseNotice:  AuthoredPauseNotice,
		TipClose:     AuthoredTipClose,
		TipShowNext:  AuthoredTipShowNext,

		// UPPER CASE, AND THE INSTALL'S ARE NOT. The shipped
		// English labels read `~Save Game`; these are this build's own since
		// 0158. Case-folding either way would need the CP866 fold 0168 leaves
		// out, so the two differ visibly and the difference is disclosed.
		MenuSave:            "~SAVE GAME",
		MenuLoad:            "~LOAD GAME",
		MenuDiplomacy:       "DIPLOMACY",
		MenuGameOptions:     "GAME ~OPTIONS",
		MenuSoundOptions:    "SOU~ND OPTIONS",
		MenuQuestObjectives: "~QUEST OBJECTIVES",
		QuestHeading:        "Quest Objectives and Hints:",
		NewMission:          "You've got a new mission!",
		RestartLastMission:  "Restart last mission",
		AbortToTown:         "Abort mission and return to town",
		QuestAccepted:       "You have accepted the quest",
		CharacterDead:       [2]string{"Your character is dead.", "Press SPACE to continue game"},
		MapChangeIn:         [2]string{"The map changes in %d min.", "The map changes in %d sec."},
		RoundOver:           [2]string{"The score limit is reached.", "The round's time is over."},
		SessionScore:        [ScoreRowCount]string{"Score", "Not all players are ready", "Ready", "Not ready", "Red", "Blue", "Score (limit %d)"},
		RoundList:           "Players by score",
		RuneNotices: [8]string{"The red flag is back at its base.", "The blue flag is back at its base.",
			"%s has taken the red flag.", "%s has taken the blue flag.", "%s has lost the red flag.", "%s has lost the blue flag.",
			"%s has brought the red flag to the blue base.", "%s has brought the blue flag to the red base."},
		QuestDone:       "You have completed the quest",
		QuestFailed:     "You have failed the quest",
		QuestLost:       "The quest can no longer be completed",
		QuestCancel:     "Cancel quest",
		QuestNone:       "NO QUESTS",
		QuestReturn:     "Return back to the Inn to get a reward!",
		QuestReward:     "Reward: %d gold, %d experience, %d items",
		MenuEndQuest:    "~END QUEST",
		MenuReturn:      "~RETURN TO GAME",
		MenuAbort:       "ABORT GAME",
		MenuChangeMap:   "CHANGE MAP",
		MenuVictory:     "~VICTORY!",
		OutcomeContinue: "CONTINUE",
		MenuExitMain:    "~EXIT TO MAIN MENU",
		MenuExitWindows: "EXIT TO ~WINDOWS",
		DiplomacyTitle:  "DIPLOMACY SETTINGS",
		DiplomacyHeader: "    PLAYER           ENEMY  ALLIANCE  SILENT",
		MenuOK:          "OK",
		MenuCancel:      "CANCEL",

		// The EN root's own resolved SHOP-050 strings, so an install with no
		// main.txt (or the standalone viewer) still shows the shipped words.
		ShopUndo:    "Undo",
		ShopBuy:     "Buy",
		ShopSell:    "Sell",
		ShopExit:    "Exit",
		SchoolTrain: "Train",
		SchoolExit:  "EXIT",
		TavernHire:  "Hire",
		TavernHired: "HIRED",
		TavernFire:  "Fire",
		TavernTalk:  "Talk",
		TavernExit:  "EXIT",
		TavernSleep: english.Text("tavern.sleep"),

		// The EN root's own resolved main.txt lines 0-7 (docs/story/1001_1100/1028-command-
		// panel, measured-at-seat premises), legitimate as the authored
		// fallback exactly like the four shop words above.
		Command: [8]string{
			"Attack", "Move", "Guard", "Defend",
			"Cast", "Swarm", "Stand Ground", "Retreat",
		},

		SaveAcknowledgement: "Your character is saved",
		SaveDialog:          saveDialogWords(english),
		WorldHomeTitle:      "TOWN",
		WorldHomeDetail:     "Return to town",
		WorldPayment:        "Reward",
		SelectionStatus:     [4]string{"No units", "selected", "Units", "selected:"},
		MapListSize:         "Size of map",
		SkillRaised:         authoredSkillRaised(),

		// The EN root's own main.txt[85..89], on the shop words' rule above.
		PickedUp:         "Picked up",
		PickedUpNow:      "now",
		PickedUpPieces:   "pieces",
		PickedUpGold:     "Picked up",
		PickedUpGoldUnit: "gold",
		Received:         english.Text("item.received"),
		ZoomNotice:       english.Text("map.zoom"),
	}
	for i, s := range map[int]string{
		15: "BODY", 16: "AGILITY", 17: "MIND", 18: "SPIRIT",
		19: "HEALTH", 20: "MANA", 21: "SIGHT", 22: "SPEED",
		23: "DMG", 24: "ABSORB", 25: "ATTACK", 26: "DEFENSE",
		27: "SKILLS", 28: "RESISTANCE", 30: "BLADE", 31: "AXE",
		32: "BLUDGEON", 33: "PIKE", 34: "SHOOTING", 35: "WEIGHT",
		36: "FIRE", 37: "WATER", 38: "AIR", 39: "EARTH", 40: "ASTRAL",
		41: "FIRE", 42: "WATER", 43: "AIR", 44: "EARTH", 45: "ASTRAL",
		46: "XP", 84: "MERCENARY", 190: "SPELLCASTER", 191: "ARMOR PIERCING",
	} {
		out.PanelCaptions[i] = s
	}
	for i, s := range map[int]string{
		1: "Value", 2: "Body", 3: "Mind", 4: "Reaction", 5: "Spirit",
		6: "Health", 7: "Maximum health", 8: "Health regeneration",
		9: "Mana", 10: "Maximum mana", 11: "Mana regeneration",
		12: "To-hit", 13: "Minimum damage", 14: "Maximum damage",
		15: "Defence", 16: "Absorption", 17: "Speed", 18: "Rotation speed",
		19: "Sight", 20: "Protection", 21: "Fire protection", 22: "Water protection",
		23: "Air protection", 24: "Earth protection", 25: "Astral protection",
		26: "Fighter skill", 27: "Blade skill", 28: "Axe skill",
		29: "Bludgeon skill", 30: "Pike skill", 31: "Shooting skill",
		32: "Mage skill", 33: "Fire skill", 34: "Water skill", 35: "Air skill",
		36: "Earth skill", 37: "Astral skill", 38: "Range", 39: "Magic lore",
		40: "Creature lore", 41: "Cast", 42: "Teach", 43: "Damage",
		44: "Fire damage", 45: "Water damage", 46: "Air damage",
		47: "Earth damage", 48: "Astral damage", 49: "Damage bonus",
	} {
		out.ItemStats[i] = s
	}
	return out
}

// OutcomeText is the sentence the outcome notice states for an ending. It
// takes a bool rather than a sim.Outcome because pkg/ui does not know the
// simulation's types and must not learn them for a word.
func (w Words) OutcomeText(lost bool) string {
	if lost {
		return w.MissionLost
	}
	return w.MissionWon
}

// OnLayout is l with the resolved button word on it.
//
// IT IS A VALUE AND NOT A MUTATION, on WithPortrait's own rule: a caller holds
// an authored layout and gets back the one this word set makes of it, and the
// layout it passed is unchanged. The town screen composes its dialogue layout
// itself, off AuthoredDialogueLayout, so this is how the word reaches a notice
// the viewer never held.
//
// AN EMPTY WORD IS NO WORD AND LEAVES THE LAYOUT'S OWN. The zero Words is what a
// front end assembled by hand in a test carries, and blanking a button caption
// because nobody filled a struct in would be a defect that draws as an empty
// button rather than as an error.
func (w Words) OnLayout(l Dialog) Dialog {
	if w.NoticeButton == "" {
		return l
	}
	l.ButtonLabel = w.NoticeButton
	return l
}

// SetWords replaces the viewer's word set and each notice control word with
// it (MISSION-VICTORY-029).
//
// IT REWRITES ONLY CONTROL WORDS. Everything else about the layouts — geometry,
// colours and pitch — is untouched, so a caller that already
// replaced them through SetNoticeLayouts keeps its own, and this stays the one
// writer of a word rather than a second writer of an appearance.
func (v *Viewer) SetWords(w Words) {
	w.UnitNames = slices.Clone(w.UnitNames)
	v.words = w
	v.SetQuestsNone(w.QuestNone)
	v.noticeLayouts[0] = w.OnLayout(v.noticeLayouts[0])
	v.noticeLayouts[1] = w.OnLayout(v.noticeLayouts[1])
	if w.MenuVictory != "" {
		v.noticeLayouts[NoticeSuccess].ButtonLabel = w.MenuVictory
	}
	if w.OutcomeContinue != "" {
		v.noticeLayouts[NoticeSuccess].SecondaryButtonLabel = w.OutcomeContinue
	}
	// MISSION-DEFEAT-046: dialogs[44] and dialogs[35], already used by
	// the in-game menu. No separate translated or authored failure labels.
	if w.MenuExitMain != "" {
		v.noticeLayouts[NoticeFailure].ButtonLabel = w.MenuExitMain
	}
	if w.MenuLoad != "" {
		v.noticeLayouts[NoticeFailure].SecondaryButtonLabel = w.MenuLoad
	}
}

// Words is the viewer's resolved word set. The tier that owns the world asks
// for it rather than holding a second copy, so the sentence a notice states and
// the word its button states cannot come from two different installs.
func (v *Viewer) Words() Words {
	w := v.words
	w.UnitNames = slices.Clone(w.UnitNames)
	return w
}

// word is the engine's own word id in the install's language, in UTF-8.
func (f *flow) word(id string) string { return f.words.Engine.Text(id) }

// menuWord is the engine word id converted for the installed menu font.
func (f *flow) menuWord(id string) string { return f.menuText(f.word(id)) }

// The town message line has these entry points and no other writer. sayEngine
// takes engine text (UTF-8: engine words, Go errors) and converts it once;
// sayInstall takes an install word as it is; sayInstallThenEngine takes an
// install word followed by engine text; clearMessage empties the line. The line
// is in the menu font's bytes, so whoever draws it encodes nothing.
func (f *flow) sayEngine(s string)  { f.msg = f.menuText(s) }
func (f *flow) sayInstall(s string) { f.msg = s }
func (f *flow) sayInstallThenEngine(word, engine string) {
	f.msg = word + f.menuText(engine)
}
func (f *flow) clearMessage() { f.msg = "" }

// menuText converts s for the installed menu font. Printable ASCII is the same
// byte in every installed alphabet, so an ASCII string is returned unchanged
// and only a string holding another rune crosses the install's encoder.
func (f *flow) menuText(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return f.menuDisplayText(s)
		}
	}
	return s
}

// ItemModeNotes is Words.ItemModes from a table's text by its key.
func ItemModeNotes(text func(string) string) (out [9]string) {
	out[1], out[2] = text("item.mode.duration"), text("item.mode.continuous")
	out[4], out[8] = text("item.mode.charges"), text("item.mode.single")
	return out
}
