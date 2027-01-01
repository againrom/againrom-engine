package game

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// modMarkName is a mod item's code under the set a save was written under.
type modMarkName struct {
	Code uint16 `json:"code"`
	Mod  string `json:"mod"`
	Key  string `json:"key"`
	// Own is the number of a material the mod adds, whose Code is 0.
	Own uint16 `json:"own,omitempty"`
}

// modMarkNames is every mod item of items by the code it has now.
func modMarkNames(items []mapload.ModItem) *[]modMarkName {
	names := make([]modMarkName, 0, len(items))
	for _, m := range items {
		names = append(names, modMarkName{Code: m.Code, Mod: m.Mod, Key: m.Key, Own: m.Own})
	}
	return &names
}

// recordCodes renames the item codes a save's records hold by number, from
// the codes of the set that wrote it to those of the active one, each item
// found by its mod and key (modItemByKey). rows lists what no mod declares.
type recordCodes struct {
	err   error
	names map[uint16]modMarkName
	byRow map[[2]int]modMarkName
	// owns are the mods' own materials by the numbers they had.
	owns   map[uint16]modMarkName
	items  []mapload.ModItem
	rows   []ui.ModMismatchRow
	layers map[[2]string][]ui.ModMismatchRow
	mods   modPresence
	// holder is whose record is read, nil where what it loses is not kept.
	holder *keptHolder
	things []keptThing
}

// A mark older than Coded names only its item objects and layers. Even an
// unchanged material number may need a new base in each record.
func movedCodes(mark modMark, items []mapload.ModItem, mods modPresence) *recordCodes {
	r := &recordCodes{names: map[uint16]modMarkName{}, byRow: map[[2]int]modMarkName{}, owns: map[uint16]modMarkName{}, items: items, mods: mods}
	add := func(code uint16, id, key string) {
		if key == "" {
			return
		}
		n := modMarkName{Code: code, Mod: id, Key: key}
		r.names[code] = n
		if c := data.ItemCode(code); c.Family().Equipment() {
			r.byRow[[2]int{c.B(), c.D()}] = n
		}
	}
	addOwn := func(number uint16, id, key string) {
		if _, named := r.owns[number]; number != 0 && !named {
			n := modMarkName{Own: number, Mod: id, Key: key}
			r.owns[number] = n
		}
	}
	if mark.Coded != nil {
		for _, n := range *mark.Coded {
			if n.Own == 0 {
				add(n.Code, n.Mod, n.Key)
			} else {
				addOwn(n.Own, n.Mod, n.Key)
			}
		}
	}
	for _, i := range mark.Items {
		add(i.Code, i.Mod, i.Key)
		addOwn(i.Own, i.MaterialMod, i.Material)
		r.material(i.Own)
	}
	for _, l := range mark.Positions {
		add(l.Code, l.Mod, l.Key)
		addOwn(l.Own, l.MaterialMod, l.Material)
		r.material(l.Own)
	}
	if len(r.names) == 0 && len(r.owns) == 0 {
		return nil
	}
	return r
}

func (r *recordCodes) named(old data.ItemCode) (modMarkItem, bool) {
	n, named := r.names[old.Word()]
	if !named && old.Family().Equipment() {
		n, named = r.byRow[[2]int{old.B(), old.D()}]
	}
	material, added := r.owns[old.Own()]
	return modMarkItem{Code: old.Word(), Row: uint8(old.D()), Mod: n.Mod, Key: n.Key, Own: material.Own, MaterialMod: material.Mod, Material: material.Key}, named || added
}

func (r *recordCodes) keep(it sim.ItemInstance, count uint32, slot int, place string) {
	mark, known := r.named(mapload.CodeOf(it))
	if r.holder == nil || it.Code == 0 || !known {
		return
	}
	thing, ok := bareThing(*r.holder, mark, r.mods, count, slot, place)
	if _, held := mark.now(r.items); !held && r.mods.off(mark.Mod) {
		thing, ok = newKeptThing(*r.holder, mark, it, count, slot, place), true
	}
	if ok {
		thing.at = len(r.things)
		r.things = append(r.things, thing)
	}
}

