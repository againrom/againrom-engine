package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"againrom/pkg/render/text"
)

func mainTooltip(w Words, slot int, id string, font *text.Font) tooltipTarget {
	if slot < 0 || slot >= len(w.Hover) {
		return tooltipTarget{}
	}
	// The install writes a literal tilde as the escape `~~` (MENU-KEY-013);
	// both originals draw it as one (MISSION-ROUTE-093, R2-SESSION-221).
	return tooltipTarget{tooltipText, id, tooltipLines(strings.ReplaceAll(w.Hover[slot], "~~", "~")), font}
}

// monsterSpellHoverLines is the card helper's monster spell list
// (TEXT-HOVERTEXT-052): the installed main.txt[192] heading joined with every
// known spell's spell.txt name, in ascending spell-ID order.
//
// It reports false for a subject the helper states nothing about — no
// installed heading, or no known spell — rather than a heading with nothing
// after it. known is the spellbook membership bitmask (bit i set for spell
// ID i, Spellbook's own convention); an id with no installed name is skipped
// rather than widening the list with a blank.
func monsterSpellHoverLines(w Words, known uint32) ([]string, bool) {
	if known == 0 || w.Hover[192] == "" {
		return nil, false
	}
	var names []string
	for id := 1; id < len(w.ItemSpellNames); id++ {
		if known&(uint32(1)<<uint(id)) == 0 || w.ItemSpellNames[id] == "" {
			continue
		}
		names = append(names, w.ItemSpellNames[id])
	}
	if len(names) == 0 {
		return nil, false
	}
	return []string{w.Hover[192] + strings.Join(names, ", ")}, true
}

// MonsterSpellHint is monsterSpellHoverLines under its own name, exported
// for an install-gated witness that has no live character panel to hover a
// creature's SPELLCASTER row on. See cmd/tooltipshot.
func MonsterSpellHint(w Words, known uint32) ([]string, bool) {
	return monsterSpellHoverLines(w, known)
}

func characterCornerTooltip(v TownCharacterView, w Words, p image.Point) tooltipTarget {
	// A corner a shop on a map hides gives no hint (TOWN-355).
	corners := slices.DeleteFunc(CharacterPaneCornerAt(v, p), func(c CharacterPaneCorner) bool {
		return !characterPaneCornerDrawn(false, v.paneSession(), c, false)
	})
	if len(corners) == 0 {
		return tooltipTarget{}
	}
	c := corners[0]
	slot := -1
	switch c {
	case CharacterPaneBook:
		slot = 8
		if v.BookOpen {
			slot = 9
		}
	case CharacterPaneBackpack:
		slot = 10
		if v.PackOpen {
			slot = 11
		}
	case CharacterPaneMode:
		slot = 13
		if v.Statistics {
			slot = 12
		}
	case CharacterPaneMenu:
		slot = 14
	case CharacterPanePrev:
		slot = 52
		if v.ModeFlag {
			slot = 121
		}
	case CharacterPaneNext:
		slot = 53
		if v.ModeFlag {
			slot = 122
		}
	}
	return mainTooltip(w, slot, fmt.Sprintf("corner/%d/%d/%d", c, v.Subject.ID, slot), v.Font)
}

func panelTooltipSlot(field PanelField, s PanelSubject) int {
	switch field {
	case PanelFieldBody:
		return 155
	case PanelFieldReaction:
		return 156
	case PanelFieldMind:
		return 157
	case PanelFieldSpirit:
		return 158
	case PanelFieldHealth, PanelFieldHealthHeading:
		return 159
	case PanelFieldMana, PanelFieldManaHeading, PanelFieldManaCardHeading, PanelFieldManaCard:
		return 160
	case PanelFieldDamage:
		return 161
	case PanelFieldToHit:
		return 162
	case PanelFieldAbsorption:
		return 163
	case PanelFieldDefence:
		return 164
	case PanelFieldWeight:
		return 165
	case PanelFieldSight:
		return 166
	case PanelFieldMoveSpeed:
		return 167
	case PanelFieldSkillsHeading:
		if s.Char.Band == CharacterBandCreature {
			return 188
		}
		return 168
	case PanelFieldSkill, PanelFieldSkillGeneral:
		return 168
	case PanelFieldResistance:
		if s.Char.Band == CharacterBandCreature {
			return 188
		}
		return 169
	case PanelFieldProtection, PanelFieldResistHeading:
		return 169
	case PanelFieldProtFire, PanelFieldProtWater, PanelFieldProtAir, PanelFieldProtEarth, PanelFieldProtAstral:
		return 176 + int(field-PanelFieldProtFire) // R2-ENGINE-6056
	case PanelFieldExperience:
		return 170
	}
	if field >= PanelFieldSkillBlade && field <= PanelFieldSkillShooting {
		slot := 171 + int(field-PanelFieldSkillBlade)
		if s.Char.Mage {
			slot += 5
		}
		return slot
	}
	return -1
}

