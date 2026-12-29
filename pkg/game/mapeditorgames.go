package game

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"againrom/pkg/base"
	"againrom/pkg/formats/alm"
	"againrom/pkg/hostfile"
	"againrom/pkg/locale"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// EditorGamesHost is what the program gives an editor of both games. Open reads
// an install and TestPlay is the test play over it. Folders are the installs the
// start names, in their order, Listed is the starter's install of a game among
// those holds accepts, and Keep hands the starter a folder chosen in the editor.
type EditorGamesHost struct {
	Open     func(root string) (*MapInspector, error)
	TestPlay func(root string) TestPlayHost
	Folders  []string
	Listed   func(game string, holds func(path string) bool) (string, bool)
	Keep     func(game, path string) error
}

// gamePlace is one game of the editor: the names a mod calls it by, the format
// of its maps, its install once it is read, and that install's folder once it
// is known.
type gamePlace struct {
	game   base.Game
	names  []string
	format alm.Format
	x      *MapInspector
	folder string
}

// word is the word id of the game's name.
func (p *gamePlace) word() wordRef { return wordRef("editor.game." + string(p.game)) }

// EditorGames is an editor that opens the maps and mods of every game: at most
// one inspector per game. The game of the inspector now is the editor's game,
// and nothing else states it. The menu keeps the language and the fonts of start.
type EditorGames struct {
	host       EditorGamesHost
	start, now *MapInspector
	places     []*gamePlace
	// answers are the games chosen for the mods that serve several, by folder.
	answers map[string]*gamePlace
	window  *ui.MapEditor
}

// NewEditorGames makes start the first inspector of an editor of every game.
func NewEditorGames(start *MapInspector, host EditorGamesHost) *EditorGames {
	g := &EditorGames{host: host, start: start, now: start, answers: map[string]*gamePlace{}}
	for _, game := range base.Games() {
		g.places = append(g.places, &gamePlace{game: game, names: append(base.ModNamesOf(game), base.AllBases),
			format: alm.FormatNamed(game.Edition().MapFormat)})
	}
	g.hold(start)
	return g
}

func (g *EditorGames) hold(x *MapInspector) *MapInspector {
	x.games, x.menu = g, g.start.pageLanguage()
	g.placeOf(x.installGame()).x = x
	return x
}

// placeOf is the place of game, nil for a name that is no game's.
func (g *EditorGames) placeOf(game base.Game) *gamePlace {
	i := slices.IndexFunc(g.places, func(p *gamePlace) bool { return base.SameGame(p.game, game) })
	if i < 0 {
		return nil
	}
	return g.places[i]
}

// shown is the place of the game shown.
func (g *EditorGames) shown() *gamePlace { return g.placeOf(g.now.installGame()) }

// MapsFolder is the maps folder of the game shown.
func (g *EditorGames) MapsFolder() string { return g.now.MapsFolder() }

// folder is the install folder of p, "" when none is known: the open one's,
// those the start names, the one around the file near and the starter's.
func (g *EditorGames) folder(p *gamePlace, near string) string {
	if p.x != nil && p.x.archives != nil {
		return p.x.archives.Root
	}
	if p.folder != "" {
		return p.folder
	}
	holds := func(dir string) bool { return g.holds(dir, p) }
	around, _ := InstallHolding(near)
	for _, dir := range append(slices.Clone(g.host.Folders), around) {
		if dir != "" && holds(dir) {
			p.folder = dir
			return dir
		}
	}
	if g.host.Listed != nil {
		if dir, ok := g.host.Listed(string(p.game), holds); ok {
			p.folder = dir
		}
	}
	return p.folder
}

// holds reports whether dir is a usable install of p's game.
func (g *EditorGames) holds(dir string, p *gamePlace) bool {
	info := InspectInstall(dir)
	return info.Valid() && g.placeOf(info.Base.Profile.GameOf()) == p
}

// of is the inspector of p, its install read when it is asked for first.
func (g *EditorGames) of(p *gamePlace, near string) (*MapInspector, error) {
	if p.x != nil {
		return p.x, nil
	}
	dir := g.folder(p, near)
	if dir == "" {
		return nil, wordErr("editor.game.nofolder", p.word())
	}
	return g.read(dir)
}

func (g *EditorGames) read(dir string) (*MapInspector, error) {
	x, err := g.host.Open(dir)
	if err != nil {
		return nil, err
	}
	if g.host.TestPlay != nil {
		x.SetTestPlay(g.host.TestPlay(dir))
	}
	return g.hold(x), nil
}

