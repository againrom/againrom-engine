package ui

import (
	"fmt"
	"image"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/namefold"
	"againrom/pkg/render/menu"
)

// HeadlessStep uses Update's dispatch and the shared headless clock, with no
// window creation or physical input sampling.
func (a *App) HeadlessStep() error {
	if a == nil || a.flow == nil {
		return fmt.Errorf("headless step: nil application")
	}
	if a.step(a.headlessIdleInput(), a.headlessAt()) {
		return fmt.Errorf("headless step: application requested exit")
	}
	return nil
}

func (a *App) headlessGameOptionsFrame() (*image.RGBA, error) {
	if a == nil || a.flow == nil || a.flow.screen != ScreenGameMenu || a.flow.menuPage != gameMenuGameOptionsPage || a.flow.gameOptions.draft == nil {
		return nil, fmt.Errorf("headless game options: page is not open")
	}
	return a.settingsPicture(gameOptionsPage(a.flow)), nil
}

// A headless input carries no player layout: scenarios, recorded and replayed
// runs read the game's own mission key table.
//
// An idle frame or key edge does not move the mouse to the window origin.
// Keep the viewer's last observed window position, or remain outside before
// any pointer was observed. Explicit pointer (0,0) remains a real edge input.
func (a *App) headlessIdleInput() appInput {
	x, y := -1, -1
	if a.hasHeadlessPointer {
		x, y = a.headlessPointer.X, a.headlessPointer.Y
	} else if v := a.flow.viewer; v != nil && v.hasWinCursor {
		x, y = v.winCursorX, v.winCursorY
	}
	return appInput{CursorX: x, CursorY: y, Viewer: Input{CursorX: x, CursorY: y}, Unfocused: a.headlessUnfocused,
		questCard: a.activeQuestCard()}
}

// HeadlessFocus drives Update's focus gate without moving the pointer.
func (a *App) HeadlessFocus(focused bool) error {
	if a == nil || a.flow == nil {
		return fmt.Errorf("headless focus: nil application")
	}
	a.headlessUnfocused = !focused
	in := a.headlessIdleInput()
	if a.step(in, a.headlessAt()) {
		return fmt.Errorf("headless focus requested exit")
	}
	return nil
}

// HeadlessCursor is where the next Draw puts the front-end's own cursor
// picture, from the position the latest step was given. It answers false where
// Draw places none: on the map screen, whose pointer the viewer places, and
// under a cutscene.
func (a *App) HeadlessCursor() (CursorPlacement, bool) {
	if a == nil || a.flow == nil || a.cutscene != nil || a.flow.mapShowing() {
		return CursorPlacement{}, false
	}
	return a.cursorPlacement()
}

// HeadlessMapCursor is the slot name the cursor manager holds after the latest
// step on the mission map.
func (a *App) HeadlessMapCursor() (string, bool) {
	if a == nil || a.flow == nil || a.cutscene != nil || !a.flow.mapShowing() {
		return "", false
	}
	return a.flow.cursor.CurrentName(), true
}

// HeadlessKey dispatches one key edge through App.step.  The names are part of
// the scenario vocabulary rather than a second set of game commands. enter and
// numpad-enter are read through the Enter binding a windowed tick asks. A
// mission key is named by its row of the mission key table, with ctrl- or
// shift- for a held modifier; an action name presses the action itself.
func (a *App) HeadlessKey(name string) error {
	if a == nil || a.flow == nil {
		return fmt.Errorf("headless key: nil application")
	}
	in, ok := a.headlessKeyInput(name)
	if !ok {
		return fmt.Errorf("headless key: unknown key %q; accepted keys: %s, mission binding names with ctrl- or shift-, and alt- followed by a letter a to z",
			name, strings.Join(headlessKeyNames, ", "))
	}
	if a.step(in, a.headlessAt()) {
		return fmt.Errorf("headless key %q requested application exit", name)
	}
	return nil
}

// headlessKeyInput is the tick a named key gives: its chord goes through the
// reader a windowed tick uses, and an action's name sets what the action's key
// row sets.
func (a *App) headlessKeyInput(name string) (appInput, bool) {
	in := a.headlessIdleInput()
	in.AnyKey = true
	chord := strings.ToLower(strings.TrimSpace(name))
	if action, ok := headlessKeyActions[chord]; ok {
		in.act(missionKeyBinding{action: action})
		return in, true
	}
	// The second game's patrol has no key and the first game has no row for it.
	if chord == "patrol" {
		in.Patrol = true
		return in, true
	}
	if other, ok := headlessKeyAliases[chord]; ok {
		chord = other
	}
	chord, in.Viewer.Ctrl = strings.CutPrefix(chord, "ctrl-")
	chord, in.Viewer.Shift = strings.CutPrefix(chord, "shift-")
	chord, in.Viewer.Alt = strings.CutPrefix(chord, "alt-")
	keys := a.activeMissionKeys()
	pressed, ok := namedMissionKey(keys, chord)
	if key, fixed := headlessKeyCodes[chord]; fixed {
		pressed, ok = onlyKey(key), true
	} else if in.Viewer.Alt && len(chord) == 1 && chord[0] >= 'a' && chord[0] <= 'z' {
		pressed, ok = onlyKey(altLetterKeys[chord[0]-'a']), true
	}
	if ok {
		in.readKeys(keys, pressed, pressed)
	}
	return in, ok
}

// headlessArrows set the level a held arrow key gives the map's view.
var headlessArrows = map[string]func(*Input){
	"up": func(in *Input) { in.PanUp = true }, "down": func(in *Input) { in.PanDown = true },
	"left": func(in *Input) { in.PanLeft = true }, "right": func(in *Input) { in.PanRight = true },
}

// HeadlessHold is HeadlessKey with an arrow key down for ticks ticks, so it
// also moves the map's view; the first tick is the key's edge. Another key
// is pressed for one tick only.
func (a *App) HeadlessHold(name string, ticks int) error {
	var pan func(*Input)
	for arrow, hold := range headlessArrows {
		if headlessSame(name, arrow) {
			pan = hold
		}
	}
	if pan == nil && ticks > 1 {
		return fmt.Errorf("headless key %q: only an arrow key is held; accepted keys: up, down, left, right", name)
	}
	if pan == nil || a == nil || a.flow == nil {
		return a.HeadlessKey(name)
	}
	in, _ := a.headlessKeyInput(name)
	for range max(ticks, 1) {
		pan(&in.Viewer)
		if a.step(in, a.headlessAt()) {
			return fmt.Errorf("headless key %q requested application exit", name)
		}
		in = a.headlessIdleInput()
	}
	return nil
}

