package game

import (
	"fmt"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// campaignDifficulty accepts the old native-save zero as Normal. Every other
// value must name a level (UNIT-GATE-012); corrupt nonzero input never wraps.
func campaignDifficulty(value int64) (mapload.Difficulty, error) {
	if value == 0 {
		return mapload.DifficultyNormal, nil
	}
	if value < 1 || value > 3 {
		return 0, fmt.Errorf("invalid campaign difficulty %d (want 1..3)", value)
	}
	return mapload.Difficulty(value), nil
}

// writeDifficulty writes d to the head and, where the campaign keeps it, d
// minus one to the campaign record word (SAV-1270).
func writeDifficulty(doc *sav.DocumentData, rules *campaignService, d mapload.Difficulty) {
	doc.Head.Difficulty = uint32(d)
	if rules.recordsDifficulty {
		doc.Campaign.Scalars[1] = uint32(d) - 1
	}
}

// NewGameOpener is shared by process-start chargen and the menu's NEW GAME.
// Merely obtaining the opener never commits or resets the current campaign.
func (f *FrontEnd) NewGameOpener(n int, res ui.ChargenResult) ui.MapOpener {
	return func() (*ui.Viewer, ui.MapTick, ui.MapOrder, ui.MapCadence, ui.MapAffect, ui.MapAdvance, ui.MapAttack, ui.MapGrab, ui.MapStance, ui.MapMarch, error) {
		open, err := f.prepareNewGame(n, res)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, err
		}
		return open()
	}
}

// prepareNewGame builds against a fresh town and a draft difficulty. The old
// session survives every fallible step; openPrepared commits only on adoption.
func (f *FrontEnd) prepareNewGame(n int, res ui.ChargenResult) (ui.MapOpener, error) {
	return f.prepareNewGameWith(n, int64(res.Difficulty), f.ChargenParty(res))
}

// prepareNewGameWith is prepareNewGame over a party already built and a
// difficulty value as campaignDifficulty reads it.
func (f *FrontEnd) prepareNewGameWith(n int, level int64, party []mapload.PartyMember) (ui.MapOpener, error) {
	return f.prepareFreshGame(missionRequest{n: n, party: party, fill: f.campaignFill()}, level)
}

// prepareFreshGame opens r as the first map of a new game: a fresh town, a
// fresh random session and a draft difficulty, committed only on adoption. A
// campaign fill enters over the fresh town; a session's fill enters no town.
func (f *FrontEnd) prepareFreshGame(r missionRequest, level int64) (ui.MapOpener, error) {
	c, err := newCampaignCandidate(f.Campaign.Value(), f.Units, level)
	if err != nil {
		return nil, err
	}
	// A new game begins a fresh random session; its first mission is built
	// over it while the running game keeps its own until the commit.
	fresh := f.randomService().Fresh(clockSessionSeed())
	if r.fill.random != nil {
		// A network session starts from the host's session on both peers.
		fresh = *r.fill.random
	}
	c.randomSession, c.newGame = &fresh, true
	f.randomService().Prepare(fresh)
	defer f.randomService().Cancel()
	if err := r.fill.seatCandidate(c, &r); err != nil {
		return nil, err
	}
	r.activate, r.units, r.difficulty = &c.activate, c.units, c.difficulty
	open := f.requestOpener(r)
	c.prepared.viewer, c.prepared.tick, c.prepared.order, c.prepared.cadence,
		c.prepared.affect, c.prepared.advance, c.prepared.attack, c.prepared.grab,
		c.prepared.stance, c.prepared.march, err = open()
	if err != nil {
		return nil, err
	}
	// The mission start's reseeds counted in the prepared session.
	fresh = f.randomService().Prepared()
	preparedOpen := openPrepared(c.prepared, func() { f.installCandidate(c) })
	if p := f.newGamePassage(c, r.n); p.kind == passageMap || p.scroll {
		// A new game whose mission's row asks for a passage on the world
		// map shows the map first; the opener has no viewer until arrival.
		return func() (*ui.Viewer, ui.MapTick, ui.MapOrder, ui.MapCadence, ui.MapAffect, ui.MapAdvance, ui.MapAttack, ui.MapGrab, ui.MapStance, ui.MapMarch, error) {
			v, tick, order, cadence, affect, advance, attack, grab, stance, march, err := preparedOpen()
			if err != nil {
				return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, err
			}
			if t, ok := f.TownScreen().(*townScreen); ok {
				prepared := func() (*ui.Viewer, ui.MapTick, ui.MapOrder, ui.MapCadence, ui.MapAffect, ui.MapAdvance, ui.MapAttack, ui.MapGrab, ui.MapStance, ui.MapMarch, error) {
					return v, tick, order, cadence, affect, advance, attack, grab, stance, march, nil
				}
				if t.beginOpening(r.n, prepared) {
					return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil
				}
			}
			return v, tick, order, cadence, affect, advance, attack, grab, stance, march, nil
		}, nil
	}
	return preparedOpen, nil
}

// newGamePassage is the passage into mission n for the main party with no
// won mission and no origins; the world map must be there to show it.
func (f *FrontEnd) newGamePassage(c *restoreCandidate, n int) passage {
	a := f.worldMapAssets()
	if a == nil || a.data == nil || c == nil || c.town == nil {
		return passage{}
	}
	b := worldMapEntryBuilder{assets: a, in: &f.InstallResources}
	point := func(p partyPlace) bool { return b.placePoint(p).Enabled }
	k := campaignHero(c.guest, c.carried)
	return passageOf(tableMissions(f.Table).ForHero(k), f.Campaign.Value().forHero(k), c.town.Done, 0, n, point, c.town.locations)
}
