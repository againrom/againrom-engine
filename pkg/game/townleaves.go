package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/random"
	"againrom/pkg/sim"
)

// A town file of the second game states the game in the records of the
// original. What they hold no place for is in the file's own leaves: the
// random session, the mod mark, and these rows in the actions leaf. SAVE
// loads the file it writes and adds a row only where that gives another value.

// currentTownRows are a town file's rows beside its records. An absent row is
// the value the records give.
type currentTownRows struct {
	// Session has no Game and no Second: the envelope and the campaign tail
	// state them.
	Session *currentSessionData   `json:",omitempty"`
	Bag     *[]currentPartyMember `json:",omitempty"`
	Won     *[]int                `json:",omitempty"`
	Place   *currentTownPlace     `json:",omitempty"`
	Room    *secondTownRoom       `json:",omitempty"`
	Shop    *currentSecondShop    `json:",omitempty"`
	Tail    *secondTailKept       `json:",omitempty"`
	// Diary is the kinds whose kill grade is not their whole Diary entry.
	Diary []sim.SavedDiaryEntry `json:",omitempty"`
	Kept  []currentTownKept     `json:",omitempty"`
	// Empty is the packs whose empty places the records hold elsewhere.
	Empty []currentTownEmpty `json:",omitempty"`
	// Loose is a town that held no list of its objects. The rows name them for
	// a LOAD without a mod whose item one of them is, which takes it away.
	Loose bool `json:",omitempty"`
	// Bank and EntryTown stand in a mission's file alone. Its tail holds the
	// bank of the running mission and no town: the cells of the campaign's own
	// bank that differ, and the town the mission was entered from.
	Bank      []currentBankCell      `json:",omitempty"`
	EntryTown *currentSecondLocation `json:",omitempty"`
	// ModTown is the campaign's own: which mod's town Place or EntryTown names.
	// The tail has its stand-in.
	ModTown *currentModTown `json:",omitempty"`
}

type currentBankCell struct {
	Cell  uint16
	Value int32
}

// currentTownPlace is where the party stands and what it can reach: the tail
// is read through the catalogue, which holds no place a mod adds.
type currentTownPlace struct {
	Current   currentSecondLocation
	Available []currentSecondLocation
}

type currentTownKept struct {
	Member int
	Actor  *mapload.KeptActor
}

// currentTownEmpty is the empty places of a member's pack, in their order.
type currentTownEmpty struct {
	Member int
	Places []int
}

// bankWins are the missions the bank records as won.
func bankWins(bank *[1024]int32) []int {
	var out []int
	for n := range 128 {
		if secondMissionWon(bank, n) {
			out = append(out, n)
		}
	}
	return out
}

// session is the session of a town file whose tail states file.
func (t *currentTownRows) session(file *currentSessionData, game base.Game) (*currentSessionData, error) {
	var out currentSessionData
	if t.Session != nil {
		out = *t.Session
	}
	second := *file.Second
	for _, b := range t.Bank {
		if int(b.Cell) >= len(second.Bank) {
			return nil, fmt.Errorf("the bank has no cell %d", b.Cell)
		}
		second.Bank[b.Cell] = b.Value
	}
	if t.EntryTown != nil {
		second.EntryTown = t.EntryTown
	}
	second.ModTown = t.ModTown
	if t.Place != nil {
		second.Current, second.Available = t.Place.Current, t.Place.Available
	}
	if t.Room != nil {
		second.Room = t.Room
	}
	if t.Shop != nil {
		second.Shop = t.Shop
	}
	if t.Tail != nil {
		second.Party, second.Kept = indexedBag(&second), t.Tail
	}
	if t.Bag != nil {
		second.Party = *t.Bag
	}
	if out.Won = bankWins(&second.Bank); t.Won != nil {
		out.Won = *t.Won
	}
	out.Game, out.Second = game, &second
	return &out, validateCurrentSession(&out)
}