// headlessKeyCodes are the keys a chord names outside the mission key table.
var headlessKeyCodes = map[string]ebiten.Key{
	"enter": ebiten.KeyEnter, "numpad-enter": ebiten.KeyNumpadEnter, "escape": ebiten.KeyEscape,
	"up": ebiten.KeyArrowUp, "down": ebiten.KeyArrowDown, "left": ebiten.KeyArrowLeft, "right": ebiten.KeyArrowRight,
	"pageup": ebiten.KeyPageUp, "pagedown": ebiten.KeyPageDown, "tab": ebiten.KeyTab,
	"backspace": ebiten.KeyBackspace, "delete": ebiten.KeyDelete, "home": ebiten.KeyHome, "end": ebiten.KeyEnd,
	"l": ebiten.KeyL,
}

// headlessKeyAliases are the second names of a chord.
var headlessKeyAliases = map[string]string{"esc": "escape", "load": "l", "autocast": "ctrl-a", "`": "backquote"}

// headlessKeyActions are the names that ask for an action, not a key.
var headlessKeyActions = map[string]missionKeyAction{
	"help": missionKeyHelp, "cast": missionKeyCast, "attack": missionKeyAttack, "retreat": missionKeyRetreat,
	"defend": missionKeyDefend, "grab": missionKeyGrab, "select-all": missionKeySelectAll,
	"weapon-swap": missionKeyWeaponSwap, "zoom-reset": missionKeyZoomReset, "speed-reset": missionKeySpeedReset,
	"book": missionKeyBook, "inventory": missionKeyInventory, "doll": missionKeyDoll,
	"fps": missionKeyFPS, "readout": missionKeyReadout,
}

// headlessKeyNames are the listed names HeadlessKey accepts; the names of
// the mission key table's rows and alt- followed by one letter, a to z, are
// accepted besides.
var headlessKeyNames = []string{
	"enter", "numpad-enter", "escape", "esc", "load", "l", "readout", "fps", "alt-enter", "alt-backspace",
	"alt-f12", "ctrl-numpad-plus", "ctrl-numpad-minus", "ctrl-n", "ctrl-o", "ctrl-u", "ctrl-h", "ctrl-l",
	"ctrl-f", "ctrl-w", "help", "cast", "pageup", "pagedown", "up", "down", "left", "right", "shift-left",
	"shift-right", "shift-home", "shift-end", "attack", "retreat", "defend", "patrol", "grab", "select-all",
	"tab", "shift-tab", "backspace", "delete", "home", "end", "ctrl-a", "autocast", "weapon-swap",
	"zoom-reset", "speed-reset", "book", "inventory", "`", "doll",
}

// HeadlessSelection reports the map controller's current selection without
// changing it. Key and pointer gestures remain the only selection producers.
func (a *App) HeadlessSelection() []uint32 {
	if a == nil || a.flow == nil || a.flow.viewer == nil {
		return nil
	}
	return append([]uint32(nil), a.flow.viewer.sel...)
}

// HeadlessRows reports the rows the current production list controller owns.
// The returned slice is a copy so a scenario can never mutate the controller.
func (a *App) HeadlessRows() []PickerRow {
	if a == nil || a.flow == nil {
		return nil
	}
	if rows := screenHandlers[a.flow.screen].Rows; rows != nil {
		return rows(a)
	}
	p := a.headlessList()
	if p == nil {
		return nil
	}
	return append([]PickerRow(nil), p.Rows()...)
}

// HeadlessListSelection is the selected row of the visible screen's list,
// or -1 when the screen shows no list or the list is empty.
func (a *App) HeadlessListSelection() int {
	if a == nil || a.flow == nil {
		return -1
	}
	if p := a.headlessList(); p != nil {
		return p.Selection()
	}
	return -1
}

// headlessList is the visible screen's list, or nil.
func (a *App) headlessList() *Picker {
	if list := screenHandlers[a.flow.screen].List; list != nil {
		return list(a.flow)
	}
	return nil
}

// HeadlessGameplayScreen reports the map or town behind a game/load menu. It
// is used only to choose the production state source for a snapshot; Screen()
// remains the visible screen reported to the scenario.
func (a *App) HeadlessGameplayScreen() Screen {
	if a == nil || a.flow == nil {
		return ScreenMenu
	}
	return a.gameplayScreen()
}

func (a *App) HeadlessTownScreen() TownScreen {
	if a.HeadlessGameplayScreen() != ScreenTown {
		return nil
	}
	return a.flow.town
}

// HeadlessMessage returns the production screen's current refusal/status line.
func (a *App) HeadlessMessage() string {
	if a == nil || a.flow == nil {
		return ""
	}
	if a.flow.msg == "" && a.flow.screen == ScreenLoad && a.flow.loadUI.mismatch != nil {
		return a.flow.loadUI.refusal
	}
	return a.flow.msg
}

// HeadlessLoadRefusal is the log text of the last load, empty for one that
// opened.
func (a *App) HeadlessLoadRefusal() string { return a.flow.loadUI.refusal }

// HeadlessMessageText is HeadlessMessage in UTF-8.
func (a *App) HeadlessMessageText() string {
	return a.HeadlessText(a.HeadlessMessage())
}

// headlessFrame returns the current CPU composition: the CPU steps of
// townLayers. A native mission menu returns its placed layer with a note naming the absent
// mission backdrop; headlessScreen composes the whole mission frame.
// Other screens that cannot compose on the CPU return an error and no image.
// This method reads no ebiten-owned image.
func (a *App) headlessFrame(scaled bool) (pix *image.RGBA, note string, err error) {
	if a == nil || a.flow == nil {
		return nil, "", fmt.Errorf("headless frame: nil application")
	}
	if scaled {
		return a.headlessWindowFrame()
	}
	if pix := a.cutsceneOverlay(); pix != nil {
		a.finishCutscenePresentation()
		return pix, "", nil
	}
	placed := a.flow.menuPlacement().transform.placedPanel(a)
	if placed != nil {
		return placed, "mission menu layer only; mission backdrop is absent", nil
	}
	if a.flow.mapShowing() {
		return nil, "", fmt.Errorf("headless frame: %s screen draws through Viewer.Draw directly onto the ebiten canvas, no CPU composite", a.Screen())
	}
	f := &townCPUPass{}
	if err := composeLayerSet(townLayers, a, f); err != nil {
		return nil, "", err
	}
	return f.wide, f.note, nil
}

