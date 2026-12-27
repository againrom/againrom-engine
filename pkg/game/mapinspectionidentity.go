package game

import (
	"cmp"
	"fmt"
	"image"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The unit popup's "identity" field is who the unit is: one choice over
// mapload.Identities, its value the kind in the high word and in the low
// word the Units row of a creature, the Humans row of a person or the npc
// record of a named character. Negative values are the list's headings and
// the entry of a placement whose keys reach nothing.
const identityNone int64 = -1

func identityHeading(kind mapload.UnitKind) int64 { return -2 - int64(kind) }

func identityChoiceValue(id mapload.Identity) int64 {
	n := uint32(id.Row)
	if id.Kind == mapload.UnitNamed {
		n = uint32(id.NPC)
	}
	return int64(id.Kind)<<32 | int64(n)
}

// identityOf is the identity a choice value names among the choices last
// built, false for a heading or any value no kind has.
func (x *MapInspector) identityOf(v int64) (mapload.Identity, bool) {
	x.identityChoices(x.identityMission)
	id, ok := x.identities[v]
	return id, ok
}

// mission is the mission number test play starts this map as, which the
// npc records composed from the starting hero are read for.
func (s *mapInspectionEdits) mission() int { return s.inspector.testPlayNumber(s.workspace) }

// identityOf is the identity a choice value names in this map's mission.
func (s *mapInspectionEdits) identityOf(v int64) (mapload.Identity, bool) {
	s.inspector.identityChoices(s.mission())
	return s.inspector.identityOf(v)
}

// identityKindWords are each kind's words: its name in a unit's label and
// its heading in the identity choice.
var identityKindWords = map[mapload.UnitKind]struct{ kindWord, headingWord string }{
	mapload.UnitCreature: {kindWord: "editor.unit.kind.creature", headingWord: "editor.unit.identity.creatures"},
	mapload.UnitPerson:   {kindWord: "editor.unit.kind.person", headingWord: "editor.unit.identity.persons"},
	mapload.UnitNamed:    {kindWord: "editor.unit.kind.named", headingWord: "editor.unit.identity.named"},
}

var creatureIdentityGroups = []struct {
	word  string
	types []string
}{
	{word: "editor.unit.groups.catapults", types: []string{"Catapult", "Ballista"}},
	{word: "editor.unit.groups.goblins", types: []string{"Goblin_Pike", "Goblin_Sling"}},
	{word: "editor.unit.groups.orcs", types: []string{"Orc_Sword", "Orc_Bow"}},
	{word: "editor.unit.groups.ogres", types: []string{"Ogre", "Troll"}},
	{word: "editor.unit.groups.bats", types: []string{"Bat_Sonic", "Ghost", "Bee"}},
	{word: "editor.unit.groups.squirrels", types: []string{"Squirrel", "Foot_Animated", "Turtle"}},
	{word: "editor.unit.groups.dragons", types: []string{"Dragon"}},
	{word: "editor.unit.groups.daemon", types: []string{"Daemon"}},
}

func (x *MapInspector) identityGroups(choices []ui.InspectionChoice) []ui.InspectionChoiceGroup {
	utf := plainText
	creatures, people := utf(x.word("editor.unit.groups.creatures")), utf(x.word("editor.unit.groups.people"))
	var groups []ui.InspectionChoiceGroup
	for _, group := range creatureIdentityGroups {
		groups = append(groups, ui.InspectionChoiceGroup{Block: creatures, Head: utf(x.word(group.word))})
	}
	other := len(groups)
	groups = append(groups, ui.InspectionChoiceGroup{Block: creatures, Head: utf(x.word("editor.unit.groups.othercreatures"))})
	for _, word := range personGroupWords {
		groups = append(groups, ui.InspectionChoiceGroup{Block: people, Head: utf(x.word(word))})
	}
	// Each head of the other people holds its men, then its women.
	women := map[int][]int64{}
	// The Humans row takes the first non-hero person of each sprite type; its
	// cells also stay in the group they are grouped in.
	humans := ui.InspectionChoiceGroup{Block: creatures, Head: utf(x.word("editor.unit.groups.humans"))}
	drawn := map[*terrain.UnitClass]bool{}
	for _, c := range choices {
		id, ok := x.identities[c.Value]
		if !ok {
			continue
		}
		group := other
		switch id.Kind {
		case mapload.UnitCreature:
			name, _, _ := strings.Cut(x.table.Units.EntryName(id.Row), ".")
			for i, rule := range creatureIdentityGroups {
				for _, typ := range rule.types {
					if name == typ {
						group = i
					}
				}
			}
		case mapload.UnitPerson, mapload.UnitNamed:
			role, head, female := x.personRole(id)
			if sheet := x.personDraws()[c.Value].class; role >= personFighter && sheet != nil && !drawn[sheet] {
				drawn[sheet] = true
				humans.Values = append(humans.Values, c.Value)
			}
			group = other + 1 + int(role)
			if role == personOther {
				group = slices.IndexFunc(groups, func(g ui.InspectionChoiceGroup) bool { return g.Block == people && g.Head == utf(head) })
				if group < 0 {
					group = len(groups)
					groups = append(groups, ui.InspectionChoiceGroup{Block: people, Head: utf(head)})
				}
			}
			if female {
				women[group] = append(women[group], c.Value)
				continue
			}
		}
		groups[group].Values = append(groups[group].Values, c.Value)
	}
	// A mercenary type's levels stand one after another, in level order.
	slices.SortStableFunc(groups[other+1+int(personMercenary)].Values, func(a, b int64) int {
		ta, la, _ := x.mercenaryOf(x.identities[a])
		tb, lb, _ := x.mercenaryOf(x.identities[b])
		return cmp.Or(cmp.Compare(ta, tb), cmp.Compare(la, lb))
	})
	// Other creatures stand in row name order, row names that differ only in
	// case keeping their row order.
	slices.SortStableFunc(groups[other].Values, func(a, b int64) int {
		na, _, _ := strings.Cut(x.table.Units.EntryName(x.identities[a].Row), ".")
		nb, _, _ := strings.Cut(x.table.Units.EntryName(x.identities[b].Row), ".")
		return cmp.Compare(namefold.Archive(na), namefold.Archive(nb))
	})
	var populated []ui.InspectionChoiceGroup
	if len(humans.Values) > 0 {
		populated = append(populated, humans)
	}
	for i, group := range groups {
		group.Values = append(group.Values, women[i]...)
		if len(group.Values) > 0 {
			populated = append(populated, group)
		}
	}
	return populated
}

// personRole is a group of the people block: story heroes (named
// characters), player characters (the PC_ rows), mercenaries (the tavern's
// NPC<type>_<level> rows) and the other Humans rows, split by the class sheet
// the mission draws them with.
type personRole uint8

const (
	personStory personRole = iota
	personPlayer
	personMercenary
	personFighter
	personMage
	personRider
	personOther
)

// personGroupWords are the heads of the people block's fixed groups, in
// personRole's order; a class that fits none of them heads its own group
// after them.
var personGroupWords = []string{"editor.unit.groups.story", "editor.unit.groups.player", "editor.unit.groups.mercenaries",
	"editor.unit.groups.fighters", "editor.unit.groups.mages", "editor.unit.groups.riders"}

// personRole is the people group of person or named identity id, the head
// of its own group for a class that fits no fixed one, and whether an other
// person is a woman. An other Humans row is grouped by the type id the
// mission draws it with (the client hero type the second game gives it, or
// the row's): a horse type is a rider, the figure's mage class a mage, any
// other figure type a fighter; a type that composes no figure is its class.
func (x *MapInspector) personRole(id mapload.Identity) (personRole, string, bool) {
	if id.Kind == mapload.UnitNamed {
		return personStory, "", false
	}
	name := x.table.Humans.EntryName(id.Row)
	if strings.HasPrefix(name, "PC_") {
		return personPlayer, "", false
	}
	if _, _, ok := mercenaryRowFromName(name); ok {
		return personMercenary, "", false
	}
	u, _ := mapload.Place(alm.Unit{}, id, x.table, x.identityMission)
	typeID, _ := data.HumanTypeID(x.table.Humans.EntryParams(id.Row))
	if hero, ok := mapload.PlacedClientHero(u, x.table); ok {
		typeID = hero
	}
	dir, _, _ := mapload.PlacedFigure(u, x.table)
	switch {
	case !data.ComposesFigure(typeID) || data.FigureIsHero(typeID):
		class := fmt.Sprint(typeID)
		if c := x.personDraws()[identityChoiceValue(id)].class; c != nil && c.Name != "" {
			class = c.Name
		}
		return personOther, fmt.Sprintf(x.word("editor.unit.groups.otherclass"), class), dir.Female()
	case data.FigureHasHorse(typeID):
		return personRider, "", dir.Female()
	case dir.Mage():
		return personMage, "", dir.Female()
	}
	return personFighter, "", dir.Female()
}

// mercenaryOf is the mercenary type and level of person identity id; false
// for an identity that is no mercenary's row.
func (x *MapInspector) mercenaryOf(id mapload.Identity) (typ, level int, ok bool) {
	if id.Kind != mapload.UnitPerson || x.table == nil {
		return 0, 0, false
	}
	return mercenaryRowFromName(x.table.Humans.EntryName(id.Row))
}

// identityName is who id is, in the font's bytes: a creature's Units row
// name with its variant where its class has several, a person's Humans row
// name, a named character's npc record name and number. A record the start
// composes from the starting hero (Row NotFound) has no name of its own:
// the game names it by the hero too.
func (x *MapInspector) identityName(id mapload.Identity) string {
	return x.identityText(id)
}

// identityText is identityName as engine text: the install's row names are
// decoded once here, and every caller encodes for its own font.
func (x *MapInspector) identityText(id mapload.Identity) string {
	switch id.Kind {
	case mapload.UnitCreature:
		name := x.rowText(id)
		u, _ := mapload.Place(alm.Unit{}, id, x.table, x.identityMission)
		if len(x.tiersOf(u)) > 1 {
			return fmt.Sprintf(x.word("editor.unit.identity.variant"), name, u.ClassSubID)
		}
		return name
	case mapload.UnitNamed:
		name := x.word("editor.unit.identity.byhero")
		if id.Row != data.NotFound {
			name = x.rowText(id)
			if e, ok := x.table.NPCCatalog.Entry(id.NPC); ok {
				name = x.npcName(e, nil)
			}
		}
		return fmt.Sprintf(x.word("editor.unit.identity.record"), name, id.NPC)
	}
	return x.rowText(id)
}

// unitLabel is the one name the editor gives placed unit u, in the font's
// bytes: who it is, in the identity choice's words, its number and its
// cell; a unit whose keys reach nothing in a start of mission is named by
// its class key.
func (x *MapInspector) unitLabel(u alm.Unit, mission int) string {
	return x.unitText(u, mission)
}

// unitText is unitLabel as engine text, the name a speaker made of the unit
// keeps.
func (x *MapInspector) unitText(u alm.Unit, mission int) string {
	cell := unitCell(u)
	id, _, ok := mapload.IdentifyAt(u, x.table, mission)
	if !ok || x.table == nil {
		row := x.editorCatalog()
		return fmt.Sprintf(x.word(unkeyedUnitWords[row.unkeyedKey]), row.unkeyedKey.of(u), u.UnitID, cell.X, cell.Y)
	}
	return fmt.Sprintf(x.word("editor.unit.label"), x.word(identityKindWords[id.Kind].kindWord), x.identityText(id), u.UnitID, cell.X, cell.Y)
}

// identityChoices are the identity field's choices, each kind under its
// heading, and the headings the list shows but does not take, in a start of
// mission.
func (x *MapInspector) identityChoices(mission int) ([]ui.InspectionChoice, []int64) {
	if x.recordOptions == nil {
		x.recordOptions = map[string][]ui.InspectionChoice{}
	}
	choices, ok := x.recordOptions["identity"]
	if !ok || x.identities == nil || x.identityMission != mission {
		choices, x.identities, x.identityMission = nil, map[int64]mapload.Identity{}, mission
		x.mercenaryLevels, x.identityDraws = map[int]map[int]int{}, nil
		ids := mapload.ListedIdentities(x.table, mission, x.editorCatalog().keyedOnly)
		for _, id := range ids {
			if typ, level, ok := x.mercenaryOf(id); ok {
				if x.mercenaryLevels[typ] == nil {
					x.mercenaryLevels[typ] = map[int]int{}
				}
				x.mercenaryLevels[typ][level] = id.Row
			}
		}
		kind := mapload.UnitKind(math.MaxUint8)
		for _, id := range ids {
			if id.Kind != kind {
				kind = id.Kind
				choices = append(choices, x.wordChoice(identityHeading(kind), identityKindWords[kind].headingWord))
			}
			v := identityChoiceValue(id)
			table := ""
			if id.Row != data.NotFound {
				table = x.rowName(id)
			}
			choices = append(choices, x.namedChoice(v, x.identityName(id), table))
			x.identities[v] = id
		}
		x.recordOptions["identity"] = choices
		delete(x.recordPictures, "identity")
	}
	var shut []int64
	for _, c := range choices {
		if c.Value < 0 {
			shut = append(shut, c.Value)
		}
	}
	return append([]ui.InspectionChoice(nil), choices...), shut
}

// identityPictures are the pictures of the identity choices, by value: the
// sprite the map draws each one with, a creature's at its placed tier and a
// person's or named character's as the mission draws it (personDraws).
func (s *mapInspectionEdits) identityPictures(choices []ui.InspectionChoice) map[int64]*image.RGBA {
	return s.identityPicturesOf(choices, false)
}

// identityPicturesOf is identityPictures, with each person's sprite where
// sprites is set (the grid's cells) and his portrait or figure otherwise.
func (s *mapInspectionEdits) identityPicturesOf(choices []ui.InspectionChoice, sprites bool) map[int64]*image.RGBA {
	x := s.inspector
	if x.recordPictures == nil {
		x.recordPictures = map[string]map[int64]*image.RGBA{}
	}
	name := "identity"
	if sprites {
		name = "identity-grid"
	}
	pictures, ok := x.recordPictures[name]
	if !ok {
		pictures = map[int64]*image.RGBA{}
		x.recordPictures[name] = pictures
	}
	for _, c := range choices {
		if _, done := pictures[c.Value]; done {
			continue
		}
		if row, other := otherCreatureKind.class(c.Value); other {
			pictures[c.Value] = s.otherCreaturePicture(row)
			continue
		}
		id, ok := x.identityOf(c.Value)
		if !ok {
			continue
		}
		pictures[c.Value] = s.identityFigure(id, sprites)
	}
	out := map[int64]*image.RGBA{}
	for _, c := range choices {
		if pic := pictures[c.Value]; pic != nil {
			out[c.Value] = pic
		}
	}
	return out
}

// identityFigure is the picture of identity id: a named character's face,
// else for a person the figure the game shows for him, else the sprite the
// map draws him with; with sprites set a person shows the sprite. Nil for
// none.
func (s *mapInspectionEdits) identityFigure(id mapload.Identity, sprites bool) *image.RGBA {
	if pic := s.identityPortrait(id); pic != nil {
		return pic
	}
	x := s.inspector
	var draw personDraw
	if id.Kind == mapload.UnitCreature {
		u, ok := mapload.Place(alm.Unit{}, id, x.table, x.identityMission)
		if !ok {
			return nil
		}
		// The sheet the started mission draws it with: the second game's
		// record names a server, no class.
		draw.class = x.personDraws()[identityChoiceValue(id)].class
		if draw.class == nil {
			draw.class = x.unitClass(u.ClassID)
		}
		draw.tier, _ = placementTier(u, x.table)
	} else {
		draw = x.personDraws()[identityChoiceValue(id)]
		if draw.shown != nil && !sprites {
			if pic := draw.shown(); pic != nil {
				return pic
			}
		}
	}
	pic := s.unitPreview(draw.class, draw.tier)
	if pic == nil && draw.shown != nil {
		// A class with no sheet in the install shows his figure instead.
		pic = draw.shown()
	}
	return pic
}

// identityPortrait is the portrait of the named character a person or named
// identity id is: a named identity's own record, or the first named identity
// (in value order) whose record names the same Humans row. Nil for a creature
// and for a row no record names.
func (s *mapInspectionEdits) identityPortrait(id mapload.Identity) *image.RGBA {
	x := s.inspector
	if id.Kind == mapload.UnitCreature {
		return nil
	}
	npc, ok := int64(id.NPC), id.Kind == mapload.UnitNamed
	if !ok {
		for _, v := range slices.Sorted(maps.Keys(x.identities)) {
			if o := x.identities[v]; o.Kind == mapload.UnitNamed && o.Row == id.Row {
				npc, ok = int64(o.NPC), true
				break
			}
		}
	}
	if !ok {
		return nil
	}
	return s.npcPortraits([]ui.InspectionChoice{{Value: npc}})[npc]
}

// unitClass is the class sheet of unit class id class, nil for none.
func (x *MapInspector) unitClass(class int16) *terrain.UnitClass {
	if x.units == nil {
		return nil
	}
	return x.units.Classes[int32(class)]
}

// personDraw is a class sheet and the tier a cell draws it at: for a person,
// the ones the mission draws him with.
type personDraw struct {
	class *terrain.UnitClass
	tier  int
	// shown is the picture the game's info panel shows for the person: the
	// figure composed from his equipment, or his class picture. Nil for none.
	shown func() *image.RGBA
}

// personDraws are the class sheets the mission draws each creature, person and named
// identity of the choices last built with, by value: every one placed on one
// new map, the map started as a mission starts it (on the table a composed
// named character's start resolves him on, mapload.PlaceOn), its look
// settled as a mission's opening settles it and its art taken from
// missionAppearanceArt. An identity with no entry draws nothing.
func (x *MapInspector) personDraws() map[int64]personDraw {
	if x.identityDraws != nil {
		return x.identityDraws
	}
	x.identityDraws = map[int64]personDraw{}
	type start struct {
		table  *mapload.Table
		values []int64
		units  []alm.Unit
	}
	var starts []*start
	values := slices.Sorted(maps.Keys(x.identities))
	for _, v := range values {
		id := x.identities[v]
		u, on, ok := mapload.PlaceOn(alm.Unit{}, id, x.table, x.identityMission)
		if !ok {
			continue
		}
		i := slices.IndexFunc(starts, func(s *start) bool { return s.table == on })
		if i < 0 {
			i = len(starts)
			starts = append(starts, &start{table: on})
		}
		starts[i].values, starts[i].units = append(starts[i].values, v), append(starts[i].units, u)
	}
	for _, st := range starts {
		// A start one placement refuses is started again one placement a
		// time, so the refused one alone draws nothing.
		parts := [][]int{make([]int, len(st.units))}
		for i := range st.units {
			parts[0][i] = i
		}
		for len(parts) > 0 {
			part := parts[0]
			parts = parts[1:]
			units := make([]alm.Unit, len(part))
			for i, n := range part {
				units[i] = st.units[n]
			}
			art, tiers, shown, err := x.peopleArt(units, st.table)
			if err != nil && len(part) > 1 {
				for _, n := range part {
					parts = append(parts, []int{n})
				}
				continue
			}
			for i, n := range part {
				id := sim.EntityID(i)
				x.identityDraws[st.values[n]] = personDraw{class: art[id], tier: tiers[id], shown: func() *image.RGBA { return shown(id) }}
			}
		}
	}
	return x.identityDraws
}

// placedArtCache is the sheets startedArt gave a unit list: the list with
// every position cleared (a move changes no sheet) and the mission number.
type placedArtCache struct {
	mission int
	keys    []alm.Unit
	art     map[sim.EntityID]*terrain.UnitClass
}

// placedArtRestart is the most units placedArt starts again by themselves.
const placedArtRestart = 8

// placedArt is startedArt for the units of the model's map, remembered while
// the units are the same. When a few units changed or were added at the end
// (an edit, a preview), only those are started, alone and by the same
// builder; any other change starts the whole map.
func (x *MapInspector) placedArt(model *mapedit.Editor, units []alm.Unit, mission int) map[sim.EntityID]*terrain.UnitClass {
	keys := slices.Clone(units)
	for i := range keys {
		keys[i].X, keys[i].Y = 0, 0
	}
	c := x.placedArts
	if c != nil && c.mission == mission {
		var changed []int
		for i := range keys {
			if i >= len(c.keys) || keys[i] != c.keys[i] {
				changed = append(changed, i)
			}
		}
		if len(changed) == 0 && len(keys) == len(c.keys) {
			return c.art
		}
		if len(keys) >= len(c.keys) && len(changed) <= placedArtRestart {
			started, err := model.ViewCopy()
			if err != nil {
				return nil
			}
			picked := make([]alm.Unit, len(changed))
			for j, i := range changed {
				picked[j] = started.Units[i]
			}
			started.Units, started.AuthoredUnits = picked, nil
			part, _ := x.startedArt(started, x.table, mission)
			out := map[sim.EntityID]*terrain.UnitClass{}
			maps.Copy(out, c.art)
			for j, i := range changed {
				delete(out, sim.EntityID(i))
				if class := part[sim.EntityID(j)]; class != nil {
					out[sim.EntityID(i)] = class
				}
			}
			x.placedArts = &placedArtCache{mission: mission, keys: keys, art: out}
			return out
		}
	}
	started, err := model.ViewCopy()
	if err != nil {
		return nil
	}
	art, err := x.startedArt(started, x.table, mission)
	if err != nil {
		return nil
	}
	x.placedArts = &placedArtCache{mission: mission, keys: keys, art: art}
	return art
}

// peopleArt is the class each of units is drawn with when a mission on table
// t starts them on one new map, the tier each is drawn at, and the picture
// the game's info panel shows for each, by entity id (the placement's index).
func (x *MapInspector) peopleArt(units []alm.Unit, t *mapload.Table) (map[sim.EntityID]*terrain.UnitClass, map[sim.EntityID]int, func(sim.EntityID) *image.RGBA, error) {
	side := 32
	for (side-4)*(side-4) < len(units) {
		side += 8
	}
	spec := alm.DefaultNewMap()
	spec.Width, spec.Height = side, side
	model, err := mapedit.NewMap(spec)
	if err != nil {
		return nil, nil, nil, err
	}
	if _, err := placeNewUnit(model, image.Pt(2, 2), [2]uint32{}, 0); err != nil {
		return nil, nil, nil, err
	}
	fresh := func() (*alm.Map, error) {
		m, err := model.Map()
		if err != nil {
			return nil, err
		}
		blank := m.Units[0]
		m.Units, m.AuthoredUnits = nil, nil
		for i, u := range units {
			keyed := blank
			keyed.ClassID, keyed.ClassSubID, keyed.DefID, keyed.Flags, keyed.ServerID = u.ClassID, u.ClassSubID, u.DefID, u.Flags, u.ServerID
			keyed.X, keyed.Y = cellWords(image.Pt(2+i%(side-4), 2+i/(side-4)), newUnitFraction, newUnitFraction)
			keyed.UnitID = uint16(i + 1)
			m.Units = append(m.Units, keyed)
		}
		return m, nil
	}
	m, err := fresh()
	if err != nil {
		return nil, nil, nil, err
	}
	art, err := x.startedArt(m, t, x.identityMission)
	if err != nil {
		return nil, nil, nil, err
	}
	// The figure is composed from the same units on a plain map by the
	// resolver the unit popup uses, and only when a cell asks for it.
	var world *mapWorld
	shown := func(id sim.EntityID) *image.RGBA {
		if world == nil {
			plain, err := fresh()
			if err != nil {
				return nil
			}
			v, err := x.bareViewer(plain)
			if err != nil {
				return nil
			}
			started, err := startInspection(plain, t, inspectionRow{route: inspectViewed, units: x.units, viewer: v})
			if err != nil {
				return nil
			}
			world = started.view
		}
		fig, ok := world.figures[id]
		if !ok || x.archives == nil {
			return nil
		}
		r := speakerResolver{src: x.archives.artSource(), figure: &fig, equipment: world.equipmentOf(id), layers: figureLayersFor(world.activeLayers(id), x.table), npcFaces: speakerFaces(x.table)}
		pic, _, _ := r.SpeakerFace(-1)
		return pic
	}
	return art, entityTiers(m, t), shown, nil
}

// startedArt is the class sheet the mission draws each unit of map m with
// when it starts the map on table t as mission number mission, by entity id
// (the placement's index). A placement drawn from the class its own record
// names has no entry; a second-game creature's record names a server, and its
// sheet is the class of the row that server answers.
// The map is started, so a caller that keeps m passes a fresh decode.
func (x *MapInspector) startedArt(m *alm.Map, t *mapload.Table, mission int) (map[sim.EntityID]*terrain.UnitClass, error) {
	started, err := startInspection(m, t, inspectionRow{route: inspectCampaign, mission: mission})
	if err != nil {
		return nil, err
	}
	w, st := started.world, started.start
	src := x.archives.artSource()
	list, _ := ReadBodyList(src)
	ms := &Mission{Number: mission, Map: m, World: w, Start: st}
	canonicalizePartyAppearance(ms, x.units, src, list)
	art := missionAppearanceArt(ms, x.units, list, src, placedClientHeroes(ms, t))
	for i, u := range m.Units {
		id := sim.EntityID(i)
		e, ok := w.Entity(id)
		if !ok || art[id] != nil || x.units == nil || u.ClassID != 0 && x.unitClass(u.ClassID) != nil {
			continue
		}
		if c := x.units.Classes[e.TypeID]; c != nil {
			if art == nil {
				art = map[sim.EntityID]*terrain.UnitClass{}
			}
			art[id] = c
		}
	}
	return art, nil
}

// identityPicture is the picture of the identity choice value v.
func (s *mapInspectionEdits) identityPicture(v int64) *image.RGBA {
	return s.identityPictures([]ui.InspectionChoice{{Value: v}})[v]
}

// identityField is the unit popup's who-is-this choice for placement u: the
// identity mapload.IdentifyAt answers in this map's mission, every identity
// the key rule can write, and what the choice means. A named character the
// start composes from the starting hero says which row each hero gets.
func (s *mapInspectionEdits) identityField(u alm.Unit) ui.InspectionField {
	x := s.inspector
	mission := s.mission()
	choices, shut := x.identityChoices(mission)
	f := ui.InspectionField{Key: "identity", Label: x.word("editor.unit.field.identity"), Choices: choices, Shut: shut, IconTip: true,
		Meaning: x.word("editor.unit.identity.note")}
	if id, rows, ok := mapload.IdentifyAt(u, x.table, mission); ok {
		f.Value = identityChoiceValue(id)
		if len(rows) > 0 {
			f.Meaning = fmt.Sprintf(x.word("editor.unit.identity.composed"), s.shownMission(s.workspace == nil || s.workspace.Package.Kind == mod.MissionGuest, mission), x.heroRowsText(rows)) + " " + f.Meaning
		}
	} else {
		f.Value, f.Meaning = identityNone, x.word("editor.unit.identity.choose")
		f.Choices = append([]ui.InspectionChoice{x.wordChoice(identityNone, "editor.unit.identity.none")}, f.Choices...)
		f.Shut = append(f.Shut, identityNone)
	}
	f.Pictures = s.identityPictures
	return f
}

// levelField is the unit popup's level choice for a mercenary placement u:
// the levels its type has a Humans row for, its own chosen. False for a
// placement that is no mercenary's row.
func (s *mapInspectionEdits) levelField(u alm.Unit) (ui.InspectionField, bool) {
	x := s.inspector
	mission := s.mission()
	x.identityChoices(mission)
	id, _, ok := mapload.IdentifyAt(u, x.table, mission)
	typ, level, merc := x.mercenaryOf(id)
	if !ok || !merc || len(x.mercenaryLevels[typ]) == 0 {
		return ui.InspectionField{}, false
	}
	f := ui.InspectionField{Key: "level", Label: x.word("editor.unit.field.level"), Value: int64(level), Meaning: x.word("editor.unit.level.note")}
	for _, l := range slices.Sorted(maps.Keys(x.mercenaryLevels[typ])) {
		f.Choices = append(f.Choices, x.textChoice(int64(l), strconv.Itoa(l)))
	}
	return f, true
}

// setMercenaryLevel keys mercenary placement index of m to its type's Humans
// row of level, through the identity field's writer as one edit.
func (s *mapInspectionEdits) setMercenaryLevel(m *mapedit.Editor, index int, level int64) (bool, error) {
	x := s.inspector
	view, err := m.Map()
	if err != nil {
		return false, err
	}
	if index < 0 || index >= len(view.AuthoredUnits) {
		return false, wordErr("editor.speaker.err.nounit", index)
	}
	mission := s.mission()
	x.identityChoices(mission)
	id, _, ok := mapload.IdentifyAt(view.AuthoredUnits[index], x.table, mission)
	typ, _, merc := x.mercenaryOf(id)
	if !ok || !merc {
		return false, wordErr("editor.err.mercenary")
	}
	row, ok := x.mercenaryLevels[typ][int(min(max(level, 0), math.MaxInt32))]
	if !ok {
		return false, wordErr("editor.err.mercenarylevel", typ, level)
	}
	return s.keyIdentity(m, index, mapload.Identity{Kind: mapload.UnitPerson, Row: row})
}

// heroRowsText is each kind of starting hero with the Humans row a start
// gives a composed named character for it, in the dialogue editor's hero
// words: "Man fighter: PC_Naira_2; ...".
func (x *MapInspector) heroRowsText(rows []mapload.HeroRow) string {
	parts := make([]string, len(rows))
	for i, r := range rows {
		hero := x.word(ui.HeroWord(ui.HeroOf(r.Hero.Mage(), r.Hero.Female())))
		parts[i] = hero + ": " + x.messageUTF8([]byte(x.table.Humans.EntryName(r.Row)))
	}
	return strings.Join(parts, "; ")
}

// keysField is the unit popup's read-only line of placement u's map keys,
// each with what it does on the rung Resolve takes or that it is not read
// there (MISSION-ARM-006).
func (x *MapInspector) keysField(u alm.Unit) (ui.InspectionField, bool) {
	if !x.table.ClassPlacementFields() {
		return ui.InspectionField{}, false
	}
	enc := plainText
	arm := mapload.Resolve(u, x.table).Arm
	unread := x.word("editor.unit.key.unread")
	class, sub, flag, def := x.word("editor.unit.key.class.person"), x.word("editor.unit.key.sub.face"), x.word("editor.unit.key.npcflag.off"), unread
	switch arm {
	case mapload.ArmUnits:
		class, sub, flag = x.word("editor.unit.key.class.creature"), x.word("editor.unit.key.sub.variant"), unread
	case mapload.ArmNPC:
		sub, flag = x.word("editor.unit.key.sub.npc"), x.word("editor.unit.key.npcflag.on")
	case mapload.ArmServerID:
		def = x.word("editor.unit.key.definition.id")
	case mapload.ArmHumansByType:
		class, def = x.word("editor.unit.key.class.type"), x.word("editor.unit.key.definition.none")
	}
	line := func(format string, v int64, meaning string) ui.InspectionLine {
		return ui.InspectionLine{Text: enc(fmt.Sprintf(format, v, meaning))}
	}
	return ui.InspectionField{Key: "keys", Label: x.word("editor.unit.keys"), ReadOnly: true, Lines: []ui.InspectionLine{
		{Text: enc(x.word("editor.unit.keys")), Role: "heading"},
		line(x.word("editor.unit.key.class"), int64(u.ClassID), class),
		line(x.word("editor.unit.key.sub"), int64(u.ClassSubID), sub),
		line(x.word("editor.unit.key.npcflag"), int64(u.Flags&1), flag),
		line(x.word("editor.unit.key.definition"), int64(u.DefID), def),
	}}, true
}

// speakerField is the unit popup's read-only line saying whether a dialogue
// at mission start shows placement unit, as which speaker record, or why
// not: UnitSpeaker's answer in the speaker pick's words.
func (s *mapInspectionEdits) speakerField(unit int) ui.InspectionField {
	x := s.inspector
	enc := plainText
	n, miss := s.UnitSpeaker(unit)
	record := func(id int64) string {
		label, _ := s.speakerLabel(id)
		return fmt.Sprintf("%d: %s", id, enc(label))
	}
	var text string
	var picture *image.RGBA
	if miss.Cause == ui.SpeakerShown {
		text = fmt.Sprintf(enc(x.word("editor.unit.speaker.shown")), record(n))
		picture = s.npcPortraits([]ui.InspectionChoice{{Value: n}})[n]
	} else {
		text = ui.SpeakerMissText(func(id string) string { return enc(x.word(id)) }, &miss, record(miss.Record))
	}
	return ui.InspectionField{Key: "speaker", Label: x.word("editor.unit.speaker"), ReadOnly: true, Lines: []ui.InspectionLine{
		{Text: enc(x.word("editor.unit.speaker")), Role: "heading"}, {Text: text}}, Picture: picture}
}

// setIdentity keys placement index of m to the identity choice value: the
// keys mapload.Place writes for it, through the placement's field writer as
// one edit. A placement that already is that identity is not edited.
func (s *mapInspectionEdits) setIdentity(m *mapedit.Editor, index int, value int64) (bool, error) {
	t := s.inspector.table
	id, ok := s.identityOf(value)
	if !ok || !t.ClassPlacementFields() {
		return false, wordErr("editor.err.identity.this")
	}
	return s.keyIdentity(m, index, id)
}

// keyIdentity keys placement index of m to identity id: setIdentity's
// writer, which the level field shares.
func (s *mapInspectionEdits) keyIdentity(m *mapedit.Editor, index int, id mapload.Identity) (bool, error) {
	t := s.inspector.table
	if !t.ClassPlacementFields() {
		return false, wordErr("editor.err.identity.this")
	}
	view, err := m.Map()
	if err != nil {
		return false, err
	}
	if index < 0 || index >= len(view.AuthoredUnits) {
		return false, wordErr("editor.speaker.err.nounit", index)
	}
	u := view.AuthoredUnits[index]
	want, ok := mapload.Place(u, id, t, s.mission())
	if !ok {
		return false, wordErr("editor.err.identitykey")
	}
	var sets []mapedit.FieldSet
	if want.ClassID != u.ClassID {
		sets = append(sets, mapedit.FieldSet{Key: "class", Value: int64(want.ClassID)})
	}
	if want.ClassSubID != u.ClassSubID {
		sets = append(sets, mapedit.FieldSet{Key: "tier", Value: int64(want.ClassSubID)})
	}
	if want.DefID != u.DefID {
		sets = append(sets, mapedit.FieldSet{Key: "definition", Value: int64(want.DefID)})
	}
	if want.Flags&1 != u.Flags&1 {
		sets = append(sets, mapedit.FieldSet{Key: "npcflag", Value: int64(want.Flags & 1)})
	}
	if want.Flags&^1 != u.Flags&^1 || want.ServerID != u.ServerID {
		return false, wordErr("editor.err.identityfield")
	}
	if len(sets) == 0 {
		return false, nil
	}
	was := s.footprintOf(m, mapedit.KindUnit, index)
	if err := m.SetFields(mapedit.KindUnit, index, sets...); err != nil {
		return false, err
	}
	return true, s.checkPlacement(admissionFor(m, ui.KindUnit, admitField), mapedit.KindUnit, m, index, was)
}
