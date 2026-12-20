package game

import (
	"image"

	"againrom/pkg/render/text"
	"againrom/pkg/ui"
)

// roomTipBuilder builds both games' town room popups from their tip rows.
type roomTipBuilder struct {
	in  *InstallResources
	pc  *PersistenceContext
	art *ui.TipPanelArt
}

// roomTipRow is room's tip row in town; nil for none.
func roomTipRow(in *InstallResources, town, room string) *ui.TipRow {
	return TipTable(in.profile().Edition()).RoomRow(town, room)
}

// entryText is an entry's text: empty, unread, while the tips option is off.
func (b roomTipBuilder) entryText(row *ui.TipRow) string {
	if b.pc.tipsOffNow() || row == nil {
		return ""
	}
	return b.read(&row.Text)
}

func (b roomTipBuilder) read(text *ui.TipText) string {
	if text == nil {
		return ""
	}
	var src entrySource
	if b.in.Archives != nil {
		src = b.in.Archives.Containers
	}
	return readTipText(src, *text, b.in.textCode())
}

func (b roomTipBuilder) panel(row *ui.TipRow, text string, rect image.Rectangle, revision uint64) ui.TipPanelView {
	return ui.TipPanelView{
		Revision:    revision,
		Rect:        rect,
		Text:        text,
		ToggleOn:    !b.pc.tipsOffNow(),
		CloseLabel:  b.in.Words.TipClose,
		ToggleLabel: b.in.Words.TipShowNext,
		Art:         b.art,
		Font:        b.font(row),
		TextInset:   TipTable(b.in.profile().Edition()).Panel(row).Inset,
	}
}

// view projects a room's popup at its row's rectangle. The bottom edge
// follows the text when the row asks for that, and grows when the engine's
// wrap would cut the text at the rectangle (DIV-2719).
func (b roomTipBuilder) view(row *ui.TipRow, text string, revision uint64) ui.TipPanelView {
	if row == nil {
		row = &ui.TipRow{}
	}
	v := b.panel(row, text, row.Rectangle(), revision)
	v.Owner = row.Owner()
	if row.Fit || !ui.TipPanelFits(v) {
		v.Rect = ui.TipPanelShrinkRect(v.Rect, v.Font, text)
	}
	return v
}

// tipPanelFontPicks maps a tip panel's font word to its font source row; any
// other word is the tip font's.
var tipPanelFontPicks = map[string]fontPick{"text": textTipFontPick}

// font is the font the row's panel style names: the generator's text font
// for "text", else the tip font.
func (b roomTipBuilder) font(row *ui.TipRow) *text.Font {
	pick, ok := tipPanelFontPicks[TipTable(b.in.profile().Edition()).Panel(row).Font]
	if !ok {
		pick = tipFontPick
	}
	return b.in.pickFont(pick, nil)
}

func (t *townScreen) tips() roomTipBuilder {
	return roomTipBuilder{in: t.in, pc: t.pc, art: t.art.tipPanel()}
}

// reader is the builder without art: reading a text loads no panel art.
func (t *townScreen) reader() roomTipBuilder { return roomTipBuilder{in: t.in, pc: t.pc} }

// roomTip is the town's one room popup in both games. A room entry builds it
// from the room's row (TOWN-516, R2-ENGINE-308); Close hides it until the
// next build (R2-ENGINE-310); a talk's end rereads its text in place. What a
// game adds is its tip table's Rooms rules and rows.
type roomTip struct {
	// of is the second-game campaign it was built in; nil in the first game.
	of       *secondCampaign
	room     string
	text     string
	closed   bool
	revision uint64
	// away is set while the composed town is hidden.
	away bool
	// second is set once the row's second text replaced the first
	// (TOWN-517); each build clears it.
	second bool
}

// roomTipRules is the game's room popup lifecycle data.
func (t *townScreen) roomTipRules() ui.TipRooms {
	if t == nil || t.in == nil {
		return ui.TipRooms{}
	}
	if table := TipTable(t.in.profile().Edition()); table != nil {
		return table.Rooms
	}
	return ui.TipRooms{}
}

