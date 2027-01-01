package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
)

type currentSecondLocation struct{ Kind, ID int }
type currentSecondCampaign struct {
	Bank      [1024]int32
	Current   currentSecondLocation
	Available []currentSecondLocation
	Room      *secondTownRoom      `json:",omitempty"`
	Aux       *secondAux           `json:",omitempty"`
	Shop      *currentSecondShop   `json:",omitempty"`
	Party     []currentPartyMember `json:",omitempty"`
	Kept      *secondTailKept      `json:",omitempty"`
	// EntryTown is the town a running mission was entered from, absent for a
	// mission entered from the map and in every document written before it.
	EntryTown *currentSecondLocation `json:",omitempty"`
	// ModTown says which mod's town Current or EntryTown is, absent where it is
	// a town of the game.
	ModTown *currentModTown `json:",omitempty"`
}

// secondTailKept is what a loaded campaign tail and its records held that a
// SAVE writes back: the pair list, the two Hall words after it
// (R2-SESSION-384), which a SAVE takes from the session's counters, and the
// client cells. Locations is read from older documents and dropped: a place's
// 16 bytes are the catalogue's (R2-SESSION-032). PlayerRaw is the first
// Player's nonzero raw 8 at +0x10, the counter of its New Game
// (R2-ENGINE-5850).
type secondTailKept struct {
	Pairs     [][2]uint32
	PairTail  [2]uint32
	Locations []secondKeptLocation `json:",omitempty"`
	PlayerRaw []byte               `json:",omitempty"`
	// Cells are the nine client cells, absent when all are empty.
	Cells   []sav.SecondBuffer `json:",omitempty"`
	Records *secondKeptRecords `json:",omitempty"`
}

type secondKeptLocation struct {
	Kind, ID int
	Raw      [16]byte
}

func (k *secondTailKept) clone() *secondTailKept {
	if k == nil {
		return nil
	}
	return &secondTailKept{Pairs: slices.Clone(k.Pairs), PairTail: k.PairTail, PlayerRaw: slices.Clone(k.PlayerRaw), Cells: cloneSecondCells(k.Cells), Records: k.Records.clone()}
}

// secondNewPairs is the pair list every original town holds, written when no
// tail was loaded.
var secondNewPairs = [][2]uint32{{1, 1}}

// documents is the campaign's document list: the pairs of the loaded tail, or
// a new game's one text, each a number and its kind (R2-ENGINE-2567). It is
// false for a town without such a campaign.
func (c *secondCampaign) documents() ([]Document, bool) {
	if c == nil {
		return nil, false
	}
	pairs := secondNewPairs
	if c.kept != nil {
		pairs = c.kept.Pairs
	}
	out := make([]Document, len(pairs))
	for i, p := range pairs {
		out[i] = Document{Value: int(p[0]), Kind: DocumentPicture}
		if p[1] != 0 {
			out[i].Kind = DocumentText
		}
	}
	return out, true
}

// hall is the Hall's two words (R2-SESSION-384): the mission-time and event
// counters, zero when no tail was loaded.
func (k *secondTailKept) hall() [2]uint32 {
	if k == nil {
		return [2]uint32{}
	}
	return k.PairTail
}

// withHall is the kept tail with the campaign's current Hall words: what a
// SAVE writes, so a LOAD gets the session's counters back.
func (k *secondTailKept) withHall(time, events uint32) *secondTailKept {
	if k == nil && time == 0 && events == 0 {
		return nil
	}
	out := k.clone()
	if out == nil {
		out = &secondTailKept{Pairs: slices.Clone(secondNewPairs)}
	}
	out.PairTail = [2]uint32{time, events}
	return out
}

// held is the kept tail a LOAD seats in the campaign: none when it is the
// new game's tail that withHall builds from the Hall words alone, so a loaded
// new game holds the state the saved one did and a SAVE builds it again.
func (k *secondTailKept) held() *secondTailKept {
	if k != nil && len(k.Cells) == 0 && k.Records == nil && slices.Equal(k.Pairs, secondNewPairs) && !slices.ContainsFunc(k.PlayerRaw, func(b byte) bool { return b != 0 }) {
		return nil
	}
	return k.clone()
}

const maxSecondAvailable = 130

