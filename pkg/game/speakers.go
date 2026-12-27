package game

import (
	"image"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

type speakerResolver struct {
	src           entrySource
	units         *terrain.UnitSet
	npcFaces      map[int32]data.NPCFace
	portraits     map[string]*image.RGBA
	figurePics    map[figureCacheKey]*image.RGBA
	playerFigure  *image.RGBA
	playerFigures map[int]*image.RGBA
	figure        *figureID
	equipment     data.Equipment
	layers        []figureLayer
	// table gives a campaign actor's added places their pictures.
	table          *mapload.Table
	campaignActors map[int]mapload.PartyMember

	// cast is the live half of speaker resolution (speakeractors.go): who is
	// standing on this map, and what the world says each of them is wearing.
	cast speakerCast
}

// speakerFigure is the composed-figure cache SpeakerFace shares with the
// info column, keyed the same way (figures.go): the figure AND the worn set
// together, so two speakers of one figure wearing different things are two
// pictures and one speaker who re-equips is a third.
//
// THE WORN SET IS A PARAMETER. `DLG-FIGURE-020` reads the dialogue site as calling the
// world figure compositor on the SPEAKER'S OWN DRAWABLE, so the equipment is
// the speaker's, not the record's, and `DLG-FIGURE-021` establishes that no
// layer is dropped because the picture is going to a dialogue.
func (r *speakerResolver) speakerFigure(fig figureID, eq data.Equipment, layers ...figureLayer) *image.RGBA {
	key := figureKey(fig, eq, layers)
	if pic, tried := r.figurePics[key]; tried {
		return pic
	}
	pic, _ := composeUnitFigure(r.src, key.eq, fig, layers...)
	if r.figurePics == nil {
		r.figurePics = make(map[figureCacheKey]*image.RGBA)
	}
	r.figurePics[key] = pic
	return pic
}

// SpeakerFace is the FaceSource this driver is for its own mission: the
// speaker's picture and the window the pane cuts out of it.
//
// IT REACHES THE SAME TWO COMPOSERS THE INFO COLUMN DOES — classPortrait for a
// creature and composeUnitFigure for a person — through the same two caches, so
// a speaker's face and the picture shown when the player clicks that same kind
// of unit are one picture by construction rather than two addresses that agree.
//
// THE TIER DIGIT IS THE RECORD'S OWN `Face`, not the placement's tier and not a
// hardcoded 1. `REG-NPC-088` reads `Picture` into the synthesised actor's typeID
// and `Face` into its face byte, and the formatter appends that byte as the
// digit — so the four goblin records that differ only in `Face` name the four
// goblin pictures.
//
// THE WINDOW IS PASSED THROUGH AND NOT APPLIED. `REG-NPC-089` states it as an
// origin in the picture's own pixels; the extent, 72x96 with the record's second
// portrait word and 72x92 without it, is the PANE's, so the rectangle
// is built by the tier that owns the pane
// (ui.NoticeFaceWindow) and this function carries only what the registry said.
// A record stating no origin hands over the zero rectangle, which is that tier's
// own "use the engine's default".
//
// liveFigure is the first arm of SpeakerFace: which live actor this record
// is about, and what that actor is wearing.
//
// THE TWO ARMS ARE `DLG-SPEAKER-022`'s OWN. A live actor matching the section's
// predicate is drawn as himself — his figure directory, his sheet and the worn
// set the world holds for him at this moment, so equipping him changes what his
// dialogue figure wears. Otherwise the speaker is synthesised, and the record's
// own `Flags` and `Face` supply the figure.
//
// A SYNTHESISED SPEAKER IS BARE. `DLG-SPEAKER-022` reads the synthesiser's
// constructor clearing all twelve equipment slots and nothing on that path
// writing one. That is also the only coherent answer for town speakers: they
// are portraits in a conversation, not party heroes whose Humans-row starting
// equipment should be materialised onto the picture.
//
// NO LAYER IS DROPPED FOR BEING IN A DIALOGUE (`DLG-FIGURE-021`): the head slot
// is composed whenever the resolved worn set fills it, on both arms.
func (r *speakerResolver) liveFigure(npc int32, rec data.NPCFace) (*image.RGBA, bool) {
	if a, ok := r.cast.resolveNPC(npc, rec); ok {
		if a.creature || crewRecord(rec) {
			var pic *image.RGBA
			if r.cast.picture != nil {
				pic = r.cast.picture(a.id)
			}
			return pic, pic != nil
		}
		var eq data.Equipment
		if r.cast.worn != nil {
			eq = r.cast.worn(a.id)
		}
		return r.speakerFigure(r.cast.drawnAs(a.id, a.figure()), eq, r.cast.layersOf(a.id)...), true
	}
	return nil, false
}

// figure is the figure a speaker candidate is drawn in: his own, with the
// hero backdrop for a hero and the horse his class rides otherwise.
func (a speakerActor) figure() figureID {
	fig := a.fig
	fig.Hero = a.hero
	fig.Horse = !a.hero && data.FigureHasHorse(a.typeID)
	return fig
}

// boundFace is the face of a record bound to a unit, and the window the pane
// cuts it with: the unit itself on its own map, alive as the world holds it
// or, dead or gone, in its placement's figure with nothing worn; a creature in
// its class picture. The record's own picture stands only where no picture of
// the unit is composed; without one the pane is empty. The speaker search is
// never run for the record.
func (r *speakerResolver) boundFace(rec data.NPCFace) (*image.RGBA, image.Rectangle) {
	if p, eq, ok := r.cast.unit(rec.Unit); ok {
		var pic *image.RGBA
		switch {
		case p.person:
			var layers []figureLayer
			if p.alive {
				layers = r.cast.layersOf(p.id)
			}
			pic = r.speakerFigure(p.fig, eq, layers...)
		case r.units != nil:
			pic = classPortrait(r.src, r.units.Classes[p.class], p.tier, r.portraits)
		}
		if pic != nil {
			return pic, image.Rectangle{}
		}
	}
	if rec.Picture == nil {
		return nil, image.Rectangle{}
	}
	return rec.Picture, ui.NoticeFaceWindow(rec.WindowX, rec.WindowY)
}

// crewRecord is a siege engine's record (withCrewClasses).
func crewRecord(rec data.NPCFace) bool {
	return rec.Kind == data.NPCNoPicture && rec.HasClass && rec.Tokens.Has(data.NPCTokenPlatoon)
}

// NOT FINDING ONE IS NOT AN ERROR, which is what the seam's own doc has always
// said: a speaker number naming no record, a record whose class this bundle does
// not hold, a picture the install does not carry and a mission with no party
// subject to be `Me` all answer false, and the window draws its pane empty.
func (r *speakerResolver) SpeakerFace(speaker int) (*image.RGBA, image.Rectangle, bool) {
	if p, known := r.campaignActors[speaker]; known {
		pic := composeMemberPortrait(r.src, r.units, 0, mapload.EquipmentFromParty(p), p, figureLayersFor(p.Positions, r.table)...).Figure
		return pic, image.Rectangle{}, pic != nil
	}
	rec, ok := r.npcFaces[int32(speaker)]
	if !ok && r.figure == nil {
		return nil, image.Rectangle{}, false
	}
	if ok && rec.Unit.Bound() {
		pic, win := r.boundFace(rec)
		return pic, win, pic != nil
	}
	// THE LIVE SEARCH PRECEDES THE PICTURE KIND. The registry's Portrait,
	// Figure and no-picture arms describe what to synthesise only after the
	// client actor walk found nobody. Running the switch first made a carried
	// Brian synthetic and made npc23/Naira reuse the current inventory subject.
	pic, live := r.liveFigure(int32(speaker), rec)
	if r.figure != nil {
		pic, live = r.speakerFigure(*r.figure, r.equipment, r.layers...), true
	}
	// The record's window frames the engine's own picture and no other.
	if !live && ok && crewRecord(rec) {
		pic = infoPortrait(r.src, r.units, rec.Class, 1, r.portraits)
	} else if !live {
		switch rec.Kind {
		case data.NPCModPicture:
			pic = rec.Picture
		case data.NPCPortrait:
			if r.units != nil {
				pic = classPortrait(r.src, r.units.Classes[rec.Class], rec.Face, r.portraits)
			}
		case data.NPCFigure:
			// PARTY-ADDHERO-017
			if own := r.playerFigures[speaker]; own != nil {
				pic = own
				break
			}
			// THE HERO TOKEN IS THE DRAWABLE'S HERO BIT (`TAVERN-TALKSTATS-017`),
			// and the compositor draws the warrior backdrop behind a drawable that
			// has it and no mage bit (`HERO-FIGURE-144`): a Hero record nobody
			// answers for stands on that backdrop and is still bare.
			hero := rec.Tokens.Has(data.NPCTokenHero)
			pic = r.speakerFigure(figureID{Dir: rec.Dir, Face: rec.Face, Hero: hero}, rec.Worn)
		default:
			if own := r.playerFigures[speaker]; own != nil {
				pic = own
				break
			}
			if r.cast.hero.Absent && rec.Tokens.Has(data.NPCTokenMe) {
				dir, face := memberFigure(mapload.PartyMember{FigureDir: string(r.cast.hero.Dir), FigureFace: r.cast.hero.Face})
				pic = r.speakerFigure(figureID{Dir: dir, Face: face, Hero: rec.Tokens.Has(data.NPCTokenHero)}, data.Equipment{})
				break
			}
			if rec.Archetype {
				if dir, face, hero, ok := rec.SynthesisedFigure(r.cast.playerDir, r.cast.hasPlayer); ok {
					pic = r.speakerFigure(figureID{Dir: dir, Face: face, Hero: hero}, data.Equipment{})
				}
				break
			}
			// THE PLAYER'S OWN CHARACTER, and the picture is the one already
			// composed for the inventory window — worn layers and all, so the hero
			// speaks wearing what he is wearing.
			pic = r.playerFigures[speaker]
			if pic == nil {
				pic = r.playerFigure
			}
		}
	}
	var win image.Rectangle
	if rec.HasWindow {
		win = ui.NoticeFaceWindow(rec.WindowX, rec.WindowY)
	}
	// A creature is cut by its own class's window, not the record's; an engine
	// of the crew keeps the record's.
	if !crewRecord(rec) && live && r.figure == nil {
		if a, ok := r.cast.resolveNPC(int32(speaker), rec); ok && a.creature {
			win = a.window
		}
	}
	return pic, win, pic != nil
}

func (mw *mapWorld) SpeakerFace(speaker int) (*image.RGBA, image.Rectangle, bool) {
	var party []mapload.PartyMember
	var hero missionHero
	if mw.mission != nil {
		party, hero = mw.mission.party, mw.mission.hero
	}
	r := speakerResolver{
		src: mw.archive(), units: mw.units, npcFaces: mw.npcFaces,
		portraits: mw.portraits, figurePics: mw.figurePics,
		// THE CAST IS BUILT PER CALL AND THE CANDIDATE LIST IS NOT. The list
		// is resolved once when the map opens; the three
		// function values below close over this driver so the worn set and the
		// liveness answer come from the world as it stands NOW, which is
		// `DLG-SPEAKER-022`'s own "those slots change only by a re-send".
		cast: newSpeakerCast(party, &speakerWorld{
			actors: mw.speakerActors,
			alive:  mw.entityAlive,
			key:    mw.speakerKey,
			place:  mw.entryPlaces(),
			named:  mw.messageNames,
			worn:   mw.equipmentOf,
			layers: mw.wornLayers,
			drawn:  mw.drawnFigure,
			hero:   hero,
			units:  mw.speakerUnits,
			picture: func(id sim.EntityID) *image.RGBA {
				return mw.inspectionUnitPicture(uint32(id))
			},
		}),
	}
	if mw.invSubjectSet {
		// A doll given in the tick that opens the talk is composed first.
		if mw.missionDoll(sim.EntityID(mw.invSubject.ID)) != mw.invParty.doll {
			mw.refreshEquipment()
		}
		r.playerFigure = mw.invSubject.Figure
	} else if mw.mission != nil {
		// No pack is shown: the player's own character still speaks.
		if i, ok := startingHeroIndex(party); ok && i < len(mw.mission.ids) {
			r.playerFigure = mw.unitFigure(mw.mission.ids[i])
		}
	}
	return r.SpeakerFace(speaker)
}

// entityAlive is the cast's state gate over this driver's own world: a living
// unit and a body that has only fallen answer (corpse stage 0 or 1,
// DLG-PARTY-087); a body past that and an id the world no longer holds do not.
func (mw *mapWorld) entityAlive(id sim.EntityID) bool {
	e, ok := mw.world.Entity(id)
	return ok && (e.Alive() || e.Decay <= sim.DecayFallen && !e.CorpseRemoved())
}

// playerFigureDir is the player's own figure directory, for the `MySex` and
// `MyClass` terms — the party member the start marked as the player's
// character, or no answer at all for a driver with no party.
//
// IT READS THE MEMBER AND NOT THE COMPOSED SUBJECT. The inventory subject is
// whatever the player last clicked; the terms compare against the player's OWN
// drawable (`DLG-SPEAKER-023`'s `[this+0x3f54]`), which is his character
// however the window is pointed.
func (mw *mapWorld) playerFigureDir() (data.FigureDir, bool) {
	if mw.mission == nil {
		return "", false
	}
	if mw.mission.hero.Absent {
		return mw.mission.hero.Dir, true
	}
	return playerDirection(mw.mission.party)
}