// gameOf is the game path opens in, a mod's path with isMod set, else a map
// source's. More than one choice is a mod that serves them all and has no
// answer yet. What does not read opens in the game shown, whose route refuses it.
func (g *EditorGames) gameOf(path string, isMod bool) (p *gamePlace, choices []*gamePlace) {
	if game, fresh := ui.NewModGame(path); isMod && fresh {
		return cmp.Or(g.placeOf(base.Game(game)), g.shown()), nil
	}
	if isMod {
		return g.gameOfMod(manifestFolder(path))
	}
	src := ui.ParseMapSource(path)
	if src.Game != "" {
		p = g.placeOf(base.Game(src.Game))
	} else if src.Kind == ui.SourceHost {
		if f, err := os.Open(path); err == nil {
			defer func() { _ = f.Close() }()
			p = g.headerGame(f)
		}
	}
	return cmp.Or(p, g.shown()), nil
}

// headerGame is the game whose map format the header r starts with declares,
// nil for none.
func (g *EditorGames) headerGame(r io.Reader) *gamePlace {
	head := make([]byte, alm.FileFormatVersion+4)
	if _, err := io.ReadFull(r, head); err != nil || !alm.IsMap(head) {
		return nil
	}
	format := alm.FormatOf(head)
	for _, p := range g.places {
		if p.format == format {
			return p
		}
	}
	return nil
}

// gameOfMod is gameOf for the mod at dir: the open mod stays in the game shown,
// and a mod whose manifest names no game is of the game all its maps are of. Of
// the games a mod serves only those with a folder are a choice.
func (g *EditorGames) gameOfMod(dir string) (*gamePlace, []*gamePlace) {
	shown := g.shown()
	if g.now.mod != nil && sameSaveName(g.now.mod.dir, dir) {
		return shown, nil
	}
	e := mod.Load(dir)
	if e.Err != nil {
		return shown, nil
	}
	serves := slices.DeleteFunc(slices.Clone(g.places), func(p *gamePlace) bool {
		return !slices.ContainsFunc(e.Manifest.AppliesTo, func(name string) bool { return slices.Contains(p.names, name) })
	})
	if len(serves) > 1 {
		if manifest, _, err := mod.ReadInside(dir, mod.ManifestName); err == nil && !mod.NamesBases(manifest) {
			if of := g.modMapGames(dir); len(of) == 1 {
				return of[0], nil
			}
		}
		if near := slices.DeleteFunc(slices.Clone(serves), func(p *gamePlace) bool { return g.folder(p, "") == "" }); len(near) > 0 {
			serves = near
		}
	}
	switch len(serves) {
	case 0:
		return shown, nil
	case 1:
		return serves[0], nil
	}
	if p := g.answers[answerKey(dir)]; slices.Contains(serves, p) {
		return p, nil
	}
	return shown, serves
}

// modMapGames are the games the maps of the mod at dir are of.
func (g *EditorGames) modMapGames(dir string) (of []*gamePlace) {
	tree, err := mod.OpenTree(dir)
	if err != nil {
		return nil
	}
	files, _ := tree.Draft().Files()
	for _, name := range files {
		if !isMapExt(path.Ext(name), namefold.HostEqual) {
			continue
		}
		b, err := tree.ReadFile(name)
		if err != nil {
			continue
		}
		if p := g.headerGame(bytes.NewReader(b)); p != nil && !slices.Contains(of, p) {
			of = append(of, p)
		}
	}
	return of
}

// answerKey names a mod folder in the answers.
func answerKey(dir string) string { return namefold.Host(filepath.Clean(absolutePath(dir))) }

// GameNow is the game shown.
func (g *EditorGames) GameNow() string { return string(g.shown().game) }

// Games are the games the editor serves, in their order.
func (g *EditorGames) Games() []string {
	var out []string
	for _, p := range g.places {
		out = append(out, string(p.game))
	}
	return out
}

// NewMaps are the new-map sizes of game.
func (g *EditorGames) NewMaps(game string) []ui.EditorMap {
	return newMapRows(g.placeOf(base.Game(game)).format)
}

// GameMaps is what the list of maps shows of game, whose install is read when a
// folder of it is known. Its letters are then the window's, so that the names of
// a Russian install read beside an English one.
func (g *EditorGames) GameMaps(game string) ui.GameMaps {
	p := g.placeOf(base.Game(game))
	out := ui.GameMaps{Game: game}
	if g.folder(p, "") == "" {
		out.Missing = true
		return out
	}
	unread := p.x == nil
	x, err := g.of(p, "")
	if err != nil {
		out.Why = g.now.inLanguage(err).Error()
		return out
	}
	if unread && g.window != nil {
		g.window.SetLetters(g.now.lettered(ui.EditorGame{}))
	}
	out.Maps = x.editorMaps()
	if p == g.shown() {
		return out
	}
	for i, m := range out.Maps {
		if src := ui.ParseMapSource(m.Key); src.Kind == ui.SourceNew {
			out.Maps[i].Key = ui.NewMapOfGame(game, src.Path)
		} else {
			out.Maps[i].Key = ui.GameMapSource(game, m.Key)
		}
	}
	return out
}

