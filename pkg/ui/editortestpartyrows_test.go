package ui

// The party window's rows by name, as the grid numbers them, and the same rows
// by index after the plays row.
const (
	testPartyRowSkills = 1 + iota
	testPartyRowSpells
	testPartyRowBest
	testPartyRows
)

const (
	rowSkills = iota
	rowSpells
	rowBest
)

// testRows are the rows the test hosts name, as the game names them.
func testRows() []TestPlayRow {
	return []TestPlayRow{
		{Label: "editor.testparty.skills", Profile: "skills"},
		{Label: "editor.testparty.spells", Profile: "spells"},
		{Label: "editor.testparty.best", NoTip: "editor.testparty.best.none", Profile: "best"},
	}
}

// tpm is a window choice with the plays box and the three rows as named here.
func tpm(on, skills, spells, best bool) TestPlayMember {
	return TestPlayMember{On: on, Rows: [TestPlayMostRows]uint8{rowSkills: b2u(skills), rowSpells: b2u(spells), rowBest: b2u(best)}}
}

// b2u is the value of a switch box.
func b2u(on bool) uint8 {
	if on {
		return 1
	}
	return 0
}

// offered is the rows of a card whose character casts or whose install holds
// the best gear; the skills row is offered to every card.
func offered(caster, best bool) [TestPlayMostRows]bool {
	return [TestPlayMostRows]bool{rowSkills: true, rowSpells: caster, rowBest: best}
}
