package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"againrom/pkg/namefold"
	"againrom/pkg/pathdialog"
	"againrom/pkg/words"
)

// GameNeed is what opening a map or a mod of another game needs. Game is that
// game, "" for the one shown; Missing says that no folder of it is known.
// Choices are the games of a mod that serves several and was not asked about.
type GameNeed struct {
	Game    string
	Missing bool
	Choices []string
}

// GameMaps is what the list of maps shows of one game: its new-map sizes and the
// maps of its install, each keyed with the game when it is not the one shown.
// Missing says that no folder of the game is known, and Why what keeps a known
// one from being read.
type GameMaps struct {
	Game    string
	Maps    []EditorMap
	Missing bool
	Why     string
}

// GameHost opens the maps and mods of every game. GameNow is the game shown,
// which the host alone states, and Games are all in their order. GameMaps reads
// the maps of a game, and NewMaps its new-map sizes, which need no install.
// TakeGame answers a mod's Choices until the editor
// closes, and TakeGameFolder a Missing folder; its note tells what of it was not
// kept. GameSource names the game of a source an older recent list holds.
type GameHost interface {
	GameNow() string
	Games() []string
	GameMaps(game string) GameMaps
	NewMaps(game string) []EditorMap
	GameName(game string) string
	GameNeed(path string, mod bool) (GameNeed, error)
	TakeGame(path, game string)
	TakeGameFolder(game, folder string) (note string, err error)
	GameSource(source string) string
}

// ModNewGameKey is the action of the new mod's form that asks for its game again.
const ModNewGameKey = "newmod.game"

// OtherGameMap is the error of a mod's map that is of another game than the one
// shown: it opens by its file, which changes the game.
type OtherGameMap struct{ File string }

func (*OtherGameMap) Error() string { return "the map is of the other game" }

// EditorGame is what the window holds of the install shown: its maps, its
// folder, the language of its texts ("" the menu's), and the bytes the fonts
// draw text by.
type EditorGame struct {
	Maps             []EditorMap
	Folder, Language string
	Selector         int
	Encode, Decode   func(string) string
}

// SetGameHost gives the window a host of every game; without one it shows the
// game it was made with.
func (e *MapEditor) SetGameHost(h GameHost) { e.gameHost = h }

// SetGame hands the window the install it shows, and drops what it took or read
// from the one before.
func (e *MapEditor) SetGame(g EditorGame) {
	e.maps, e.textLang, e.pathDialog.baseDir = g.Maps, g.Language, g.Folder
	e.SetLetters(g)
	e.leave(leaveBrush)
	e.selection.clip, e.mapKept = nil, nil
	e.catalogMods, e.recentReads = catalogModList{}, recentReads{}
	e.worldMapScaled = worldMapScaled{}
	e.otherMaps = nil
}

// SetLetters takes from g what the fonts draw text by.
func (e *MapEditor) SetLetters(g EditorGame) {
	e.SetHostTextEncoder(g.Encode, g.Decode)
	for _, face := range []*editorFace{e.font, e.body, e.cardFont} {
		if face != nil {
			face.Selector = g.Selector
		}
	}
}

// readOtherMaps reads the maps of the games not shown for the list of maps.
func (e *MapEditor) readOtherMaps() {
	e.otherMaps = nil
	if e.gameHost == nil {
		return
	}
	for _, game := range e.gameHost.Games() {
		if game != e.gameNow() {
			e.otherMaps = append(e.otherMaps, e.gameHost.GameMaps(game))
		}
	}
}

// listedGames are the games the list of maps shows in their order, with one
// nameless game where the window has no host of every game.
func (e *MapEditor) listedGames() []GameMaps {
	if e.gameHost == nil {
		return []GameMaps{{Maps: e.maps}}
	}
	var out []GameMaps
	for _, game := range e.gameHost.Games() {
		if game == e.gameNow() {
			out = append(out, GameMaps{Game: game, Maps: e.maps})
		} else if i := slices.IndexFunc(e.otherMaps, func(g GameMaps) bool { return g.Game == game }); i >= 0 {
			out = append(out, e.otherMaps[i])
		}
	}
	return out
}

// listedMap is map n of the list of maps, counted over its games.
func (e *MapEditor) listedMap(n int) (EditorMap, bool) {
	for _, g := range e.listedGames() {
		if n < len(g.Maps) {
			return g.Maps[n], true
		}
		n -= len(g.Maps)
	}
	return EditorMap{}, false
}

