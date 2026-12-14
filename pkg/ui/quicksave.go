package ui

import (
	"errors"
	"time"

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
	v.primaryDown, v.secondaryDown = false, false
	v.rightDragging, v.rightPanned = false, false
	v.middleDragging = false
	v.paneSecondaryGrab, v.paneCornerGrab, v.minimapGrab = false, false, false
	v.cmdDragCell = -1
	v.invGrab, v.invEquipTap = false, false
	v.invClickCell, v.invWornClickCell = 0, 0
	v.dragActive, v.dragCandKind, v.dragIcon = false, dragNone, nil
	v.cancelGold()
	v.SetDollSuppressedFigure(0, 0, nil, nil)
}

func (a *App) stepQuickSave(save bool) {
	f := a.flow
	var err error
	message := f.words.SaveAcknowledgement
	// The engine words are UTF-8; the message line draws install bytes, so each
	// engine piece crosses menuText. The save acknowledgement is already an
	// install string and is left as it is.
	failed := f.menuWord("quick.save_failed")
	if save {
		if f.loadUI.quick.Save == nil {
			err = errors.New(f.word("quick.save_unavailable"))
		} else {
			err = f.loadUI.quick.Save(f.screen == ScreenMap)
		}
	} else {
		message = f.menuWord("quick.load_done")
		failed = f.menuWord("quick.load_failed")
		if f.loadUI.quick.Load == nil {
			err = errors.New(f.word("quick.load_unavailable"))
		} else {
			var open MapOpener
			var town bool
			open, town, err = f.loadUI.quick.Load()
			var notice *ModMismatch
			if notice, err = loadNoticeOf(err); err == nil && f.openLoadNotice(notice, town) {
				a.syncViewerLayout()
				return
			}
			if err == nil {
				err = f.loadPrepared(open, town)
			}
			if f.openLoadRefusal(err) {
				a.syncViewerLayout()
				return
			}
			if err == nil && notice != nil {
				message = f.menuWord("load.mods.quick_done") + ": " + f.menuText(f.modMismatchWindow(*notice).modMismatchText())
			}
		}
	}
	if err != nil {
		message = failed + ": " + f.menuText(words.Said(f.words.Engine, err))
	}
	if f.screen == ScreenMap && f.viewer != nil {
		f.viewer.PostMessage(message, MessageWhite, 15*time.Second)
	} else {
		f.sayInstall(message)
	}
	a.syncViewerLayout()
}
