package game

import (
	"fmt"
	"image"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/render/text"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// tavernTalkObject is the object a talk-only cell stands for: the live actor
// the npc record's `Flags` terms admit, or the synthesised one
// (TAVERN-TALKPIC-016). Its fields are the `+0x18c` bits and the `+0x15b` byte
// the cell's sheet and the left panel read.
type tavernTalkObject struct {
	// live is the matched party member's index in shopParty, or -1 for a
	// synthesised object.
	live int
	// hero, mage and human are `+0x18c` bits 0, 1 and 0x10.
	hero, mage, human bool
	// sheet is `+0x15b`: the npc id on the synthesised arm, the mercenary type
	// byte on a live hired or stock unit.
	sheet int
	// stock is the mercenary type of a matched stock unit, else 0.
	stock int
}

// statistics reports `+0x18c & 0x40` clear, which TAVERN-TALKSTATS-017 gates
// the statistics panel on. The synthesiser stores 0x48 and no later store
// clears bit 0x40; a live actor's class setter keeps only bit 0x80.
func (o tavernTalkObject) statistics() bool { return o.live >= 0 }

// composed reports `+0x18c & 0x11`, which chooses the composed figure over the
// infowindow picture below the panel.
func (o tavernTalkObject) composed() bool { return o.hero || o.human }

// tavernStockActor is one stock mercenary unit the original builds at tavern
// entry: types 1..15 from their stage-level templates (TAVERN-ORDER-015,
// SAV-926). Only the Human types 3..15 can answer a talk record.
type tavernStockActor struct {
	typ   int
	actor speakerActor
}

// tavernTalkCast is the live actor population a talk record resolves over:
// the carried party in party order, then the stock mercenary units in the
// stock walk. The original walks one actor map holding both
// (DLG-SPEAKER-023); the walk is by buckets of the runtime id, the newest
// first in a bucket (DLG-ORDER-085, TAVERN-153); party first is this build's
// order (DIV-3238). The town has no world, so every actor is
// alive.
func tavernTalkCast(party []mapload.PartyMember, stock []tavernStockActor) speakerCast {
	c := newSpeakerCast(party, nil)
	for k, a := range stock {
		a.actor.id = sim.EntityID(len(party) + k)
		c.actors = append(c.actors, a.actor)
	}
	return c
}

// tavernStockActors builds the Human stock units of the current stage from
// the Humans rows `NPC%02d_<level>`, in the stock walk. The Face term reads
// the row's own `Face` column, and the Picture term its `TypeID`.
func (t *townScreen) tavernStockActors() []tavernStockActor {
	if t == nil || t.sess == nil || t.in.Table == nil || t.sess.Town == nil {
		return nil
	}
	var out []tavernStockActor
	for _, typ := range tavernStockWalk(t.sess.Town.tavernStockIDs) {
		if mapload.TableEdition(nil).TavernUnit(typ) {
			continue
		}
		name := fmt.Sprintf("NPC%02d_%d", typ, mercenaryLevel(t.sess.Town.Chapter()))
		i := data.FindHumanByName(t.in.Table.Humans, name)
		if i == data.NotFound {
			continue
		}
		def, err := data.NewHumanDef(name, t.in.Table.Humans.EntryParams(i))
		if err != nil {
			continue
		}
		dir, face := data.FigureFor(def.TypeID, def.Face, def.Gender)
		out = append(out, tavernStockActor{typ: typ, actor: speakerActor{
			fig: figureID{Dir: dir, Face: face}, face: int32(def.Face), typeID: def.TypeID}})
	}
	return out
}

// tavernSpeakerCast is the cast a tavern conversation's speakers resolve over:
// the stock units, each wearing the set its generated candidate wears, so a
// speaker one of them answers is drawn as that unit is in the inspection panel
// (DLG-SPEAKER-023, TAVERN-TALKPIC-016). The party is not in it. A party
// member's dialogue figure is the town's own composition of him, and a Hero
// record never admits a unit. The player's figure still answers the `MySex` and
// `MyClass` terms.
func (t *townScreen) tavernSpeakerCast() speakerCast {
	party, stock := t.shopParty(), t.tavernStockActors()
	c := tavernTalkCast(party, stock)
	c.actors = c.actors[len(party):]
	worn, layers := make(map[sim.EntityID]data.Equipment, len(stock)), map[sim.EntityID][]figureLayer{}
	for k, unit := range stock {
		if squad, ok := t.tavernSquad(unit.typ, 1); ok && len(squad) == 1 {
			worn[c.actors[k].id] = mapload.PartyDoll(squad[0], t.in.Table)
			layers[c.actors[k].id] = figureLayersFor(squad[0].Positions, t.in.Table)
		}
	}
	c.worn = func(id sim.EntityID) data.Equipment { return worn[id] }
	c.layers = func(id sim.EntityID) []figureLayer { return layers[id] }
	return c
}

// tavernTalkFrames is the sheet a talk cell draws: HeroMage or HeroFighter for
// a Hero object, else Unit<+0x15b>. An unshipped sheet answers nil; the
// original aborts there (DIV-1408).
func tavernTalkFrames(art *ui.TownTavernArt, o tavernTalkObject) []image.Image {
	if art == nil {
		return nil
	}
	if o.hero {
		if o.mage {
			return art.HeroFrames[1]
		}
		return art.HeroFrames[0]
	}
	if o.sheet <= 0 || o.sheet >= len(art.UnitFrames) {
		return nil
	}
	return art.UnitFrames[o.sheet]
}

// tavernTalkObject answers which object InnNPC value npc stands for under
// the edition's inn profile.
//
// A record carrying `Platoon` is the mercenary section of type npc. It stands
// for a carried unit of that type, else for that type's stock unit, as the
// talk picture does (platoonTalkPicture). The term compares the npc id with
// the unit's mercenary type byte (TAVERN-066); the owner saw the original show
// the type-2 stock unit's statistics for npc2.
func (t *townScreen) tavernTalkObject(npc int) tavernTalkObject {
	rec, known := t.in.NPCFaces[int32(npc)]
	in := innActorInput{party: t.shopParty(), stock: t.tavernStockActors(), record: rec, known: known, campaign: t.state(), install: t.in}
	if t.in.Table != nil {
		e, _ := t.in.Table.NPCCatalog.Entry(int32(npc))
		in.figure = e.Figure
	}
	return innActor(t.innProfile(), npc, in).object
}

// tavernTalkDetail is the left panel for a selected talk cell
// (TAVERN-TALKSTATS-017): a live member's statistics card and figure, or, for
// a synthesised object, no statistics and either its composed face figure or
// its class's infowindow picture.
func (t *townScreen) tavernTalkDetail(npc int) (ui.TownCharacterView, bool) {
	o := t.tavernTalkObject(npc)
	v := t.roomPersonCard(ui.PanelSubject{}, nil, false)
	if o.stock > 0 {
		detail, _, _, ok := t.tavernCandidateDetail(o.stock)
		return detail, ok
	}
	if o.statistics() {
		party := t.shopParty()
		if len(t.shopFigures) != len(party) {
			t.composeShopFaces()
		}
		m := party[o.live]
		var figure *image.RGBA
		if o.live < len(t.shopFigures) {
			figure = t.shopFigures[o.live]
		}
		p := t.buildRoomPatron(m, npc, roomPersonProfiles["live"], figure)
		v = t.roomPersonCard(p.subject, p.figure, true)
		return v, true
	}
	if o.composed() {
		pic, _, ok := t.resolver.SpeakerFace(npc)
		v.Figure = pic
		return v, ok && pic != nil
	}
	// Neither Hero nor Human: the infowindow picture of the class the object
	// holds, which the synthesiser sets only under a `Picture` token.
	rec := t.in.NPCFaces[int32(npc)]
	if !rec.Tokens.Has(data.NPCTokenPicture) || !rec.HasClass || t.in.Units == nil {
		return v, false
	}
	var src entrySource
	if t.in.Archives != nil {
		src = t.in.Archives.Containers
	}
	if t.resolver.portraits == nil {
		t.resolver.portraits = make(map[string]*image.RGBA)
	}
	v.Figure = classPortrait(src, t.in.Units.Classes[rec.Class], rec.Face, t.resolver.portraits)
	return v, v.Figure != nil
}

// renderTavernTalkDetail sets the selected talk cell's panel. The result is
// cached in the tavern detail fields under the key -npc, which no mercenary
// type takes; a selection change clears it (clearTavernDetail).
func (t *townScreen) renderTavernTalkDetail(v *ui.TownSurfaceView, npc int) {
	key := -npc
	if npc <= 0 || t.tavernDetailType != key {
		detail, ok := t.tavernTalkDetail(npc)
		t.clearTavernDetail()
		t.tavernDetailType = key
		if ok {
			t.tavernDetail = detail
			t.tavernDetailText = text.RecordStream(func() {
				t.tavernDetailPixels = t.renderTavernPerson(detail)
			})
		}
	}
	v.Candidate, v.CandidatePixels, v.CandidateText = t.tavernDetail, t.tavernDetailPixels, t.tavernDetailText
}
