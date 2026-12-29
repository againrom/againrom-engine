package ui

import (
	"encoding/json"
	"fmt"
	"image"
	"maps"
	"slices"
	"strings"

	"againrom/pkg/editormcp"

	"github.com/hajimehoshi/ebiten/v2"
)

// popupPlace is the edge where a panel docks.
type popupPlace uint8

const (
	placeLeft popupPlace = iota
	placeBottom
)

// The panels' rows in sidePanels.
const (
	panelLeft = iota
	panelBottom
)

// sidePanel is one panel as data: its place, its name in the profile file,
// its legacy and least widths and its greatest (heights for the bottom
// panel; zero is none: a side panel grows until the map's least width is
// left), the
// word of its title, its key row's name, help label and keyboard key, the
// words of its title row's minimize button and its strip's restore button,
// the word that says the window has no room for it, whether a fresh profile
// keeps it minimized and whether its strip shows the title.
type sidePanel struct {
	place                     popupPlace
	name                      string
	width, least, most        int
	titleWord                 string
	key, label                string
	hotkey                    ebiten.Key
	minimizeWord, restoreWord string
	narrowWord                string
	startMinimized            bool
	stripTitled               bool
}

var sidePanels = [...]sidePanel{
	{place: placeLeft, name: "left", width: 260, least: 130, titleWord: "editor.side.objects", key: "objectspanel", label: "F6", hotkey: ebiten.KeyF6, minimizeWord: "editor.side.toleft", restoreWord: "editor.side.toright", narrowWord: "editor.side.narrow"},
	{place: placeBottom, name: "bottom", width: 180, least: 96, most: 480, titleWord: "editor.side.report", key: "reportpanel", label: "F8", hotkey: ebiten.KeyF8, minimizeWord: "editor.side.down", restoreWord: "editor.side.up", narrowWord: "editor.side.short", startMinimized: true, stripTitled: true},
}

// mapLeastWidth is the least width the map keeps beside the side panels,
// mapLeastHeight the least height it keeps above the bottom panel.
const (
	mapLeastWidth  = 480
	mapLeastHeight = 160
	// modLeastWidth is the least width a page of the mod keeps, where its
	// labels and buttons still show whole.
	modLeastWidth = 600
)

// areaLeast is the least width the work area keeps in the mode that shows.
func (e *MapEditor) areaLeast() int {
	if e.modMode() {
		return modLeastWidth
	}
	return mapLeastWidth
}

// PanelStateFile is the editor profile file that keeps the panels' state.
const PanelStateFile = "mapedit-panels.json"

// WritePanelState writes the panel state to file through the writer of the
// profile's MCP record.
func WritePanelState(file string, b []byte) error {
	return editormcp.WriteProfileFile(file, ".mapedit-panels-*.tmp", "panel state", b)
}

// panelState is a panel's kept state: restored or minimized, and its width.
// A zero width follows the panel's content until resized.
type panelState struct {
	Restored bool
	Width    int
}

// editorPanels is the side panels' state. It stays outside editorChrome, so
// a cancelled window does not take a panel's size back.
type editorPanels struct {
	state [len(sidePanels)]panelState
	// floats marks, by its row of the placement store, a side panel or the
	// toolbar that stands as a floating window; that row holds its corner
	// and size.
	floats [popCount]bool
	// toolbarHidden hides the toolbar, docked or floating; its row of the
	// placement store keeps where it stood.
	toolbarHidden bool
	save          func([]byte) error
	// pull is a press on the title row of a docked side panel, or on the
	// toolbar's grip, that has not yet moved far enough to undock it: the
	// store row it floats in, the pointer's travel and whether a pull is in
	// progress.
	pull pullState
	// dockRows is the list rows the docked list fits in the bottom panel.
	dockRows int
	// modShut minimizes the Mod mode's list and modWide is its width, zero
	// for its own; the map's panel keeps its state beside them.
	modShut bool
	modWide int
}

// The width of the Mod mode's list: its own, and in a small window.
const (
	modSideWidth = 340
	modSideSmall = 240
)

// sideState is panel i's state in the mode shown.
func (e *MapEditor) sideState(i int) panelState {
	if i != panelLeft || !e.modMode() {
		return e.panels.state[i]
	}
	s := panelState{Restored: !e.panels.modShut, Width: e.panels.modWide}
	if s.Width == 0 {
		s.Width = modSideWidth
		if e.window.X < 1600 {
			s.Width = modSideSmall
		}
	}
	return s
}

// setSideState keeps s as panel i's state in the mode shown.
func (e *MapEditor) setSideState(i int, s panelState) {
	if i == panelLeft && e.modMode() {
		e.panels.modShut, e.panels.modWide = !s.Restored, s.Width
		return
	}
	e.panels.state[i] = s
}

// pullState is a press held on a docked side panel's title row or on the
// toolbar's grip.
type pullState struct {
	on     bool
	row    editorPopupID
	travel image.Point
}

// pullDistance is how far the pointer travels from a press on a panel's
// title row or the toolbar's grip before it undocks, so that a click does
// not.
const pullDistance = 6

// clampPanel keeps a saved width within its limits or zero for automatic sizing.
func clampPanel(i, width int) int {
	p := sidePanels[i]
	if width <= 0 {
		return 0
	}
	if p.most == 0 {
		return max(p.least, width)
	}
	return max(p.least, min(p.most, width))
}

// panelFloats reports that side panel i stands as a floating window.
func (e *MapEditor) panelFloats(i int) bool {
	return e.panels.floats[panelStoreRow(i)] && !(i == panelLeft && e.modMode())
}

// panelOn reports that panel i shows, docked or floating.
func (e *MapEditor) panelOn(i int) bool { return e.panelOpen(i) || e.panelFloats(i) }

// panelStoreRow is panel i's row of the placement store while it floats;
// the bottom panel, which does not float, has none.
func panelStoreRow(i int) editorPopupID {
	switch i {
	case panelLeft:
		return popTree
	}
	return popNone
}

func (e *MapEditor) panelStrip(i int) int {
	title := popupTitleHeight(e.font)
	if sidePanels[i].place == placeBottom {
		return title + 2*popupPad
	}
	return title + popupTitleInset
}

func (e *MapEditor) panelSize(i, least int) int {
	if width := e.sideState(i).Width; width > 0 {
		return max(least, clampPanel(i, width))
	}
	if e.window.X < 1920 || e.window.Y < 1080 {
		return max(least, sidePanels[i].width)
	}
	switch i {
	case panelLeft:
		s := e.treeSearchSpec()
		s.Rows[0].Value = s.Rows[0].Hint
		return clampPanel(i, naturalWidth(&s, e.font, e.bodyFont(), s.LabelWidth))
	default:
		return least
	}
}

// edgesKey names all that places the bars and the side panels: every
// question about the map's area is answered from one layout of them.
type edgesKey struct {
	bars         barRectsKey
	encoder      int
	search       bool
	searchText   string
	state        [len(sidePanels)]panelState
	floats       [len(sidePanels)]bool
	mod          bool
	docks, check bool
	rows         int
	note         string
}

