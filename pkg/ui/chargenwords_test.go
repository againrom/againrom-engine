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
			header := a.flow.picker.HeaderText(book)
			if !strings.Contains(header, book.Text("picker.title")) || cyrillicRune.MatchString(header) != (lang == "russian") {
				t.Fatalf("the map list header reads %q in %s", header, lang)
			}
			failure := loadFailure(book, "s", errors.New("sim: invalid flight release run"))
			if want := "s: " + book.Text("load.failure.flight"); failure != want {
				t.Fatalf("the load failure reads %q, want %q", failure, want)
			}
		})
	}
}