func (c *currentSecondCampaign) UnmarshalJSON(raw []byte) error {
	var fields struct {
		Bank      json.RawMessage
		Current   currentSecondLocation
		Available json.RawMessage
		Room      *secondTownRoom
		Aux       json.RawMessage
		Shop      *currentSecondShop
		Party     []currentPartyMember
		Kept      *secondTailKept
		EntryTown *currentSecondLocation
		ModTown   *currentModTown
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&fields); err != nil {
		return err
	}
	bank, err := currentScriptRows[int32](fields.Bank, 1024)
	if err != nil || len(bank) != 1024 {
		return fmt.Errorf("current second campaign bank must contain 1024 values")
	}
	available, err := currentScriptRows[currentSecondLocation](fields.Available, maxSecondAvailable)
	if err != nil {
		return err
	}
	next := currentSecondCampaign{Current: fields.Current, Available: available, Room: fields.Room, Shop: fields.Shop, Party: fields.Party, Kept: fields.Kept, EntryTown: fields.EntryTown, ModTown: fields.ModTown}
	copy(next.Bank[:], bank)
	if next.Kept != nil {
		next.Kept.Locations = nil
	}
	if next.Aux, err = decodeSecondAux(fields.Aux); err != nil {
		return err
	}
	if err := next.validate(); err != nil {
		return err
	}
	*c = next
	return nil
}

// decodeSecondAux reads exactly eight entries of exactly five fields. An
// absent or all-zero array decodes as absent, the form capture writes.
func decodeSecondAux(raw json.RawMessage) (*secondAux, error) {
	if raw == nil {
		return nil, nil
	}
	rows, err := currentScriptRows[json.RawMessage](raw, 8)
	if err != nil || rows == nil || len(rows) != 8 {
		return nil, fmt.Errorf("current second campaign auxiliary array must hold 8 entries")
	}
	var aux secondAux
	for i, row := range rows {
		fields, err := currentScriptRows[int32](row, 5)
		if err != nil || len(fields) != 5 {
			return nil, fmt.Errorf("current second campaign auxiliary entry must hold 5 fields")
		}
		copy(aux[i][:], fields)
	}
	if aux == (secondAux{}) {
		return nil, nil
	}
	return &aux, nil
}

func (c *currentSecondCampaign) validate() error {
	if err := validateSecondParty(c.Party); err != nil {
		return err
	}
	if c.Kept != nil && len(c.Kept.PlayerRaw) != 0 && len(c.Kept.PlayerRaw) != 8 {
		return fmt.Errorf("current second campaign keeps a %d-byte Player block", len(c.Kept.PlayerRaw))
	}
	if c.Kept != nil && (len(c.Kept.Pairs) > maxSecondAvailable) {
		return fmt.Errorf("current second campaign keeps too many tail records")
	}
	if c.Kept != nil {
		if err := validateSecondCells(c.Kept.Cells); err != nil {
			return err
		}
		if err := c.Kept.Records.validate(); err != nil {
			return err
		}
	}
	if c.Shop != nil {
		if err := c.Shop.validate(); err != nil {
			return err
		}
		units := secondBagUnits(c.Party)
		for _, it := range c.Shop.Hero {
			units += it.Quantity
		}
		if units > maxSecondBagUnits {
			return fmt.Errorf("current second campaign bag holds too many units")
		}
	}
	if c.Current.Kind == 2 {
		if c.EntryTown != nil {
			return fmt.Errorf("current second campaign names an entry town while standing in a town")
		}
		return c.validateTown()
	}
	if t := c.EntryTown; t != nil && !t.town() {
		return fmt.Errorf("current second campaign names an invalid entry town")
	}
	mission := c.Current
	if mission.Kind != 1 || !secondSaveMission(mission.ID) || c.Room != nil {
		return fmt.Errorf("current second campaign requires a supported ordinary mission")
	}
	return c.validateOrdinaryAvailable()
}

func secondSaveMission(id int) bool { return id > 0 && id < 128 }

// maxTownID bounds the number of a town a save names.
const maxTownID = 1<<16 - 1

// town reports a place that can be a town: of the game (R2-ENGINE-418) or of a
// mod, which settlePlaces finds or replaces.
func (l currentSecondLocation) town() bool {
	return l.Kind == placeTown && l.ID >= 1 && l.ID <= maxTownID
}

func (c *currentSecondCampaign) validateOrdinaryAvailable() error {
	// A mod's town is no place of the list, so a party in one may have none.
	own := offCatalogTown(c.Current)
	if len(c.Available) == 0 && !own || len(c.Available) > maxSecondAvailable {
		return fmt.Errorf("current second campaign requires bounded ordinary availability")
	}
	seen := make(map[currentSecondLocation]bool, len(c.Available))
	for _, location := range c.Available {
		valid := location.Kind == 1 && secondSaveMission(location.ID) || location.town()
		if !valid || seen[location] {
			return fmt.Errorf("current second campaign contains an invalid or duplicate destination")
		}
		seen[location] = true
	}
	if !seen[c.Current] && !own {
		return fmt.Errorf("current second campaign requires the selected mission")
	}
	return nil
}

func (c *currentSecondCampaign) validateTown() error {
	// R2-ENGINE-418.
	if !c.Current.town() || c.Room == nil || *c.Room > secondTownShop {
		return fmt.Errorf("current second campaign requires a quiet town")
	}
	return c.validateOrdinaryAvailable()
}

