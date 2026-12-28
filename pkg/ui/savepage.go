package ui

import (
	"errors"
	"image"
	"image/color"
	"strings"

	"againrom/pkg/render/text"
	"againrom/pkg/savename"
)

// SavePageProfile is the rule set of a save, load or map choice page. Each
// kind of page has one named row; the page reads the fields and never asks
// which game it is.
type SavePageProfile struct {
	// rule is what the page's rows, name field, presses and keys do; nil is
	// the slot list's.
	rule *pageRules
	// overwriteQuestion asks before a file is replaced. Of saves with the typed
	// title such a page writes the chosen one, which its question names
	// (DIV-7174); any other page writes the first listed one (R2-ENGINE-5351).
	overwriteQuestion bool
	// pageSounds are the sounds the page's controls request.
	pageSounds
	// wheel steps the list by key and wheel while it is the page's list in
	// use; hoverWheel turns it by the wheel with the pointer over it while
	// another control holds focus. A zero hoverWheel says the page has none.
	wheel, hoverWheel scrollSpec
}

// pageRules is what a page's rows, name field, presses and keys do. A nil
// function is a step the page has no part in.
type pageRules struct {
	// lead are the rows before the saves and rowLabel is a save's row.
	// drawable is a row's text as the list can show it. listed is the
	// directory and the message line a listing leaves.
	lead     func(p SavePage, dir SaveDirectory) []PickerRow
	rowLabel func(e SaveEntry) string
	drawable func(a *App, value string) string
	listed   func(f *flow, dir SaveDirectory, err error) (SaveDirectory, string)

	// field is the text the name field edits, and fill what a picked row puts
	// there and whether all of it is selected. needsName keeps Ok off an empty
	// field. target is the file Ok writes, false for none. keepsLine reports
	// text keys that leave the message line.
	field     func(e *pageEdit) *string
	fill      func(e SaveEntry) (text string, selected bool)
	needsName bool
	target    func(v pageView) (entry SaveEntry, newSlot, ok bool)
	keepsLine func(in appInput) bool

	// barReach widens the list's press rectangle over its bar. blankRows: a
	// press below the last row picks the last item, or -1 on an empty list
	// (MENU-144). pick is a press on the rows, chosen what a chosen row does,
	// moved what follows a choice that keys or a held pointer moved.
	barReach  int
	blankRows bool
	pick      func(w *loadWindow, l *Picker, onRow, rowOK bool, row int, double bool) (took, second bool)
	chosen    func(a *App, v pageView)
	moved     func(v pageView)

	// enter is Enter ahead of the text keys: Ok, or the focused button
	// (enterPage); without it Enter runs the focused control after them.
	// emptyChoice is Ok with no selection (MISSION-067).
	enter       func(a *App, v pageView)
	emptyChoice func(f *flow, v pageView)

	// relisted drops the pointer state on pages that reset it when the list
	// of files changes.
	relisted func(w *loadWindow)

	// deletable is asked again at a deletion's answer. After a successful
	// deletion, reselect picks the next row in the refreshed list of files.
	deletable func(f *flow, v pageView) bool
	reselect  func(v pageView, row int)

	// noFont is the error of a draw without the installed font; nil draws the
	// page in the built-in letters.
	noFont error
}

// slotRules lists saves by label, fileRules browses files and directories,
// and loadWindowRules is the slot list whose Ok with no choice closes it. They
// are set in init because their functions reach the page that reads them.
var slotRules, fileRules, loadWindowRules pageRules

