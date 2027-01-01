package game

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/locale"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// missionNames identifies the map and saved mod operands.
type missionNames struct {
	Width     int                             `json:"width,omitempty"`
	Height    int                             `json:"height,omitempty"`
	Units     map[int]mapload.ModClassName    `json:"units,omitempty"`
	Buildings map[int]mapload.ModClassName    `json:"buildings,omitempty"`
	Things    map[uint16]mapload.ModClassName `json:"things,omitempty"`
	Aliases   map[uint16]data.ItemCode        `json:"aliases,omitempty"`
	Fields    []savedField                    `json:"fields,omitempty"`
	// Map is the mod whose map the mission plays, empty for the game's own;
	// absent from an older save.
	Map   *string `json:"map,omitempty"`
	bytes []byte
}

// savedField names a live setting or memory slot.
type savedField struct {
	Mod     string   `json:"mod,omitempty"`
	Key     string   `json:"key,omitempty"`
	Kind    string   `json:"kind,omitempty"`
	Choices []string `json:"choices,omitempty"`
	Hero    bool     `json:"hero,omitempty"`
	State   bool     `json:"state,omitempty"`
	Mission bool     `json:"mission,omitempty"`
}

func classNames(numbers map[int]keyStatement, creatures map[int]mapload.ModCreature, words map[string]string) map[int]mapload.ModClassName {
	if len(numbers) == 0 {
		return nil
	}
	rows := map[string]int{}
	for row, c := range creatures {
		rows[c.Key] = row
	}
	out := map[int]mapload.ModClassName{}
	for id, p := range numbers {
		out[id] = mapload.ModClassName{Mod: p.mod, Key: p.key, Row: rows[p.key], Name: words[p.key]}
	}
	return out
}

// classWords are the names of the classes rows state, by key: the text the row's
// mod has in lang under the name, else the name as written.
func classWords[R any](rows []R, lang string, of func(R) (head mod.RowHead, key, name string)) map[string]string {
	out, texts := map[string]string{}, map[string]func(string) (string, bool){}
	for _, r := range rows {
		head, key, name := of(r)
		if name == "" {
			continue
		}
		text, read := texts[head.Dir]
		if !read && head.Dir != "" {
			text, _ = mod.TextLookup(head.Dir, lang)
			texts[head.Dir] = text
		}
		if text != nil {
			if word, held := text(name); held {
				name = word
			}
		}
		out[key] = strings.TrimSpace(name)
	}
	return out
}

func (in *InstallResources) namesOfMission(ms *Mission) *missionNames {
	t := in.Table
	if ms.Map == nil || t == nil {
		return nil
	}
	m := t.Mods
	n := &missionNames{Width: ms.Map.Width, Height: ms.Map.Height, Units: m.UnitNames, Buildings: m.BuildingNames}
	aliases := ms.ownAliases
	if aliases == nil {
		aliases = mapload.OwnScriptItems(ms.Map, t)
	}
	if len(aliases) != 0 || len(m.Things.List()) != 0 {
		used := map[uint16]bool{}
		for _, c := range ms.World.Script().Checks() {
			if c.HasItem {
				used[c.Item] = true
			}
		}
		for _, c := range ms.World.Script().Instants() {
			if c.HasItem {
				used[c.Item] = true
			}
		}
		n.Things = map[uint16]mapload.ModClassName{}
		for face := range used {
			if x, ok := m.Things.Faced(data.ItemCode(face)); ok {
				n.Things[face] = mapload.ModClassName{Mod: x.Mod, Key: x.Key}
			}
		}
		n.Aliases = map[uint16]data.ItemCode{}
		for code, alias := range aliases {
			if used[alias] {
				n.Aliases[alias] = code
			}
		}
	}
	for _, f := range mapload.TableRules(t).LiveFields() {
		if f.Global != 0 {
			continue // the globals stand last and have a record of their own
		}
		n.Fields = append(n.Fields, savedField{Mod: f.Mod, Key: f.Key, Kind: liveRecord(f, f.Default).Kind,
			Choices: f.Choices, Hero: f.Hero, State: f.State, Mission: f.Mission})
	}
	return n
}

func (n *missionNames) used(doc *sav.DocumentData) *missionNames {
	if n == nil || len(n.Units)+len(n.Buildings) == 0 {
		return n
	}
	out := *n
	out.Units, out.Buildings = map[int]mapload.ModClassName{}, map[int]mapload.ModClassName{}
	a, _ := readCurrentActions(doc)
	visitMissionClasses(doc, a, nil, func(s classSite) {
		from, to := n.Units, out.Units
		if s.building {
			from, to = n.Buildings, out.Buildings
		}
		if name, ok := from[s.id]; ok {
			to[s.id] = name
		}
	})
	return &out
}

