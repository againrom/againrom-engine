package ui

import (
	"fmt"
	"reflect"
	"testing"

	"againrom/pkg/words"
)

func quickTownApp(t *testing.T, lang string) *App {
	t.Helper()
	a := mismatchApp(t, nil)
	a.flow.words.Engine = words.For(lang)
	a.flow.town = &stubTown{rows: []TownRow{{Text: "gates", Choosable: true}}}
	if err := a.flow.loadPrepared(nil, true); err != nil || a.Screen() != ScreenTown {
		t.Fatal("town", err, a.Screen())
	}
	return a
}

// testCyrillicEncode is the single-byte Cyrillic code page the Russian install
// draws with: ASCII as itself, А..я as 0xC0..0xFF.
func testCyrillicEncode(r rune) (byte, bool) {
	switch {
	case r >= 0x20 && r <= 0x7e:
		return byte(r), true
	case r >= 0x410 && r <= 0x44f:
		return byte(r - 0x410 + 0xC0), true
	}
	return 0, false
}

// TestQuickLoadInTownDrawsOnlyInstallBytes: the Russian quick load line in
// town holds no UTF-8 lead byte and every byte is a Cyrillic or ASCII byte the
// drawing font's code page carries.
func TestQuickLoadInTownDrawsOnlyInstallBytes(t *testing.T) {
	a := quickTownApp(t, "russian")
	a.flow.encodeMenuKey = testCyrillicEncode
	a.flow.loadUI.quick.Load = func() (MapOpener, bool, error) { return nil, true, nil }
	a.stepQuickSave(false)
	if a.flow.msg == "" {
		t.Fatal("no message")
	}
	for i := 0; i < len(a.flow.msg); i++ {
		c := a.flow.msg[i]
		if c < 0x20 || c > 0x7e && c < 0xC0 {
			t.Fatalf("byte %d of %q is %#x, outside the install code page", i, a.flow.msg, c)
		}
	}
}

// TestQuickLoadAndSaveLinesComeFromTheWordsTable: the success and failure
// lines of a quick save and a quick load are the words of the install's
// language, not English literals.
func TestQuickLoadAndSaveLinesComeFromTheWordsTable(t *testing.T) {
	for _, lang := range []string{"english", "russian"} {
		book := words.For(lang)
		a := quickTownApp(t, lang)
		a.flow.encodeMenuKey = testCyrillicEncode
		enc := a.flow.menuText
		a.flow.loadUI.quick.Load = func() (MapOpener, bool, error) { return nil, true, nil }
		a.stepQuickSave(false)
		if want := enc(book.Text("quick.load_done")); a.flow.msg != want || want == "" {
			t.Errorf("%s load done %q want %q", lang, a.flow.msg, want)
		}
		a.flow.loadUI.quick.Load = func() (MapOpener, bool, error) { return nil, false, fmt.Errorf("boom") }
		a.stepQuickSave(false)
		if want := enc(book.Text("quick.load_failed") + ": " + book.Text("load.failure.refused")); a.flow.msg != want {
			t.Errorf("%s load failed %q want %q", lang, a.flow.msg, want)
		}
		a.flow.loadUI.quick.Save = func(bool) error { return fmt.Errorf("boom") }
		a.stepQuickSave(true)
		if want := enc(book.Text("quick.save_failed")) + ": boom"; a.flow.msg != want {
			t.Errorf("%s save failed %q want %q", lang, a.flow.msg, want)
		}
	}
	if ru, en := words.For("russian"), words.For("english"); ru.Text("quick.load_done") == en.Text("quick.load_done") {
		t.Error("the Russian quickload line is the English one")
	}
}

// TestAQuickLoadRefusedOverTheModsOpensTheLoadPageWindow: a quick load the mods
// refuse opens the window page load opens, with the same rows, not a message
// line.
func TestAQuickLoadRefusedOverTheModsOpensTheLoadPageWindow(t *testing.T) {
	a := quickTownApp(t, "english")
	a.flow.loadUI.quick.Load = func() (MapOpener, bool, error) {
		return nil, false, fmt.Errorf("load: %w", fixtureMismatch{everyMismatchKind})
	}
	a.stepQuickSave(false)
	got, open := a.HeadlessModMismatch()
	if !open || a.Screen() != ScreenLoad {
		t.Fatalf("window %v on %v, message %q", open, a.Screen(), a.flow.msg)
	}
	if !reflect.DeepEqual(got.Rows, everyMismatchRow) || a.flow.msg != "" {
		t.Fatalf("rows %q message %q", got.Rows, a.flow.msg)
	}
}
