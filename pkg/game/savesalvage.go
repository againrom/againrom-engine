package game

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// saveSalvage lets a SAVE go on past a step that fails. SAVE is never refused
// for what the game holds (owner): the strict export runs first, and only after
// it failed is a snapshot exported with a salvage, which notes what each failed
// step leaves out. A nil salvage refuses every error.
type saveSalvage struct{ lost []string }

func (v *saveSalvage) refuses(err error) bool {
	if err == nil {
		return false
	}
	if v == nil {
		return true
	}
	v.lost = append(v.lost, err.Error())
	return false
}

// saveLeaves reports an error of a part a SAVE goes on without, and logs it.
func saveLeaves(what string, err error) bool {
	if err != nil {
		fmt.Fprintf(os.Stderr, "againrom: save: %s left out: %v\n", what, err)
	}
	return err != nil
}

var errTownHoldsMission = errors.New("a town holds the state of a mission")

// strictSalvageTime is how long a SAVE looks for the one part of the World that
// stops its strict export before it goes on without the steps that fail.
const strictSalvageTime = 4 * time.Second

// playerMissionSave encodes the label and writes the captured save point, a
// mission's or a town's. The strict export is the file of every state the game
// knows. Where it fails, the file is built with the least left out: without what
// stands beside the World, then without one part of the World or the town, then
// without the steps that fail, where the file must open. Only the label and a
// closed save point answer an error.
func (f *FrontEnd) playerMissionSave(s Snapshot, label string) (raw []byte, notice string, err error) {
	encoded, err := encodeSaveLabel(label, f.textSelector())
	if err != nil {
		return nil, "", err
	}
	if err := f.admitSave(s); err != nil {
		return nil, "", err
	}
	if s.Mission == 0 && (len(s.World) != 0 || s.Residue.hasMissionState()) {
		saveLeaves("the state of a mission", errTownHoldsMission)
		s.World, s.Residue = nil, SnapshotResidue{}
	}
	try := func(s Snapshot, v *saveSalvage) (err error) {
		defer saveStopped(&err)
		s.salvage = v
		raw, err = f.ExportCurrentSave(s, encoded)
		return err
	}
	if !saveLeaves("a part of the game", try(s, nil)) {
		return raw, "", nil
	}
	plain := plainSnapshot(s)
	strict := func(s Snapshot) error { return try(s, nil) }
	// A step that failed part way can leave a file no LOAD reads, so the file
	// is read back.
	v := &saveSalvage{}
	passing := func(s Snapshot) error {
		v = &saveSalvage{}
		if err := try(s, v); err != nil {
			return err
		}
		return f.savedFileOpens(raw)
	}
	for _, rung := range []func() error{
		func() error { return exportWithoutExtras(s, plain, strict) },
		func() error { return exportWorldWithout(s, time.Now().Add(strictSalvageTime), strict) },
		func() error { return exportWorldWithout(plain, time.Now().Add(strictSalvageTime), strict) },
		func() error { return passing(s) },
		func() error { return passing(plain) },
		func() error { return exportWorldWithout(plain, time.Time{}, passing) },
	} {
		if err = rung(); !saveLeaves("more", err) {
			logSaveLosses(v.lost)
			return raw, "", nil
		}
	}
	return nil, "", err
}

// saveStopped makes a panic of a step of SAVE its error.
func saveStopped(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("save stopped: %v", r)
	}
}

// savedFileOpens reads raw as a LOAD does, up to the game it would begin.
func (f *FrontEnd) savedFileOpens(raw []byte) (err error) {
	defer saveStopped(&err)
	return readSave(raw, func(from sav.LoadSource) error {
		_, err := f.sourceOf(from)
		return err
	})
}

// exportWithoutExtras is export over s without the one thing beside the World,
// the party and the campaign that stops it, else over plain, which has none.
func exportWithoutExtras(s, plain Snapshot, export func(Snapshot) error) error {
	if err := export(plain); err != nil {
		return err
	}
	for _, extra := range snapshotExtras {
		one := s
		extra.drop(&one)
		if export(one) == nil {
			logSaveLosses([]string{extra.name + " left out"})
			return nil
		}
	}
	logSaveLosses([]string{"all beside the World, the party and the campaign left out"})
	return export(plain)
}

// exportWorldWithout is export over s with the least part of its World left out
// that lets it write. A zero until sets no end to the search.
func exportWorldWithout(s Snapshot, until time.Time, export func(Snapshot) error) error {
	if s.Mission == 0 {
		return exportTownWithout(s, export)
	}
	var w sim.World
	if err := w.UnmarshalBinary(s.World); err != nil {
		return err
	}
	_, left, err := w.SaveForm(func(raw []byte) error {
		if !until.IsZero() && time.Now().After(until) {
			return sim.ErrSaveSearchEnded
		}
		s.World = raw
		return export(s)
	})
	logSaveLosses(left)
	return err
}

