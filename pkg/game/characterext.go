package game

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/hostfile"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// A character who does not fit the original's file is kept in an extended one
// (DIV-7112): a head of four dwords, the original's file with every value at
// the nearest its field holds, and the records an SAVX keeps of a party member
// who stands on no map, under the mod mark of a save.
const (
	extendedCharacterTag     = 0x58434741 // "AGCX"
	extendedCharacterVersion = 1
	extendedCharacterHead    = 16
	// maxCharacterRecords bounds the inflated records.
	maxCharacterRecords = 9<<20 + 1<<12
	// maxHeroElements bounds the elements of all lists of the hero's records.
	maxHeroElements = 1 << 18
	// maxIdleMember bounds the text of a supplement's member that is not the
	// hero.
	maxIdleMember = 1 << 12
)

// extended is the extension of the row's extended files.
func (r characterStoreRow) extended() string { return r.ext + "x" }

// names is whether the row's store lists a file called name.
func (r characterStoreRow) names(name string) bool {
	ext := filepath.Ext(name)
	return namefold.HostEqual(ext, r.ext) || namefold.HostEqual(ext, r.extended())
}

func isExtendedCharacter(b []byte) bool {
	return len(b) >= 4 && binary.LittleEndian.Uint32(b) == extendedCharacterTag
}

// characterHead is the start of the original's file in b, the start of a
// character file of either form.
func characterHead(b []byte) ([]byte, error) {
	if !isExtendedCharacter(b) {
		return b, nil
	}
	if len(b) < extendedCharacterHead {
		return nil, errors.New("the extended character file is cut")
	}
	if v := binary.LittleEndian.Uint32(b[4:]); v != extendedCharacterVersion {
		return nil, modMarkRefusal("the extended character file has format %d, this game reads format %d", v, extendedCharacterVersion)
	}
	body := b[extendedCharacterHead:]
	return body[:min(uint64(len(body)), uint64(binary.LittleEndian.Uint32(b[8:])))], nil
}

// splitCharacter is the original's file in b and the extended records after
// it, nil for a file of the original's form.
func splitCharacter(b []byte) (original, records []byte, err error) {
	original, err = characterHead(b)
	if err != nil || !isExtendedCharacter(b) {
		return original, nil, err
	}
	n, m := uint64(binary.LittleEndian.Uint32(b[8:])), uint64(binary.LittleEndian.Uint32(b[12:]))
	if m == 0 || extendedCharacterHead+n+m != uint64(len(b)) {
		return nil, nil, errors.New("the extended character file is cut")
	}
	return original, b[extendedCharacterHead+n:], nil
}

func joinCharacter(original, records []byte) []byte {
	out := binary.LittleEndian.AppendUint32(make([]byte, 0, extendedCharacterHead+len(original)+len(records)), extendedCharacterTag)
	for _, v := range []int{extendedCharacterVersion, len(original), len(records)} {
		out = binary.LittleEndian.AppendUint32(out, uint32(v))
	}
	return append(append(out, original...), records...)
}

// decodeCharacter reads a whole character file of either form.
func (f *FrontEnd) decodeCharacter(row characterStoreRow, b []byte) (storedCharacter, error) {
	original, records, err := splitCharacter(b)
	if err != nil {
		return storedCharacter{}, err
	}
	c, err := row.read(f, original)
	if err == nil && records != nil {
		err = c.lift(row, records, f.Table)
	}
	c.doc = b
	return c, err
}