// cardColumnField is the field under column x of a card row, by the original's
// columns and not the drawn letters: a shown left cell wins where the two
// overlap (MENU-593, R2-ENGINE-6056). upper takes the attribute and combat rows
// too. row is false for a row that answers by its text.
func cardColumnField(l PanelLayout, it panelItem, x int, upper bool) (field PanelField, hit, row bool) {
	if !l.CompactCard || l.Background == nil {
		return 0, false, false
	}
	leftPen, leftEnd, rightPen, rightEnd := 0, cardRightLabelPen, cardRightLabelPen, cardRightHintEnd
	shown := it.label != "" || it.value != ""
	switch group := characterCardGroup(it.field); {
	case group == cardGroupTotals && !it.right:
		leftPen, leftEnd = cardTotalsPen, cardTotalsHintEnd
	case group == cardGroupGauge:
		leftPen, leftEnd = cardGaugePen+1, cardGaugeHintEnd
	case it.right && it.rightField >= PanelFieldProtFire && it.rightField <= PanelFieldProtAstral:
		leftEnd = cardLeftHintEnd
	case it.field == PanelFieldSkillsHeading:
		// The left place answers while the right heading stands alone too
		// (TEXT-209).
		shown = true
	case upper && (it.field == PanelFieldDamage || it.field == PanelFieldToHit):
	case upper && slices.Contains([]PanelField{PanelFieldBody, PanelFieldReaction, PanelFieldMind, PanelFieldSpirit}, it.field):
		leftEnd, rightPen = cardLeftHintEnd, cardLeftHintEnd
	default:
		return 0, false, false
	}
	if shown && x >= leftPen && x < leftEnd {
		return it.field, true, true
	}
	return it.rightField, it.right && it.rightLabel+it.rightValue != "" && x >= rightPen && x < rightEnd, true
}

// Hit the rows the card paints; a hidden field has no hint.
func characterStatsTooltip(v TownCharacterView, w Words, p image.Point) tooltipTarget {
	if !v.HasSubject || !v.Statistics || !p.In(v.paneRect()) && !p.In(v.cardRect()) || v.cardFont() == nil {
		return tooltipTarget{}
	}
	l, font := v.statsLayout(), v.cardFont()
	items := panelItems(l, v.Subject)
	lines := layoutLines(l, font, items)
	p = p.Sub(v.cardRect().Min)
	for i, line := range lines {
		if i >= len(items) || p.Y < line.at.Y || p.Y >= line.at.Y+font.Height() {
			continue
		}
		field, hit := items[i].field, false
		left := line.at.X + line.leftIndent
		width := max(font.Advance(line.label), line.valueX+font.Advance(line.value))
		if field == PanelFieldSkillsHeading && line.right {
			// The whole left column of the heading row answers, also at the
			// level that draws the right heading alone (TEXT-209).
			width = line.rightX - line.leftIndent
		}
		if p.X >= left && p.X < left+width {
			hit = true
		}
		if line.right {
			right := line.at.X + line.rightX
			rw := max(font.Advance(line.rightLabel), line.rightValueX+font.Advance(line.rightValue))
			if p.X >= right && p.X < right+rw {
				field, hit = items[i].rightField, true
			}
		}
		if f, in, row := cardColumnField(l, items[i], p.X, w.CardHints); row {
			field, hit = f, in
		}
		if hit {
			if field == PanelFieldSpellcaster && v.Subject.Char.Band == CharacterBandCreature {
				if lines, ok := monsterSpellHoverLines(w, v.Subject.KnownSpells); ok {
					return tooltipTarget{tooltipText, fmt.Sprintf("stat-spells/%d", v.Subject.ID), lines, font}
				}
			}
			return mainTooltip(w, panelTooltipSlot(field, v.Subject),
				fmt.Sprintf("stat/%d/%d", v.Subject.ID, field), font)
		}
	}
	return tooltipTarget{}
}

