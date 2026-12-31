package ui

import (
	"errors"

	"againrom/pkg/words"
)

type QuickSaveControls struct {
	// Save takes the moment of the press; its error is a refusal known then.
	Save func(onMap bool) error
	// Ended returns the outcome of each quick save that ended since the last
	// call, in the order of the presses; nil means its file stands.
	Ended    func() []error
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

// tellQuickSaves answers each quick save that ended off the frame, and says
// whether one failed.
func (f *flow) tellQuickSaves() (failed bool) {
	if f.loadUI.quick.Ended == nil {
		return false
	}
	for _, err := range f.loadUI.quick.Ended() {
		failed = f.requestSave(saveRowQuick, func() (string, error) { return "", err }) != nil || failed
	}
	return failed
}

func (a *App) stepQuickSave(save bool) {
	f := a.flow
	if save {
		press := saveRow{failed: saveRowQuick.failed} // the file is acknowledged once it stands
		f.requestSave(press, func() (string, error) {
			if f.loadUI.quick.Save == nil {
				return "", errors.New(f.word("quick.save_unavailable"))
			}
			return "", f.loadUI.quick.Save(f.screen == ScreenMap)
		})
		f.tellQuickSaves()
		a.syncViewerLayout()
		return
	}
	// The load waits for the saves asked for before it, and they are answered
	// before it is. One that failed holds this press, which would open an older
	// save in its place.
	a.FlushBackground()
	if f.tellQuickSaves() {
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
