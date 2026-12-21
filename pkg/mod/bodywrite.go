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
func writeBodies(_ string, source []byte, d Data) ([]byte, error) {
	return writeRowFile(source, d.Bodies.Bodies, rowFile[[]BodySheet]{
		parse:    func(b []byte) ([]BodySheet, error) { return ParseBodies("", BodiesFile, b) },
		rows:     bodySourceRows,
		mismatch: BodiesFile + ": the written rows do not read back as the rows given",
	})
}

// writeWeaponBodies is the weapon bodies kind's writer over d.Bodies.Weapons,
// as writeBodies is for the sheets; rel is the file's name as the mod holds it.
func writeWeaponBodies(rel string, source []byte, d Data) ([]byte, error) {
	return writeRowFile(source, d.Bodies.Weapons, rowFile[[]WeaponBody]{
		parse:    func(b []byte) ([]WeaponBody, error) { return ParseWeaponBodies("", rel, b) },
		rows:     weaponSourceRows,
		mismatch: rel + ": the written rows do not read back as the rows given",
	})
}

// bodySourceRows is the sheets as the row writer sees them: a kept sheet is
// matched by its line, so a rename changes one key and moves no table.
func bodySourceRows(bodies []BodySheet) ([]sourceRow, error) {
	rows, lines := make([]sourceRow, len(bodies)), make([]int, len(bodies))
	for i, b := range bodies {
		name, err := writeString(b.Name)
		if err != nil {
			return nil, refuseIn("editor.mod.wrap.body", fmt.Errorf("body %q: name: %w", b.Name, err), err, b.Name, "name")
		}
		pairs := []missionPair{{"name", name}}
		if b.Off {
			pairs = append(pairs, missionPair{OffField, "true"})
			rows[i], lines[i] = sourceRow{table: "body", pairs: pairs}, b.Line
			continue
		}
		heroes, err := writeString(b.Heroes)
		if err != nil {
			return nil, refuseIn("editor.mod.wrap.body", fmt.Errorf("body %q: heroes: %w", b.Name, err), err, b.Name, "heroes")
		}
		heroesLight, err := writeString(b.HeroesLight)
		if err != nil {
			return nil, refuseIn("editor.mod.wrap.body", fmt.Errorf("body %q: heroes_l: %w", b.Name, err), err, b.Name, "heroes_l")
		}
		pairs = append(pairs, missionPair{"heroes", heroes}, missionPair{"heroes_l", heroesLight})
		if b.Is256() {
			pairs = append(pairs, missionPair{"class", classValue(b.Class)})
		} else {
			pairs = append(pairs,
				missionPair{"frame", fmt.Sprintf("[%d, %d]", b.Width, b.Height)},
				missionPair{"origin", fmt.Sprintf("[%d, %d]", b.OriginX, b.OriginY)},
				missionPair{"directions", strconv.Itoa(b.Directions)},
				missionPair{"move", bodyActionValue(b.Move)},
				missionPair{"attack", bodyActionValue(b.Attack)})
			if b.Idle.Frames > 0 || b.Idle.Line != 0 {
				pairs = append(pairs, missionPair{"idle", bodyActionValue(b.Idle)})
			}
		}
		if b.WeaponLast {
			pairs = append(pairs, missionPair{"weapon-last", "true"})
		}
		if s := b.Selection; b.HasSelection {
			pairs = append(pairs, missionPair{"selection", fmt.Sprintf("[%d, %d, %d, %d]", s[0], s[1], s[2], s[3])})
		}
		rows[i], lines[i] = sourceRow{table: "body", pairs: pairs}, b.Line
	}
	numberRows(rows, lines)
	return rows, nil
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
	rows, lines := make([]sourceRow, len(weapons)), make([]int, len(weapons))
	for i, w := range weapons {
		var pairs []missionPair
		if w.Weapon != "" {
			q, err := writeString(w.Weapon)
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.field", fmt.Errorf("weapon: %w", err), err, "weapon")
			}
			pairs = append(pairs, missionPair{"weapon", q})
		}
		if w.Row != 0 {
			pairs = append(pairs, missionPair{"row", strconv.Itoa(w.Row)})
		}
		body, err := writeString(w.Body)
		if err != nil {
			return nil, refuseIn("editor.mod.wrap.field", fmt.Errorf("body: %w", err), err, "body")
		}
		pairs = append(pairs, missionPair{"body", body})
		rows[i], lines[i] = sourceRow{table: "weapon", pairs: pairs}, w.Line
	}
	numberRows(rows, lines)
	return rows, nil
}