func captureSecondCampaign(c *secondCampaign) *currentSecondCampaign {
	if c == nil {
		return nil
	}
	out := &currentSecondCampaign{Bank: c.bank, Current: currentSecondLocation{c.current.kind, c.current.id}, Shop: captureSecondShop(c.shop, c.legacyHero), Party: captureSecondParty(c), Kept: c.kept.clone(), ModTown: c.modTown()}
	if c.current.kind == placeTown {
		room := c.room
		out.Room = &room
	} else if c.entryTown.kind == placeTown {
		out.EntryTown = &currentSecondLocation{c.entryTown.kind, c.entryTown.id}
	}
	for _, l := range c.available {
		out.Available = append(out.Available, currentSecondLocation{l.kind, l.id})
	}
	return out
}

// bagHandMarks answers the marks that the rows of the bag name, and none for a
// nil campaign.
func (c *currentSecondCampaign) bagHandMarks() (marks []uint32) {
	if c == nil {
		return nil
	}
	for _, p := range c.Party {
		for _, row := range p.HandSets {
			marks = append(marks, row.Mark)
		}
	}
	return marks
}

func (c *currentSecondCampaign) clone() *currentSecondCampaign {
	if c == nil {
		return nil
	}
	out := *c
	out.Available = slices.Clone(c.Available)
	out.Shop = c.Shop.clone()
	out.Kept = c.Kept.clone()
	if c.Party != nil {
		out.Party = make([]currentPartyMember, len(c.Party))
		for i, p := range c.Party {
			out.Party[i] = captureCurrentParty(p.Entity, p.restore())
		}
	}
	if c.Aux != nil {
		aux := *c.Aux
		out.Aux = &aux
	}
	if c.Room != nil {
		room := *c.Room
		out.Room = &room
	}
	return &out
}
func (c *currentSecondCampaign) restore() *secondCampaign {
	if c == nil {
		return nil
	}
	out := newSecondCampaign()
	out.bank, out.current, out.shop = c.Bank, partyPlace{c.Current.Kind, c.Current.ID}, c.Shop.restore()
	out.party, out.kept, out.available = restoreSecondParty(c.Party), c.Kept.held(), nil
	out.takeKeptIndex()
	if c.Shop != nil {
		out.legacyHero = slices.Clone(c.Shop.Hero)
	}
	if c.Aux != nil {
		// A document with the array predates the records in the shop: they
		// are rebuilt from the bank's departures (R2-ENGINE-330).
		records := replayRecords(c.Bank)
		out.shop.records = shopRecordRows(records)
	}
	if c.Room != nil {
		out.room = *c.Room
	}
	out.entryTown, out.savedTown = c.enteredFrom(), c.ModTown
	for _, l := range c.Available {
		out.available = append(out.available, partyPlace{l.Kind, l.ID})
	}
	return out
}

// enteredFrom is the town the saved mission was entered from. A document
// names it; one that does not, as every document written before the field and
// every original file, takes the first town for mission 10, the only mission
// that town opens (the first town's availability holds just it).
func (c *currentSecondCampaign) enteredFrom() partyPlace {
	switch {
	case c.EntryTown != nil:
		return partyPlace{c.EntryTown.Kind, c.EntryTown.ID}
	case c.Current == currentSecondLocation{1, 10} && c.Bank[768] == 10:
		return secondTown(1)
	}
	return partyPlace{}
}

func validateAuthoredGame(doc *sav.DocumentData, a *currentActionData, game base.Game) error {
	var authored base.Game
	if a != nil && a.Session != nil {
		authored = a.Session.Game
	}
	if campaignOf(game).ownsGame(authored) != nil {
		return otherGame(fmt.Sprintf("save game %s does not match installed game %s", authored.Normal(), game.Normal()))
	}
	return validateAuthoredRecord(campaignOf(authored).continuations, doc, a)
}

// fileSecondShop is the shops as the records of a campaign tail state them.
func fileSecondShop(tail *sav.SecondTail) *currentSecondShop {
	shop := newSecondShop()
	for l, record := range tail.Shops {
		for k, cell := range record {
			shop.records[l][k] = secondshop.Category(cell)
		}
	}
	return captureSecondShop(shop, nil)
}