// indexedBag is the bag of a file's session with the insert index its tail
// keeps (secondCampaign.takeKeptIndex), for a session with another tail.
func indexedBag(file *currentSecondCampaign) []currentPartyMember {
	at := slices.IndexFunc(file.keptRecords().bags(), func(b secondKeptBag) bool { return b.Member == 0 })
	if at < 0 || file.Kept.Records.Bags[at].Index == sim.SecondNewPackIndex {
		return file.Party
	}
	hero := secondHero()
	if len(file.Party) != 0 {
		hero = file.Party[0].restore()
	}
	hero.PackIndex = sim.PackIndexOf(file.Kept.Records.Bags[at].Index)
	return []currentPartyMember{captureCurrentParty(0, hero)}
}

func (k *secondKeptRecords) bags() []secondKeptBag {
	if k == nil {
		return nil
	}
	return k.Bags
}

// diary is the Player's Diary the records give with the entries of t.
func (t *currentTownRows) diary(records []sim.SavedDiary, table *mapload.Table) []sim.SavedDiary {
	if t == nil || len(t.Diary) == 0 || table == nil || table.Units == nil {
		return records
	}
	d := sim.SavedDiary{Owner: sim.SavedDiaryOwner{Player: true}, Length: table.Units.Len()}
	if len(records) != 0 {
		d = records[0]
	}
	entries := slices.Clone(d.Entries)
	for _, e := range t.Diary {
		if e.Index <= 0 || e.Index >= d.Length {
			continue
		}
		at, found := slices.BinarySearchFunc(entries, e.Index, func(x sim.SavedDiaryEntry, index int) int { return x.Index - index })
		if found {
			entries[at] = e
		} else {
			entries = slices.Insert(entries, at, e)
		}
	}
	d.Entries = entries
	return []sim.SavedDiary{d}
}

// keepActors gives the members the state the town file's rows keep of them.
func (t *currentTownRows) keepActors(party []mapload.PartyMember) {
	for _, row := range t.Kept {
		if row.Member >= 0 && row.Member < len(party) {
			kept := row.Actor.Clone()
			if old := party[row.Member].Kept; old != nil && kept != nil {
				kept.DefenceLost = old.DefenceLost
			}
			party[row.Member].Kept = kept
		}
	}
}

// townFileState is what the leaves of a town file state over the session of
// its tail, file. The error is of leaves that do not fit the records.
func townFileState(saved []byte, file *currentSessionData, game base.Game) (*sav.DocumentData, *currentActionData, *currentSessionData, *random.Session, error) {
	doc, err := sav.DecodeDocumentData(saved)
	if err != nil || doc.World != nil || file == nil {
		return nil, nil, nil, nil, nil
	}
	var recorded *random.Session
	if r, ok, err := recordedSession(doc.State); err == nil && ok {
		recorded = &r
	}
	a, err := readCurrentActions(&doc)
	if err != nil || a == nil || a.Town == nil {
		return nil, nil, nil, recorded, nil
	}
	session, err := a.Town.session(file, game)
	if err == nil {
		err = takeTownBag(&doc, a)
	}
	if err != nil {
		return nil, nil, nil, recorded, err
	}
	return &doc, a, session, recorded, nil
}

// takeTownBag leaves in each member's record the pack that is his own: the
// hero's record holds the campaign's bag behind it, whose items no row owns.
func takeTownBag(doc *sav.DocumentData, a *currentActionData) error {
	owned := make(map[archiveIndex]int, len(a.Ownership))
	for i := range a.Ownership {
		row := &a.Ownership[i]
		owned[row.Object] = i + 1
		if err := captureCurrentItemAbsence(doc, row); err != nil {
			return err
		}
	}
	for _, b := range a.Bindings {
		if b.Object == 0 || int(b.Object) > len(doc.Objects) {
			continue
		}
		r := &doc.Objects[b.Object-1]
		refs, _ := savedObjectRefs(r, "Inventory")
		own := slices.DeleteFunc(slices.Clone(refs), func(ref archiveIndex) bool { return ref != 0 && owned[ref] == 0 })
		if len(refs) == 0 {
			continue
		}
		own = a.Town.packOrder(int(b.ID), own, owned)
		r.RefSlots, r.Counts = slices.Clone(r.RefSlots), slices.Clone(r.Counts)
		mustSetRefs(r, "Inventory", own)
		mustSetCount(r, "Inventory", uint32(len(own)))
	}
	return nil
}

