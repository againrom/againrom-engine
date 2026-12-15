package ui

import "testing"

// Showing the character list again after a session reads the selected
// character's file again: the gold the list shows is the file's now.
func TestCharacterListReturnShowsTheFileNow(t *testing.T) {
	for name, a := range multiplayerApps(t) {
		t.Run(name, func(t *testing.T) {
			calls := &characterStoreCalls{rows: []SaveEntry{{Name: "b.a2c", Label: "Beta"}}}
			files := fakeCharacterFiles(calls)
			gold := int64(1000)
			files.Sheet = func(string) (CharacterSheet, bool) {
				return CharacterSheet{Counts: [4]int64{gold, 5, 0, 2}}, true
			}
			a.SetCharacterFiles(files)
			if err := a.HeadlessActivate("multi player"); err != nil {
				t.Fatal(err)
			}
			shown := func() int64 {
				t.Helper()
				s, ok := a.flow.characterSheet(a.flow.loadView())
				if !ok {
					t.Fatal("the selected character row has no sheet")
				}
				return s.Counts[0]
			}
			if got := shown(); got != 1000 {
				t.Fatalf("the list shows gold %d, want 1000", got)
			}
			gold = 1750
			a.flow.showCharacters(ScreenMenu, func(s SaveEntry) bool { return s.Name == "b.a2c" })
			if got := shown(); got != 1750 {
				t.Fatalf("after the return the list shows gold %d, want the file's 1750", got)
			}
		})
	}
}