// characterTooltip is the hint of a character pane under p: a corner button's,
// else a statistics row's.
func characterTooltip(v TownCharacterView, w Words, p image.Point) tooltipTarget {
	if hint := characterCornerTooltip(v, w, p); hint.key() != "" {
		return hint
	}
	return characterStatsTooltip(v, w, p)
}

func (v *Viewer) additionalTooltipAt(p image.Point) tooltipTarget {
	if arrow, ok := v.packArrowAt(p.X, p.Y); ok {
		slot := packTipSlot(arrow, false)
		return mainTooltip(v.words, slot, fmt.Sprintf("pack-arrow/%d", arrow), v.font)
	}
	if bar, ok := v.packBarArea(); ok && p.In(bar) {
		return mainTooltip(v.words, packTipSlot(0, false), "pack-background", v.font)
	}
	view := v.characterPaneScreenView()
	if hint := characterTooltip(view, v.words, p); hint.key() != "" {
		return hint
	}
	if !view.Statistics {
		if r, ok := missionCardBoxRect(image.Pt(v.frameW, v.frameH)); ok && p.In(r) {
			view.Statistics, view.PaneRect, view.CornerArt = true, r, nil
			if hint := characterStatsTooltip(view, v.words, p); hint.key() != "" {
				return hint
			}
		}
	}
	return tooltipTarget{}
}

// tooltipTarget is what the pointer hovers: the viewer's own target on the
// map, elsewhere the target the screen's handler names.
func (a *App) tooltipTarget() tooltipTarget {
	if a.flow == nil || a.cutscene != nil || a.cutsceneDrain {
		return tooltipTarget{}
	}
	if a.flow.screen == ScreenMap && a.flow.viewer != nil {
		return a.flow.viewer.tooltipTarget()
	}
	if a.flow.screen == ScreenTown {
		if b, place := a.townModGroup(); place != "" {
			run, side := a.townEntries(b, place)
			id, hit := a.townButtonAt(run, a.tooltipPoint.X, a.tooltipPoint.Y)
			if hit {
				button, _ := run.control(id)
				i := id - 2
				if id == 1 {
					i = a.flow.groupIndex(side)
				}
				return a.entryTip(i, button.Rect)
			}
		}
	}
	tip := screenHandlers[a.flow.screen].Tip
	p, ok := a.windowToNativeFrame(a.tooltipPoint.X, a.tooltipPoint.Y)
	if !ok || tip == nil {
		return tooltipTarget{}
	}
	return tip(a, p)
}

