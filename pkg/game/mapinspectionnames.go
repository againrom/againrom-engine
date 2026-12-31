package game

import (
	"fmt"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// The game's tables name creatures and people, and its maps name players, in
// English whatever language the install speaks. A page in another language
// shows each in its own words and keeps the table's name beside it as the
// second name a search finds (ui.InspectionChoice.Also).

// otherWord is the page's word id, "" on an English page and for an id no
// word table holds.
func (x *MapInspector) otherWord(id string) string {
	if x.pageLanguage() == words.English {
		return ""
	}
	if w := x.nameWord(id); w != id {
		return w
	}
	return ""
}

// nameWord is the word id that names a thing of the game: in the language of
// the install x reads, while word speaks the menu's.
func (x *MapInspector) nameWord(id string) string { return words.For(x.pageLanguage()).Text(id) }

// tableWord is otherWord of name under prefix, whose ids are in small letters.
func (x *MapInspector) tableWord(prefix, name string) string {
	return x.otherWord(prefix + strings.ToLower(name))
}

// unitWord is the page's word for the table row name: of the name before its
// variant, or of the name without its last number, the number after it.
func (x *MapInspector) unitWord(name string) string {
	stem, _, _ := strings.Cut(name, ".")
	if w := x.tableWord("editor.unit.name.", stem); w != "" {
		return w
	}
	base := strings.TrimRight(stem, "0123456789")
	if base == stem {
		return ""
	}
	if w := x.tableWord("editor.unit.name.", base); w != "" {
		return w + " " + stem[len(base):]
	}
	return ""
}

// tableText is the page's word for the unit tables' row name with the row's
// variant after it, or name itself where the page has no word for it.
func (x *MapInspector) tableText(name string) string {
	w := x.unitWord(name)
	if w == "" {
		return name
	}
	if _, variant, ok := strings.Cut(name, "."); ok {
		w += " " + variant
	}
	return w
}

// unitRowText is tableText as the text of a catalog of unit rows.
func unitRowText(x *MapInspector, _ int64, name string) string { return x.tableText(name) }

// gameUnitName is the name the install's own text gives unit class id, ""
// for none.
func (x *MapInspector) gameUnitName(id int) string {
	if x.archives == nil || x.archives.Containers == nil {
		return ""
	}
	if x.unitNames == nil {
		x.unitNames = LoadTextTable(x.archives.Containers, UnitNameTextPath, InstallTextCode(x.archives.Containers, x.archives.Game().Edition()))
	}
	name, _ := x.unitNames.At(id)
	return strings.TrimSpace(x.fontUTF8(name))
}

// rowText is how the page names identity id's own table row: the page's word
// for it, else the game's name of its class with the table's name after it,
// else the table's name.
func (x *MapInspector) rowText(id mapload.Identity) string {
	if id.Kind == mapload.UnitCreature {
		if word := x.table.Mods.Creatures[id.Row].Word; word != "" {
			return word
		}
	}
	table := x.rowName(id)
	if x.pageLanguage() == words.English {
		return table
	}
	if w := x.unitWord(table); w != "" {
		if id.Kind == mapload.UnitPerson {
			return x.tableText(table)
		}
		return w
	}
	class := 0
	if id.Kind == mapload.UnitCreature {
		typ, _, _ := data.UnitKeyPair(x.table.Units.EntryParams(id.Row))
		class = int(typ)
	} else if typ, ok := data.HumanTypeID(x.table.Humans.EntryParams(id.Row)); ok {
		class = int(typ)
	}
	if name := x.gameUnitName(class); name != "" {
		return fmt.Sprintf(x.word("editor.unit.name.both"), name, table)
	}
	return table
}

// buildingText is how the page names structure kind, whose table row is name:
// the install's own name of the kind with the table's name after it, or name
// itself on an English page and where the install names none.
func (x *MapInspector) buildingText(kind uint32, name string) string {
	// A mod's class shows its own word; a search still takes the row's name.
	if x.table != nil && x.table.Mods.BuildingWords[int(byte(kind))] != "" {
		return x.table.Mods.BuildingWords[int(byte(kind))]
	}
	if x.pageLanguage() == words.English {
		return name
	}
	own := strings.TrimSpace(x.fontUTF8(ui.BuildingDisplayName(x.panelWords, int(byte(kind)), "")))
	if own == "" || own == name {
		return name
	}
	return fmt.Sprintf(x.word("editor.unit.name.both"), own, name)
}

// rowName is the table's own name of identity id's row.
func (x *MapInspector) rowName(id mapload.Identity) string {
	if id.Kind == mapload.UnitCreature {
		return x.messageUTF8([]byte(x.table.Units.EntryName(id.Row)))
	}
	return x.messageUTF8([]byte(x.table.Humans.EntryName(id.Row)))
}

// playerText is how the page shows the player a map names name: the page's
// word for a name the game's own maps use, else the name.
func (x *MapInspector) playerText(name string) string {
	if w := x.tableWord("editor.player.name.", strings.TrimSpace(name)); w != "" {
		return w
	}
	return name
}

// playerChoice is player number of a map, as a choice, by its number and
// name.
func (x *MapInspector) playerChoice(number int, name string) ui.InspectionChoice {
	return x.namedChoice(int64(number), fmt.Sprintf("%d: %s", number, x.playerText(name)), fmt.Sprintf("%d: %s", number, name))
}

// namedChoice is textChoice with the second name a search finds it by.
func (x *MapInspector) namedChoice(value int64, text, also string) ui.InspectionChoice {
	c := x.textChoice(value, text)
	if also != text {
		c.Also = also
	}
	return c
}
