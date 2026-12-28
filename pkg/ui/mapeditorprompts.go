package ui

import (
	"fmt"
	"image"
	"strings"
)

// promptActs is one kind of prompt as data. promptSpecBase shows it,
// promptWindow gives its presses, promptDropdown its list and inputTarget
// its typing, so a new kind is a row of promptTable.
type promptActs struct {
	// title and help are the word ids of a typed prompt's title, the name of
	// what it asks for, and of what to type; a field prompt without them
	// takes both from its field.
	title, help string
	// fields marks a prompt that sets one of promptFields.
	fields bool
	// bytes, when set, is what a typed prompt takes of a rune: its bytes, 0
	// for none.
	bytes func(rune) int
	// typed makes the prompt's own fields when its opener gives none.
	typed func(*MapEditor) *typedFields
	// spec is the window, nil for the typed prompt's.
	spec func(*MapEditor) popupSpec
	// accept is Enter and the first button. buttons are the others by their
	// place; one it does not name leaves the prompt as the cross does.
	// first and leave, when set, stand for the first button and the cross.
	accept       func(*MapEditor) error
	buttons      map[int]func(*MapEditor)
	first, leave func(*MapEditor)
	parts        map[popupPart]func(*MapEditor, popupPress)
	// list is the prompt's drop-down and step the arrow keys' move of it.
	list func(*MapEditor) promptList
	step func(e *MapEditor, delta int)
}

// promptList is a prompt's drop-down: its list, nil for none, and whether it
// stands open. It hangs on the prompt's choice row, or on the push button
// cell when that is set.
type promptList struct {
	list *Picker
	open bool
	cell image.Rectangle
	acts dropdownActs
}

// promptList is the open prompt's drop-down.
func (e *MapEditor) promptList() promptList {
	if f := promptTable[e.prompt.kind].list; f != nil {
		return f(e)
	}
	return promptList{}
}

// promptWindow is the prompt window with its presses, whatever its kind: the
// first button accepts, the cross and a button of no act leave, and a row, a
// list row or another part does what its kind's row of promptTable says.
func (e *MapEditor) promptWindow() popupSpec {
	s, _ := e.promptSpec()
	w := promptTable[e.prompt.kind]
	enter := func(e *MapEditor) { _ = e.Key("enter") }
	first, leave := enter, func(e *MapEditor) { e.cancelPopup() }
	cross := (*MapEditor).closeWindow
	if w.first != nil {
		first = w.first
	}
	if w.leave != nil {
		leave, cross = w.leave, w.leave
	}
	row := func(c popupPress) {
		switch {
		case e.prompt.typed != nil:
			e.pressTyped(s.Rows, c.n)
		case s.Rows[c.n].Kind == popupSwitch:
			e.switchTextsInside()
		case s.Rows[c.n].Kind == popupChoice:
			e.promptList().acts.Toggle()
		}
	}
	s.Acts = popupActs{
		Close: func() { cross(e) },
		Button: func(n int) {
			act := w.buttons[n]
			if n == 0 {
				act = first
			} else if act == nil {
				act = leave
			}
			act(e)
		},
		List: func(n int, double bool) {
			s.List.Select(n)
			if double && e.prompt.kind != promptTextReplace {
				enter(e)
			}
		},
		Parts: popupParts{popupRowControl: row, popupRowLine: row},
	}
	for part, act := range w.parts {
		s.Acts.Parts[part] = func(c popupPress) { act(e, c) }
	}
	return s
}

// pathAccept is the Enter press of a prompt that hands its typed path, trimmed,
// to one action.
func pathAccept(f func(*MapEditor, string) error) func(*MapEditor) error {
	return func(e *MapEditor) error { return f(e, strings.TrimSpace(e.prompt.path)) }
}

var promptTable map[promptKind]promptActs