// packOrder is own, the references of a member's pack in his record, in the
// order he carried them: the items by their rows, owned, and each empty place,
// a null reference (R2-ENGINE-207), where the record holds it. A SAVE moves an
// item that no shop buys behind the bag and leaves the empty places
// (secondUnsaleableLast); a row of t then names them.
func (t *currentTownRows) packOrder(member int, own []archiveIndex, owned map[archiveIndex]int) []archiveIndex {
	empty := emptyPlaces(own, func(ref archiveIndex) bool { return ref == 0 })
	for _, row := range t.Empty {
		if row.Member == member && len(row.Places) == len(empty) && row.fits(len(own)) {
			empty = row.Places
		}
	}
	items := slices.DeleteFunc(slices.Clone(own), func(ref archiveIndex) bool { return ref == 0 })
	slices.SortStableFunc(items, func(x, y archiveIndex) int { return owned[x] - owned[y] })
	out := make([]archiveIndex, len(own))
	for i := range out {
		if len(empty) != 0 && empty[0] == i {
			empty = empty[1:]
			continue
		}
		out[i], items = items[0], items[1:]
	}
	return out
}

// fits reports that the places rise and lie in a pack of n.
func (e currentTownEmpty) fits(n int) bool {
	last := -1
	for _, at := range e.Places {
		if at <= last || at >= n {
			return false
		}
		last = at
	}
	return true
}

func emptyPlaces[T any](pack []T, empty func(T) bool) []int {
	var out []int
	for i, v := range pack {
		if empty(v) {
			out = append(out, i)
		}
	}
	return out
}

// memberEmptyPlaces is the empty places of the pack a town SAVE writes for p.
func memberEmptyPlaces(p mapload.PartyMember, table *mapload.Table) []int {
	return emptyPlaces(cityMemberStacks(p, table), func(s sim.ItemStack) bool { return s.Code == 0 })
}

// townFile is a town file on the way to its leaves: SAVE writes it once for
// each of townLeafSteps, which loads it as written and adds the rows it needs.
type townFile struct {
	file    sav.DocumentData
	s       Snapshot
	held    *currentActionData
	actions currentActionData
	moved   func(archiveIndex) (archiveIndex, error)
	// coded: the mod mark names an item of the town.
	coded bool
}

var townLeafSteps = []func(*townFile, *FrontEnd, []byte) error{(*townFile).stateTown, (*townFile).keepActors}

// draft is what a LOAD of the file as written gives, and its town as a SAVE
// captures it.
func (w *townFile) draft(f *FrontEnd, written []byte) (*originalSource, *CampaignSession, Snapshot, error) {
	src, err := f.originalSourceOf(written)
	if err != nil {
		return nil, nil, Snapshot{}, err
	}
	loaded := &CampaignSession{}
	if _, _, err = loaded.restoreOriginalTown(src, f.originalInstall(), f.Campaign.Value()); err != nil {
		return nil, nil, Snapshot{}, err
	}
	at := Snapshot{Fame: &loaded.fame}
	snapshotTown(loaded.Town, &at, f.campaign())
	return src, loaded, at, nil
}

