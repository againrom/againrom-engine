package ui

import (
	"cmp"
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"againrom/pkg/render/text"
)

// listRole is one role of the list page: the screen it shows on, its page,
// where its rows come from, what Ok does, whom closing answers and which rows
// Delete may remove. The page reads the open role's fields and never asks
// which role is open; a new role is a new row.
type listRole struct {
	// roleName names the row; CharacterList is its one reader.
	roleName string
	// shownOn is the screen the role's page shows on.
	shownOn Screen
	// page is the role's page data.
	page func(f *flow) SavePage
	// list answers the listed entries, their rows and the message line.
	list func(f *flow, v pageView) listing
	// accept is Ok on the open page; nil does nothing.
	accept func(f *flow)
	// answer hears the role's result once the page has closed: the chosen
	// entry's name and true from Ok, nothing and false from Cancel; nil
	// hears nothing.
	answer func(f *flow, chosen string, ok bool)
	// deletes are the role's delete seams; nil lets Delete remove no row.
	deletes func(f *flow) (func(string) bool, func(string) (func() error, error))
	// named: the page has a name field the player edits and a row picks.
	named bool
	// chooses: Ok chooses the selected row and lays the viewer out again.
	chooses bool
	// pressOnly: a double click on a row is one more press and accepts
	// nothing (MENU-551, R2-ENGINE-6058).
	pressOnly bool
	// noTab: Tab moves no focus on the role's page (MENU-550).
	noTab bool
	// side is what the role adds beside the list; nil adds nothing. The page
	// reads it through the side's methods and never asks which role is open.
	side *listSide
}

// listing is a role's rows: the saves behind them, the rows drawn, the
// message line and how many rows precede the first save.
type listing struct {
	saves   []SaveEntry
	rows    []PickerRow
	message string
	lead    int
}

const characterRoleName = "characters"

// The rows are built by functions, not held in package variables: a row's
// fields reach openLoad, which names the load row, and a variable would
// initialize through itself.

// loadListRole is the Load page: the save list, Ok loads the chosen save and
// Delete removes it through the saves' seams.
func loadListRole() *listRole {
	return &listRole{
		roleName: "load",
		shownOn:  ScreenLoad,
		page:     (*flow).installedLoadPage,
		list:     (*flow).saveRows,
		accept:   (*flow).loadChosen,
		deletes: func(f *flow) (func(string) bool, func(string) (func() error, error)) {
			return f.loadUI.canDelete, f.loadUI.prepareDelete
		},
		chooses: true,
	}
}

// characterListRole is the character list the menu's Multiplayer button
// opens: the store's character rows, then the New row. Ok on the New row
// opens the store's generator; Ok on a character row opens Select Connection
// (DIV-2369, DIV-5196).
func characterListRole() *listRole {
	return &listRole{
		roleName:  characterRoleName,
		shownOn:   ScreenLoad,
		page:      (*flow).characterListPage,
		list:      (*flow).characterRows,
		accept:    (*flow).acceptCharacter,
		deletes:   (*flow).characterDeletes,
		chooses:   true,
		pressOnly: true,
		noTab:     true,
	}
}

// mapListRole is the multiplayer map choice over feed: Ok and Cancel close
// the page and answer onDone; no row is deleted. A row that cannot be chosen
// is drawn in the unavailable ink and Ok on it does nothing.
func mapListRole(feed MapChoiceFeed, onDone func(MapChoiceResult)) *listRole {
	return &listRole{
		roleName: "maps",
		shownOn:  ScreenLoad,
		page:     func(f *flow) SavePage { return mapChoicePage(f.mapChoiceWords()) },
		list: func(f *flow, _ pageView) listing {
			f.loadUI.choice.setFeed(feed)
			items := f.loadUI.choice.dedupeItems(feed.First)
			entries, rows := mapChoiceRowsOf(items, 0, f.mapChoiceWords())
			message := ""
			if len(items) == 0 && f.loadUI.choice.feedClosed {
				message = f.mapChoiceWords().Empty
			}
			return listing{saves: entries, rows: rows, message: message}
		},
		accept: (*flow).chooseMap,
		answer: func(f *flow, chosen string, ok bool) {
			f.loadUI.choice.stopFeed()
			if !ok {
				f.loadUI.choice.reset()
			}
			if onDone != nil {
				onDone(MapChoiceResult{Chosen: chosen, OK: ok})
			}
		},
		chooses: true,
		side: &listSide{
			poll:        (*flow).pollMapChoice,
			step:        (*App).stepMapChoiceExtras,
			paint:       (*App).paintMapChoiceExtras,
			canMoveList: func(f *flow) bool { return f.loadUI.choice.canMoveList() },
			canAccept: func(f *flow, v pageView) bool {
				if !f.loadUI.choice.canChoose() || v.list == nil {
					return false
				}
				_, ok := v.list.Choose()
				return ok
			},
		},
	}
}