func logSaveLosses(left []string) {
	for _, what := range left {
		fmt.Fprintln(os.Stderr, "againrom: save:", what)
	}
}

// exportTownWithout is export over the town s with its party in order, else
// without the one thing of a member, or the one member after the hero, that
// stops it.
func exportTownWithout(s Snapshot, export func(Snapshot) error) error {
	s.Party = townPartyInOrder(s.Party)
	if export(s) == nil {
		logSaveLosses([]string{"the party of the town put in order"})
		return nil
	}
	party := s.Party
	for i := range party {
		for k := range party[i].CarriedItems {
			s.Party = slices.Clone(party)
			s.Party[i].CarriedItems = slices.Delete(slices.Clone(party[i].CarriedItems), k, k+1)
			if export(s) == nil {
				logSaveLosses([]string{fmt.Sprintf("a thing of member %d left out", i)})
				return nil
			}
		}
	}
	for i := len(party) - 1; i > 0; i-- {
		s.Party = slices.Delete(slices.Clone(party), i, i+1)
		if export(s) == nil {
			logSaveLosses([]string{fmt.Sprintf("member %d left out", i)})
			return nil
		}
	}
	return fmt.Errorf("no single thing of the town stops it")
}

// settledShortcuts is slots without a key that no save holds.
func settledShortcuts(slots ui.ShortcutSlots) ui.ShortcutSlots {
	var out ui.ShortcutSlots
	for i, k := range slots {
		if out[i] = k; saveLeaves("a shortcut", validateQuickSpells(out)) {
			out[i] = ui.Shortcut{}
		}
	}
	return out
}

// settledParty is party, each member as a LOAD takes one: a member of no hire
// keeps no mark of a hire, and a Book of no known state is read as he holds it.
func settledParty(party []mapload.PartyMember) []mapload.PartyMember {
	out := party
	for i, m := range party {
		unknown, hire := m.Book.State > sim.BookNativeAbsent, m.ValidMembership()
		if !unknown && hire {
			continue
		}
		if unknown {
			m.Book.State = sim.BookPresent
		}
		if !hire {
			m.CampaignHire, m.CampaignUnit = 0, false
		}
		if &out[0] == &party[0] {
			out = slices.Clone(party)
		}
		out[i] = m
		saveLeaves(fmt.Sprintf("the hire or the book of member %d", i), fmt.Errorf("no LOAD takes it"))
	}
	return out
}

// townPartyInOrder is party with one starting hero, who is no hire.
func townPartyInOrder(party []mapload.PartyMember) []mapload.PartyMember {
	party = slices.Clone(party)
	hero := max(slices.IndexFunc(party, func(m mapload.PartyMember) bool { return m.StartingHero }), 0)
	for i := range party {
		if m := &party[i]; i != hero {
			m.StartingHero = false
		} else {
			m.StartingHero, m.Temporary = true, false
			m.MercenaryType, m.CampaignHire, m.CompanionNPC, m.CampaignUnit = 0, 0, 0, false
		}
	}
	return party
}

// savedDocumentOf is the loaded document of ms with the World of this tick, as
// much of it as projects, and nil where none does. The mission's file is built
// from the World, and this document gives it only what no World holds.
func savedDocumentOf(ms *Mission) *SnapshotSAVDocument {
	project := func(ms *Mission) (state *SnapshotSAVDocument, err error) {
		defer saveStopped(&err)
		return snapshotSavedDocument(ms)
	}
	state, err := project(ms)
	if err == nil {
		return state
	}
	saveLeaves("a part of the loaded document", err)
	part := *ms
	part.salvage = &saveSalvage{}
	state, err = project(&part)
	logSaveLosses(part.salvage.lost)
	if saveLeaves("the loaded document", err) {
		return nil
	}
	return state
}

// snapshotExtras are what a loaded file and the screen left beside the game,
// what is missed least first.
var snapshotExtras = []struct {
	name string
	drop func(*Snapshot)
}{
	{"the pictures under way", func(s *Snapshot) {
		r := s.Residue
		s.Residue = SnapshotResidue{MissionLost: r.MissionLost, DepartedCharacters: r.DepartedCharacters, Commanded: r.Commanded, GroupTag: r.GroupTag,
			FogCols: r.FogCols, FogRows: r.FogRows, FogExplored: r.FogExplored, FogVisible: r.FogVisible}
	}},
	{"the state of the screen", func(s *Snapshot) { s.ApplicationState = nil }},
	{"the last victims", func(s *Snapshot) { s.struck = nil }},
	{"the options of the town", func(s *Snapshot) { s.townOptions = nil }},
	{"the groups of the town", func(s *Snapshot) { s.cityGroups, s.cityGroupsLoaded = nil, false }},
	{"the objects of the town", func(s *Snapshot) { s.CityObjects = nil }},
	{"the loaded town", func(s *Snapshot) { s.OriginalCity = nil }},
	{"the loaded document", func(s *Snapshot) { s.SavedDocument = nil }},
	{"what the town knows", func(s *Snapshot) { s.knowledge = nil }},
	{"the names of the mods", func(s *Snapshot) { s.modNames = nil }},
	{"the spells of an absent mod", func(s *Snapshot) { s.heldSpells = nil }},
}