func init() {
	slotRules = pageRules{
		lead: func(p SavePage, _ SaveDirectory) []PickerRow {
			return []PickerRow{{Text: p.EmptySlot, Choosable: true, Ink: p.EmptyInk}}
		},
		rowLabel: func(e SaveEntry) string { return e.Label },
		drawable: (*App).drawableLoadText,
		listed: func(f *flow, dir SaveDirectory, err error) (SaveDirectory, string) {
			if err != nil {
				return dir, err.Error()
			}
			return dir, f.msg
		},
		field: func(e *pageEdit) *string { return &e.request.Label },
		fill: func(e SaveEntry) (string, bool) {
			if e.Unread {
				return "", false // its label says that it cannot be read
			}
			return e.Label, false
		},
		needsName: true,
		target:    pageView.slotTarget,
		blankRows: true,
		pick:      (*loadWindow).pressRow,
		chosen:    func(_ *App, v pageView) { v.pick() },
		moved:     pageView.pick,
		enter:     (*App).enterPage,
		relisted:  (*loadWindow).resetPointer,
		deletable: (*flow).canDeletePage,
		// The row that moved up is chosen, or the last one (MENU-655,
		// R2-ENGINE-6671).
		reselect: func(v pageView, row int) {
			v.list.Select(0)
			v.list.Move(row)
			if v.named() {
				v.pick()
			}
		},
		noFont: errors.New("list page has no installed font"),
	}
	loadWindowRules = slotRules
	loadWindowRules.emptyChoice = (*flow).cancelPage
	fileRules = pageRules{
		lead: func(_ SavePage, dir SaveDirectory) (rows []PickerRow) {
			for _, name := range dir.Directories {
				rows = append(rows, PickerRow{Text: "[" + name + "]", Choosable: true})
			}
			return rows
		},
		rowLabel: func(e SaveEntry) string { return saveListName(e.Name) },
		drawable: func(_ *App, value string) string { return value },
		listed: func(_ *flow, dir SaveDirectory, err error) (SaveDirectory, string) {
			if err != nil {
				return SaveDirectory{}, err.Error()
			}
			return dir, ""
		},
		field: func(e *pageEdit) *string { return &e.request.Name },
		fill:  func(e SaveEntry) (string, bool) { return saveFieldName(e.Name), true },
		target: func(v pageView) (SaveEntry, bool, bool) {
			name := *v.nameField()
			return SaveEntry{Name: name, Label: name}, false, true
		},
		keepsLine: func(in appInput) bool { return in.SelectText },
		barReach:  24,
		pick: func(_ *loadWindow, l *Picker, _, rowOK bool, row int, _ bool) (bool, bool) {
			if rowOK {
				l.Select(row)
			}
			return rowOK, false
		},
		chosen:   (*App).openRow,
		reselect: func(v pageView, row int) { v.list.Move(row) },
	}
}

// rules are the page's rules.
func (p SavePage) rules() *pageRules {
	if p.rule == nil {
		return &slotRules
	}
	return p.rule
}

// NewSavePage is the one constructor of a save, load or map choice page: the
// row sets the rules, the wheel and the sound, and page supplies the layout
// and words.
func NewSavePage(row SavePageProfile, page SavePage) SavePage {
	page.SavePageProfile = row
	return page
}

// FileBrowserPageProfile is the file browser row.
func FileBrowserPageProfile() SavePageProfile {
	return SavePageProfile{rule: &fileRules, overwriteQuestion: true,
		wheel: saveListFocused, hoverWheel: saveListHover}
}

// SlotListPageProfile is the slot list row: a list of saves and label-and-slot
// entry, with no file browsing. An empty row picks the last save (MENU-144,
// R2-ENGINE-5961). It has no hover wheel: the list keeps no name box focus.
func SlotListPageProfile() SavePageProfile {
	return SavePageProfile{rule: &slotRules, wheel: pickerList}
}

// AskingSlotListPageProfile is the slot list row whose Ok asks before it
// overwrites a file.
func AskingSlotListPageProfile() SavePageProfile {
	row := SlotListPageProfile()
	row.overwriteQuestion = true
	return row
}

// loadWindowPageProfile is the first game's LOAD window row: the slot list
// whose Ok with no choice closes it.
func loadWindowPageProfile() SavePageProfile {
	row := SlotListPageProfile()
	row.rule = &loadWindowRules
	return row
}

