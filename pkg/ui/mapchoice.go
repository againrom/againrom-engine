package ui

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"againrom/pkg/namefold"
	"againrom/pkg/render/text"
	"againrom/pkg/ui/widgetkit"
)

// MapChoiceWords holds the multiplayer map choice page's title, button,
// column, chat, players and empty-list text, encoded for the installed font.
type MapChoiceWords struct {
	// Extras gives the page its Size and Level columns, Chat, Players and the
	// host icon; without it the page is the plain three-part list.
	Extras                     bool
	Title, OK, Cancel, Empty   string
	ColName, ColSize, ColLevel string
	Chat, Players              string
	// RefusedText are the characters the Chat line does not take.
	RefusedText string
	// Mark is the installed picture beside the chosen row; nil keeps the
	// engine's own.
	Mark *image.RGBA
}

// MapChoiceItem is one row of the multiplayer map choice list: Source is the
// map file name returned to the caller on Ok, Row is the PickerRow shown.
type MapChoiceItem struct {
	Source string
	Row    PickerRow
}

// MapChoiceFeed streams rows into the open map choice page. First holds rows
// ready at opening; Items delivers further rows in discovery order and closes
// when discovery ends; Stop halts discovery without blocking (DIV-7316).
type MapChoiceFeed struct {
	First []MapChoiceItem
	Items <-chan MapChoiceItem
	Stop  func()
}

// MapChoiceResult is what the multiplayer map choice page returns when Ok or
// Cancel closes it.
type MapChoiceResult struct {
	Chosen string
	OK     bool
}

const (
	mapChoiceVisibleRows = 7
	mapChoiceChatRows    = 5
	mapChoicePlayerRows  = 6
	mapChoiceChatHistory = 64
	// mapHintSizeX and mapHintLevelX are where the hints of the size and the
	// level begin, from the list's left edge (R2-ENGINE-6111).
	mapHintSizeX, mapHintLevelX = 300, 384
)

const mapChoiceChatInputControl = 0

var (
	mapChoiceBasePanel    = image.Rect(82, 48, 558, 392)
	mapChoiceBaseTitleBox = image.Rect(102, 56, 538, 84)
	mapChoiceBaseListArg  = image.Rect(120, 108, 503, 108)
	mapChoiceBaseMessage  = image.Rect(120, 314, 520, 334)
	mapChoiceBaseOKRect   = image.Rect(154, 338, 250, 362)
	mapChoiceBaseNoRect   = image.Rect(398, 338, 494, 362)
	mapChoicePanel        = image.Rect(36, 16, 604, 464)
	mapChoiceTitleBox     = image.Rect(72, 24, 568, 52)
	mapChoiceListArg      = image.Rect(72, 72, 544, 72)
	// mapChoiceColumns put the size 300 and the level 384 right of the row's
	// start, 4 inside the list (R2-ENGINE-5859): as many points as the row's
	// text is wide.
	mapChoiceColumns     = []int{304 - listTextX, 84, 84 - listTextX}
	mapChoiceChatHead    = image.Pt(72, 216)
	mapChoiceChatArg     = image.Rect(72, 234, 350, 234)
	mapChoiceChatInput   = image.Rect(72, 336, 374, 360)
	mapChoicePlayersHead = image.Pt(386, 216)
	mapChoicePlayersArg  = image.Rect(386, 234, 544, 234)
	mapChoiceMessage     = image.Rect(72, 363, 568, 386)
	mapChoiceOKRect      = image.Rect(160, 396, 256, 420)
	mapChoiceNoRect      = image.Rect(384, 396, 480, 420)
	// mapUnavailableInk draws a map the session's level bounds refuse.
	mapUnavailableInk = popupHintInk
	// mapChoiceLocalInk draws the local player's name in the Players list:
	// the blue the original page shows, the second game's local-player mark.
	mapChoiceLocalInk = color.RGBA{82, 121, 231, 255}
	mapChoiceControls = controlLayout{
		{id: mapChoiceChatInputControl, rect: mapChoiceChatInput},
	}
	// mapChoiceHostIcon is the computer icon drawn at the left of the selected
	// map row for an install without the original's picture.
	mapChoiceHostIcon = editorIcon{rows: []string{
		"############",
		"#kkkkkkkkkk#",
		"#kggggggggk#",
		"#kgoooooogk#",
		"#kgoooooogk#",
		"#kggggggggk#",
		"#kkkkkkkkkk#",
		"############",
		"....####....",
		"..########..",
		".##########.",
	}}
	mapChoiceHostIconOnce sync.Once
	mapChoiceHostIconPic  *image.RGBA
)

