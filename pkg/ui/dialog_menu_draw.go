package ui

import (
	"image"
	"image/color"
	"image/draw"

	"againrom/pkg/render/frame"
	"againrom/pkg/render/text"
)

// GameMenuPanel is the CPU image uploaded by the windowed menu. The map or town
// beneath it is composed independently, with the same centered modal placement.
func (a *App) GameMenuPanel() (pic *image.RGBA) {
	defer func() {
		if a != nil {
			a.flow.menuPlacement().tipOnPanel.paint(a, pic)
		}
	}()
	if a == nil || a.flow == nil || a.flow.menuFont == nil && a.flow.screen != ScreenDocuments {
		return nil
	}
	if a.flow.screen != ScreenGameMenu {
		return a.flow.menuPlacement().underlay.layer(a)
	}
	return a.flow.openMenuView().picture(a)
}

// menuListPicture is a game-menu page drawn as the menu's list, with the
// save acknowledgement under it.
func (a *App) menuListPicture() *image.RGBA {
	dst := composeGameMenuPanel(a.flow.menuFont, a.flow.menuPanelSurface(), a.flow.menuRows(), a.flow.menuList, a.flow.menuArt, a.menuPointer(), a.flow.menuGeometryProfile())
	a.drawMenuAcknowledgement(dst)
	return dst
}

func (a *App) drawMenuAcknowledgement(dst *image.RGBA) {
	if message := a.gameMenuAcknowledgement(); message != "" {
		font := a.flow.menuFont
		r := image.Rect(pickerLeft, pickerMessageY, pickerLeft+pickerCols*pickerAdvance, pickerMessageY+pickerLine)
		message = menuFit(font).Fit(message, r.Dx())
		font.Draw(dst.SubImage(r).(*image.RGBA), message, r.Min.X, r.Min.Y, color.RGBA{255, 255, 255, 255})
	}
}

func (a *App) gameMenuAcknowledgement() string {
	if a.flow.menuFont == nil || a.flow.msg == "" {
		return ""
	}
	message := a.flow.saveAcknowledgement()
	if a.flow.msg == message || a.flow.msg == a.flow.saveRefused || a.flow.msg == a.flow.modUI.said {
		return a.flow.msg
	}
	return ""
}

// gameMenuPointer is what the menu buttons read of the pointer: where it is
// on the frame, and which button holds the press latch.
type gameMenuPointer struct {
	at    image.Point
	ok    bool
	press buttonLatch
}

// menuPointer is the pointer state the menu panel is drawn with.
func (a *App) menuPointer() gameMenuPointer {
	p, ok := a.pointerFrame()
	return gameMenuPointer{at: p, ok: ok, press: a.flow.menuPress.buttonLatch}
}

// composeGameMenuPanel draws the frame and one push button per row
// (MENU-115, MENU-ART-014). The selected row is the keyboard focus and the
// one lit button. Hover lights a button only with the focus.
func composeGameMenuPanel(font *text.Font, s gameMenuSurface, rows []gameMenuRow, list *Picker, art *DialogFrame, pointer gameMenuPointer, at ...menuPlacer) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, frame.W, frame.H))
	panel := gameMenuPanelRectFor(s, rows, at...)
	spec := Dialog{Box: dst.Bounds(), Frames: []dialogFrame{placementOf(at).frame(windowFrame(panel, art))}}
	if list != nil {
		top, count := list.Visible()
		for slot := 0; slot < count && top+slot < len(rows); slot++ {
			row := rows[top+slot]
			r := gameMenuRowRect(panel, slot)
			if row.button() {
				focused := top+slot == list.Selection()
				inside := pointer.ok && pointer.at.In(r)
				spec.Pushes = append(spec.Pushes, pushButton{Rect: r, Label: row.Label, Literal: row.Literal, Hover: inside && focused,
					Focus: focused, Pressed: pointer.press.Pressed(top + slot),
					Inside: inside, Disabled: !row.Enabled})
				continue
			}
			line := dialogLine{Runs: []inkRun{{Text: row.text()}}, At: image.Pt(r.Min.X+gameMenuTextX, r.Min.Y+(gameMenuRowPitch-font.Height())/2), Clip: r, Ink: gameMenuText}
			if !row.Enabled && !row.Status {
				line.Dim = r
			}
			spec.Lines = append(spec.Lines, line)
		}
	}
	drawDialog(dst, font, spec)
	return dst
}

// dimDisabledRow dims row r of dst as a disabled row is, and tells the text
// overlay that the glyphs captured since start now stand under the dim.
func dimDisabledRow(dst *image.RGBA, r image.Rectangle, start int) {
	draw.Draw(dst, r, &image.Uniform{C: gameMenuDisabled}, image.Point{}, draw.Over)
	text.TintSince(start, r, gameMenuDisabled)
}