func (a *App) headlessNoticeFrame() (*image.RGBA, error) {
	if a == nil || a.flow == nil || a.cutscene != nil || a.flow.viewer == nil {
		return nil, fmt.Errorf("headless notice: no visible map notice")
	}
	pic, _, _, visible := a.flow.viewer.noticePresent()
	if !visible {
		return nil, fmt.Errorf("headless notice: no visible map notice")
	}
	return pic, nil
}

// headlessCharacterPane composes the MISSION screen's character pane on its
// own, and reports which of its two presentation modes it is in.
//
// It shows the widget and its six corner controls alone; the whole screen is
// HeadlessPartScreen's.
//
// It composes through panelPresent and selects nothing of its own. A viewer
// that is not on the mission screen, or that has no font, answers false.
func (a *App) headlessCharacterPane() (pix *image.RGBA, statistics bool, err error) {
	if a == nil || a.flow == nil || a.flow.viewer == nil {
		return nil, false, fmt.Errorf("headless character pane: nil application")
	}
	if !a.flow.mapShowing() {
		return nil, false, fmt.Errorf("headless character pane: %s screen has no mission character pane", a.Screen())
	}
	v := a.flow.viewer
	pic, _, ok := v.panelPresent()
	if !ok {
		return nil, false, fmt.Errorf("headless character pane: the viewer composed none (no card font, or no slot at %dx%d)", v.frameW, v.frameH)
	}
	return pic, v.characterPaneStatistics(), nil
}

// headlessInventoryPack returns the same CPU pack composite used by Draw.
// It neither issues input nor changes the selected inventory subject.
func (a *App) headlessInventoryPack() (*image.RGBA, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return nil, err
	}
	pic, _, ok := v.packBarPresent()
	if !ok || pic == nil {
		return nil, fmt.Errorf("headless inventory pack: no pack is showing")
	}
	return pic, nil
}

// headlessBottomHUD joins the same book and inventory layers uploaded by
// Viewer.Draw. It preserves their native origins and crops to the map band;
// with both bars hidden the band is empty and the picture has no rows.
func (a *App) headlessBottomHUD() (*image.RGBA, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return nil, err
	}
	book, bookAt, bookOK := v.spellbookPresent()
	pack, packAt, packOK := v.packBarPresent()
	y := v.frameH
	if bookOK {
		y = min(y, bookAt.Y)
	}
	if packOK {
		y = min(y, packAt.Y)
	}
	pic := image.NewRGBA(image.Rect(0, 0, v.frameW-sidebarWidth, v.frameH-y))
	if bookOK {
		drawPicture(pic, book, image.Pt(bookAt.X, bookAt.Y-y), pic.Bounds(), pictureOver)
	}
	if packOK {
		drawPicture(pic, pack, image.Pt(packAt.X, packAt.Y-y), pic.Bounds(), pictureOver)
	}
	return pic, nil
}

// headlessMinimap returns the exact framed minimap uploaded by Viewer.Draw.
func (a *App) headlessMinimap() (*image.RGBA, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return nil, err
	}
	pic, _, ok := v.minimapPresent()
	if !ok {
		return nil, fmt.Errorf("minimap has no drawable map")
	}
	return pic, nil
}

// headlessMinimapComposed returns the framed minimap composed from the state
// now, where the minimap part returns the picture the repaint gate still shows.
func (a *App) headlessMinimapComposed() (*image.RGBA, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return nil, err
	}
	g, ok := v.minimapGeometry()
	if !ok {
		return nil, fmt.Errorf("minimap has no drawable map")
	}
	pic, _, ok := v.minimapCompose(g)
	if !ok {
		return nil, fmt.Errorf("minimap has no drawable map")
	}
	return pic, nil
}

// HeadlessMinimapMarkAt reports which mark colours the framed minimap holds
// on the pixels a mark on cell (col, row) fills: local is the local
// participant's colour, other every other owner's. It composes the picture the
// next repaint draws, so every mark rule and anything painted over the cell
// afterwards counts.
func (a *App) HeadlessMinimapMarkAt(col, row int) (local, other bool, err error) {
	v, err := a.headlessViewer()
	if err != nil {
		return false, false, err
	}
	g, geomOK := v.minimapGeometry()
	if !geomOK {
		return false, false, fmt.Errorf("headless minimap mark: minimap has no drawable map")
	}
	pic, at, ok := v.minimapCompose(g)
	if !ok {
		return false, false, fmt.Errorf("headless minimap mark: minimap has no drawable map")
	}
	r := minimapMarkRect(minimapMark{Cell: image.Pt(col, row).Sub(g.Origin)}, g.Cols, g.Rows, g.Num, g.Den, image.Rectangle{Max: g.Content.Size()})
	if r.Empty() {
		return false, false, fmt.Errorf("headless minimap mark: cell (%d,%d) has no mark pixel", col, row)
	}
	r = r.Add(g.Content.Min.Sub(at))
	localColour, others := v.minimapMarkColours()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := pic.RGBAAt(x, y)
			switch {
			case c == localColour:
				local = true
			case others[c]:
				other = true
			}
		}
	}
	return local, other, nil
}

// HeadlessMinimapLootAt reports whether the framed minimap the next repaint
// draws holds the loot colour on the pixels a mark on cell (col, row)
// fills. It reads the composed picture, so the fog test, the option and any
// unit painted over the cell all count.
func (a *App) HeadlessMinimapLootAt(col, row int) (bool, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return false, err
	}
	g, geomOK := v.minimapGeometry()
	if !geomOK {
		return false, fmt.Errorf("headless minimap loot: minimap has no drawable map")
	}
	pic, at, ok := v.minimapCompose(g)
	if !ok {
		return false, fmt.Errorf("headless minimap loot: minimap has no drawable map")
	}
	r := minimapMarkRect(minimapMark{Cell: image.Pt(col, row).Sub(g.Origin)}, g.Cols, g.Rows, g.Num, g.Den, image.Rectangle{Max: g.Content.Size()})
	if r.Empty() {
		return false, fmt.Errorf("headless minimap loot: cell (%d,%d) has no mark pixel", col, row)
	}
	r = r.Add(g.Content.Min.Sub(at))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if pic.RGBAAt(x, y) == minimapLootColor {
				return true, nil
			}
		}
	}
	return false, nil
}