// visitMissionClasses includes classes held outside the map: in the actions
// leaf a, or in the rows of a file without an engine document.
func visitMissionClasses(doc *sav.DocumentData, a *currentActionData, rows *currentMissionRows, visit func(classSite)) {
	if doc != nil {
		visitClasses(doc, visit)
	}
	unit := func(id *int32) {
		if id != nil && *id > 0 {
			visit(classSite{id: int(*id), object: -1, set: func(n, _ int) { *id = int32(n) }})
		}
	}
	person := func(p *currentPartyMember) {
		if p.Template != nil {
			visitClasses(&sav.DocumentData{Objects: p.Template.Records.Objects}, func(s classSite) {
				s.object = -1
				visit(s)
			})
		}
		if m := p.Member; m != nil && m.UnitMember() && m.Class > 0 {
			visit(classSite{id: int(m.Class), row: int(m.DefinitionRow), object: -1, set: func(n, row int) {
				m.Class, m.DefinitionRow = int32(n), uint16(row)
			}})
		}
	}
	runtime := func(t *sim.ActorRuntimeType) {
		if t == nil {
			return
		}
		visit(classSite{id: int(t.Wire), object: -1, set: func(n, _ int) { t.Wire = uint16(n) }})
		visit(classSite{id: int(t.Value), object: -1, set: func(n, _ int) { t.Value = int32(n) }, revert: func() { t.Value = int32(t.Wire) }})
	}
	order := func(v *sim.ActorContinuation) {
		if c := v.Current; c != nil {
			unit(c.Class)
		}
	}
	if rows != nil {
		for i := range rows.Kinds {
			unit(rows.Kinds[i].Kind.Class)
			runtime(rows.Kinds[i].Kind.Values.RuntimeType)
		}
		for _, list := range [][]currentMissionPerson{rows.Party, rows.Roster} {
			for i := range list {
				person(&list[i].Member)
			}
		}
		for i := range rows.Apart {
			person(&rows.Apart[i].Member)
		}
	}
	for v := range savedOrders(a, rows) {
		order(v)
	}
	if a == nil {
		return
	}
	for _, list := range [][]currentPartyMember{a.Party, a.Roster} {
		for i := range list {
			person(&list[i])
		}
	}
	if a.Policy != nil && a.Policy.Ghost != nil {
		unit(&a.Policy.Ghost.TypeID)
		unit(&a.Policy.Ghost.Class)
	}
	for _, v := range a.Values {
		runtime(v.RuntimeType)
	}
	for i := range a.DepartedBodies {
		unit(&a.DepartedBodies[i].TypeID)
		unit(&a.DepartedBodies[i].Class)
	}
}

func visitClasses(doc *sav.DocumentData, visit func(classSite)) {
	for i := range doc.Objects {
		o := &doc.Objects[i]
		s := classSite{object: i}
		put := func(name string, n int) { _ = savedStructureSetValue(o, name, uint32(n)) }
		switch o.Class {
		case "Unit", "Human", "Humanoid":
			id, _ := savedStructureValue(o, "T0E")
			s.id = int(id)
			if o.Class == "Unit" {
				row, _ := savedStructureValue(o, "T0C")
				s.row = int(row)
			}
			s.set = func(id, row int) {
				put("T0E", id)
				if o.Class == "Unit" {
					put("T0C", row)
				}
			}
		case "Building", "Shop", "Tavern", "Inn", "Pointer", "Outpost":
			id, _ := savedStructureValue(o, "B40")
			s.building, s.id = true, int(id)
			s.set = func(n, _ int) {
				for _, name := range []string{"T0C", "T0E"} {
					if v, err := savedStructureValue(o, name); err == nil && v == id {
						put(name, n)
					}
				}
				put("B40", n)
			}
		default:
			continue
		}
		visit(s)
	}
}

func missionWords(selector int) words.Book {
	l, _ := locale.BySelector(selector)
	return words.For(l.Code)
}

// readyGoneSpells takes the spells no mod brings now out of what the save
// states, before a World is built from it.
func (src *originalSource) readyGoneSpells(in originalInstall) error {
	doc := src.populationDocument().whole()
	if doc == nil || !src.mods.changed {
		return nil
	}
	if spells := (townSpells{game: mapload.SpellGameOf(in.table), gone: goneSpells(in.table)}); spells.gone != 0 {
		return src.takeSavedSpells(doc, spells)
	}
	return nil
}

func (in originalInstall) missingClass(building bool, id, row int) bool {
	if in.table == nil || id == 0 {
		return false
	}
	if building {
		return in.structures != nil && !sim.BehaviourStructureKind(uint16(id)) && (id >= len(in.structures.Classes) || in.structures.Classes[id] == nil) && (in.table.Buildings == nil || id >= in.table.Buildings.Len())
	}
	if row == 0 || in.units == nil || in.table.Units == nil || in.units.Classes[int32(id)] != nil {
		return false
	}
	for i := 0; i < in.table.Units.Len(); i++ {
		if key, _, ok := data.UnitKeyPair(in.table.Units.EntryParams(i)); ok && int(key) == id {
			return false
		}
	}
	return true
}

