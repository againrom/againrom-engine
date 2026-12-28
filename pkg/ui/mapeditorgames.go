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

// GameHost opens the maps and mods of every game. GameNow is the game shown,
// which the host alone states. TakeGame answers a mod's Choices until the editor
// closes, and TakeGameFolder a Missing folder; its note tells what of it was not
// kept. GameSource names the game of a source an older recent list holds.
type GameHost interface {
	GameNow() string
	GameName(game string) string
	GameNeed(path string, mod bool) (GameNeed, error)
	TakeGame(path, game string)
	TakeGameFolder(game, folder string) (note string, err error)
	GameSource(source string) string
}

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
	e.SetHostTextEncoder(g.Encode, g.Decode)
	for _, face := range []*editorFace{e.font, e.body, e.cardFont} {
		if face != nil {
			face.Selector = g.Selector
		}
	}
	e.leave(leaveBrush)
	e.selection.clip, e.mapKept = nil, nil
	e.catalogMods, e.recentReads = catalogModList{}, recentReads{}
	e.worldMapScaled = worldMapScaled{}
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
	if err == nil && e.mcp.game != "" && slices.Contains(need.Choices, e.mcp.game) {
		e.gameHost.TakeGame(step.source, e.mcp.game)
		need, err = e.gameHost.GameNeed(step.source, step.workspace)
	}
	if err != nil {
		e.keptError(err)
		return false, false, err
	}
	kind := promptGameFolder
	switch {
	case len(need.Choices) > 0:
		kind = promptGame
		err = words.Refuse("editor.refusal.game_which", strings.Join(need.Choices, ", "))
	case need.Missing:
		err = words.Refuse("editor.refusal.game_folder", e.gameHost.GameName(need.Game))
	default:
		return need.Game != "", false, nil
	}
	if e.mcp.call != nil {
		e.mcp.refused = err
		return false, true, err
	}
	e.leave(leaveDrag | leavePick)
	e.openPrompt(editorPrompt{kind: kind, then: step, game: &gameAsk{need: need}})
	return false, true, nil
}

// gameAsked reports a question about a game.
func (e *MapEditor) gameAsked() bool { return e.prompt.open() && e.prompt.game != nil }

// resumeStep does the step a question about a game held, from its start.
func (e *MapEditor) resumeStep(step leaveStep) error {
	e.leave(leavePrompt)
	if !step.workspace {
		return e.request(step)
	}
	err := e.openMod(step.source)
	if err == nil && !e.prompt.open() && e.RecentListOpen() {
		e.leave(leaveCatalog)
	}
	return err
}

// gameSpec asks which game a mod that serves several opens in.
func (e *MapEditor) gameSpec() popupSpec {
	name := e.prompt.then.source
	if namefold.HostEqual(filepath.Base(name), "mod.toml") {
		name = filepath.Dir(name)
	}
	var buttons []string
	for _, game := range e.prompt.game.need.Choices {
		buttons = append(buttons, e.gameHost.GameName(game))
	}
	return e.questionSpec(question{title: e.word("editor.game.which.title"), state: true,
		notes:   []string{fmt.Sprintf(e.word("editor.game.which.text"), filepath.Base(name))},
		buttons: append(buttons, e.word("editor.button.cancel"))})
}

// gameChosen opens the mod in choice n of the question.
func (e *MapEditor) gameChosen(n int) error {
	step, choices := e.prompt.then, e.prompt.game.need.Choices
	if n >= len(choices) {
		return nil
	}
	e.gameHost.TakeGame(step.source, choices[n])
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