// edgesKeep is what the window's edges leave: the top of the content under
// the bars, each side panel's shown size and whether it shows restored, and
// the map's area.
type edgesKeep struct {
	key  edgesKey
	held bool
	top  int
	wide [len(sidePanels)]int
	open [len(sidePanels)]bool
	area image.Rectangle
}

func (e *MapEditor) edgesOf() *edgesKeep {
	key := edgesKey{bars: e.barRectsNow(), encoder: e.hostTextSets, search: e.searchRowShown(), state: e.panels.state, mod: e.modMode()}
	key.state[panelLeft] = e.sideState(panelLeft)
	if key.search {
		key.searchText = e.search.text
	}
	for i := range sidePanels {
		key.floats[i] = e.panelFloats(i)
	}
	d := e.listDock()
	if key.docks, key.check = d != nil, e.checkShown(); key.docks {
		key.rows, key.note = d.rows(e), d.note(e)
	}
	k := &e.edges
	if !k.held || k.key != key {
		top := e.contentTopLaid()
		wide, open := e.panelsLaid(top)
		*k = edgesKeep{key: key, held: true, top: top, wide: wide, open: open,
			area: image.Rect(wide[panelLeft], top, e.window.X, max(top+1, e.mapBottom(top)-wide[panelBottom]))}
	}
	return k
}

// panelsLaid is each panel's shown width and whether it shows restored,
// under content whose top is top. A minimized panel shows its strip. A
// restored panel narrows before it minimizes to leave room for the map. Its
// remembered size stays as it was.
func (e *MapEditor) panelsLaid(top int) (w [len(sidePanels)]int, open [len(sidePanels)]bool) {
	if e.window.X <= 0 {
		return w, open
	}
	for i := range sidePanels {
		w[i] = e.panelStrip(i)
		if e.panelFloats(i) {
			w[i] = 0
			continue
		}
		if e.sideState(i).Restored {
			open[i] = true
			if i != panelBottom {
				w[i] = e.panelSize(i, sidePanels[i].least)
			}
		}
	}
	room := e.window.X - e.areaLeast()
	if open[panelLeft] && w[panelLeft] > room {
		w[panelLeft] = max(sidePanels[panelLeft].least, room)
		if w[panelLeft] > room {
			w[panelLeft], open[panelLeft] = e.panelStrip(panelLeft), false
		}
	}
	if open[panelBottom] {
		high := e.mapBottom(top) - top - mapLeastHeight
		least := e.dockMinHeight(e.window.X - w[panelLeft])
		w[panelBottom] = min(e.panelSize(panelBottom, least), high)
		if w[panelBottom] < least {
			w[panelBottom], open[panelBottom] = e.panelStrip(panelBottom), false
		}
	}
	return w, open
}

// panelsShown is each panel's shown width, or height for the bottom panel:
// its width while restored, its strip while minimized.
func (e *MapEditor) panelsShown() [len(sidePanels)]int { return e.edgesOf().wide }

// panelOpen reports that panel i shows restored.
func (e *MapEditor) panelOpen(i int) bool { return e.edgesOf().open[i] }

// sidePanelRect is panel i's window rectangle: a side panel between the
// toolbar and the status strip, the bottom panel across the map above the
// status strip. It is the panel, or its strip while minimized.
func (e *MapEditor) sidePanelRect(i int) image.Rectangle {
	shown := e.panelsShown()
	w := shown[i]
	if w == 0 {
		return image.Rectangle{}
	}
	top := e.chromeContentTop()
	bottom := e.mapBottom(top)
	switch sidePanels[i].place {
	case placeLeft:
		return image.Rect(0, top, w, bottom)
	case placeBottom:
		return image.Rect(shown[panelLeft], max(top, bottom-w), e.window.X, bottom)
	}
	return image.Rectangle{}
}

// inPanel places popup s in panel i: the one popup builder then lays it out
// to fill the panel, fitting its tabs, buttons and labels to the panel's
// width (popupFlowOf). Its title row's button minimizes the panel. A floating panel is
// placed through the store instead, and its title row button closes it.
func (e *MapEditor) inPanel(s popupSpec, i int) popupSpec {
	s.Acts.Close = func() { e.togglePanel(i) }
	if e.panelFloats(i) {
		s.GripHover = true
		return e.floatSpec(s, panelStoreRow(i))
	}
	dockSpec(&s, e.sidePanelRect(i), panelInnerEdge(i))
	s.CloseLabel = e.word(sidePanels[i].minimizeWord)
	return s
}

// stripSpec is minimized panel i: the popup frame with no title, whose title
// row button restores the panel.
func (e *MapEditor) stripSpec(i int) (popupSpec, bool) {
	if e.window.X <= 0 || e.panelOpen(i) || e.panelFloats(i) {
		return popupSpec{}, false
	}
	r := e.sidePanelRect(i)
	return e.stripSpecOf(&e.strips[stripPanels+i], r, "", "", func() popupSpec {
		s := popupSpec{CloseLabel: e.word(sidePanels[i].restoreWord), NoteInk: editorPaper, Acts: popupActs{Close: func() { e.togglePanel(i) }}}
		dockSpec(&s, r, 0)
		if sidePanels[i].stripTitled {
			s.Title = e.word(sidePanels[i].titleWord)
		}
		return s
	}), true
}

// controlPanelButtonRect is the window rectangle of panel i's title row button:
// minimize while the panel shows restored, restore on its strip.
func (e *MapEditor) controlPanelButtonRect(i int) (image.Rectangle, bool) {
	if i < 0 || i >= len(sidePanels) {
		return image.Rectangle{}, false
	}
	s, ok := e.stripSpec(i)
	switch {
	case ok:
	case i == panelLeft:
		s, ok = e.treeSpec()
	case i == panelBottom:
		s, ok = e.listSpec()
		if !ok || !e.listDocked() {
			s, ok = e.reportHintSpec()
		}
	}
	if !ok {
		return image.Rectangle{}, false
	}
	return layoutPopup(s, e.font, e.bodyFont()).Close, true
}

// mapOrigin is the window position of the map frame's top left corner.
func (e *MapEditor) mapOrigin() (float64, float64) {
	ox, oy := e.doc.Viewer.place.Origin()
	return ox + float64(e.mapArea().Min.X), oy
}

// relayout fits the map frame to the map area again after a panel changed.
func (e *MapEditor) relayout() {
	if e.window.X > 0 && e.window.Y > 0 {
		e.Layout(e.window.X, e.window.Y)
	}
}

// keyPanel minimizes or restores the panel whose key is key.
func (e *MapEditor) keyPanel(key string) error {
	for i, p := range sidePanels {
		if p.key == key {
			e.togglePanel(i)
		}
	}
	return nil
}

// togglePanel minimizes panel i when it shows restored, closes it to its
// strip when it floats, else restores it; a panel the window has no room
// for stays minimized and says so.
func (e *MapEditor) togglePanel(i int) {
	if !e.showPanel(i, !e.panelOn(i)) {
		e.message = e.plainWord(sidePanels[i].narrowWord)
	}
}

