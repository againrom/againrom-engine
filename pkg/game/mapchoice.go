package game

import (
	"image"

	"againrom/pkg/ui"
)

// mapChoiceWords resolves the multiplayer map choice page's title, column,
// panel, button and empty-list captions from the engine's word tables.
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
		Mark:     f.mapChoiceMark(),

		RefusedText: f.refusedText(),
	}
}

// mapChoiceMark is the picture beside the chosen map, or nil for a game whose
// screens name none (R2-ENGINE-5862).
func (f *FrontEnd) mapChoiceMark() *image.RGBA {
	if f.Archives == nil || f.Archives.Containers == nil {
		return nil
	}
	d := ScreensDescription(f.profile())
	if d.Art("map-choice") == nil {
		return nil
	}
	set, err := loadScreen(f.Archives.artSource(), d, "map-choice")
	if err != nil {
		return nil
	}
	return rgbaOf(set.Picture("mark"))
}

// mapChoiceLevelWords are the words of levels 1 to 4 in UTF-8, as the map
// list's rows are: the install's where it has them (R2-ENGINE-5859), read from
// the bytes its font draws, else the engine's.
func (f *FrontEnd) mapChoiceLevelWords() [4]string {
	words := [4]string{
		f.Words.Engine.Text("mapchoice.level.1"),
		f.Words.Engine.Text("mapchoice.level.2"),
		f.Words.Engine.Text("mapchoice.level.3"),
		f.Words.Engine.Text("mapchoice.level.4"),
	}
	for i := range words {
		if s := f.Words.MapLevels[i]; s != "" {
			words[i] = fontTextCodec{f.textSelector()}.Decode([]byte(s))
		}
	}
	return words
}

// MultiplayerMapChoice filters the front end's map list by the installed game's
// multiplayer map rule and builds its rows through MapPickerRows; a map
// outside bounds is listed but cannot be chosen (R2-ENGINE-2635).
func (f *FrontEnd) MultiplayerMapChoice(bounds levelBounds) (items []ui.MapChoiceItem, failed int) {
	kept, failed := MultiplayerMaps(f.Maps, filesOf(f.savedGame()).multiplayerMaps)
	return f.multiplayerItems(kept, bounds), failed
}

// multiplayerItems are the map choice rows of kept.
func (f *FrontEnd) multiplayerItems(kept []MapEntry, bounds levelBounds) []ui.MapChoiceItem {
	rule := filesOf(f.savedGame()).multiplayerMaps
	return MultiplayerMapItems(kept, f.textSelector(), rule, f.mapChoiceLevelWords(), f.Words.Engine.Text("mapchoice.level"), bounds)
}

// multiplayerMapFeed opens a fresh discovery-order stream over the install's
// maps folder and received-maps folder, or over f.Maps when no disk root exists.
func (f *FrontEnd) multiplayerMapFeed(bounds levelBounds, store CharacterStore) ui.MapChoiceFeed {
	if f.Archives == nil || f.Archives.Root == "" {
		items, _ := f.MultiplayerMapChoice(bounds)
		return ui.MapChoiceFeed{First: items}
	}
	dir, err := DirMaps(f.Archives.Root, f.Archives.Loose)
	if err != nil {
		return ui.MapChoiceFeed{}
	}
	selector := f.textSelector()
	mark := encodeEngineWord(f.Words.Engine.Text("mapchoice.received"), selector)
	return StartMultiplayerMapFeed(dir, keptMapDir(store), mark, selector,
		filesOf(f.savedGame()).multiplayerMaps, f.mapChoiceLevelWords(), f.Words.Engine.Text("mapchoice.level"), bounds)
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
