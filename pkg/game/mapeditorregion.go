package game

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"againrom/pkg/base"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

func (s *mapInspectionEdits) RegionMap(folder, name string) (_ *ui.InspectionDocument, _ ui.InspectionEdits, said error) {
	defer s.worded(&said)
	x := s.inspector
	if x.mod == nil {
		return nil, nil, wordErr("editor.mod.err.nomission")
	}
	if folder != "" && folder != x.mod.id && !sameSaveName(manifestFolder(folder), x.mod.dir) {
		other := *x
		other.openMaps, other.noMap, other.disk = nil, nil, nil
		other.setEditorMod(nil)
		if err := other.SetMod(manifestFolder(folder)); err != nil {
			return nil, nil, err
		}
		x = &other
		s = &mapInspectionEdits{inspector: x, modDir: x.mod.dir}
	}
	if err := s.prepareWorkspace(); err != nil {
		return nil, nil, err
	}
	applies := s.workspace.Package.Manifest.AppliesTo
	if len(applies) > 0 && !slices.Contains(applies, base.AllBases) && !slices.ContainsFunc(base.ModNamesOf(x.installGame()), func(n string) bool { return slices.Contains(applies, n) }) {
		return nil, nil, wordErr("editor.err.regiongame", x.mod.id)
	}
	list := s.modMaps()
	at := sourceMapIndex(list, name)
	if at < 0 {
		return nil, nil, wordErr("editor.mod.err.copynomap", name, x.mod.id)
	}
	entry := list[at]
	if len(entry.Languages) > 0 || strings.Contains(entry.Path, "{") {
		return nil, nil, wordErr("editor.mod.err.copylang", entry.Path)
	}
	if t := s.openMapAt(entry.Path); t != nil {
		return nil, t, nil
	}
	if x.mod.packed {
		tree, err := mod.OpenTree(x.mod.dir)
		if err != nil {
			return nil, nil, err
		}
		b, err := tree.ReadFile(entry.Path)
		if err != nil {
			return nil, nil, err
		}
		files := s.project0().Files
		files[entry.Path] = b
		place := mod.MissionPlace{Map: entry.Path}
		for _, rel := range x.mod.files {
			if place.Companion(rel) {
				files[rel], err = tree.ReadFile(rel)
				if err != nil {
					return nil, nil, err
				}
			}
		}
	}
	selected, shown := x.mod.selected, s.pageShown
	defer func() { x.mod.selected, s.pageShown = selected, shown }()
	d, err := s.openMapEntry(at + 1)
	return d, nil, err
}

type regionPlan struct {
	ui.RegionReport
	refs     map[copyReference]uint32
	vars     *variableNumbers
	victims  map[uint32]bool
	source   *modRefs
	speakers []mod.Speaker
	units    map[int32]int
	used     map[uint32]bool
	spells   map[uint16]bool
	links    []regionSpell
	// said are the speakers the pages and dialogues of triggers copied
	// between maps name; a region copy keeps its own in refs.
	said map[int]bool
}

type regionSpell struct{ source, owner, slot int }