// characterDocument is the file of c under the at-th new name and whether it is
// the extended form: the original's form where that gives the character back,
// else that form with the records of his state. A character no records hold
// is written as the original's form keeps him, if that reads at all.
func (f *FrontEnd) characterDocument(row characterStoreRow, c storedCharacter, at int) ([]byte, bool, error) {
	original, records, err := splitCharacter(c.doc)
	if err != nil {
		return nil, false, err
	}
	c.doc = original
	if c.hero == nil {
		// A new file, or a new name over the same state.
		if records != nil {
			c.result.Stats = nearestStats(c.result.Stats)
		}
		b, err := row.record(f, c, at)
		if err != nil || records == nil {
			return b, false, err
		}
		return joinCharacter(b, records), true, nil
	}
	c.spells = c.hero.KnownSpells
	filed := c
	member := mapload.MapCarriedItems(mapload.CloneParty([]mapload.PartyMember{*c.hero}), func(item sim.ItemInstance) sim.ItemInstance {
		return withoutStruckCast(item, f.Table)
	})[0]
	filed.hero, filed.items = &member, partyItems(member, f.Table)
	b, err := row.record(f, filed, at)
	hero, heroErr := absentHero(*c.hero, f.Table)
	if err == nil && f.fits(b) && !(row.graph && heroErr == nil && hero.exceedsArchive()) && c.givenBack(row, f, b) {
		return b, false, nil
	}
	if heroErr == nil {
		// The hero record holds the full live balance only outside signed Money. Both
		// ordinary character writers project the same signed word. A later edit to that
		// field supersedes the extension, just as it does for a Player in SAVX.
		if c.purse != int64(int32(c.purse)) {
			hero.CharacterGold = &c.purse
		}
		if records, heroErr = hero.records(*c.hero, f.Table); heroErr == nil {
			if whole, wholeErr := f.nearestCharacter(row, filed, at); wholeErr == nil && extendedCharacterHead+len(whole)+len(records) <= maxCharacterFile {
				whole = joinCharacter(whole, records)
				if c.readsBack(row, f, whole) {
					return whole, true, nil
				}
				if !row.graph {
					// Only the first game tells the player that the plain form lost a part.
					return nil, false, errors.New("the extended character file does not read back")
				}
			}
		}
	}
	if err == nil {
		_, err = row.read(f, b)
	}
	return b, false, err
}

// fits is whether b is within the length the game takes for a map entry.
func (f *FrontEnd) fits(b []byte) bool {
	limit := f.Base().Profile.CharacterFileLimit
	return limit <= 0 || len(b) <= limit
}

// nearestCharacter is the original's form of c with each number at the
// nearest its field holds, and with no pack where a cut one is still too long.
func (f *FrontEnd) nearestCharacter(row characterStoreRow, c storedCharacter, at int) ([]byte, error) {
	c.result.Stats = nearestStats(c.result.Stats)
	items, left := *c.items, uint32(maxStoredItems-sim.EquipSlots)
	items.carried = nil
	for i, item := range sim.Worn(&items.worn) {
		items.worn[i] = nearestEffects(item)
	}
	for _, s := range c.items.carried {
		if s.Count = min(s.Count, left); s.Count != 0 {
			s.ItemInstance = nearestEffects(s.ItemInstance)
			items.carried, left = append(items.carried, s), left-s.Count
		}
	}
	c.items = &items
	b, err := row.record(f, c, at)
	if err != nil || !f.fits(b) {
		items.carried = nil
		b, err = row.record(f, c, at)
	}
	return b, err
}

// nearestStats are the statistics at the nearest the file's bytes hold.
func nearestStats(stats []int) []int {
	stats = slices.Clone(stats)
	for _, i := range characterStats {
		stats[i] = min(max(stats[i], 0), maxStoredStat)
	}
	return stats
}

// nearestEffects is item with each effect at the nearest a record's byte
// holds. A negative number keeps its low byte, as the original writes it.
func nearestEffects(item sim.ItemInstance) sim.ItemInstance {
	near := func(v uint16) uint16 {
		if v > math.MaxUint8 && v <= math.MaxInt16 {
			return math.MaxUint8
		}
		return v
	}
	item.Effects = slices.Clone(item.Effects)
	for i, e := range item.Effects {
		low, high := shopstock.OperandLow(e.Operand), shopstock.OperandHigh(e.Operand)
		switch {
		case e.Kind == shopstock.CastKind:
			high = near(high)
		case !shopstock.Ranged(e.Kind):
			low = near(low)
		}
		item.Effects[i].Operand = shopstock.PackOperand(low, high)
	}
	return item
}

