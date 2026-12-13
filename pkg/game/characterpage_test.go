package game

import (
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// The character list page's data is the game's row: the engine's title, Ok
// and New row in the install language, and Delete in both games.
func TestCharacterPageIsTheGamesRow(t *testing.T) {
	secondCharacterSounds := ui.CharacterSounds{Accept: "Click_Ok.wav", Delete: "Delete.wav", Cancel: "Undo.wav", Rename: "Rename.wav"}
	for _, tc := range []struct {
		id, lang       string
		del            bool
		title, ok, new string
		sounds         ui.CharacterSounds
	}{
		{base.ROM1EN, "english", true, "Characters", "Accept", "New Character", ui.CharacterSounds{}},
		{base.ROM1RU, "russian", true, "Персонажи", "Принять", "Новый персонаж", ui.CharacterSounds{}},
		{base.ROM2EN, "english", true, "Characters", "Accept", "New Character", secondCharacterSounds},
		{base.ROM2RU, "russian", true, "Персонажи", "Принять", "Новый персонаж", secondCharacterSounds},
	} {
		profile, ok := base.Find(tc.id)
		if !ok {
			t.Fatalf("missing profile %s", tc.id)
		}
		f := &FrontEnd{InstallResources: InstallResources{Archives: &Archives{Base: base.Match{Profile: profile}}}}
		f.Words.Engine = words.For(tc.lang)
		want := ui.CharacterPage{Title: encodeEngineWord(tc.title, 0), OK: encodeEngineWord(tc.ok, 0), New: tc.new, Delete: tc.del, Sounds: tc.sounds}
		if got := f.characterPage(); got != want {
			t.Errorf("%s: character page %+v, want %+v", tc.id, got, want)
		}
	}
}