func (a *App) townTooltip(p image.Point) tooltipTarget {
	if d, ok := a.flow.town.(TownDialogueScreen); ok {
		if _, showing := d.TownDialogue(); showing {
			return tooltipTarget{}
		}
	}
	if _, dragging := a.shopDragItemPresent(); dragging {
		return tooltipTarget{}
	}
	w := a.flow.words
	if world, ok := townWorldMapScreen(a.flow.town); ok {
		view := world.WorldMapView()
		if view.Returning {
			return tooltipTarget{}
		}
		if o, ok := WorldMapRegionAt(view, p); ok && o >= 0 && o < len(w.SiteHints) {
			return tooltipTarget{tooltipText, fmt.Sprintf("site/%d", o), tooltipLines(w.SiteHints[o]), view.Font}
		}
		return tooltipTarget{}
	}
	if shop, ok := townShopScreen(a.flow.town); ok {
		if shop.TipPanel.Covers(p) {
			return tooltipTarget{}
		}
		return shopTooltip(shop, w, p)
	}
	surface := a.tooltipSurface
	if surface == nil {
		if s, ok := townSurfaceScreen(a.flow.town); ok {
			surface = &s
		}
	}
	if surface != nil {
		if surface.Tip.Covers(p) {
			return tooltipTarget{}
		}
		if target, hit := surface.paneTooltip(w, p); hit {
			return target
		}
		if card := surface.Page.Person.Card; surface.Kind == TownSurfaceTavern && card != nil {
			if hint := characterStatsTooltip(*card, w, p); hint.key() != "" {
				return hint
			}
		}
		if control, ok := surface.SurfaceControlAt(p); surface.Page.School != nil && ok && control.Kind == TownSurfaceControlCell && control.Index >= 0 && control.Index < 10 {
			// The page already maps the painted mask to semantic skill
			// order. Applying the original visual permutation again swaps skills.
			slot := 171 + control.Index
			return mainTooltip(w, slot, fmt.Sprintf("school/%d", slot), surface.Font)
		}
		return tooltipTarget{}
	}
	if square, ok := townSquareView(a.flow.town); ok && !square.Tip.Covers(p) {
		if square.Pane {
			if hint := characterTooltip(square.Hero, w, p); hint.key() != "" {
				return hint
			}
			doll := square.heroDollHover()
			if lines, slot, ok := doll.TipAt(p); ok {
				return doll.Tip.Target(lines, square.Font, slot)
			}
		}
		for i := range square.Dolls {
			doll := square.roomDollHover(i)
			if lines, slot, ok := doll.TipAt(p); ok {
				return doll.Tip.Target(lines, square.Font, slot)
			}
		}
		if i, lines := square.seatHoverAt(p); len(lines) > 0 {
			return tooltipTarget{tooltipText, fmt.Sprintf("room-seat/%d", i), lines, square.Font}
		}
		if slot, ok := square.Scene.TipAt(p); ok {
			return mainTooltip(w, slot, fmt.Sprintf("town/%d", slot), square.Font)
		}
	}
	return tooltipTarget{}
}

func shopTooltip(v ShopScreenView, w Words, p image.Point) tooltipTarget {
	character := shopCharacterView(v)
	if hint := characterTooltip(character, w, p); hint.key() != "" {
		return hint
	}
	if lines, ok := ShopHoverLines(v, p); ok {
		return shopHoverTip(v).Target(lines, v.Font, 0)
	}
	c, ok := shopScreenControlAt(v, p)
	if !ok {
		c, ok = v.layout().closedShelves().hit(p)
	}
	if !ok {
		// Beside its cells and arrows a strip has its empty cell's caption
		// (R2-ENGINE-6083).
		c.Index = -1
		if c.Kind, ok = v.layout().strips().hit(p); !ok {
			return tooltipTarget{}
		}
	}
	slot := -1
	switch c.Kind {
	case ShopControlArrowUp:
		slot = 56
	case ShopControlArrowDown:
		slot = 57
	case ShopControlPackLeft:
		slot = packTipSlot(-1, false)
	case ShopControlPackRight:
		slot = packTipSlot(1, false)
	case ShopControlShelfPick:
		if c.Index >= 0 && c.Index < 4 {
			slot = v.layout().ShelfCaption[c.Index]
		}
	case ShopControlMerchant:
		slot = 61
	case ShopControlShelfCell:
		if c.Index < 0 || c.Index >= len(v.Shelf) || !v.Shelf[c.Index].Emptied {
			slot = 60
		}
	case ShopControlTableCell:
		if !v.bookOpen() {
			slot = 59
		}
	case ShopControlPackCell:
		slot = packTipSlot(0, c.Index >= 0 && c.Index < len(v.Pack) && v.Pack[c.Index].Money)
	}
	return mainTooltip(w, slot, fmt.Sprintf("shop/%d/%d", c.Kind, c.Index), v.Font)
}

