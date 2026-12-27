package game

import (
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// SAV-UNITLEN-045, SAV-UNITPROG-156, SAV-SPELL-044 and MAGIC-BOOK-002.
// Only structure starts and the identity-only origin permutation come from
// production. Expected fields/counts/edges come from Body. The independent
// 1158 actor population proof rejects omitted/duplicated locators; 1151 reads
// every reachable Item/Effect/Spell field. No imported survivor list supplies
// the expected actor population or the live/late-dead admission decision.
type actor1161Record struct {
	loc     sav.DocumentActorLocation
	stage   byte
	hp      int16
	maxHP   uint16
	values  map[string]uint32
	counts  map[string]uint32
	refs    map[string][]archiveIndex
	current *milestoneActorCurrent
	items   *nativeActorItemModes
}

func actor1161Reference(r *sackByteReader, p *int) archiveIndex {
	start := *p
	tag, back := r.tag(p)
	if tag == 0 || r.err != nil {
		return 0
	}
	if back {
		loc, ok := r.byIndex[tag]
		if !ok || loc.Off >= start {
			r.err = fmt.Errorf("invalid archive backref %d at %d", tag, start)
			return tag
		}
		switch loc.Class {
		case "Unit", "Human", "Humanoid", "Diary":
			return tag
		}
		*p = start
		return r.reference(p, 0)
	}
	if tag == 0xffff {
		schema, n := r.number(p, 2), r.number(p, 2)
		if schema != 1 || n == 0 || n > 32 {
			r.err = fmt.Errorf("class header at %d", start)
			return 0
		}
		name := string(r.take(p, int(n)))
		if loc, ok := r.byOff[*p]; !ok || loc.Class != name {
			r.err = fmt.Errorf("class header/location mismatch at %d", start)
			return 0
		}
	}
	loc, ok := r.byOff[*p]
	if !ok {
		r.err = fmt.Errorf("no object at %d", *p)
		return 0
	}
	if loc.Class == "Diary" {
		for _, width := range []int{4, 2} {
			n := r.number(p, 2)
			if n == 65535 {
				n = r.number(p, 4)
			}
			if r.err != nil || n > 65536 || uint64(n)*uint64(width) > uint64(len(r.body)-*p) {
				r.err = fmt.Errorf("Diary count at %d", *p)
				return 0
			}
			r.take(p, int(n)*width)
		}
		r.take(p, 4)
		return loc.ArchiveIndex
	}
	*p = start
	return r.reference(p, 0)
}

func readActorRoots(f *sav.File, raw []byte) ([]actor1161Record, *sackByteReader, map[archiveIndex]archiveIndex, error) {
	document, os, err := sav.DecodeDocumentDataWithOrigins(raw)
	if err != nil {
		return nil, nil, nil, err
	}
	locs, err := f.DocumentObjectLocations()
	if err != nil {
		return nil, nil, nil, err
	}
	actors, err := f.DocumentActorLocations()
	if err != nil {
		return nil, nil, nil, err
	}
	out, reader, origins, err := actor1161ReadLocations(f.Body, actors, locs, os)
	if err != nil {
		return out, reader, origins, err
	}
	current, err := milestoneActorCurrentInputs(&document)
	if err != nil {
		return nil, reader, origins, err
	}
	itemModes, err := nativeActorReadItemModes(&document, f)
	if err != nil {
		return nil, reader, origins, err
	}
	for i := range out {
		out[i].current = current[origins[out[i].loc.ArchiveIndex]]
		out[i].items = &itemModes
	}
	return out, reader, origins, nil
}

type actor1161Population struct{ live, rawOnly, books, spellRefs, effects, u68 int }

func actor1161WorldDifferences(roots []actor1161Record, r *sackByteReader, origins map[archiveIndex]archiveIndex, state *SnapshotSAVDocument, world *sim.World, contexts ...*Mission) ([]string, actor1161Population) {
	return actorRootEntityDifferences(roots, r, origins, state, world, world.Entities(), contexts...)
}

func actorRootEntityDifferences(roots []actor1161Record, r *sackByteReader, origins map[archiveIndex]archiveIndex, state *SnapshotSAVDocument, world *sim.World, observed []sim.Entity, contexts ...*Mission) ([]string, actor1161Population) {
	var differences []string
	var pop actor1161Population
	add := func(format string, args ...any) { differences = append(differences, fmt.Sprintf(format, args...)) }
	if state == nil {
		return []string{"actor item identities absent"}, pop
	}
	modes, modeErr := nativeActorReadModes(state.Document)
	if modeErr != nil {
		return []string{"actor modes: " + modeErr.Error()}, pop
	}
	if state.Objects == nil && (!modes.present || modes.inventory == nil || modes.inventory.Present) {
		return []string{"actor item identities absent"}, pop
	}
	subjects, subjectDifferences := newMilestoneActorSubjects(observed, state, contexts...)
	differences = append(differences, subjectDifferences...)
	entities := subjects.byArchive
	ids := map[archiveIndex]sim.SavedObjectID{}
	if state.Objects != nil {
		for _, b := range state.Objects.Items {
			ids[b.ObjectIndex] = b.ID
		}
	}
	bindings := map[sim.EntityID]archiveIndex{}
	for _, b := range state.Actors {
		bindings[b.EntityID] = b.ObjectIndex
	}
	active := map[[2]uint32]sim.ActiveEffect{}
	for _, e := range world.ActiveEffects() {
		key := [2]uint32{uint32(e.Target), uint32(e.Spell)}
		if _, duplicate := active[key]; duplicate {
			add("live attachment target/Spell aliases")
		}
		active[key] = e
	}
	itemModes := nativeActorItemModes{}
	if len(roots) != 0 && roots[0].items != nil {
		itemModes = *roots[0].items
	}
	if itemModes.present {
		// ID0/token absence uses a retained Document carrier. This raw-to-
		// retained comparison is separate from every actual holder value.
		for _, d := range actor1161DocumentDifferences(roots, r, origins, state.Document) {
			add("retained item/edge: %s", d)
		}
	}
	itemLocations := map[sim.SavedObjectID][]sim.SavedItemLocation{}
	liveItemActors := map[sim.EntityID]bool{}
	expectedEffects := 0
	for _, a := range roots {
		prefix := fmt.Sprintf("actor%d %s", a.loc.ArchiveIndex, a.loc.Class)
		e, ok, native, issue := subjects.actor(a.loc.ArchiveIndex, a.loc.Off, a.loc.Class,
			binary.LittleEndian.Uint32(r.body[a.loc.Off+29:]), binary.LittleEndian.Uint32(r.body[a.loc.Off+12:]), origins[a.loc.ArchiveIndex], a.current)
		if issue != "" {
			add("%s %s", prefix, issue)
		}
		if !ok {
			owned, ownerIssue := subjects.terminal(a.loc.ArchiveIndex, a.loc.Off, a.loc.Class,
				binary.LittleEndian.Uint32(r.body[a.loc.Off+29:]), binary.LittleEndian.Uint32(r.body[a.loc.Off+12:]), origins[a.loc.ArchiveIndex], a.current, a.stage, a.hp, a.maxHP, r.body[a.loc.Off:a.loc.Off+4])
			if ownerIssue != "" {
				add("%s %s", prefix, ownerIssue)
			}
			if owned {
				pop.rawOnly++
				continue
			}
			if native || a.stage == 1 || a.stage == 0 && a.hp > 0 {
				add("%s eligible raw actor missing live carrier", prefix)
			} else {
				pop.rawOnly++
			}
			continue
		}
		pop.live++
		liveItemActors[e.ID] = true
		class := uint8(1)
		if a.loc.Class == "Human" {
			class = 2
		}
		if a.loc.Class == "Humanoid" {
			class = 3
		}
		if !native && (e.SourceBinding.Class != class || e.SourceBinding.Identity != binary.LittleEndian.Uint32(r.body[a.loc.Off+29:]) || e.SourceBinding.RuntimeID != binary.LittleEndian.Uint32(r.body[a.loc.Off+12:]) || bindings[e.ID] != origins[a.loc.ArchiveIndex]) {
			add("%s source/Document identity differs", prefix)
		}
		pack, ok := world.CarriedStacks(e.ID)
		if !ok {
			add("%s pack absent", prefix)
		}
		if len(pack) != len(a.refs["Inventory"]) {
			add("%s pack length %d raw%d", prefix, len(pack), len(a.refs["Inventory"]))
		}
		for i, ref := range a.refs["Inventory"] {
			if i >= len(pack) {
				break
			}
			row := r.source.rows[ref]
			if row == nil {
				add("%s raw pack item%d absent", prefix, ref)
				continue
			}
			id := ids[origins[ref]]
			location := sim.SavedItemLocation{Owner: sim.SavedObjectOwner{Kind: sim.SavedOwnerActorPack, Entity: e.ID}, Index: uint32(i)}
			if id != 0 {
				itemLocations[id] = append(itemLocations[id], location)
			}
			differences = append(differences, nativeActorItemDifferences(fmt.Sprintf("%s pack slot%d item%d", prefix, i, ref), pack[i], ref, false, location, r, origins, ids, state, world, itemModes)...)
		}
		worn, ok := world.EquippedItems(e.ID)
		if !ok {
			add("%s equipment absent", prefix)
		}
		expected := make([]archiveIndex, sim.EquipSlots)
		copy(expected, a.refs["Worn"])
		expected[0] = a.refs["HeldWeapon"][0]
		expected[1] = a.refs["HeldShield"][0]
		for slot, ref := range expected {
			if ref == 0 {
				if !worn[slot].Empty() {
					add("%s worn slot%d expected empty", prefix, slot)
				}
				continue
			}
			row := r.source.rows[ref]
			if row == nil {
				add("%s raw worn item%d absent", prefix, ref)
				continue
			}
			id := ids[origins[ref]]
			location := sim.SavedItemLocation{Owner: sim.SavedObjectOwner{Kind: sim.SavedOwnerActorWorn, Entity: e.ID, Slot: uint32(slot + 1)}}
			if id != 0 {
				itemLocations[id] = append(itemLocations[id], location)
			}
			differences = append(differences, nativeActorItemDifferences(fmt.Sprintf("%s worn slot%d item%d", prefix, slot, ref), sim.StackItem(worn[slot], 1), ref, true, location, r, origins, ids, state, world, itemModes)...)
		}
		n := 0
		registry := world.SavedObjects()
		if registry != nil {
			for _, c := range registry.Containers {
				if c.Owner.Kind != sim.SavedOwnerActorPack || c.Owner.Entity != e.ID {
					continue
				}
				n++
				want := make([]sim.SavedObjectID, len(a.refs["Inventory"]))
				for i, x := range a.refs["Inventory"] {
					want[i] = ids[origins[x]]
				}
				if c.Present != (a.values["HasInventory"] != 0) || c.InsertIndex != a.values["Inventory1C"] || c.Accumulator != int32(a.values["Inventory20"]) || !slices.Equal(c.Items, want) {
					add("%s live container presence/header/identities differ", prefix)
				}
			}
		}
		if issue := nativeActorContainerDifference(a, e, pack, native, modes, registry, n); issue != "" {
			add("%s %s", prefix, issue)
		}
		book := sim.Spellbook{State: sim.BookAbsent}
		mask := uint32(0)
		if a.values["HasSpellbook"] != 0 {
			pop.books++
			book.State = sim.BookPresent
		}
		for slot, ref := range a.refs["Spells"] {
			if ref == 0 {
				continue
			}
			pop.spellRefs++
			s := r.source.rows[ref]
			if s == nil {
				add("%s raw spell%d absent", prefix, ref)
				continue
			}
			id := s.values["S08"]
			if id < 1 || id > 28 || id != uint32(slot+1) {
				add("%s unsupported spell slot%d/id%d", prefix, slot+1, id)
				continue
			}
			mask |= 1 << id
			book.Slots[id-1] = sim.BookSpell{Range: uint8(s.values["S09"]), Defensive: uint8(s.values["S0A"]), ManaCost: uint16(s.values["S0C"])}
		}
		differences = append(differences, nativeActorBookDifferences(prefix, e, book, mask, native, modes, world)...)
		if a.refs["U68"][0] != 0 {
			pop.u68++
		}
		for _, ref := range a.refs["Effects"] {
			pop.effects++
			expectedEffects++
			raw := r.source.rows[ref]
			if raw == nil {
				add("%s raw Effect%d absent", prefix, ref)
				continue
			}
			id, kind, mode, operand := raw.values["E0C"], raw.values["E3C"], raw.values["E3D"], raw.values["E40"]
			kinds := map[uint32]sim.EffectKind{6: sim.EffectHealth, 8: sim.EffectHealthRegeneration, 11: sim.EffectManaRegeneration, 16: sim.EffectAbsorption, 17: sim.EffectSpeed, 19: sim.EffectScanRange, 21: sim.EffectProtectionFire, 22: sim.EffectProtectionWater, 23: sim.EffectProtectionAir, 24: sim.EffectProtectionEarth, 38: sim.EffectInvisible, 39: sim.EffectBless, 40: sim.EffectCurse}
			want := kinds[kind]
			// The original's own invisibility (row 15) and Bless (row 23)
			// attachments hold kind 0 (SAV-1397, rows by MAGIC-437).
			if kind == 0 && id == 15 {
				want = sim.EffectInvisible
			} else if kind == 0 && id == 23 {
				want = sim.EffectBless
			}
			got, found := active[[2]uint32{uint32(e.ID), id}]
			if !found || want == sim.EffectNone || !nativeActorCasterMatches(got, e.ID, id, native, modes) || got.Kind != want || uint32(got.Mode) != mode || got.Magnitude != int32(int16(operand)) || got.Remaining != uint16(operand>>16) {
				add("%s live Effect%d differs from raw id%d/kind%d/mode%d/operand%d", prefix, ref, id, kind, mode, operand)
			}
			bound := 0
			if state.ActorEffects != nil {
				for _, b := range state.ActorEffects.Rows {
					if b.Entity == e.ID && uint32(b.Spell) == id && b.ObjectIndex == origins[ref] {
						bound++
					}
				}
			}
			if bound != 1 {
				add("%s Effect%d exact binding population%d", prefix, ref, bound)
			}
		}
	}
	differences = append(differences, nativeActorItemLocationDifferences(itemLocations, liveItemActors, world)...)
	if len(entities) != 0 {
		add("unexpected live actor population%d", len(entities))
	}
	if n := subjects.unexpectedNative(); n != 0 {
		add("unexpected native actor subject population%d", n)
	}
	if modes.casters != nil && len(modes.casters) != expectedEffects {
		add("native effect caster policy population%d expected%d", len(modes.casters), expectedEffects)
	}
	if len(active) != expectedEffects {
		add("live effect population%d expected%d", len(active), expectedEffects)
	}
	if state.ActorEffects == nil || state.ActorEffects.Unavailable != "" {
		add("initial actor-effect projection unavailable")
	}
	return differences, pop
}

func actor1161ReadLocations(body []byte, actors []sav.DocumentActorLocation, locs []sav.DocumentObjectLocation, origins []sav.DocumentObjectOrigin) ([]actor1161Record, *sackByteReader, map[archiveIndex]archiveIndex, error) {
	population, err := unit1158Read(body, actors, locs, origins)
	if err != nil {
		return nil, nil, nil, err
	}
	admission := map[archiveIndex]unitCombatRecord{}
	for _, row := range population.records {
		admission[row.archive] = row
	}
	r := &sackByteReader{body: body, byIndex: map[archiveIndex]sav.DocumentObjectLocation{}, byOff: map[int]sav.DocumentObjectLocation{}, source: sackByteSource{rows: map[archiveIndex]*sackByteRecord{}}}
	for _, loc := range locs {
		if loc.ArchiveIndex == 0 || loc.Off < 0 || loc.Off >= len(body) {
			return nil, r, nil, fmt.Errorf("invalid object location")
		}
		if _, ok := r.byIndex[loc.ArchiveIndex]; ok {
			return nil, r, nil, fmt.Errorf("duplicate object identity")
		}
		if _, ok := r.byOff[loc.Off]; ok {
			return nil, r, nil, fmt.Errorf("duplicate object start")
		}
		r.byIndex[loc.ArchiveIndex] = loc
		r.byOff[loc.Off] = loc
	}
	out := make([]actor1161Record, 0, len(actors))
	for _, loc := range actors {
		a := actor1161Record{loc: loc, stage: admission[loc.ArchiveIndex].stage, hp: admission[loc.ArchiveIndex].hp, maxHP: admission[loc.ArchiveIndex].maxHP, values: map[string]uint32{}, counts: map[string]uint32{}, refs: map[string][]archiveIndex{}}
		p := loc.Off + 37
		a.counts["Effects"], a.refs["Effects"] = r.list(&p, 0)
		if p != loc.RoutesOff && r.err == nil {
			r.err = fmt.Errorf("actor %d effects endpoint %d != routes %d", loc.ArchiveIndex, p, loc.RoutesOff)
		}
		p = loc.ControlOff + 19
		a.refs["HeldWeapon"] = []archiveIndex{actor1161Reference(r, &p)}
		a.refs["HeldShield"] = []archiveIndex{actor1161Reference(r, &p)}
		if p != loc.StateOff && r.err == nil {
			r.err = fmt.Errorf("actor %d held endpoint %d != state %d", loc.ArchiveIndex, p, loc.StateOff)
		}
		p = loc.StateOff
		n := r.number(&p, 1)
		if n == 255 {
			return nil, r, nil, fmt.Errorf("extended CString not covered by this bounded actor reader")
		}
		r.take(&p, int(n)+55)
		a.refs["U68"] = []archiveIndex{actor1161Reference(r, &p)}
		a.values["HasInventory"] = r.number(&p, 1)
		if a.values["HasInventory"] != 0 {
			a.counts["Inventory"], a.refs["Inventory"] = r.list(&p, 0)
			a.values["Inventory1C"] = r.number(&p, 4)
			a.values["Inventory20"] = r.number(&p, 4)
		}
		a.values["HasSpellbook"] = r.number(&p, 1)
		if a.values["HasSpellbook"] != 0 {
			a.values["SpellsHeader"] = r.number(&p, 4)
			a.counts["Spells"] = r.number(&p, 4)
			n := a.counts["Spells"]
			if r.err != nil || n > 65536 || n > 0 && uint64(n-1)*2 > uint64(len(r.body)-p) {
				return nil, r, nil, fmt.Errorf("book count exceeds bounded tags")
			}
			a.refs["Spells"] = nil
			for k := uint32(1); k < a.counts["Spells"]; k++ {
				a.refs["Spells"] = append(a.refs["Spells"], r.reference(&p, 0))
			}
		}
		for _, name := range []string{"U5C", "U64", "U44", "U40"} {
			a.values[name] = r.number(&p, 4)
		}
		a.values["U48"] = r.number(&p, 1)
		if loc.Class != "Unit" {
			if p != loc.HumanoidXPOff && r.err == nil {
				r.err = fmt.Errorf("actor %d Unit endpoint %d != XP %d", loc.ArchiveIndex, p, loc.HumanoidXPOff)
			}
			r.take(&p, 24)
			for range 12 {
				a.refs["Worn"] = append(a.refs["Worn"], r.reference(&p, 0))
			}
			a.refs["Diary"] = []archiveIndex{actor1161Reference(r, &p)}
		}
		if r.err != nil {
			return nil, r, nil, fmt.Errorf("actor %d %s: %w", loc.ArchiveIndex, loc.Class, r.err)
		}
		out = append(out, a)
	}
	return out, r, population.origins, nil
}

func actor1161DocumentDifferences(roots []actor1161Record, r *sackByteReader, origins map[archiveIndex]archiveIndex, doc *sav.DocumentData) []string {
	if doc == nil {
		return []string{"missing actor-root Document"}
	}
	var differences []string
	// The reused child comparator owns item roots only. This detached read view
	// removes the unrelated World sack root assertion, never an actual object.
	detached := *doc
	if doc.World != nil {
		world := *doc.World
		detached.World = &world
		world.Sacks = nil
	} else {
		// This comparator checks child rows, with an empty unrelated sack
		// root list. City actor children do not require a live mission world.
		detached.World = &sav.DocumentWorldData{}
	}
	differences = append(differences, sackDocumentDifferences(r.source, origins, &detached)...)
	for _, a := range roots {
		prefix := fmt.Sprintf("actor %d %s", a.loc.ArchiveIndex, a.loc.Class)
		local := origins[a.loc.ArchiveIndex]
		if local == 0 || int(local) > len(doc.Objects) {
			differences = append(differences, prefix+": missing DTO")
			continue
		}
		got := &doc.Objects[local-1]
		if got.Class != a.loc.Class {
			differences = append(differences, prefix+": DTO class differs")
		}
		for name, want := range a.values {
			n := 0
			for _, v := range got.Values {
				if v.Name == name {
					n++
					if v.Value != want {
						differences = append(differences, fmt.Sprintf("%s %s doc=%d raw=%d", prefix, name, v.Value, want))
					}
				}
			}
			if n != 1 {
				differences = append(differences, fmt.Sprintf("%s %s field count %d", prefix, name, n))
			}
		}
		for name, want := range a.counts {
			v, n := uint32(0), 0
			for _, c := range got.Counts {
				if c.Name == name {
					v = c.Count
					n++
				}
			}
			if v != want || n != 1 {
				differences = append(differences, fmt.Sprintf("%s count %s %d/%d raw=%d", prefix, name, v, n, want))
			}
		}
		for name, refs := range a.refs {
			expected := make([]archiveIndex, len(refs))
			for i, x := range refs {
				expected[i] = origins[x]
				if x != 0 && expected[i] == 0 {
					differences = append(differences, fmt.Sprintf("%s missing target %d", prefix, x))
				}
			}
			var actual []archiveIndex
			n := 0
			for _, v := range got.RefSlots {
				if v.Name == name {
					actual = v.Objects
					n++
				}
			}
			if !slices.Equal(actual, expected) || n != 1 {
				differences = append(differences, fmt.Sprintf("%s refs %s doc=%v raw=%v fields=%d", prefix, name, actual, expected, n))
			}
		}
	}
	return differences
}
