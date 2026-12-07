package mod

import "strconv"

// GuestRow is one switch row of a guest party member: what a mission file
// key, the editor's party window and its profile file all call the same
// choice. The mission parser, the mission writer, the party window, the
// window's profile memory and the grant read GuestRows and nothing else for
// which rows exist; a row is one entry here and one grant step in the game.
type GuestRow struct {
	// Key is the member key of the mission file.
	Key string
	// Profile is the key of the choice in the editor's profile file.
	Profile string
	// Label is the word key of the row's head in the party window.
	Label string
	// NoTip is the word key of the tip a box shows on a card the row is not
	// offered for; empty when such a box shows none.
	NoTip string
	// Want is the one value the key takes, as the mission file spells it.
	Want string
	// Hint says what the value means, for the parse error.
	Hint string
	// Has reports that the member asks for the row.
	Has func(GuestMember) bool
	// Set makes the member ask for the row.
	Set func(*GuestMember)
	// Valid reports that a parsed value is Want.
	Valid func(tomlValue) bool
	// Text is the written value of a member that asks for the row; quote
	// writes a string value under the field name it is checked by.
	Text func(g GuestMember, quote func(field, s string) string) string
}

// GuestRows are the switch rows of a guest party member, in the order the
// window shows them and the grant applies them: the gear comes last, so
// what it derives counts the skills and the book.
var GuestRows = [...]GuestRow{
	{
		Key: "skills", Profile: "skills", Label: "editor.testparty.skills",
		Want: strconv.Itoa(GuestSkills), Hint: "every skill at the rules' cap",
		Has:   func(g GuestMember) bool { return g.Skills != 0 },
		Set:   func(g *GuestMember) { g.Skills = GuestSkills },
		Valid: func(v tomlValue) bool { return v.kind == tomlInt && v.num == GuestSkills },
		Text:  func(g GuestMember, _ func(string, string) string) string { return strconv.Itoa(g.Skills) },
	},
	{
		Key: "spells", Profile: "spells", Label: "editor.testparty.spells",
		Want: strconv.Quote(GuestSpellsAll), Hint: "every spell the member can learn",
		Has:   func(g GuestMember) bool { return g.Spells != "" },
		Set:   func(g *GuestMember) { g.Spells = GuestSpellsAll },
		Valid: func(v tomlValue) bool { return v.kind == tomlString && v.str == GuestSpellsAll },
		Text:  func(g GuestMember, quote func(string, string) string) string { return quote("party.spells", g.Spells) },
	},
	{
		Key: "gear", Profile: "best", Label: "editor.testparty.best", NoTip: "editor.testparty.best.none",
		Want: strconv.Quote(GuestGearBest), Hint: "the best gear of the member's class",
		Has:   func(g GuestMember) bool { return g.Gear != "" },
		Set:   func(g *GuestMember) { g.Gear = GuestGearBest },
		Valid: func(v tomlValue) bool { return v.kind == tomlString && v.str == GuestGearBest },
		Text:  func(g GuestMember, quote func(string, string) string) string { return quote("party.gear", g.Gear) },
	},
}

// guestRow is the row the mission key names.
func guestRow(key string) (GuestRow, bool) {
	for _, r := range GuestRows {
		if r.Key == key {
			return r, true
		}
	}
	return GuestRow{}, false
}
