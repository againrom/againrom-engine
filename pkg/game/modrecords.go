package game

import (
	"encoding/json"
	"fmt"
	"slices"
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
	names map[uint16]modMarkName
	byRow map[[2]int]modMarkName
	// owns are the mods' own materials by the numbers they had.
	owns  map[uint16]modMarkName
	items []mapload.ModItem
	rows  []ui.ModMismatchRow
}

// movedCodes is the renaming mark asks under items; nil where every code it
// names is still its item's. A save older than mark.Coded names the codes of
// its item objects and layers alone. A material no active mod adds is listed.
func movedCodes(mark modMark, items []mapload.ModItem) *recordCodes {
	r := &recordCodes{names: map[uint16]modMarkName{}, byRow: map[[2]int]modMarkName{}, owns: map[uint16]modMarkName{}, items: items}
	moved := false
	add := func(code, own uint16, id, key string) {
		if key == "" {
			return
		}
		n := modMarkName{Code: code, Mod: id, Key: key, Own: own}
		r.names[code] = n
		if c := data.ItemCode(code); c.Family().Equipment() {
			r.byRow[[2]int{c.B(), c.D()}] = n
		}
		if m, ok := modItemByKey(items, id, key, code, own != 0); !ok || m.Code != code {
			moved = true
		}
	}
	addOwn := func(number uint16, id, key string) {
		if number != 0 {
			n := modMarkName{Own: number, Mod: id, Key: key}
			r.owns[number] = n
			now := ownNumberNow(items, id, key)
			if moved = moved || now != number; now == 0 {
				r.lost(n, "", ui.ModMismatchMaterial)
			}
		}
	}
	if mark.Coded != nil {
		for _, n := range *mark.Coded {
			if addOwn(n.Own, n.Mod, n.Key); n.Own == 0 {
				add(n.Code, 0, n.Mod, n.Key)
			}
		}
	}
	for _, i := range mark.Items {
		add(i.Code, i.Own, i.Mod, i.Key)
		addOwn(i.Own, i.MaterialMod, i.Material)
	}
	for _, l := range mark.Layers {
		add(l.Code, 0, l.Mod, l.Key)
	}
	if !moved {
		return nil
	}
	return r
}

// code is the code old is now; 0 and false where no active mod declares its
// item, which is listed as lost by who.
func (r *recordCodes) code(old uint16, who string, kind ui.ModMismatchKind) (uint16, bool) {
	n, named := r.names[old]
	own := n.Own != 0
	if !named && len(r.owns) > 0 {
		c := data.ItemCode(old)
		n, named = r.byRow[[2]int{c.B(), c.D()}]
		own = named
	}
	if !named {
		return old, true
	}
	m, ok := modItemByKey(r.items, n.Mod, n.Key, old, own)
	if !ok {
		r.lost(n, who, kind)
		return 0, false
	}
	return m.Code, true
}

func (r *recordCodes) lost(n modMarkName, who string, kind ui.ModMismatchKind) {
	row := ui.ModMismatchRow{Kind: kind, Who: who, Mod: n.Mod, What: n.Key}
	if !slices.Contains(r.rows, row) {
		r.rows = append(r.rows, row)
	}
}

// own is the number a mod's own material has now; 0 where no active mod adds
// it: its items are the base's then.
func (r *recordCodes) own(old uint16) uint16 {
	if n, named := r.owns[old]; named {
		return ownNumberNow(r.items, n.Mod, n.Key)
	}
	return old
}

// ownNumberNow is the number the mod's own material of a key has; 0 for none.
func ownNumberNow(items []mapload.ModItem, modID, key string) uint16 {
	for _, m := range items {
		if m.Own != 0 && m.Mod == modID && m.Key == key {
			return m.Own
		}
	}
	return 0
}

func (r *recordCodes) codes(list []uint16, who string, kind ui.ModMismatchKind) []uint16 {
	out := list[:0]
	for _, c := range list {
		if next, ok := r.code(c, who, kind); ok {
			out = append(out, next)
		}
	}
	return out
}