// showPanel restores panel i when show is set and minimizes it when not,
// and reports whether the panel now shows as asked: a panel the window has
// no room for stays minimized. A floating panel counts as shown; hiding it
// closes it to its strip.
func (e *MapEditor) showPanel(i int, show bool) bool {
	if e.panelOn(i) == show {
		return true
	}
	s := e.sideState(i)
	if !show {
		if e.panelFloats(i) {
			e.panels.floats[panelStoreRow(i)] = false
		}
		// The report minimized with its panel closes rather than float.
		if i == panelBottom && e.listDocked() {
			e.leave(leaveReport)
		}
		s.Restored = false
		e.setSideState(i, s)
		if i == panelLeft {
			e.tree.typing = false
		}
	} else {
		was := s
		s.Restored = true
		e.setSideState(i, s)
		if !e.panelOpen(i) {
			e.setSideState(i, was)
			return false
		}
	}
	e.relayout()
	e.savePanels()
	return true
}

// SetPanelProfile gives the editor the panel state its profile file holds,
// with the error reading it gave, and the writer that keeps a new state. A
// missing or unreadable state restores the left panel and minimizes the
// bottom panel. The file also keeps floating placement, toolbar visibility
// and the party and copy windows' choices.
func (e *MapEditor) SetPanelProfile(data []byte, readErr error, save func([]byte) error) {
	e.panels.save = save
	p := readPanelProfile(data, readErr)
	e.panels.state = p.sides
	e.panels.floats, e.panels.toolbarHidden = [popCount]bool{}, false
	for k, w := range p.floats {
		if !w.at.Empty() {
			e.floatAt(floatWindows[k].row, w.at)
		}
		if floatWindows[k].row == popToolbar {
			e.panels.toolbarHidden = w.hidden
		}
	}
	e.props.plain = p.plain
	e.kept = p.windows
	e.testPartyHero, e.testPartyKept, e.testPartyCustom = p.partyHero, p.party, p.partyCustom
	e.testPartyGames = maps.Clone(p.partyGames)
	if e.gameHost != nil {
		if games := e.gameHost.Games(); len(games) > 1 {
			if e.testPartyGames == nil {
				e.testPartyGames = map[string]testPartyGame{}
			}
			for _, game := range games[1:] {
				if _, ok := e.testPartyGames[game]; !ok {
					e.testPartyGames[game] = testPartyGame{hero: p.partyHero, custom: p.partyCustom}
				}
			}
		}
	}
	e.copySkip, e.copyQuiet = p.copySkip, p.copyQuiet
	e.recent = e.gameRecent(p.recent)
	e.relayout()
}

// keptWindowsEntry is the profile file's entry for the dragged sizes of the
// windows that keep them.
const keptWindowsEntry = "windows"

const recordViewEntry = "record"
const legacyRightPanelEntry = "right"

// The words the profile file keeps the object window's view as.
const (
	viewPlain     = "plain"
	viewTechnical = "technical"
)

// floatEntry is the profile entry of a floating window: its corner and size;
// hiddenEntry marks a hidden toolbar.
const (
	floatEntry  = "float"
	hiddenEntry = "hidden"
)

// floatWindows lists the left panel and toolbar by profile entry and store row.
var floatWindows = [...]struct {
	name string
	row  editorPopupID
}{
	{sidePanels[panelLeft].name, popTree},
	{"toolbar", popToolbar},
}

// floatAt stands the window in store row id as a floating window at r; a
// floating side panel no longer shows restored at its edge.
func (e *MapEditor) floatAt(id editorPopupID, r image.Rectangle) {
	e.floatPlace(id, r)
	e.panels.floats[id] = true
	if id == popTree {
		e.panels.state[panelLeft].Restored = false
	}
}

// floatKept is what the profile file keeps of one of floatWindows: the
// corner and size of a floating window, empty for a docked one, and whether
// the window is hidden. The writer keeps a window as floating when floating
// is set.
type floatKept struct {
	at       image.Rectangle
	floating bool
	hidden   bool
}

// panelProfile is the editor's panel profile file as one value: the state of
// each side panel, the floating windows, the object window's view, the
// dragged sizes of the windows that keep them, and the party window's choice:
// the kind of hero and each card's boxes by its key. readPanelProfile is the
// only reader of the file and bytes the only writer.
type panelProfile struct {
	sides       [len(sidePanels)]panelState
	floats      [len(floatWindows)]floatKept
	plain       bool
	windows     map[string]image.Point
	partyHero   int
	partyCustom bool
	partyGames  map[string]testPartyGame
	party       map[string]map[string]int
	// copySkip and copyQuiet are the copy window's choice: the layers
	// Ctrl+C on a box leaves out, and whether it copies without asking.
	copySkip  CopyLayers
	copyQuiet bool
	recent    recentLists
}

// copyEntry is the profile file's entry for the copy window's choice: the
// names of the layers left out and the "don't show again" box. A name the
// file holds that names no layer is left out of the reading.
const copyEntry = "copy"

// testPartyEntry is the profile file's entry for the party window's choice,
// and testPartyMost the most cards it keeps.
const (
	testPartyEntry = "testparty"
	testPartyMost  = 64
)

// profileEntry is one top-level entry of the profile file with each field
// still encoded, so that a field that does not read costs no other part.
type profileEntry struct {
	Minimized json.RawMessage
	Open      json.RawMessage
	Width     json.RawMessage
	View      json.RawMessage
	Hidden    json.RawMessage
	Float     json.RawMessage
}

