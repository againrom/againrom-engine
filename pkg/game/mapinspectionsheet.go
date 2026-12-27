package game

import (
	"cmp"
	"fmt"
	"iter"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/intmath"
	"againrom/pkg/mapload"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// unitValues are the numbers the unit popup shows of one placement's actor.
type unitValues struct {
	HP, MaxHP, Mana, MaxMana                         int32
	Body, Mind, Spirit, Reaction                     int32
	ToHit, DamageMin, DamageMax, Defence, Absorption int32
	Speed, Sight, XP                                 int32
	Protection, Resistance                           [5]int32
	Skill                                            [data.SkillSlots]int32
	Spells                                           []int32 // spell ids the actor knows, ascending
	TypeID, GoldChance, GoldMin, GoldMax             int32
}

// unitSheet is one placement as the game builds it: its actor's values and
// the items its body holds, which are what its corpse drops.
type unitSheet struct {
	Values     unitValues
	Worn       [sim.EquipSlots]sim.ItemInstance
	Carried    []sim.ItemInstance
	Suppressed bool // the template's name holds NPC: the inventory is deleted at death
	// Life, Decay and Facing are how the game draws the actor at mission
	// start: its life state, decay stage and sheet facing.
	Life          uint8
	Decay, Facing int
	// Positions is what the actor wears in the places a mod adds.
	Positions []sim.Position
}

// wornAt is what the sheet wears in a place, one of the twelve or an added one.
func (s unitSheet) wornAt(slot int) sim.ItemInstance {
	if slot > sim.EquipSlots {
		return sim.Positioned(s.Positions, slot)
	}
	return s.Worn[slot-1]
}

// valuesOf reads the popup's numbers off a spawned actor. The damage range is
// the base to base plus spread the combat draw covers, the gold range the
// minimum to minimum plus maximum the death roll covers (HERO-KILL-027).
func valuesOf(e sim.Entity) unitValues {
	v := unitValues{HP: e.HP, MaxHP: e.MaxHP, Mana: e.Mana, MaxMana: e.MaxMana,
		Mind: e.Mind, Spirit: e.Spirit, Reaction: e.Reaction,
		ToHit: e.ToHit, DamageMin: e.DamageBase, DamageMax: intmath.Add32(e.DamageBase, e.DamageSpread),
		Defence: e.Defence, Absorption: e.Absorption,
		Speed: e.OwnSpeed(), Sight: int32(e.ScanRange), XP: e.XPValue, Protection: e.Protection,
		Skill: e.Skill, TypeID: e.TypeID, GoldChance: e.GoldChance,
		GoldMin: e.TreasureMin, GoldMax: e.TreasureMin + e.TreasureMax}
	if e.NativeBasis.BodyPresent {
		v.Body = int32(e.NativeBasis.Body)
	}
	for i, r := range e.Resistance {
		v.Resistance[i] = int32(r)
	}
	for id := int32(1); id < 32; id++ {
		if e.KnownSpells&(uint32(1)<<uint(id)) != 0 {
			v.Spells = append(v.Spells, id)
		}
	}
	return v
}

// inspectionRoute is how far the editor starts a map for a view or a check.
type inspectionRoute uint8

const (
	// inspectWorld is the world builder alone, over a copy of the map without
	// its unrostered placements.
	inspectWorld inspectionRoute = iota
	// inspectRoster is the world builder over the map as given, with the
	// person roster beside the world.
	inspectRoster
	// inspectViewed is the world the game opens a plain map as, over a viewer.
	inspectViewed
	// inspectCampaign is a campaign mission start without a script.
	inspectCampaign
	// inspectCheck is the mission build with its script and party placement.
	inspectCheck
)

// inspectionRow is what the editor starts a map with beside the map and table.
type inspectionRow struct {
	route   inspectionRoute
	mission int              // campaign and check: the mission number
	source  string           // check: where the map came from, to name a failure
	units   *terrain.UnitSet // viewed: the unit art
	viewer  *ui.Viewer       // viewed
}

// inspectionStart is the started map: its world and what the route adds.
type inspectionStart struct {
	world  *sim.World
	roster map[sim.EntityID]mapload.PartyMember
	start  mapload.Start
	view   *mapWorld
}

// startInspection is the one start of a map for an editor view or check, at
// the difficulty the game opens a map with. A route may change m.
func startInspection(m *alm.Map, t *mapload.Table, row inspectionRow) (inspectionStart, error) {
	switch row.route {
	case inspectRoster:
		w, roster, err := mapload.FromALMRoster(m, t, openDifficulty)
		return inspectionStart{world: w, roster: roster}, err
	case inspectViewed:
		mw, err := openMapWorld(m, t, row.units, row.viewer)
		if err != nil {
			return inspectionStart{}, err
		}
		return inspectionStart{world: mw.world, view: mw}, nil
	case inspectCampaign:
		w, st, err := mapload.StartCampaignMission(m, t, openDifficulty, nil, row.mission)
		return inspectionStart{world: w, start: st}, err
	case inspectCheck:
		ms, err := StartMissionFrom(m, row.source, row.mission, t, openDifficulty, nil)
		if err != nil {
			return inspectionStart{}, err
		}
		return inspectionStart{world: ms.World, start: ms.Start}, nil
	}
	w, err := mapload.FromALMWith(m, t, openDifficulty)
	return inspectionStart{world: w}, err
}

// unitSheets builds the world the game builds from m at Normal difficulty,
// the middle choice and the identity (UNIT-GATE-012), and reads each
// placement's actor: the world builder mints placement i as entity i. A map
// the builder refuses yields its error and no sheet.
func unitSheets(m *alm.Map, t *mapload.Table) ([]unitSheet, error) {
	started, err := startInspection(m, t, inspectionRow{})
	if err != nil {
		return nil, err
	}
	w := started.world
	// A placement whose owner names no Player is no entity and keeps the empty
	// sheet; the others take their entity's.
	out := make([]unitSheet, len(m.Units))
	for i, k := range mapload.PlacementEntities(m) {
		if k < 0 {
			continue
		}
		id := sim.EntityID(k)
		e, ok := w.Entity(id)
		if !ok {
			return nil, fmt.Errorf("the world holds no actor for placement %d", i)
		}
		s := unitSheet{Values: valuesOf(e), Suppressed: e.SuppressCorpseLoot, Life: lifeOf(&e), Decay: int(e.Decay), Facing: drawnFacing(e)}
		s.Worn, _ = w.EquippedItems(id)
		s.Positions = w.Positions(id)
		s.Carried, _ = w.CarriedItems(id)
		out[i] = s
	}
	return out, nil
}

// itemList names items in order for the font or for UTF-8 host text.
func (x *MapInspector) itemList(items []sim.ItemInstance, hostText bool) string {
	return x.itemNames(slices.All(items), 0, hostText)
}

func (x *MapInspector) itemNames(items iter.Seq2[int, sim.ItemInstance], first int, hostText bool) string {
	var names []string
	for i, it := range items {
		if i < first {
			continue
		}
		if !it.Empty() {
			names = append(names, itemName(mapload.ItemFace(x.table, it), x.table))
		}
	}
	if len(names) == 0 {
		none := x.word("editor.unit.none")
		if hostText {
			return none
		}
		return none
	}
	list := strings.Join(names, ", ")
	return x.fontUTF8(list)
}

// unitDefinition names the definition placement u sets, resolved as r, in
// the font's encoding: the Humans row its npc flag or definition id reaches,
// or the definition id no row answers. A placement whose class alone
// selects its row sets none and gives "".
func (x *MapInspector) unitDefinition(u alm.Unit, r mapload.Resolution) string {
	enc := plainText
	switch {
	case (r.Arm == mapload.ArmNPC || r.Arm == mapload.ArmServerID) && r.Found() && x.table != nil && x.table.Humans != nil:
		return fmt.Sprintf(enc(x.word("editor.unit.definition")), r.Index, x.fontUTF8(x.table.Humans.EntryName(r.Index)))
	case r.Arm == mapload.ArmServerID:
		id := u.ServerID
		if x.table == nil || x.table.ClassPlacementFields() {
			id = u.DefID
		}
		return fmt.Sprintf(enc(x.word("editor.unit.nodefinition")), id)
	}
	return ""
}

// sheetLines are the unit popup's characteristics and loot sections for
// placement u resolved as r, with headings, in the font's encoding: each
// word is encoded and every installed name keeps its own bytes.
func (x *MapInspector) sheetLines(u alm.Unit, r mapload.Resolution, s unitSheet, words sheetWords) []ui.InspectionLine {
	v := s.Values
	enc := plainText
	var out []ui.InspectionLine
	head := func(text string) { out = append(out, ui.InspectionLine{Text: text, Role: "heading"}) }
	line := func(text string) { out = append(out, ui.InspectionLine{Text: text}) }
	head(enc(x.word(cmp.Or(words.head, "editor.unit.sheet"))))
	line(enc(x.word(cmp.Or(words.scaling, "editor.unit.scaling"))))
	switch {
	case r.Arm == mapload.ArmUnits && r.Found():
		line(fmt.Sprintf(enc(x.word("editor.unit.row")), r.Index, x.fontUTF8(x.table.Units.EntryName(r.Index))))
	case r.Found():
		line(fmt.Sprintf(enc(x.word("editor.unit.template")), r.Index, x.fontUTF8(x.table.Humans.EntryName(r.Index))))
	default:
		line(enc(x.word("editor.unit.defaults")))
	}
	if r.Arm == mapload.ArmNPC {
		line(fmt.Sprintf(enc(x.word("editor.unit.npc")), u.ClassSubID, r.Index))
	}
	line(fmt.Sprintf(enc(x.word("editor.unit.vitals")), v.HP, v.MaxHP, v.Mana, v.MaxMana))
	line(fmt.Sprintf(enc(x.word("editor.unit.stats")), v.Body, v.Mind, v.Spirit, v.Reaction))
	line(fmt.Sprintf(enc(x.word("editor.unit.combat")), v.ToHit, v.DamageMin, v.DamageMax, v.Defence, v.Absorption))
	line(fmt.Sprintf(enc(x.word("editor.unit.motion")), v.Speed, v.Sight, v.XP))
	p, res, k := v.Protection, v.Resistance, v.Skill
	line(fmt.Sprintf(enc(x.word("editor.unit.protection")), p[0], p[1], p[2], p[3], p[4]))
	line(fmt.Sprintf(enc(x.word("editor.unit.resistance")), res[0], res[1], res[2], res[3], res[4]))
	line(fmt.Sprintf(enc(x.word("editor.unit.skills")), k[0], k[1], k[2], k[3], k[4], k[5]))
	spells := enc(x.word("editor.unit.none"))
	if len(v.Spells) > 0 {
		var names []string
		for _, id := range v.Spells {
			name := fmt.Sprintf("spell %d", id)
			if x.table != nil && x.table.Spells != nil && int(id) < x.table.Spells.Len() {
				name = x.fontUTF8(x.table.Spells.EntryName(int(id)))
			}
			names = append(names, name)
		}
		spells = strings.Join(names, ", ")
	}
	line(fmt.Sprintf(enc(x.word("editor.unit.spells")), spells))
	if r.Arm != mapload.ArmUnits {
		line(fmt.Sprintf(enc(x.word("editor.unit.worn")), x.itemNames(sim.Worn(&s.Worn), 0, false)))
	}
	return append(out, x.corpseDropLines(s)...)
}

func (x *MapInspector) corpseDropLines(s unitSheet) []ui.InspectionLine {
	v := s.Values
	enc := plainText
	var out []ui.InspectionLine
	head := func(text string) { out = append(out, ui.InspectionLine{Text: text, Role: "heading"}) }
	line := func(text string) { out = append(out, ui.InspectionLine{Text: text}) }
	head(enc(x.word("editor.unit.loot")))
	if s.Suppressed {
		line(enc(x.word("editor.unit.loot.nothing")))
	} else {
		weapon := s.Worn[0]
		line(fmt.Sprintf(enc(x.word("editor.unit.loot.carried")), x.itemList(s.Carried, false)))
		line(fmt.Sprintf(enc(x.word("editor.unit.loot.worn")), x.itemNames(sim.Worn(&s.Worn), 1, false)))
		switch {
		case weapon.Empty():
			line(fmt.Sprintf(enc(x.word("editor.unit.loot.weapon")), enc(x.word("editor.unit.none"))))
		case weapon.InnateWeapon():
			line(fmt.Sprintf(enc(x.word("editor.unit.loot.innate")), x.itemList(s.Worn[:1], false)))
		default:
			line(fmt.Sprintf(enc(x.word("editor.unit.loot.weapon")), x.itemList(s.Worn[:1], false)))
		}
	}
	if v.TypeID > 0x40 && v.GoldChance > 0 {
		line(fmt.Sprintf(enc(x.word("editor.unit.loot.gold")), v.GoldChance, v.GoldMin, v.GoldMax))
	} else {
		line(enc(x.word("editor.unit.loot.nogold")))
	}
	return out
}

// fallHeld is an elapsed count past every fall: the dying block's last frame,
// which the game holds once the fall it starts at mission start has played.
const fallHeld = 1 << 30

// fallenDraw draws placement entity e of class c, which the game spawns not
// alive, as the game draws it once its fall has played: the game's own
// corpse selection at the actor's tier, facing and decay stage, in its
// owner's colours.
func (x *MapInspector) fallenDraw(e *ui.MapEntity, c *terrain.UnitClass, tier int, sheet unitSheet, shade uint32) {
	art, frame, mirror, ok := corpseFrame(c, tier, sheet.Facing>>1, sheet.Decay, fallHeld)
	if !ok {
		return
	}
	e.Art, e.Frame, e.Mirror, e.Life = art, frame, mirror, sheet.Life
	e.DrawCategory = terrain.UnitCategoryFor(c, uint8(sheet.Decay))
	if palette := x.units.OwnerPalette(art, shade); palette != nil {
		tinted := *frame
		tinted.Palette = *palette
		e.Frame = &tinted
	}
}