// GameName is game's name in the menu's language.
func (g *EditorGames) GameName(game string) string {
	return g.start.word(string(g.placeOf(base.Game(game)).word()))
}

// GameNeed is what opening path needs before the editor becomes another game's.
// A map file of the other game that does not decode is refused here, before
// anything open is saved or closed.
func (g *EditorGames) GameNeed(path string, isMod bool) (ui.GameNeed, error) {
	if strings.TrimSpace(path) == "" {
		return ui.GameNeed{}, nil
	}
	p, choices := g.gameOf(path, isMod)
	if len(choices) > 0 {
		var need ui.GameNeed
		for _, c := range choices {
			need.Choices = append(need.Choices, string(c.game))
		}
		return need, nil
	}
	if p == g.shown() {
		return ui.GameNeed{}, nil
	}
	need := ui.GameNeed{Game: string(p.game)}
	if !isMod && ui.ParseMapSource(path).Kind == ui.SourceHost {
		if err := decodesMap(path); err != nil {
			return need, g.now.inLanguage(err)
		}
	}
	need.Missing = g.folder(p, path) == ""
	return need, nil
}

// decodesMap is why the map file at path does not open.
func decodesMap(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return wordCause(err, "editor.err.open", path)
	}
	b, _ = alm.WithoutTextsRecord(b)
	b, _ = alm.ReadableLoot(b, alm.FormatOf(b))
	_, err = mapedit.New(b)
	return err
}

// TakeGame keeps the game chosen for the mod at path until the editor closes.
func (g *EditorGames) TakeGame(path, game string) {
	g.answers[answerKey(manifestFolder(path))] = g.placeOf(base.Game(game))
}

// TakeGameFolder makes folder the install of game and hands it to the starter.
// The note says that the starter's settings could not keep it.
func (g *EditorGames) TakeGameFolder(game, folder string) (note string, err error) {
	p := g.placeOf(base.Game(game))
	folder = absolutePath(folder)
	if !g.holds(folder, p) {
		return "", g.now.inLanguage(wordErr("editor.game.notthat", folder, p.word()))
	}
	if _, err := g.read(folder); err != nil {
		return "", g.now.inLanguage(err)
	}
	p.folder = folder
	if g.host.Keep != nil {
		err := g.host.Keep(string(p.game), folder)
		if errors.Is(err, hostfile.ErrChanged) {
			err = g.start.inLanguage(wordErr("editor.err.changedsince", "starter.ini"))
		}
		if err != nil {
			return fmt.Sprintf(g.start.word("editor.game.unkept"), err), nil
		}
	}
	return "", nil
}

// GameSource is a map source of an older recent list with the game it is of:
// the lists named none, and held the maps of the game the editor started on.
func (g *EditorGames) GameSource(source string) string { return g.start.listedSource(source) }

// listedSource is source as the recent lists keep it: a map of the install with
// its game, for both games ship maps of the same names.
func (x *MapInspector) listedSource(source string) string {
	if x.games == nil {
		return source
	}
	return ui.GameMapSource(string(x.games.placeOf(x.installGame()).game), source)
}

// otherGameName is the name of the game a map source of an install names, ""
// when that is x's own game or the source names none.
func (x *MapInspector) otherGameName(src ui.MapSource) string {
	if x.games == nil || src.Game == "" {
		return ""
	}
	p := x.games.placeOf(base.Game(src.Game))
	if p == nil || p == x.games.placeOf(x.installGame()) {
		return ""
	}
	return x.word(string(p.word()))
}

// openMap opens source on the inspector of its game. A map of the other game is
// opened there first; the editor changes over only when it did.
func (g *EditorGames) openMap(source string) (*ui.InspectionDocument, error) {
	p, _ := g.gameOf(source, false)
	near := source
	source = ui.PlainMapSource(source)
	if p == g.shown() {
		return g.now.openHome(source)
	}
	next, err := g.of(p, near)
	if err != nil {
		return nil, g.now.inLanguage(err)
	}
	d, err := next.Open(source)
	if err != nil {
		next.setEditorMod(nil)
		return nil, g.now.inLanguage(err)
	}
	g.change(next)
	return d, nil
}

