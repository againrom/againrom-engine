package ui

import (
	"regexp"
	"testing"

	"againrom/pkg/words"
)

var cyrillicWord = regexp.MustCompile(`[а-яА-Я]`)

func hasCyrillicByte(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0xC0 {
			return true
		}
	}
	return false
}

func TestInterfaceLiteralsReadInTheInstallsLanguage(t *testing.T) {
	_, v, _ := openPurseEditor(t)
	v.words.Engine = words.For("russian")
	v.engineText = nil
	for _, id := range []string{"gold.title", "save.cancel"} {
		if got := v.goldWord(id); !cyrillicWord.MatchString(got) {
			t.Errorf("the gold dialog word %s reads %q in Russian", id, got)
		}
	}
	v.words.Engine = words.For("english")
	if got := v.goldWord("gold.title"); got != "Drop gold" {
		t.Errorf("the English gold title reads %q", got)
	}

	a := quickTownApp(t, "russian")
	a.flow.encodeMenuKey = testCyrillicEncode
	a.flow.loadUI.quick.Save = nil
	a.stepQuickSave(true)
	if !hasCyrillicByte(a.flow.msg) {
		t.Errorf("the Russian quicksave refusal reads %q", a.flow.msg)
	}
	a.flow.saves = nil
	if got := a.loadHeader(); !hasCyrillicByte(got) {
		t.Errorf("the Russian load header reads %q", got)
	}
	a.flow.words.Engine = words.For("english")
	if got := a.loadHeader(); got != "LOAD GAME  (0 saved)" {
		t.Errorf("the English load header reads %q", got)
	}
}