func (a *App) chargenTooltip(p image.Point) tooltipTarget {
	c := a.flow.chargen
	l := c.layout()
	if c == nil || l == nil || c.setup.PreCreate == nil || c.setup.PreCreate.Art == nil || c.TipPanel().Covers(p) {
		return tooltipTarget{}
	}
	font, w := c.setup.PreCreate.Art.Font, a.flow.words
	slot, id := -1, chargenNone
	pick := func(n *int) {
		if n != nil {
			slot = *n
		}
	}
	pre := &l.PreCreate
	if c.stage == PreCreateStage {
		id = preControlAt(c, p)
		switch {
		case id == chargenName:
			pick(pre.Name.Tooltip)
		case id >= chargenLevel0 && id <= chargenLevel2:
			pick(pre.Levels[id-chargenLevel0].Tooltip)
		case id >= chargenChoice0 && id <= chargenChoice3:
			pick(pre.Heroes[id-chargenChoice0].Tooltip)
		case id == chargenForward:
			pick(pre.Forward.Tooltip)
		case id == chargenBack:
			pick(pre.Back.Tooltip)
		}
	} else if c.stage == DetailedStage {
		d := &l.Detail
		id = detailedControlAt(c, p)
		switch {
		case id >= chargenSkill0 && id <= chargenSkill4:
			_, class := c.heroParts(c.preChoice)
			if first := d.Classes[class].Tooltip; first != nil {
				slot = *first + int(id-chargenSkill0)
			}
		case id >= chargenStatMinus0 && id <= chargenStatMinus3:
			stat := int(id - chargenStatMinus0)
			return chargenStatTooltip(c, stat, false, id, font)
		case id >= chargenStatPlus0 && id <= chargenStatPlus3:
			stat := int(id - chargenStatPlus0)
			return chargenStatTooltip(c, stat, true, id, font)
		case id == chargenName:
			pick(pre.Name.Tooltip)
		}
		for i, g := range d.Stats.Value {
			r := g.Rectangle()
			if p.In(r) {
				if lines, ok := chargenAttributeLines(w, c, i); ok {
					return tooltipTarget{tooltipText, fmt.Sprintf("chargen/%d/value/%d/%d", c.stage, i, c.statValue[i]), lines, font}
				}
			}
			if p.In(image.Rect(d.Stats.LabelLeft, r.Min.Y, r.Min.X, r.Max.Y)) {
				slot = d.Stats.LabelTooltip + i
			}
		}
		if p.In(d.Stats.Pool.Rectangle()) {
			slot = d.Stats.PoolTooltip
		}
		if card := d.Card.Rect.Rectangle(); slot == -1 && p.In(card) {
			return characterStatsTooltip(c.CardView(), w, p)
		}
		doll := c.dollHover()
		if lines, n, ok := doll.TipAt(p); ok && slot == -1 {
			return doll.Tip.Target(lines, font, n)
		}
	}
	return mainTooltip(w, slot, fmt.Sprintf("chargen/%d/%d/%d", c.stage, id, slot), font)
}

// chargenAttributeLines is "label = value" (TEXT-082).
func chargenAttributeLines(w Words, c *Chargen, stat int) ([]string, bool) {
	l := c.layout()
	if l == nil {
		return nil, false
	}
	slot := l.Detail.Stats.ValueLabel + stat
	if slot >= len(w.Hover) || w.Hover[slot] == "" || stat < 0 || stat >= len(c.statValue) {
		return nil, false
	}
	return tooltipLines(fmt.Sprintf("%s = %d", w.Hover[slot], c.statValue[stat])), true
}

// chargenStatTooltip is the raise cost and lower refund text (TEXT-082).
func chargenStatTooltip(c *Chargen, stat int, raise bool, id chargenControl, font *text.Font) tooltipTarget {
	s, ok := c.StatStepText(stat, raise)
	if !ok {
		return tooltipTarget{}
	}
	return tooltipTarget{tooltipText, fmt.Sprintf("chargen/%d/step/%d/%d", c.stage, id, c.statValue[stat]), []string{s}, font}
}

