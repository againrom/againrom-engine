package ui

import (
	"fmt"
	"image"
	"image/draw"
	"strings"
	"time"

	"againrom/pkg/render/text"

	"github.com/hajimehoshi/ebiten/v2"
)

func (a *App) updateTooltip(in appInput, now time.Time, changed bool) {
	defer func() { a.tooltipSurface = nil }()
	point := image.Pt(in.CursorX, in.CursorY)
	if d := a.flow.modUI.dynamic; d != nil && (a.flow.screen == ScreenMenu || a.flow.screen == ScreenGameMenu) {
		if changed || in.Unfocused || point != a.tooltipPoint || in.PrimaryPressed {
			d.keyFocus = false
		} else if windowWalk(in) != 0 || in.Up || in.Down {
			d.keyFocus = true
		}
	}
	a.tooltipPoint = point
	if a.flow.viewer != nil {
		a.flow.viewer.tooltip, a.flow.viewer.tooltipManaged = &a.tooltip, true
	}
	blocked := changed || in.Unfocused || a.cutscene != nil || a.cutsceneDrain ||
		in.AnyKey || in.AnyHeld || in.PrimaryPressed || in.PrimaryReleased ||
		in.SecondaryPressed || in.SecondaryReleased || in.Viewer.PrimaryDown ||
		in.Viewer.SecondaryDown || wheeled(in)
	if blocked {
		a.tooltip.observe(now, a.tooltipPoint, "", true)
		return
	}
	a.tooltip.observe(now, a.tooltipPoint, a.tooltipTarget().key(), false)
}

func (v *Viewer) updateTooltip(in Input, now time.Time) {
	if v.tooltipManaged {
		return
	}
	if v.tooltip == nil {
		v.tooltip = &tooltipController{delay: DefaultTooltipDelay}
	}
	blocked := in.Unfocused || in.PrimaryDown || in.SecondaryDown || wheeled(in) ||
		in.PanLeft || in.PanRight || in.PanUp || in.PanDown || v.popupOpen() || v.dragActive
	v.tooltip.observe(now, image.Pt(in.CursorX, in.CursorY), v.tooltipTarget().key(), blocked)
}

func (v *Viewer) SetTooltipDelay(ms int) {
	if v.tooltip == nil {
		v.tooltip = &tooltipController{}
	}
	v.tooltip.setDelay(ms)
}

func (v *Viewer) tooltipTarget() tooltipTarget {
	if !v.hasCursor || v.popupOpen() || v.dragActive ||
		!image.Pt(v.cursorX, v.cursorY).In(image.Rect(0, 0, v.frameW, v.frameH)) {
		return tooltipTarget{}
	}
	if v.goldModalOpen() {
		return v.goldTooltip()
	}
	if o := v.modOverlay; o != nil && o.viewer == v {
		if t := o.host.modTip(v, image.Pt(v.cursorX, v.cursorY)); t.key() != "" {
			return t
		}
	}
	if lines, ok := v.hoveredItemInfoAt(v.cursorX, v.cursorY); ok {
		return v.itemTip().Target(lines, v.font, 0)
	}
	// Unavailable answers no target rather than falling through to whatever
	// sits under the same rectangle (TEXT-HOVERTEXT-052's required
	// availability bit): a cell the selected units cannot cast states
	// nothing, exactly as spellbookEntryAt still lets it be CLICKED so a
	// player can see which catalog cells exist at all.
	if i, ok := v.spellbookEntryAt(v.cursorX, v.cursorY); ok && i >= 0 && i < len(v.spellbook) {
		if spell := v.spellbook[i]; !spell.Unavailable {
			return tooltipTarget{tooltipSpell, fmt.Sprintf("spell/%d", spell.ID), spell.Info, v.font}
		}
	}
	if cell, ok := v.commandCellAt(v.cursorX, v.cursorY); ok && !v.commandCellEmpty(cell) &&
		v.commandPanelActive() {
		return tooltipTarget{tooltipCommand, fmt.Sprintf("command/%d/%d", cell, v.selectedSpell),
			tooltipLines(commandTooltipLabel(v, cell)), v.font}
	}
	return v.additionalTooltipAt(image.Pt(v.cursorX, v.cursorY))
}

func (v *Viewer) tooltipPresent() (*image.RGBA, image.Point, bool) {
	target := v.tooltipTarget()
	if !v.tooltip.visible(target.key()) {
		return nil, image.Point{}, false
	}
	return v.tooltipPicture(target)
}