// SavePage describes a load or save screen. Its handlers read the layout,
// captions, list rules and optional slot rule.
type SavePage struct {
	// Panel is the window frame's body.
	Panel image.Rectangle
	// Texts are drawn in order after the frame.
	Texts []PageText
	// List is the list's argument rectangle and Rows its visible rows.
	List image.Rectangle
	Rows int
	// View limits finding a row from a point; empty finds rows anywhere in
	// the list.
	View image.Rectangle
	// Message is where the refusal or the selected row's detail is drawn.
	Message image.Rectangle
	// Buttons are Ok, Delete and Cancel.
	Buttons [3]PageButton
	// Confirm lays out the delete confirmation.
	Confirm PageConfirm
	// Overwrite is the window asking before a write over an existing file, on
	// a page whose row asks; without one the page lists the files in its body.
	Overwrite PageConfirm
	// HeldPick lets a button held since a press on no control choose the row
	// the pointer comes onto (R2-ENGINE-5961).
	HeldPick bool
	// Ruled rules every list row and fills the chosen row opaque and dark.
	Ruled bool
	// Framed draws every list row as its own sunken frame, with no well
	// around the list, and darkens the chosen row; BarGap is the space
	// between the rows and the bar.
	Framed bool
	BarGap int
	// RowHint shows a row's detail as a hover caption over the row, not as
	// the line under the list.
	RowHint bool
	// NameHint is the hover caption of the save page's name box.
	NameHint string
	// OKNeedsSave disables Ok while no save is listed.
	OKNeedsSave bool

	// By default the save role starts with EmptySlot, followed by
	// the listed saves except the Hidden names. NameBox holds the typed
	// label, at most NameLimit characters when positive. Ok writes it to the
	// selected row's file, or to the file Slot names from the box text for
	// row 0, and asks before an overwrite only where the page's row says so.
	NameBox   image.Rectangle
	NameLimit int
	// RefusedText are the characters the page's edit line does not take.
	RefusedText string
	EmptySlot   string
	// EmptyInk draws the Empty Slot row in this colour; zero keeps the list's.
	EmptyInk color.RGBA
	Hidden   []string
	Slot     func(directory, label string, listed []string) string
	// MatchBytes finds the typed label's save by the bytes its file stores,
	// not by the text shown: two bytes can look alike (DIV-3080).
	MatchBytes bool

	DirectoryBox image.Rectangle
	Navigation   [2]PageButton
	// SavePageProfile holds the page's rules, one row per kind.
	SavePageProfile
	initialName                               string
	focusOrder                                []saveControl
	fill, border                              color.RGBA
	frame                                     image.Rectangle
	blocks                                    []saveTextBlock
	empty, detail                             PageText
	confirmHeading, deleteHeading, scrollHint PageText
	confirmAt                                 image.Point
	confirmWidth, confirmRows, confirmPitch   int
	confirmButtons                            [3]PageButton
	errorName                                 string
	latchIDs                                  []int
	ink                                       color.RGBA
	// pageGround is what the page paints first.
	pageGround
	// plaques is the panel whose plaques the page's buttons are; nil draws
	// them as push buttons. preview shows the selected row's sheet.
	plaques *ChargenPresentation
	preview *pagePreview
	// rowFont, rowPitch and rowLook, when set, are the list's own face, pitch and look.
	rowFont  *text.Font
	rowPitch int
	rowLook  *listLook
	// arrows step the list from the page's picture.
	arrows []pageArrow
	// Columns, when set, splits list row text on tabs across these column shares.
	Columns []int
	// columnsFromRow places columns after the first from the full row, so an
	// icon cell or indent leaves them in place.
	columnsFromRow bool
	rename         PageButton
	// blocked is the state a control with nothing to act on takes.
	blocked blockedRule
}

// pageSounds are the sounds a page's controls request: pressSounds and
// releaseSounds name the bank member a control requests at its taken press
// and at its activating release (MENU-554, R2-ENGINE-3932). A page that names none
// clicks at every press, as the buttons of every window.
type pageSounds struct {
	pressSounds, releaseSounds map[saveControl]string
}