// markTownFile gives a town file its session leaf and its mod mark; engine is
// the engine's own document of the town.
func markTownFile(file, engine sav.DocumentData, s Snapshot) (*townFile, error) {
	rs := s.randomSession
	if err := sav.SetNativeSession(&file.State, sav.NativeSession{Seed: rs.Seed, Mode: uint32(rs.Mode), Shared: rs.Shared, Reseeds: rs.Reseeds}); err != nil {
		return nil, err
	}
	moved := movedTownObjects(engine, file)
	coded, err := moveModMark(&file, engine, moved)
	if err != nil {
		return nil, err
	}
	held, err := readCurrentActions(&engine)
	if err != nil || held == nil || held.Session == nil {
		return nil, fmt.Errorf("the town has no current state: %w", err)
	}
	return &townFile{file: file, s: s, held: held, moved: moved, coded: coded}, nil
}

// stateTown writes the rows of what the records do not give back.
func (w *townFile) stateTown(f *FrontEnd, written []byte) error {
	src, loaded, records, err := w.draft(f, written)
	if err != nil {
		return err
	}
	// Whatever else the actions hold stays in the leaf: only what the
	// records state is taken out.
	a, held := *w.held, w.held
	party := currentActionData{Version: 1, Objects: held.Objects, Ownership: held.Ownership, Inventory: held.Inventory}
	a.WriterCarriers, a.Session, a.Bindings, a.Party, a.Objects, a.Ownership, a.Inventory = 0, nil, nil, nil, nil, nil, nil
	a.ItemOperandsWritten = true
	bag := held.Session.Second
	coded := w.coded || bag != nil && bag.bagContains(func(i sim.ItemInstance) bool {
		return mapload.OwnItem(f.Table, mapload.CodeOf(i))
	})
	a.Town = townRows(*held.Session, w.s, records, src.campaign.difficulty, coded)
	// A bag of its own row needs the members' own packs told from it.
	if a.Town.Loose = w.coded && w.s.CityObjects == nil; w.coded || a.Town.Bag != nil || w.s.CityObjects != nil || !sameTownParty(w.s.Party, currentCityParty(loaded.Carried, f.Table)) {
		if err := f.townPartyRows(&a, party, held.Bindings, src, w.s, w.moved); err != nil {
			return err
		}
	}
	w.actions = a
	return writeTownRows(&w.file, &w.actions)
}

// keepActors writes the rows of what the members keep of the last mission, and
// of the empty places of a pack that the records do not give back.
func (w *townFile) keepActors(f *FrontEnd, written []byte) error {
	_, loaded, _, err := w.draft(f, written)
	if err != nil {
		return err
	}
	if len(loaded.Carried) != len(w.s.Party) {
		return fmt.Errorf("the town's records hold %d members of %d", len(loaded.Carried), len(w.s.Party))
	}
	t := w.actions.Town
	for i, p := range w.s.Party {
		if !sameKeptActor(p.Kept, loaded.Carried[i].Kept) {
			t.Kept = append(t.Kept, currentTownKept{Member: i, Actor: p.Kept})
		}
		places := memberEmptyPlaces(p, f.Table)
		if !slices.Equal(places, memberEmptyPlaces(currentCityMember(loaded.Carried[i], f.Table), f.Table)) {
			t.Empty = append(t.Empty, currentTownEmpty{Member: i, Places: places})
		}
	}
	if len(t.Kept) == 0 && len(t.Empty) == 0 {
		return nil
	}
	return writeTownRows(&w.file, &w.actions)
}