func (v *Viewer) tooltipPicture(target tooltipTarget) (*image.RGBA, image.Point, bool) {
	if v.tooltip == nil {
		v.tooltip = &tooltipController{delay: DefaultTooltipDelay}
	}
	if !v.tooltipManaged {
		v.tooltip.baseFont = v.cardFont()
		if v.tooltip.baseFont == nil {
			v.tooltip.baseFont = v.font
		}
	}
	at := image.Pt(v.cursorX, v.cursorY)
	// The box stands above the small button of a corner, not over it.
	if strings.HasPrefix(target.id, cornerTipID) {
		if rect := v.cornerAt(image.Pt(v.cursorX, v.cursorY)); !rect.Empty() {
			at.Y = min(at.Y, rect.Min.Y)
		}
	}
	return v.tooltip.picture(target, at, image.Rect(0, 0, v.frameW, v.frameH))
}

func (a *App) tooltipPresent(bounds image.Rectangle) (*image.RGBA, image.Point, bool) {
	if a.flow == nil || a.cutscene != nil || a.cutsceneDrain {
		return nil, image.Point{}, false
	}
	if d := a.flow.modUI.dynamic; d != nil && d.keyFocus {
		if target, at := a.focusedEntryTip(); target.key() != "" {
			return a.tooltip.styled(target, at, bounds, a.hoverStyle())
		}
	}
	target := a.tooltipTarget()
	if !a.tooltip.visible(target.key()) {
		return nil, image.Point{}, false
	}
	point, ok := a.flow.menuPlacement().transform.tip(a, a.tooltipPoint.X, a.tooltipPoint.Y)
	if !ok && a.flow.screen == ScreenTown && a.flow.modUI.dynamic != nil {
		point, ok = a.place.WindowToFrameExtended(a.tooltipPoint.X, a.tooltipPoint.Y)
		point.X = min(point.X, bounds.Max.X-1)
	}
	if !ok {
		return nil, image.Point{}, false
	}
	return a.tooltip.styled(target, point, bounds, a.hoverStyle())
}

// hoverStyle is the generator description's hover style while the generator
// shows, the game's hover style (SetHoverStyle) on every other screen.
func (a *App) hoverStyle() *hoverStyle {
	if a.flow == nil || a.flow.screen != ScreenChargen {
		return a.tooltip.style
	}
	if l := a.flow.chargen.layout(); l != nil {
		return l.Hover.style()
	}
	return a.tooltip.style
}

// SetHoverStyle gives every hover box outside the generator the game's
// hover style h, drawn in font, the font h names. A nil h or font keeps the
// shared hover help.
func (a *App) SetHoverStyle(h *GeneratorHover, font *text.Font) {
	a.tooltip.style = NewHoverLook(h, font).hoverStyle()
}

// HoverLook is the game's hover style drawn in the font it names, as every
// hover box outside the generator draws it; nil is the shared hover help.
type HoverLook struct{ style *hoverStyle }

// NewHoverLook is h drawn in font; nil when either is nil.
func NewHoverLook(h *GeneratorHover, font *text.Font) *HoverLook {
	s := h.style()
	if s == nil || font == nil {
		return nil
	}
	s.font = font
	return &HoverLook{s}
}

func (l *HoverLook) hoverStyle() *hoverStyle {
	if l == nil {
		return nil
	}
	return l.style
}

func (a *App) drawTooltip(dst *ebiten.Image) {
	// The tooltip is its own composed picture, pasted at at (DIV-1385, owner
	// decision method C) — the same coordinate-space shift overlayTownDialogue
	// applies, for the same reason: markCapture/shiftCapture are no-ops
	// outside an open capture window, so this costs nothing when smoothing
	// is off.
	start := markCapture()
	pic, at, ok := a.tooltipPresent(dst.Bounds())
	if !ok {
		return
	}
	shiftCapture(start, at)
	ensureLayerImage(&a.tooltipTexture, pic.Bounds().Size()).WritePixels(pic.Pix)
	var op ebiten.DrawImageOptions
	op.GeoM.Translate(float64(at.X), float64(at.Y))
	dst.DrawImage(a.tooltipTexture, &op)
	a.presentLog.over(pic, at)
}

func (a *App) paintTooltip(dst *image.RGBA) {
	if pic, at, ok := a.tooltipPresent(dst.Bounds()); ok {
		draw.Draw(dst, pic.Bounds().Add(at), pic, pic.Bounds().Min, draw.Over)
	}
}