// secondFileSession is the current-session record a native second-game file
// states through its campaign tail: the Scenario bank, the four shop
// records (R2-SESSION-156, R2-SESSION-187), the availability records and
// the current one (R2-SESSION-238, R2-SESSION-155), and, outside a
// mission, the Player-1 hero's bag (R2-SESSION-236). The tail stores no
// town room; a town opens at its square.
func secondFileSession(sf *sav.File) (*currentSessionData, error) {
	if sf.LostEnd() {
		return secondLostSession(sf)
	}
	tail, err := sf.SecondTail()
	if err != nil {
		return nil, err
	}
	available := secondCatalogPlaces(tail.Locations)
	if uint64(tail.Current) >= uint64(len(available)) {
		return nil, fmt.Errorf("second-game save names no current location")
	}
	at := available[tail.Current]
	// The list has no place for a mission of a mod, and its ordinal then names
	// another place, a town or a mission: the head states the mission.
	if own := (currentSecondLocation{placeMission, int(sf.Head.Mission)}); sf.World != nil && secondSaveMission(own.ID) && secondCatalogAt(own) < 0 {
		at, available = own, append(available, own)
	}
	c := &currentSecondCampaign{Bank: tail.Bank, Current: at, Available: available,
		Shop: fileSecondShop(&tail), Kept: &secondTailKept{Pairs: slices.Clone(tail.Pairs), PairTail: tail.PairTail}}
	if player, err := sf.Walk(); err == nil && player != nil {
		if raw := player.Raw["Raw10"]; len(raw) == 8 && slices.ContainsFunc(raw, func(b byte) bool { return b != 0 }) {
			c.Kept.PlayerRaw = slices.Clone(raw)
		}
	}
	c.Kept.Cells = heldSecondCells(tail.Buffers)
	if c.Kept.Records, err = secondLoadedRecords(sf, c.Current.Kind == placeTown); err != nil {
		return nil, err
	}
	if c.Current.Kind == placeTown {
		room := secondTownSquare
		c.Room = &room
	}
	bag, err := secondFileBag(sf, c.Current.Kind == placeTown)
	if err != nil {
		return nil, err
	}
	if len(bag) != 0 {
		hero := secondHero()
		hero.CarriedItems = bag
		c.Party = []currentPartyMember{captureCurrentParty(0, hero)}
	}
	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("second-game save: %w", err)
	}
	return &currentSessionData{Second: c}, nil
}

// secondLostSession is the session of a mission file whose campaign tail is
// lost: a new campaign standing in the saved mission, which returns to town 1
// (DIV-7379). A town file states no place outside the tail and does not open.
func secondLostSession(sf *sav.File) (*currentSessionData, error) {
	town := currentSecondLocation{placeTown, 1}
	at := currentSecondLocation{placeMission, int(sf.Head.Mission)}
	c := &currentSecondCampaign{Bank: sim.NewGameScenarioBank(), Current: at, EntryTown: &town,
		Available: []currentSecondLocation{town, at}, Shop: captureSecondShop(newSecondShop(), nil), Kept: &secondTailKept{}}
	var err error
	if c.Kept.Records, err = secondLoadedRecords(sf, false); err != nil {
		return nil, err
	}
	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("second-game save: the end of the file is missing: %w", err)
	}
	return &currentSessionData{Second: c}, nil
}

// secondFileBag is the Player-1 hero's bag as the second campaign's bag
// units: one unit per stacked piece, each the bag's item form.
func secondFileBag(sf *sav.File, town bool) ([]sim.ItemInstance, error) {
	chars, err := sf.Party()
	if err != nil {
		return nil, err
	}
	return secondHeroBag(chars, town)
}

// envelopeOf is the game the envelope of b names; empty for Asg& and for
// bytes no envelope opens.
func envelopeOf(b []byte) string {
	if p, ok := sav.ProfileOf(b); ok {
		return p.Game
	}
	return ""
}

// ownsEnvelope reports whether the envelope names a game, and game's
// campaign's refusal when that game is another (R2-SESSION-017, DIV-3079).
// The Asg& envelope, which the first game's originals and both games'
// engine documents share, names none.
func ownsEnvelope(envelope string, game base.Game) (named bool, err error) {
	if envelope == "" {
		return false, nil
	}
	return true, campaignOf(game).ownsGame(base.Game(envelope))
}

func validateOriginalGame(saved []byte, game base.Game) error {
	// A native second-game file has no engine document: its envelope names
	// its game.
	if named, err := ownsEnvelope(envelopeOf(saved), game); named {
		return err
	}
	doc, err := sav.DecodeDocumentData(saved)
	if err != nil {
		sf, parseErr := sav.Open(saved)
		if refusal := campaignOf(game).undecodedSave; refusal != "" {
			err = fmt.Errorf("%s: %w", refusal, err)
			if parseErr == nil && !sf.HasNativeActionsLeaf() {
				return &saveFault{errOtherGame, err}
			}
			return damagedSave(err)
		}
		if parseErr != nil {
			return damagedSave(parseErr)
		}
		if sf.HasNativeActionsLeaf() {
			return damagedSave(fmt.Errorf("authored current SAV document is malformed: %w", err))
		}
		return nil
	}
	a, err := readCurrentActions(&doc)
	if err != nil {
		return damagedSave(err)
	}
	return validateAuthoredGame(&doc, a, game)
}