func mapChoiceHostIconImage() *image.RGBA {
	mapChoiceHostIconOnce.Do(func() {
		img := image.NewRGBA(image.Rect(0, 0, 12, 12))
		drawIcon(img, img.Bounds(), &mapChoiceHostIcon, false, 1)
		mapChoiceHostIconPic = img
	})
	return mapChoiceHostIconPic
}

// mapChoiceState holds the Select map to play page's chat, players list and
// optional live network game (Change Map).
type mapChoiceState struct {
	open          bool
	game          NetGame
	lobby         NetLobby
	character     string
	localName     string
	currentMap    string
	chatLines     []string
	chat          *Picker
	chatBar       scrollBarInput
	chatInput     string
	chatCaret     int
	chatFocus     bool
	players       *Picker
	playersBar    scrollBarInput
	lastSelected  string
	hadPeer       bool
	feed          *MapChoiceFeed
	feedClosed    bool
	seen          map[string]struct{}
	pendingSelect string
	pendingStart  string
}

func (m *mapChoiceState) stopFeed() {
	if m.feed != nil {
		if m.feed.Stop != nil {
			m.feed.Stop()
		}
		m.feed = nil
	}
}

func (m *mapChoiceState) setFeed(feed MapChoiceFeed) {
	m.stopFeed()
	m.seen = nil
	if feed.Items != nil {
		cp := feed
		cp.First = nil
		m.feed = &cp
		m.feedClosed = false
		return
	}
	m.feedClosed = true
}

func (m *mapChoiceState) dedupeItems(items []MapChoiceItem) []MapChoiceItem {
	if len(items) == 0 {
		return nil
	}
	if m.seen == nil {
		m.seen = make(map[string]struct{}, len(items))
	}
	out := make([]MapChoiceItem, 0, len(items))
	for _, it := range items {
		if _, dup := m.seen[it.Source]; dup {
			continue
		}
		m.seen[it.Source] = struct{}{}
		out = append(out, it)
	}
	return out
}

func (m *mapChoiceState) reset() {
	m.stopFeed()
	if m.game != nil {
		m.game.Close()
	}
	*m = mapChoiceState{}
}

func (m *mapChoiceState) canChoose() bool {
	if m.game == nil {
		return true
	}
	return m.lobby.Host && m.lobby.Ready
}

func (m *mapChoiceState) canMoveList() bool {
	return m.game == nil || m.lobby.Host
}

func (m *mapChoiceState) init(character, localName, currentMap string, game NetGame) {
	m.reset()
	m.open = true
	m.character, m.localName, m.currentMap, m.game = character, localName, currentMap, game
	m.chat = NewPicker(nil).SetWindow(mapChoiceChatRows)
	m.players = NewPicker(nil).SetWindow(mapChoicePlayerRows)
	if game == nil {
		var players []string
		if localName != "" {
			players = []string{localName}
		}
		m.setPlayers(players, 0)
		return
	}
	l := game.Lobby()
	m.lobby = l
	m.currentMap = l.CurrentMap
	m.hadPeer = len(l.Players) > 1 && l.Ready || !l.Host && l.Selected != ""
	m.setPlayers(l.Players, l.LocalSlot)
	m.setChat(l.Chat)
}