// savedMap is the names the save's map opens under, with its bytes where
// another mod replaces that map now. A save that does not name the owner was
// made on the game's own map, unless it was made under the mod whose map plays
// now.
func (src *originalSource) savedMap(in *InstallResources, selector int) (*missionNames, error) {
	names, missions := src.mods.names, tableMissions(in.Table)
	id := newMissionIdentity(src.campaign.mission, src.guest, missions)
	now, owner := id.mapOwner(), ""
	if of := src.mods.mapOf; of != nil {
		owner = *of
	} else if id.own != nil || src.mods.loss.mods.saw[now] {
		owner = now
	}
	if owner == now {
		return names, nil
	}
	out := missionNames{Map: &owner}
	if names != nil {
		out = *names
		out.Map = &owner
	}
	if address, _ := MissionMap(id.played); owner == "" {
		out.bytes, _ = in.Archives.Containers.ReadInstalled(address)
	}
	for _, m := range missions.Covered {
		if m.Mod == owner && m.Number == id.played {
			out.bytes = slices.Clone(m.MapBytes)
		}
	}
	if len(out.bytes) == 0 {
		return nil, fmt.Errorf(missionWords(selector).Text("load.mods.map"), cmp.Or(owner, now))
	}
	return &out, nil
}

func (l *missionLoss) numbered() { l.add(ui.ModMismatchRow{Kind: ui.ModMismatchNumber}) }

func (r *recordCodes) program(p *currentScriptProgram, n *missionNames, ctx mapload.ModContext, l *modMarkLoad) {
	if p == nil {
		return
	}
	translate := func(v uint16) uint16 {
		if n != nil {
			if name, ok := n.Things[v]; ok {
				if x, ok := ctx.Things.Named(name.Key); ok && x.Mod == name.Mod {
					return uint16(x.Face)
				}
				r.lost(modMarkName{Mod: name.Mod, Key: name.Key}, "", ui.ModMismatchTrigger)
				return 0
			}
			if old, ok := n.Aliases[v]; ok {
				code, found := r.next(old, "", ui.ModMismatchTrigger)
				if !found || code.Own() == 0 {
					return code.Word()
				}
				if l.aliases == nil {
					l.aliases = map[data.ItemCode]uint16{}
				}
				if alias, ok := l.aliases[code]; ok {
					return alias
				}
				l.aliases[code] = v
				return v
			}
		} else if _, ok := ctx.Things.Faced(data.ItemCode(v)); ok || data.ItemCode(v).B() == 15 {
			l.loss.numbered()
			return v
		}
		code, _ := r.next(data.ItemCode(v), "", ui.ModMismatchTrigger)
		return code.Word()
	}
	for i, c := range p.Checks {
		if c.HasItem {
			p.Checks[i].Item = translate(c.Item)
			if c.Item != 0 && p.Checks[i].Item == 0 {
				p.Checks[i].HasItem = false
			}
		}
	}
	for i, c := range p.Instants {
		if c.HasItem {
			p.Instants[i].Item = translate(c.Item)
			if c.Item != 0 && p.Instants[i].Item == 0 {
				p.Instants[i].HasItem = false
			}
		}
	}
	kept := p.Registers[:0]
	for _, v := range p.Registers {
		if next, ok := r.next(data.ItemCode(v.Code), "", ui.ModMismatchTrigger); ok {
			v.Code = next.Word()
			kept = append(kept, v)
		}
	}
	p.Registers = kept
}

func (l *missionLoss) changedSettings(mark modMark, ctx mapload.ModContext) {
	kinds := map[[2]string]string{}
	for _, m := range ctx.Set.Mods {
		for _, v := range m.Settings {
			kinds[[2]string{m.ID, v.Key}] = v.Value.Kind.String()
		}
	}
	for _, m := range mark.Mods {
		if l.mods.off(m.ID) {
			continue
		}
		for _, v := range m.Settings {
			if v.Kind != kinds[[2]string{m.ID, v.Key}] {
				l.add(resetSetting(m.ID, v.Key))
			}
		}
	}
}

func resetSetting(id, key string) ui.ModMismatchRow {
	return ui.ModMismatchRow{Kind: ui.ModMismatchReset, Mod: id, Setting: key}
}

