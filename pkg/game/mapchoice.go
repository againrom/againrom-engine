package game

import "againrom/pkg/ui"

// mapChoiceWords resolves the multiplayer map choice page's title, column,
// panel, button and empty-list captions from the engine's word tables (DIV-5197).
func (f *FrontEnd) mapChoiceWords() ui.MapChoiceWords {
	selector := f.textSelector()
	extras := filesOf(f.savedGame()).multiplayerMaps.Extras
	title := f.Words.Engine.Text("mapchoice.title")
	if extras {
		title = f.Words.Engine.Text("mapchoice.title.play")
	}
	return ui.MapChoiceWords{
		Extras:   extras,
		Title:    encodeEngineWord(title, selector),
		OK:       encodeEngineWord(f.Words.Engine.Text("mapchoice.ok"), selector),
		Cancel:   encodeEngineWord(f.Words.Engine.Text("mapchoice.cancel"), selector),
		Empty:    encodeEngineWord(f.Words.Engine.Text("mapchoice.empty"), selector),
		ColName:  encodeEngineWord(f.Words.Engine.Text("mapchoice.col.name"), selector),
		ColSize:  encodeEngineWord(f.Words.Engine.Text("mapchoice.col.size"), selector),
		ColLevel: encodeEngineWord(f.Words.Engine.Text("mapchoice.col.level"), selector),
		Chat:     encodeEngineWord(f.Words.Engine.Text("mapchoice.chat"), selector),
		Players:  encodeEngineWord(f.Words.Engine.Text("mapchoice.players"), selector),
	}
}

func (f *FrontEnd) mapChoiceLevelWords() [4]string {
	return [4]string{
		f.Words.Engine.Text("mapchoice.level.1"),
		f.Words.Engine.Text("mapchoice.level.2"),
		f.Words.Engine.Text("mapchoice.level.3"),
		f.Words.Engine.Text("mapchoice.level.4"),
	}
}

// MultiplayerMapChoice filters the front end's map list by the installed game's
// multiplayer map rule and builds its rows through MapPickerRows; a map
// outside bounds is listed but cannot be chosen (R2-ENGINE-2635).
func (f *FrontEnd) MultiplayerMapChoice(bounds levelBounds) (items []ui.MapChoiceItem, failed int) {
	selector := f.textSelector()
	rule := filesOf(f.savedGame()).multiplayerMaps
	kept, failed := MultiplayerMaps(f.Maps, rule)
	return MultiplayerMapItems(kept, selector, rule, f.mapChoiceLevelWords(), f.Words.Engine.Text("mapchoice.level"), bounds), failed
}

// OpenMultiplayerMapChoice opens the multiplayer map choice page on a with the
// installed game's filtered root maps, no character bounding them, and
// returns how many maps failed to decode.
func (f *FrontEnd) OpenMultiplayerMapChoice(a *ui.App, back ui.Screen, onDone func(ui.MapChoiceResult)) int {
	items, failed := f.MultiplayerMapChoice(levelBounds{})
	a.SetMapChoiceWords(f.mapChoiceWords())
	a.OpenMapChoice(items, back, onDone)
	return failed
}
