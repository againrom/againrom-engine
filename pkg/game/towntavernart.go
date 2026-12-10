package game

import (
	"fmt"
	"slices"

	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// LoadTownTavernArt resolves the tavern page's art once from the tavern
// room of description d: its own panels, plaques and roster sheets, and its
// scene. Like the school surface it is cosmetic and is carried with an error
// rather than making startup fatal.
//
// The page art's required entries fail the whole load: the panels, the
// three plaque pairs, the four-command body and plaques the owner-directed
// composition draws (DIV-483), and the fifteen mercenary sheets. The talk-cell
// and hero sheets are optional: one that does not read leaves its slot empty
// and a talk cell then draws only its ground (DIV-1408). The answer's error is
// the scene's: a required scene entry that fails leaves Scene nil, and an
// optional one is named.
func LoadTownTavernArt(d *town.Description, src terrain.EntrySource) (*ui.TownTavernArt, error) {
	set, err := roomPageArt(d, "tavern", src)
	if err != nil {
		return nil, err
	}
	pic := set.Picture
	a := &ui.TownTavernArt{
		LeftPicture:     pic("left-picture"),
		LeftStats:       pic("left-stats"),
		LeftStatsSeam:   pic("left-stats-seam"),
		LeftPictureSeam: pic("left-picture-seam"),
		Center:          pic("center"),
		ManBack:         pic("man-back"),
		ManBackTalk:     pic("man-back-talk"),
		Upper:           pic("upper"),
		UpperSeam:       pic("upper-seam"),
		CommandUpper:    pic("command-upper"),
		Picture:         pic,
	}
	for i := range a.Buttons {
		for state := range a.Buttons[i] {
			a.Buttons[i][state] = pic(fmt.Sprintf("button/%d/%d", i, state))
		}
	}
	for i := range a.CommandButtons {
		a.CommandButtons[i] = pic(fmt.Sprintf("command-button/%d", i))
	}
	for _, name := range tavernUnitSheets {
		for typ, frames := range set.Numbered(name) {
			if typ > 0 && typ < len(a.UnitFrames) {
				a.UnitFrames[typ], a.Units[typ] = frames, frames[0]
			}
		}
	}
	for i, name := range tavernHeroSheets {
		a.HeroFrames[i] = set.Pictures(name)
	}
	scene, problems := loadRoomSceneArt(d, "tavern", src)
	a.Scene = scene
	return a, problems
}

// tavernUnitSheets are the tavern page's art entries of numbered Unit<n>
// sheets, and tavernHeroSheets its HeroFighter and HeroMage sheets, in
// ui.TownTavernArt.HeroFrames order.
var (
	tavernUnitSheets = []string{"unit", "talk-unit"}
	tavernHeroSheets = [2]string{"hero-fighter", "hero-mage"}
)

// tavernSheets are the talk-cell sheets the tavern room of description d
// loads (LoadTownTavernArt), as the figures a speaker record names them by:
// HeroFighter, HeroMage, then each Unit<n> of a numbered sheet entry by n.
func tavernSheets(d *town.Description) []mod.TavernFigure {
	var heroes [2]bool
	units := map[int]bool{}
	for _, r := range d.Rooms {
		for _, e := range r.Art {
			if r.Name != "tavern" {
				continue
			}
			if i := slices.Index(tavernHeroSheets[:], e.Name); i >= 0 {
				heroes[i] = true
			}
			keys := e.Keys()
			for n := 1; slices.Contains(tavernUnitSheets, e.Name) && n <= mod.MaxTavernSheet; n++ {
				units[n] = units[n] || slices.Contains(keys, fmt.Sprintf(e.Key, n))
			}
		}
	}
	var out []mod.TavernFigure
	for i, loaded := range heroes {
		if loaded {
			out = append(out, mod.TavernFigure{Hero: true, Mage: i == 1})
		}
	}
	for n := 1; n <= mod.MaxTavernSheet; n++ {
		if units[n] {
			out = append(out, mod.TavernFigure{Sheet: n})
		}
	}
	return out
}