func (l *missionLoss) settings(mark modMark, a *currentActionData, skills sim.Rules) error {
	active := skills.LiveFields()
	var err error
	bind := func(field, value *int32, hero, command bool) bool {
		if mark.Mission == nil {
			l.add(ui.ModMismatchRow{Kind: ui.ModMismatchUnnamedSettings})
			return false
		}
		fields := mark.Mission.Fields
		if *field < 0 || int(*field) >= len(fields) {
			err = fmt.Errorf("unknown live setting %d", *field)
			return false
		}
		old := fields[*field]
		if l.mods.off(old.Mod) {
			return false
		}
		if old.State || old.Mission || command && old.Hero != hero {
			l.add(resetSetting(old.Mod, old.Key))
			return false
		}
		for i, f := range active {
			if f.State || f.Mod != old.Mod || f.Key != old.Key {
				continue
			}
			if f.Hero != old.Hero || liveRecord(f, f.Default).Kind != old.Kind {
				break
			}
			if len(old.Choices) != 0 {
				if *value < 0 || int(*value) >= len(old.Choices) {
					break
				}
				*value = int32(slices.Index(f.Choices, old.Choices[*value]))
			}
			if *value < f.Min || *value > f.Max {
				break
			}
			*field = int32(i)
			return command || *value != f.Default
		}
		l.add(resetSetting(old.Mod, old.Key))
		return false
	}
	l.fields = mark.Mission != nil
	kept := a.LiveSettings[:0]
	for _, v := range a.LiveSettings {
		if l.fields && v.Field >= 0 && int(v.Field) < len(mark.Mission.Fields) {
			if f := mark.Mission.Fields[v.Field]; l.mods.off(f.Mod) && (len(f.Choices) == 0 || v.Value >= 0 && int(v.Value) < len(f.Choices)) {
				s := savedLive{currentState: currentState{Mod: f.Mod,
					SettingRecord: liveRecord(rules.LiveField{Key: f.Key, Boolean: f.Kind == mod.KindBool.String(), Choices: f.Choices}, v.Value)}}
				if f.Hero {
					s.Actor = &v.Actor
				}
				l.live = append(l.live, s)
				continue
			}
		}
		if bind(&v.Field, &v.Value, false, false) {
			kept = append(kept, v)
		}
	}
	a.LiveSettings = kept
	a.State = slices.DeleteFunc(a.State, func(v currentState) bool {
		if l.mods.off(v.Mod) {
			l.live = append(l.live, savedLive{currentState: v, state: true})
			return true
		}
		field, _, ok := recordField(skills, v.Mod, v.SettingRecord, true, v.Actor != nil, v.Mission)
		if field < 0 {
			l.add(resetSetting(v.Mod, v.Key))
		}
		return !ok
	})
	if q := a.Pending; q != nil {
		out := q.Commands[:0]
		for _, row := range q.Commands {
			c := &row.Command
			if c.Kind == sim.KindModPress {
				order, ok := rules.ReadPress(c.Text)
				if knows := skills.Decision(rules.Pressing).Knows; !ok || knows == nil || !knows(order) {
					l.add(ui.ModMismatchRow{Kind: ui.ModMismatchPress, Mod: order.Mod, Setting: order.Page})
					continue
				}
			}
			if (c.Kind == sim.KindModSetting || c.Kind == sim.KindHeroSetting) && !bind(&c.X, &c.Y, c.Kind == sim.KindHeroSetting, true) {
				continue
			}
			out = append(out, row)
		}
		q.Commands = out
	}
	return err
}

func (r *recordCodes) material(own uint16) {
	if n, ok := r.owns[own]; ok && ownMaterialNow(r.items, n.Mod, n.Key).Own == 0 {
		r.lost(n, "", ui.ModMismatchMaterial)
	}
}

func recodeItem(it *sim.ItemInstance, next data.ItemCode) {
	if next.D() != data.ItemCode(it.Code).D() && it.SourceEquipment.Class != 0 {
		it.SourceEquipment.DefinitionRow = uint8(next.D())
		if it.NativeRecord != nil {
			it.NativeRecord.Token.T0C = uint8(next.D())
		}
	}
	it.Code, it.Own = next.Word(), next.Own()
}

func (t *currentPartyTemplate) updateItems(gone map[archiveIndex]bool) error {
	if len(gone) != 0 {
		if t.Records.Actor == 0 || int(t.Records.Actor) > len(t.Records.Objects) {
			return fmt.Errorf("invalid template actor")
		}
		o := &t.Records.Objects[t.Records.Actor-1]
		for _, s := range o.RefSlots {
			if s.Name == "Inventory" {
				kept := s.Objects[:0]
				remap := map[uint32]uint32{}
				for i, ref := range s.Objects {
					if !gone[ref] {
						remap[uint32(i)] = uint32(len(kept))
						kept = append(kept, ref)
					}
				}
				eq := t.Equipment[:0]
				for _, v := range t.Equipment {
					if k, ok := remap[v.Inventory]; ok {
						v.Inventory = k
						eq = append(eq, v)
					}
				}
				t.Equipment = eq
				if len(eq) == 0 {
					t.PackAbsent = false
				}
				savedObjectSetRefs(o, s.Name, kept, true)
			} else {
				for i, ref := range s.Objects {
					if gone[ref] {
						s.Objects[i] = 0
					}
				}
			}
		}
		fragment, perm, err := sav.PruneDocumentFragment(t.Records)
		if err != nil {
			return err
		}
		t.Records = fragment
		out := t.Items[:0]
		for _, v := range t.Items {
			if int(v.Object) >= len(perm) {
				return fmt.Errorf("invalid template item")
			}
			if v.Object = perm[v.Object]; v.Object != 0 {
				out = append(out, v)
			}
		}
		t.Items = out
	}
	doc := sav.DocumentData{Objects: t.Records.Objects}
	for i := range t.Items {
		v := &t.Items[i]
		if v.DefinitionRow != nil && v.Object != 0 && int(v.Object) <= len(doc.Objects) {
			row, _ := savedStructureValue(&doc.Objects[v.Object-1], "T0C")
			*v.DefinitionRow = uint8(row)
		}
		if err := captureCurrentItemAbsence(&doc, v); err != nil {
			return err
		}
	}
	return nil
}

func (r *recordCodes) quiet(word uint16) (uint16, bool) {
	n := len(r.rows)
	code, ok := r.next(data.ItemCode(word), "", ui.ModMismatchItemPack)
	r.rows = r.rows[:n]
	return code.Word(), ok
}