// keepMember is keep over the worn and carried things of m, each once: a
// record states them in several forms.
func (r *recordCodes) keepMember(m *mapload.PartyMember, marked bool) {
	for i, it := range m.WornItems {
		if it.Empty() {
			it = sim.PlainItem(m.Worn[i])
			if i == 0 {
				if w := capturePartyWeapon(*m, it).Fallback; w != nil {
					it = sim.PlainItem(w.Code.Word())
				}
			}
		}
		r.keep(it, 1, i+1, "")
	}
	items, codes := m.CarriedItems, m.Carried
	if c := m.Carry; c != nil {
		if c.OrderedStacks != nil {
			items, codes = nil, nil
		} else if len(c.ItemInstances)+len(c.Items) != 0 {
			items, codes = c.ItemInstances, c.Items
		}
		for _, s := range c.OrderedStacks {
			r.keep(s.Instance(), s.Count, 0, "")
		}
	}
	// The second game's bag has its items alone, with no list of codes.
	for i := range max(len(items), len(codes)) {
		if i < len(items) && (i >= len(codes) || items[i].Code == codes[i]) {
			r.keep(items[i], 1, 0, "")
		} else {
			r.keep(sim.PlainItem(codes[i]), 1, 0, "")
		}
	}
	if !marked {
		for _, p := range m.Positions {
			r.keep(p.Item, 1, 0, p.Key)
		}
	}
}

func (r *recordCodes) next(old data.ItemCode, who string, kind ui.ModMismatchKind) (data.ItemCode, bool) {
	mark, known := r.named(old)
	if !known {
		return old, true
	}
	r.material(old.Own())
	m, ok := mark.now(r.items)
	if !ok || kind == ui.ModMismatchLayer && m.Position.Key == "" {
		r.lost(modMarkName{Mod: mark.Mod, Key: mark.Key}, who, kind)
		return 0, false
	}
	return m.ItemCode(), true
}

func (r *recordCodes) lost(n modMarkName, who string, kind ui.ModMismatchKind) {
	row := ui.ModMismatchRow{Kind: kind, Who: who, Mod: n.Mod, What: n.Key}
	if kind == ui.ModMismatchMaterial && r.mods.off(n.Mod) {
		row.Fate = ui.ModFateKept
	}
	// Only a thing that is held reads as put away.
	if (kind == ui.ModMismatchItemPack || kind == ui.ModMismatchItemWorn) && r.holder != nil &&
		slices.ContainsFunc(r.things, func(v keptThing) bool { return v.who == who && v.Mod == n.Mod && v.Key == n.Key }) {
		row.Fate = ui.ModFateKept
	}
	if !slices.Contains(r.rows, row) {
		r.rows = append(r.rows, row)
	}
}

func ownMaterialNow(items []mapload.ModItem, modID, key string) mapload.ModItem {
	for _, m := range items {
		if m.Own != 0 && m.Mod == modID && m.Key == key {
			return m
		}
	}
	return mapload.ModItem{}
}

func (r *recordCodes) codes(list []uint16, items []sim.ItemInstance, who string, kind ui.ModMismatchKind) []uint16 {
	out := list[:0]
	for i, word := range list {
		c := data.ItemCode(word)
		if i < len(items) && items[i].Code == word {
			c = mapload.CodeOf(items[i])
		}
		if next, ok := r.next(c, who, kind); ok {
			out = append(out, next.Word())
		}
	}
	return out
}

func (r *recordCodes) instance(it *sim.ItemInstance, who string, kind ui.ModMismatchKind) {
	if next, ok := r.next(mapload.CodeOf(*it), who, kind); ok {
		recodeItem(it, next)
	} else {
		*it = sim.ItemInstance{}
	}
}

func (r *recordCodes) instances(list []sim.ItemInstance, who string) []sim.ItemInstance {
	out := list[:0]
	for _, it := range list {
		if r.instance(&it, who, ui.ModMismatchItemPack); it.Code != 0 {
			out = append(out, it)
		}
	}
	return out
}

