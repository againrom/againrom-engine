package ui

import (
	"image"
	"strings"
)

type promptActs struct {
	// spec and clicked are nil for a prompt drawn and clicked by the generic
	// prompt window; accept is the Enter press every row sets.
	spec    func(*MapEditor) popupSpec
	clicked func(*MapEditor, image.Point, bool)
	accept  func(*MapEditor) error
}

// pathAccept is the Enter press of a prompt that hands its typed path, trimmed,
// to one action.
func pathAccept(f func(*MapEditor, string) error) func(*MapEditor) error {
	return func(e *MapEditor) error { return f(e, strings.TrimSpace(e.prompt.path)) }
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

		promptPlace:      {accept: func(*MapEditor) error { return nil }},
		promptField:      {accept: func(e *MapEditor) error { return e.setField(e.prompt.path) }},
		promptWorkspace:  {accept: func(e *MapEditor) error { return e.setField(e.prompt.path) }},
		promptItemRecipe: {accept: func(e *MapEditor) error { return e.setItemRecipe(e.prompt.path) }},
		promptModChoice:  {accept: (*MapEditor).modChoiceAccept},
		promptRectangle: {accept: func(e *MapEditor) error {
			e.askNewMode(MapSourceKey(SourceNew, strings.TrimSpace(e.prompt.path)))
			return nil
		}},
		promptForestShare: {accept: func(e *MapEditor) error { e.setForestShare(e.prompt.path); return nil }},
		promptRelief:      {(*MapEditor).reliefSpec, plain((*MapEditor).reliefPress), (*MapEditor).reliefApply},
		promptSave:        {accept: pathAccept((*MapEditor).saveAs)},
		promptOpen:        {accept: pathAccept((*MapEditor).Open)},
		promptOpenAny: {accept: func(e *MapEditor) error {
			path := strings.TrimSpace(e.prompt.path)
			e.dropPrompt()
			e.openChosenPath(path)
			return nil
		}},
		promptVariableLabel: {accept: (*MapEditor).labelVariablePrompt},
		promptMapsFolder:    {accept: (*MapEditor).mapsFolderAccept},
	}
}

func (e *MapEditor) modChoiceAccept() error {
	pick, chosen := e.prompt.pick, strings.TrimSpace(e.prompt.path)
	e.dropPrompt()
	if pick == nil {
		return nil
	}
	// The chosen number goes before the map's path, as the action takes it.
	return e.modAction(pick.key, chosen+"|"+pick.value)
}

func (e *MapEditor) mapsFolderAccept() error {
	folder, key := strings.TrimSpace(e.prompt.path), e.prompt.scope
	if key == "" {
		key = "addmaps"
	}
	e.dropPrompt()
	return e.modAction(key, folder)
}