func init() {
	done := func(f func(*MapEditor)) func(*MapEditor) error {
		return func(e *MapEditor) error { f(e); return nil }
	}
	grid := func(f func(*MapEditor, int)) map[popupPart]func(*MapEditor, popupPress) {
		return map[popupPart]func(*MapEditor, popupPress){popupGridPart: func(e *MapEditor, c popupPress) { f(e, c.n) }}
	}
	dismiss := func(e *MapEditor) { e.message = "" }
	// field is a prompt that sets a field by accept: its choices are a list
	// or a grid of pictures.
	field := func(accept func(*MapEditor) error) promptActs {
		return promptActs{fields: true, accept: accept, parts: grid((*MapEditor).choosePromptChoice),
			list: (*MapEditor).fieldPromptList, step: (*MapEditor).stepChoice}
	}
	recipe := field(func(e *MapEditor) error { return e.setItemRecipe(e.prompt.path) })
	recipe.title, recipe.help = "editor.prompt.recipe", "editor.prompt.recipe.help"
	promptTable = map[promptKind]promptActs{
		promptLeave: {spec: (*MapEditor).leaveSpec, accept: (*MapEditor).leaveSaveAs,
			buttons: map[int]func(*MapEditor){leaveGo: func(e *MapEditor) { _ = e.runLeave(e.prompt.then) }}},
		promptGame: {spec: (*MapEditor).gameSpec, accept: func(e *MapEditor) error { return e.gameChosen(0) },
			buttons: map[int]func(*MapEditor){1: func(e *MapEditor) { _ = e.gameChosen(1) }}},
		promptGameFolder: {spec: (*MapEditor).gameFolderSpec, accept: (*MapEditor).gameFolderAsk},
		promptGamePath: {title: "editor.game.folder.title", accept: func(e *MapEditor) error {
			return e.gameFolderChosen(e.prompt, strings.TrimSpace(e.prompt.path))
		}},
		promptDraft: {spec: (*MapEditor).draftSpec, accept: (*MapEditor).draftApply, leave: (*MapEditor).draftStay,
			buttons: map[int]func(*MapEditor){1: (*MapEditor).draftDrop}},
		promptNotice: {spec: (*MapEditor).noticeSpec, accept: (*MapEditor).noticeContinue},
		promptRecovery: {spec: (*MapEditor).recoverySpec, accept: (*MapEditor).recoveryOpen,
			buttons: map[int]func(*MapEditor){recoveryForget: (*MapEditor).recoveryNoMore}},
		promptTestParty: {spec: (*MapEditor).testPartySpec, accept: (*MapEditor).testPartyGo,
			buttons: map[int]func(*MapEditor){testPartyKind: (*MapEditor).testPartyNextHero, testPartyMode: (*MapEditor).testPartySwitchMode},
			parts:   grid((*MapEditor).testPartySwitch), list: (*MapEditor).testPartyList},
		promptNewMode: {typed: func(e *MapEditor) *typedFields { return e.newModeFields("") }, spec: (*MapEditor).newModeSpec,
			accept:  func(e *MapEditor) error { return e.newModeOpen(false) },
			buttons: map[int]func(*MapEditor){newModeMulti: func(e *MapEditor) { _ = e.newModeOpen(true) }}},
		promptAreaTrigger: {spec: (*MapEditor).areaTriggerSpec, accept: done((*MapEditor).areaCreate),
			list: (*MapEditor).areaTriggerList, step: (*MapEditor).areaStep},
		promptAreaShared: {spec: (*MapEditor).areaSharedSpec, accept: done((*MapEditor).areaSharedContinue)},
		promptToGroup:    {spec: (*MapEditor).toGroupSpec, accept: done((*MapEditor).toGroupChosen)},
		promptToOwner:    {spec: (*MapEditor).ownerSpec, accept: done((*MapEditor).ownerChosen)},
		promptResizeCrop: {spec: (*MapEditor).resizeCropSpec, accept: done((*MapEditor).resizeCropGo)},
		promptGroupWarn:  {spec: (*MapEditor).groupWarnSpec, accept: done((*MapEditor).groupWarnGo)},
		promptScriptForm: {spec: (*MapEditor).scriptFormSpec, accept: done((*MapEditor).scriptFormGo)},
		promptDelete:     {spec: (*MapEditor).playerDeleteSpec, accept: done((*MapEditor).playerDeleteGo)},
		promptToMod: {spec: (*MapEditor).toModSpec, accept: (*MapEditor).toModGo,
			buttons: map[int]func(*MapEditor){1: (*MapEditor).toModOther, 2: (*MapEditor).toModMake}},
		promptModFolder: {title: "editor.addmod.title", accept: pathAccept(func(e *MapEditor, path string) error {
			e.dropPrompt()
			return e.askToMod(path)
		})},
		promptMakeMod: {spec: (*MapEditor).makeModSpec, accept: (*MapEditor).makeModGo},
		promptSaveResult: {spec: (*MapEditor).saveResultSpec, accept: done((*MapEditor).dropPrompt),
			first: func(e *MapEditor) { _ = e.saveResultOpen() }, buttons: map[int]func(*MapEditor){1: (*MapEditor).saveResultCopyPath}},
		promptCopyLayers: {spec: (*MapEditor).copyLayersSpec, accept: (*MapEditor).copyLayersGo, parts: grid((*MapEditor).copyLayersSwitch)},
		promptPictureCrop: {spec: (*MapEditor).pictureCropSpec, accept: (*MapEditor).cropSave,
			parts: map[popupPart]func(*MapEditor, popupPress){popupCanvasGround: (*MapEditor).cropPress}},
		promptRelief: {title: "editor.prompt.randomheights", spec: (*MapEditor).reliefSpec, accept: (*MapEditor).reliefApply,
			buttons: map[int]func(*MapEditor){reliefDefaultsButton: (*MapEditor).reliefDefaults}},

		// With no prompt, and over a placing, only a message shows.
		promptNone:       {first: func(e *MapEditor) { e.cancelPopup(popPrompt) }},
		promptPlace:      {accept: func(*MapEditor) error { return nil }, first: dismiss, leave: dismiss},
		promptField:      field(func(e *MapEditor) error { return e.setField(e.prompt.path) }),
		promptWorkspace:  field(func(e *MapEditor) error { return e.setField(e.prompt.path) }),
		promptItemRecipe: recipe,
		promptModChoice:  field((*MapEditor).modChoiceAccept),
		promptRectangle: {title: "editor.prompt.newmap", help: "editor.prompt.newmap.help", bytes: rectangleBytes,
			accept: func(e *MapEditor) error {
				size, ok := newMapSize(e.prompt.path)
				if !ok {
					e.message = fmt.Sprintf(e.plainWord("editor.newmap.badsize"), strings.TrimSpace(e.prompt.path))
					return nil
				}
				e.askNewMode(NewMapOfGame(ParseMapSource(e.prompt.then.source).Game, size))
				return nil
			}},
		promptForestShare: {title: "editor.prompt.share", help: "editor.prompt.share.help", bytes: editorNumericBytes,
			accept: func(e *MapEditor) error { e.setForestShare(e.prompt.path); return nil }},
		promptSave: {title: "editor.prompt.save", help: "editor.prompt.save.help", accept: pathAccept((*MapEditor).saveAs)},
		promptOpen: {title: "editor.prompt.open", help: "editor.prompt.open.help", accept: pathAccept((*MapEditor).Open)},
		promptOpenAny: {title: "editor.prompt.openany", help: "editor.prompt.openany.help", accept: func(e *MapEditor) error {
			path := strings.TrimSpace(e.prompt.path)
			e.dropPrompt()
			e.openChosenPath(path)
			return nil
		}},
		// The title is of the variable asked for.
		promptVariableLabel: {help: "editor.labels.prompt.help", accept: (*MapEditor).acceptVariable},
		promptTextReplace:   {title: "editor.texts.replace", help: "editor.texts.help", accept: (*MapEditor).acceptTextReplace},
		promptMapsFolder:    {title: "editor.mod.addmaps.title", accept: (*MapEditor).mapsFolderAccept},
	}
}

// rectangleBytes takes a new map's size, "80x80".
func rectangleBytes(r rune) int {
	if r == 'x' || r == 'X' || r == ' ' {
		return 1
	}
	return editorNumericBytes(r)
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