func (r *recordCodes) equipment(worn *[sim.EquipSlots]sim.ItemInstance, codes *[sim.EquipSlots]uint16, who string) {
	for i := range sim.Worn(worn) {
		old := worn[i].Code
		r.instance(&worn[i], who, ui.ModMismatchItemWorn)
		if codes != nil {
			if codes[i] == old {
				codes[i] = worn[i].Code
			} else {
				next, _ := r.next(data.ItemCode(codes[i]), who, ui.ModMismatchItemWorn)
				codes[i] = next.Word()
			}
		}
	}
}

// weapon is w under its item's code and definition row now; nil where gone.
func (r *recordCodes) weapon(w *data.Weapon, who string) *data.Weapon {
	if w == nil {
		return nil
	}
	next, ok := r.next(w.Code, who, ui.ModMismatchItemWorn)
	if !ok {
		return nil
	}
	if next.D() != w.Code.D() {
		w.Row = int32(next.D())
	}
	w.Code = next
	return w
}

// member renames every item code of one party record. The mod mark places the
// worn positions of a marked one; of any other the record is the only holder.
func (r *recordCodes) member(p *currentPartyMember, marked bool) (layers []ui.ModMismatchRow) {
	if p == nil {
		return
	}
	who := p.heldName()
	listed := len(r.rows)
	if p.Member != nil {
		r.keepMember(p.Member, marked)
	}
	if w := p.Weapon; w != nil {
		w.Fallback = r.weapon(w.Fallback, who)
		next, _ := r.next(data.ItemCode(w.NameCode), who, ui.ModMismatchItemWorn)
		w.NameCode = next.Word()
	}
	m := p.Member
	if m == nil {
		p.HandSets = r.hands(p.HandSets, nil)
		// The items of such a record are document objects, which list their
		// own losses.
		r.rows = r.rows[:listed]
		r.template(p.Template, who)
		return
	}
	p.HandSets = r.hands(p.HandSets, memberPackUnits(*m))
	r.equipment(&m.WornItems, &m.Worn, who)
	m.Carried = r.codes(m.Carried, m.CarriedItems, who, ui.ModMismatchItemPack)
	m.CarriedItems = r.instances(m.CarriedItems, who)
	var positions []sim.Position
	var lost []sim.ItemInstance
	for _, p := range m.Positions {
		if r.instance(&p.Item, who, ui.ModMismatchItemWorn); p.Item.Code == 0 {
			continue
		}
		if item, ok := mapload.ModItemOf(r.items, mapload.CodeOf(p.Item)); ok && item.Position.Key == p.Key {
			p.Slot = item.Position.Slot
			positions = sim.WithPosition(positions, p)
		} else if !marked {
			lost = append(lost, p.Item)
			if ok {
				layers = append(layers, lostLayer(who, item.Mod, item.Key))
			}
		}
	}
	m.Positions = positions
	m.Weapon = r.weapon(m.Weapon, who)
	if h := m.OriginalHuman; h != nil {
		r.equipment(&h.Equipment, nil, who)
		h.Inventory = r.instances(h.Inventory, who)
		h.Weapon = r.weapon(h.Weapon, who)
	}
	if c := m.Carry; c != nil {
		c.Items = r.codes(c.Items, c.ItemInstances, who, ui.ModMismatchItemPack)
		c.ItemInstances = r.instances(c.ItemInstances, who)
		stacks := c.OrderedStacks[:0]
		for _, s := range c.OrderedStacks {
			if r.instance(&s.ItemInstance, who, ui.ModMismatchItemPack); s.Code != 0 {
				stacks = append(stacks, s)
			}
		}
		c.OrderedStacks = stacks
		r.equipment(&c.EquippedItems, &c.Equipped, who)
	}
	for _, x := range lost {
		packLostPosition(m, x)
	}
	return layers
}

// heldName is the name p has in the save: a member off the map has it in his
// own record.
func (p *currentPartyMember) heldName() string {
	if len(p.Name) != 0 || p.Template == nil {
		return string(p.Name)
	}
	r := p.Template.Records
	chars, err := sav.ReadDocumentCharacters(sav.DocumentData{Objects: r.Objects}, []archiveIndex{r.Actor})
	if err != nil || len(chars) != 1 {
		return ""
	}
	return chars[0].Character.Name
}