// headlessMinimapCells returns the framed minimap the next repaint draws and
// the pixels of it that the cells in r cover, so a test reads a mark's colour
// and extent from the picture itself.
func (a *App) headlessMinimapCells(r image.Rectangle) (*image.RGBA, image.Rectangle, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return nil, image.Rectangle{}, err
	}
	g, geomOK := v.minimapGeometry()
	if !geomOK {
		return nil, image.Rectangle{}, fmt.Errorf("headless minimap cells: minimap has no drawable map")
	}
	pic, at, ok := v.minimapCompose(g)
	if !ok {
		return nil, image.Rectangle{}, fmt.Errorf("headless minimap cells: minimap has no drawable map")
	}
	m := minimapMark{Cell: r.Min.Sub(g.Origin), Size: r.Size()}
	px := minimapMarkRect(m, g.Cols, g.Rows, g.Num, g.Den, image.Rectangle{Max: g.Content.Size()})
	if px.Empty() {
		return nil, image.Rectangle{}, fmt.Errorf("headless minimap cells: %v has no pixel", r)
	}
	return pic, px.Add(g.Content.Min.Sub(at)), nil
}

// headlessStructureReadout is widget 8's readout as this frame draws it: the
// composed picture, the frame pixel its top-left corner stands on and the
// three lines, or an error for a frame with no readout.
func (a *App) headlessStructureReadout() (pix *image.RGBA, at image.Point, lines [3]string, err error) {
	if a == nil || a.flow == nil || a.flow.viewer == nil {
		return nil, image.Point{}, lines, fmt.Errorf("headless structure readout: nil application")
	}
	if !a.flow.mapShowing() {
		return nil, image.Point{}, lines, fmt.Errorf("headless structure readout: %s screen has no mission column", a.Screen())
	}
	v := a.flow.viewer
	pic, at, ok := v.structureReadoutPresent()
	if !ok {
		return nil, image.Point{}, lines, fmt.Errorf("headless structure readout: no readout is drawn (no card font, no room, or no hovered or selected structure)")
	}
	return pic, at, v.structHUD.key.lines, nil
}

// headlessMissionCursor returns the cursor picture and position used by Viewer.Draw.
func (a *App) headlessMissionCursor() (*image.RGBA, image.Point, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return nil, image.Point{}, err
	}
	pic, at, ok := v.mapCursorPresent()
	if !ok {
		return nil, image.Point{}, fmt.Errorf("headless mission cursor: no cursor is drawn")
	}
	return pic, at, nil
}

// HeadlessSelectedStructure is the structure a plain click selected, if any.
func (a *App) HeadlessSelectedStructure() (InspectionSubject, bool) {
	if a == nil || a.flow == nil || a.flow.viewer == nil {
		return InspectionSubject{}, false
	}
	return a.flow.viewer.selectedStructure()
}

// HeadlessMissionColumnLayers records the actual column blits of one offscreen
// Draw. Like Draw, it must run on the application's drawing goroutine.
func (a *App) HeadlessMissionColumnLayers() ([]string, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return nil, err
	}
	var layers []string
	previous := blitColumnLayer
	blitColumnLayer = func(_ *ebiten.Image, _ *ebiten.Image, _ *ebiten.DrawImageOptions, layer string) {
		layers = append(layers, layer)
	}
	defer func() { blitColumnLayer = previous }()
	screen := ebiten.NewImage(v.frameW, v.frameH)
	defer screen.Dispose()
	v.Draw(screen)
	return layers, nil
}

func (a *App) headlessMissionCard() (pix *image.RGBA, err error) {
	if a == nil || a.flow == nil || a.flow.viewer == nil {
		return nil, fmt.Errorf("headless mission card: nil application")
	}
	if !a.flow.mapShowing() {
		return nil, fmt.Errorf("headless mission card: %s screen has no mission column", a.Screen())
	}
	v := a.flow.viewer
	pic, _, ok := v.missionCardPresent()
	if !ok {
		if v.characterPaneStatistics() {
			return nil, fmt.Errorf("headless mission card: the pane itself is showing the card, so the fourth box composes none")
		}
		return nil, fmt.Errorf("headless mission card: the viewer composed none (no card font, no subject, or no slot at %dx%d)", v.frameW, v.frameH)
	}
	return pic, nil
}

// headlessDrawnMissionCard is the lower card box exactly as Draw composes it
// this frame, with the box's frame position: the rows stay off while a
// structure readout is drawn over it.
func (a *App) headlessDrawnMissionCard() (*image.RGBA, image.Point, error) {
	if a == nil || a.flow == nil || a.flow.viewer == nil || !a.flow.mapShowing() {
		return nil, image.Point{}, fmt.Errorf("headless drawn mission card: no mission column")
	}
	v := a.flow.viewer
	pic, at, ok := v.missionCardDrawn()
	if !ok {
		return nil, image.Point{}, fmt.Errorf("headless drawn mission card: the viewer draws none")
	}
	return pic, at, nil
}

// headlessMenuActions are the harness names of the menu's row actions; an
// option's row answers to the option's own name.
var headlessMenuActions = map[string]gameMenuAction{
	"save": gameMenuSave, "load": gameMenuLoad, "return": gameMenuReturn, "page-return": gameMenuPageReturn,
	"disconnect": gameMenuDisconnect, "disconnect-confirm": gameMenuDisconnectConfirm, "disconnect-back": gameMenuDisconnectBack,
	"diplomacy": gameMenuDiplomacy, "objectives": gameMenuQuestObjectives, "round-list": gameMenuShowRoundList, "end": gameMenuEndQuest, "abort": gameMenuAbortGame,
	"confirm-end": gameMenuConfirmEndQuest, "confirm-abort": gameMenuExitMain, "victory": gameMenuVictory,
	"exit-main": gameMenuExitMain, "exit-windows": gameMenuExitWindows,
	"keys": gameMenuKeys, "key-list": gameMenuKeyList, "key-defaults": gameMenuKeyDefaults,
	"game-options": gameMenuGameOptions, "options-cancel": gameMenuOptionsCancel, "toggle-tips": gameMenuToggleTips,
	"timed-autosave": gameMenuTimedAutosave, "autosave-minutes": gameMenuAutosaveMinutes,
	"speed-down": gameMenuSpeedDown, "speed-up": gameMenuSpeedUp, "tooltip-delay": gameMenuTooltipDelay,
	"sound-options": gameMenuSoundOptions, "toggle-sound": gameMenuToggleSound, "acknowledgments": gameMenuAcknowledgments,
	"music-tracks": gameMenuMusicTracks, "music-random": gameMenuMusicRandom, "music-play": gameMenuMusicPlay, "music-stop": gameMenuMusicStop,
	"volume-down": gameMenuVolumeDown, "volume-up": gameMenuVolumeUp, "test-sound": gameMenuTestSound,
}