// settingsTooltip is the installed hint of the settings control under the
// pointer, enabled or not (TEXT-219).
func (a *App) settingsTooltip(p image.Point) tooltipTarget {
	page, ok := a.flow.settingsPage()
	if !ok && a.flow.screen == ScreenGameMenu && a.flow.modUI.dynamic != nil {
		if at, hit := a.gameMenuButtonAt(appInput{CursorX: a.tooltipPoint.X, CursorY: a.tooltipPoint.Y}); hit {
			row := a.flow.menuRows()[at]
			if row.Mod > 0 {
				return a.entryTip(row.Mod-1, row.bounds)
			}
		}
	}
	if !ok || a.tooltip.baseFont == nil {
		return tooltipTarget{}
	}
	title := controlLayout{{rect: page.dialog.Rect(24, 16, page.titleSpan-24, 40), Disabled: page.titleHint == ""}}
	if _, hit := title.hit(p); hit {
		return tooltipTarget{tooltipText, "setting/title", tooltipLines(page.titleHint), a.tooltip.baseFont}
	}
	if page.room != nil {
		if hint, hit := page.room.tooltip(a, p); hit {
			return hint
		}
	}
	var hints []string
	var rows controlLayout
	for i, c := range page.layout(a).controls {
		if _, in := (controlLayout{{rect: c.area(c.rect)}}).under(p); in && len(c.tabHints) > 0 {
			if part, n := c.tabs.layout(c.rect, menuFit(a.flow.menuFont)).hit(p); part == popupTab && n >= 0 && n < len(c.tabHints) {
				c.hint = c.tabHints[n]
			}
		}
		if _, on := (controlLayout{{rect: c.area(c.rect)}}).under(p); on && len(c.tip) > 0 {
			kind := tooltipText
			if c.item {
				kind = tooltipItem
			}
			return tooltipTarget{kind, fmt.Sprintf("setting/%d", i), c.tip, a.tooltip.baseFont}
		}
		if _, on := (controlLayout{{rect: c.area(c.rect)}}).under(p); on && (c.openOnRelease || c.kind == settingsList && a.flow.screen == ScreenMod) {
			if n, hit := c.entryAt(p); hit {
				hint := a.flow.modListHint(c, n)
				return tooltipTarget{tooltipText, fmt.Sprintf("setting/%d/%d", i, n), tooltipLines(hint), a.tooltip.baseFont}
			} else {
				c.hint = ""
			}
		}
		hints = append(hints, c.hint)
		if c.hint != "" {
			rect := c.hintRect
			if rect.Empty() {
				rect = c.hit()
			}
			rows = append(rows, controlRow{id: i, rect: c.area(rect)})
		}
	}
	r, ok := rows.under(p)
	if !ok {
		if page.room != nil {
			var panels controlLayout
			children := a.flow.modUI.dynamic.page.Children
			for i, panel := range children {
				if panel.Kind == "panel" && panel.Hint != "" {
					panels = append(panels, controlRow{id: i, rect: panel.Rect})
				}
			}
			if hit, ok := panels.hit(p); ok {
				return tooltipTarget{tooltipText, fmt.Sprintf("panel/%d", hit.id), tooltipLines(a.flow.menuText(children[hit.id].Hint)), a.tooltip.baseFont}
			}
		}
		return tooltipTarget{}
	}
	return tooltipTarget{tooltipText, fmt.Sprintf("setting/%d", r.id), tooltipLines(hints[r.id]), a.tooltip.baseFont}
}

// pickerTooltip is the map list's hover (TEXT-083): the cursor x alone picks
// the row's description or the installed caption of a metadata column.
func (a *App) pickerTooltip(p image.Point) tooltipTarget {
	if a.flow.picker == nil || a.tooltip.baseFont == nil || !a.flow.picker.InList(p) {
		return tooltipTarget{}
	}
	column := MapListColumnAt(p.X)
	if column > 0 {
		lines, ok := mapListColumnLines(a.flow.words, column)
		if !ok {
			return tooltipTarget{}
		}
		return tooltipTarget{tooltipText, fmt.Sprintf("maplist-column/%d", column), lines, a.tooltip.baseFont}
	}
	row, ok := a.flow.picker.RowAt(p)
	if !ok {
		return tooltipTarget{}
	}
	rows := a.flow.picker.Rows()
	if row < 0 || row >= len(rows) {
		return tooltipTarget{}
	}
	lines, ok := mapListHoverLines(a.flow.words, rows[row])
	if !ok {
		return tooltipTarget{}
	}
	return tooltipTarget{tooltipText, fmt.Sprintf("maplist/%d", row), lines, a.tooltip.baseFont}
}