// gameNow is the game shown, "" with no host of every game.
func (e *MapEditor) gameNow() string {
	if e.gameHost == nil {
		return ""
	}
	return e.gameHost.GameNow()
}

// ownSource is source as the open maps are named: a map of the install shown
// without its game.
func (e *MapEditor) ownSource(source string) string {
	if game := ParseMapSource(source).Game; game != "" && game == e.gameNow() {
		return PlainMapSource(source)
	}
	return source
}

// gameRecent is l with the game of each map of an install.
func (e *MapEditor) gameRecent(l recentLists) recentLists {
	if e.gameHost == nil {
		return l
	}
	l.Maps = slices.Clone(l.Maps)
	for i := range l.Maps {
		l.Maps[i].Path = e.gameHost.GameSource(l.Maps[i].Path)
	}
	return l.clean()
}

// gameAsk is what a question about a game holds; why says what was wrong with
// the folder chosen last.
type gameAsk struct {
	need GameNeed
	why  string
}

// askGame reports whether step changes the game. When that needs an answer the
// question opens with the step in it, and nothing open is touched. A tool call
// is refused instead: it does not wait for the person at the window.
func (e *MapEditor) askGame(step leaveStep) (changes, asked bool, err error) {
	if e.gameHost == nil {
		return false, false, nil
	}
	need, err := e.gameHost.GameNeed(step.source, step.workspace)
	if err == nil && e.mcp.call != nil && e.mcp.game != "" && slices.Contains(need.Choices, e.mcp.game) {
		e.gameHost.TakeGame(step.source, e.mcp.game)
		need, err = e.gameHost.GameNeed(step.source, step.workspace)
	}
	if err != nil {
		e.keptError(err)
		return false, false, err
	}
	if len(need.Choices) == 0 && !need.Missing {
		return need.Game != "", false, nil
	}
	return false, true, e.askNeed(step, need)
}

// askNeed opens the question about need with step in it, or refuses the tool
// call that runs.
func (e *MapEditor) askNeed(step leaveStep, need GameNeed) error {
	kind, err := promptGame, words.Refuse("editor.refusal.game_which", strings.Join(need.Choices, ", "))
	if need.Missing {
		kind, err = promptGameFolder, words.Refuse("editor.refusal.game_folder", e.gameHost.GameName(need.Game))
	}
	if e.mcp.call != nil {
		e.mcp.refused = err
		return err
	}
	e.leave(leaveDrag | leavePick)
	e.openPrompt(editorPrompt{kind: kind, then: step, game: &gameAsk{need: need}})
	return nil
}

// askNewGame asks which game a new map, or a new mod, is for. What it is asked
// next follows the answer; with no host of every game it follows at once.
func (e *MapEditor) askNewGame(mod bool) error {
	step := leaveStep{open: true, workspace: mod, fresh: true}
	if e.gameHost == nil {
		return e.startNew(step)
	}
	e.leave(leaveDrag | leavePick)
	e.openPrompt(editorPrompt{kind: promptGame, then: step, game: &gameAsk{need: GameNeed{Choices: e.gameHost.Games()}}})
	return nil
}

// startNew goes on with the new map or the new mod of step, whose source names
// its game: the size of the map, or the form of the mod. A game with no known
// folder asks for it first.
func (e *MapEditor) startNew(step leaveStep) error {
	if step.workspace {
		if step.source != "" {
			return e.openMod(step.source)
		}
		e.showNewMod()
		return nil
	}
	if _, asked, err := e.askGame(step); asked || err != nil {
		return err
	}
	e.openPrompt(editorPrompt{kind: promptRectangle, path: "80x80", then: step})
	return nil
}

// gameAsked reports a question about a game.
func (e *MapEditor) gameAsked() bool { return e.prompt.open() && e.prompt.game != nil }

// resumeStep does the step a question about a game held, from its start. A
// cancel of what it asks next goes back to before that question.
func (e *MapEditor) resumeStep(step leaveStep) error {
	defer e.keepCancel(e.cancelRestore, e.doc)
	e.leave(leavePrompt)
	switch {
	case step.list:
		return e.showCatalog()
	case step.fresh:
		return e.startNew(step)
	case !step.workspace:
		return e.request(step)
	case step.afterMod != nil:
		return e.OpenStartupMod(step.source, *step.afterMod)
	}
	err := e.openMod(step.source)
	if err == nil && !e.prompt.open() && e.RecentListOpen() {
		e.leave(leaveCatalog)
	}
	return err
}