// HeadlessGameMenuAction chooses a menu action by the production row's
// action, not its displayed label: the vocabulary is stable across installs,
// while the root labels come from the install's localized dialogs.txt.
// Selection and activation travel through the arrow and Enter dispatch of a
// windowed session. It ends a pair of clicks, as a click on the row does.
func (a *App) HeadlessGameMenuAction(name string) error {
	if a == nil || a.flow == nil {
		return fmt.Errorf("headless game-menu action: nil application")
	}
	a.clicks.cancelPair()
	if strings.EqualFold(strings.TrimSpace(name), "return") && a.flow.menuList == nil &&
		(a.flow.screen == ScreenMap || a.flow.screen == ScreenTown) {
		return nil // a window of the menu closed the menu with it
	}
	if a.flow.screen != ScreenGameMenu || a.flow.menuList == nil {
		return fmt.Errorf("headless game-menu action %q: screen %s has no game menu", name, a.flow.screen)
	}
	want, ok := headlessMenuActions[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		o, ok := gameOptionNamed(name)
		if !ok {
			return fmt.Errorf("headless game-menu action: unknown action %q", name)
		}
		want = optionAction(o)
	}
	for i, row := range a.flow.menuRows() {
		if row.Action != want {
			continue
		}
		if !row.Enabled {
			return fmt.Errorf("headless game-menu action %q: row %d is not choosable", name, i)
		}
		return a.headlessChooseRow(a.flow.menuList, i)
	}
	return fmt.Errorf("headless game-menu action %q: screen %s has no such action", name, a.flow.screen)
}

// HeadlessWaitKey puts the open Keys page's row of action to wait for its key,
// as a player does: the row, then Enter.
func (a *App) HeadlessWaitKey(action string) error {
	if a == nil || a.flow == nil || a.flow.screen != ScreenGameMenu || a.flow.menuPage != gameMenuKeysPage {
		return fmt.Errorf("headless wait key: the Keys page is not open")
	}
	row := slices.IndexFunc(listedMissionKeys(a.missionKeys), func(s missionKeySlot) bool { return s.name() == action })
	if row < 0 {
		return fmt.Errorf("headless wait key: no action %q", action)
	}
	a.keysList().Select(row)
	return a.HeadlessGameMenuAction("key-list")
}

// HeadlessRebindKey binds action to chord on the open Keys page as a player
// does: the action's row, Enter, then the chord's key edge.
func (a *App) HeadlessRebindKey(action, chord string) error {
	c, err := ParseMissionKeyChord(chord)
	if err != nil {
		return err
	}
	if err := a.HeadlessWaitKey(action); err != nil {
		return err
	}
	in := a.headlessIdleInput()
	in.AnyKey, in.Keys = true, []ebiten.Key{c.Key}
	in.Viewer.Ctrl, in.Viewer.Shift, in.Viewer.Alt = c.Ctrl, c.Shift, c.Alt
	if a.step(in, a.headlessAt()) {
		return fmt.Errorf("headless rebind requested application exit")
	}
	if a.player.capture != "" {
		return fmt.Errorf("headless rebind %s %s: %s", action, chord, a.HeadlessMessageText())
	}
	return nil
}

// HeadlessNativePoint maps a control point through the active presentation.
func (a *App) HeadlessNativePoint(p image.Point) (int, int, bool) {
	return a.nativeFrameToWindow(p)
}

// HeadlessActivate selects exactly one current row by its displayed text and
// sends Enter through App.step.  Dialogue and notice activation also use the
// same Enter arm a player uses.  Missing or ambiguous text is an error.
func (a *App) HeadlessActivate(target string) error {
	if a == nil || a.flow == nil {
		return fmt.Errorf("headless activate: nil application")
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return fmt.Errorf("headless activate: empty target")
	}
	if activate := screenHandlers[a.flow.screen].Activate; activate != nil {
		return activate(a, target)
	}
	return a.headlessListRow(target)
}

// A dialogue owns the town until it closes.
func (a *App) headlessActivateTown(target string) error {
	if _, dialogue := townDialogue(a.flow.town); dialogue {
		if !strings.EqualFold(target, "dialogue") && !strings.EqualFold(target, "notice") {
			return fmt.Errorf("headless activate %q: town dialogue is the only active control", target)
		}
		return a.HeadlessKey("enter")
	}
	if world, onMap := townWorldMapScreen(a.flow.town); onMap {
		return a.headlessActivateWorldMap(world, target)
	}
	if name, ok := strings.CutPrefix(target, "mod:"); ok {
		if _, place := a.townModGroup(); place == "town" {
			for _, i := range a.flow.placeEntries(place) {
				s := a.flow.modUI.screens[i]
				if s.Mod+"/"+s.Key == name {
					a.flow.openModGroup(i, ScreenTown, 0, place)
					return nil
				}
			}
		}
		return fmt.Errorf("headless activate %q: no such town entry", target)
	}
	if controls := headlessTownControls(a.flow.town); controls != nil {
		return a.headlessActivateTownSurface(controls, target)
	}
	if _, ready := townSquareView(a.flow.town); ready {
		return a.headlessChooseTownSquareRow(target)
	}
	return a.headlessListRow(target)
}

// headlessListRow chooses the row target names in the shown screen's list.
func (a *App) headlessListRow(target string) error {
	p := a.headlessList()
	if p == nil {
		return fmt.Errorf("headless activate %q: screen %s has no row controls", target, a.flow.screen)
	}
	if strings.EqualFold(target, "@first") {
		for i, row := range p.Rows() {
			if row.Choosable {
				return a.headlessChooseRow(p, i)
			}
		}
		return fmt.Errorf("headless activate @first: screen %s has no choosable row", a.flow.screen)
	}
	match, err := a.matchPickerRow(p, target, a.flow.screen)
	if err != nil {
		return err
	}
	return a.headlessChooseRow(p, match)
}

