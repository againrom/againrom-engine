package mod

import (
	"fmt"
	"strings"
)

// writeScreens is the screens kind's writer: source made to hold
// d.Screens.Screens, each [[screen]] and [[action]] table kept where it
// stands with its lines but for the keys it changes. A screen the source does
// not hold, its Line zero, is appended; one d lacks leaves with its table.
// The rows read back with any text key taken as present: whether a key has a
// text is the strings files' business.
func writeScreens(rel string, source []byte, d Data) ([]byte, error) {
	anyText := func(string) (string, bool) { return "x", true }
	return writeRowFile(source, d.Screens.Screens, rowFile[[]Screen]{
		parse: func(b []byte) ([]Screen, error) {
			s, err := ParseScreens("", rel, b, anyText, "")
			return s.Screens, err
		},
		rows: screenSourceRows,
		file: rel,
	})
}

// screenSourceRows is the screens as the row writer sees them: a kept screen
// is matched by its line.
func screenSourceRows(list []Screen) ([]sourceRow, error) {
	return sourceRowsOf(list, func(s Screen) int { return s.Line }, func(s Screen, p *rowPairs) sourceRow {
		p.text("key", s.Key)
		if IsAction(s.Kind) {
			p.text("action", s.Kind)
			p.text("menu", s.MenuKey)
			p.some("confirm", s.ConfirmKey)
			return sourceRow{table: "action", identity: "screen"}
		}
		p.text("kind", s.Kind)
		p.text("title", s.TitleKey)
		p.text("menu", s.MenuKey)
		switch {
		case s.Main && s.Game:
			p.text("place", PlaceBoth)
		case s.Main:
			p.text("place", PlaceMain)
		case s.Game:
			p.text("place", PlaceGame)
		default:
			p.value("place", "", Refuse("editor.mod.why.screen.nomenu", fmt.Errorf("screen %q has no menu to open from", s.Key), s.Key))
		}
		switch s.Kind {
		case ScreenInfo:
			p.texts("text", s.TextKeys)
		case ScreenList:
			p.texts("items", s.ItemKeys)
		case ScreenTable:
			rows := make([]string, len(s.RowKeys))
			var err error
			for i := 0; i < len(rows) && err == nil; i++ {
				rows[i], err = writeStringList(s.RowKeys[i][:])
			}
			p.value("rows", "["+strings.Join(rows, ", ")+"]", err)
		}
		return sourceRow{table: "screen", identity: "screen"}
	})
}