func (m *mapChoiceState) setPlayers(names []string, localSlot int) {
	rows := make([]PickerRow, len(names))
	for i, name := range names {
		rows[i] = PickerRow{Text: name, Choosable: true}
		if i == localSlot {
			rows[i].Ink = mapChoiceLocalInk
		}
	}
	if m.players == nil {
		m.players = NewPicker(rows).SetWindow(mapChoicePlayerRows)
	} else {
		m.players.SetRows(rows)
	}
	if localSlot >= 0 && localSlot < len(rows) {
		m.players.Select(localSlot)
	}
}

func (m *mapChoiceState) setChat(lines []string) {
	if slices.Equal(m.chatLines, lines) {
		return
	}
	m.chatLines = slices.Clone(lines)
	rows := make([]PickerRow, len(lines))
	for i, line := range lines {
		rows[i] = PickerRow{Text: line, Choosable: true}
	}
	// A new line moves only a history shown to its end (R2-ENGINE-6112).
	atEnd := true
	if m.chat == nil {
		m.chat = NewPicker(rows).SetWindow(mapChoiceChatRows)
	} else {
		top, n := m.chat.Visible()
		atEnd = top+n >= m.chat.Len()
		m.chat.SetRows(rows)
	}
	if atEnd {
		m.chat.Scroll(len(rows))
	}
}

func (m *mapChoiceState) sendChat(f *flow) {
	text := strings.TrimSpace(m.chatInput)
	m.chatInput, m.chatCaret = "", 0
	if text == "" {
		return
	}
	if m.game != nil {
		m.game.SendChat(text)
		m.lobby = m.game.Lobby()
		m.setChat(m.lobby.Chat)
		return
	}
	line := text
	if m.localName != "" {
		line = m.localName + ": " + text
	}
	lines := append(slices.Clone(m.chatLines), line)
	if len(lines) > mapChoiceChatHistory {
		lines = lines[len(lines)-mapChoiceChatHistory:]
	}
	m.setChat(lines)
}

// SetMapChoiceWords installs the multiplayer map choice page's words.
func (a *App) SetMapChoiceWords(w MapChoiceWords) { a.flow.pages.mapWords = w }

// mapChoiceWords returns the installed words, defaulting empty fields.
func (f *flow) mapChoiceWords() MapChoiceWords {
	w := f.pages.mapWords
	if w.Title == "" {
		w.Title = "Select Map"
	}
	if w.OK == "" {
		w.OK = "OK"
	}
	if w.Cancel == "" {
		w.Cancel = "Cancel"
	}
	if w.Empty == "" {
		w.Empty = "No maps"
	}
	if w.ColName == "" {
		w.ColName = "Map name"
	}
	if w.ColSize == "" {
		w.ColSize = "Size"
	}
	if w.ColLevel == "" {
		w.ColLevel = "Level"
	}
	if w.Chat == "" {
		w.Chat = "Chat"
	}
	if w.Players == "" {
		w.Players = "Players"
	}
	return w
}

// mapChoicePage is the list page as the multiplayer map choice: the engine's
// own panel with a title, three-column ruled map list, chat box, players
// list, and the OK and Cancel buttons; it has no Delete, and Ok is off while
// no map is listed or while a non-host waits for the host's choice.
func mapChoicePage(w MapChoiceWords) SavePage {
	page := SavePage{
		Panel:       mapChoiceBasePanel,
		Texts:       []PageText{{Text: w.Title, Box: mapChoiceBaseTitleBox, Ink: townShellText}},
		List:        mapChoiceBaseListArg,
		Rows:        loadVisibleRows,
		Message:     mapChoiceBaseMessage,
		Ruled:       true,
		RowHint:     true,
		OKNeedsSave: true,
		RefusedText: w.RefusedText,
	}
	okRect, noRect := mapChoiceBaseOKRect, mapChoiceBaseNoRect
	if w.Extras {
		stops := columnStops(mapChoiceColumns, mapChoiceListArg.Dx()-2*listTextX)
		baseX := mapChoiceListArg.Min.X + listTextX
		nameX := mapChoiceListArg.Min.X + listMarkInset + listMarkText
		page.Panel, page.List, page.Message = mapChoicePanel, mapChoiceListArg, mapChoiceMessage
		page.Texts = []PageText{
			{Text: w.Title, Box: mapChoiceTitleBox, Ink: townShellText},
			{Text: w.ColName, At: image.Pt(nameX, 54), Ink: loadSelectedText},
			{Text: w.ColSize, At: image.Pt(baseX+stops[1], 54), Ink: loadSelectedText},
			{Text: w.ColLevel, At: image.Pt(baseX+stops[2], 54), Ink: loadSelectedText},
			{Text: w.Chat, At: mapChoiceChatHead, Ink: loadSelectedText},
			{Text: w.Players, At: mapChoicePlayersHead, Ink: loadSelectedText},
		}
		page.Rows, page.Columns = mapChoiceVisibleRows, mapChoiceColumns
		page.columnsFromRow = true
		okRect, noRect = mapChoiceOKRect, mapChoiceNoRect
	}
	p := NewSavePage(SlotListPageProfile(), page)
	p.Buttons[loadOKButton] = PageButton{Rect: okRect, Caption: w.OK}
	p.Buttons[loadCancelButton] = PageButton{Rect: noRect, Caption: w.Cancel}
	return p
}