// pressed requests control c's press sound.
func (s pageSounds) pressed(a *App, c saveControl) {
	if member := s.pressSounds[c]; member != "" {
		a.requestInterfaceSound(member)
	} else if len(s.pressSounds) == 0 {
		a.controlClick(int(c))
	}
}

// released requests control c's release sounds.
func (s pageSounds) released(a *App, c saveControl) {
	if member := s.releaseSounds[c]; member != "" {
		a.requestInterfaceSound(member)
	}
}

// PageText is one caption: centred in Box when Box is set, else drawn from
// At, in Ink or the window text colour when Ink is zero. Listing hides it
// while a deletion awaits confirmation. Focus draws it gold while the list
// has the focus.
type PageText struct {
	Text    string
	At      image.Point
	Box     image.Rectangle
	Ink     color.RGBA
	Listing bool
	Focus   bool
	word    string
}

// PageButton is one push button. On a panel, plaque is its slot in the art.
// Hint is its hover caption, each '#' a new line.
type PageButton struct {
	Rect    image.Rectangle
	Caption string
	Hint    string
	word    string
	plaque  int
}

// PageConfirm is the delete confirmation: Before at At and the selected
// label in Label, in the page's body. A Window with a Size instead asks in a
// notice window of that shape over the page: Before, the label and After as
// one text, and the answers Yes and No. A '#' in either text is a space.
type PageConfirm struct {
	Before  string
	At      image.Point
	Label   image.Rectangle
	After   string
	Window  Dialog
	Yes, No string
}

// windowed reports whether the page asks in a notice window.
func (c PageConfirm) windowed() bool { return c.Window.ShapeSize != (image.Point{}) }

// question is the window asking about the save whose label the font draws as
// label.
func (c PageConfirm) question(label string) dialogRun {
	s := strings.ReplaceAll(c.Before, "#", " ") + label + strings.ReplaceAll(c.After, "#", " ")
	w := dialogRun{Dialog: c.Window}
	w.Runs, w.Answers = []noticeRow{{{Text: s}}}, dialogAnswers(c.Yes, c.No)
	return w
}

// pageSeams holds page descriptions; nil selects the built-in descriptions.
// files answers whether any save file exists; noSave is the answer no when
// the menu last showed.
type pageSeams struct {
	loadSet, saveSet *SavePage
	loadDelete       PageConfirm
	// menu is the game's game-menu data.
	menu   GameMenuProfile
	files  func() bool
	noSave bool
	// loadable answers whether the load list has a row without building it.
	loadable func() bool
	// characterSet is the character role's data; nil keeps the defaults.
	characterSet *CharacterPage
	// characterFiles is the character role's store.
	characterFiles CharacterFiles
	// mapWords is the map role's words.
	mapWords MapChoiceWords
	// connectionWords are the connection boxes' words.
	connectionWords ConnectionWords
}

// CharacterPage is the list page's character role, the page the menu's
// Multiplayer button opens (MENU-168, R2-ENGINE-1844). It keeps the game's
// load page window, list and Cancel, with its own title and Ok caption;
// Delete shows only where the game's original page has it. New is the
// list's last row, after the character files; Ok on it opens the store's
// generator.
type CharacterPage struct {
	Title, OK, New string
	Delete         bool
	// Frame, when it holds a loader, shows the list on the full-screen
	// character page (R2-ENGINE-1844) instead of the window.
	Frame *CharacterFrame
	// Sounds are the sound members the buttons request: Accept, Delete and
	// Cancel at their press, Rename at its release; an empty one is silent.
	Sounds CharacterSounds
}

// CharacterSounds names the sound member of each character page button.
type CharacterSounds struct{ Accept, Delete, Cancel, Rename string }

func defaultCharacterPage() CharacterPage {
	return CharacterPage{Title: "Characters", OK: "Accept", New: "New Character", Delete: true}
}