// saveListRole is the Save page: the open directory's files after the empty
// slot and the directories, Ok writes the name field's file, Delete removes
// a listed file through the save dialog's seams, and closing reports the
// outcome on the menu.
func saveListRole() *listRole {
	return &listRole{
		roleName: "save",
		shownOn:  ScreenSave,
		page:     func(f *flow) SavePage { return f.saveScreen.page },
		list:     (*flow).saveFileRows,
		accept:   (*flow).submitSavePage,
		answer:   func(f *flow, _ string, _ bool) { f.saveScreen = nil },
		deletes:  (*flow).saveDeletes,
		named:    true,
	}
}

// saveDeletes are the save dialog's delete seams on the open directory.
func (f *flow) saveDeletes() (func(string) bool, func(string) (func() error, error)) {
	seams := f.saveDialogSeams
	if seams.CanDelete == nil || seams.PrepareDelete == nil || f.saveScreen == nil {
		return nil, nil
	}
	dir := f.saveScreen.directory.Path
	return func(name string) bool { return seams.CanDelete(dir, name) },
		func(name string) (func() error, error) { return seams.PrepareDelete(dir, name) }
}

// saveFileRows are the Save page's rows: its lead rows, then the listed files
// the page does not hide. The open directory and the message line follow the
// listing's outcome.
func (f *flow) saveFileRows(v pageView) listing {
	e, page, rules := v.edit, v.page, v.page.rules()
	dir, message := SaveDirectory{}, f.saveWords().Unavailable
	if list := f.saveDialogSeams.List; list != nil {
		found, err := list(e.request.Directory)
		dir, message = rules.listed(f, found, err)
	}
	if dir.Path == "" {
		dir.Path = e.request.Directory
	}
	e.directory, e.request.Directory = dir, dir.Path
	rows := rules.lead(page, dir)
	out := listing{message: message, lead: len(rows)}
	for _, entry := range dir.Entries {
		if page.hidden(entry.Name) {
			continue
		}
		out.saves = append(out.saves, entry)
		rows = append(rows, PickerRow{Text: rules.rowLabel(entry), Choosable: true})
	}
	out.rows = rows
	return out
}

// openRole is the role the list page shows; with none opened it is the
// Load page.
func (w *loadWindow) openRole() *listRole {
	if w.role == nil {
		return loadListRole()
	}
	return w.role
}

// labelRows are the choosable rows of entries' labels.
func labelRows(entries []SaveEntry) []PickerRow {
	rows := make([]PickerRow, len(entries))
	for i, e := range entries {
		rows[i] = PickerRow{Text: e.Label, Choosable: true}
	}
	return rows
}

// saveRows are the Load page's rows: the listed saves, or the line saying
// why none is listed.
func (f *flow) saveRows(pageView) listing {
	if f.saveList == nil {
		return listing{rows: labelRows(nil), message: "this build has nowhere to load from"}
	}
	saves := f.saveList()
	message := ""
	if len(saves) == 0 {
		message = "no saved games"
	}
	return listing{saves: saves, rows: labelRows(saves), message: message}
}

// characterRows are the character store's rows, then the New row, with the
// store's message line.
func (f *flow) characterRows(pageView) listing {
	var saves []SaveEntry
	message := ""
	if list := f.pages.characterFiles.List; list != nil {
		saves, message = list()
	}
	rows := append(labelRows(saves), PickerRow{Text: f.characterPage().New, Choosable: true})
	return listing{saves: saves, rows: rows, message: message}
}

// acceptCharacter is Ok on the character list: the New row runs
// newCharacter, a character row opens the connection boxes.
func (f *flow) acceptCharacter() {
	i, ok := f.loadList.Choose()
	switch {
	case !ok:
	case i == len(f.saves):
		f.newCharacter()
	case i >= 0 && i < len(f.saves):
		f.openConnection(f.saves[i].Name)
	}
}