// matchPickerRow resolves target against rows' own displayed text: an exact
// case-insensitive match first, then (if none) one unambiguous label prefix
// ending at whitespace, since some production rows append live status to a
// fixed name (for example "GATES     1 mission(s) available"). screen names
// the caller's own screen, for the error text alone. The matched row must
// also be Choosable.
func (a *App) matchPickerRow(p *Picker, target string, screen Screen) (int, error) {
	rows := p.Rows()
	match, err := headlessMatch(target, "rows", len(rows), func(i int) bool {
		return rows[i].Text == target || headlessSame(target, a.HeadlessRowText(rows[i]))
	})
	if match < 0 && err == nil {
		match, err = headlessMatch(target, "row prefixes", len(rows), func(i int) bool {
			text := strings.TrimSpace(a.HeadlessRowText(rows[i]))
			return len(text) > len(target) && headlessSame(target, text[:len(target)]) && isHeadlessSpace(text[len(target)])
		})
	}
	if err != nil {
		return 0, err
	}
	if match < 0 {
		available := make([]string, 0, len(rows))
		for _, row := range rows {
			available = append(available, a.HeadlessRowText(row))
		}
		return 0, fmt.Errorf("headless activate %q: no row on screen %s; available: %q", target, screen, available)
	}
	if !p.Rows()[match].Choosable {
		return 0, fmt.Errorf("headless activate %q: row %d is not choosable", target, match)
	}
	return match, nil
}

// headlessChooseTownSquareRow resolves target against the square's own door
// list and selects it directly — Select then chooseTown — rather than
// through headlessChooseRow's arrow-key simulation, which stepTownAt no
// longer answers once the composed picture is ready (1016 round-2 review).
func (a *App) headlessChooseTownSquareRow(target string) error {
	p := a.flow.townList
	if p == nil {
		return fmt.Errorf("headless activate %q: screen %s has no list", target, a.flow.screen)
	}
	match, err := a.matchPickerRow(p, target, a.flow.screen)
	if err != nil {
		return err
	}
	p.Select(match)
	a.flow.chooseTown()
	a.syncViewerLayout()
	// A click reaches the music through Update; this direct door asks too.
	a.syncMusic()
	return nil
}

// headlessActivateTownSurface selects a visible shared-shell cell or button
// through the same mutation door as a pointer release. Before 1006 a tavern
// NPC row opened its conversation directly, while the shared shell deliberately
// splits selection from Talk; the NPC arm below preserves that semantic
// activation without changing what one player click does.
func (a *App) headlessActivateTownSurface(candidates []headlessTownControl, target string) error {
	match, err := headlessMatch(target, "town surface controls", len(candidates), func(i int) bool {
		return a.headlessNames(target, candidates[i].label)
	})
	if err != nil {
		return err
	}
	if match < 0 {
		available := make([]string, 0, len(candidates))
		for _, c := range candidates {
			if c.label != "" {
				available = append(available, a.HeadlessText(c.label))
			}
		}
		return fmt.Errorf("headless activate %q: no control on town surface; available: %q", target, available)
	}
	if !candidates[match].enabled {
		return fmt.Errorf("headless activate %q: town surface control is disabled", target)
	}
	chosen := candidates[match]
	if chosen.shop.Kind != ShopControlNone {
		if !a.clickShop(chosen.shop) {
			return fmt.Errorf("headless activate %q: shop closed before activation", target)
		}
		return nil
	}
	if !a.flow.clickTownSurface(chosen.control, false) {
		return fmt.Errorf("headless activate %q: town surface closed before activation", target)
	}
	// The pre-shell scenario vocabulary names an NPC row as one activation,
	// and that row opened the NPC's conversation. Preserve that meaning by
	// carrying the semantic activation through the shell's two visible
	// controls: select the NPC cell, then press its Talk button. A player click
	// remains selection-only; this is solely the meaning of the headless verb.
	if chosen.control.Kind == TownSurfaceControlCell && strings.HasPrefix(strings.ToUpper(strings.TrimSpace(chosen.label)), "NPC ") {
		// Selection is the operation that enables Talk in the owner-directed
		// tavern. Re-read the production surface after that mutation; the view
		// passed into this function is the pre-click frame and deliberately has
		// Talk disabled on entry.
		selected, ok := townSurfaceScreen(a.flow.town)
		if !ok {
			return fmt.Errorf("headless activate %q: town surface closed after selecting NPC", target)
		}
		if selected.EnabledTalk.Kind == TownSurfaceControlNone {
			return fmt.Errorf("headless activate %q: selected NPC has no enabled Talk control", target)
		}
		if !a.flow.clickTownSurface(selected.EnabledTalk, false) {
			return fmt.Errorf("headless activate %q: town surface closed before Talk", target)
		}
	}
	return nil
}

// headlessWorldMapArrivalFrames bounds the frames a headless walk out to a
// mission waits for its travel to arrive, one frame in five carrying a tick. A
// travel that never arrives fails the step instead of stalling the run.
const headlessWorldMapArrivalFrames = 4000