// CharacterFiles is the character role's store. List answers the character
// rows and the message line, which counts the files it left out; CanDelete
// and PrepareDelete are the Load page's delete seams for a row's name. New
// is the generator the New row opens, whose accept stores the character; nil
// leaves the New row doing nothing. Maps are the rows of the map choice the
// named character's row opens, and Enter opens the chosen map with that
// character; either nil leaves a character row doing nothing.
type CharacterFiles struct {
	List          func() ([]SaveEntry, string)
	CanDelete     func(string) bool
	PrepareDelete func(string) (func() error, error)
	New           func() *ChargenEntry
	Maps          func(character string) []MapChoiceItem
	MapsFeed      func(character string) MapChoiceFeed
	Enter         func(character, mapSource string) (MapOpener, error)
	// Sheet is the named character as the character page shows it; false
	// shows the empty panels.
	Sheet func(character string) (CharacterSheet, bool)
	// Rename stores the typed text as the named character's clan.
	Rename func(character, typed string) error
	// Host opens a network game of the character on the chosen map, taking
	// the second player at the address it listens on; Join joins the game
	// hosted at address. Nil, or an empty address, leaves Join inactive and
	// Create entering the map alone.
	Host func(character, mapSource, address string) (NetGame, error)
	Join func(character, address string) (NetGame, error)
	// Address is the network address the player last confirmed, and
	// KeepAddress stores a new one (MENU-558); nil keeps it for the session.
	Address     string
	KeepAddress func(address string) error
}

// NetGame is a two-player network game the connection boxes or Select map
// to play holds, before its map is entered.
type NetGame interface {
	// Lobby is the game as Create or Join Game or Select map to play shows it now.
	Lobby() NetLobby
	// Start enters the host and the joined player together; the host alone
	// starts it.
	Start()
	// SelectMap updates the host's highlighted map in Select map to play.
	SelectMap(source string)
	// StartMap starts the chosen map from Select map to play on both engines.
	StartMap(source string)
	// SendChat sends one chat line over the transport.
	SendChat(text string)
	// MapsFeed opens a stream of map choice rows bounded by the joined players' characters.
	MapsFeed() MapChoiceFeed
	// Close ends a game that has not started.
	Close()
}

func (c CharacterFiles) hasMaps() bool { return c.MapsFeed != nil || c.Maps != nil }

func (c CharacterFiles) mapFeed(character string) MapChoiceFeed {
	if c.MapsFeed != nil {
		return c.MapsFeed(character)
	}
	return MapChoiceFeed{First: c.Maps(character)}
}

// NetLobby is a network game before its start: the map's title, empty
// until the host names it; Selected is the host's highlighted map source,
// CurrentMap the host's current map source; Players are the players' names
// in slot order with LocalSlot the local index; Chat are the chat lines;
// Host says whether this player chooses; Ready when the host may start, and
// Waiting while the joined player lacks the map; Fetch tells him it comes;
// Open, when set, the map both enter; Refused, when set, why the game ended;
// Said, on the host, why the last player who came is gone.
type NetLobby struct {
	Map        string
	Selected   string
	CurrentMap string
	Players    []string
	LocalSlot  int
	Chat       []string
	Host       bool
	Ready      bool
	Waiting    bool
	Choosing   bool
	Fetch      string
	Open       MapOpener
	Refused    string
	Said       string
}

// SetCharacterPage installs a game's character role data.
func (a *App) SetCharacterPage(p CharacterPage) { a.flow.pages.characterSet = &p }

// SetCharacterFiles installs the character role's store.
func (a *App) SetCharacterFiles(c CharacterFiles) {
	a.flow.pages.characterFiles = c
	a.flow.loadUI.connect.address = c.Address
}

// characterPage is the installed character role data, or the defaults.
func (f *flow) characterPage() CharacterPage {
	if f.pages.characterSet != nil {
		return *f.pages.characterSet
	}
	return defaultCharacterPage()
}