// roomTipRow is room's row of the game's tip table in the current town, nil
// when the room shows no tip.
func (t *townScreen) roomTipRow(room string) *ui.TipRow {
	if t.pageBoard().hidesTip {
		// A board's cards replace the seats to hire: the town Inn's tip on
		// them is not shown over the cards.
		return nil
	}
	town := ""
	if d := t.townDescription(); d != nil {
		town = d.Town
	}
	return roomTipRow(t.in, town, room)
}

// loadRoomTip is a room entry's build: a new popup for room, its text read
// once while the tips option is on.
func (t *townScreen) loadRoomTip(room string) {
	if t == nil || t.sess == nil {
		return
	}
	t.tip = roomTip{of: t.state(), room: room, revision: t.tip.revision + 1}
	if _, ok := t.composedTown(); !ok || t.pc == nil {
		return
	}
	t.tip.text = t.reader().entryText(t.roomTipRow(room))
}

// arriveRoomTip builds the shown room's popup when the town is shown after
// hidden or under another campaign.
func (t *townScreen) arriveRoomTip(shown bool, room string) {
	if !shown {
		t.tip.away = true
		return
	}
	if t.tip.away || t.tip.of != t.state() {
		t.loadRoomTip(room)
	}
}

// rereadTip retexts room's built popup from its row without building
// another: the popup keeps its closed state, revision and second latch.
func (t *townScreen) rereadTip(room string) {
	if t == nil || t.sess == nil || t.tip.room != room || t.tip.text == "" {
		return
	}
	var text *ui.TipText
	if row := t.roomTipRow(room); row != nil {
		text = &row.Text
	}
	t.tip.text = t.reader().read(text)
}

// resetRoomTip forgets the popup's campaign, closed state and latches at a
// new or loaded game; the text and revision stay for the room just entered.
func (t *townScreen) resetRoomTip() {
	t.tip = roomTip{room: t.tip.room, text: t.tip.text, revision: t.tip.revision}
}

// tipShown reports that room's popup exists: its entry built a text, under
// the current campaign, and the player has not closed it.
func (t *townScreen) tipShown(room string) bool {
	if t == nil || t.sess == nil || t.pc == nil {
		return false
	}
	p := t.tip
	return p.of == t.state() && p.room == room && !p.closed && p.text != ""
}

// roomTipView projects room's popup, nothing when it is not shown.
func (t *townScreen) roomTipView(room string) ui.TipPanelView {
	if !t.tipShown(room) {
		return ui.TipPanelView{}
	}
	return t.tips().view(t.roomTipRow(room), t.tip.text, t.tip.revision)
}

// advanceShopSecondTip retexts the built popup with its row's second text
// once per build, while the shop page's deal table holds an item (TOWN-517,
// R2-ENGINE-1352). It reads
// no TipsMode: the popup has a text only if the option was on at the build,
// and a closed popup still takes the second text.
func (t *townScreen) advanceShopSecondTip() {
	if t == nil || t.sess == nil || t.tip.text == "" || t.tip.second {
		return
	}
	row := t.roomTipRow(t.tip.room)
	if row == nil || row.Second.File == "" {
		return
	}
	deal := t.sess.Shop
	if t.row.dealOf != nil {
		deal = t.row.dealOf(t.sess)
	}
	if deal == nil || len(deal.Table()) == 0 {
		return
	}
	t.tip.second = true
	t.tip.text = t.reader().read(&row.Second)
}

// CloseTip dismisses the built popup until the next build.
func (t *townScreen) CloseTip() {
	if t == nil {
		return
	}
	t.tip.closed = true
}

// ResumeTown is the game menu's return to the town: where the game's rules
// say so, the shown room's popup is built again.
func (t *townScreen) ResumeTown() {
	if t != nil && t.roomTipRules().Resume && t.tip.room == t.roomName() {
		t.loadRoomTip(t.tip.room)
	}
}