func (r *recordCodes) instance(it *sim.ItemInstance, who string, kind ui.ModMismatchKind) {
	if next, ok := r.code(it.Code, who, kind); ok {
		if next != it.Code && it.SourceEquipment.Class != 0 {
			it.SourceEquipment.DefinitionRow = uint8(data.ItemCode(next).D())
		}
		it.Code, it.Own = next, r.own(it.Own)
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
	for i := range worn {
		if codes != nil {
			codes[i], _ = r.code(codes[i], who, ui.ModMismatchItemWorn)
		}
		r.instance(&worn[i], who, ui.ModMismatchItemWorn)
	}
}

// weapon is w under its item's code and definition row now; nil where gone.
func (r *recordCodes) weapon(w *data.Weapon, who string) *data.Weapon {
	if w == nil {
		return nil
	}
	old := w.Code.Word()
	next, ok := r.code(old, who, ui.ModMismatchItemWorn)
	if !ok {
		return nil
	}
	w.Code = data.WideCode(next, r.own(w.Code.Own()))
	if next != old {
		w.Row = int32(w.Code.D())
	}
	return w
}

// member renames every item code of one party record.
func (r *recordCodes) member(p *currentPartyMember) {
	if p == nil {
		return
	}
	who := string(p.Name)
	listed := len(r.rows)
	if w := p.Weapon; w != nil {
		w.Fallback = r.weapon(w.Fallback, who)
		w.NameCode, _ = r.code(w.NameCode, who, ui.ModMismatchItemWorn)
	}
	m := p.Member
	if m == nil {
		// The items of such a record are document objects, which list their
		// own losses.
		r.rows = r.rows[:listed]
		r.template(p.Template)
		return
	}
	r.equipment(&m.WornItems, &m.Worn, who)
	m.Carried = r.codes(m.Carried, who, ui.ModMismatchItemPack)
	m.CarriedItems = r.instances(m.CarriedItems, who)
	m.Layers = r.codes(m.Layers, who, ui.ModMismatchLayer)
	m.Weapon = r.weapon(m.Weapon, who)
	if h := m.OriginalHuman; h != nil {
		r.equipment(&h.Equipment, nil, who)
		h.Inventory = r.instances(h.Inventory, who)
		h.Weapon = r.weapon(h.Weapon, who)
	}
	if c := m.Carry; c != nil {
		c.Items = r.codes(c.Items, who, ui.ModMismatchItemPack)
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
}

// template renames the codes and materials of items held by a member off
// this map.
func (r *recordCodes) template(t *currentPartyTemplate) {
	if t == nil {
		return
	}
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
		next, ok := r.code(c.Word(), "", ui.ModMismatchItemPack)
		if !ok {
			continue
		}
		savedObjectSetValue(o, "F40", uint32(data.WideCode(next, r.own(c.Own()))))
		if next != c.Word() && equipmentRecordClass(o.Class) {
			savedObjectSetValue(o, "T0C", uint32(data.ItemCode(next).D()))
		}
	}
}

// shortcut renames the code and the own material inside an item cell's key
// (itemCastKey).
func (r *recordCodes) shortcut(q *currentQuickSpell) {
	for old, n := range r.owns {
		if from := fmt.Sprintf("Own:%#x, ", old); strings.Contains(q.Item, from) {
			to := ""
			if now := ownNumberNow(r.items, n.Mod, n.Key); now != 0 {
				to = fmt.Sprintf("Own:%#x, ", now)
			}
			q.Item = strings.Replace(q.Item, from, to, 1)
			break
		}
	}
	for old, n := range r.names {
		if m, ok := modItemByKey(r.items, n.Mod, n.Key, old, n.Own != 0); ok {
			from := fmt.Sprintf("Code:%#x,", old)
			if strings.Contains(q.Item, from) {
				q.Item = strings.Replace(q.Item, from, fmt.Sprintf("Code:%#x,", m.Code), 1)
				return
			}
		}
	}
}

// rename applies r to the party records of doc's supplement: the party's own,
// each waiting guest's and the second campaign's. A waiting party's stash is
// a save with its own mark, renamed when it loads.
func (r *recordCodes) rename(doc *sav.DocumentData) error {
	a, err := readCurrentActions(doc)
	if err != nil || a == nil {
		return err
	}
	for _, rows := range [][]currentPartyMember{a.Party, a.Roster} {
		for i := range rows {
			r.member(&rows[i])
		}
	}
	if s := a.Session; s != nil {
		for g := s.Guest; g != nil; g = g.Previous {
			r.member(g.Start)
			r.member(g.Member)
			for i := range g.Party {
				r.member(&g.Party[i])
			}
		}
		if s.statesCampaign() {
			for i := range s.Second.Party {
				r.member(&s.Second.Party[i])
			}
		}
		for i := range s.QuickSpells {
			r.shortcut(&s.QuickSpells[i])
		}
	}
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return sav.SetNativeActions(&doc.State, b)
}

// recordsNamed reports that another load order leaves the save's item codes
// matchable: its mark names every mod item, or it holds no record with item
// codes by number (a waiting guest's, the second campaign's).
func recordsNamed(saved []byte) bool {
	doc, err := sav.DecodeDocumentData(saved)
	if err != nil {
		return false
	}
	if mark, _, err := readModMark(doc); err == nil && mark.Coded != nil {
		return true
	}
	a, err := readCurrentActions(&doc)
	return err == nil && (a == nil || a.Session == nil || a.Session.Guest == nil && !a.Session.statesCampaign())
}