// OpenMapChoice shows the multiplayer map choice page over items, returning
// the player's choice (or cancellation) to onDone and restoring back.
func (a *App) OpenMapChoice(items []MapChoiceItem, back Screen, onDone func(MapChoiceResult)) {
	a.OpenMapChoiceFeed(MapChoiceFeed{First: items}, back, onDone)
}

// OpenMapChoiceFeed shows the multiplayer map choice page over feed, returning
// the player's choice (or cancellation) to onDone and restoring back.
func (a *App) OpenMapChoiceFeed(feed MapChoiceFeed, back Screen, onDone func(MapChoiceResult)) {
	a.flow.loadUI.choice.init("", "", "", nil)
	a.flow.openListPage(back, mapListRole(feed, onDone))
}

// chooseMap answers the caller with the selected map and leaves the page.
func (f *flow) chooseMap() {
	m := &f.loadUI.choice
	if !m.canChoose() {
		return
	}
	i, ok := f.loadList.Choose()
	if !ok || i < 0 || i >= len(f.saves) {
		return
	}
	chosen := f.saves[i].Name
	if m.game != nil {
		m.game.StartMap(chosen)
		f.pollMapChoice()
		return
	}
	m.reset()
	f.leaveLoad(chosen, true)
}

// mapChoiceRowsOf builds the map choice rows; selected is the row the computer
// icon marks (R2-ENGINE-5862).
func mapChoiceRowsOf(items []MapChoiceItem, selected int, w MapChoiceWords) ([]SaveEntry, []PickerRow) {
	entries := make([]SaveEntry, len(items))
	rows := make([]PickerRow, len(items))
	for i, item := range items {
		entries[i] = SaveEntry{Name: item.Source, Label: item.Row.Text}
		rows[i] = item.Row
		rows[i].IconFree = w.Extras
		if !rows[i].Choosable && rows[i].Ink == (color.RGBA{}) {
			rows[i].Ink = mapUnavailableInk
		}
	}
	mapChoiceIcons(rows, selected, w)
	return entries, rows
}

// mapChoiceIcons puts the computer icon on the selected row alone, as the
// owner's original page shows it, and clears it from every other row.
func mapChoiceIcons(rows []PickerRow, selected int, w MapChoiceWords) {
	var icon *image.RGBA
	if w.Extras {
		if icon = w.Mark; icon == nil {
			icon = mapChoiceHostIconImage()
		}
	}
	for i := range rows {
		rows[i].Icon = nil
		if i == selected {
			rows[i].Icon = icon
		}
	}
}

// syncMapChoiceIcon moves the computer icon to the list's current selection.
func (f *flow) syncMapChoiceIcon() {
	if f.loadList == nil {
		return
	}
	mapChoiceIcons(f.loadList.Rows(), f.loadList.Selection(), f.mapChoiceWords())
}