// readPanelProfile reads the profile file. A file that does not read, or one
// that came with an error, gives every part its default. Each part keeps its
// own absence rule: a side entry that does not read gives every side its
// default; a panel the file does not hold takes its default, and a side kept
// as "open" by an earlier build reads as restored or minimized; a float entry
// that does not read, or a size the window cannot take, gives a docked
// window, and an entry without "hidden" a shown one; a view that does not
// read gives the plain view, which is also any view but the technical one; a
// size that does not read gives the window its default.
func readPanelProfile(data []byte, readErr error) panelProfile {
	out := panelProfile{plain: true}
	for i, p := range sidePanels {
		out.sides[i] = panelState{Restored: !p.startMinimized}
	}
	var all map[string]json.RawMessage
	if readErr != nil || json.Unmarshal(data, &all) != nil {
		return out
	}
	// field decodes an encoded field; an absent field leaves v zero.
	field := func(raw json.RawMessage, v any) bool {
		return len(raw) == 0 || json.Unmarshal(raw, v) == nil
	}
	entry := func(name string) (e profileEntry, ok bool) {
		raw, present := all[name]
		return e, present && json.Unmarshal(raw, &e) == nil
	}

	sides := out.sides
	for i, p := range sidePanels {
		if _, present := all[p.name]; !present {
			continue
		}
		k, ok := entry(p.name)
		if !ok {
			sides = out.sides
			break
		}
		var minimized, open *bool
		var width int
		if !field(k.Minimized, &minimized) || !field(k.Open, &open) || !field(k.Width, &width) {
			sides = out.sides
			break
		}
		switch {
		case minimized != nil:
			sides[i] = panelState{Restored: !*minimized, Width: clampPanel(i, width)}
		case open != nil:
			sides[i] = panelState{Restored: *open, Width: clampPanel(i, width)}
		}
	}
	out.sides = sides

	for i, w := range floatWindows {
		k, ok := entry(w.name)
		if !ok {
			continue
		}
		var hidden bool
		var f *struct{ X, Y, Width, Height int }
		if !field(k.Hidden, &hidden) || !field(k.Float, &f) {
			continue
		}
		out.floats[i].hidden = hidden
		if f == nil || f.Width <= 0 || f.Height <= 0 || f.Width > keptSizeMost || f.Height > keptSizeMost || f.X < -keptSizeMost || f.X > keptSizeMost || f.Y < -keptSizeMost || f.Y > keptSizeMost {
			continue
		}
		out.floats[i].at = image.Rect(f.X, f.Y, f.X+f.Width, f.Y+f.Height)
		out.floats[i].floating = true
	}

	viewEntry := recordViewEntry
	if _, present := all[viewEntry]; !present {
		viewEntry = legacyRightPanelEntry
	}
	if k, ok := entry(viewEntry); ok {
		var view string
		if field(k.View, &view) {
			out.plain = view != viewTechnical
		}
	}

	var windows map[string]json.RawMessage
	if json.Unmarshal(all[keptWindowsEntry], &windows) == nil {
		for _, name := range keptWindows {
			var k struct{ Width, Height int }
			if json.Unmarshal(windows[name], &k) != nil || k.Width <= 0 || k.Height <= 0 || k.Width > keptSizeMost || k.Height > keptSizeMost {
				continue
			}
			if out.windows == nil {
				out.windows = map[string]image.Point{}
			}
			out.windows[name] = image.Pt(k.Width, k.Height)
		}
	}
	// The party window's entry. A kind of hero that does not read or names
	// no kind gives a man fighter; a card whose boxes do not read is left
	// out, so the window gives it its default.
	readHero := func(raw json.RawMessage) int {
		var h int
		if json.Unmarshal(raw, &h) != nil || h < 0 || h >= TestPlayHeroes {
			return 0
		}
		return h
	}
	var party struct {
		Hero   json.RawMessage
		Custom bool
		Games  json.RawMessage
		Cards  map[string]json.RawMessage
	}
	if json.Unmarshal(all[testPartyEntry], &party) == nil {
		out.partyCustom = party.Custom
		out.partyHero = readHero(party.Hero)
		var games map[string]json.RawMessage
		if json.Unmarshal(party.Games, &games) == nil {
			for _, game := range slices.Sorted(maps.Keys(games)) {
				if game == "" || len(out.partyGames) == testPartyMost {
					continue
				}
				var g struct {
					Hero   json.RawMessage
					Custom json.RawMessage
				}
				if json.Unmarshal(games[game], &g) != nil {
					continue
				}
				var custom bool
				_ = json.Unmarshal(g.Custom, &custom)
				if out.partyGames == nil {
					out.partyGames = map[string]testPartyGame{}
				}
				out.partyGames[game] = testPartyGame{hero: readHero(g.Hero), custom: custom}
			}
		}
		for _, key := range slices.Sorted(maps.Keys(party.Cards)) {
			var raw map[string]json.RawMessage
			if key == "" || len(out.party) == testPartyMost || json.Unmarshal(party.Cards[key], &raw) != nil {
				continue
			}
			boxes, ok := testPartyBoxes(raw)
			if !ok {
				continue
			}
			if out.party == nil {
				out.party = map[string]map[string]int{}
			}
			out.party[key] = boxes
		}
	}
	out.recent = readRecent(all[recentProfileEntry])
	// The copy window's entry: one that does not read leaves every layer
	// copied and the window shown.
	var copied struct {
		Skip  []string
		Quiet bool
	}
	if json.Unmarshal(all[copyEntry], &copied) == nil {
		out.copyQuiet = copied.Quiet
		for _, l := range copyLayerRows {
			if slices.Contains(copied.Skip, l.name) {
				out.copySkip |= l.layer
			}
		}
	}
	return out
}

// bytes is the profile as the profile file keeps it.
func (p panelProfile) bytes() []byte {
	kept := map[string]map[string]any{}
	for i, s := range p.sides {
		kept[sidePanels[i].name] = map[string]any{"minimized": !s.Restored, "width": clampPanel(i, s.Width)}
	}
	for i, w := range floatWindows {
		f := p.floats[i]
		if !f.floating && !f.hidden {
			continue
		}
		if kept[w.name] == nil {
			kept[w.name] = map[string]any{}
		}
		if f.hidden {
			kept[w.name][hiddenEntry] = true
		}
		if f.floating {
			kept[w.name][floatEntry] = map[string]int{"x": f.at.Min.X, "y": f.at.Min.Y, "width": f.at.Dx(), "height": f.at.Dy()}
		}
	}
	view := viewTechnical
	if p.plain {
		view = viewPlain
	}
	kept[recordViewEntry] = map[string]any{"view": view}
	if len(p.windows) > 0 {
		windows := map[string]any{}
		for name, sz := range p.windows {
			windows[name] = map[string]int{"width": sz.X, "height": sz.Y}
		}
		kept[keptWindowsEntry] = windows
	}
	hasPartyGames := false
	for _, g := range p.partyGames {
		if g.hero != 0 || g.custom {
			hasPartyGames = true
			break
		}
	}
	if p.partyHero != 0 || p.partyCustom || len(p.party) > 0 || hasPartyGames {
		cards := map[string]any{}
		for key, boxes := range p.party {
			cards[key] = testPartyBoxesOut(boxes)
		}
		entry := map[string]any{"hero": p.partyHero, "custom": p.partyCustom, "cards": cards}
		if len(p.partyGames) > 0 {
			games := map[string]any{}
			for game, g := range p.partyGames {
				games[game] = map[string]any{"hero": g.hero, "custom": g.custom}
			}
			entry["games"] = games
		}
		kept[testPartyEntry] = entry
	}
	if p.copySkip != 0 || p.copyQuiet {
		skip := []string{}
		for _, l := range copyLayerRows {
			if p.copySkip&l.layer != 0 {
				skip = append(skip, l.name)
			}
		}
		kept[copyEntry] = map[string]any{"skip": skip, "quiet": p.copyQuiet}
	}
	if len(p.recent.Maps)+len(p.recent.Mods) > 0 {
		kept[recentProfileEntry] = map[string]any{"maps": p.recent.Maps, "mods": p.recent.Mods}
	}
	b, _ := json.Marshal(kept)
	return append(b, '\n')
}

// panelStateBytes is the editor's panel state as the profile file keeps it.
func (e *MapEditor) panelStateBytes() []byte {
	p := panelProfile{sides: e.panels.state, plain: e.props.plain, windows: e.kept, partyHero: e.testPartyHero, partyCustom: e.testPartyCustom, partyGames: e.testPartyGames, party: e.testPartyKept, copySkip: e.copySkip, copyQuiet: e.copyQuiet, recent: e.recent}
	for i, w := range floatWindows {
		p.floats[i].hidden = w.row == popToolbar && e.panels.toolbarHidden
		if e.panels.floats[w.row] {
			p.floats[i].floating, p.floats[i].at = true, e.floatRect(w.row)
		}
	}
	return p.bytes()
}