// held is the code now of a thing an action has in hand, without a row.
func (r *recordCodes) held(it sim.ItemInstance) (data.ItemCode, bool) {
	n := len(r.rows)
	code, ok := r.next(mapload.CodeOf(it), "", ui.ModMismatchTrigger)
	r.rows = r.rows[:n]
	return code, ok
}

// reserve notes a thing an action has in hand and no mod holds: the World takes
// it with the action (takeLeftThings).
func (r *recordCodes) reserve(l *modMarkLoad, id sim.SavedObjectID, it *sim.ItemInstance) {
	if slices.ContainsFunc(l.loss.reserved, func(v reservedThing) bool { return v.id == id }) {
		it.Own = 0
		return
	}
	name, _ := r.named(mapload.CodeOf(*it))
	l.loss.reserved = append(l.loss.reserved, reservedThing{id: id, item: it.Clone(),
		modMarkItem: modMarkItem{Mod: name.Mod, Key: name.Key, Code: it.Code, Own: it.Own, Row: uint8(data.ItemCode(it.Code).D())}})
	it.Own = 0
}

func (r *recordCodes) mission(doc *sav.DocumentData, a *currentActionData, mark modMark, ctx mapload.ModContext, skills sim.Rules, l *modMarkLoad) error {
	if a == nil || doc.Head.Mission == 0 {
		return nil
	}
	if err := l.loss.settings(mark, a, skills); err != nil {
		return err
	}
	r.program(a.Program, mark.Mission, ctx, l)
	capXP := skills.SkillXP(skills.SkillCap())
	for _, v := range a.Values {
		if v.UnitXP != nil {
			for j := 1; j < len(v.UnitXP); j++ {
				v.UnitXP[j] = min(v.UnitXP[j], capXP)
			}
		}
	}
	if p := a.Policy; p != nil && p.ItemWeights != nil {
		out := (*p.ItemWeights)[:0]
		for _, v := range *p.ItemWeights {
			next, ok := r.quiet(v.Code)
			if !ok {
				continue
			}
			if v.Code != next && v.Constructor.Class != 0 {
				v.Constructor.DefinitionRow = uint8(data.ItemCode(next).D())
			}
			v.Code = next
			out = append(out, v)
		}
		slices.SortFunc(out, func(a, b sim.ItemWeight) int { return cmp.Compare(a.Code, b.Code) })
		*p.ItemWeights = out
	}
	hands := a.HandSets[:0]
	for _, v := range a.HandSets {
		if next, ok := r.quiet(v.Code); ok {
			v.Code = next
			hands = append(hands, v)
		}
	}
	a.HandSets = hands
	old := map[archiveIndex]modMarkItem{}
	for _, v := range mark.Items {
		old[archiveIndex(v.Object+1)] = v
	}
	commands := map[uint32]uint32{}
	move := func(it sim.ItemInstance, next data.ItemCode) {
		if a.Pending == nil {
			return
		}
		var c sim.Command
		for range 2 {
			before := c.ForItem(it).Item
			after := it
			after.Code, after.Own = next.Word(), next.Own()
			commands[before] = c.ForItem(after).Item
			if next == 0 {
				commands[before] = 0
			}
			it.ObjectID = 0
		}
	}
	slots := map[int32]int32{}
	for _, v := range mark.Positions {
		next, ok := v.now(ctx.Items)
		if ok && next.Position.Key == v.Position.Key {
			slots[int32(v.Position.Slot)] = int32(next.Position.Slot)
		}
		move(v.Position.Item, next.ItemCode())
	}
	for i := range a.Ownership {
		row := &a.Ownership[i]
		if row.Kind != 1 {
			continue
		}
		if row.Item != nil && !row.Retired {
			v := &row.Item.Value.ItemInstance
			if k := slices.IndexFunc(mark.Positions, func(p modMarkPosition) bool { return p.Position.Reference == row.ID }); k >= 0 {
				if next, ok := mark.Positions[k].now(ctx.Items); ok {
					recodeItem(v, next.ItemCode())
				}
			} else if next, ok := r.held(*v); ok {
				recodeItem(v, next)
			} else {
				r.reserve(l, row.ID, v)
			}
		}
		if m, ok := old[row.Object]; ok && !row.Retired {
			v, err := savedItemRecord(doc, row.Object)
			if err != nil {
				return err
			}
			it := v.Value.Instance()
			it.ObjectID, it.Code, it.Own = row.ID, m.Code, m.Own
			next, _ := m.now(ctx.Items)
			move(it, next.ItemCode())
			if row.DefinitionRow != nil {
				*row.DefinitionRow = v.Value.SourceEquipment.DefinitionRow
			}
			if row.TokenRow != nil && *row.TokenRow == m.Row {
				*row.TokenRow = v.Token.T0C
			}
			if err := captureCurrentItemAbsence(doc, row); err != nil {
				return err
			}
		}
	}
	for i := range a.Actions.Scrolls {
		it := &a.Actions.Scrolls[i].Item
		if next, ok := r.held(*it); ok {
			recodeItem(it, next)
		} else {
			r.reserve(l, it.ObjectID, it)
		}
	}
	if q := a.Pending; q != nil {
		out := q.Commands[:0]
		for _, v := range q.Commands {
			c := &v.Command
			if next, ok := commands[c.Item]; ok {
				if next == 0 {
					continue
				}
				c.Item = next
			}
			switch c.Kind {
			case sim.KindEquip:
				if c.Y > sim.EquipSlots {
					c.Y = slots[c.Y]
					if c.Y == 0 {
						continue
					}
				}
			case sim.KindUnequip:
				if c.X > sim.EquipSlots {
					c.X = slots[c.X]
					if c.X == 0 {
						continue
					}
				}
			case sim.KindDropWorn:
				if c.Spell > sim.EquipSlots {
					c.Spell = uint16(slots[int32(c.Spell)])
					if c.Spell == 0 {
						continue
					}
				}
			}
			out = append(out, v)
		}
		q.Commands = out
	}
	return nil
}