// mapChoiceRow finds the row of the map file source, by its exact name first
// and then without regard to case (R2-ENGINE-6112); -1 is none.
func (f *flow) mapChoiceRow(source string) int {
	if source == "" {
		return -1
	}
	if idx := slices.IndexFunc(f.saves, func(e SaveEntry) bool { return e.Name == source }); idx >= 0 {
		return idx
	}
	return slices.IndexFunc(f.saves, func(e SaveEntry) bool { return namefold.HostEqual(e.Name, source) })
}

// followHostMap puts a joined player's choice on the host's map, and leaves it
// where it is when his list has no such file (R2-ENGINE-6672).
func (f *flow) followHostMap(source string) {
	if idx := f.mapChoiceRow(source); idx >= 0 && f.loadList != nil {
		f.loadList.Select(idx)
	}
}

// appendMapChoiceItems appends newly discovered rows, keeping the selection
// and scroll position (MENU-603, R2-ENGINE-6414).
func (f *flow) appendMapChoiceItems(items []MapChoiceItem) {
	m := &f.loadUI.choice
	items = m.dedupeItems(items)
	if len(items) == 0 {
		return
	}
	w := f.mapChoiceWords()
	wasEmpty := len(f.saves) == 0
	entries, rows := mapChoiceRowsOf(items, -1, w)
	f.saves = append(f.saves, entries...)
	if f.loadList == nil {
		f.loadList = NewPicker(rows).SetWindow(mapChoiceVisibleRows)
	} else {
		f.loadList.AppendRows(rows...)
	}
	if wasEmpty && f.msg == w.Empty {
		f.clearMessage()
	}
	if m.pendingSelect != "" {
		cur := ""
		if idx := f.loadList.Selection(); idx >= 0 && idx < len(f.saves) {
			cur = f.saves[idx].Name
		}
		if cur != m.pendingStart && m.pendingStart != "" {
			m.pendingSelect, m.pendingStart = "", ""
		} else if idx := f.mapChoiceRow(m.pendingSelect); idx >= 0 {
			f.loadList.Select(idx)
			m.pendingSelect, m.pendingStart = "", ""
		}
	}
	f.syncMapChoiceIcon()
}

// drainMapChoiceFeed reads every row ready on the active feed without blocking.
func (f *flow) drainMapChoiceFeed() {
	m := &f.loadUI.choice
	if m.feed == nil || m.feed.Items == nil {
		return
	}
	var batch []MapChoiceItem
	closed := false
	for !closed {
		select {
		case item, ok := <-m.feed.Items:
			if !ok {
				closed = true
			} else {
				batch = append(batch, item)
			}
		default:
			goto done
		}
	}
done:
	if closed {
		m.stopFeed()
		m.feedClosed = true
		m.pendingSelect, m.pendingStart = "", ""
	}
	if len(batch) > 0 {
		f.appendMapChoiceItems(batch)
	}
	if closed && len(f.saves) == 0 {
		if msg := f.mapChoiceWords().Empty; msg != f.msg {
			f.sayEngine(msg)
		}
	}
}

// refreshMapChoiceFeed restarts the list from feed, keeping selectedSource or
// the prior choice when it is present or arrives on the feed.
func (f *flow) refreshMapChoiceFeed(feed MapChoiceFeed, selectedSource string) {
	kept := ""
	if f.loadList != nil {
		if idx := f.loadList.Selection(); idx >= 0 && idx < len(f.saves) {
			kept = f.saves[idx].Name
		}
	}
	m := &f.loadUI.choice
	m.setFeed(feed)
	items := m.dedupeItems(feed.First)
	entries, rows := mapChoiceRowsOf(items, 0, f.mapChoiceWords())
	f.saves = entries
	if f.loadList == nil {
		f.loadList = NewPicker(rows).SetWindow(mapChoiceVisibleRows)
	} else {
		f.loadList.SetRows(rows)
	}
	want := cmp.Or(selectedSource, kept)
	if idx := cmp.Or(f.mapChoiceRow(selectedSource)+1, f.mapChoiceRow(kept)+1) - 1; idx >= 0 {
		f.loadList.Select(idx)
		m.pendingSelect, m.pendingStart = "", ""
	} else {
		f.loadList.Select(0)
		m.pendingSelect, m.pendingStart = "", ""
		if want != "" && !m.feedClosed {
			m.pendingSelect = want
			if len(f.saves) > 0 {
				m.pendingStart = f.saves[0].Name
			}
		}
	}
	f.syncMapChoiceIcon()
}