// savePanels writes the panel state through the profile writer.
func (e *MapEditor) savePanels() {
	if e.panels.save == nil {
		return
	}
	if err := e.panels.save(e.panelStateBytes()); err != nil {
		e.message = err.Error()
	}
}

// panelOf is the panel popup id stands in, if it stands in one.
func (e *MapEditor) panelOf(id editorPopupID) (int, bool) {
	switch id {
	case popTree:
		return panelLeft, e.window.X > 0 && !e.panelFloats(panelLeft)
	case popReport:
		return panelBottom, e.window.X > 0
	case popList:
		return panelBottom, e.listDocked()
	}
	return 0, false
}

// listDock is how a list window stands in the restored bottom panel in place
// of its floating window.
type listDock struct {
	// now reports that what the list shows now docks; rows is how many rows it
	// has.
	now  func(e *MapEditor) bool
	rows func(e *MapEditor) int
	// titled reports that the list takes the panel's title, with note above
	// its own notes, "" for none.
	titled func(e *MapEditor) bool
	note   func(e *MapEditor) string
}

// reportDock docks the report; the script panel's arms keep their floating
// window.
var reportDock = listDock{
	now:    func(e *MapEditor) bool { return len(e.report.goals) == 0 },
	rows:   func(e *MapEditor) int { return len(e.report.rows) },
	titled: (*MapEditor).checkShown,
	note:   func(e *MapEditor) string { return e.report.note },
}

// listDock is the shown list's dock, nil for a list that keeps its window.
func (e *MapEditor) listDock() *listDock {
	if d := e.shownList().dock; d != nil && d.now(e) {
		return d
	}
	return nil
}

// listDocked reports that the shown list stands in the restored bottom panel.
func (e *MapEditor) listDocked() bool {
	return e.listDock() != nil && e.panelOpen(panelBottom)
}

// reportHintSpec is the restored bottom panel's title and help without findings.
func (e *MapEditor) reportHintSpec() (popupSpec, bool) {
	if !e.panelOpen(panelBottom) || e.listDocked() {
		return popupSpec{}, false
	}
	return e.stripSpecOf(&e.strips[stripPanels+panelBottom], e.sidePanelRect(panelBottom), "hint", "", func() popupSpec {
		s, _ := reportHintDesc().build(&popupScope{}, e.word)
		return e.inPanel(s, panelBottom)
	}), true
}

func (e *MapEditor) dockMinHeight(width int) int {
	rows := popupMinRows
	if d := e.listDock(); d != nil {
		rows = min(rows, d.rows(e))
	}
	s := popupSpec{Width: width, ListRows: rows}
	if rows > 0 {
		s.List = NewPicker(make([]PickerRow, rows))
		s.Notes = []string{""}
		for _, b := range e.listButtons() {
			s.Buttons = append(s.Buttons, b.label)
		}
	}
	s = e.dockContent(s, width)
	return max(sidePanels[panelBottom].least, layoutPopup(s, e.font, e.bodyFont()).Rect.Dy())
}

func (e *MapEditor) dockContent(s popupSpec, width int) popupSpec {
	if s.List != nil && s.List.Len() > 0 {
		n := s.List.Len()
		s.ListRows = min(s.ListRows, n)
		s.ListLeast, s.ListMost = min(popupMinRows, n), n
		s.NotesKeep = 1
	} else {
		s.List, s.ListRows = nil, 0
	}
	if d := e.listDock(); d != nil && d.titled(e) {
		s.Title = e.word(sidePanels[panelBottom].titleWord)
		var lines []string
		if note := d.note(e); note != "" {
			lines = editorTextLines(e.bodyFont(), note, e.noteTextWidth(width-2*popupPad))
		}
		e.insertNoteLines(&s, len(s.Notes)-s.NotesKeep, NoteInfo, e.word("editor.notes.report"), lines)
		s.NotesKeep += len(lines)
	}
	return s
}

// dockList is the shown list's popup s in the bottom panel, its list fitted
// to the panel's height.
func (e *MapEditor) dockList(s popupSpec) popupSpec {
	place := func(s popupSpec) popupSpec {
		s = e.dockContent(s, e.sidePanelRect(panelBottom).Dx())
		return e.inPanel(s, panelBottom)
	}
	s = place(s)
	if n := layoutPopup(s, e.font, e.bodyFont()).ListRows; n != e.panels.dockRows {
		e.panels.dockRows = n
		s = e.listViewport(e.listKeep.base)
		s = place(s)
	}
	return s
}

// panelSpecOf is the spec of the popup id that stands in a panel: the
// panel's strip while it is minimized.
func (e *MapEditor) panelSpecOf(id editorPopupID) popupSpec {
	switch id {
	case popTree:
		if s, ok := e.stripSpec(panelLeft); ok {
			return s
		}
		s, _ := e.treeSpec()
		return s
	case popReport:
		if s, ok := e.stripSpec(panelBottom); ok {
			return s
		}
		s, _ := e.reportHintSpec()
		return s
	case popList:
		s, _ := e.listSpec()
		return s
	}
	return popupSpec{}
}

// panelEdgeAt is the inner border of the restored panel popup id stands in,
// when a press at p would grab it.
func (e *MapEditor) panelEdgeAt(id editorPopupID, p image.Point) popupEdge {
	i, ok := e.panelOf(id)
	if !ok || !popupResizeEnabled || !e.panelOpen(i) {
		return 0
	}
	return layoutPopup(e.panelSpecOf(id), e.font, e.bodyFont()).edgeAt(p)
}

func panelInnerEdge(i int) popupEdge {
	switch sidePanels[i].place {
	case placeLeft:
		return edgeRight
	case placeBottom:
		return edgeTop
	}
	return 0
}

// resizePanel moves panel i's inner border by d, no narrower than the
// panel's least width, no wider than a bottom panel's greatest height, and
// no further than the map's least width, or for the bottom panel the map's
// least height, allows.
func (e *MapEditor) resizePanel(i int, d image.Point) {
	shown := e.panelsShown()
	w := shown[i]
	least := sidePanels[i].least
	var room int
	switch sidePanels[i].place {
	case placeLeft:
		w += d.X
	case placeBottom:
		w -= d.Y
	}
	if sidePanels[i].place == placeBottom {
		least = e.dockMinHeight(e.window.X - shown[panelLeft])
		top := e.chromeContentTop()
		room = e.mapBottom(top) - top - mapLeastHeight
	} else {
		room = e.window.X - e.areaLeast()
	}
	w = min(room, w)
	if m := sidePanels[i].most; m > 0 {
		w = min(m, w)
	}
	s := e.sideState(i)
	s.Width = max(least, w)
	e.setSideState(i, s)
	e.relayout()
}