// readsBack is whether the extended file b gives c whole: his statistics,
// money, skills, spells, things and layers.
func (c storedCharacter) readsBack(row characterStoreRow, f *FrontEnd, b []byte) bool {
	got, err := f.decodeCharacter(row, b)
	if err != nil || got.purse != c.purse || got.spells != c.spells || !sim.SamePositions(got.positions, sim.PlainPositions(c.hero.Positions)) ||
		!slices.Equal(got.skillXP[data.SkillBlade:], c.skillXP[data.SkillBlade:]) {
		return false
	}
	for _, i := range characterStats {
		if got.result.Stats[i] != c.result.Stats[i] {
			return false
		}
	}
	same := func(x, y sim.ItemInstance) bool {
		return x.Code == y.Code && x.Own == y.Own && slices.Equal(x.Effects, y.Effects)
	}
	// Two stacks of one item are one run, whatever else tells them apart.
	runs := func(stacks []sim.ItemStack) (out []sim.ItemStack) {
		for _, s := range stacks {
			if n := len(out); n > 0 && same(out[n-1].ItemInstance, s.ItemInstance) {
				out[n-1].Count += s.Count
			} else {
				out = append(out, s)
			}
		}
		return out
	}
	for i, item := range sim.Worn(&c.items.worn) {
		if !same(got.items.worn[i], item) {
			return false
		}
	}
	return slices.EqualFunc(runs(got.items.carried), runs(c.items.carried), func(x, y sim.ItemStack) bool {
		return x.Count == y.Count && same(x.ItemInstance, y.ItemInstance)
	})
}

// givenBack is whether the original's file b holds what c is: his statistics,
// money, skills, spells and things, none of them a mod's own, which another mod set
// would read as a different thing.
func (c storedCharacter) givenBack(row characterStoreRow, f *FrontEnd, b []byte) bool {
	got, err := row.read(f, b)
	if err != nil || got.filed == nil || got.purse != c.purse || got.spells != c.spells || len(c.hero.Positions) != 0 ||
		!slices.Equal(got.skillXP[data.SkillBlade:], c.skillXP[data.SkillBlade:]) {
		return false
	}
	for _, i := range characterStats {
		if got.result.Stats[i] != c.result.Stats[i] {
			return false
		}
	}
	same := func(filed, item sim.ItemInstance) bool {
		// A record without effects is a fresh item of its word.
		return filed.Code == item.Code && (len(item.Effects) == 0 || slices.Equal(filed.Effects, item.Effects)) &&
			!mapload.OwnItem(f.Table, mapload.CodeOf(item))
	}
	for i, item := range sim.Worn(&c.items.worn) {
		if !same(got.filed.worn[i], item) {
			return false
		}
	}
	return slices.EqualFunc(got.filed.carried, c.items.carried, func(x, y sim.ItemStack) bool {
		return x.Count == y.Count && same(x.Instance(), y.Instance())
	})
}

// absentHero is member in the form an SAVX keeps a member who stands on no map
// in. The place, pools and potion belong to the map he left.
func absentHero(member mapload.PartyMember, t *mapload.Table) (currentPartyMember, error) {
	party := mapload.DropObjectIDs(mapload.CloneParty([]mapload.PartyMember{member}))
	// The mod mark names the wearer of a layer.
	mapload.NameParty(party)
	member = party[0]
	member.Saved, member.Kept, member.PotionEffect = nil, nil, nil
	if member.Carry != nil {
		member.Carry.NativeHistory = nil
	}
	member = currentCityMember(member, t)
	return captureCurrentPartyTemplate(1, member, member, t)
}

// exceedsArchive is the question exceedsSAV asks of a save, of the hero whose
// record the first game's file holds.
func (p currentPartyMember) exceedsArchive() bool {
	doc := sav.DocumentData{Objects: p.Template.Records.Objects}
	return (&currentActionData{Roster: []currentPartyMember{p}}).exceeds(&doc, false) || saveHoldsStruckCast(doc)
}