func (s *mapInspectionEdits) PlanRegion(c ui.InspectionClip, triggers []ui.ClipTrigger, includeTriggers bool, players map[uint32]uint32) (_ ui.RegionReport, said error) {
	defer s.worded(&said)
	clip, err := clipOf(c)
	if err != nil {
		return ui.RegionReport{}, err
	}
	if clip.source.Format() != s.model.Format() {
		return ui.RegionReport{}, wordErr("editor.err.regiongame", clip.host.inspector.mod.id)
	}
	if err := clip.host.prepareWorkspace(); err != nil {
		return ui.RegionReport{}, err
	}
	p := newTriggerPlan(clip)
	p.units, p.spells = map[int32]int{}, map[uint16]bool{}
	if clip.patch == nil {
		return ui.RegionReport{}, wordErr("editor.err.pastenone")
	}
	p.refs = map[copyReference]uint32{}
	p.Players = []map[string]int64{}
	p.Groups = []map[string]int64{}
	p.Counts = map[string]int{}
	p.Refused, p.Imports, p.Missing = []string{}, []string{}, []string{}
	groups, err := s.pasteGroups(clip, false)
	if err != nil {
		return p.RegionReport, err
	}
	target, err := s.model.Map()
	if err != nil {
		return p.RegionReport, err
	}
	if err := s.prepareWorkspace(); err != nil {
		return p.RegionReport, err
	}
	if err := p.references(clip, s, target, triggers, includeTriggers, players); err != nil {
		return p.RegionReport, err
	}
	busy := map[[2]int64]bool{}
	scriptGroups, err := s.model.ScriptGroups()
	if err != nil {
		return p.RegionReport, err
	}
	for _, u := range target.AuthoredUnits {
		busy[s.row().groupKey(int64(u.Owner), int64(u.GroupID))] = true
	}
	for _, r := range clip.records {
		p.Counts[r.ref.Kind.String()]++
		if to, ok := groups[r.group]; ok {
			row := map[string]int64{"owner": r.group[0], "from": r.group[1], "to": to}
			key := r.group
			if owner, ok := p.refs[copyReference{mapload.ScriptPlayer, uint32(key[0])}]; ok {
				key[0] = int64(owner)
			}
			if busy[key] || scriptGroups[uint32(r.group[1])] {
				row["collision"] = 1
			}
			p.Groups = append(p.Groups, row)
			delete(groups, r.group)
		}
	}
	p.planSpeakers(clip, s)
	for _, list := range []*[]string{&p.Imports, &p.Missing, &p.Refused} {
		slices.Sort(*list)
		*list = slices.Compact(*list)
	}
	clip.region, clip.triggerPlan = p, p
	return p.RegionReport, nil
}

func newTriggerPlan(clip *selectionClip) *regionPlan {
	p := &regionPlan{source: clip.host.references(clip.host.workspace).forChange(),
		vars: numbersOf(clip.source, clip.host.workspace), used: map[uint32]bool{}}
	p.Variables = []map[string]int64{}
	return p
}

func (p *regionPlan) planTriggerNumbers(clip *selectionClip, to *mapInspectionEdits, plan []ui.ClipTrigger) error {
	if err := p.triggerReferences(clip, to, plan); err != nil {
		return err
	}
	p.renumber(to.numbers())
	if p.refs == nil && len(p.Refused) != 0 {
		p.Refused = []string{to.inspector.inLanguage(variablesFull(to.model.Profile(), len(p.Refused), 0)).Error()}
	}
	p.blockMapSpeakers(clip, to, p.said)
	return nil
}

func (p *regionPlan) renumber(here *variableNumbers) {
	v := p.vars
	if v == nil || here == nil {
		return
	}
	reserved := maps.Clone(p.used)
	for _, n := range v.taken() {
		reserved[n] = true
	}
	for _, n := range slices.Sorted(maps.Keys(p.used)) {
		if !here.has(n) {
			continue
		}
		fresh, ok := here.fresh(reserved)
		if !ok {
			p.block(fmt.Sprintf("variable %d", n))
			continue
		}
		reserved[fresh] = true
		p.Variables = append(p.Variables, map[string]int64{"from": int64(n), "to": int64(fresh)})
		cell := v.cell(n)
		v.drop(n)
		v.put(fresh, cell)
		if k, ok := v.kept[n]; ok {
			delete(v.kept, n)
			v.kept[fresh] = k
		}
	}
}

func (p *regionPlan) block(name string) {
	p.Missing = append(p.Missing, name)
	p.Refused = append(p.Refused, name)
}