// TownSquareEntryRevision is the popup's revision where the game repaints
// the square at a build, else 0.
func (t *townScreen) TownSquareEntryRevision() uint64 {
	if t == nil || !t.roomTipRules().EntryPaint {
		return 0
	}
	return t.tip.revision
}

// tipFont is the tip panel's own font2: the smaller of the two atlases
// chargenAssets.go resolves at construction, reused here rather than loaded
// again. A carried LoadChargenAssets error, or a nil Presentation, falls
// back to f.Font (font1) on the same degrade every other cosmetic source in
// this front end already has — a missing font2 hides no room, it only
// draws its tip text larger than shipped.
func (f *FrontEnd) tipFont() *text.Font {
	if f == nil {
		return nil
	}
	return f.InstallResources.tipFont()
}

// fontRole names one font a widget can draw in.
type fontRole int

const (
	// fontCard is the generator's text font of the card, column and price texts.
	fontCard fontRole = iota
	// fontTip is the generator's tip and card panels' font.
	fontTip
	// fontName is the generator's name font, which the document text shares.
	fontName
	// fontInstall is the install's own font.
	fontInstall
	// fontDocument is the document font the pick's document source holds.
	fontDocument
)

// fontPick is a widget's font source row: the roles it reads in order. The
// widget draws in the first one present.
type fontPick []fontRole

// The font source rows of the widgets.
var (
	tipFontPick      = fontPick{fontTip, fontInstall}
	cardFontPick     = fontPick{fontCard, fontInstall}
	hoverFontPick    = fontPick{fontCard}
	nameFontPick     = fontPick{fontName}
	textTipFontPick  = fontPick{fontCard, fontTip, fontInstall}
	installFontPick  = fontPick{fontInstall}
	documentFontPick = fontPick{fontDocument}
)

// documentFonts is a source of the document font.
type documentFonts interface{ documentFont() *text.Font }

// pickFont is the one font pick: the first font of row present. The document
// role reads doc, and a nil doc holds none. Nil when no role is present.
func (in *InstallResources) pickFont(row fontPick, doc documentFonts) *text.Font {
	for _, role := range row {
		if f := in.roleFont(role, doc); f != nil {
			return f
		}
	}
	return nil
}

func (in *InstallResources) roleFont(role fontRole, doc documentFonts) *text.Font {
	switch role {
	case fontInstall:
		return in.Font.Value()
	case fontDocument:
		if doc == nil {
			return nil
		}
		return doc.documentFont()
	}
	a := in.ChargenAssets
	if a == nil || a.Presentation == nil {
		return nil
	}
	switch role {
	case fontCard:
		return a.Presentation.Font
	case fontTip:
		return a.Presentation.TipFont
	case fontName:
		return a.Presentation.NameFont
	}
	return nil
}

func (in *InstallResources) tipFont() *text.Font { return in.pickFont(tipFontPick, nil) }

func (in *InstallResources) missionCardFont() *text.Font { return in.pickFont(cardFontPick, nil) }

// hoverStyle is the generator description's hover style, which every hover
// box of the game draws in, and the text font it names; nil where the
// description names none or the generator did not load.
func (in *InstallResources) hoverStyle() (*ui.GeneratorHover, *text.Font) {
	if a := in.ChargenAssets; a != nil && a.Presentation != nil && a.Presentation.Layout != nil {
		return a.Presentation.Layout.Hover, in.pickFont(hoverFontPick, nil)
	}
	return nil, nil
}

// HoverHelp is the game's hover look, every hover box's outside the
// generator; nil where the generator names none.
func (in *InstallResources) HoverHelp() *ui.HoverLook {
	return ui.NewHoverLook(in.hoverStyle())
}

// ToggleTips flips the permanent suppression (spec behaviour 4). Satisfies
// ui.TipScreen. It does not touch the built popup or its text: TOWN-186's
// own gate is tested at a room's own build, so the effect reaches the next
// entry, not the panel already showing.
func (t *townScreen) ToggleTips() {
	if t == nil || t.sess == nil {
		return
	}
	t.pc.setTipsOff(!t.pc.tipsOffNow())
}