// OpenCharacters shows the character list over the menu, as the menu's
// Multiplayer button does.
func (a *App) OpenCharacters() { a.flow.openCharacters(false) }

// CharacterList reports whether the list page shows its character role.
func (a *App) CharacterList() bool {
	return a.flow.screen == ScreenLoad && a.flow.loadUI.openRole().roleName == characterRoleName
}

// asCharacterList is load page p as the character list: the load page's
// boxed title holds c's title and its other captions go.
func (p SavePage) asCharacterList(c CharacterPage) SavePage {
	var texts []PageText
	for _, t := range p.Texts {
		if t.Box != (image.Rectangle{}) {
			t.Text = c.Title
			texts = append(texts, t)
			break
		}
	}
	p.Texts = texts
	p.Buttons[loadOKButton].Caption = c.OK
	if !c.Delete {
		p.Buttons[loadDeleteButton] = PageButton{}
	}
	p.OKNeedsSave = false
	p.pressSounds = map[saveControl]string{saveWriteControl: c.Sounds.Accept, saveDeleteControl: c.Sounds.Delete, saveCancelControl: c.Sounds.Cancel}
	p.releaseSounds = map[saveControl]string{saveRenameControl: c.Sounds.Rename}
	if c.Frame.usable() {
		c.Frame.place(&p, c.Delete)
		p.blocked = blockedLive
	} else {
		p.blocked = blockedPressed
	}
	return p
}

// SavePages supplies a load page and a save page description, each optional:
// a load page without a panel keeps the LOAD window, a nil save page the file
// browser. LoadDelete, when windowed, is the LOAD window's delete question.
type SavePages struct {
	Load       SavePage
	Save       *SavePage
	LoadDelete PageConfirm
}

// SetSavePages installs a game's pages.
func (a *App) SetSavePages(p SavePages) {
	a.flow.pages.loadSet = nil
	if load := p.Load; !load.Panel.Empty() {
		a.flow.pages.loadSet = &load
	}
	a.flow.pages.saveSet = p.Save
	a.flow.pages.loadDelete = p.LoadDelete
}

// firstLoadPage is the first game's LOAD window built from its words.
func firstLoadPage(w LoadWindowWords) SavePage {
	if w.Title == "" {
		w = defaultLoadWindowWords()
	}
	// The rows are the bare save labels with no detail line under the list
	// (RowHint with no detail), each row framed, as the EN original draws
	// the page.
	p := NewSavePage(loadWindowPageProfile(), SavePage{
		Panel: loadPanel,
		Texts: []PageText{
			{Text: w.Title, Box: image.Rect(129, 86, 513, 114), Ink: townShellText},
			{Text: w.Subtitle, At: image.Pt(116, 128), Ink: loadSelectedText, Listing: true},
		},
		List:    loadListArg,
		Rows:    loadVisibleRows,
		Framed:  true,
		BarGap:  3,
		RowHint: true,
		// Ok is drawn dark and takes no press while no save is listed
		// (SESS-296).
		OKNeedsSave: true,
		Message:     loadMessageBox,
		Confirm:     PageConfirm{Before: w.Confirm, At: image.Pt(125, 146), Label: image.Rect(122, 180, 520, 210)},
	})
	for i, caption := range []string{w.OK, w.Delete, w.Cancel} {
		p.Buttons[i] = PageButton{Rect: image.Rect(149+i*122, 368, 246+i*122, 392), Caption: caption}
	}
	return p
}

// loadPage is the page the load screen shows: the open role's page.
func (f *flow) loadPage() SavePage { return f.loadUI.openRole().page(f) }

// installedLoadPage is the game's Load page, or the first game's LOAD
// window.
func (f *flow) installedLoadPage() SavePage {
	if f.pages.loadSet != nil {
		return *f.pages.loadSet
	}
	p := firstLoadPage(f.loadUI.words)
	if f.pages.loadDelete.windowed() {
		p.Confirm = f.pages.loadDelete
	}
	return p
}