// panelTitlePress takes a press on a dock title or the toolbar grip.
func (e *MapEditor) panelTitlePress(id editorPopupID, p image.Point) bool {
	if id == popToolbar {
		if !p.In(e.toolbarGrip()) {
			return false
		}
		e.drag, e.dragFrom, e.dragEdge = id, p, 0
		e.panels.pull = pullState{on: true, row: popToolbar}
		return true
	}
	i, ok := e.panelOf(id)
	if !ok {
		return false
	}
	if part, _ := layoutPopup(e.panelSpecOf(id), e.font, e.bodyFont()).hit(p); part != popupTitle {
		return false
	}
	if i == panelLeft && e.panelOpen(i) && !e.modMode() {
		e.drag, e.dragFrom, e.dragEdge = id, p, 0
		e.panels.pull = pullState{on: true, row: panelStoreRow(i)}
	}
	return true
}

// pullPanel follows the pointer's travel d of a press held on a docked side
// panel's title row or the toolbar's grip. Past pullDistance the panel
// undocks and the drag goes on as a drag of its window; the toolbar undocks
// with its drag strip under the pointer. It reports whether the pull took d.
func (e *MapEditor) pullPanel(d image.Point) bool {
	pl := &e.panels.pull
	if !pl.on {
		return false
	}
	pl.travel = pl.travel.Add(d)
	if max(pl.travel.X, -pl.travel.X, pl.travel.Y, -pl.travel.Y) < pullDistance {
		return true
	}
	travel, row := pl.travel, pl.row
	*pl = pullState{}
	if row == popToolbar {
		e.undockToolbar(e.dragFrom)
		return true
	}
	e.undockPanel(panelLeft)
	e.dragPopup(travel)
	return true
}

// undockPanel turns side panel i into a floating window at the panel's own
// rectangle: its place at the window edge then shows nothing.
func (e *MapEditor) undockPanel(i int) {
	e.floatAt(panelStoreRow(i), e.sidePanelRect(i))
	e.relayout()
}

// drawSidePanels draws the tree, the report hint and the minimized strips.
func (e *MapEditor) drawSidePanels(pic *image.RGBA, part sidePanelPart) {
	floating := part == panelsFloating
	if e.panelFloats(panelLeft) == floating {
		if s, ok := e.stripSpec(panelLeft); ok {
			e.drawWindow(pic, s)
		} else if s, ok := e.treeSpec(); ok {
			e.drawWindow(pic, s)
		}
	}
	if !floating {
		if s, ok := e.stripSpec(panelBottom); ok {
			e.drawWindow(pic, s)
		} else if s, ok := e.reportHintSpec(); ok {
			e.drawWindow(pic, s)
		}
	}
}

// sidePanelPart selects the docked or floating layer.
type sidePanelPart uint8

const (
	panelsDocked sidePanelPart = iota
	panelsFloating
)

// panelRects are the shown panels' window rectangles.
func (e *MapEditor) panelRects() []image.Rectangle {
	var out []image.Rectangle
	for i := range sidePanels {
		if r := e.sidePanelRect(i); !r.Empty() {
			out = append(out, r)
		}
	}
	return out
}

// editorCategory is one of the editor's record categories: the key its bar
// entry and its tree branch share, its word, the records list filter that
// holds its members and how the tree reads them. The bar's record entries
// and the tree's branches are this table in its order; each category's
// floating window is its palette, the records popup without its list.
type editorCategory struct {
	key, word   string
	filter      int
	members     categoryMembers
	listRecords bool
}

// categoryMembers is how the tree reads a category's members.
type categoryMembers uint8

const (
	membersRecords categoryMembers = iota // the records of the category's filter
	membersScripts                        // the scripts list's four sections
	membersGroups                         // the map's unit groups
)

var editorCategories = []editorCategory{
	{key: "scripts", word: "editor.list.scripts", filter: editorScriptsFilter, members: membersScripts},
	{key: "players", word: "editor.bar.players", filter: editorPlayersFilter},
	{key: "groups", word: "editor.bar.groups", filter: editorGroupsFilter, members: membersGroups},
	{key: "units", word: "editor.bar.units", filter: 1},
	{key: "sacks", word: "editor.bar.sacks", filter: 3},
	{key: "cellspells", word: "editor.cast.palette", filter: editorCellSpellsFilter, listRecords: true},
	{key: "structures", word: "editor.bar.structures", filter: 2},
}

// categoryByKey is the category whose key is key.
func categoryByKey(key string) (editorCategory, bool) {
	for _, c := range editorCategories {
		if c.key == key {
			return c, true
		}
	}
	return editorCategory{}, false
}

// categoryOf is the category whose records list filter is filter.
func categoryOf(filter int) (editorCategory, bool) {
	for _, c := range editorCategories {
		if c.filter == filter {
			return c, true
		}
	}
	return editorCategory{}, false
}

// paletteShown reports that the list popup shows a category's palette.
func (e *MapEditor) paletteShown() bool {
	_, ok := categoryOf(e.filter)
	return ok && e.listKind() == "records"
}

// editorTree is the left panel's tree: its list model, what each row stands
// for, the closed branches, the search text and whether it is typed into.
type editorTree struct {
	model  *Picker
	rows   []treeRow
	closed map[string]bool
	search string
	typing bool
	sync   int
	window int
	// followed is the selection the tree last opened a branch for.
	followed string
	// entry marks that followed holds a selection a category entry made
	// itself; the next Select of any record clears it.
	entry bool
	// last is the branch of the last member row chosen.
	last     string
	built    map[string][]treeMember
	builtDoc *InspectionDocument
	builtLen int
}

// treeRow is what a tree row stands for: a branch, a member (a record, a
// script variable or a group) or, with neither, a section heading.
type treeRow struct {
	branch string
	of     string
	member bool
	record int
	group  editorGroup
	// thing is a row of the Mod mode's list: a thing of the page branch, or
	// with no key the page itself.
	thing *ModThing
}

// treeMember is one member row: its text, the name and ID a search reads,
// what it stands for, and the heading of the section it lists under.
type treeMember struct {
	text, key, section string
	row                treeRow
}

// treeKey is a search key from parts in the font's bytes: decoded,
// lower-cased and kept apart, so a search matches within one part.
func (e *MapEditor) treeKey(parts ...string) string {
	for i, part := range parts {
		parts[i] = strings.ToLower(e.editorSearchText(part))
	}
	return strings.Join(parts, "\n")
}

