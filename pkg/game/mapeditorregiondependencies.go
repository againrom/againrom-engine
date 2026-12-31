package game

import (
	"bytes"
	"fmt"
	"image"
	"maps"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

func (p *regionPlan) references(clip *selectionClip, to *mapInspectionEdits, target *alm.Map, plan []ui.ClipTrigger, includeTriggers bool, players map[uint32]uint32) error {
	from := clip.host
	view, err := clip.source.Map()
	if err != nil {
		return err
	}
	src, dst := from.inspector.mod, to.inspector.mod
	a, b := src.report.numbers, dst.report.numbers
	if src != dst {
		for _, m := range []*editorMod{src, dst} {
			if m.loaded == nil || m.context == nil && regionDefinitions(m.loaded.Data) {
				reason := m.contextIssue
				if reason == "" {
					reason = "missing mod definitions"
				}
				p.Refused = append(p.Refused, m.id+": "+reason)
			}
		}
	}
	need := func(kind string, key, held keyStatement) {
		if key == held {
			return
		}
		if key.mod == "" {
			p.block(fmt.Sprintf("%s: %s/%s", kind, held.mod, held.key))
			return
		}
		p.block(fmt.Sprintf("%s: %s/%s", kind, key.mod, key.key))
		if src.loaded == nil {
			return
		}
		data := src.loaded.Data
		pictures := func(paths ...string) {
			for _, path := range paths {
				if path != "" {
					p.block("picture: " + path)
				}
			}
		}
		switch kind {
		case "unit":
			for _, r := range data.Creatures.Creatures {
				if r.Key == key.key {
					pictures(r.Sheet, r.InfoPicture)
				}
			}
		case "structure":
			for _, r := range data.Structures.Structures {
				if r.Key == key.key {
					pictures(r.Picture, r.Destroyed, r.InfoPicture)
				}
			}
		case "object":
			for _, r := range data.Objects.Objects {
				if r.Key == key.key {
					pictures(r.Picture)
				}
			}
		case "item":
			for _, r := range data.Items.Rows {
				if r.Key == key.key {
					pictures(r.Sprite)
					pictures(r.Doll[:]...)
				}
			}
		}
	}
	selected := map[uint32]map[int]bool{alm.TypeUnits: {}, alm.TypeObjects: {}, alm.TypeLoot: {}}
	shops, _ := view.ShopStocks()
	inns, _ := view.InnOffers()
	loot, err := view.Loot()
	if err != nil {
		return err
	}
	spellSlots, owners := map[int]int{}, map[int]int{}
	for i, r := range clip.records {
		index := r.ref.Index
		attached, err := objectSpells(clip.source, r.kind, index)
		if err != nil {
			return err
		}
		for _, j := range attached {
			owners[j] = i
		}
		if owner, ok := clip.source.OwnerSlot(r.kind, index); ok {
			p.refs[copyReference{mapload.ScriptPlayer, owner}] = owner
		}
		sack := -1
		switch r.kind {
		case mapedit.KindUnit:
			u := view.AuthoredUnits[index]
			p.units[int32(u.UnitID)] = i
			selected[alm.TypeUnits][index] = true
			if from.inspector.table != nil && to.inspector.table != nil {
				id, rows, ok := mapload.IdentifyAt(u, from.inspector.table, from.mission())
				other, there, found := mapload.IdentifyAt(u, to.inspector.table, to.mission())
				if !ok {
					p.block(fmt.Sprintf("unit %d: class %d/%d", index, u.ClassID, u.ClassSubID))
				} else if !found || id != other || !slices.Equal(rows, there) || from.inspector.identityName(id) != to.inspector.identityName(other) {
					p.block(fmt.Sprintf("unit %d: %s", index, from.inspector.identityName(id)))
				}
			}
			if u.UnitID != 0 {
				for id := range view.UnitSpellRecords(u.UnitID) {
					p.spells[id] = true
				}
				if view.Present(alm.TypeLoot) {
					sack, err = clip.source.UnitStock(index, true)
					if err != nil {
						return err
					}
				}
			}
		case mapedit.KindStructure:
			selected[alm.TypeObjects][index] = true
			obj := view.Objects[index]
			id := alm.ShopStockID(obj.Field12)
			kind := uint32(uint8(obj.Kind))
			if alm.IsShopKind(kind) && slices.ContainsFunc(shops, func(r alm.ShopStock) bool { return r.ID == id }) {
				p.block(fmt.Sprintf("shop %d: stock %d", index, id))
			}
			if alm.IsInnKind(kind) && slices.ContainsFunc(inns, func(r alm.InnOffer) bool { return r.ID == id }) {
				p.block(fmt.Sprintf("inn %d: offer %d", index, id))
			}
		case mapedit.KindLoot:
			sack = index
		case mapedit.KindEnchantment:
			spellSlots[index] = i
			p.spells[uint16(view.Enchantments[index].SpellRaw)] = true
		}
		if sack >= 0 && sack < len(loot.Records) {
			selected[alm.TypeLoot][sack] = true
			for _, el := range loot.Records[sack].Elements {
				if idx := int(el.TileMarkerIndex) - 1; idx >= 0 && idx < len(view.Enchantments) {
					p.spells[uint16(view.Enchantments[idx].SpellRaw)] = true
				}
			}
		}
	}
	doc, err := clip.source.Document()
	if err != nil {
		return err
	}
	used, err := doc.NumbersIn(func(record uint32, index int) bool {
		if record == alm.TypeOverlay && view.Width > 0 {
			return clip.patch.Contains(clip.origin, image.Pt(index%view.Width, index/view.Width))
		}
		return selected[record][index]
	})
	if err != nil {
		return err
	}
	for j, spell := range view.Enchantments {
		slot, selected := spellSlots[j]
		cell := image.Pt(int(spell.X), int(spell.Y))
		if mapedit.IsTrapKind(spell.A) && (selected || cell != (image.Point{}) && clip.patch.Contains(clip.origin, cell)) {
			name := "trap"
			if move := scriptprofile.VocabularyOf(clip.source.Profile().Ops).CellMove; move != 0 && uint32(uint8(spell.SpellRaw)) == move {
				name = "teleport"
			}
			label := fmt.Sprintf("%s %d at %d,%d", name, j, spell.X, spell.Y)
			if len(spell.Elements) >= 2 {
				a, b := spell.Elements[0], spell.Elements[1]
				label += fmt.Sprintf(": source %d,%d destination %d,%d", a.Kind, a.Low, b.Kind, b.Low)
			}
			if selected {
				p.block(label)
			} else {
				p.Left = append(p.Left, map[string]any{"kind": ui.KindEnchantment.String(), "index": j, "name": label, "cell": []int{cell.X, cell.Y}})
			}
			continue
		}
		owner, bound := owners[j]
		if selected && !bound {
			if check, ok := spellCheck(spell.A); ok {
				key := uint32(spell.B) | uint32(spell.C)<<16
				owner = slices.IndexFunc(clip.records, func(r clipRecord) bool {
					return check == mapedit.CheckScriptUnit && r.kind == mapedit.KindUnit && uint32(view.AuthoredUnits[r.ref.Index].UnitID) == key ||
						check == mapedit.CheckScriptStructure && r.kind == mapedit.KindStructure && mapload.StructureKey(view.Objects[r.ref.Index]) == key
				})
				if owner < 0 {
					p.block(fmt.Sprintf("spell %d: %d", j, key))
					continue
				}
				bound = true
			}
		}
		if !bound {
			continue
		}
		if !selected {
			slot = -1
		}
		p.links = append(p.links, regionSpell{source: j, owner: owner, slot: slot})
		p.spells[uint16(spell.SpellRaw)] = true
	}
	if patch := clip.patch; patch != nil {
		if err := mapload.CheckTileGroups(&alm.Map{Width: patch.W, Tiles: patch.Tiles}, to.inspector.table); err != nil {
			p.block(err.Error())
		}
		for _, tile := range patch.Tiles {
			id := alm.TileGroup(tile)
			if group, ok := from.inspector.table.ModTerrainGroup(id); ok {
				if other, found := to.inspector.table.ModTerrainGroup(id); !found || group.Mod != other.Mod {
					p.block(fmt.Sprintf("terrain %d: %s", id, group.Name))
				}
			}
		}
	}
	if includeTriggers {
		if err := p.planTriggerNumbers(clip, to, plan); err != nil {
			return err
		}
	}
	p.checkReferences(clip, to, target, players, used)
	for id := range used.Units {
		need("unit", a.units[id], b.units[id])
	}
	for id := range used.Structures {
		need("structure", a.structures[id], b.structures[id])
	}
	for id := range used.Scenery {
		need("object", a.scenery[id], b.scenery[id])
	}
	for key := range used.Items {
		need("item", a.items[key], b.items[key])
	}
	for id := range used.Materials {
		if id != 0 {
			need("material", a.materials[id], b.materials[id])
		}
	}
	if src != dst && src.loaded != nil {
		spells := src.loaded.Data.Spells
		game := mapload.SpellGameOf(from.inspector.table)
		for _, r := range spells.Rows {
			id := heldSpellNumber(game, spells, r.Target)
			if id == 0 || !p.spells[uint16(id)] {
				continue
			}
			if dst.loaded != nil {
				rows := dst.loaded.Data.Spells
				if i := spellRowIndex(rows, r.Target); i >= 0 && rows.Rows[i].Mod == r.Mod && heldSpellNumber(game, rows, r.Target) == id {
					continue
				}
			}
			p.block("spell: " + r.Target)
			for _, pic := range r.Pictures() {
				p.block("picture: " + pic.Picture.Path)
			}
		}
	}
	return nil
}

func (p *regionPlan) checkReferences(clip *selectionClip, to *mapInspectionEdits, target *alm.Map, players map[uint32]uint32, used alm.Moves) {
	from := clip.host
	src, dst := from.inspector.mod, to.inspector.mod
	profile := clip.source.Profile()
	for ref := range p.refs {
		v := ref.value
		switch ref.kind {
		case mapload.ScriptPlayer:
			p.mapPlayer(clip, to, ref, v, target, players)
		case mapload.ScriptGroup:
			if player, ok := profile.PlayerGroupOf(v); ok {
				p.mapPlayer(clip, to, ref, player, target, players)
			} else if v != 0 && !profile.ReservedGroup(v) && clip.table.Script.OpenTarget(ref.kind, v) == nil {
				p.block(fmt.Sprintf("record %d/%d", ref.kind, v))
			}
		case mapload.ScriptItem:
			code, material := alm.ScriptItem(v)
			key := alm.ItemKeyOf(code)
			used.Items[key] = key
			used.Materials[material] = material
		case ui.ScriptSpellParameter, ui.ScriptAreaSpellParameter, ui.ScriptEntrySpellParameter:
			p.spells[uint16(v)] = true
		case ui.ScriptMessageParameter:
			text, exists := from.messagePage(v)
			if !exists && !slices.Contains(from.row().messages.reserved, v) {
				p.block(fmt.Sprintf("message %d (%s)", v, from.messagePageFile(v)))
			}
			for _, id := range messageSpeakers([]byte(text)) {
				p.speaker(id)
			}
		case ui.ScriptObjectiveParameter:
			if v == 0 || v > uint32(len(to.inspector.objectiveTexts(to.workspace, to.row().messages))) {
				p.block(fmt.Sprintf("mission task %d", v))
			}
		case mapload.ScriptUnit, mapload.ScriptStructure:
			if v != 0 && !(ref.kind == mapload.ScriptUnit && v >= 10001) && clip.table.Script.OpenTarget(ref.kind, v) == nil {
				p.block(fmt.Sprintf("record %d/%d", ref.kind, v))
			}
		case ui.ScriptGlobalParameter, ui.ScriptRegisterParameter, ui.ScriptEntryParameter, ui.ScriptDollParameter:
			if src != dst && v != 0 {
				name := map[uint32]string{ui.ScriptGlobalParameter: "global", ui.ScriptRegisterParameter: "register", ui.ScriptEntryParameter: "entry", ui.ScriptDollParameter: "doll"}
				p.block(fmt.Sprintf("%s %d", name[ref.kind], v))
			}
		case copySpeaker, mapload.ScriptX, mapload.ScriptY, ui.ScriptVariableParameter:
		default:
			p.block(fmt.Sprintf("unknown parameter %d/%d", ref.kind, v))
		}
	}
	slices.SortFunc(p.Players, func(a, b map[string]int64) int { return int(a["from"] - b["from"]) })
}

func (p *regionPlan) mapPlayer(clip *selectionClip, to *mapInspectionEdits, ref copyReference, player uint32, target *alm.Map, players map[uint32]uint32) {
	next, ok := players[player]
	if !ok {
		if next, ok = to.model.PlayerFrom(clip.source, player); !ok {
			p.block(fmt.Sprintf("player %d: the target map has no player that matches %q", player, clip.source.PlayerName(player)))
			return
		}
	}
	if rosterSlotError(target, next) != nil {
		p.block(fmt.Sprintf("player %d: target player %d", player, next))
		return
	}
	if !slices.ContainsFunc(p.Players, func(r map[string]int64) bool { return r["from"] == int64(player) }) {
		p.Players = append(p.Players, map[string]int64{"from": int64(player), "to": int64(next)})
	}
	if ref.kind == mapload.ScriptGroup {
		next = scriptprofile.PlayerGroupValue(next)
	}
	p.refs[ref] = next
}

func (p *regionPlan) speaker(id int) {
	p.refs[copyReference{copySpeaker, uint32(id)}] = uint32(id)
}

// say notes a speaker a trigger copied between maps names.
func (p *regionPlan) say(id int) {
	if p.said == nil {
		p.said = map[int]bool{}
	}
	p.said[id] = true
}

func regionDefinitions(d mod.Data) bool {
	return !d.Creatures.Empty() || !d.Structures.Empty() || !d.Objects.Empty() || !d.Items.Empty() || !d.Spells.Empty() || !d.Terrain.Empty() || !d.Characters.Empty()
}

func (p *regionPlan) triggerReferences(clip *selectionClip, to *mapInspectionEdits, plan []ui.ClipTrigger) error {
	from := clip.host
	_, sc, err := wizardScript(clip.source)
	if err != nil {
		return err
	}
	held := from.dialogueHeld()
	region := p.refs != nil
	dst := to.references(to.workspace)
	read := func(name string) (ui.DialogueData, error) {
		return p.source.clipDialogue(held, name).dialogueData()
	}
	dialogue := func(name string) (ui.DialogueData, error) {
		file := p.source.clipDialogue(held, name)
		d, err := file.dialogueData()
		if err != nil {
			if region {
				p.block("dialogue: " + name + " (" + to.inspector.inLanguage(unreadRef(file.rel, err)).Error() + ")")
			}
			return d, err
		}
		for _, mark := range file.marks {
			p.used[p.vars.number(mark)] = true
		}
		if !region {
			for id := range file.speakerRefs(from.inspector) {
				p.say(id)
			}
			return d, nil
		}
		for id := range file.speakerRefs(from.inspector) {
			p.speaker(id)
		}
		if from.inspector.mod != to.inspector.mod {
			for _, voice := range file.voices {
				a, found := p.source.voiceFile(voice)
				b, present := dst.voiceFile(voice)
				if !found || !present || !bytes.Equal(p.source.w.Project.Files[a], dst.w.Project.Files[b]) {
					p.block("voice: " + voice)
				}
			}
		}
		return d, nil
	}
	table, err := clip.sourceTable()
	if err != nil {
		return err
	}
	named := map[int]*ui.ClipTrigger{}
	for i := range plan {
		named[plan[i].Index] = &plan[i]
	}
	refs, _ := nodeRefs(sc, nil, held)
	units := scriptRecordValues(table)[mapload.ScriptUnit]
	copied := map[uint32]bool{}
	for _, r := range clip.records {
		if id := units[r.ref]; id != 0 {
			copied[id] = true
		}
	}
	for i, t := range sc.Triggers {
		row, mentioned := named[i]
		local := mentioned && len(row.Left) == 0
		if !region && !local {
			continue
		}
		lookup := read
		if local {
			p.attackTargets(clip.source.Profile().Ops, sc, t, row, refs, copied)
			lookup = dialogue
		}
		checks, actions := triggerNodeIDs(sc, t, lookup)
		inside := false
		for _, set := range []struct {
			nodes     []alm.ScriptNode
			used      map[uint32]bool
			condition bool
		}{{sc.Conditions, checks, true}, {sc.Actions, actions, false}} {
			for id := range set.used {
				at := nodeIndex(set.nodes, id)
				if at < 0 {
					if local && region {
						kind := ui.KindAction
						if set.condition {
							kind = ui.KindCondition
						}
						p.block(fmt.Sprintf("%s %d", kind, id))
					}
					continue
				}
				n := set.nodes[at]
				params := copyParameters(clip.source.Profile(), set.condition, n)
				for k, ref := range params {
					if local && ref.kind == ui.ScriptVariableParameter {
						p.used[p.vars.number(ref.value)] = true
					}
					if !region {
						if ref.kind == ui.ScriptMessageParameter && !n.InteractiveMessage() {
							text, _ := from.messagePage(ref.value)
							for _, id := range messageSpeakers([]byte(text)) {
								p.say(id)
							}
						}
						continue
					}
					switch ref.kind {
					case mapload.ScriptX:
						if k+1 < len(params) && params[k+1].kind == mapload.ScriptY {
							cell := image.Pt(int(int32(ref.value)), int(int32(params[k+1].value)))
							if clip.patch.Contains(clip.origin, cell) {
								inside = true
								if local {
									p.refs[ref] = ref.value
									p.refs[params[k+1]] = params[k+1].value
								}
							} else if local {
								p.block(fmt.Sprintf("trigger %d %s: cell %d,%d outside region", i, t.Name, cell.X, cell.Y))
							}
						} else if local {
							p.block(fmt.Sprintf("trigger %d %s: unpaired X %d", i, t.Name, ref.value))
						}
					case mapload.ScriptY:
						if local && (k == 0 || params[k-1].kind != mapload.ScriptX) {
							p.block(fmt.Sprintf("trigger %d %s: unpaired Y %d", i, t.Name, ref.value))
						}
					case mapload.ScriptNone, mapload.ScriptInt, mapload.ScriptConst, ui.ScriptObjectiveStateParameter, ui.ScriptPropertyParameter, ui.ScriptHeroClassParameter, ui.ScriptHeroSexParameter:
					default:
						if local && !(ref.kind == ui.ScriptMessageParameter && n.InteractiveMessage()) {
							p.refs[ref] = ref.value
						}
					}
				}
			}
		}
		if inside && !mentioned {
			p.Left = append(p.Left, map[string]any{"kind": ui.KindTrigger.String(), "index": i, "name": table.Script.Triggers[i].Name})
		}
	}
	return nil
}

func (p *regionPlan) planSpeakers(clip *selectionClip, to *mapInspectionEdits) {
	from := clip.host
	shown := map[int]bool{}
	checkMap, checkMod := len(p.units) != 0, len(p.units) != 0
	for ref := range p.refs {
		if ref.kind == copySpeaker {
			shown[int(ref.value)] = true
			checkMap = checkMap || alm.InMapSpeakerBand(int64(ref.value))
			checkMod = checkMod || modSpeakerNumber(int(ref.value))
		}
	}
	if checkMod {
		p.planModSpeakers(from, to, shown)
	}
	if checkMap {
		p.blockMapSpeakers(clip, to, shown)
	}
}

// blockMapSpeakers refuses a copy that shows or binds a speaker of the source
// map: its number names a row of that map alone.
func (p *regionPlan) blockMapSpeakers(clip *selectionClip, to *mapInspectionEdits, shown map[int]bool) {
	if len(p.units) == 0 && !slices.ContainsFunc(slices.Collect(maps.Keys(shown)), func(id int) bool { return alm.InMapSpeakerBand(int64(id)) }) {
		return
	}
	own, err := clip.source.MapSpeakers()
	if err != nil {
		p.block(to.inspector.inLanguage(unreadRef(clip.host.ownMap(), err)).Error())
		return
	}
	left := maps.Clone(shown)
	for _, r := range own {
		if _, bound := p.units[int32(r.Unit)]; bound || left[int(r.Number)] {
			p.block(fmt.Sprintf("map speaker %d: %s", r.Number, r.Name))
			delete(left, int(r.Number))
		}
	}
	for _, id := range slices.Sorted(maps.Keys(left)) {
		if alm.InMapSpeakerBand(int64(id)) {
			p.block(fmt.Sprintf("map speaker %d", id))
		}
	}
}

func (p *regionPlan) planModSpeakers(from, to *mapInspectionEdits, shown map[int]bool) {
	all, err := p.source.speakerRows(from.inspector.mod.id)
	if err != nil {
		p.block(to.inspector.inLanguage(err).Error())
		return
	}
	var held []mod.Speaker
	var dest *modRefs
	for _, r := range all {
		_, unit := p.units[r.Unit]
		bound := r.Bound && unit && namefold.ModTree(r.Map) == namefold.ModTree(from.ownMap())
		if r.Off || !bound && !shown[int(r.ID)] {
			continue
		}
		if dest == nil {
			dest = to.references(to.workspace).forChange()
			held, err = dest.speakerRows(to.inspector.mod.id)
			if err != nil {
				p.block(to.inspector.inLanguage(err).Error())
				return
			}
		}
		delete(shown, int(r.ID))
		key := fmt.Sprintf("speaker %d: %s", r.ID, r.Name)
		at := slices.IndexFunc(held, func(h mod.Speaker) bool { return h.ID == r.ID })
		if at >= 0 {
			h := held[at]
			if h.Off || h.Name != r.Name || h.Picture != r.Picture || bound || h.Bound && from.inspector.mod != to.inspector.mod {
				p.block(key)
			}
		} else {
			if !bound && r.Picture == "" {
				p.block(key)
				continue
			}
			p.Missing = append(p.Missing, key)
			p.Imports = append(p.Imports, key)
			r.Bound = bound
			p.speakers = append(p.speakers, r)
		}
		if r.Picture != "" {
			name := "picture: " + r.Picture
			file := p.source.file(r.Picture)
			if file.err != nil {
				p.block(name + " (" + to.inspector.nested(file.err).Error() + ")")
				continue
			}
			b := file.data
			var other []byte
			if picture := dest.optionalFile(r.Picture); picture != nil {
				if picture.err != nil {
					p.block(name + " (" + to.inspector.nested(picture.err).Error() + ")")
					continue
				}
				other = picture.data
			}
			switch {
			case len(b) == 0:
				p.block(name)
			case bytes.Equal(b, other):
			case len(other) != 0 || at >= 0:
				p.block(name)
			default:
				p.Missing = append(p.Missing, name)
				p.Imports = append(p.Imports, name)
			}
		}
	}
	for id := range shown {
		if modSpeakerNumber(id) {
			p.block(fmt.Sprintf("speaker %d", id))
		}
	}
}
