package ui

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"againrom/pkg/words"
)

var cyrillicRune = regexp.MustCompile(`[а-яА-Я]`)

func TestChargenRefusalsAndPickerHeaderReadInTheInstallLanguage(t *testing.T) {
	for _, lang := range []string{"english", "russian"} {
		t.Run(lang, func(t *testing.T) {
			book := words.For(lang)
			a := newTestApp(t, appRows(3), okLoader(t))
			a.flow.words.Engine = book
			if err := a.OpenChargen(NewChargen(chargenIllegalSetup()), func(ChargenResult) (MapOpener, error) { return nil, nil }); err != nil {
				t.Fatal(err)
			}
			a.confirmChargen(a.flow.chargen)
			if want := a.flow.menuText(book.Text("chargen.refuse.spread")); a.flow.msg != want {
				t.Fatalf("the refusal reads %q, want %q", a.flow.msg, want)
			}
			if got := cyrillicRune.MatchString(book.Text("chargen.refuse.spread")); got != (lang == "russian") {
				t.Fatalf("the refusal word has Cyrillic %v in %s", got, lang)
			}
			header := a.flow.pickerHeader()
			if !strings.Contains(header, words.For("").Text("picker.title")) || cyrillicRune.MatchString(header) {
				t.Fatalf("the map list header reads %q in %s", header, lang)
			}
			failure := loadFailure(book, "s", &SaveFileError{Reason: SaveFileDamaged, Err: errors.New("sim: invalid flight release run")})
			if want := "s: " + book.Text("load.failure.damaged"); failure != want {
				t.Fatalf("the load failure reads %q, want %q", failure, want)
			}
		})
	}
}

// The debug map list is drawn in a face with glyphs below code 256 only, so its
// header is the engine's English on an install whose words are Russian.
func TestPickerHeaderIsEnglishWithRussianWords(t *testing.T) {
	a := newTestApp(t, appRows(3), okLoader(t))
	a.flow.words.Engine = words.For("russian")
	header := a.flow.pickerHeader()
	if want := words.For("").Text("picker.title"); !strings.Contains(header, want) {
		t.Fatalf("the map list header reads %q, want the English %q", header, want)
	}
	if cyrillicRune.MatchString(header) {
		t.Fatalf("the map list header %q carries Cyrillic", header)
	}
}
