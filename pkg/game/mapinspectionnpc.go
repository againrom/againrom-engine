package game

import (
	"bytes"
	"fmt"
	"image"
	"maps"
	"math"
	"math/bits"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

type npcChoiceKeep struct {
	table    *mapload.Table
	mod      *editorMod
	mission  int
	selector int
	language string
	records  int
	lists    map[string][]ui.InspectionChoice
}

func (x *MapInspector) npcChoices(maxID int64, roles []heroRole) []ui.InspectionChoice {
	if x.table == nil {
		return nil
	}
	k := &x.npcLists
	selector, language := x.pageCode().Selector, ""
	if x.archives != nil {
		language = x.archives.Base.Profile.Language
	}
	records := len(x.table.NPCCatalog.Records())
	if k.lists == nil || k.table != x.table || k.mod != x.mod || k.mission != x.identityMission || k.selector != selector || k.language != language || k.records != records {
		*k = npcChoiceKeep{table: x.table, mod: x.mod, mission: x.identityMission, selector: selector, language: language, records: records, lists: map[string][]ui.InspectionChoice{}}
	}
	key := fmt.Sprint(maxID, roles)
	list, ok := k.lists[key]
	if !ok {
		for _, e := range x.table.NPCCatalog.Records() {
			id := int64(e.ID)
			if id < 0 || id > maxID && e.Mod == "" {
				continue
			}
			list = append(list, x.textChoice(id, fmt.Sprintf("%d: %s", id, x.npcName(e, roles))))
		}
		slices.SortFunc(list, func(a, b ui.InspectionChoice) int { return int(a.Value - b.Value) })
		k.lists[key] = list
	}
	return slices.Clone(list)
}

// editorSpeakers is the map at mission start as a dialogue's speaker
// resolution reads it, kept while the map bytes and the table stay the same:
// the map the mission opens (border placements withdrawn), the world built
// from it at Normal difficulty, the cast missionSpeakers makes over that
// world's placements and liveness, each creature's tier, the speaker records,
// and the speaker list's faces. The faces are those of the naming key.
type editorSpeakers struct {
	from  []byte
	table *mapload.Table
	here  speakerMap
	// m is the map as the mission opens it; placed[i] is the index in m of the
	// authored placement i, or -1 for a placement the start withdrew by its
	// fates[i].
	m       *alm.Map
	placed  []int
	fates   []mapload.PlacementFate
	world   *sim.World
	tiers   map[sim.EntityID]int
	records map[int32]data.NPCFace
	cast    speakerCast
	faces   map[int64]*image.RGBA
	// heroFaces are the faces tried for a speaker with a planted starting
	// hero, nil for none.
	heroFaces map[heroFaceKey]*image.RGBA
	naming    string
}

// heroFaceKey is a speaker and a planted starting hero, a bit of
// ui.HeroAudience.
type heroFaceKey struct {
	speaker int64
	hero    int
}

// missionStart is the map's editorSpeakers, built again when the map's
// bytes, the table or the mod the map lives in changed.
func (s *mapInspectionEdits) missionStart() *editorSpeakers {
	b, t, here := s.model.Bytes(), s.inspector.table, s.speakerHere()
	naming := ""
	if len(s.naming) > 0 {
		naming = fmt.Sprint(slices.Sorted(maps.Keys(s.naming)))
	}
	if sp := s.speakers; sp != nil && sp.table == t && sp.here == here && bytes.Equal(sp.from, b) {
		if sp.naming != naming {
			sp.naming = naming
			clear(sp.faces)
			clear(sp.heroFaces)
		}
		return sp
	}
	sp := &editorSpeakers{from: b, table: t, here: here, naming: naming, faces: map[int64]*image.RGBA{}, heroFaces: map[heroFaceKey]*image.RGBA{}}
	s.speakers = sp
	authored, err := s.model.Map()
	if err != nil || t == nil {
		return sp
	}
	// The mission opens the map with its border placements withdrawn, and the
	// world build is free to change the map it is given.
	m, err := s.model.Map()
	if err != nil {
		return sp
	}
	sp.placed = make([]int, len(authored.Units))
	kept := 0
	sp.fates = mapload.PlacementFates(authored, t)
	for i, fate := range sp.fates {
		sp.placed[i] = -1
		if fate.Refusal == mapload.Kept {
			sp.placed[i] = kept
			kept++
		}
	}
	mapload.WithdrawBorderPlacements(m, t)
	sp.m, sp.tiers = m, entityTiers(m, t)
	sp.records = missionSpeakerFaces(t, mapSpeakerRows(authored), s.inspector.textSelector(), speakerFaces(t))
	started, err := startInspection(m, t, inspectionRow{route: inspectRoster})
	world, roster := started.world, started.roster
	if err != nil || world == nil {
		return sp
	}
	sp.world = world
	// The mission driver's own questions of a world: who is alive and what each
	// wears.
	mw := &mapWorld{world: world}
	sp.cast = newSpeakerCast(editorHero(), &speakerWorld{
		actors: missionSpeakers(m, t, roster, nil, nil, placedEntities(m, world.Entities(), roster, nil)),
		alive:  mw.entityAlive, worn: mw.equipmentOf,
		units: newSpeakerUnits(here, m, t, mw.unitEntity, mw.entityLiving),
		picture: func(id sim.EntityID) *image.RGBA {
			e, ok := world.Entity(id)
			if !ok {
				return nil
			}
			r := s.speakerResolver(sp)
			return infoPortrait(r.src, r.units, e.Class, sp.tiers[id], r.portraits)
		},
	})
	return sp
}

// speakerHere is the open map as a mod's speaker record names it, the zero
// speakerMap for a map that lives in no mod.
func (s *mapInspectionEdits) speakerHere() speakerMap {
	key, ok := s.speakerMapKey()
	if !ok {
		return speakerMap{}
	}
	return speakerMap{mod: s.inspector.mod.id, path: key}
}

// speakerResolver resolves speakers over sp, through the inspector's picture
// caches. Its cast puts first the units s.naming holds, by the game's own
// test (DIV-7587).
func (s *mapInspectionEdits) speakerResolver(sp *editorSpeakers) *speakerResolver {
	x := s.inspector
	if x.speakerPictures == nil {
		x.speakerPictures = map[string]*image.RGBA{}
		x.speakerFigures = map[figureCacheKey]*image.RGBA{}
	}
	var src entrySource
	if x.archives != nil {
		src = x.picturesFrom().artSource()
	}
	cast := sp.cast
	if len(s.naming) > 0 && sp.world != nil {
		cast.named = (&mapWorld{world: sp.world, mission: &missionNotices{named: s.naming}}).messageNames
	}
	return &speakerResolver{src: src, units: x.units, npcFaces: sp.records,
		portraits: x.speakerPictures, figurePics: x.speakerFigures, cast: cast}
}

// npcPortraits are the faces of the NPC records the choices name, by choice
// value: each the picture a dialogue on this map shows at mission start when
// that NPC speaks, cut as the dialogue pane cuts it. A choice whose record
// has no face has no entry.
func (s *mapInspectionEdits) npcPortraits(choices []ui.InspectionChoice) map[int64]*image.RGBA {
	x := s.inspector
	if x == nil || x.table == nil {
		return nil
	}
	var sp *editorSpeakers
	var r *speakerResolver
	var layer []data.NPCLayerRecord
	layerBuilt := false
	out := map[int64]*image.RGBA{}
	for _, c := range choices {
		var pic *image.RGBA
		tried := false
		if sp != nil {
			pic, tried = sp.faces[c.Value]
		}
		if !tried {
			if x.archives != nil {
				if sp == nil {
					sp = s.missionStart()
				}
				if r == nil {
					r = s.speakerResolver(sp)
				}
				if c.Value >= 0 && c.Value <= math.MaxInt32 {
					if face, window, ok := r.SpeakerFace(int(c.Value)); ok {
						pic = ui.SpeakerPortrait(face, window)
					}
				}
			}
			if pic == nil && c.Value >= 0 && c.Value <= math.MaxInt32 {
				if !layerBuilt {
					layer, layerBuilt = s.modSpeakerLayer(), true
				}
				for _, rec := range layer {
					if int64(rec.ID) == c.Value && rec.Face.Kind == data.NPCModPicture && rec.Face.Picture != nil {
						pic = ui.SpeakerPortrait(rec.Face.Picture, ui.NoticeFaceWindow(rec.Face.WindowX, rec.Face.WindowY))
						break
					}
				}
			}
			if sp != nil {
				sp.faces[c.Value] = pic
			}
		}
		if pic != nil {
			out[c.Value] = pic
		}
	}
	return out
}

// UnitSpeaker is the speaker that shows placement unit at mission start. A
// person takes its own NPC record when that record resolves to it, else the
// lowest speaker that resolves to it, no hire's record and no record the
// player's hero answers before it (heroAnswers). A creature takes its Units row's number, else the
// lowest speaker whose picture is the one its info window shows. When no speaker shows the
// unit, the miss says why.
func (s *mapInspectionEdits) UnitSpeaker(unit int) (int64, ui.SpeakerMiss) {
	return s.unitSpeaker(unit)
}

// unitSpeaker is the one rule UnitSpeaker answers; the writer of a speaker
// made of a unit asks it too, so a unit is made a speaker only for a miss the
// pick states.
func (s *mapInspectionEdits) unitSpeaker(unit int) (int64, ui.SpeakerMiss) {
	x := s.inspector
	sp := s.missionStart()
	if sp.m == nil || sp.world == nil || unit < 0 || unit >= len(sp.placed) {
		return 0, ui.SpeakerMiss{Cause: ui.SpeakerNoMission}
	}
	if sp.placed[unit] < 0 {
		if sp.fates[unit].Refusal == mapload.RefusedClass {
			return 0, ui.SpeakerMiss{Cause: ui.SpeakerNoPlacement}
		}
		return 0, ui.SpeakerMiss{Cause: ui.SpeakerBorder}
	}
	if id, ok := s.boundSpeaker(unit); ok {
		return id, ui.SpeakerMiss{}
	}
	unit = sp.placed[unit]
	var ids []int64
	for _, c := range x.npcChoices(255, s.row().heroRoles) {
		ids = append(ids, c.Value)
	}
	u := sp.m.Units[unit]
	r := mapload.Resolve(u, x.table)
	// The mission start here has no starting hero, so it builds no unit for
	// an npc record the start composes from the hero.
	if _, rows, _ := mapload.IdentifyAt(u, x.table, s.mission()); len(rows) > 0 {
		return 0, ui.SpeakerMiss{Cause: ui.SpeakerByHero}
	}
	if r.Arm == mapload.ArmUnits {
		return s.creatureSpeaker(sp, unit, ids)
	}
	if _, person := sp.cast.actor(sim.EntityID(unit)); person && !sp.world.EntityAlive(sim.EntityID(unit)) {
		return 0, ui.SpeakerMiss{Cause: ui.SpeakerDown}
	}
	shows := func(id int64) bool {
		rec, ok := sp.records[int32(id)]
		if !ok || mercenaryRecord(rec) || sp.heroAnswers(rec, sim.EntityID(unit)) {
			return false
		}
		a, ok := sp.cast.resolveNPC(int32(id), rec)
		return ok && a.id == sim.EntityID(unit)
	}
	if own := int64(r.NPC); r.Arm == mapload.ArmNPC && slices.Contains(ids, own) && shows(own) {
		return own, ui.SpeakerMiss{}
	}
	for _, id := range ids {
		if shows(id) {
			return id, ui.SpeakerMiss{}
		}
	}
	return 0, s.personMiss(sp, unit, ids)
}

// heroAnswers reports whether the player's starting hero, of any kind, answers
// rec before placement unit does. A mission mints him after the placements,
// and the search meets the newest of a bucket first (DLG-ORDER-085), so a
// record both fit names him and not the unit.
func (sp *editorSpeakers) heroAnswers(rec data.NPCFace, unit sim.EntityID) bool {
	id, ok := sp.world.NextEntityID()
	if !ok || rec.ByNumber || !speakerBefore(uint32(id), uint32(unit)) {
		return false
	}
	for _, k := range herokind.AudienceOrder {
		party := plantedHero(k)
		c := sp.cast
		c.playerDir, c.hasPlayer = playerDirection(party)
		if c.matches(rec, partyActor(id, party[0])) {
			return true
		}
	}
	return false
}

// personMiss is why no speaker shows person unit of the mission start: the
// placement makes no person, no record's terms fit it, or a record fits it and shows another unit first. For the last, the
// record is the one with most terms (the lowest on a tie) and the cell the
// first unit that record shows.
func (s *mapInspectionEdits) personMiss(sp *editorSpeakers, unit int, ids []int64) ui.SpeakerMiss {
	actor, ok := sp.cast.actor(sim.EntityID(unit))
	if !ok {
		return ui.SpeakerMiss{Cause: ui.SpeakerNoPlacement}
	}
	best, terms := int64(-1), -1
	for _, id := range ids {
		rec, ok := sp.records[int32(id)]
		if !ok || mercenaryRecord(rec) || !sp.cast.matches(rec, actor) {
			continue
		}
		if n := bits.OnesCount32(uint32(rec.Tokens)); n > terms {
			best, terms = id, n
		}
	}
	if best < 0 {
		return ui.SpeakerMiss{Cause: ui.SpeakerNoFit}
	}
	first, ok := sp.cast.resolveNPC(int32(best), sp.records[int32(best)])
	if !ok || int(first.id) >= len(sp.m.Units) {
		return ui.SpeakerMiss{Cause: ui.SpeakerNoFit}
	}
	if int(first.id) == unit {
		// Of the placements it is the first; the player's hero answers before it.
		return ui.SpeakerMiss{Cause: ui.SpeakerNotFirst, Record: best, Unit: s.inspector.word("editor.towns.when.kind.hero")}
	}
	at := sp.m.Units[first.id]
	return ui.SpeakerMiss{Cause: ui.SpeakerNotFirst, Record: best, Cell: image.Pt(int(at.X>>8), int(at.Y>>8)), Unit: s.inspector.unitLabel(at, s.mission())}
}

// creatureSpeaker is the lowest of ids whose dialogue picture is the one the
// info window shows for creature unit at mission start. No speaker carries
// the picture of a creature of a class the speaker list does not name, or of
// a unit whose class composes a figure.
func (s *mapInspectionEdits) creatureSpeaker(sp *editorSpeakers, unit int, ids []int64) (int64, ui.SpeakerMiss) {
	e, ok := sp.world.Entity(sim.EntityID(unit))
	if !ok {
		return 0, ui.SpeakerMiss{Cause: ui.SpeakerNoPlacement}
	}
	miss := ui.SpeakerMiss{Cause: ui.SpeakerNoPicture}
	if data.ComposesFigure(e.Class) {
		return 0, miss
	}
	r := s.speakerResolver(sp)
	want := infoPortrait(r.src, r.units, e.Class, sp.tiers[e.ID], r.portraits)
	if want == nil {
		return 0, miss
	}
	// The creature's own number first, where the dialogue shows its picture.
	if a, ok := sp.cast.actor(e.ID); ok && a.creature {
		if face, _, ok := r.SpeakerFace(int(a.word)); ok && face == want {
			return int64(a.word), ui.SpeakerMiss{}
		}
	}
	for _, id := range ids {
		if face, _, ok := r.SpeakerFace(int(id)); ok && face == want {
			return id, ui.SpeakerMiss{}
		}
	}
	return 0, miss
}

// npcName is NPC record e's name in UTF-8. With roles, as the message popup
// names a speaker, a speaker whose person depends on the first hero is its
// role's word; otherwise the record's name, its npcnames.txt line, or its
// section. The npcnames.txt line is the one the game writes as a placed
// person's name: line n, counted from 1, for record n.
func (x *MapInspector) npcName(e data.NPCEntry, roles []heroRole) string {
	id := int64(e.ID)
	if role, ok := x.speakerRole(roles, id); ok {
		return role
	}
	name := e.Name
	if name == "" {
		name = x.npcLine(id)
	}
	return x.messageUTF8([]byte(x.table.Mods.ShownName(name, x.npcRowName(id), e.Section)))
}

func (x *MapInspector) npcLine(id int64) string {
	if x.table != nil && id > 0 && id <= int64(len(x.table.NPCNames)) {
		return x.table.NPCNames[id-1]
	}
	return ""
}

// npcRowName is the name of the Humans row a placement of npc record id
// reaches, "" when the record composes from the starting hero or has no row.
func (x *MapInspector) npcRowName(id int64) string {
	if x.table == nil || x.table.Humans == nil || id < 0 || id > math.MaxInt32 {
		return ""
	}
	c := &x.npcRows
	if c.rows == nil || c.table != x.table || c.mission != x.identityMission {
		c.table, c.mission, c.rows, c.builds = x.table, x.identityMission, map[int32]string{}, c.builds+1
		for _, ident := range mapload.Identities(x.table, x.identityMission) {
			if _, seen := c.rows[ident.NPC]; !seen && ident.Kind == mapload.UnitNamed && ident.Row > 0 && ident.Row < x.table.Humans.Len() {
				c.rows[ident.NPC] = x.fontUTF8(x.table.Humans.EntryName(ident.Row))
			}
		}
	}
	return c.rows[int32(id)]
}

// npcRowCache is the name of the Humans row each npc record reaches, for the
// table and mission it was built on.
type npcRowCache struct {
	table   *mapload.Table
	mission int
	rows    map[int32]string
	builds  int
}

// speakerLabel is speaker id's label in UTF-8 as the message popup builds
// it, false when the install has no such speaker.
func (x *MapInspector) speakerLabel(roles []heroRole, id int64) (string, bool) {
	if role, ok := x.speakerRole(roles, id); ok {
		return role, true
	}
	if x.table == nil || x.table.NPCCatalog == nil || id < 0 || id > math.MaxInt32 {
		return "", false
	}
	e, ok := x.table.NPCCatalog.Entry(int32(id))
	if !ok {
		return "", false
	}
	return x.npcName(e, roles), true
}

// heroLabels builds the hero band's labels from the words format and
// roleFormat, each text passed through encode. On a first-game install heroes
// 1 to 6 name speakers 21 to 26 (TRIG-HEROTPL-076), and each carries that
// speaker's label; on a second-game install the label stays a number.
func (x *MapInspector) heroLabels(roles []heroRole, format, roleFormat string, encode func(string) string) ui.HeroLabels {
	h := ui.HeroLabels{Format: encode(format), RoleFormat: encode(roleFormat)}
	if x == nil {
		return h
	}
	speakers := filesOf(x.installGame()).heroLabelSpeakers
	if len(speakers) > 0 {
		h.Roles = make(map[int64]string, len(speakers))
	}
	for i, speaker := range speakers {
		n := int64(i + 1)
		if label, ok := x.speakerLabel(roles, speaker); ok {
			h.Roles[n] = encode(label)
		}
	}
	return h
}

// editorHeroLabels are the hero band's labels in the editor's words and the
// font's bytes.
func (x *MapInspector) editorHeroLabels(roles []heroRole) ui.HeroLabels {
	return x.heroLabels(roles, x.word("editor.param.hero"), x.word("editor.param.herorole"), plainText)
}

// editorHero is the player's hero the editor's speakers are built with: a
// man, a fighter, the first face. A map has no player yet, and a speaker whose
// face the game takes from the player's hero is shown as it is for a man.
func editorHero() []mapload.PartyMember { return plantedHero(herokind.MaleFighter) }

// plantedHero is a party of one starting hero of that sex and class, the
// first face: the hero the editor reads a dialogue's branch for.
func plantedHero(k herokind.Kind) []mapload.PartyMember {
	return []mapload.PartyMember{{
		PlayerCharacter: true, StartingHero: true,
		FigureDir: string(data.FigureDirFor(k.Mage(), k.Female())), Mage: k.Mage(), FigureFace: 1,
	}}
}

// eventTags are the tag rules of the game the editor's install is.
func (x *MapInspector) eventTags() eventTags {
	if x == nil || x.archives == nil {
		return firstEventTags
	}
	return campaignOf(x.archives.Game()).eventTags
}
