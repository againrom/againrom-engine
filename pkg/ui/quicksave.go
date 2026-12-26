package ui

import (
	"errors"

	"againrom/pkg/words"
)

type QuickSaveControls struct {
	Save     func(onMap bool) error
	Load     func() (MapOpener, bool, error)
	Fallback func() string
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
		v.endDrag()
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
	load := f.loadUI.quick.Load
	if load == nil {
		load = func() (MapOpener, bool, error) { return nil, false, words.Refuse("quick.load_unavailable") }
	}
	f.requestLoad(loadRow{say: func(f *flow, engine string) { f.postLine(f.menuText(engine)) }, fallback: f.loadUI.quick.Fallback,
		lead: f.word("quick.load_failed"), done: f.word("quick.load_done"), modded: f.word("load.mods.quick_done") + ": "}, load)
	a.syncViewerLayout()
}
