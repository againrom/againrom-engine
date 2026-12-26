package game

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
)

const addMapPacksKey = "pack.add"

type mapNumbers struct {
	units, structures, scenery map[int]keyStatement
	items                      map[alm.ItemKey]keyStatement
	materials                  map[uint16]keyStatement
}

func (n *mapNumbers) itemsOf(t *mapload.Table) {
	if len(t.Mods.ItemCodes) != 0 {
		n.items = make(map[alm.ItemKey]keyStatement, len(t.Mods.ItemCodes))
	}
	for _, c := range t.Mods.ItemCodes {
		n.items[alm.ItemKeyOf(c.Code)] = keyStatement{c.Mod, c.Key}
	}
	for _, item := range t.Mods.Items {
		if item.Own != 0 && item.Material == "" {
			if n.materials == nil {
				n.materials = map[uint16]keyStatement{}
			}
			n.materials[item.Own] = keyStatement{item.Mod, item.Key}
		}
	}
}

type mapNumberSources struct {
	active   mapNumbers
	required map[string]bool
	checked  *mapedit.Editor
	used     alm.Moves
	missing  []string
	note     string
}

func (x *MapInspector) mapSources() *mapNumberSources {
	m := x.mod
	if m == nil || x.testPlay == nil || x.testPlay.EnabledMods == nil || m.loaded == nil || m.context == nil {
		return nil
	}
	if m.numbers != nil {
		return m.numbers
	}
	n := &mapNumberSources{required: modSet(m.id, mod.RequiresOf(m.loaded.Ordered))}
	m.numbers = n
	if !slices.ContainsFunc(x.testPlay.EnabledMods(), func(id string) bool { return !n.required[id] }) {
		return n
	}
	var project mod.Entry
	for _, e := range m.loaded.Ordered {
		if e.Manifest.ID == m.id {
			project = e
			break
		}
	}
	entries, err := x.projectEntries(project, true)
	if err != nil {
		return n
	}
	result, err := modrt.Load(entries, m.base, nil, modrt.Options{})
	if err != nil {
		return n
	}
	result.Missions = mod.MissionData{}
	if _, report, err := x.admittedFork(result, nil); err == nil {
		n.active = report.numbers
	}
	return n
}

func mapNumberKeys[K comparable](used map[K]K, local, active map[K]keyStatement, required map[string]bool, visit func(K, keyStatement, bool)) {
	for key := range used {
		if owner, ok := local[key]; ok {
			visit(key, owner, false)
		} else if owner, ok := active[key]; ok && !required[owner.mod] {
			visit(key, owner, true)
		}
	}
}

func missingPacks[K comparable](used map[K]K, local, active map[K]keyStatement, required map[string]bool, add func(keyStatement)) {
	mapNumberKeys(used, local, active, required, func(_ K, owner keyStatement, missing bool) {
		if missing {
			add(owner)
		}
	})
}

func (s *mapInspectionEdits) mapPacks() *mapNumberSources {
	if s.model == nil || s.inspector == nil {
		return nil
	}
	x := s.inspector
	n := x.mapSources()
	if n == nil || n.checked == s.model {
		return n
	}
	n.checked, n.used, n.missing, n.note = s.model, alm.Moves{}, nil, ""
	if len(n.active.items)+len(n.active.materials)+len(n.active.units)+len(n.active.structures)+len(n.active.scenery) == 0 {
		return n
	}
	doc, err := s.model.Document()
	if err != nil {
		return n
	}
	if n.used, err = doc.Numbers(); err != nil {
		return n
	}
	packs := map[string]bool{}
	lines := map[string]bool{}
	name := func(kind string) func(keyStatement) {
		return func(owner keyStatement) {
			packs[owner.mod] = true
			lines[fmt.Sprintf(x.word(kind), owner.key, owner.mod)] = true
		}
	}
	local := x.mod.report.numbers
	missingPacks(n.used.Units, local.units, n.active.units, n.required, name("editor.mod.pack.unit"))
	missingPacks(n.used.Structures, local.structures, n.active.structures, n.required, name("editor.mod.pack.structure"))
	missingPacks(n.used.Scenery, local.scenery, n.active.scenery, n.required, name("editor.mod.pack.object"))
	missingPacks(n.used.Items, local.items, n.active.items, n.required, name("editor.mod.pack.item"))
	missingPacks(n.used.Materials, local.materials, n.active.materials, n.required, name("editor.mod.pack.material"))
	if len(packs) != 0 {
		n.missing = slices.Sorted(maps.Keys(packs))
		n.note = fmt.Sprintf(x.word("editor.mod.pack.missing"), strings.Join(slices.Sorted(maps.Keys(lines)), ", "))
	}
	return n
}

func movesTo[K comparable](used map[K]K, local, active, target map[K]keyStatement, required map[string]bool) map[K]K {
	byName := map[keyStatement]K{}
	for id, name := range target {
		byName[name] = id
	}
	moves := map[K]K{}
	mapNumberKeys(used, local, active, required, func(from K, name keyStatement, _ bool) {
		if to, ok := byName[name]; ok && from != to {
			moves[from] = to
		}
	})
	return moves
}

func (n *mapNumberSources) moves(local, target mapNumbers) alm.Moves {
	return alm.Moves{
		Units:      movesTo(n.used.Units, local.units, n.active.units, target.units, n.required),
		Structures: movesTo(n.used.Structures, local.structures, n.active.structures, target.structures, n.required),
		Scenery:    movesTo(n.used.Scenery, local.scenery, n.active.scenery, target.scenery, n.required),
		Items:      movesTo(n.used.Items, local.items, n.active.items, target.items, n.required),
		Materials:  movesTo(n.used.Materials, local.materials, n.active.materials, target.materials, n.required),
	}
}