// gameSpec asks which game a new map or a new mod is for, or a mod that serves
// several opens in.
func (e *MapEditor) gameSpec() popupSpec {
	name := e.prompt.then.source
	if namefold.HostEqual(filepath.Base(name), "mod.toml") {
		name = filepath.Dir(name)
	}
	note := fmt.Sprintf(e.word("editor.game.which.text"), filepath.Base(name))
	switch step := e.prompt.then; {
	case step.fresh && step.workspace:
		note = e.word("editor.game.which.newmod")
	case step.fresh:
		note = e.word("editor.game.which.newmap")
	}
	var buttons []string
	for _, game := range e.prompt.game.need.Choices {
		buttons = append(buttons, e.gameHost.GameName(game))
	}
	return e.questionSpec(question{title: e.word("editor.game.which.title"), state: true,
		notes:   []string{note},
		buttons: append(buttons, e.word("editor.button.cancel"))})
}

// gameChosen takes choice n of the question and goes on with its step.
func (e *MapEditor) gameChosen(n int) error {
	step, choices := e.prompt.then, e.prompt.game.need.Choices
	if n >= len(choices) {
		return nil
	}
	switch game := choices[n]; {
	case !step.fresh:
		e.gameHost.TakeGame(step.source, game)
	case !step.workspace:
		step.source = e.ownSource(NewMapOfGame(game, ""))
	case game != e.gameNow():
		step.source = newModOfGame(game)
	}
	return e.resumeStep(step)
}

// gameFolderSpec names the game whose folder is missing.
func (e *MapEditor) gameFolderSpec() popupSpec {
	ask := e.prompt.game
	notes := []string{fmt.Sprintf(e.word("editor.game.folder.text"), e.gameHost.GameName(ask.need.Game))}
	if ask.why != "" {
		notes = []string{ask.why, notes[0]}
	}
	return e.questionSpec(question{title: e.word("editor.game.folder.title"), state: ask.why == "", notes: notes,
		buttons: []string{e.word("editor.game.folder.choose"), e.word("editor.button.cancel")}})
}

// gameFolderAsk opens the folder window, or a typed path where there is none.
// The question stays under it, so a cancel comes back to it.
func (e *MapEditor) gameFolderAsk() error {
	p := e.prompt
	e.askPathQuestion(pathQuestion{
		Question: pathdialog.Question{Kind: pathdialog.ChooseFolder, Title: e.plainWord("editor.game.folder.title")},
		chosen:   func(path string) { _ = e.gameFolderChosen(p, path) },
		fallback: func(error) {
			p.kind = promptGamePath
			e.openPrompt(p)
		},
	})
	return nil
}

// gameFolderChosen takes the folder chosen for the game question p asks about
// and does its step. A folder that is not that game's asks again and says why.
func (e *MapEditor) gameFolderChosen(p editorPrompt, folder string) error {
	note, err := e.gameHost.TakeGameFolder(p.game.need.Game, folder)
	if err != nil {
		e.openPrompt(editorPrompt{kind: promptGameFolder, then: p.then, game: &gameAsk{need: p.game.need, why: err.Error()}})
		return nil
	}
	err = e.resumeStep(p.then)
	if note != "" {
		e.message = strings.TrimSpace(e.message + " " + note)
	}
	return err
}

// takeNewGame is the game a tool call makes a new map or a new mod for: the one
// it names, else the one shown. With nothing open a call that names none is
// refused, as the window asks the person.
func (e *MapEditor) takeNewGame(game string) (string, error) {
	if e.gameHost == nil {
		return "", nil
	}
	all := e.gameHost.Games()
	if game == "" && (e.doc != nil || e.currentModStatus().Open) {
		game = e.gameNow()
	}
	if !slices.Contains(all, game) {
		return "", words.Refuse("editor.refusal.game_new", strings.Join(all, ", "))
	}
	return game, nil
}

// takeGameField takes the field game that stands beside the folder of a mod in a
// tool call: the game a mod that serves several opens in.
func (e *MapEditor) takeGameField(fields []ModField) []ModField {
	at := slices.IndexFunc(fields, func(f ModField) bool { return f.Key == "game" })
	if len(fields) != 2 || at < 0 || !strings.HasPrefix(fields[1-at].Key, "folder") {
		return fields
	}
	e.mcp.game = fields[at].Value
	return []ModField{fields[1-at]}
}