// treeMembers are category c's member rows, in the order its records list
// listed them.
func (e *MapEditor) treeMembers(c editorCategory) []treeMember {
	var out []treeMember
	switch c.members {
	case membersRecords:
		if e.tree.builtDoc != e.doc || e.tree.builtLen != len(e.doc.Records) {
			e.tree.built, e.tree.builtDoc, e.tree.builtLen = map[string][]treeMember{}, e.doc, len(e.doc.Records)
		}
		if m, ok := e.tree.built[c.key]; ok {
			return m
		}
		for _, id := range e.recordsOf(c.filter) {
			r := e.doc.Records[id]
			out = append(out, treeMember{text: e.recordSummary(id), key: e.treeKey(fmt.Sprintf("%s #%d", r.Kind, r.Index), r.Label, r.Also), row: treeRow{of: c.key, member: true, record: id}})
		}
		e.tree.built[c.key] = out
	case membersScripts:
		headings := []string{e.word("editor.scripts.triggers"), e.word("editor.scripts.variables"), e.word("editor.scripts.conditions"), e.word("editor.scripts.actions")}
		for section, ids := range e.scriptSections() {
			if len(ids) == 0 {
				// An empty section shows its heading only, as the scripts
				// list showed it.
				out = append(out, treeMember{section: fmt.Sprintf(e.word("editor.scripts.emptyheading"), headings[section]), row: treeRow{record: -1}})
			}
			for _, id := range ids {
				text := e.scriptRowText(id, section)
				key := e.treeKey(text)
				if v, ok := e.scriptViewOf(id); ok && v.trigger != nil {
					key = e.treeKey(fmt.Sprintf(e.word("editor.trigger.title"), v.index+1), v.trigger.Name)
				}
				out = append(out, treeMember{text: text, key: key, section: headings[section], row: treeRow{of: c.key, member: true, record: id}})
			}
		}
	case membersGroups:
		for _, g := range e.groups() {
			out = append(out, treeMember{text: e.groupLabel(g), key: e.treeKey(fmt.Sprintf("%s %d", e.word("editor.group.group"), g.group)), row: treeRow{of: c.key, member: true, record: -1, group: g}})
		}
	}
	return out
}

// treeMatches are category c's member rows a search for query keeps, in the
// tree's order: those whose name or ID holds it, case aside; every row for a
// blank query. The tree and the bar's search field both search by it.
func (e *MapEditor) treeMatches(c editorCategory, query string) []treeMember {
	query = strings.ToLower(strings.TrimSpace(query))
	var out []treeMember
	for _, m := range e.treeMembers(c) {
		if query == "" || strings.Contains(m.key, query) {
			out = append(out, m)
		}
	}
	return out
}

// treeChosen reports that row stands for the editor's selection.
func (e *MapEditor) treeChosen(row treeRow) bool {
	if !row.member {
		return false
	}
	if row.group.set {
		return e.groupSel.set && e.groupSel.player == row.group.player && e.groupSel.group == row.group.group
	}
	return !e.groupSel.set && row.record == e.selected
}

// treeRows are the tree as list rows, what each stands for and the row of
// the selection, -1 for none. The branches are the record categories in the
// bar's order. A search keeps the members whose name or ID holds it, under
// their branches, open; a branch then counts its matches.
func (e *MapEditor) treeRows() ([]PickerRow, []treeRow, int) {
	return e.treeRowsOf(editorCategories, e.tree.search, e.tree.closed)
}

// treeRowsOf are the tree rows of the branches of categories cats, searched
// for query, with the branches closed holds shut. The tree shows every
// category with its own search and closed branches; the Scenario palette
// lists the Scenario branch open and unsearched.
func (e *MapEditor) treeRowsOf(cats []editorCategory, query string, closed map[string]bool) ([]PickerRow, []treeRow, int) {
	if e.doc == nil {
		return nil, nil, -1
	}
	query = strings.TrimSpace(query)
	var rows []PickerRow
	var kinds []treeRow
	sel := -1
	for _, c := range cats {
		shown := e.treeMatches(c, query)
		count := 0
		for _, m := range shown {
			if m.row.member {
				count++
			}
		}
		if query != "" && len(shown) == 0 {
			continue
		}
		open := query != "" || !closed[c.key]
		fold := FoldOpen
		if !open {
			fold = FoldClosed
		}
		rows = append(rows, PickerRow{Text: fmt.Sprintf("%s (%d)", e.word(c.word), count), Choosable: true, Heading: true, Fold: fold})
		kinds = append(kinds, treeRow{branch: c.key, record: -1})
		if !open {
			continue
		}
		section := ""
		for _, m := range shown {
			indent := 1
			if m.section != "" {
				indent = 2
				if m.section != section {
					section = m.section
					rows = append(rows, PickerRow{Text: section, Heading: true, Indent: 1})
					kinds = append(kinds, treeRow{record: -1})
				}
			}
			if !m.row.member {
				continue
			}
			if e.treeChosen(m.row) {
				sel = len(rows)
			}
			rows = append(rows, PickerRow{Text: m.text, Choosable: true, Indent: indent})
			kinds = append(kinds, m.row)
		}
	}
	return rows, kinds, sel
}

// treeFollow opens the branch that holds a selection made since the tree
// last looked, so the selection's row shows.
func (e *MapEditor) treeFollow() {
	now := e.treeSelection()
	if now == e.tree.followed || e.doc == nil {
		return
	}
	e.tree.followed = now
	for _, c := range editorCategories {
		for _, m := range e.treeMembers(c) {
			if e.treeChosen(m.row) {
				delete(e.tree.closed, c.key)
				return
			}
		}
	}
}

// treeSelection is the selection as the tree follows it.
func (e *MapEditor) treeSelection() string {
	return fmt.Sprint(e.selected, e.groupSel.set, e.groupSel.player, e.groupSel.group)
}

// selectUnfollowed selects record id as Select does, for a category entry
// or key that picks the record itself: the tree takes it as followed and
// opens no branch for it.
func (e *MapEditor) selectUnfollowed(id int) {
	e.Select(id, false)
	e.tree.followed, e.tree.entry = e.treeSelection(), true
}

// treeTyping reports that the search field takes the typed text.
func (e *MapEditor) treeTyping() bool {
	e.turnTree()
	return e.tree.typing && e.panelOn(panelLeft) && !e.prompt.open() && !e.objectTyping() && e.pathDialog.pending == nil
}

func (e *MapEditor) treeSearchSpec() popupSpec {
	s, _ := treeSearchDesc().build(&popupScope{}, e.word)
	if f := e.bodyFont(); f != nil && len(s.Rows) > 0 {
		s.LabelWidth = f.Advance(s.Rows[0].Label) + 2*popupPad
	}
	return s
}

// treeSpec is the restored left panel: the search field over the tree list.
func (e *MapEditor) treeSpec() (popupSpec, bool) {
	e.turnTree()
	s, _, ok := e.keptSpec(popTree, func() (popupSpec, []int, bool) {
		s, ok := e.treeSpecBuilt()
		return s, nil, ok
	})
	return s, ok
}