func (s *mapInspectionEdits) stageRegion(clip *selectionClip, placed []ui.RecordRef) error {
	p := clip.region
	if s.batch == nil || s.stage == nil || len(placed) != len(clip.records) {
		return wordErr("editor.err.pastenone")
	}
	for i, r := range clip.records {
		var kind placedNameKind
		switch r.kind {
		case mapedit.KindUnit:
			kind = namedUnit
		case mapedit.KindStructure:
			kind = namedStructure
		default:
			continue
		}
		id, err := placedNumber(clip.source, kind, r.ref.Index)
		if err != nil {
			return err
		}
		if name := clip.host.ownNames(kind)[id]; id != 0 && name != "" {
			if _, err = s.setPlacedName(s.batch, kind, placed[i].Index, name); err != nil {
				return err
			}
		}
	}
	if err := p.bindSpells(clip, s, placed); err != nil {
		return err
	}
	p.countStaged(s)
	if len(p.speakers) == 0 {
		return nil
	}
	w, err := s.stage.workspace()
	if err != nil {
		return err
	}
	rows := make([]mod.Speaker, len(p.speakers))
	for i, r := range p.speakers {
		rows[i] = mod.NewSpeaker(r.ID, r.Name, r.Picture)
		if r.Bound {
			number, err := placedNumber(s.batch, namedUnit, placed[p.units[r.Unit]].Index)
			if err != nil {
				return err
			}
			rows[i].Bind(s.ownMap(), int32(number))
		}
	}
	step := kindFiles{s: s.editsOver(w), w: w}
	isolated := *s.inspector
	step.s.inspector = &isolated
	return step.importMapSpeakers(p.source, rows)
}

func (p *regionPlan) countStaged(s *mapInspectionEdits) {
	for _, k := range []ui.RecordKind{ui.KindStock, ui.KindEnchantment, ui.KindCondition, ui.KindAction, ui.KindTrigger} {
		delta := s.batch.Count(editKinds[k]) - s.model.Count(editKinds[k])
		if k == ui.KindStock {
			delta -= p.Counts[ui.KindSack.String()]
		}
		if delta > 0 {
			p.Counts[k.String()] = delta
		}
	}
}

func (p *regionPlan) bindSpells(clip *selectionClip, s *mapInspectionEdits, placed []ui.RecordRef) error {
	if len(p.links) == 0 {
		return nil
	}
	m := s.batch
	view, err := m.Map()
	if err != nil {
		return err
	}
	from, err := clip.source.View()
	if err != nil {
		return err
	}
	for _, link := range p.links {
		owner := placed[link.owner]
		var id uint32
		if owner.Kind == ui.KindUnit {
			id = uint32(view.Units[owner.Index].UnitID)
		} else {
			id = mapload.StructureKey(view.Objects[owner.Index])
		}
		var at int
		if link.slot >= 0 {
			at = placed[link.slot].Index
		} else {
			spell := from.Enchantments[link.source]
			if spell.X == 0 && spell.Y == 0 && owner.Kind == ui.KindUnit {
				if _, err := s.setUnitBook(m, owner.Index, uint16(spell.SpellRaw&0xff), 1); err != nil {
					return err
				}
				continue
			}
			x, y, err := m.Position(clip.records[link.owner].kind, owner.Index)
			if err != nil {
				return err
			}
			dx, dy := int(x>>8)-clip.records[link.owner].cell.X, int(y>>8)-clip.records[link.owner].cell.Y
			tx, ty := int(spell.X)+dx, int(spell.Y)+dy
			if tx < 0 || ty < 0 || tx >= view.Width || ty >= view.Height {
				return wordErr("editor.trigger.copyoffmap", dx, dy)
			}
			at, err = m.CloneFrom(clip.source, mapedit.KindEnchantment, link.source, uint32(tx)<<8, uint32(ty)<<8)
			if err != nil {
				return err
			}
		}
		if err := m.SetField(mapedit.KindEnchantment, at, "link", int64(id)); err != nil {
			return err
		}
		if err := spellRecordBound(m, at); err != nil {
			return err
		}
	}
	return nil
}