// mapListHoverLines is the description column's hint: the row's own decoded
// description, null for a row whose metadata did not decode.
func mapListHoverLines(w Words, row PickerRow) ([]string, bool) {
	if row.Description == "" {
		return nil, false
	}
	return tooltipLines(row.Description), true
}

// mapListColumnLines is a metadata column's hint: dialogs.txt[134], [135] or
// [136] for the size column and the two record-word columns.
func mapListColumnLines(w Words, column int) ([]string, bool) {
	caption := ""
	switch column {
	case 1:
		caption = w.MapListSize
	case 2, 3:
		caption = w.MapListColumns[column-2]
	}
	if caption == "" {
		return nil, false
	}
	return tooltipLines(caption), true
}

// MapListHint is one column's hint, exported for cmd/tooltipshot; column 0 is
// row's description.
func MapListHint(w Words, row PickerRow, column int) ([]string, bool) {
	if column == 0 {
		return mapListHoverLines(w, row)
	}
	return mapListColumnLines(w, column)
}

// pageTooltip is the hover caption over the open save or load page: the save
// page's name hint over its name box, a button's own hint, and a listed row's
// detail where the page gives its rows a hint.
func (a *App) pageTooltip(p image.Point) tooltipTarget {
	v, open := a.flow.openPage()
	if !open || v.list == nil || v.ui.confirm || v.ui.mismatch != nil || v.ui.connect.open() || v.ui.renaming || a.tooltip.baseFont == nil {
		return tooltipTarget{}
	}
	if v.page.NameHint != "" && v.page.layout().holds(pageNameControl, p) {
		return tooltipTarget{tooltipText, "page/name", tooltipLines(v.page.NameHint), a.tooltip.baseFont}
	}
	for i, b := range v.page.Buttons {
		if b.Hint != "" && v.page.layout().holds(i, p) {
			return tooltipTarget{tooltipText, fmt.Sprintf("page/button/%d", i), tooltipLines(b.Hint), a.tooltip.baseFont}
		}
	}
	if !v.page.RowHint {
		return tooltipTarget{}
	}
	box := a.pageListBox(v)
	// The size and level columns of the map choice answer beside an empty part
	// of the list too (R2-ENGINE-6111).
	if x := p.X - box.Rect.Min.X; v.ui.choice.open && len(v.page.Columns) != 0 && x >= mapHintSizeX && box.holds(p) {
		column := 1
		if x >= mapHintLevelX {
			column = 3
		}
		lines, _ := mapListColumnLines(a.flow.words, column)
		return tooltipTarget{tooltipText, fmt.Sprintf("page/column/%d", column), lines, a.tooltip.baseFont}
	}
	entry, ok := box.visibleEntryAt(v.list, p)
	if !ok {
		return tooltipTarget{}
	}
	if v.ui.choice.open {
		r := v.list.Rows()[entry]
		if r.Description == "" {
			r.Description, _, _ = strings.Cut(r.Text, "\t")
		}
		lines, _ := mapListHoverLines(a.flow.words, r)
		return tooltipTarget{tooltipText, fmt.Sprintf("page/row/%d", entry), lines, a.tooltip.baseFont}
	}
	i := entry - v.first()
	if i < 0 || i >= len(v.saves) || v.saves[i].Detail == "" {
		return tooltipTarget{}
	}
	return tooltipTarget{tooltipText, fmt.Sprintf("page/row/%d", entry), []string{v.saves[i].Detail}, a.tooltip.baseFont}
}