func (e *MapEditor) treeSpecBuilt() (popupSpec, bool) {
	if !e.panelOn(panelLeft) {
		return popupSpec{}, false
	}
	var rows []PickerRow
	var kinds []treeRow
	sel := -1
	if e.modMode() {
		rows, kinds, sel = e.modListTree()
	} else {
		e.treeFollow()
		rows, kinds, sel = e.treeRows()
	}
	if e.tree.model == nil {
		e.tree.model, e.tree.sync, e.tree.window = NewPicker(rows), -2, 0
	} else {
		e.tree.model.SetRows(rows)
	}
	m := e.tree.model
	e.tree.rows = kinds
	s := e.treeSearchSpec()
	search := &s.Rows[0]
	search.Value = e.tree.search
	if e.treeTyping() {
		search.Focus = true
		search.Edit = e.inputView(editorTextSpan{0, len([]rune(e.tree.search))}, false)
	}
	s.List, s.ListRows, s.Acts.List = m, 1, func(n int, double bool) { e.treeChoose(n, double) }
	if e.modMode() {
		s.Title = fmt.Sprintf(e.word("editor.modlist.title"), e.homeMod())
		e.modListButtons(&s)
	}
	s = e.inPanel(s, panelLeft)
	if n := layoutPopup(s, e.font, e.bodyFont()).ListRows; n != e.tree.window {
		e.tree.window = n
		m.SetRowLimit(n).SetWindow(n)
	}
	if sel != e.tree.sync {
		e.tree.sync = sel
		if sel >= 0 {
			m.Select(sel)
		}
	}
	s.ListRows = e.tree.window
	return s, true
}

// treeRowsNow are what the tree's rows stand for as it shows now; none while
// the left panel is minimized.
func (e *MapEditor) treeRowsNow() []treeRow {
	if _, ok := e.treeSpec(); !ok {
		return nil
	}
	return e.tree.rows
}

// controlTreeRowRect is the window rectangle of tree row n, the tree scrolled to
// show it: a headless driver presses it.
func (e *MapEditor) controlTreeRowRect(n int) (image.Rectangle, bool) {
	s, ok := e.treeSpec()
	if !ok || n < 0 || n >= s.List.Len() {
		return image.Rectangle{}, false
	}
	if top, count := s.List.Visible(); n < top {
		s.List.Scroll(n - top)
	} else if n >= top+count {
		s.List.Scroll(n - top - count + 1)
	}
	top, _ := s.List.Visible()
	return layoutPopup(s, e.font, e.bodyFont()).List.Row(n - top), true
}

// TreeMemberRow is the tree row of member n of category key's branch, -1
// when it does not show.
func (e *MapEditor) TreeMemberRow(key string, n int) int {
	for row, r := range e.treeRowsNow() {
		if r.member && r.of == key {
			if n == 0 {
				return row
			}
			n--
		}
	}
	return -1
}

// TreeBranchRow is the tree row of category key's branch, -1 when it does
// not show.
func (e *MapEditor) TreeBranchRow(key string) int {
	for row, r := range e.treeRowsNow() {
		if r.branch == key {
			return row
		}
	}
	return -1
}

// TreeLines are the tree's rows as text, indented two spaces a step, in the
// font's bytes, for a headless driver.
func (e *MapEditor) TreeLines() []string {
	s, ok := e.treeSpec()
	if !ok {
		return nil
	}
	return rowLines(s.List.Rows())
}

// ListLines are the list popup's rows as text, as TreeLines writes the
// tree's, for a headless driver; none while the popup shows no list.
func (e *MapEditor) ListLines() []string {
	s, ok := e.listSpec()
	if !ok || s.List == nil {
		return nil
	}
	return rowLines(s.List.Rows())
}

// rowLines are list rows as text, indented two spaces a step, a branch with
// its fold mark.
func rowLines(rows []PickerRow) []string {
	var out []string
	for _, r := range rows {
		mark := ""
		if r.Fold != FoldNone {
			mark = rowFoldMarks[r.Fold] + " "
		}
		out = append(out, strings.Repeat("  ", r.Indent)+mark+r.Text)
	}
	return out
}

// controlGroupDeleteRect is the window rectangle of the chosen group's Delete group
// button.
func (e *MapEditor) controlGroupDeleteRect() (image.Rectangle, bool) {
	s, _, ok := e.objectSpec()
	if !ok || !e.groupSel.set || e.selected >= 0 {
		return image.Rectangle{}, false
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	if len(l.Buttons) == 0 {
		return image.Rectangle{}, false
	}
	return l.Buttons[0], true
}

// treeChoose is a press on tree row n. A branch opens or closes and shows
// its palette, as its bar entry does. A member is chosen as the records
// list's row chose it (chooseListed, or chooseGroup for a group), and a
// member of another branch than the last one chosen shows its branch's
// palette.
func (e *MapEditor) treeChoose(n int, double bool) {
	if e.modMode() {
		e.modListChoose(n, double)
		return
	}
	if n < 0 || n >= len(e.tree.rows) || e.doc == nil {
		return
	}
	r := e.tree.rows[n]
	if r.branch == "" && !r.member {
		return
	}
	e.tree.model.Select(n)
	switch {
	case r.branch != "":
		if strings.TrimSpace(e.tree.search) == "" {
			if e.tree.closed == nil {
				e.tree.closed = map[string]bool{}
			}
			e.tree.closed[r.branch] = !e.tree.closed[r.branch]
		}
		if c, ok := categoryByKey(r.branch); ok {
			e.openPalette(c)
			if c.filter == editorScriptsFilter {
				e.chooseFirstOf(c.filter)
			}
		}
		return
	}
	e.memberChoose(r)
}

// memberChoose is the choice of member row r, the tree's or the Scenario
// palette's.
func (e *MapEditor) memberChoose(r treeRow) {
	if c, ok := categoryByKey(r.of); ok && r.of != e.tree.last {
		if shown, ok := categoryOf(e.filter); !e.paletteShown() || !ok || shown.key != c.key {
			e.openPalette(c)
		}
	}
	e.tree.last = r.of
	if r.group.set {
		e.chooseGroup(r.group, true)
		return
	}
	e.chooseListed(r.record)
}

// treeSearchBox is the search field's box, empty while the panel is
// minimized.
func (e *MapEditor) treeSearchBox() image.Rectangle {
	s, ok := e.treeSpec()
	if !ok {
		return image.Rectangle{}
	}
	for _, rr := range layoutPopup(s, e.font, e.bodyFont()).Rows {
		if rr.Index == 0 {
			return rr.Control
		}
	}
	return image.Rectangle{}
}

// treeInputAt is the search field's text view under p: a press there makes
// the field take the typed text; while it does, a drag keeps it. A floating
// window over the field takes the press instead.
func (e *MapEditor) treeInputAt(p image.Point, press bool) (*editorTextView, image.Rectangle, bool) {
	box := e.treeSearchBox()
	if box.Empty() {
		return nil, image.Rectangle{}, false
	}
	if press {
		if !p.In(box) || e.chromeHit(p) != popTree {
			return nil, image.Rectangle{}, false
		}
		e.endFieldTyping()
		e.tree.typing = true
	} else if !e.treeTyping() {
		return nil, image.Rectangle{}, false
	}
	v := e.inputView(editorTextSpan{0, len([]rune(e.tree.search))}, false)
	return v, box, v != nil
}

// dragsFloatingPanel reports that the drag in progress holds a floating side
// panel's or the toolbar's window.
func (e *MapEditor) dragsFloatingPanel() bool {
	switch e.drag {
	case popTree:
		return e.panelFloats(panelLeft)
	case popToolbar:
		return e.toolbarFloats()
	}
	return false
}
