package mod

import (
	"fmt"
	"strconv"
	"strings"
)

// writeBodies is the body sheets kind's writer: source made to hold
// d.Bodies.Bodies, each [[body]] table kept where it stands with its lines
// but for the keys it changes. A sheet the source does not hold, its Line
// zero, is appended; one d lacks leaves with its table.
func writeBodies(rel string, source []byte, d Data) ([]byte, error) {
	return writeRowFile(source, d.Bodies.Bodies, rowFile[[]BodySheet]{
		file:  rel,
		parse: func(b []byte) ([]BodySheet, error) { return ParseBodies("", rel, b) },
		rows:  bodySourceRows,
	})
}

// writeWeaponBodies is the weapon bodies kind's writer over d.Bodies.Weapons,
// as writeBodies is for the sheets; rel is the file's name as the mod holds it.
func writeWeaponBodies(rel string, source []byte, d Data) ([]byte, error) {
	return writeRowFile(source, d.Bodies.Weapons, rowFile[[]WeaponBody]{
		file:  rel,
		parse: func(b []byte) ([]WeaponBody, error) { return ParseWeaponBodies("", rel, b) },
		rows:  weaponSourceRows,
	})
}

// bodySourceRows is the sheets as the row writer sees them: a kept sheet is
// matched by its line, so a rename changes one key and moves no table.
func bodySourceRows(bodies []BodySheet) ([]sourceRow, error) {
	return sourceRowsOf(bodies, func(b BodySheet) int { return b.Line }, func(b BodySheet, p *rowPairs) sourceRow {
		row := sourceRow{table: "body"}
		p.text("name", b.Name)
		if b.Off {
			p.raw(OffField, "true")
			return row
		}
		p.text("heroes", b.Heroes)
		p.text("heroes_l", b.HeroesLight)
		if b.Is256() {
			p.raw("class", classValue(b.Class))
		} else {
			p.raw("frame", fmt.Sprintf("[%d, %d]", b.Width, b.Height))
			p.raw("origin", fmt.Sprintf("[%d, %d]", b.OriginX, b.OriginY))
			p.number("directions", b.Directions)
			p.raw("move", bodyActionValue(b.Move))
			p.raw("attack", bodyActionValue(b.Attack))
			if b.Idle.Frames > 0 || b.Idle.Line != 0 {
				p.raw("idle", bodyActionValue(b.Idle))
			}
		}
		if b.WeaponLast {
			p.raw("weapon-last", "true")
		}
		if s := b.Selection; b.HasSelection {
			p.raw("selection", fmt.Sprintf("[%d, %d, %d, %d]", s[0], s[1], s[2], s[3]))
		}
		return row
	})
}

// bodyActionValue is an action as the file writes it: ticks is one count when
// every frame holds the same, else one count per frame.
func bodyActionValue(a BodyAction) string {
	ticks := "1"
	if len(a.Ticks) > 0 {
		same := true
		parts := make([]string, len(a.Ticks))
		for i, t := range a.Ticks {
			same = same && t == a.Ticks[0]
			parts[i] = strconv.Itoa(t)
		}
		ticks = strconv.Itoa(a.Ticks[0])
		if !same {
			ticks = "[" + strings.Join(parts, ", ") + "]"
		}
	}
	return fmt.Sprintf("{ frames = %d, ticks = %s }", a.Frames, ticks)
}

// weaponSourceRows is the weapon bodies as the row writer sees them.
func weaponSourceRows(weapons []WeaponBody) ([]sourceRow, error) {
	return sourceRowsOf(weapons, func(w WeaponBody) int { return w.Line }, func(w WeaponBody, p *rowPairs) sourceRow {
		p.some("weapon", w.Weapon)
		if w.Row != 0 {
			p.number("row", w.Row)
		}
		p.text("body", w.Body)
		return sourceRow{table: "weapon"}
	})
}
