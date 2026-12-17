package ui

import "image"

type promptActs struct {
	spec    func(*MapEditor) popupSpec
	clicked func(*MapEditor, image.Point, bool)
	accept  func(*MapEditor) error
}

var promptTable map[promptKind]promptActs

func init() {
	plain := func(f func(*MapEditor, image.Point)) func(*MapEditor, image.Point, bool) {
		return func(e *MapEditor, p image.Point, _ bool) { f(e, p) }
	}
	done := func(f func(*MapEditor)) func(*MapEditor) error {
		return func(e *MapEditor) error { f(e); return nil }
	}
	promptTable = map[promptKind]promptActs{
		promptLeave:       {(*MapEditor).leaveSpec, plain((*MapEditor).leavePress), (*MapEditor).leaveSaveAs},
		promptNotice:      {(*MapEditor).noticeSpec, plain((*MapEditor).noticePress), (*MapEditor).noticeContinue},
		promptTestParty:   {(*MapEditor).testPartySpec, plain((*MapEditor).testPartyPress), (*MapEditor).testPartyGo},
		promptNewMode:     {(*MapEditor).newModeSpec, plain((*MapEditor).newModePress), func(e *MapEditor) error { return e.newModeOpen(false) }},
		promptAreaTrigger: {(*MapEditor).areaTriggerSpec, plain((*MapEditor).areaTriggerPress), done((*MapEditor).areaCreate)},
		promptAreaShared:  {(*MapEditor).areaSharedSpec, plain((*MapEditor).areaSharedPress), done((*MapEditor).areaSharedContinue)},
		promptToGroup:     {(*MapEditor).toGroupSpec, (*MapEditor).toGroupPress, done((*MapEditor).toGroupChosen)},
		promptGroupWarn:   {(*MapEditor).groupWarnSpec, plain((*MapEditor).groupWarnPress), done((*MapEditor).groupWarnGo)},
		promptScriptForm:  {(*MapEditor).scriptFormSpec, plain((*MapEditor).scriptFormPress), done((*MapEditor).scriptFormGo)},
		promptDelete:      {(*MapEditor).playerDeleteSpec, plain((*MapEditor).playerDeletePress), done((*MapEditor).playerDeleteGo)},
		promptCopyLayers:  {(*MapEditor).copyLayersSpec, plain((*MapEditor).copyLayersPress), (*MapEditor).copyLayersGo},
		promptPictureCrop: {(*MapEditor).pictureCropSpec, plain((*MapEditor).cropPress), (*MapEditor).cropSave},
	}
}