// townRows are the rows for the fields of s that records, the town a LOAD of
// the file gives, holds with another value.
func townRows(kept currentSessionData, s, records Snapshot, difficulty mapload.Difficulty, coded bool) *currentTownRows {
	kept.Game, kept.Second, kept.Won = "", nil, nil
	if kept.Fame != nil && kept.Fame.Result == nil {
		kept.Fame = nil
	}
	// These rows start the LOAD from a town without chapters
	// (decodeOriginalCampaign), where the records alone start it from the
	// install's campaign.
	if sameSaved(kept.OfferLabels, snapshotOfferLabels(NewTown(Campaign{}))) {
		kept.OfferLabels = nil
	}
	if kept.DocumentMission != nil && *kept.DocumentMission == 0 {
		kept.DocumentMission = nil
	}
	if kept.Difficulty != nil && *kept.Difficulty == difficulty {
		kept.Difficulty = nil
	}
	c, r := s.second.clone(), records.second
	out := &currentTownRows{Session: &kept, ModTown: c.ModTown}
	if !slices.Equal(s.Won, bankWins(&r.Bank)) {
		won := append([]int{}, s.Won...)
		out.Won = &won
	}
	if c.Current != r.Current || !slices.Equal(c.Available, r.Available) {
		out.Place = &currentTownPlace{Current: c.Current, Available: c.Available}
	}
	if c.Room != nil && (r.Room == nil || *c.Room != *r.Room) {
		out.Room = c.Room
	}
	if c.Shop != nil && !sameSaved(c.Shop, r.Shop) {
		out.Shop = c.Shop
	}
	if !sameSaved(c.Kept.held(), r.Kept.held()) {
		// A town that keeps nothing says so: the total of its own kills
		// would else count beside the Diary as a loaded file's.
		if out.Tail = c.Kept; c.Kept == nil {
			out.Tail = &secondTailKept{Pairs: slices.Clone(secondNewPairs)}
		}
	}
	// A mod's item has in the records only the number this set of mods gave it.
	if coded && len(c.Party) != 0 || !sameSaved(c.Party, r.Party) {
		units := append([]currentPartyMember{}, c.Party...)
		out.Bag = &units
	}
	var diary []sim.SavedDiaryEntry
	if len(records.knowledge) != 0 {
		diary = records.knowledge[0].Entries
	}
	for _, d := range s.knowledge {
		for _, e := range d.Entries {
			if !slices.Contains(diary, e) {
				out.Diary = append(out.Diary, e)
			}
		}
	}
	return out
}

// townPartyRows states the whole party over the actors of the town file, as
// the LOAD of it sees them: src's document.
func (f *FrontEnd) townPartyRows(a *currentActionData, rows currentActionData, bindings []currentActionBinding, src *originalSource, s Snapshot, moved func(archiveIndex) (archiveIndex, error)) error {
	doc, err := sav.DecodeDocumentData(src.saved)
	if err != nil {
		return err
	}
	actors := make([]archiveIndex, len(s.Party))
	for _, b := range bindings {
		if b.Structure || b.Missing || int(b.ID) >= len(actors) {
			return fmt.Errorf("the town binds an actor outside its party")
		}
		if actors[b.ID], err = moved(b.Object); err != nil {
			return err
		}
	}
	// The engine's document lists a pack in its order, which the town file
	// changes for what no shop buys.
	rows.Ownership = slices.Clone(rows.Ownership)
	slices.SortStableFunc(rows.Ownership, func(x, y currentOwnedObject) int { return int(x.Object) - int(y.Object) })
	for i := range rows.Ownership {
		row := &rows.Ownership[i]
		if row.Object, err = moved(row.Object); err != nil {
			return err
		}
		// The LOAD anchors what an item lacks to the record it reads.
		row.WeightAnchor, row.EquipmentAnchor, row.NativeRecordAnchor, row.NativeRecordAnchorVersion = nil, nil, nil, 0
	}
	if s.CityObjects == nil && !a.Town.Loose {
		rows.Objects, rows.Inventory = nil, nil
	}
	rows.Objects = slices.Clone(rows.Objects)
	for i := range rows.Objects {
		if rows.Objects[i].Object, err = moved(rows.Objects[i].Object); err != nil {
			return err
		}
	}
	if err := projectCurrentCityParty(&doc, s.Party, actors, &rows, f.Table); err != nil {
		return err
	}
	a.Bindings, a.Party, a.Objects, a.Ownership, a.Inventory = rows.Bindings, rows.Party, rows.Objects, rows.Ownership, rows.Inventory
	for i := range a.Party {
		// The kept actor has a row of his own.
		a.Party[i].City.Command, a.Party[i].City.VictimKinds = nil, nil
	}
	return nil
}