// showCharacters opens the character list over back with the first row pick
// accepts selected, and answers that row's name.
func (f *flow) showCharacters(back Screen, pick func(SaveEntry) bool) (string, bool) {
	f.showHeroFigure()
	f.openListPage(back, characterListRole())
	for j, s := range f.saves {
		if pick(s) {
			f.loadList.Select(j)
			return s.Name, true
		}
	}
	return "", false
}

// newCharacter shows the store's generator over the list (R2-ENGINE-1840,
// MENU-169). The generator's accept stores the character and opens the list
// again with the new file's row selected and Select Connection over the
// generator's last page, as the original's pictures show it; its Back and
// Escape return to the list.
func (f *flow) newCharacter() {
	create := f.pages.characterFiles.New
	if create == nil {
		return
	}
	e := create()
	if e == nil || e.Begin == nil {
		return
	}
	listed := make(map[string]bool, len(f.saves))
	for _, s := range f.saves {
		listed[s.Name] = true
	}
	back := f.loadBack
	begin := func(res ChargenResult) (MapOpener, error) {
		if open, err := e.Begin(res); err != nil || open != nil {
			return open, err
		}
		fresh := func(s SaveEntry) bool { return !listed[s.Name] }
		name, ok := f.showCharacters(back, fresh)
		f.loadUI.connect.silences = true
		if !ok {
			return nil, nil
		}
		// Of two new files, the generator's is unknown.
		if slices.ContainsFunc(f.saves[f.loadList.Selection()+1:], fresh) {
			f.loadList.Select(len(f.saves))
			return nil, nil
		}
		f.openConnection(name)
		if f.loadUI.connect.open() {
			f.loadUI.connect.under = e.Model
		}
		return nil, nil
	}
	f.armChargen(e.Model, begin, ScreenLoad)
}

// chooseCharacterMap opens the map choice for the character file named
// character: Create in Create or Join Game (DIV-5196). Cancel and Escape
// show the character list again with that row selected; Ok enters the chosen
// map with the character, and a refusal shows the list with the reason on its
// message line. A host's Change Map comes here again.
func (f *flow) chooseCharacterMap(character string) {
	c := f.pages.characterFiles
	if !c.hasMaps() || c.Enter == nil {
		return
	}
	back := f.loadBack
	label := character
	if i := slices.IndexFunc(f.saves, func(s SaveEntry) bool { return sameCharacter(s.Name, character) }); i >= 0 && f.saves[i].Label != "" {
		label = f.saves[i].Label
	}
	f.loadUI.choice.init(character, label, "", nil)
	f.openListPage(back, mapListRole(c.mapFeed(character), func(res MapChoiceResult) {
		if !res.OK {
			f.characterAgain(back, character)("")
			return
		}
		address := f.loadUI.connect.address
		if c.Host == nil || address == "" {
			f.enterCharacterMap(character, res.Chosen)
			return
		}
		// With an address in TCP/IP Settings, Create hosts the game there on
		// the chosen map; the lobby box waits for the second player. A host
		// that cannot listen plays alone.
		g, err := c.Host(character, res.Chosen, address)
		if err != nil {
			f.enterCharacterMap(character, res.Chosen)
			if f.viewer != nil && f.screen == ScreenMap {
				f.viewer.PostEngineMessage(fmt.Sprintf(f.word("connect.local"), err), MessageWhite, 15*time.Second)
			}
			return
		}
		f.characterAgain(back, character)("")
		f.hostGame(character, g)
	}))
}

// openNetMapChoice opens Select map to play over an existing network session
// after End quest -> Change Map.
func (f *flow) openNetMapChoice(character string, g NetGame) {
	back := f.loadBack
	l := g.Lobby()
	f.loadUI.choice.init(character, "", l.CurrentMap, g)
	f.openListPage(back, mapListRole(g.MapsFeed(), func(res MapChoiceResult) {
		if !res.OK {
			g.Close()
			f.characterAgain(back, character)("")
		}
	}))
	// The host starts on the first row (R2-ENGINE-5857) and the joined player
	// follows the host's.
	if !l.Host {
		f.followHostMap(cmp.Or(l.Selected, l.CurrentMap))
	}
	f.pollMapChoice()
}

type CharacterWriteFailure string

func (e CharacterWriteFailure) Error() string { return string(e) }

