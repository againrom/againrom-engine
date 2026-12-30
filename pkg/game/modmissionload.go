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
	"againrom/pkg/rules"
	"againrom/pkg/savedclass"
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

func classNames(numbers map[int]keyStatement, creatures map[int]mapload.ModCreature) map[int]mapload.ModClassName {
	if len(numbers) == 0 {
		return nil
	}
	rows := map[string]int{}
	for row, c := range creatures {
		rows[c.Key] = row
	}
	out := map[int]mapload.ModClassName{}
	for id, p := range numbers {
		out[id] = mapload.ModClassName{Mod: p.mod, Key: p.key, Row: rows[p.key]}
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
	visitMissionClasses(doc, a, func(building bool, id, row int) {
		from, to := n.Units, out.Units
		if building {
			from, to = n.Buildings, out.Buildings
		}
		if name, ok := from[id]; ok {
			to[id] = name
		}
	})
	return &out
}

// visitMissionClasses includes classes held outside the map.
func visitMissionClasses(doc *sav.DocumentData, a *currentActionData, visit func(bool, int, int)) {
	visitClasses(doc, visit)
	if a == nil {
		return
	}
	for _, rows := range [][]currentPartyMember{a.Party, a.Roster} {
		for _, p := range rows {
			if p.Template != nil {
				visitClasses(&sav.DocumentData{Objects: p.Template.Records.Objects}, visit)
			}
		}
	}
	unit := func(id int32) {
		if id > 0 {
			visit(false, int(id), 0)
		}
	}
	if a.Policy != nil && a.Policy.Ghost != nil {
		unit(a.Policy.Ghost.TypeID)
		unit(a.Policy.Ghost.Class)
	}
	for _, v := range a.Values {
		if v.RuntimeType != nil {
			unit(int32(v.RuntimeType.Wire))
			unit(v.RuntimeType.Value)
		}
	}
	for _, e := range a.DepartedBodies {
		unit(e.TypeID)
		unit(e.Class)
	}
	for _, list := range [][]sim.ActorContinuation{a.Actions.Actors, a.Held} {
		for _, v := range list {
			if c := v.Current; c != nil && c.Class != nil {
				unit(*c.Class)
			}
		}
	}
}

func visitClasses(doc *sav.DocumentData, visit func(bool, int, int)) {
	for i := range doc.Objects {
		o := &doc.Objects[i]
		switch o.Class {
		case "Unit", "Human", "Humanoid":
			id, _ := savedStructureValue(o, "T0E")
			row, _ := savedStructureValue(o, "T0C")
			if o.Class != "Unit" {
				row = 0
			}
			visit(false, int(id), int(row))
		case "Building", "Shop", "Tavern", "Inn", "Pointer", "Outpost":
			id, _ := savedStructureValue(o, "B40")
			visit(true, int(id), 0)
		}
	}
}

func missionWords(selector int) words.Book {
	l, _ := locale.BySelector(selector)
	return words.For(l.Code)
}

func (src *originalSource) checkMissionMods(in originalInstall) error {
	l := &src.mods
	state := src.populationDocument()
	if state == nil {
		return nil
	}
	doc := state.Document
	if !l.changed || doc == nil {
		return nil
	}
	m := tableModContext(in.table)
	var problem error
	visitMissionClasses(doc, src.campaign.actions, func(building bool, id, row int) {
		if problem != nil {
			return
		}
		now := m.UnitNames
		if building {
			now = m.BuildingNames
		}
		active, added := now[id]
		if n := l.names; n != nil {
			old := n.Units
			if building {
				old = n.Buildings
			}
			if name, ok := old[id]; ok && (name != active || !building && row != 0 && row != name.Row) {
				problem = fmt.Errorf(missionWords(in.selector).Text("load.mods.moved_class"), name.Mod, name.Key)
			}
		} else if added {
			l.loss.numbered()
		} else if in.missingClass(building, id, row) {
			problem = fmt.Errorf(missionWords(in.selector).Text("load.mods.no_class"), id)
		}
	})
	if problem != nil {
		return problem
	}
	if gone := goneSpells(in.table); gone != 0 {
		held := missionHeldSpells(doc, src.campaign.actions, gone, in.table)
		for _, actor := range src.graph.Actors {
			held |= 1<<actor.CommandAutoSpell | 1<<actor.PreparedSpellID()
		}
		for i := 1; i < sim.SpellIDLimit; i++ {
			if held&gone&(1<<i) != 0 {
				spell, _ := rules.GameSpellOf(mapload.SpellGameOf(in.table), i)
				return fmt.Errorf(missionWords(in.selector).Text("load.mods.no_spell"), spell.Name)
			}
		}
	}
	return l.loss.takeWaitingLoss(src, in.table, townSpells{})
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
	kept := a.LiveSettings[:0]
	for _, v := range a.LiveSettings {
		if bind(&v.Field, &v.Value, false, false) {
			kept = append(kept, v)
		}
	}
	a.LiveSettings = kept
	a.State = slices.DeleteFunc(a.State, func(v currentState) bool {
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
			if (c.Kind == sim.KindModSetting || c.Kind == sim.KindHeroSetting) && !bind(&c.X, &c.Y, c.Kind == sim.KindHeroSetting, true) {
				continue
			}
			out = append(out, row)
		}
		q.Commands = out
	}
	return err
}

func missionHeldSpells(doc *sav.DocumentData, a *currentActionData, gone uint32, t *mapload.Table) (mask uint32) {
	add := func(id uint32) { mask |= uint32(1) << id }
	auto := func(list sim.AutoSpells) {
		for _, id := range list.IDs() {
			add(uint32(id))
		}
	}
	spells := townSpells{game: mapload.SpellGameOf(t), gone: gone}
	for i := range doc.Objects {
		o := &doc.Objects[i]
		switch o.Class {
		case "Spell":
			id, _ := savedStructureValue(o, "S08")
			add(id)
		case savedclass.SpellEffectName, savedclass.PointEffectName, savedclass.AreaEffectName, savedclass.SpellTransportName:
			id, _ := savedStructureValue(o, "T0C")
			add(id)
		case savedclass.EffectName:
			id, _ := savedStructureValue(o, "E0C")
			add(id)
		case "Item":
			if v, err := savedItemRecord(doc, archiveIndex(i+1)); err == nil {
				add(uint32(spells.itemSpell(v.Value.Instance())))
			}
		}
	}
	if a == nil {
		return
	}
	for _, v := range a.Values {
		mask |= v.ExtraSpells
	}
	for _, e := range a.DepartedBodies {
		mask |= e.KnownSpells
		auto(e.AutoSpells)
		add(uint32(e.WeaponSpell))
	}
	for _, list := range [][]sim.ActorContinuation{a.Actions.Actors, a.Held} {
		for _, v := range list {
			auto(v.AutoSpells)
			add(uint32(v.PendingOrder.Spell))
			if c := v.Current; c != nil {
				add(uint32(c.AdmittedBookSpell))
				add(uint32(c.WeaponSpell))
				add(uint32(c.HeldCastSpell))
				add(uint32(c.SpellFXSpell))
			}
		}
	}
	for _, v := range a.Actions.Books {
		add(uint32(v.Spell))
	}
	for _, v := range a.Actions.Scripts {
		add(uint32(v.Spell))
	}
	for _, v := range a.Actions.Scrolls {
		add(uint32(spells.itemSpell(v.Item)))
	}
	for _, v := range a.Actions.EffectCasters {
		add(uint32(v.Spell))
	}
	for _, v := range a.BuildingCasters {
		add(uint32(v.Spell))
	}
	for _, v := range a.Runs {
		add(uint32(v.Spell))
	}
	for _, list := range [][]currentPartyMember{a.Party, a.Roster} {
		for _, v := range list {
			if v.Member != nil {
				mask |= v.Member.KnownSpells
				auto(v.Member.AutoSpells)
			}
			if v.Policy != nil {
				auto(v.Policy.AutoSpells)
			}
			if v.Template != nil {
				if v.Template.Policy != nil {
					mask |= v.Template.Policy.ExtraSpells
				}
				mask |= missionHeldSpells(&sav.DocumentData{Objects: v.Template.Records.Objects}, nil, gone, t)
			}
		}
	}
	if p := a.Policy; p != nil {
		if p.Ghost != nil {
			add(uint32(p.Ghost.WeaponSpell))
		}
		if p.ROM2 != nil {
			for _, c := range p.ROM2.Commands {
				auto, _ := sav.CommandCurrent(c.Bytes)
				add(uint32(auto))
				add(uint32(sav.UnitCommand{Command: c.Bytes}.PreparedSpellID()))
				for _, ref := range c.Refs {
					add(uint32(ref.Spell))
				}
			}
		}
	}
	if a.Session != nil {
		if a.Session.View != nil {
			add(a.Session.View.PressedSpell)
		}
		for _, v := range a.Session.QuickSpells {
			add(v.ID)
		}
	}
	if a.Pending != nil {
		for _, v := range a.Pending.Commands {
			c := v.Command
			switch c.Kind {
			case sim.KindCast:
				add(uint32(c.Y))
			case sim.KindCastAt:
				add(uint32(c.Spell))
			case sim.KindAutocast:
				add(uint32(c.X))
			}
		}
	}
	return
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
			} else if next, ok := r.next(mapload.CodeOf(*v), "", ui.ModMismatchTrigger); ok {
				recodeItem(v, next)
			} else {
				return missionLoadError{word: "load.mods.reserved", name: r.rows[len(r.rows)-1].What}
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
		if next, ok := r.next(mapload.CodeOf(*it), "", ui.ModMismatchTrigger); ok {
			recodeItem(it, next)
		} else {
			return missionLoadError{word: "load.mods.reserved", name: r.rows[len(r.rows)-1].What}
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

type missionLoadError struct{ word, name string }

func (e missionLoadError) Error() string { return e.word + " " + e.name }

func (e missionLoadError) localized(selector int) error {
	return fmt.Errorf(missionWords(selector).Text(e.word), e.name)
}

// missionLoss tracks removals until the world can name their holders.
type missionLoss struct {
	modTownLoss
	places  map[archiveIndex][]sim.LoadedPlace
	gone    []modMarkItem
	holders []holderLoss
}

// holderLoss ties a loss to its actor.
type holderLoss struct {
	id  sim.EntityID
	row ui.ModMismatchRow
}

func (l *missionLoss) remember(ref archiveIndex, p sim.LoadedPlace) {
	if _, ok := l.places[ref]; ok {
		l.places[ref] = append(l.places[ref], p)
	}
}

func (l originalLoad) currentActions() error {
	loss := &l.src.mods.loss
	if len(l.src.mods.gone) > 0 {
		loss.gone = l.src.mods.gone
		loss.places = map[archiveIndex][]sim.LoadedPlace{}
		for _, v := range loss.gone {
			loss.places[archiveIndex(v.Object+1)] = nil
		}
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

func (l *missionLoss) remove(w *sim.World, a *currentActionData, ids map[sim.EntityID]sim.EntityID) error {
	type removal struct {
		p sim.LoadedPlace
		m modMarkItem
	}
	var list []removal
	for _, m := range l.gone {
		places := l.places[archiveIndex(m.Object+1)]
		if len(places) == 0 {
			return missionLoadError{word: "load.mods.unbound", name: m.Mod + "." + m.Key}
		}
		for _, p := range places {
			list = append(list, removal{p, m})
		}
	}
	slices.SortStableFunc(list, func(a, b removal) int { return cmp.Compare(b.p.Index, a.p.Index) })
	for _, v := range list {
		p, m := v.p, v.m
		if !w.RemoveLoadedItem(p) {
			return missionLoadError{word: "load.mods.detach", name: m.Mod + "." + m.Key}
		}
		row := ui.ModMismatchRow{Kind: ui.ModMismatchItemPack, Mod: m.Mod, What: m.Key}
		switch {
		case p.Owner.Kind == sim.SavedOwnerSack:
			row.Kind = ui.ModMismatchGround
		case p.Owner.Slot != 0:
			row.Kind = ui.ModMismatchItemWorn
		case !p.Body:
			for i, h := range a.HandSets {
				if ids[h.Actor] == p.Owner.Entity && h.Pack > int32(p.Index) {
					a.HandSets[i].Pack--
				}
			}
		}
		l.holders = append(l.holders, holderLoss{p.Owner.Entity, row})
	}
	l.gone = nil
	return nil
}

func (l originalLoad) packLayers(id sim.EntityID, body bool, off []modMarkPosition, items []mapload.ModItem) error {
	for _, v := range off {
		pos := v.Position
		next, keep := v.now(items)
		row := lostLayer("", v.Mod, v.Key)
		if !keep {
			row.Kind = ui.ModMismatchItemWorn
		}
		l.src.mods.loss.holders = append(l.src.mods.loss.holders, holderLoss{id, row})
		if keep {
			pos.Item = pos.Item.WithInnMarked(v.Marked)
			recodeItem(&pos.Item, next.ItemCode())
		}
		if !l.ms.World.RemoveLoadedPosition(id, body, pos, keep) {
			return fmt.Errorf(missionWords(l.in.selector).Text("load.mods.detach"), v.Mod+"."+v.Key)
		}
	}
	return nil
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
	if !src.mods.changed {
		return packed
	}
	l := &src.mods.loss
	for _, r := range src.mods.records {
		l.add(r)
	}
	for _, r := range src.mods.dropped {
		l.add(r)
	}
	ms := mw.mission.state
	for _, v := range l.holders {
		row := v.row
		if row.Kind != ui.ModMismatchGround {
			row.Who = mw.holderName(v.id, selector)
		}
		l.add(row)
	}
	if len(src.mods.lowered) > 0 {
		party := map[int]*mapload.PartyMember{}
		if a := src.campaign.actions; a != nil {
			for _, b := range a.Bindings {
				if !b.Structure && !b.Missing {
					party[int(b.Object)-1] = mw.missionPartyMember(b.ID)
				}
			}
		} else if ms.actorRegistry != nil {
			for _, b := range ms.actorRegistry.actors {
				party[int(b.Source.ArchiveIndex)-1] = mw.missionPartyMember(b.ID)
			}
		}
		for _, s := range src.mods.lowered {
			if p := party[s.Object]; p != nil {
				l.skill(p, s)
			}
		}
	}
	return append(l.rows, packed...)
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