// records are the extended records of p, made of member: the leaves of an
// SAVX in one deflated state store.
func (p currentPartyMember) records(member mapload.PartyMember, t *mapload.Table) ([]byte, error) {
	if err := sav.BoundActorFragment(p.Template.Records); err != nil {
		return nil, err
	}
	mods := tableModContext(t)
	doc := sav.DocumentData{State: sav.NewSupplement(), Objects: slices.Clone(p.Template.Records.Objects)}
	member.ID = string(p.ID)
	member.Positions = sim.PlainPositions(member.Positions)
	layers := modMarkPositions([]mapload.PartyMember{member}, t)
	// The mark names each item of a mod by its key, as a save's does.
	if err := markDocumentForMods(&doc, mods.Set.Marked(), mods.Items, layers, nil, nil, nil, nil); err != nil {
		return nil, err
	}
	template := *p.Template
	template.Records.Objects, p.Template = doc.Objects, &template
	payload, err := json.Marshal(currentActionData{Version: 1, Roster: []currentPartyMember{p}})
	if err != nil {
		return nil, err
	}
	if err := checkHeroPayload(payload); err != nil {
		return nil, err
	}
	if err := sav.SetNativeActions(&doc.State, payload); err != nil {
		return nil, err
	}
	raw, err := sav.EncodeSupplement(doc.State)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	w, err := flate.NewWriter(&out, flate.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(raw); err != nil {
		return nil, err
	}
	err = w.Close()
	return out.Bytes(), err
}

// lift puts the whole values of an extended file's records over what the
// original's form gave. Another mod set reads them where it adds every item
// and layer of a mod they name, by mod and key, and is refused else.
func (c *storedCharacter) lift(row characterStoreRow, records []byte, t *mapload.Table) error {
	raw, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(records)), maxCharacterRecords+1))
	if err == nil && len(raw) > maxCharacterRecords {
		err = fmt.Errorf("more than %d bytes", maxCharacterRecords)
	}
	var state sav.DocumentStateData
	if err == nil {
		state, err = sav.DecodeSupplement(raw)
	}
	if err != nil {
		return fmt.Errorf("the extended character records: %w", err)
	}
	mark, marked, err := readModMark(sav.DocumentData{State: state})
	if err != nil {
		return modMarkRefusal("%v", err)
	}
	mods := tableModContext(t)
	// Records without a mark name no item of a mod.
	mods.AcceptUnmarked = true
	_, changed, err := admitModMark(mark, marked, mods, func(_, _ mod.Set, _ []mod.Difference) bool { return mark.resolves(mods.Items) })
	if err != nil {
		return err
	}
	member, pack, err := c.recordedHero(state, func(doc *sav.DocumentData) error {
		_, err := restoreModDomain(doc, mark.Domain, nil)
		if err == nil {
			_, err = restoreModItems(doc, mark.Items, mods.Items, changed)
		}
		if err != nil {
			return modMarkRefusal("%v", err)
		}
		return nil
	}, t)
	if err != nil {
		return fmt.Errorf("the extended character records: %w", err)
	}
	party := []mapload.PartyMember{member}
	if _, err := applyModPositions(party, mark.Positions, mods.Items, changed); err != nil {
		return err
	}
	member = party[0]
	h := member.Hero
	for i, v := range [4]int32{h.Body, h.Reaction, h.Mind, h.Spirit} {
		c.result.Stats[characterStats[i]] = int(v)
	}
	c.items = &storedItems{worn: member.WornItems, carried: sim.FoldItems(member.CarriedItems), at: pack}
	c.positions, c.spells = member.Positions, member.KnownSpells
	copy(c.skillXP[data.SkillBlade:], member.Carry.SkillXP[data.SkillBlade:])
	if row.graph {
		c.archived, c.skillXP = &member, member.Carry.SkillXP
	}
	c.hasXP = c.hasXP || c.skillXP != [data.SkillSlots]int32{}
	return nil
}

