package game

import (
	"image"
	"slices"
	"unicode/utf8"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// scriptedMap is the World of a map as its windows read it.
type scriptedMap struct {
	*sim.ScriptUnits
	mw     *mapWorld
	world  *sim.World
	labels *ui.Words
}

func (mw *mapWorld) scriptUnits() *scriptedMap {
	if u := mw.pageUnits; u == nil || u.mw != mw || u.world != mw.world {
		if u != nil {
			mw.modGear = modGear{text: mw.modGear.text}
		}
		mw.pageUnits = &scriptedMap{ScriptUnits: sim.NewScriptUnits(mw.world, mw.startingItem), mw: mw, world: mw.world}
	}
	mw.pageUnits.SetViewer(mw.localSlot)
	return mw.pageUnits
}

// Open is the picture of a press.
func (u *scriptedMap) Open() rules.UnitSource {
	p := *u
	p.ScriptUnits = u.ScriptUnits.Open().(*sim.ScriptUnits)
	return &p
}

func (*scriptedMap) Member(uint32) string { return "" }

func (u *scriptedMap) words() *ui.Words {
	if u.labels == nil {
		u.labels = u.mw.skillRaiseWords()
	}
	return u.labels
}

// Party asks the World, as a press at its step does.
func (u *scriptedMap) Party() []uint32 { return u.PartyOf(u.mw.localSlot) }

func (u *scriptedMap) Number(id uint32, field rules.UnitField) int64 {
	if field == rules.UnitMage {
		if k := u.mw.managedMember(sim.EntityID(id)); k >= 0 {
			if m := &u.mw.mission.party[k]; m.Mage && !m.UnitMember() {
				return 1
			}
			return 0
		}
	}
	return u.ScriptUnits.Number(id, field)
}

func (u *scriptedMap) Ratings(id uint32) rules.Ratings {
	k := u.mw.managedMember(sim.EntityID(id))
	if k < 0 {
		return namedRatings(u.ScriptUnits.Ratings(id), u.words().Engine)
	}
	m := &u.mw.mission.party[k]
	if m.UnitMember() {
		return rules.Ratings{}
	}
	out := u.MemberRatings(id, sim.MemberStats{Mage: m.Mage, Female: m.Profile.Female, Own: memberStats(m), Bonus: u.mw.skillBonus[sim.EntityID(id)]})
	return namedRatings(out, u.words().Engine)
}

func memberStats(m *mapload.PartyMember) [4]int32 {
	return [4]int32{m.Hero.Body, m.Hero.Reaction, m.Hero.Mind, m.Hero.Spirit}
}

func namedRatings(r rules.Ratings, book words.Book) rules.Ratings {
	if r.Known {
		for i := range r.Stats {
			r.Stats[i].Name = book.Text("mods.room." + r.Stats[i].ID)
		}
		for i := range r.Skills {
			r.Skills[i].Name = book.Text("load.mods.skill." + r.Skills[i].ID)
		}
	}
	return r
}

func (u *scriptedMap) WatchItems(id uint32) func(modui.Units) bool {
	changed := u.WatchHoldings(id)
	return func(now modui.Units) bool {
		next, ok := now.(*scriptedMap)
		return !ok || changed(next.ScriptUnits)
	}
}

func (u *scriptedMap) ChoiceName(c rules.ItemChoice) string {
	if c.Axis == "effect" {
		return effectName(c, u.words(), u.mw.modGear.gameText)
	}
	return choiceName(c, u.mw.invParty.table, u.words().Engine, u.mw.modGear.gameText)
}
func (u *memberUnits) ChoiceName(c rules.ItemChoice) string {
	if c.Axis == "effect" {
		return effectName(c, &u.in.Words, headlessText(u.in.textSelector()))
	}
	return choiceName(c, u.in.Table, u.in.Words.Engine, headlessText(u.in.textSelector()))
}
func effectName(c rules.ItemChoice, w *ui.Words, decode func(string) string) string {
	if w != nil {
		labels := itemWords([]ui.Words{*w})
		if c.Place == sim.ItemEffectCast && labels.ItemCasts != "" {
			return decode(labels.ItemCasts)
		}
		if c.Place < len(labels.ItemStats) && labels.ItemStats[c.Place] != "" {
			return decode(labels.ItemStats[c.Place])
		}
	}
	return c.Word
}

func choiceName(c rules.ItemChoice, t *mapload.Table, book words.Book, decode func(string) string) string {
	switch c.Axis {
	case "tier":
		return scaleText(book.Text, "tier", t.Shapes, c.Place)
	case "material":
		return materialText(book.Text, t, c.Place)
	}
	if c.Place != 0 {
		if shown, ok := installItemName(t, decode, data.ItemCode(c.Place)); ok {
			return shown
		}
	}
	return itemKindName(book.Text, c.Word)
}

func (u *scriptedMap) ItemCell(ref rules.ItemRef) modui.Cell {
	mw := u.mw
	item := u.Thing(ref)
	if mw.invIconCache == nil {
		mw.invIconCache = map[data.ItemCode]*image.RGBA{}
	}
	table := mw.invParty.table
	icon, _ := itemIcon(mw.archive(), table, mapload.ItemFace(table, item), mw.invIconCache)
	return mw.modGear.namedCell(modui.Cell{Icon: icon, Info: itemInstanceInfoLines(item, table, *u.words())})
}

func (u *memberUnits) ItemCell(ref rules.ItemRef) modui.Cell {
	item := u.holdings(ref).Thing(ref)
	g := modGear{text: headlessText(u.in.textSelector())}
	return g.namedCell(modui.Cell{Icon: u.town.shopItemIcon(item), Info: itemInstanceInfoLines(item, u.in.Table, u.in.Words)})
}

func (u *scriptedMap) ItemLines(ref rules.ItemRef, c *modui.Cell) []string {
	return u.mw.modGear.cardLines(c, func() []string {
		return itemInstanceInfoLines(u.Thing(ref), u.mw.invParty.table, *u.words())
	})
}

func (u *memberUnits) ItemLines(ref rules.ItemRef, c *modui.Cell) []string {
	g := modGear{text: headlessText(u.in.textSelector())}
	return g.cardLines(c, func() []string {
		return itemInstanceInfoLines(u.holdings(ref).Thing(ref), u.in.Table, u.in.Words)
	})
}

func (u *scriptedMap) ItemName(ref rules.ItemRef) string {
	return shownItemName(u.Thing(ref), u.mw.invParty.table, *u.words(), u.mw.modGear.text)
}

// PlayerName is the name the messages of the game call the player by.
func (u *scriptedMap) PlayerName(id uint32) string {
	name := u.mw.cheatPlayerName(id)
	if !utf8.ValidString(name) {
		return u.mw.modGear.text(name)
	}
	return name
}

// shownItemName is the first line of an item's hint, the name v.items has.
func shownItemName(item sim.ItemInstance, table *mapload.Table, w ui.Words, text func(string) string) string {
	if item.Empty() {
		return ""
	}
	g := modGear{text: text}
	return g.namedCell(modui.Cell{Info: itemInstanceInfoLines(item, table, w)}).Name
}

// startingItem is the weapon the figure of hero id holds before it is a thing
// of his.
func (mw *mapWorld) startingItem(id sim.EntityID) *sim.ItemInstance {
	if k := mw.managedMember(id); k >= 0 {
		return memberStartingItem(mw.mission.party[k], mw.invParty.table)
	}
	return nil
}

func memberStartingItem(m mapload.PartyMember, table *mapload.Table) *sim.ItemInstance {
	item := mapload.MemberItemEquipment(m, table)[0]
	if item.Empty() {
		start := mapload.MemberWeapon(m, table)
		if start == nil {
			return nil
		}
		item = mapload.MakeItem(start.Code, table)
	}
	return &item
}

// memberUnits is the party in a town as its windows read it, as it was when
// the window was filled. The ID of a member is his place in the party plus 1.
type memberUnits struct {
	in    *InstallResources
	party []mapload.PartyMember
	packs map[int][]sim.ItemStack
	cards map[int]ui.PanelSubject
	town  *townScreen
	held  map[uint32]sim.Holdings
	entry modStore[partySetting]
	// globals are the campaign's globals; the store is replaced whole, so a
	// picture keeps the one it was opened on.
	globals modGlobalStore
	// won is the World of the mission just won, whose memory
	// on_between_missions still reads; nil anywhere else.
	won *sim.World
}

func (t *townScreen) PageItems() modui.Units { return &memberUnits{town: t, in: t.in} }

func (t *townScreen) memberUnits() *memberUnits {
	return &memberUnits{town: t, in: t.in, party: t.sess.Carried, entry: liveKind.storeOf(t.sess.Town), globals: t.sess.Town.modGlobals(), won: t.won}
}

// Open is a copy of the party that the calls of a press do not reach.
func (u *memberUnits) Open() rules.UnitSource {
	p := &memberUnits{town: u.town, entry: u.entry, globals: u.globals, won: u.won, in: u.in, party: mapload.CloneParty(u.party), packs: make(map[int][]sim.ItemStack)}
	for i := range p.party {
		p.packs[i] = slices.Clone(u.pack(i))
	}
	return p
}

func (u *memberUnits) Close() {}

func (u *memberUnits) Member(id uint32) string {
	if m, _ := u.member(id); m != nil {
		return m.ID
	}
	return ""
}

func (u *memberUnits) pack(i int) []sim.ItemStack {
	if pack, ok := u.packs[i]; ok {
		return pack
	}
	shop := u.town.shopController
	shop.shopMember = i
	return u.town.modStacks(&shop, u.party[i])
}

func (u *memberUnits) member(id uint32) (*mapload.PartyMember, int) {
	if id == 0 || uint64(id) > uint64(len(u.party)) {
		return nil, 0
	}
	return &u.party[id-1], int(id - 1)
}

func (u *memberUnits) card(i int) ui.PanelSubject {
	c, ok := u.cards[i]
	if !ok {
		if u.cards == nil {
			u.cards = make(map[int]ui.PanelSubject)
		}
		c = partyPanelSubject(u.party[i], u.in.Table, u.in.Words)
		u.cards[i] = c
	}
	return c
}

// Party is the starting hero before the others.
func (u *memberUnits) Party() []uint32 {
	var out []uint32
	leader, _ := startingHeroIndex(u.party)
	for i := range u.party {
		switch {
		case !u.party[i].MainHero():
		case i == leader:
			out = slices.Insert(out, 0, uint32(i+1))
		default:
			out = append(out, uint32(i+1))
		}
	}
	return out
}

func (u *memberUnits) Unit(id uint32) (rules.Unit, bool) {
	m, i := u.member(id)
	if m == nil {
		return rules.Unit{}, false
	}
	c := u.card(i)
	return rules.Unit{ID: id, HP: int32(c.HP), MaxHP: int32(c.MaxHP), Mana: int32(c.Mana)}, true
}

// A town has no owner or map cell.
func (u *memberUnits) Number(id uint32, field rules.UnitField) int64 {
	m, i := u.member(id)
	if m == nil {
		return 0
	}
	switch field {
	case rules.UnitMage:
		if m.Mage && !m.UnitMember() {
			return 1
		}
	case rules.UnitTier:
		_, _, tier := u.family(m)
		return int64(tier)
	case rules.UnitHired:
		if !m.MainHero() {
			return 1
		}
	case rules.UnitMaxMana:
		return int64(u.card(i).MaxMana)
	case rules.UnitDefence:
		return int64(u.card(i).Combat.Defence)
	case rules.UnitArmor:
		return int64(u.card(i).Combat.Absorption)
	case rules.UnitSpeed:
		return int64(u.card(i).Speed)
	case rules.UnitSight:
		return int64(min(max(u.card(i).Char.Sight, 0), 255))
	case rules.UnitExperience:
		if m.MainHero() {
			return int64(u.card(i).Char.Experience)
		}
	}
	return 0
}

func (u *memberUnits) Family(id uint32) (kind, typ string) {
	if m, _ := u.member(id); m != nil {
		kind, typ, _ = u.family(m)
	}
	return kind, typ
}

func (u *memberUnits) family(m *mapload.PartyMember) (string, string, int32) {
	if m.UnitMember() {
		return u.itemWords().Family(mapload.MemberUnitRow(*m, u.in.Table), false)
	}
	return u.itemWords().Family(mapload.PartyPersonRow(*m, mapload.StartingHero(u.party), u.in.Table), true)
}

func (u *memberUnits) itemWords() sim.ScriptWords {
	t := u.town
	if t.wordsForPages == nil || t.pageWords != u.in.Table {
		t.pageWords, t.wordsForPages = u.in.Table, mapload.NewScriptWords(u.in.Table)
	}
	return t.wordsForPages
}

func (u *memberUnits) Ratings(id uint32) rules.Ratings {
	m, i := u.member(id)
	if m == nil || m.UnitMember() {
		return rules.Ratings{}
	}
	r, c := mapload.TableRules(u.in.Table), u.card(i).Char
	values := [4]int32{int32(c.Body), int32(c.Reaction), int32(c.Mind), int32(c.Spirit)}
	own := memberStats(m)
	levels, female := m.Hero.Skill, m.Profile.Female
	source, stored := trainingHumanState(*m)
	if stored {
		female = rules.FemaleHeroTypeID(int32(source.TypeID))
		values = [4]int32{source.Body, source.Reaction, source.Mind, source.Spirit}
		for i := range levels {
			levels[i] = source.TrainedSkill(i)
		}
	}
	limits := r.StatCapBase(m.Mage, female)
	for i := range limits {
		if stored {
			limits[i] += source.Modifier.StatCap[i]
		} else {
			limits[i] += values[i] - own[i]
		}
	}
	return namedRatings(r.HeroRatings(m.Mage, values, limits, levels), u.in.Words.Engine)
}

func (u *memberUnits) Effects(uint32) []rules.UnitEffect { return nil }

func (u *memberUnits) holdings(ref rules.ItemRef) (h sim.Holdings) {
	id, cell := ref.Unit, ref.Cell != 0
	if ref.Word != "" {
		return sim.Holdings{Words: u.itemWords(), Spells: mapload.SpellGameOf(u.in.Table)}
	}
	m, i := u.member(id)
	if m == nil || !cell && !m.MainHero() {
		return h
	}
	if cached, ok := u.held[id]; ok {
		return cached
	}
	pack := u.pack(i)
	worn := mapload.MemberItemEquipment(*m, u.in.Table)
	h = sim.Holdings{Worn: &worn, Places: m.Positions, Pack: pack, Words: u.itemWords(), Spells: mapload.SpellGameOf(u.in.Table), Start: func() *sim.ItemInstance {
		shop := u.town.shopController
		code, ok := shop.shopWeaponFallbackCode(i)
		if !ok {
			return nil
		}
		item := mapload.MakeItem(code, u.in.Table)
		return &item
	}}
	h.Single = func(slot int, _ sim.ItemInstance) bool { return u.singleWorn(id, slot) }
	if u.held == nil {
		u.held = make(map[uint32]sim.Holdings)
	}
	u.held[id] = h
	return h
}

func (u *memberUnits) Catalogue() rules.ItemCatalogue { return u.itemWords() }

func (u *memberUnits) Items(id uint32, worn bool) int {
	return u.holdings(rules.ItemRef{Unit: id}).Items(worn)
}

func (u *memberUnits) Item(ref rules.ItemRef) rules.ItemFacts {
	return u.holdings(ref).Item(ref)
}

func (u *memberUnits) singleWorn(id uint32, slot int) bool {
	m, _ := u.member(id)
	if slot <= 0 || m == nil || !m.MainHero() {
		return false
	}
	if u.town == nil || u.town.sess == nil || u.town.sess.Town == nil || u.town.sess.Town.cityObjects == nil {
		return true
	}
	root, err := cityMutationParty(u.town.sess.Town.cityObjects, m.ID)
	if err != nil {
		return true
	}
	var node sim.SavedObjectID
	if slot <= sim.EquipSlots {
		node = root.Worn[slot-1]
	} else {
		for _, p := range m.Positions {
			if p.Slot == slot {
				node = p.Reference
			}
		}
	}
	if node == 0 {
		return true
	}
	g := u.town.sess.Town.cityObjects
	for _, owner := range g.Roots {
		if slices.Contains(owner.Pack, node) {
			count, err := u.town.cityShopNodeCount(node)
			return err == nil && count == 1
		}
	}
	return g.wornQuantity(node) == 1
}

func (u *memberUnits) ItemWord(ref rules.ItemRef) string {
	return u.holdings(ref).ItemWord(ref)
}

func (u *memberUnits) ItemKind(ref rules.ItemRef) (string, bool) {
	return u.holdings(ref).ItemKind(ref)
}

func (u *memberUnits) EnchantChoices(ref rules.ItemRef, replace uint8) []rules.EnchantChoice {
	return u.holdings(ref).EnchantChoices(ref, replace)
}

func (u *memberUnits) ItemEffects(ref rules.ItemRef) []rules.ItemEffect {
	return u.holdings(ref).ItemEffects(ref)
}

func (u *memberUnits) ItemName(ref rules.ItemRef) string {
	return shownItemName(u.holdings(ref).Thing(ref), u.in.Table, u.in.Words, headlessText(u.in.textSelector()))
}

func (u *memberUnits) CountItem(id uint32, word string) (int64, bool) {
	h := u.holdings(rules.ItemRef{Unit: id})
	h.Words = u.itemWords()
	return h.CountItem(word)
}

// HasRoom asks the pack as it is now, after what the press itself gave.
func (u *memberUnits) HasRoom(id uint32, word string) (fits, known bool) {
	t := u.town
	item, known := mapload.ItemByWord(word, u.in.Table)
	if !known || t == nil || id == 0 || uint64(id) > uint64(len(t.sess.Carried)) {
		return false, known
	}
	i := int(id - 1)
	if !sim.LifeStanding.Holds(int64(t.memberValues(t.sess.Carried[i], i).Hero.HP), 0, false) {
		return false, true
	}
	if profile := t.sess.partyItems(u.in.Table).profile; profile.kept != nil {
		if _, kept := profile.keptForm(item, u.in.Table); !kept {
			return false, true
		}
	}
	shop := t.memberShop(i)
	return shop.packHolds(len(shop.shopPackItemInstances()) + 1), true
}

// Cell refuses: a town has no map.
func (*memberUnits) Cell(rules.CellAsk) (rules.CellState, error) {
	return rules.CellState{}, rules.ErrNoMap
}

func (*memberUnits) UnitsNear(rules.UnitsAsk) ([]uint32, error) { return nil, rules.ErrNoMap }

func (*memberUnits) Players() ([]rules.Player, error) { return nil, rules.ErrNoMap }

func (*memberUnits) Relation(int64, int64) (rules.Relation, error) { return 0, rules.ErrNoMap }

func (*memberUnits) PlayerName(uint32) string { return "" }

func (u *memberUnits) Spell(id uint32, spell int) rules.BookSpell {
	m, _ := u.member(id)
	if m == nil {
		return rules.BookSpell{}
	}
	for _, rule := range mapload.SpellRules(u.in.Table) {
		if int(rule.ID) == spell {
			return sim.BookSpellFacts(mapload.SpellGameOf(u.in.Table), mapload.TableRules(u.in.Table), bookCaster(m, u.in.Table), rule)
		}
	}
	return rules.BookSpell{}
}

var _ modui.Units = (*memberUnits)(nil)