// hidden reports whether a save page leaves name out of its list.
func (p SavePage) hidden(name string) bool {
	for _, h := range p.Hidden {
		if savename.Match(h, name) {
			return true
		}
	}
	return false
}

// pageEdit is what an open page keeps beside its list: the directory and
// request a name field and a file browser read, the focused control and the
// caret, the write or deletion awaiting its answer, and where the list
// stands. A page without a name field leaves most of it zero.
type pageEdit struct {
	directory    SaveDirectory
	request      SaveRequest
	focus        saveControl
	caret        int
	selectedText bool // the whole text is selected
	// selFrom and selTo are the selected part of the edited field; textHeld
	// is a button held since its press on the field, whose first shown
	// character then stays heldStart.
	selFrom, selTo int
	textHeld       bool
	heldStart      int
	prepared       *PreparedSave
	removePath     string
	confirmTop     int
	listFocus      bool
	// lead is the number of rows before the first listed save.
	lead int
}

// pageSlots are where the open page's list and saves are kept.
type pageSlots struct {
	list  **Picker
	saves *[]SaveEntry
}

// pageView is one open page: its data, its pointer state, its list and the
// saves behind the list's rows. Optional empty and directory rows precede
// the save rows.
type pageView struct {
	page  SavePage
	ui    *loadWindow
	list  *Picker
	saves []SaveEntry
	edit  *pageEdit
	slots pageSlots
	// encode is the install's byte of a typed character.
	encode func(rune) (byte, bool)
}

// role is the page's open role.
func (v pageView) role() *listRole { return v.ui.openRole() }

// confirming reports whether a write or a deletion awaits its answer.
func (v pageView) confirming() bool {
	return v.ui.confirm || v.edit.prepared != nil || v.ui.remove != nil
}

// pending is the layout of the question that awaits its answer: a prepared
// write's own, else the deletion's.
func (v pageView) pending() PageConfirm {
	if v.edit.prepared != nil && v.page.Overwrite.windowed() {
		return v.page.Overwrite
	}
	return v.page.Confirm
}

// asking reports whether a write or a deletion awaits its answer in the
// page's question window.
func (v pageView) asking() bool { return v.confirming() && v.pending().windowed() }

// confirmingInPage reports whether a question awaits its answer in the
// page's own body.
func (v pageView) confirmingInPage() bool { return v.confirming() && !v.pending().windowed() }

// listFocus reports whether the list has the focus, which lights its chosen
// row (R2-ENGINE-6408).
func (v pageView) listFocus() bool { return v.edit.listFocus }

// first is the list row of saves[0].
func (v pageView) first() int { return v.edit.lead }

// selected is the save behind the selected row.
func (v pageView) selected() (SaveEntry, int, bool) {
	if v.list == nil {
		return SaveEntry{}, 0, false
	}
	i := v.list.Selection() - v.first()
	if i < 0 || i >= len(v.saves) {
		return SaveEntry{}, 0, false
	}
	return v.saves[i], i, true
}

// listPageView is the one builder of an open list page's view: the page and
// the places that hold its window, list, saves and edit state.
func listPageView(page SavePage, ui *loadWindow, list **Picker, saves *[]SaveEntry, edit *pageEdit) pageView {
	return pageView{page: page, ui: ui, list: *list, saves: *saves, edit: edit, slots: pageSlots{list: list, saves: saves}}
}

func (f *flow) loadView() pageView {
	return listPageView(f.loadPage(), &f.loadUI, &f.loadList, &f.saves, &f.loadUI.edit)
}

// openPage is the list page the open screen shows, and false while none is
// open.
func (f *flow) openPage() (pageView, bool) {
	if h, ok := screenHandlers[f.screen]; ok && h.Page != nil {
		return h.Page(f)
	}
	return pageView{}, false
}

// refreshMenuSave asks the front end again whether a save file exists.
func (f *flow) refreshMenuSave() {
	f.pages.noSave = f.pages.files != nil && !f.pages.files()
}