// headlessActivateWorldMap resolves target on the gates screen once it draws
// the campaign world map instead of a row list (1007). roomGates's Rows()
// returns nil there by design, so the Picker path above has no rows to match
// against and a scenario naming a mission fails with "available: []". This
// reads the mission set from the same TownWorldMapScreen seam a player's
// mouse and keyboard use. Press the briefing scroll or nearest record,
// otherwise step through the offers with Down. Then wait for arrival.
func (a *App) headlessActivateWorldMap(world TownWorldMapScreen, target string) error {
	view := world.WorldMapView()
	available := make([]int, 0, len(view.Missions))
	for _, m := range view.Missions {
		if m.Enabled {
			available = append(available, m.Number)
		}
	}
	number, town, ok := headlessWorldMapRecord(target)
	if !ok {
		return fmt.Errorf("headless activate %q: town world map has no such control; accepted forms: mission N, town N, walk out to mission N or travelling to mission N; available missions: %v", target, available)
	}
	want := -1
	for i, m := range view.Missions {
		if m.Enabled && m.Number == number && (m.Kind == 2) == town {
			want = i
			break
		}
	}
	if want < 0 {
		return fmt.Errorf("headless activate %q: no record %d on screen town; available missions: %v", target, number, available)
	}
	if view.BriefingCard > 0 || view.PointerPicks {
		var x, y int
		if view.BriefingCard > 0 {
			if view.BriefingCard != want+1 {
				return fmt.Errorf("headless activate %q: another mission holds the briefing", target)
			}
			var err error
			x, y, err = a.HeadlessWorldMapMissionPoint(number)
			if err != nil {
				return err
			}
		} else {
			x, y, ok = a.nativeFrameToWindow(view.Missions[want].Anchor)
			if !ok {
				return fmt.Errorf("headless activate %q: record %d stands outside the placed frame", target, number)
			}
		}
		for _, action := range []string{"hover", "press", "release"} {
			if err := a.HeadlessPointer(action, x, y); err != nil {
				return err
			}
		}
		if a.flow.screen != ScreenTown || !world.AtWorldMap() {
			a.syncViewerLayout()
			return nil
		}
		view = world.WorldMapView()
	}
	for i := 0; i <= len(view.Missions) && view.Selected != want; i++ {
		if err := a.HeadlessKey("down"); err != nil {
			return err
		}
		view = world.WorldMapView()
	}
	if view.Selected != want {
		return fmt.Errorf("headless activate %q: world map selection stopped at index %d, wanted mission %d", target, view.Selected, number)
	}
	for i := 0; i < headlessWorldMapArrivalFrames; i++ {
		if err := a.HeadlessStep(); err != nil {
			return err
		}
		if a.flow.screen != ScreenTown || world.WorldMapView().Selected != want {
			// Arrival ends the selection and opens the mission, or returns the
			// party when it cannot. A window's frame sizes an opened map's
			// camera, and a headless run has no such frame.
			a.syncViewerLayout()
			return nil
		}
	}
	return fmt.Errorf("headless activate %q: the travel to mission %d did not arrive within %d frames", target, number, headlessWorldMapArrivalFrames)
}

// headlessWorldMapMissionNumber extracts the mission number from the two
// forms a headless target uses on the gates screen: the scenario
// vocabulary's historical "walk out to mission N" (pre-1007 gateRows text,
// kept so an existing scenario file needs no edit) and the world map's own
// status text, "travelling to mission N" (the arrival's TownAction.Msg,
// pkg/game/worldmap.go).
func headlessWorldMapMissionNumber(target string) (int, bool) {
	lower := strings.ToLower(strings.TrimSpace(target))
	for _, prefix := range []string{"walk out to mission ", "travelling to mission "} {
		if !strings.HasPrefix(lower, prefix) {
			continue
		}
		if n, err := strconv.Atoi(strings.TrimSpace(lower[len(prefix):])); err == nil {
			return n, true
		}
	}
	return 0, false
}

// ScenarioMissionTarget reads a mission named by a scenario's activation target.
func ScenarioMissionTarget(target string) (int, bool) {
	n, town, ok := headlessWorldMapRecord(target)
	return n, ok && !town
}

// headlessWorldMapRecord also reads a record named by its kind, "mission N"
// or "town N"; town reports a town record.
func headlessWorldMapRecord(target string) (number int, town bool, ok bool) {
	if n, ok := headlessWorldMapMissionNumber(target); ok {
		return n, false, true
	}
	lower := strings.ToLower(strings.TrimSpace(target))
	for _, prefix := range []string{"mission ", "town "} {
		if rest, found := strings.CutPrefix(lower, prefix); found {
			if n, err := strconv.Atoi(strings.TrimSpace(rest)); err == nil {
				return n, prefix == "town ", true
			}
		}
	}
	return 0, false, false
}

// headlessChooseRow reaches the requested row through the same arrow-key
// dispatch as a windowed session, then activates it through the same Enter
// dispatch. It never writes the Picker selection directly.
//
// BOUNDED (round-3 review, W-4), headlessActivateWorldMap's own precedent
// (:382): a screen where Down/Up have gone inert — the town square once art
// is ready is one, headlessChooseTownSquareRow above is what routes around
// it there — would otherwise not move the selection at all, and an unbounded
// "for p.Selection() < target" loops forever rather than failing.
// pipeline/check-scenarios.sh sets no per-scenario timeout, so a scenario
// that reached this loop unbounded would stall the gate rather than report
// it. The bound is one more than the row count: enough to cross the whole
// list from either end, never enough to loop.
func (a *App) headlessChooseRow(p *Picker, target int) error {
	down, up := "down", "up"
	if a.flow != nil && a.flow.screen == ScreenGameMenu && p == a.flow.menuList {
		if _, ok := a.flow.settingsPage(); ok {
			down, up = "tab", "shift-tab"
		}
	}
	bound := len(p.Rows()) + 1
	if down == "tab" {
		page, _ := a.flow.settingsPage()
		if c, _ := a.settingsWindow(page).control(target); c.Disabled {
			p.Select(target) // no key reaches a disabled or hidden row
		}
	}
	for i := 0; i < bound && p.Selection() < target; i++ {
		if err := a.HeadlessKey(down); err != nil {
			return err
		}
	}
	for i := 0; i < bound && p.Selection() > target; i++ {
		if err := a.HeadlessKey(up); err != nil {
			return err
		}
	}
	if p.Selection() != target {
		return fmt.Errorf("headless row %d: production controller stopped at %d after %d key press(es) "+
			"(the picker's own row bound); Down/Up may be inert on this screen", target, p.Selection(), bound)
	}
	if page, ok := a.flow.settingsPage(); ok && down == "tab" && page.enterOK && page.at(a, a.flow.menuRows()[target]).kind != settingsPush {
		// Enter presses OK there, so the row acts as a click on it does.
		a.chooseGameMenu()
		a.syncViewerLayout()
		return nil
	}
	return a.HeadlessKey("enter")
}

func isHeadlessSpace(b byte) bool {
	return b == ' ' || b == '\t'
}