// plainSnapshot is s without its extras: the file is then built from the World,
// the party and the campaign.
func plainSnapshot(s Snapshot) Snapshot {
	for _, extra := range snapshotExtras {
		extra.drop(&s)
	}
	return s
}

// settle brings s to what a LOAD reads: the one part that no LOAD takes is put
// in order, else every one of them. A fault of none of them stays.
func (s *currentSessionData) settle() {
	fault := validateCurrentSession(s)
	if fault == nil {
		return
	}
	numbers := func(all []int) []int {
		all = slices.DeleteFunc(slices.Clone(all), func(n int) bool { return n <= 0 })
		slices.Sort(all)
		return slices.Compact(all)
	}
	all := *s
	for _, part := range []struct {
		name string
		cure func(*currentSessionData)
	}{
		{"the view", func(s *currentSessionData) { s.View = nil }},
		{"the ages of the side missions", func(s *currentSessionData) { s.SideAges = nil }},
		{"the shortcuts", func(s *currentSessionData) { s.QuickSpells, s.ShortcutLayout = nil, 0 }},
		{"the order of the offers", func(s *currentSessionData) { s.OfferLabels = nil }},
		{"the difficulty of the town", func(s *currentSessionData) { s.Difficulty = nil }},
		{"the mission of the documents", func(s *currentSessionData) { s.DocumentMission = nil }},
		{"the result of the campaign", func(s *currentSessionData) {
			if s.Fame != nil {
				s.Fame = &currentFamePolicy{Known: s.Fame.Known}
			}
		}},
		{"an offer taken", func(s *currentSessionData) {
			var taken []SnapshotOffer
			for _, r := range s.Taken {
				one := currentSessionData{Game: s.Game, Second: s.Second, Taken: append(taken, r)}
				if validateCurrentSession(&one) == nil {
					taken = one.Taken
				}
			}
			s.Taken = taken
		}},
		{"the missions won", func(s *currentSessionData) { s.Won = numbers(s.Won) }},
		{"the companions given", func(s *currentSessionData) { s.ConsumedHeroGrants = numbers(s.ConsumedHeroGrants) }},
		{"the gold past the purse", func(s *currentSessionData) { s.WideGold, s.MissionGold = nil, nil }},
	} {
		one := *s
		if part.cure(&one); validateCurrentSession(&one) == nil {
			saveLeaves(part.name, fault)
			*s = one
			return
		}
		part.cure(&all)
	}
	if validateCurrentSession(&all) == nil {
		saveLeaves("what no LOAD reads of the campaign", fault)
		*s = all
	}
}

// settled is c as the decoder of a save reads it: a place named twice is named
// once, the current place is among them and is the running mission, and a kept
// part no LOAD reads is left out.
func (c *currentSecondCampaign) settled(mission int) *currentSecondCampaign {
	if c == nil {
		return nil
	}
	first := c.validate()
	if at := (currentSecondLocation{placeMission, mission}); mission != 0 && c.Current != at {
		moved := *c
		moved.Current, c = at, &moved
		first = fmt.Errorf("the campaign does not stand in mission %d", mission)
	}
	if first == nil {
		return c
	}
	n := *c
	for _, cure := range []struct {
		what string
		cure func()
	}{
		{"a place", func() {
			seen := map[currentSecondLocation]bool{}
			n.Available = nil
			for _, l := range append(slices.Clone(c.Available), c.Current) {
				if (l.Kind == 1 && secondSaveMission(l.ID) || l.town()) && !seen[l] && len(n.Available) < maxSecondAvailable && !offCatalogTown(l) {
					n.Available, seen[l] = append(n.Available, l), true
				}
			}
		}},
		{"the town of entry", func() { n.EntryTown = nil }},
		{"the room", func() {
			if room := secondTownSquare; n.Current.Kind == placeTown {
				n.Room = &room
			} else {
				n.Room = nil
			}
		}},
		{"the client cells", func() {
			if n.Kept != nil {
				k := *n.Kept
				k.Cells = nil
				n.Kept = &k
			}
		}},
		{"the kept records", func() { n.Kept = nil }},
		{"the shop's table", func() { n.Shop = nil }},
		{"the bag of the town", func() { n.Party = nil }},
	} {
		if cure.cure(); n.validate() == nil {
			saveLeaves(cure.what, first)
			return &n
		}
	}
	return c
}
