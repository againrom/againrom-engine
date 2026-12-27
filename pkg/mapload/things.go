package mapload

import (
	"fmt"
	"hash/fnv"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// Thing is a finished thing a mod names (DIV-7155): one item code with its
// effects. An item equal to it in both is that thing, so a save needs nothing
// of its own to hold one.
type Thing struct {
	Mod, Key string
	Code     data.ItemCode
	Effects  []sim.ItemEffect
	// Price is the price its author sets, 0 for the one the game counts.
	Price int32
	// Name is the shown name in the install's bytes.
	Name string
	// Face is a code of the thing's base row no item has: the thing's name and
	// pictures lie under it, and a map or its script names the thing by it.
	Face data.ItemCode
}

// Things are the things of a mod set. A nil Things holds none.
type Things struct {
	list []Thing
	key  map[string]int
	face map[data.ItemCode]int
	code map[data.ItemCode][]int
	// shown is the thing of each shown name, -1 for a name two things have.
	shown map[string]int
}

// List is the things in load order.
func (s *Things) List() []Thing {
	if s == nil {
		return nil
	}
	return s.list
}

// Named is the thing keyed key.
func (s *Things) Named(key string) (Thing, bool) {
	if s == nil {
		return Thing{}, false
	}
	i, ok := s.key[key]
	if !ok {
		return Thing{}, false
	}
	return s.list[i], true
}

// Faced is the thing whose face code is.
func (s *Things) Faced(code data.ItemCode) (Thing, bool) {
	if s == nil {
		return Thing{}, false
	}
	i, ok := s.face[code]
	if !ok {
		return Thing{}, false
	}
	return s.list[i], true
}

// of is the thing an item with code and effects is.
func (s *Things) of(code data.ItemCode, effects []sim.ItemEffect) (Thing, bool) {
	if s == nil {
		return Thing{}, false
	}
	for _, i := range s.code[code] {
		if slices.Equal(s.list[i].Effects, effects) {
			return s.list[i], true
		}
	}
	return Thing{}, false
}

// Add adds x, refusing a second thing of one code and effects: an item could
// not tell them apart. Its face is place number, 1 to mod.ThingNumbers, among
// the tiers no item has; 0 takes the place its key alone gives, so that no
// other thing moves it, and a taken place is refused. free reports a code
// nothing uses.
func (s *Things) Add(x Thing, number int, free func(data.ItemCode) bool) (Thing, error) {
	if twin, ok := s.of(x.Code, x.Effects); ok {
		return x, fmt.Errorf("it is the same thing as %q: the same base, tier, material, bonuses and spell", twin.Key)
	}
	if number == 0 {
		h := fnv.New32a()
		_, _ = h.Write([]byte(x.Key))
		number = int(h.Sum32()%mod.ThingNumbers) + 1
	}
	x.Face = x.Code.Unused(number - 1)
	if i, taken := s.face[x.Face]; taken {
		return x, fmt.Errorf("%q and %q (mod %q) are things of one base with one number, %d; write number = 1 to %d in the row of one of them, a number no other thing of this base has",
			x.Key, s.list[i].Key, s.list[i].Mod, number, mod.ThingNumbers)
	}
	if !free(x.Face) {
		return x, fmt.Errorf("the game itself uses number %d of its base; write number = 1 to %d in the row, another one", number, mod.ThingNumbers)
	}
	if s.key == nil {
		s.key, s.face, s.code, s.shown = map[string]int{}, map[data.ItemCode]int{}, map[data.ItemCode][]int{}, map[string]int{}
	}
	i := len(s.list)
	s.list = append(s.list, x)
	s.key[x.Key], s.face[x.Face], s.code[x.Code] = i, i, append(s.code[x.Code], i)
	if _, twice := s.shown[x.Name]; twice {
		i = -1
	}
	s.shown[x.Name] = i
	return x, nil
}

// thingByName is the thing name gives, by its key or by its shown name. A
// name of the item tables stays theirs, so that a thing's shown name changes
// no row of the install, and a name two things show gives neither.
func thingByName(name string, t *Table) (Thing, bool) {
	if t == nil || t.Mods.Things == nil {
		return Thing{}, false
	}
	if x, ok := t.Mods.Things.Named(name); ok {
		return x, true
	}
	i, ok := t.Mods.Things.shown[t.installText(name)]
	if !ok || i < 0 || tableNames(name, t) {
		return Thing{}, false
	}
	return t.Mods.Things.list[i], true
}

// tableNames reports a name one of the item tables has.
func tableNames(name string, t *Table) bool {
	if MagicItemRowByName(t, name) != 0 {
		return true
	}
	if shapes, materials, weapons, ok := t.items(); ok {
		if _, err := data.ResolveWeapon(name, shapes, materials, weapons); err == nil {
			return true
		}
	}
	if shapes, materials, shields, ok := t.shieldItems(); ok {
		if _, err := data.ResolveShield(name, shapes, materials, shields); err == nil {
			return true
		}
	}
	if shapes, materials, armors, ok := t.armorItems(); ok {
		if _, err := data.ResolveArmor(name, shapes, materials, armors); err == nil {
			return true
		}
	}
	return false
}

// installText is s, a text of a mod's file or one already in the install's
// bytes, in the install's bytes.
func (t *Table) installText(s string) string {
	if t.EncodeName == nil {
		return s
	}
	return t.EncodeName(s)
}

// itemHead is an item name's head with its effects. For a thing's name the
// head is empty and code is the thing's.
func itemHead(cell string, t *Table) (head string, code data.ItemCode, effects []sim.ItemEffect, err error) {
	if x, ok := thingByName(cell, t); ok {
		return "", x.Code, slices.Clone(x.Effects), nil
	}
	head, effects, _, err = ParseItemCell(cell, t)
	return head, 0, effects, err
}

// ItemFace is the code an item's name and pictures lie under: its thing's
// face, else its own code.
func ItemFace(t *Table, item sim.ItemInstance) data.ItemCode {
	if t != nil {
		if x, ok := t.Mods.Things.of(CodeOf(item), item.Effects); ok {
			return x.Face
		}
	}
	return CodeOf(item)
}

// WithFaces is eq whose slots show the faces of the worn items.
func WithFaces(eq data.Equipment, worn [sim.EquipSlots]sim.ItemInstance, t *Table) data.Equipment {
	for i, item := range sim.Worn(&worn) {
		if code, _ := eq.Code(i + 1); code == CodeOf(item) {
			eq.SetFace(i+1, ItemFace(t, item))
		}
	}
	return eq
}

// PartyDoll is EquipmentFromParty as the member's figure shows it.
func PartyDoll(p PartyMember, t *Table) data.Equipment {
	return WithFaces(EquipmentFromParty(p), MemberItemEquipment(p, t), t)
}

// thingPrice is the price the author of the item's thing set.
func thingPrice(code data.ItemCode, effects []sim.ItemEffect, t *Table) (int32, bool) {
	if t == nil {
		return 0, false
	}
	x, ok := t.Mods.Things.of(code, effects)
	return x.Price, ok && x.Price != 0
}

// declareScriptItems tells w which items the things' faces, the codes of
// OwnScriptItems and the potion rows are, so that m's script gives, takes and
// asks for a thing and an item of an own material, and a potion it or the inn
// gives holds its row's effects.
func declareScriptItems(w *sim.World, m *alm.Map, t *Table) {
	if t == nil {
		return
	}
	items := map[uint16]sim.ItemInstance{}
	if t.MagicItems != nil {
		for row := 1; row < min(t.MagicItems.Len(), 256); row++ {
			code := uint16(0x0e00 | row)
			if item := ItemInstanceFromCode(code, t); item.Kind == 3 && len(item.Effects) != 0 {
				items[code] = item
			}
		}
	}
	for _, x := range t.Mods.Things.List() {
		items[uint16(x.Face)] = ItemInstanceFromCode(uint16(x.Face), t)
	}
	for code, held := range OwnScriptItems(m, t) {
		items[held] = MakeItem(code, t)
	}
	if len(items) == 0 {
		return
	}
	w.DeclareScriptItems(items)
}

// The bounds of a thing's bonuses. A statistic, a protection or a skill is a
// signed byte in play and stops at 100; every other number is a signed word in
// a save.
const (
	maxStatBonus = 100
	maxWordBonus = 32767
)

// wornBonus reports an effect kind that does something on a worn item and its
// bound. The others are an item's price, what a potion restores once, an
// aggregate no worn item adds, or a spell, which has keys of its own.
func wornBonus(kind uint8) (most int64, ok bool) {
	switch {
	case kind >= 2 && kind <= 5, kind >= 21 && kind <= 25, kind >= 27 && kind <= 31, kind >= 33 && kind <= 37:
		return maxStatBonus, true
	case kind == 7, kind == 8, kind >= 10 && kind <= 19, kind == 49:
		return maxWordBonus, true
	case shopstock.Ranged(kind):
		return 255, true
	}
	return 0, false
}

func bonusNames() string {
	var names []string
	for name, kind := range effectKinds {
		if _, ok := wornBonus(kind); ok {
			names = append(names, name)
		}
	}
	slices.SortFunc(names, func(a, b string) int { return int(effectKinds[a]) - int(effectKinds[b]) })
	return strings.Join(names, ", ")
}

// ThingEffects is a thing's effects: its spell, then its bonuses as they are
// written, which is the order a map's item record holds them in. A chance of
// 0 or 100 is a spell every blow casts.
func ThingEffects(bonus, spell string, power, chance int, t *Table) ([]sim.ItemEffect, error) {
	var out []sim.ItemEffect
	if spell != "" {
		id, ok := SpellIDByToken(t, spell)
		if !ok {
			return nil, fmt.Errorf("spell %q is not a spell of this game", spell)
		}
		out = append(out, sim.ItemEffect{Kind: shopstock.CastKind, Operand: shopstock.PackCast(shopstock.WithCastChance(id, chance), int32(power))})
	}
	if bonus == "" {
		return out, nil
	}
	for _, raw := range strings.Split(bonus, ",") {
		name, value, _ := strings.Cut(raw, "=")
		name, value = strings.ToLower(strings.TrimSpace(name)), strings.TrimSpace(value)
		kind := effectKinds[name]
		most, ok := wornBonus(kind)
		if !ok {
			return nil, fmt.Errorf("bonus %q: a thing takes %s; a spell, its power and the price are keys of the row", name, bonusNames())
		}
		if shopstock.Ranged(kind) {
			low, high, _ := strings.Cut(value, "-")
			lo, errLo := strconv.ParseInt(low, 10, 32)
			hi, errHi := strconv.ParseInt(high, 10, 32)
			if errLo != nil || errHi != nil || lo < 0 || hi < lo || hi > most {
				return nil, fmt.Errorf("bonus %s=%s: write low-high, from 0 to %d, low not above high", name, value, most)
			}
		} else if n, err := strconv.ParseInt(value, 10, 64); err != nil || n < -most || n > most || n == 0 {
			return nil, fmt.Errorf("bonus %s=%s: use a whole number from -%d to %d, not 0", name, value, most, most)
		}
		effect, ok, err := parseItemEffect(kind, value, t)
		if err != nil || !ok {
			return nil, fmt.Errorf("bonus %s=%s: not a value the game reads", name, value)
		}
		out = append(out, effect)
	}
	return out, nil
}