// missionLoadError is a refusal still to be put in the player's words; mod is
// empty where the word names none.
type missionLoadError struct{ word, name, mod string }

func (e missionLoadError) Error() string {
	return strings.TrimSpace(e.word + " " + e.name + " " + e.mod)
}

func (e missionLoadError) localized(selector int) error {
	if e.mod != "" {
		return fmt.Errorf(missionWords(selector).Text(e.word), e.name, e.mod)
	}
	return fmt.Errorf(missionWords(selector).Text(e.word), e.name)
}

// missionLoss tracks removals until the world can name their holders.
type missionLoss struct {
	modTownLoss
	places map[archiveIndex][]sim.LoadedPlace
	gone   []modMarkItem
	// bare are the things that stand without their own material, by object.
	bare    []keptThing
	holders []holderLoss
	// things are the stacks of gone by their document objects, live the
	// settings and memory of mods that are off, as the mission held them.
	things map[int]sim.ItemStack
	live   []savedLive
	// fields is a save that names its live fields; ids are its actors by
	// their saved numbers.
	fields bool
	ids    map[sim.EntityID]sim.EntityID
	// books are the spells of the books and scrolls among gone, by object.
	books  map[int]uint16
	spells townSpells
	// ending are the spells in flight, at work or under way that no mod brings.
	ending uint32
	// reserved are the gone things of actions, objects the ids of the others.
	reserved []reservedThing
	objects  map[archiveIndex]sim.SavedObjectID
	// left are the names of the units taken off the map, numbers the ones the
	// returning units take, goal a check of the script that names a gone unit.
	left    map[sim.EntityID]string
	numbers map[int]sim.EntityID
	goal    bool
}

type reservedThing struct {
	id sim.SavedObjectID
	modMarkItem
	item sim.ItemInstance
}

type savedLive struct {
	currentState
	state bool
}

// holderLoss is what unit id, or the cell ground, lost or got back. Unit 0 is
// a unit, so ground alone tells what lay on the ground. place is a worn slot, a
// pack's element past packPlace, or one of the two that follow the things.
type holderLoss struct {
	id     sim.EntityID
	ground *[2]int32
	place  int
	row    ui.ModMismatchRow
	thing  *keptThing
	spell  *keptSpell
}

const (
	packPlace  = 1 << 16
	spellPlace = 1 << 30
	backPlace  = spellPlace + 1
)

// byHolder orders the losses as the window lists them and the save keeps them:
// the party in its order, other units, then the ground, each from the first of
// its things. They were taken from the last.
func (l *missionLoss) byHolder(party []sim.EntityID) {
	key := func(v holderLoss) []int {
		if v.ground != nil {
			return []int{len(party) + 1, int(v.ground[1]), int(v.ground[0]), v.place}
		}
		if i := slices.Index(party, v.id); i >= 0 {
			return []int{i, 0, 0, v.place}
		}
		return []int{len(party), int(v.id), 0, v.place}
	}
	slices.SortStableFunc(l.holders, func(a, b holderLoss) int { return slices.Compare(key(a), key(b)) })
}

func (l *missionLoss) remember(ref archiveIndex, p sim.LoadedPlace) {
	if _, ok := l.places[ref]; ok {
		l.places[ref] = append(l.places[ref], p)
	}
}

func (l originalLoad) currentActions() error {
	loss := &l.src.mods.loss
	if len(l.src.mods.gone)+len(loss.bare) > 0 {
		loss.gone = l.src.mods.gone
		loss.places = map[archiveIndex][]sim.LoadedPlace{}
		for _, v := range loss.gone {
			loss.places[archiveIndex(v.Object+1)] = nil
		}
		for _, v := range loss.bare {
			loss.places[archiveIndex(v.Object+1)] = nil
		}
	}
	if len(loss.gone)+len(loss.bare)+len(loss.live)+len(l.src.mods.classes) != 0 || !l.src.mods.kept.empty() {
		l.ms.modLoss = loss
	}
	if err := restoreOriginalActions(l.ms, l.in.table); err != nil {
		if e, ok := err.(missionLoadError); ok {
			return e.localized(l.in.selector)
		}
		return err
	}
	l.ms.modLoss = nil
	return nil
}