// checkHeroPayload refuses, before it is decoded, a supplement that holds
// anything but one hero. A peer sends these bytes, and a few of them inflate
// to millions of list elements.
func checkHeroPayload(b []byte) error {
	other := errors.New("they hold more than one hero")
	idle, err := json.Marshal(currentActionData{Version: 1})
	if err != nil {
		return err
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(idle, &members); err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return errors.New("they hold no hero")
	}
	var hero json.RawMessage
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		if key == "Roster" {
			if open, err := d.Token(); hero != nil || err != nil || open != json.Delim('[') || !d.More() {
				return other
			}
			if err := d.Decode(&hero); err != nil {
				return err
			}
			if end, err := d.Token(); err != nil || end != json.Delim(']') {
				return other
			}
			continue
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		name, _ := key.(string)
		if _, ok := members[name]; !ok || len(value) > maxIdleMember || value[0] == '[' && len(value) > len("[]") {
			return other
		}
	}
	if hero == nil {
		return errors.New("they hold no hero")
	}
	return boundElements(hero, maxHeroElements)
}

// boundElements refuses a JSON value whose lists hold more than limit elements
// together.
func boundElements(b []byte, limit int) error {
	d, n := json.NewDecoder(bytes.NewReader(b)), 0
	var open []json.Delim
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
		if token == json.Delim(']') || token == json.Delim('}') {
			open = open[:len(open)-1]
			continue
		}
		if len(open) > 0 && open[len(open)-1] == '[' {
			if n++; n > limit {
				return fmt.Errorf("their lists hold more than %d elements", limit)
			}
		}
		if start, ok := token.(json.Delim); ok {
			open = append(open, start)
		}
	}
}

// recordedHero is the one member the records in state hold, after unmark put
// the mod mark's values back in them, and his pack's insert index.
func (c *storedCharacter) recordedHero(state sav.DocumentStateData, unmark func(*sav.DocumentData) error, t *mapload.Table) (mapload.PartyMember, sim.PackIndex, error) {
	var at sim.PackIndex
	payload, present, err := sav.NativeActions(state)
	if err != nil {
		return mapload.PartyMember{}, at, err
	}
	if !present {
		return mapload.PartyMember{}, at, errors.New("they hold no hero")
	}
	if err := checkHeroPayload(payload); err != nil {
		return mapload.PartyMember{}, at, err
	}
	a, err := decodeCurrentActions(payload)
	if err != nil {
		return mapload.PartyMember{}, at, err
	}
	if a.Version != 1 || len(a.Roster) != 1 || a.Roster[0].Template == nil {
		return mapload.PartyMember{}, at, errors.New("they hold no hero")
	}
	p := a.Roster[0]
	if gold := p.CharacterGold; gold != nil && sim.GoldFromWord(sim.PurseWord(*gold)) == c.purse {
		c.purse = *gold
	}
	doc := sav.DocumentData{Objects: p.Template.Records.Objects}
	if err := unmark(&doc); err != nil {
		return mapload.PartyMember{}, at, err
	}
	p.Template.Records.Objects = doc.Objects
	if err := sav.BoundActorFragment(p.Template.Records); err != nil {
		return mapload.PartyMember{}, at, err
	}
	if err := p.bindTemplate(); err != nil {
		return mapload.PartyMember{}, at, err
	}
	held, err := p.templateState(t)
	if err != nil {
		return mapload.PartyMember{}, at, err
	}
	member, err := p.restoreFromState(held, t)
	if err == nil && (member.Carry == nil || member.UnitMember() || slices.Min(member.Carry.SkillXP[:]) < 0) {
		err = errors.New("they hold no hero")
	}
	return member, sim.PackIndexOf(p.ordinary.Character.LoadState.InsertIndex), err
}

// moveCharacter gives the file name in dir the extension ext and answers its
// new name. A name another file holds is passed over, so nothing is replaced.
func moveCharacter(dir, name, ext string) (string, error) {
	stem := name[:len(name)-len(filepath.Ext(name))]
	var collision error
	for base := range (namefold.Suffix{Join: "-", First: 2, Last: lastCharacterName + 1}).Names(stem) {
		to := base + ext
		done, err := osNamedSaveFiles{}.Publish(filepath.Join(dir, name), filepath.Join(dir, to))
		switch {
		case err == nil && done.Committed:
			return to, nil
		case err == nil:
			return "", fmt.Errorf("character file %s was not renamed", name)
		case !hostfile.IsCollision(err):
			return "", err
		}
		collision = err
	}
	return "", collision
}