func (v *TownRoomView) paneTooltip(w Words, p image.Point) (tooltipTarget, bool) {
	if b := v.BookView; b != nil && b.covers(p) {
		lines, _ := b.hintAt(p)
		return b.Tip.Target(lines, b.Font, 0), true
	}
	if hint := characterTooltip(v.Hero, w, p); hint.key() != "" {
		return hint, true
	}
	for _, doll := range [2]DollHover{v.heroDollHover(), v.candidateDollHover()} {
		if lines, slot, ok := doll.TipAt(p); ok {
			return doll.Tip.Target(lines, v.Font, slot), true
		}
	}
	return tooltipTarget{}, false
}

func (r *roomForm) tooltip(a *App, p image.Point) (tooltipTarget, bool) {
	v := &r.view
	if r.covers(p) {
		if r.pack == nil {
			return tooltipTarget{tooltipText, "bag", tooltipLines(a.flow.menuWord("mods.room.pack")), v.Font}, true
		}
		if edge, ok := r.pack.Layout.packEdges().hit(p); ok {
			return mainTooltip(a.flow.words, packTipSlot(2*edge.id-1, false), "pack", v.Font), true
		}
		money := false
		if cell, ok := r.pack.Layout.packCells().hit(p); ok {
			item := r.pack.Pack[cell.id]
			if lines, has := item.hoverLines(); has {
				return tooltipTarget{tooltipItem, fmt.Sprintf("pack/%d", cell.id), lines, v.Font}, true
			}
			money = item.Money
		}
		return mainTooltip(a.flow.words, packTipSlot(0, money), "pack", v.Font), true
	}
	return v.paneTooltip(a.flow.words, p)
}

func (a *App) entryTip(i int, rect image.Rectangle) tooltipTarget {
	f := a.flow
	if i < 0 || i >= len(f.modUI.screens) {
		return tooltipTarget{}
	}
	s := f.modUI.screens[i]
	if s.Entry == nil {
		return tooltipTarget{}
	}
	hint := f.menuText(s.Entry.Hint)
	full := f.menuText(s.MenuLabel)
	_, cut := a.entryPush(i, rect)
	clipped := cut != ""
	switch f.screen {
	case ScreenGameMenu:
		shown, _ := f.fitMenuRowLabel(f.menuDisplayText(s.MenuLabel))
		clipped = shown != f.menuDisplayText(s.MenuLabel)
	case ScreenMenu:
		clipped = a.fitModText(s.MenuLabel, rect.Dx()-12) != s.MenuLabel
	}
	if clipped {
		hint = captionHint(full, hint)
	}
	return tooltipTarget{tooltipText, fmt.Sprintf("mod/%d", i), tooltipLines(hint), a.tooltip.baseFont}
}

func (a *App) menuEntryTip(p image.Point) tooltipTarget {
	ids := a.flow.modEntries(false, nil)
	var buttons controlLayout
	for i, rect := range modMenuEntryRects(len(ids)) {
		buttons = append(buttons, controlRow{id: ids[i], rect: rect})
	}
	if row, hit := buttons.hit(p); hit {
		return a.entryTip(row.id, row.rect)
	}
	return tooltipTarget{}
}

func (a *App) focusedEntryTip() (tooltipTarget, image.Point) {
	f := a.flow
	switch f.screen {
	case ScreenMenu:
		press := f.modUI.press
		ids := f.modEntries(false, nil)
		if i := press.focus - 1; press.taken && i >= 0 && i < len(ids) && f.menuBox == nil {
			r := modMenuEntryRects(len(ids))[i]
			return a.entryTip(ids[i], r), r.Max
		}
	case ScreenGameMenu:
		if f.menuList == nil {
			break
		}
		rows := f.menuRows()
		if i := f.menuList.Selection(); i >= 0 && i < len(rows) && rows[i].Mod > 0 {
			top, _ := f.menuList.Visible()
			panel := gameMenuPanelRectFor(f.menuPanelSurface(), rows, f.menuGeometryProfile())
			r := gameMenuRowRect(panel, i-top)
			return a.entryTip(rows[i].Mod-1, r), r.Max
		}
	}
	return tooltipTarget{}, image.Point{}
}