// template renames the codes and materials of items held by a member off
// this map.
func (r *recordCodes) template(t *currentPartyTemplate, names ...string) {
	if t == nil {
		return
	}
	who := ""
	if len(names) > 0 {
		who = names[0]
	}
	gone := map[archiveIndex]bool{}
	for i := range t.Records.Objects {
		o := &t.Records.Objects[i]
		if !savedItemClass(o.Class) {
			continue
		}
		value, err := savedStructureValue(o, "F40")
		if err != nil {
			continue
		}
		c := data.ItemCode(value)
		if v, err := savedItemRecord(&sav.DocumentData{Objects: t.Records.Objects}, archiveIndex(i+1)); err == nil {
			r.keep(v.Value.Instance(), v.Value.Count, 0, "")
		}
		next, ok := r.next(c, who, ui.ModMismatchItemPack)
		if !ok {
			gone[archiveIndex(i+1)] = true
			continue
		}
		savedObjectSetValue(o, "F40", uint32(next))
		if next.D() != c.D() && equipmentRecordClass(o.Class) {
			savedObjectSetValue(o, "T0C", uint32(next.D()))
		}
	}
	if r.err == nil {
		r.err = t.updateItems(gone)
	}
}

// shortcut renames the code and the own material inside an item cell's key
// (itemCastKey).
func (r *recordCodes) shortcut(q *currentQuickSpell) {
	field := func(name string) uint16 {
		_, rest, ok := strings.Cut(q.Item, name+":")
		if !ok {
			return 0
		}
		value, _, _ := strings.Cut(rest, ",")
		n, err := strconv.ParseUint(value, 0, 16)
		if err != nil {
			return 0
		}
		return uint16(n)
	}
	old := data.WideCode(field("Code"), field("Own"))
	if old.Word() == 0 {
		return
	}
	listed := len(r.rows)
	next, ok := r.next(old, "", ui.ModMismatchItemPack)
	if !ok {
		r.rows = r.rows[:listed]
		q.Item = ""
		return
	}
	if next.Word() != old.Word() {
		q.Item = strings.Replace(q.Item, fmt.Sprintf("Code:%#x,", old.Word()), fmt.Sprintf("Code:%#x,", next.Word()), 1)
	}
	if next.D() != old.D() {
		q.Item = strings.Replace(q.Item, fmt.Sprintf("DefinitionRow:%#x,", old.D()), fmt.Sprintf("DefinitionRow:%#x,", next.D()), 1)
	}
	if next.Own() != old.Own() {
		to := ""
		if next.Own() != 0 {
			to = fmt.Sprintf("Own:%#x, ", next.Own())
		}
		q.Item = strings.Replace(q.Item, fmt.Sprintf("Own:%#x, ", old.Own()), to, 1)
	}
}

func (a *currentActionData) needsItemTable() bool {
	legacy := func(row currentOwnedObject) bool {
		return row.Wide && row.WideWeight == 0 && row.WideEquipment == ([sim.ItemNumbers]int32{})
	}
	member := func(p currentPartyMember) bool {
		return p.Template != nil && slices.ContainsFunc(p.Template.Items, legacy)
	}
	return slices.ContainsFunc(a.Ownership, legacy) || slices.ContainsFunc(a.Party, member) || slices.ContainsFunc(a.Roster, member)
}