// pollMapChoice drains the map feed and updates a network page from its NetGame.
func (f *flow) pollMapChoice() bool {
	if f.screen != ScreenLoad || !f.loadUI.choice.open {
		return false
	}
	m := &f.loadUI.choice
	defer func() {
		if m.open {
			f.syncMapChoiceIcon()
		}
	}()
	f.drainMapChoiceFeed()
	if m.game == nil {
		return false
	}
	l := m.game.Lobby()
	switch {
	case l.Refused != "":
		character := m.character
		m.reset()
		f.characterAgain(f.loadBack, character)(l.Refused)
		return true
	case l.Open != nil:
		character := m.character
		m.game = nil
		m.reset()
		f.enterCharacterOpener(character, l.Open)
		return true
	}
	peerNow := len(l.Players) > 1 && l.Ready || !l.Host && l.Selected != ""
	changedCurrent := l.CurrentMap != m.currentMap
	fetched := m.lobby.Fetch != "" && l.Fetch == ""
	if l.Fetch != m.lobby.Fetch {
		f.sayEngine(l.Fetch)
	}
	if l.Said != m.lobby.Said {
		f.sayEngine(l.Said)
	}
	left := len(l.Players) < len(m.lobby.Players)
	m.lobby = l
	m.currentMap = l.CurrentMap
	m.setPlayers(l.Players, l.LocalSlot)
	m.setChat(l.Chat)
	if changedCurrent || fetched || left || peerNow && !m.hadPeer {
		m.hadPeer = peerNow
		sel := l.Selected
		if l.Host && f.loadList != nil {
			if idx := f.loadList.Selection(); idx >= 0 && idx < len(f.saves) {
				sel = f.saves[idx].Name
			}
		}
		f.refreshMapChoiceFeed(m.game.MapsFeed(), sel)
	}
	if l.Host {
		if f.loadList != nil {
			if idx := f.loadList.Selection(); idx >= 0 && idx < len(f.saves) {
				if src := f.saves[idx].Name; src != m.lastSelected {
					m.lastSelected = src
					m.game.SelectMap(src)
				}
			}
		}
	} else {
		f.followHostMap(l.Selected)
	}
	return false
}

func (a *App) mapChoiceChatBox() listBox {
	box := newListBox(mapChoiceChatArg, mapChoiceChatRows, a.flow.menuFont)
	box.NoSelect = true
	return box
}

func (a *App) mapChoicePlayersBox() listBox {
	box := newListBox(mapChoicePlayersArg, mapChoicePlayerRows, a.flow.menuFont)
	box.Ruled, box.Dark = true, true
	return box
}