// movedTownObjects answers the object of file that is the given object of
// engine: the records of one town are found by class and key.
func movedTownObjects(engine, file sav.DocumentData) func(archiveIndex) (archiveIndex, error) {
	type identity struct {
		class string
		key   uint32
	}
	of := func(r *sav.DocumentRecordData) identity {
		for _, name := range []string{"Identity", "This"} {
			if key, err := savedStructureValue(r, name); err == nil {
				return identity{r.Class, key}
			}
		}
		return identity{}
	}
	at := make(map[identity]archiveIndex, len(file.Objects))
	for i := range file.Objects {
		key := of(&file.Objects[i])
		if _, repeated := at[key]; repeated {
			at[key] = 0
			continue
		}
		at[key] = archiveIndex(i + 1)
	}
	return func(ref archiveIndex) (archiveIndex, error) {
		if ref == 0 || int(ref) > len(engine.Objects) {
			return 0, fmt.Errorf("the town names object %d of %d", ref, len(engine.Objects))
		}
		if out := at[of(&engine.Objects[ref-1])]; out != 0 {
			return out, nil
		}
		return 0, fmt.Errorf("the town file has no record for object %d", ref)
	}
}

// moveModMark puts the engine document's mod mark into the town file, whose
// objects have other numbers, and answers whether it names an item.
func moveModMark(file *sav.DocumentData, engine sav.DocumentData, moved func(archiveIndex) (archiveIndex, error)) (coded bool, err error) {
	mark, present, err := readModMark(engine)
	if err != nil || !present {
		return false, err
	}
	move := func(object *int) error {
		at, err := moved(archiveIndex(*object + 1))
		*object = int(at) - 1
		return err
	}
	for i := range mark.Domain {
		if err := move(&mark.Domain[i].Object); err != nil {
			return false, err
		}
	}
	for i := range mark.Items {
		if err := move(&mark.Items[i].Object); err != nil {
			return false, err
		}
	}
	b, err := json.Marshal(mark)
	if err != nil {
		return false, err
	}
	return len(mark.Items) != 0, sav.SetNativeMods(&file.State, b)
}

// writeTownRows writes a without its zero members, which read as zero.
func writeTownRows(file *sav.DocumentData, a *currentActionData) error {
	b, err := sim.SparseJSON(*a)
	if err != nil {
		return err
	}
	return sav.SetNativeActions(&file.State, b)
}

// sameSaved reports that a SAVE writes x and y alike.
func sameSaved(x, y any) bool {
	a, errA := json.Marshal(x)
	b, errB := json.Marshal(y)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}

func sameTownParty(x, y []mapload.PartyMember) bool {
	return slices.EqualFunc(x, y, func(p, q mapload.PartyMember) bool {
		p.Kept, q.Kept = nil, nil
		return sameSaved(captureCurrentParty(0, p), captureCurrentParty(0, q))
	})
}

// sameKeptActor compares two kept actors without the keys of records in the
// Order and the command block, which every SAVE writes anew.
func sameKeptActor(x, y *mapload.KeptActor) bool {
	if x == nil || y == nil {
		return x == y
	}
	a, b := *x, *y
	for _, k := range []*mapload.KeptActor{&a, &b} {
		k.Striking = false
		if k.OrderSpell != 0 {
			copy(k.Order[orderSpellAt:], make([]byte, 4))
		}
		for _, m := range k.OrderMembers {
			copy(k.Order[m.At:], make([]byte, 4))
		}
	}
	return sameSaved(a, b)
}

// femaleTownParty gives each hero the sex his record's type word names
// (0x22 and 0x24 are the women), by which his statistics are capped.
func femaleTownParty(party []mapload.PartyMember, chars []sav.Character, table *mapload.Table) {
	if table == nil || !table.ClassStatCaps || len(party) != len(chars) {
		return
	}
	for i := range party {
		party[i].Profile.Female = data.FemaleTypeID(int32(chars[i].Basis.Human.TypeID))
	}
}
