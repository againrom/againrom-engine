package ui

import (
	"errors"

	"againrom/pkg/words"
)

type QuickSaveControls struct {
	Save func(onMap bool) error
	Load func() (MapOpener, bool, error)
}

func (a *App) SetQuickSaveControls(c QuickSaveControls) { a.flow.loadUI.quick = c }

func (v *Viewer) cancelPointerGesture() {
	v.dragging, v.held, v.boxing = false, false, false
	v.dragMoved = 0
	v.dragWinPath = windowDragPath{}
	v.primaryDown, v.secondaryDown = false, false
	v.rightDragging, v.rightPanned = false, false
	v.middleDragging = false
	v.paneSecondaryGrab, v.paneCornerGrab, v.minimapGrab = false, false, false
	v.cmdDragCell = -1
	// Gold in the hand keeps its drag, and the next release resolves it.
	hand := v.goldInHand()
	v.invGrab, v.invEquipTap = hand, false
	v.invClickCell, v.invWornClickCell = 0, 0
	if !hand {
		v.dragActive, v.dragCandKind, v.dragIcon = false, dragNone, nil
	}
	v.cancelGold()
	v.SetDollSuppressedFigure(0, 0, nil, nil)
}

func (a *App) stepQuickSave(save bool) {
	f := a.flow
	if save {
		f.requestSave(saveRowQuick, func() (string, error) {
			if f.loadUI.quick.Save == nil {
				return "", errors.New(f.word("quick.save_unavailable"))
			}
			return "", f.loadUI.quick.Save(f.screen == ScreenMap)
		})
		a.syncViewerLayout()
		return
	}
	// The engine words are UTF-8; the message line draws install bytes, so each
	// engine piece crosses menuText.
	message := f.menuWord("quick.load_done")
	var err error
	if f.loadUI.quick.Load == nil {
		err = errors.New(f.word("quick.load_unavailable"))
	} else {
		notice, handled, loadErr := f.loadRequest(f.loadUI.quick.Load)
		if handled {
			a.syncViewerLayout()
			return
		}
		err = loadErr
		if err == nil && notice != nil {
			message = f.menuWord("load.mods.quick_done") + ": " + f.menuText(f.modMismatchWindow(*notice).modMismatchText())
		}
	}
	if err != nil {
		message = f.menuWord("quick.load_failed") + ": " + f.menuText(words.Said(f.words.Engine, err))
	}
	f.postLine(message)
	a.syncViewerLayout()
}