// rename applies r to the party records of doc's supplement: the party's own,
// each waiting guest's and the second campaign's. A waiting party's stash is
// a save with its own mark, renamed when it loads.
func (r *recordCodes) rename(doc *sav.DocumentData, a *currentActionData) error {
	if a == nil {
		return nil
	}
	live := map[sim.EntityID]bool{}
	if doc.Head.Mission != 0 {
		for _, b := range a.Bindings {
			if !b.Structure && !b.Missing {
				live[b.ID] = true
			}
		}
	}
	// kept reads one source of records, whose people can stand in another too.
	var kept []keptThing
	source := func(read func()) {
		r.things = nil
		read()
		kept, r.holder = keptUnion(kept, r.things), nil
	}
	hold := func(p *currentPartyMember, guest string) {
		m := mapload.PartyMember{}
		if p.Member != nil {
			m = *p.Member
		}
		m.ID = string(p.ID)
		r.holder = &keptHolder{Member: registryKey(m), Guest: guest, who: p.heldName()}
	}
	for _, rows := range [][]currentPartyMember{a.Party, a.Roster} {
		source(func() {
			for i := range rows {
				p := &rows[i]
				stands := p.Template == nil && live[p.Entity]
				if r.holder = nil; !stands {
					hold(p, "")
				}
				listed := len(r.rows)
				r.member(p, true)
				if stands {
					r.rows = r.rows[:listed]
				}
			}
		})
	}
	session := a.Session
	if t := a.Town; t != nil {
		session = t.Session
		if t.Bag != nil {
			source(func() {
				for i := range *t.Bag {
					hold(&(*t.Bag)[i], "")
					r.member(&(*t.Bag)[i], false)
				}
			})
		}
	}
	if s := session; s != nil {
		for g := s.Guest; g != nil; g = g.Previous {
			listed := len(r.rows)
			layers := r.member(g.Start, false)
			for i := range g.Party {
				layers = append(layers, r.member(&g.Party[i], false)...)
			}
			// On the map the guest's own unit is listed, as the party's are above.
			if g.Member != nil || doc.Head.Mission != 0 {
				r.rows = r.rows[:listed]
			}
			if g.Member != nil {
				source(func() {
					hold(g.Member, guestKey(g.Mod, g.Key))
					layers = r.member(g.Member, false)
				})
			}
			if len(layers) != 0 {
				if r.layers == nil {
					r.layers = make(map[[2]string][]ui.ModMismatchRow)
				}
				k := [2]string{g.Mod, g.Key}
				r.layers[k] = append(r.layers[k], layers...)
			}
		}
		if s.statesCampaign() {
			source(func() {
				for i := range s.Second.Party {
					if doc.Head.Mission == 0 {
						hold(&s.Second.Party[i], "")
					}
					r.member(&s.Second.Party[i], false)
				}
			})
		}
		kept := s.QuickSpells[:0]
		for _, q := range s.QuickSpells {
			r.shortcut(&q)
			if q.ID != 0 || q.Item != "" {
				kept = append(kept, q)
			}
		}
		s.QuickSpells = kept
	}
	r.things = kept
	if r.err != nil {
		return r.err
	}
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return sav.SetNativeActions(&doc.State, b)
}

// recordsNamed reports that another load order leaves the save's item codes
// matchable by name: its mark names every mod item, or it holds no record with item
// codes by number (a waiting guest's, the second campaign's).
func recordsNamed(saved []byte) bool {
	doc, err := sav.DecodeDocumentData(saved)
	if err != nil {
		return false
	}
	if mark, _, err := readModMark(doc); err == nil && mark.Coded != nil {
		return true
	}
	if doc.Head.Mission != 0 {
		return false
	}
	a, err := readCurrentActions(&doc)
	if a != nil && a.Town != nil {
		return err == nil && a.Town.Bag == nil && (a.Town.Session == nil || a.Town.Session.Guest == nil)
	}
	return err == nil && (a == nil || a.Session == nil || a.Session.Guest == nil && !a.Session.statesCampaign())
}

// moveRowCodes renames the item codes of the persons in rows. A person who
// stands has his things in the records, which list what is lost of them; of a
// member without a unit the row is the only holder.
func (l *modMarkLoad) moveRowCodes(rows *currentMissionRows) {
	r := l.codes
	if r == nil || rows == nil {
		return
	}
	listed := len(r.rows)
	r.holder = nil
	for _, list := range [][]currentMissionPerson{rows.Party, rows.Roster} {
		for i := range list {
			r.member(&list[i].Member, true)
		}
	}
	r.rows, r.things = r.rows[:listed], nil
	for i := range rows.Apart {
		p := &rows.Apart[i].Member
		if r.holder = nil; p.Template != nil {
			r.holder = &keptHolder{Member: string(p.ID), who: p.heldName()}
		}
		if r.member(p, true); p.Template == nil {
			r.rows = r.rows[:listed]
		}
		for _, row := range r.rows[listed:] {
			if !slices.Contains(l.records, row) {
				l.records = append(l.records, row)
			}
		}
		listed = len(r.rows)
	}
	r.holder, l.loss.kept.Things = nil, keptUnion(l.loss.kept.Things, r.things)
}
