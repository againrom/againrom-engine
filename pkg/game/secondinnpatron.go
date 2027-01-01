package game

import (
	"fmt"
	"image"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/screenart"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// secondInnPatron is one inn seat's person as the page shows it: the
// statistics card's subject, the full figure and the seat's frames. A
// controlled person's frames are the shared hero sheet HeroMage or
// HeroFighter by his mage flag (TAVERN-TALKPIC-016); any other person's
// are the class's patron frames. A person whose campaign template does
// not resolve has no card or figure.
type secondInnPatron struct {
	known   bool
	subject ui.PanelSubject
	figure  *image.RGBA
	frames  []image.Image
	// mask is the figure's slot map and info each worn slot's item text.
	mask  *ui.SlotMask
	info  [sim.EquipSlots][]string
	goods ui.WornGoods
}

// secondInnPatronKey is a seated person of one page, by the room's name: the page room is rebuilt for each paint.
type secondInnPatronKey struct {
	room string
	npc  int
}

// innGuest is the person an inn seats under number npc: the campaign actor,
// or the carried member of his controlled identity. The card, the seat and
// the dialogue ask it (R2-ENGINE-1229, R2-ENGINE-5070). A person outside the
// controlled identities is no hero, so no hero backdrop stands behind him.
func (t *townScreen) innGuest(npc int) (member mapload.PartyMember, carried, ok bool) {
	if npc <= 0 {
		return member, false, false
	}
	if member, ok = t.campaignActor(npc); !ok {
		return member, false, false
	}
	if m, has := t.carriedPatron(npc); has {
		return m, true, true
	}
	if _, controlled := tableEdition(t.in.Table).PartyIdentity(npc); !controlled {
		member.PlayerCharacter = false
	}
	return member, false, true
}

// innPatron projects the resolved campaign actor through the shared card,
// seat art and member portrait composers (R2-SESSION-203, R2-SESSION-213).
func (t *townScreen) innPatron(r *town.RoomSpec, page *screenart.Set, npc int) *secondInnPatron {
	seats := r.Seats
	key := secondInnPatronKey{room: r.Name, npc: npc}
	if p := t.composed.patrons[key]; p != nil {
		return p
	}
	p := &secondInnPatron{frames: page.Pictures(seats.Actor)}
	if t.composed.patrons == nil {
		t.composed.patrons = map[secondInnPatronKey]*secondInnPatron{}
	}
	t.composed.patrons[key] = p
	tbl := t.in.Table
	if tbl == nil {
		return p
	}
	member, carried, ok := t.innGuest(npc)
	if !ok {
		return p
	}
	d := t.townDescription()
	if d != nil && seats.Patron != "" {
		if frames := t.screenArtBundle(d).patron(r.Name, member.Class); len(frames) > 0 {
			p.frames = frames
		}
	}
	profile := roomPersonProfiles["campaign"]
	if carried {
		// A carried member's doll is composed from the equipment he has
		// now, not the row's starting set; an unjoined preview keeps the
		// row's starting set.
		profile.currentFigure = true
	}
	person := t.buildRoomPatron(member, npc, profile, nil)
	person.frames = p.frames
	if _, controlled := tableEdition(t.in.Table).PartyIdentity(npc); controlled && d != nil {
		// A controlled person's seat draws the shared hero sheet,
		// HeroMage or HeroFighter by his mage flag (TAVERN-TALKPIC-016),
		// not the class's patron sheet; the figure stays his doll.
		if frames := t.screenArtBundle(d).heroPatron(r.Name, member.Mage); len(frames) > 0 {
			person.frames = frames
		}
	}
	if r, ok := t.sess.Town.hires().row(npc); ok && r.own != nil && r.own.body != nil && r.own.who.Figure != "" && d != nil {
		if frames := t.screenArtBundle(d).figure(key.room, r.own.body.figure); len(frames) > 0 {
			person.frames = frames
		}
	}
	*p = *person
	return p
}

// carriedPatron is the carried member of controlled party identity npc,
// none when the party does not carry that identity (an unjoined preview
// keeps its row's starting set).
func (t *townScreen) carriedPatron(npc int) (mapload.PartyMember, bool) {
	if t == nil || t.sess == nil || t.in == nil || t.in.Table == nil {
		return mapload.PartyMember{}, false
	}
	if _, ok := tableEdition(t.in.Table).PartyIdentity(npc); !ok {
		return mapload.PartyMember{}, false
	}
	for _, m := range t.sess.Carried {
		if id, ok := mapload.PartyIdentity(m, t.in.Table); ok && id == npc {
			return m, true
		}
	}
	return mapload.PartyMember{}, false
}

// secondInnPersonName names a controlled actor from its resolved member, or
// an ordinary key from its npcnames line (R2-ENGINE-5168).
func secondInnPersonName(in *InstallResources, npc int, resolved ...string) string {
	if _, controlled := tableEdition(in.Table).PartyIdentity(npc); controlled {
		if len(resolved) > 0 && resolved[0] != "" {
			return resolved[0]
		}
		return in.localizedNPCName(npc-1, "")
	}
	return in.localizedNPCName(npc-1, "")
}

// selectedPatron is the selected seat's person, nil without a selection.
func (v roomPageView) selectedPatron(r *town.RoomSpec, page *screenart.Set) *secondInnPatron {
	list, _ := v.t.innPageSeats()
	seat := v.t.composed.seat
	if seat < 0 || seat >= len(list) {
		return nil
	}
	return v.t.innPatron(r, page, list[seat].word.npc)
}

// patron is the selected seat's person placed on the page: its statistics
// card in the generator's font and its full figure.
func (v roomPageView) patron(r *town.RoomSpec, page *screenart.Set) ui.RoomPerson {
	p := v.selectedPatron(r, page)
	if p == nil || !p.known {
		return ui.RoomPerson{}
	}
	card := v.t.roomPersonCard(p.subject, p.figure, true)
	return placeRoomPerson(r.Seats, page.Picture, card, p.figure)
}

type roomPersonProfile struct {
	name     string
	selected int

	fullSight, withheld, noPlayer, requireArchives, hoverMask, currentItems, currentFigure, keyFigure, compose bool
}

var roomPersonProfiles = map[string]roomPersonProfile{
	"campaign": {name: "actor", withheld: true, noPlayer: true, requireArchives: true, compose: true},
	"stock":    {name: "template", selected: 1, fullSight: true, hoverMask: true, currentItems: true, keyFigure: true, compose: true},
	"live":     {selected: 1},
}

type roomPersonHeading struct {
	name, role string
	index      int
	hasIndex   bool
}

var roomPersonNames = map[string]func(*townScreen, mapload.PartyMember, int, ui.PanelSubject) roomPersonHeading{
	"actor": func(t *townScreen, m mapload.PartyMember, key int, s ui.PanelSubject) roomPersonHeading {
		h := roomPersonHeading{name: secondInnPersonName(t.in, key, m.Name)}
		if m.Membership().Own() {
			h.name = t.in.definitionName(m, int(m.Class), &s.Words, "")
		}
		if h.name == "" && s.OriginalPanel.Flags&0x11 != 0 {
			h.role = t.in.Words.PanelCaptions[mainSlotMercenary]
		}
		return h
	},
	"template": func(t *townScreen, m mapload.PartyMember, key int, s ui.PanelSubject) roomPersonHeading {
		index := int(m.Class)
		if key > 2 && !mapload.OwnHire(key) {
			template := fmt.Sprintf("NPC%02d_%d", key, t.squadLevel(key))
			if i := data.FindHumanByName(t.in.Table.Humans, template); i != data.NotFound {
				if d, err := data.NewHumanDef(template, t.in.Table.Humans.EntryParams(i)); err == nil {
					index = int(d.TypeID)
				}
			}
		}
		return roomPersonHeading{name: t.in.definitionName(m, index, &s.Words, ""), role: t.in.Words.PanelCaptions[mainSlotMercenary], index: index, hasIndex: true}
	},
}

// buildRoomPatron projects every seated member through the same subject,
// portrait and item producers; the source's profile preserves its card rules.
func (t *townScreen) buildRoomPatron(m mapload.PartyMember, key int, profile roomPersonProfile, figure *image.RGBA) *secondInnPatron {
	if profile.noPlayer {
		m.PlayerCharacter = false
	}
	p := &secondInnPatron{known: true, figure: figure}
	p.subject = partyPanelSubject(m, t.in.Table, t.in.Words)
	p.subject.Unplaced, p.subject.Selected = true, profile.selected
	if profile.withheld {
		p.subject.Char.ExperienceWithheld = true
	}
	if names := roomPersonNames[profile.name]; names != nil {
		h := names(t, m, key, p.subject)
		p.subject.Name, p.subject.Char.Name, p.subject.Role = h.name, h.name, h.role
		if h.hasIndex {
			p.subject.UnitNameIndex, p.subject.Char.UnitNameIndex = h.index, h.index
		}
	}
	if m.UnitMember() && (m.Membership().Identity == 0 || m.Membership().Own()) {
		// A creature's card, the row's own sight.
		p.subject.Char.Sight256, p.subject.Char.Band = 0, ui.CharacterBandCreature
	}
	if c := p.subject.Char; profile.fullSight && c.Mind+c.Reaction > 0 {
		if word, ok := rules.SightWordIn(int32(c.Mind), int32(c.Reaction), int32(c.Sight)); ok {
			p.subject.Char.Sight256 = word
		}
	}
	if profile.compose && (!profile.requireArchives || t.in.Archives != nil) {
		var src entrySource
		if t.in.Archives != nil {
			src = t.in.Archives.Containers
		}
		eq, id := mapload.RecordEquipment(m), uint32(0)
		if profile.currentItems || profile.currentFigure {
			eq = mapload.PartyDoll(m, t.in.Table)
		}
		if profile.keyFigure {
			id = uint32(key)
		}
		var layers []figureLayer
		if profile.currentItems || profile.currentFigure {
			layers = figureLayersFor(m.Positions, t.in.Table)
		}
		portrait := composeMemberPortraitLayered(src, t.in.Units, id, eq, layers, m, 0)
		p.figure, p.mask = portrait.Figure, portrait.SlotMask
		if profile.hoverMask && portrait.HoverSlotMask != nil {
			p.mask = portrait.HoverSlotMask
		}
	}
	if profile.currentItems {
		wornItems := mapload.MemberItemEquipment(m, t.in.Table)
		for i, item := range sim.Worn(&wornItems) {
			if item.Code != 0 {
				p.info[i] = itemInstanceInfoLines(item, t.in.Table, t.in.Words)
			}
		}
	} else {
		p.info = t.in.wornItemLines(m, nil)
	}
	if profile.currentItems || profile.currentFigure {
		p.goods = t.wornGoods(m, p.info, nil)
	}
	return p
}

func (t *townScreen) roomPersonCard(subject ui.PanelSubject, figure *image.RGBA, known bool) ui.TownCharacterView {
	if t.in.roomCardFromGenerator() {
		if a := t.in.ChargenAssets; a != nil && a.Presentation != nil {
			return a.Presentation.CardView(subject, image.Rectangle{}, image.Point{}, nil, nil)
		}
		return ui.TownCharacterView{}
	}
	panes := t.art.characterPanes()
	return ui.TownCharacterView{Subject: subject, HasSubject: known, Font: t.in.Font.Value(), CardFont: t.in.tipFont(), FigurePane: panes.Figure, StatsPane: panes.Stats, Figure: figure}
}