// headlessMenuButton presses one brooch button on the main menu, at a point
// App.buttonAt finds. A button with no region is an error.
func (a *App) headlessMenuButton(target string) error {
	entries := a.flow.modEntries(false, nil)
	k, err := headlessMatch(target, "menu entries", len(entries), func(i int) bool {
		return headlessSame(target, a.flow.modEntryLabel(entries[i]))
	})
	if err != nil {
		return err
	}
	if k >= 0 {
		x, y, err := a.modEntryPoint(k)
		if err != nil {
			return fmt.Errorf("headless activate %q: %w", target, err)
		}
		a.clicks.armed = false // a click of its own, whatever the clock
		a.step(appInput{CursorX: x, CursorY: y, PrimaryPressed: true}, a.headlessAt())
		a.step(appInput{CursorX: x, CursorY: y, PrimaryReleased: true}, a.headlessAt())
		return nil
	}
	want, names := 0, []string{}
	for b := 1; b <= menu.ButtonCount; b++ {
		name := a.assets.Binding(b).Name
		if name == "" {
			continue
		}
		names = append(names, name)
		if strings.EqualFold(strings.TrimSpace(target), name) {
			want = b
		}
	}
	if want == 0 {
		sort.Strings(names)
		return fmt.Errorf("headless activate %q: the menu offers %s",
			target, strings.Join(names, ", "))
	}
	if a.assets.Locked(want, !a.flow.pages.noSave) {
		return fmt.Errorf("headless activate %q: the button is locked", target)
	}
	px, py, found := 0, 0, false
	for y := 0; y < a.winH && !found; y++ {
		for x := 0; x < a.winW; x++ {
			if a.buttonAt(x, y) == want {
				px, py, found = x, y, true
				break
			}
		}
	}
	if !found {
		return fmt.Errorf("headless activate %q: this install's brooch has no hit region for it", target)
	}
	a.clicks.armed = false
	a.step(appInput{CursorX: px, CursorY: py, PrimaryPressed: true}, a.headlessAt())
	if a.step(appInput{CursorX: px, CursorY: py, PrimaryReleased: true}, a.headlessAt()) {
		return fmt.Errorf("headless activate %q requested application exit", target)
	}
	return nil
}

// HeadlessSelectEntity performs a primary-button press and release at a point
// that the production hit test resolves uniquely to id.  It does not write the
// viewer's selection directly.
//
// IT RETRIES, and on a live mission it has to (1005 round 2, seventh pass): the
// press and the release are two frames, and every frame advances the world, so a
// walking unit leaves the pixel the search chose and the press lands on whoever
// walked into it. Selecting one of six party members standing together in
// mission 30 failed this way about half the time. Each attempt re-runs the whole
// search against the positions as they now stand, so a retry is a fresh gesture
// rather than the same one repeated; the attempts are bounded and the last
// mismatch is what the error reports.
func (a *App) HeadlessSelectEntity(id uint32) error {
	var err error
	for attempt := 0; attempt < 8; attempt++ {
		if err = a.headlessSelectEntityOnce(id); err == nil {
			return nil
		}
	}
	return err
}

func (a *App) headlessSelectEntityOnce(id uint32) error {
	if a == nil || a.flow == nil || a.flow.screen != ScreenMap || a.flow.viewer == nil {
		return fmt.Errorf("headless select entity %d: map is not open", id)
	}
	v := a.flow.viewer
	vx, vy, err := v.InspectionPoint(InspectionSubject{InspectionUnit, id})
	if err != nil {
		return fmt.Errorf("headless select entity %d: %w", id, err)
	}
	press := appInput{CursorX: vx, CursorY: vy, PrimaryPressed: true,
		Viewer: Input{CursorX: vx, CursorY: vy, PrimaryDown: true}}
	a.step(press, a.headlessAt())
	release := appInput{CursorX: vx, CursorY: vy, PrimaryReleased: true,
		Viewer: Input{CursorX: vx, CursorY: vy}}
	a.step(release, a.headlessAt())
	got, ok := v.SelectedUnit()
	if !ok || got != id {
		return fmt.Errorf("headless select entity %d: production controller selected %d (present=%v)", id, got, ok)
	}
	return nil
}

func (a *App) headlessActivateMod(target string) error {
	f := a.flow
	if f.modUI.open == len(f.modUI.screens) {
		return a.headlessListRow(target)
	}
	return a.headlessPageControl(target, false)
}

func (a *App) HeadlessActivateRoom(target string) error {
	if a == nil || a.flow == nil || !a.flow.inModRoom() {
		return fmt.Errorf("headless activate %q: no mod room is open", target)
	}
	switch target {
	case "next", "previous", "character", "book", "pack":
		return a.headlessPageControl(target, true)
	}
	return fmt.Errorf("headless activate %q: unknown room control", target)
}

func (a *App) headlessPageControl(target string, room bool) error {
	f := a.flow
	if p, ok := f.settingsPage(); ok && f.modUI.dynamic != nil {
		for _, c := range p.layout(a).controls {
			match := c.row != nil && c.row.Kind == "button" && c.row.ID == target
			if room {
				match = c.row == nil && c.key == target
			}
			if match && !c.disabled && c.commit != nil && !c.area(c.rect).Empty() {
				c.commit()
				a.finishModStep()
				return nil
			}
		}
		if !room {
			return a.headlessPageListRow(p, target)
		}
	}
	return fmt.Errorf("headless activate %q: no enabled page control", target)
}

// headlessPageListRow chooses the row of a list of page p that target names,
// by the row's text without regard to case or as the list's ID, a colon and
// the row's number from 1. Choosing sends no press; the list takes the focus,
// so the key enter sends one.
func (a *App) headlessPageListRow(p settingsPage, target string) error {
	var found []settingsControl
	var at, row []int
	for i, c := range p.layout(a).controls {
		if c.row == nil || c.row.Kind != "list" || c.list == nil || c.disabled || c.area(c.rect).Empty() {
			continue
		}
		for n, label := range c.row.Labels {
			if namefold.HostEqual(target, strings.TrimSpace(label)) || namefold.HostEqual(target, c.row.ID+":"+strconv.Itoa(n+1)) {
				found, at, row = append(found, c), append(at, i), append(row, n)
			}
		}
	}
	switch len(found) {
	case 0:
		return fmt.Errorf("headless activate %q: no enabled page control", target)
	case 1:
	default:
		names := make([]string, len(found))
		for i, c := range found {
			names[i] = c.row.ID + ":" + strconv.Itoa(row[i]+1)
		}
		return fmt.Errorf("headless activate %q: %d rows have this name; use one of %s", target, len(found), strings.Join(names, ", "))
	}
	c := found[0]
	c.list.Select(row[0])
	c.picked()
	p.focus.Select(at[0])
	a.flow.modUI.dynamic.focused = c.key
	a.finishModStep()
	return nil
}

func (a *App) HeadlessModMessage() string {
	if a.flow.modUI.said != "" && a.flow.modUI.said == a.flow.msg {
		return a.HeadlessMessageText()
	}
	return ""
}