func (l *missionLoss) locations(w *sim.World, objects map[sim.SavedObjectID]archiveIndex) {
	g := w.SavedObjects()
	if g == nil {
		return
	}
	l.objects = map[archiveIndex]sim.SavedObjectID{}
	for id, ref := range objects {
		if _, ok := l.places[ref]; ok {
			l.objects[ref] = id
		}
	}
	sacks := map[sim.SavedObjectID]sim.Sack{}
	for _, s := range w.Sacks() {
		sacks[s.ObjectID] = s
	}
	counts := map[sim.SavedObjectID]int{}
	for _, it := range g.Items {
		counts[it.ID] = int(it.Value.Count)
	}
	for _, root := range g.ItemRoots {
		if root.Owner.Kind == sim.SavedOwnerActorWorn {
			l.remember(objects[root.ID], sim.LoadedPlace{SavedItemLocation: sim.SavedItemLocation{Owner: root.Owner}})
		}
	}
	for _, c := range g.Containers {
		at := 0
		for i, id := range c.Items {
			p := sim.LoadedPlace{SavedItemLocation: sim.SavedItemLocation{Owner: c.Owner, Index: uint32(i)}}
			if c.Owner.Kind == sim.SavedOwnerSack {
				s := sacks[c.Owner.Object]
				p.X, p.Y, p.Index, p.Count = s.X, s.Y, uint32(at), counts[id]
				at += max(1, p.Count)
			}
			l.remember(objects[id], p)
		}
	}
}

func (l *missionLoss) remove(w *sim.World, a *currentActionData, ids map[sim.EntityID]sim.EntityID) {
	l.ids = ids
	for _, v := range l.bare {
		if places := l.places[archiveIndex(v.Object+1)]; len(places) != 0 {
			p := places[0]
			v.Object, v.Slot = 0, int(p.Owner.Slot)
			held := holderLoss{id: p.Owner.Entity, place: cmp.Or(v.Slot, packPlace+int(p.Index)), row: v.materialRow(ui.ModFateKept), thing: &v}
			if p.Owner.Kind == sim.SavedOwnerSack {
				v.Ground = &[2]int32{p.X, p.Y}
				v.Slot, held.ground = 0, v.Ground
			}
			l.holders = append(l.holders, held)
		}
	}
	l.bare = nil
	type removal struct {
		p sim.LoadedPlace
		m modMarkItem
	}
	var list []removal
	for _, m := range l.gone {
		places := l.places[archiveIndex(m.Object+1)]
		if len(places) == 0 {
			if l.books[m.Object] != 0 {
				// No holder has it: it stays an object of the save.
				continue
			}
			w.DropLoadedObject(l.objects[archiveIndex(m.Object+1)])
			l.unheld(m)
			continue
		}
		for _, p := range places {
			list = append(list, removal{p, m})
		}
	}
	slices.SortStableFunc(list, func(a, b removal) int { return cmp.Compare(b.p.Index, a.p.Index) })
	for _, v := range list {
		p, m := v.p, v.m
		held := holderLoss{id: p.Owner.Entity, place: packPlace + int(p.Index)}
		if p.Owner.Kind == sim.SavedOwnerSack {
			held.ground = &[2]int32{p.X, p.Y}
		} else if p.Owner.Slot != 0 {
			held.place = int(p.Owner.Slot)
		}
		if !w.RemoveLoadedItem(p) {
			l.unheld(m)
			continue
		}
		row := ui.ModMismatchRow{Kind: ui.ModMismatchItemPack, Mod: m.Mod, What: m.label()}
		var thing *keptThing
		if l.mods.off(m.Mod) {
			row.Fate = ui.ModFateKept
			st := l.things[m.Object]
			t := newKeptThing(keptHolder{}, m, st.ItemInstance, st.Count, int(p.Owner.Slot), "")
			thing = &t
		}
		book := l.books[m.Object]
		if book != 0 {
			row = l.spells.row(int(book), l.spellFate())
			if st := l.things[m.Object]; row.Fate == ui.ModFateKept {
				thing = l.spells.book(l.mods, st, book)
				thing.Slot = int(p.Owner.Slot)
			}
		}
		if thing != nil && held.ground != nil {
			thing.Slot, thing.Ground = 0, held.ground
		}
		switch {
		case book != 0 && (held.ground != nil || p.Owner.Slot != 0):
		case held.ground != nil:
			row.Kind = ui.ModMismatchGround
		case p.Owner.Slot != 0:
			row.Kind = ui.ModMismatchItemWorn
		case !p.Body && a != nil:
			for i, h := range a.HandSets {
				if id, ok := ids[h.Actor]; ok && id == p.Owner.Entity && h.Pack > int32(p.Index) {
					a.HandSets[i].Pack--
				}
			}
		}
		held.row, held.thing = row, thing
		l.holders = append(l.holders, held)
	}
	l.gone = nil
}

// bareLayers notes the worn things of marks that stand without their own
// material on unit id.
func (l originalLoad) bareLayers(id sim.EntityID, marks []modMarkPosition) {
	loss := &l.src.mods.loss
	for _, p := range marks {
		if v, ok := p.bare(loss.mods); ok {
			loss.holders = append(loss.holders, holderLoss{id: id, place: p.Position.Slot, row: v.materialRow(ui.ModFateKept), thing: &v})
		}
	}
}

