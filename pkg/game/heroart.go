package game

import (
	"againrom/pkg/data"
	"againrom/pkg/formats/spr256"
	"againrom/pkg/render/terrain"
)

// LoadHeroBody resolves a live sheet and its corpse. A member supplies Mage.
// Standalone sheet probes omit it and use the sheet's usual corpse. Heroes
// sharing a live sheet can have different corpse links (HERO-APPEAR-042).
// Missing art leaves the class record's own picture in force.
func LoadHeroBody(src terrain.EntrySource, set *terrain.UnitSet, dir string, body data.HeroBody, memberMage ...bool) *terrain.UnitClass {
	if set == nil {
		return nil
	}
	key := data.HeroBodyKey(dir, body)
	base := set.Bodies[key]
	mage := body == data.BodyMage || body == data.BodyMageStaff
	if len(memberMage) != 0 && memberMage[0] != mage {
		mage = memberMage[0]
		key += "\x00" + string(data.HeroBodyName(data.BodyUnarmed, false, mage, true))
	}
	if drawn, ok := set.Bodies[key]; ok {
		return drawn
	}
	if src == nil {
		return base
	}
	sheets := sheetCache{
		src:       src,
		decoded:   make(map[string]*spr256.Sprite),
		converted: make(map[string][]*terrain.StaticFrame),
	}
	rec := base
	if rec == nil {
		id, _ := data.HeroBodyClass(body)
		rec = set.Classes[id]
		if rec == nil {
			return nil
		}
	}
	frames, boundary := rec.Frames, rec.Boundary
	if base == nil {
		path := data.HeroSheetPath(dir, body)
		frames = sheets.frames(path)
		if len(frames) == 0 {
			return nil
		}
		boundary = sheets.boundaryFrames(frames, path, data.HeroOverlayPath(dir, body))
	}
	corpse := heroDyingBody(&sheets, set, dir, mage)
	if base != nil && corpse == nil {
		return base
	}
	drawn := composeHeroBody(rec, frames, boundary, corpse)
	if rec.OwnCorpse {
		drawn.Corpse = drawn
	}

	if set.Bodies == nil {
		set.Bodies = make(map[string]*terrain.UnitClass)
	}
	set.Bodies[key] = drawn
	return drawn
}

// composeHeroBody is the one builder of a hero body's drawn class, for a
// shipped sheet and a mod's alike: rec supplies the geometry and every other
// field, frames the picture, boundary the second silhouette (nil for none) and
// corpse the fallen body (nil keeps rec's own link).
//
// A STRUCT COPY, not a wrapper. THE TIER SLICES ARE CLEARED: a tier is a
// colour table for the RECORD's own sheet, and carrying them over would
// recolour a hero's picture through a table built for a different one.
func composeHeroBody(rec *terrain.UnitClass, frames, boundary []*terrain.StaticFrame, corpse *terrain.UnitClass) *terrain.UnitClass {
	drawn := *rec
	drawn.Frames = frames
	drawn.Tiers = nil
	drawn.Boundary = boundary
	if corpse != nil {
		drawn.Corpse = corpse
	}
	return &drawn
}

// heroDyingBody is the class a fallen hero is drawn as: the forced dying body's
// composed sheet on that body's own class record (HERO-APPEAR-042,
// REG-UNITS-050: both forced bodies name themselves as their Dying class). It
// answers nil when the record or the sheet is missing, which leaves the class
// record's own corpse link in force.
func heroDyingBody(sheets *sheetCache, set *terrain.UnitSet, dir string, mage bool) *terrain.UnitClass {
	dying := data.HeroBodyName(data.BodyUnarmed, false, mage, true)
	id, _ := data.HeroBodyClass(dying)
	rec := set.Classes[id]
	if rec == nil {
		return nil
	}
	frames := sheets.frames(data.HeroSheetPath(dir, dying))
	if len(frames) == 0 {
		return nil
	}
	corpse := composeHeroBody(rec, frames, sheets.boundaryFrames(frames, data.HeroSheetPath(dir, dying), data.HeroOverlayPath(dir, dying)), nil)
	corpse.Corpse = nil
	return corpse
}