// changeSessionMap moves a running network session from its map, or any page
// over it, into Select map to play over the same connection.
func (f *flow) changeSessionMap(initiate bool) bool {
	if f.viewer == nil || f.viewer.netChangeMap == nil {
		return false
	}
	g, character, err := f.viewer.netChangeMap(initiate)
	if err != nil {
		f.closeMapPages()
		if _, retry := err.(CharacterWriteFailure); retry {
			v := f.viewer
			v.SetDialogue(Dialogue{Text: v.EngineBytes(err.Error()), Replies: []string{
				v.EngineBytes(f.word("characters.retry")), v.EngineBytes(f.word("characters.discard")),
			}})
			v.SetDialogueReplyLit(1)
			return true
		}
		f.goNoticeDest(NoticeToSession, err.Error(), nil)
		return true
	}
	if g == nil {
		return false
	}
	unstored := f.viewer.unstoredLine()
	f.closeMapPages()
	f.leaveMap()
	// A session map change never carries the mission tip (SESS-309).
	f.kept = missionCarry{}
	f.clearMessage()
	f.openNetMapChoice(character, g)
	f.showUnstored(unstored, nil)
	return true
}

// sameCharacter is whether two file names are one character's: a write may
// change the form of his file, and with it the extension.
func sameCharacter(a, b string) bool {
	return strings.TrimSuffix(a, filepath.Ext(a)) == strings.TrimSuffix(b, filepath.Ext(b))
}

// characterAgain shows the character list with character selected and
// message, if any, on its line.
func (f *flow) characterAgain(back Screen, character string) func(string) {
	return func(message string) {
		if file, ok := f.showCharacters(back, func(s SaveEntry) bool { return sameCharacter(s.Name, character) }); ok {
			f.loadUI.connect.character = file
		}
		if message != "" {
			f.sayEngine(message)
		}
	}
}

// enterCharacterMap enters the map at source with character alone.
func (f *flow) enterCharacterMap(character, source string) {
	open, err := f.pages.characterFiles.Enter(character, source)
	if err != nil {
		f.characterAgain(f.loadBack, character)(err.Error())
		return
	}
	f.enterCharacterOpener(character, open)
}

// enterCharacterOpener enters the map open opens with character; leaving
// it for a session page shows that over the character list.
func (f *flow) enterCharacterOpener(character string, open MapOpener) {
	again := f.characterAgain(f.loadBack, character)
	if err := f.enterOpened(open); err != nil {
		again(err.Error())
		return
	}
	f.loadUI.session = again
}

// enterOpened runs open and shows the map it opens in place of the current
// screen.
func (f *flow) enterOpened(open MapOpener) error {
	if open == nil {
		return fmt.Errorf("no map to enter")
	}
	v, tick, order, cadence, affect, advance, attack, grab, stance, march, err := open()
	if err != nil {
		return err
	}
	f.leaveMap()
	f.enter(v, tick, order, cadence, affect, advance, attack, grab, stance, march)
	return nil
}

// characterDeletes are the character store's delete seams where the game's
// character page shows Delete, else none.
func (f *flow) characterDeletes() (func(string) bool, func(string) (func() error, error)) {
	if !f.characterPage().Delete {
		return nil, nil
	}
	c := f.pages.characterFiles
	return c.CanDelete, c.PrepareDelete
}

// listSide is what a role adds beside the list, read by the one list page.
// A nil side or field is the plain page.
type listSide struct {
	poll        func(f *flow) bool // updates each frame; true when it left the page
	step        func(a *App, v pageView, in appInput, p image.Point, pointerOK bool) bool
	paint       func(a *App, dst *image.RGBA, font *text.Font, v pageView, pointer image.Point, pointerOK bool)
	canAccept   func(f *flow, v pageView) bool
	canMoveList func(f *flow) bool
}

func (s *listSide) polls() bool { return s != nil && s.poll != nil }

func (s *listSide) pollOnce(f *flow) bool { return s.polls() && s.poll(f) }

func (s *listSide) takes(a *App, v pageView, in appInput, p image.Point, ok bool) bool {
	return s != nil && s.step != nil && s.step(a, v, in, p, ok)
}

func (s *listSide) draws(a *App, dst *image.RGBA, font *text.Font, v pageView, pointer image.Point, ok bool) {
	if s != nil && s.paint != nil {
		s.paint(a, dst, font, v, pointer, ok)
	}
}

// gate answers the Ok gate; set is false when there is none.
func (s *listSide) gate(f *flow, v pageView) (can, set bool) {
	if s == nil || s.canAccept == nil {
		return false, false
	}
	return s.canAccept(f, v), true
}

func (s *listSide) moves(f *flow) bool { return s == nil || s.canMoveList == nil || s.canMoveList(f) }