func (l originalLoad) packLayers(id sim.EntityID, body bool, off []modMarkPosition, items []mapload.ModItem) {
	for _, v := range off {
		pos := v.Position
		next, keep := v.now(items)
		row, thing := v.lost(l.src.mods.loss.mods)
		if !keep {
			row.Kind = ui.ModMismatchItemWorn
		}
		l.src.mods.loss.holders = append(l.src.mods.loss.holders, holderLoss{id: id, place: pos.Slot, row: row, thing: thing})
		if keep {
			pos.Item = pos.Item.WithInnMarked(v.Marked)
			recodeItem(&pos.Item, next.ItemCode())
		}
		if !l.ms.World.RemoveLoadedPosition(id, body, pos, keep) {
			l.src.mods.loss.unheld(v.modMarkItem)
		}
	}
}

func (mw *mapWorld) holderName(id sim.EntityID, selector int) string {
	var class string
	if e, ok := mw.world.Entity(id); ok {
		class = sourceActorDefinitionName(mw.mission.table, e.SourceBinding)
	} else {
		for _, b := range mw.world.DeadBodies() {
			if b.ID == id && b.Body != nil {
				class = sourceActorDefinitionName(mw.mission.table, b.Body.SourceBinding)
				break
			}
		}
	}
	member := mw.mission.state.Start.Roster[id].Name
	if p := mw.missionPartyMember(id); p != nil {
		member = p.Name
	}
	for _, raw := range []string{mw.shownName(id), member, class} {
		name := strings.TrimSpace(asciiLabel([]byte(raw), selector))
		if _, err := strconv.Atoi(name); name != "" && err != nil {
			return name
		}
	}
	return missionWords(selector).Text("load.mods.unit")
}

func (src *originalSource) missionRows(mw *mapWorld, selector int) []ui.ModMismatchRow {
	packed := missionPackedRows(mw, selector)
	l := &src.mods.loss
	ms := mw.mission.state
	l.byHolder(mw.mission.ids)
	if src.mods.changed {
		l.keep(mw, src.campaign.town, src.campaign.mission)
	}
	for _, r := range src.mods.records {
		l.add(r)
	}
	for _, r := range src.mods.dropped {
		l.add(r)
	}
	for _, v := range l.holders {
		row := v.row
		switch {
		case row.Kind == ui.ModMismatchGround || row.Kind == ui.ModMismatchMaterial:
		case v.ground != nil:
			row.Who = missionWords(selector).Text("load.mods.on_ground")
		case l.left[v.id] != "":
			row.Who = l.left[v.id]
		default:
			row.Who = mw.holderName(v.id, selector)
		}
		l.add(row)
	}
	if len(src.mods.lowered) > 0 {
		party := map[int]*mapload.PartyMember{}
		for object, id := range src.objectActors(ms) {
			party[object] = mw.missionPartyMember(id)
		}
		for _, s := range src.mods.lowered {
			if p := party[s.Object]; p != nil {
				l.skill(p, s)
			}
		}
	}
	last := missionWords(selector).Text("load.mods.on_ground")
	names := make([]string, len(mw.mission.party))
	for i, id := range mw.mission.ids[:min(len(names), len(mw.mission.ids))] {
		names[i] = mw.holderName(id, selector)
	}
	return append(rowsByHolder(l.rows, func(row ui.ModMismatchRow) int {
		if row.Kind == ui.ModMismatchGround || row.Who == last {
			return len(names) + 1
		}
		i := slices.Index(names, row.Who)
		if i < 0 {
			i = slices.IndexFunc(mw.mission.party, func(p mapload.PartyMember) bool { return row.Who != "" && p.Name == row.Who })
		}
		if i < 0 {
			return len(names)
		}
		return i
	}), packed...)
}

// rowsByHolder puts the rows of one holder together, in the order of rank and
// then as they came. Rows that name no holder stay where they are.
func rowsByHolder(rows []ui.ModMismatchRow, rank func(ui.ModMismatchRow) int) []ui.ModMismatchRow {
	var at []int
	var held []ui.ModMismatchRow
	for i, row := range rows {
		if namesHolder(row.Kind) || row.Kind == ui.ModMismatchGround {
			at, held = append(at, i), append(held, row)
		}
	}
	slices.SortStableFunc(held, func(a, b ui.ModMismatchRow) int { return cmp.Compare(rank(a), rank(b)) })
	out := slices.Clone(rows)
	for k, i := range at {
		out[i] = held[k]
	}
	return out
}

func namesHolder(k ui.ModMismatchKind) bool {
	switch k {
	case ui.ModMismatchItemPack, ui.ModMismatchItemWorn, ui.ModMismatchLayer, ui.ModMismatchSkill, ui.ModMismatchSpell:
		return true
	}
	return false
}

// changedMap discards placements whose unit ID changed class.
func (src *originalSource) changedMap(m *alm.Map) {
	classes := map[uint16]uint16{}
	for _, a := range src.graph.Actors {
		if a.CurrentEntity && a.MapUnitID != 0 {
			classes[a.MapUnitID] = a.TypeID
		}
	}
	mapload.WithdrawUnits(m, func(u alm.Unit) bool { class, ok := classes[u.UnitID]; return ok && int32(class) != int32(u.ClassID) })
}