// stepMapChoiceExtras handles chat input, chat scrollbar and players scrollbar
// on Select map to play. It reports whether it consumed the frame's input.
func (a *App) stepMapChoiceExtras(v pageView, in appInput, p image.Point, pointerOK bool) bool {
	if !a.flow.mapChoiceWords().Extras {
		return false
	}
	m := &v.ui.choice
	if m.chat != nil {
		chatBox := a.mapChoiceChatBox()
		top, _ := m.chat.Visible()
		owner := scrollOwner{
			Bar:     listBar(chatBox, m.chat),
			Spec:    noticeList,
			Visible: mapChoiceChatRows,
			Set:     func(pos int) { m.chat.Scroll(pos - top) },
		}
		if m.chatBar.drive(&owner, p, pointerOK, in) != barNone || m.chatBar.active() {
			return true
		}
	}
	if m.players != nil {
		playersBox := a.mapChoicePlayersBox()
		owner := listOwner(playersBox, m.players)
		if m.playersBar.drive(&owner, p, pointerOK, in) != barNone || m.playersBar.active() {
			return true
		}
	}
	if in.PrimaryPressed && pointerOK {
		if mapChoiceControls.holds(mapChoiceChatInputControl, p) {
			m.chatFocus = true
			m.chatCaret = utf8.RuneCountInString(m.chatInput)
			return true
		}
		m.chatFocus = false
	}
	if !in.Unfocused {
		keys := textInputKeys(in)
		keys.Typed = typedWithout(keys.Typed, v.page.RefusedText)
		typing := keys.Typed != "" || keys.Backspace || m.chatFocus && (keys.Delete || keys.Left || keys.Right || keys.Home || keys.End)
		if typing {
			m.chatFocus = true
			encode := a.flow.menuEncoder()
			s := widgetkit.EditText(TextInputState{Text: m.chatInput, Caret: m.chatCaret, Anchor: m.chatCaret}, keys,
				TextInputRules{Accept: func(r rune) bool {
					_, ok := encode(r)
					return ok
				}, Fits: func(s string) bool {
					font := a.flow.menuFont
					return font == nil || font.Advance(a.flow.menuDisplayText(a.drawableLoadText(s)))+8 < mapChoiceChatInput.Dx()
				}})
			m.chatInput, m.chatCaret = s.Text, s.Caret
			return true
		}
		if in.Enter && m.chatInput != "" {
			m.sendChat(a.flow)
			return true
		}
	}
	return false
}

// paintMapChoiceExtras draws the Chat box, Chat input line and Players list
// using the shared list and edit-field painters.
func (a *App) paintMapChoiceExtras(dst *image.RGBA, font *text.Font, v pageView, pointer image.Point, pointerOK bool) {
	if font == nil || !a.flow.mapChoiceWords().Extras {
		return
	}
	m := &v.ui.choice
	if m.chat != nil {
		chatBox := a.mapChoiceChatBox()
		drawListBox(dst, font, a.media.scroll, chatBox, m.chat, func(row, width int) string {
			return a.flow.menuDisplayText(a.fitLoadText(m.chat.Rows()[row].Text, width))
		}, pointer, pointerOK)
	}
	if m.players != nil {
		playersBox := a.mapChoicePlayersBox()
		drawListBox(dst, font, a.media.scroll, playersBox, m.players, func(row, width int) string {
			return a.flow.menuDisplayText(a.fitLoadText(m.players.Rows()[row].Text, width))
		}, pointer, pointerOK)
	}
	runes := []rune(m.chatInput)
	display := func(s string) string { return a.flow.menuDisplayText(a.drawableLoadText(s)) }
	field := editField{
		Rect:  mapChoiceChatInput,
		TextH: font.Height(),
		Focus: m.chatFocus,
		Phase: a.blink.on(),
		Caret: font.Advance(display(string(runes[:min(m.chatCaret, len(runes))]))),
	}
	drawEditField(dst, field, func(at image.Point) {
		font.Draw(dst, display(m.chatInput), at.X, at.Y, listRowInk)
	})
}

// HeadlessMapChoiceState is Select map to play's chat, players and network
// state as a test reads it.
type HeadlessMapChoiceState struct {
	Players     []string
	LocalPlayer int
	Chat        []string
	Input       string
	CurrentMap  string
	Host        bool
	Ready       bool
}

// HeadlessMapChoice reports the open Select map to play page's state.
func (a *App) HeadlessMapChoice() (HeadlessMapChoiceState, bool) {
	if a == nil || a.flow == nil || a.flow.screen != ScreenLoad || !a.flow.loadUI.choice.open {
		return HeadlessMapChoiceState{}, false
	}
	m := &a.flow.loadUI.choice
	var players []string
	local := -1
	if m.players != nil {
		for _, r := range m.players.Rows() {
			players = append(players, r.Text)
		}
		local = m.players.Selection()
	}
	host := m.game == nil || m.lobby.Host
	return HeadlessMapChoiceState{
		Players:     players,
		LocalPlayer: local,
		Chat:        slices.Clone(m.chatLines),
		Input:       m.chatInput,
		CurrentMap:  m.currentMap,
		Host:        host,
		Ready:       m.canChoose(),
	}, true
}