// newModForm is the host of the New mod form in next, with the id and the title
// typed into the form of the game shown.
func (g *EditorGames) newModForm(next *MapInspector) (*mapInspectionEdits, error) {
	next.setEditorMod(nil)
	host := &mapInspectionEdits{inspector: next}
	if err := host.prepareWorkspace(); err != nil {
		return nil, err
	}
	if form := g.now.noMap; g.now.mod == nil && form != nil && form.workspace != nil {
		from, to := form.workspace.Package, &host.workspace.Package
		to.ID, to.Title = from.ID, from.Title
		to.Manifest.ID, to.Manifest.Title = from.ID, from.Title
		host.workspaceImage = workspaceBytes(host.workspace)
		host.checkpointForm()
	}
	return host, nil
}

// openMod opens the mod at dir when it is of another game than the one shown,
// and reports whether it was. A packed mod is open when its question is asked.
// Where dir stands for a new mod no mod opens, and the New mod form is shown.
func (g *EditorGames) openMod(dir string) (taken bool, err error) {
	if g == nil || strings.TrimSpace(dir) == "" {
		return false, nil
	}
	p, _ := g.gameOf(dir, true)
	if p == g.shown() {
		return false, nil
	}
	next, err := g.of(p, "")
	if err != nil {
		return true, err
	}
	if _, fresh := ui.NewModGame(dir); fresh {
		host, err := g.newModForm(next)
		if err != nil {
			return true, err
		}
		next.noMap = host
		g.change(next)
		return true, nil
	}
	host := &mapInspectionEdits{inspector: next}
	_, err = host.openWorkspace(dir)
	if err != nil && !errors.As(err, new(*ui.WorkspaceConfirmation)) {
		next.setEditorMod(nil)
		return true, err
	}
	next.noMap = host
	g.change(next)
	return true, err
}

// change makes next the inspector the window works on and closes what the last
// one had open. The recovery copy of work that is left goes, unless the author
// was told of it.
func (g *EditorGames) change(next *MapInspector) {
	old := g.now
	if old.copies.promised {
		old.leaveRecovery()
	} else {
		old.dropRecovery()
	}
	old.setEditorMod(nil)
	old.openMaps, old.noMap = nil, nil
	next.modOutput = cmp.Or(old.modOutput, next.modOutput)
	g.now = next
	if g.window != nil {
		next.dress(g.window)
	}
}

// otherGameMap is the file of the open mod's map at rel when that map is of
// another game than the one shown.
func (x *MapInspector) otherGameMap(rel string) (string, bool) {
	if x.games == nil || x.mod == nil || x.mod.packed {
		return "", false
	}
	file := filepath.Join(x.mod.dir, filepath.FromSlash(strings.ReplaceAll(rel, "{lang}", x.pageLanguage())))
	p, _ := x.games.gameOf(file, false)
	return file, p != x.games.shown()
}

// letters is the inspector whose install writes the window's text. The fonts of
// every install hold the same letters, and one with a code page writes those of
// both languages: the start's when it has one, else that of the install shown,
// else that of the other one once it is read, whose names the lists show.
func (x *MapInspector) letters() *MapInspector {
	if x.games == nil {
		return x
	}
	read := []*MapInspector{x.games.start, x}
	for _, p := range x.games.places {
		if p.x != nil {
			read = append(read, p.x)
		}
	}
	for _, r := range read {
		if locale.CodePageOf(r.textSelector()) != 0 {
			return r
		}
	}
	return x
}

// lettered is game with the letters of the window.
func (x *MapInspector) lettered(game ui.EditorGame) ui.EditorGame {
	letters := x.letters()
	game.Selector, game.Encode = letters.textSelector(), letters.faceEncode
	game.Decode = func(value string) string { return letters.messageUTF8([]byte(value)) }
	return game
}

// dress hands the window what it holds of the install shown: at the start, and
// again at a change of game. The words of the menu and its fonts are not in it.
func (x *MapInspector) dress(e *ui.MapEditor) {
	root, texts := "", ""
	if x.archives != nil {
		root = x.archives.Root
	}
	if x.games != nil {
		texts = x.pageLanguage()
	}
	e.SetGame(x.lettered(ui.EditorGame{Maps: x.editorMaps(), Folder: root, Language: texts}))
}

// installRoots are the folders of the installs the editor knows, the one x
// reads first.
func (x *MapInspector) installRoots() (roots []string) {
	add := func(dir string) {
		if dir != "" && !slices.Contains(roots, dir) {
			roots = append(roots, dir)
		}
	}
	if x.archives != nil {
		add(x.archives.Root)
	}
	if x.games != nil {
		for _, p := range x.games.places {
			if p.x != nil && p.x.archives != nil {
				add(p.x.archives.Root)
			}
			add(p.folder)
		}
	}
	return roots
}

// menuLanguage is the language of the editor's own words: the start's install
// says it, whichever game is shown.
func (x *MapInspector) menuLanguage() string { return cmp.Or(x.menu, x.pageLanguage()) }
