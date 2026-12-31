package sim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"

	"againrom/pkg/intmath"
)

// Outpost is one type-10 Outpost (R2-ENGINE-510): the computer Group of Owner
// it watches, the cell and radius its members come back over, the reload and
// the countdown in container passes, whether the countdown runs, and each
// member with the template it is re-created from.
type Outpost struct {
	Owner, Group uint32
	X, Y         int32
	Radius       uint8
	Reload       int32
	Countdown    int32
	Counting     bool
	Members      []OutpostMember
	KeepsID      bool `json:",omitempty"`
	// HasAction and Action are the script action the Outpost runs at its build
	// and after each return: an entry's slot (R2-ENGINE-510, R2-ENGINE-4084),
	// or the index of the action naming its Group (MISSION-099).
	HasAction bool  `json:",omitempty"`
	Action    int32 `json:",omitempty"`
}

// OutpostMember is one member's template: the actor as he stood when the
// Outpost was built, with what he wore and carried.
type OutpostMember struct {
	ID      EntityID
	Body    *Entity `json:",omitempty"`
	Worn    [EquipSlots]ItemInstance
	Carried []ItemStack `json:",omitempty"`
	// Positions is what he wore in the places a mod adds.
	Positions []Position `json:",omitempty"`
}

// Clone returns a copy that shares no slice or pointer with m.
func (m OutpostMember) Clone() OutpostMember {
	m.Worn = cloneEquipment(m.Worn)
	m.Carried = cloneStacks(m.Carried)
	if len(m.Carried) == 0 {
		m.Carried = nil
	}
	m.Positions = ClonePositions(m.Positions)
	if len(m.Positions) == 0 {
		m.Positions = nil
	}
	if m.Body != nil {
		body := *m.Body
		m.Body = &body
	}
	return m
}

// memberItem is an item as a template states it: no registry or record
// identity, no loaded bytes, a stated weight, and no weapon definition or
// effects marker. Each return makes a new item of it.
func (w *World) memberItem(item ItemInstance) ItemInstance {
	item = item.Clone()
	item.ObjectID, item.NativeRecord, item.LoadedWord = 0, nil, 0
	if !item.WeightPresent {
		item.Weight, item.WeightPresent = w.itemWeightOf(item.Code), true
	}
	item.SourceEquipment.Definition = SourceWeaponDefinition{}
	item.SourceEquipment.EffectsUnsupported = false
	return item
}

// memberStacks is a container as a template states it, no stack wider than
// one record's count.
func (w *World) memberStacks(carried []ItemStack) []ItemStack {
	var out []ItemStack
	for _, st := range carried {
		item := w.memberItem(st.Instance())
		for count := st.Count; count != 0; {
			part := min(count, uint32(maxBodyCount))
			out = append(out, StackItem(item, part))
			count -= part
		}
	}
	return out
}

// memberTemplate is entity i as the Outpost builds him again.
func (w *World) memberTemplate(i int) OutpostMember {
	body := departedEntity(w.entities[i])
	m := OutpostMember{ID: body.ID, Body: &body}
	for slot, item := range Worn(&w.equipment[i]) {
		if !item.Empty() {
			m.Worn[slot] = w.memberItem(item)
		}
	}
	for _, p := range w.positions[body.ID] {
		p.Item = w.memberItem(p.Item)
		p.Reference, p.Handle = 0, 0
		m.Positions = append(m.Positions, p)
	}
	m.Carried = w.memberStacks(w.carried[i])
	if len(m.Carried) > maxBodyCarried {
		m.Carried = m.Carried[:maxBodyCarried]
	}
	return m
}

// OutpostMap is what a map gives the type-10 pass: whether the pass runs
// (type-0 dword 0x84 above 1, R2-ENGINE-509) and the entries in file order.
// Whether a map's Outposts keep the members' spread as the radius is the
// build's OutpostSpread (R2-ENGINE-511).
// Rule is the entry's: gate, owners, delay, member ids.
type OutpostMap struct {
	Runs    bool
	Entries []OutpostEntry
	Rule    OutpostRule
	// Scale is the percent every group's return time is taken at, 0 for the
	// unchanged time (R2-ENGINE-4955).
	Scale int32
	// SecondRefs are the actions whose second group reference names a group.
	SecondRefs []OutpostRef
}

// OutpostRef is a compiled instant's index and the group it names second.
type OutpostRef struct {
	Group  uint32
	Action int32
}

// OutpostRule is the part of the type-10 pass an entry states as data: whether
// the pass ignores the map's gate, takes a group of any owner, returns each
// member to its own cell with no spread radius, and keeps member ids.
type OutpostRule struct {
	IgnoresGate bool
	AnyOwner    bool
	OwnCells    bool
	KeepsID     bool
	// RunsActions runs each Outpost's action inside the pass, as it is built.
	RunsActions bool
}

// MapOutpostRule is the rule of a map's own type-10 entries.
var MapOutpostRule = OutpostRule{IgnoresGate: false, AnyOwner: false, OwnCells: false, KeepsID: false, RunsActions: false}

// SessionOutpostRule is the rule of a multiplayer session's map.
var SessionOutpostRule = OutpostRule{IgnoresGate: true, AnyOwner: true, OwnCells: true, KeepsID: true, RunsActions: true}

// OutpostEntry is the part of a type-10 entry the pass carries: the group
// number it matches, the reload percent, the flag bits (R2-ASSET-120) and the
// action slot its position names, OutpostNoAction for none.
type OutpostEntry struct {
	Group   uint32
	Percent int32
	Flags   uint32
	Action  int32
}

// OutpostNoAction is an entry whose position names no action node.
const OutpostNoAction int32 = -1

const (
	// outpostScale is S of R2-ENGINE-1819: the constructor's 100.
	outpostScale = 100
	// outpostPercent is the reload percent of a group no entry names, in both
	// games (DIV-5303).
	outpostPercent = 120
	// outpostKeepsSpread is the entry flag whose absence sets the radius to 0.
	outpostKeepsSpread = 2
	// outpostRunsAction is the entry flag that sets the action; a matching
	// entry without it sets none (R2-ENGINE-1670).
	outpostRunsAction = 1
)

// reload is the countdown of a group whose reload percent is percent, in
// container passes (R2-ENGINE-4955).
func (in OutpostMap) reload(percent int32) int32 {
	scale := int64(in.Scale)
	if scale == 0 {
		scale = outpostScale
	}
	return intmath.Clamp32(int64(percent) * scale / 100)
}

// DeclareOutposts runs the type-10 pass over the World's Group registry: one
// Outpost for every Group of a computer owner that has a listed member, at
// the members' centre, with each member's template; matching entries apply
// in file order (R2-ENGINE-510, R2-ENGINE-1816). A game without Outposts and
// a map whose gate is shut build none.
func (w *World) DeclareOutposts(in OutpostMap) {
	w.outposts = nil
	if !in.Rule.IgnoresGate && (!w.game.outposts || !in.Runs) {
		return
	}
	spread := w.build.OutpostSpread && !in.Rule.OwnCells
	// Read by index: an action run inside the pass may change the registry.
	for n := 0; n < len(w.savedGroups.Groups); n++ {
		g := w.savedGroups.Groups[n]
		owner := g.Owner.Owner
		if owned, human := w.slotControl(owner); g.Owner.Class != 1 || !(owned || in.Rule.AnyOwner) || human {
			continue
		}
		var members []int
		for _, m := range g.Members {
			if i := indexOfEntity(w.entities, m.Entity); m.Bound && i >= 0 && w.scriptCountsMember(w.entities[i]) {
				members = append(members, i)
			}
		}
		if len(members) == 0 {
			continue
		}
		o := Outpost{Owner: owner, Group: g.Selector, Reload: in.reload(outpostPercent), KeepsID: in.Rule.KeepsID}
		o.X, o.Y = w.groupCentroid(members, subCellMean)
		if spread {
			o.Radius = memberExtent(w.entities, members)
		}
		for _, e := range in.Entries {
			if e.Group != o.Group {
				continue
			}
			o.Reload = in.reload(e.Percent)
			if e.Flags&outpostKeepsSpread == 0 {
				o.Radius = 0
			}
			o.HasAction = e.Flags&outpostRunsAction != 0 && e.Action >= 0
			o.Action = 0
			if o.HasAction {
				o.Action = e.Action
			}
		}
		if w.game.groupOutpostAction {
			o.Action, o.HasAction = w.firstGroupAction(o.Group, in.SecondRefs)
		}
		o.Countdown = o.Reload
		for _, i := range members {
			t := w.memberTemplate(i)
			// The member comes back with the weapon definition its class gave
			// it, so a built-in weapon stays on the body at death.
			if live := w.equipment[i][slotWeapon]; !t.Worn[slotWeapon].Empty() && live.innateWeapon() {
				t.Worn[slotWeapon].SourceEquipment.Definition = live.SourceEquipment.Definition
			}
			o.Members = append(o.Members, t)
		}
		w.outposts = append(w.outposts, o)
		if in.Rule.RunsActions {
			w.runOutpostAction(o)
		}
	}
}

// firstGroupAction is the index of the first action, in file order, whose
// first or second Group reference is group (MISSION-099, TRIG-REC-011).
func (w *World) firstGroupAction(group uint32, second []OutpostRef) (int32, bool) {
	if w.script != nil {
		for i, in := range w.script.instants {
			if in.HasGroup && in.Group == group || slices.Contains(second, OutpostRef{Group: group, Action: int32(i)}) {
				return int32(i), true
			}
		}
	}
	return 0, false
}

// RunBuiltOutpostActions runs each built Outpost's action once, in build
// order: the step of a fresh start whose pass did not run them itself, which a
// LOAD leaves out (R2-ENGINE-4504).
func (w *World) RunBuiltOutpostActions() {
	for _, o := range slices.Clone(w.outposts) {
		w.runOutpostAction(o)
	}
}

// runOutpostAction runs an Outpost's action once through the script's runner,
// by index where the Group named it and by slot where an entry did; an Outpost
// with none runs nothing.
func (w *World) runOutpostAction(o Outpost) {
	if o.HasAction {
		w.runSlotAction(o.Action, w.game.groupOutpostAction, 0)
	}
}

// memberExtent is the larger of the members' x and y extents, held to a byte.
func memberExtent(ents []Entity, members []int) uint8 {
	lo, hi := cellOf(&ents[members[0]]), cellOf(&ents[members[0]])
	for _, i := range members {
		c := cellOf(&ents[i])
		lo.x, lo.y, hi.x, hi.y = min(lo.x, c.x), min(lo.y, c.y), max(hi.x, c.x), max(hi.y, c.y)
	}
	return uint8(min(max(hi.x-lo.x, hi.y-lo.y), 255))
}

// Outposts returns the World's Outposts as fresh copies.
func (w *World) Outposts() []Outpost {
	out := make([]Outpost, len(w.outposts))
	for i, o := range w.outposts {
		out[i] = o.clone()
	}
	return out
}

func (o Outpost) clone() Outpost {
	o.Members = slices.Clone(o.Members)
	for i := range o.Members {
		o.Members[i] = o.Members[i].Clone()
	}
	return o
}

// AdoptLoadedOutposts joins the map's templates to the loaded population.
// The ordinary records have no countdown (R2-SESSION-503). Start at the map
// delay unless the saved policy supplies the remaining passes.
func (w *World) AdoptLoadedOutposts(start *World) {
	if start == nil || !w.game.outposts {
		return
	}
	ids := make(map[uint16][]EntityID)
	for _, e := range w.entities {
		ids[e.MapUnitID] = append(ids[e.MapUnitID], e.ID)
	}
	for _, d := range w.originalDead {
		if indexOfEntity(w.entities, d.ID) < 0 {
			ids[d.Source.MapUnitID] = append(ids[d.Source.MapUnitID], d.ID)
		}
	}
	for _, d := range w.currentTerminalActors {
		if d.MapUnitID != 0 && len(ids[d.MapUnitID]) == 0 {
			ids[d.MapUnitID] = []EntityID{d.ID}
		}
	}
	loaded := start.Outposts()
	for _, o := range loaded {
		for i := range o.Members {
			m := &o.Members[i]
			key := m.Body.MapUnitID
			list := ids[key]
			at := 0
			if key == 0 || len(list) > 1 {
				at = slices.IndexFunc(list, func(id EntityID) bool {
					j := indexOfEntity(w.entities, id)
					return j >= 0 && w.entities[j].Owner == o.Owner && w.entities[j].Group == o.Group
				})
			}
			if at >= 0 && at < len(list) {
				m.ID = list[at]
				ids[key] = slices.Delete(list, at, at+1)
			} else {
				id, ok := w.NextEntityID()
				if !ok {
					return
				}
				m.ID = id
				w.ReserveEntityIDs([]EntityID{id})
			}
			m.Body.ID = m.ID
		}
	}
	w.outposts = loaded
}

// setOutpostCountdown is action 31 in both games (R2-ENGINE-1701,
// R2-ENGINE-1820): every Outpost whose group number is group takes
// countdown, unscaled. A countdown that has not started still waits for the
// members.
func (w *World) setOutpostCountdown(group uint32, countdown int32) {
	w.outposts = slices.Clone(w.outposts)
	for i := range w.outposts {
		if w.outposts[i].Group == group {
			w.outposts[i].Countdown = countdown
		}
	}
}

// outpostPass is slot 5 of each Outpost, once per container pass
// (R2-ENGINE-1817): the countdown starts once no member stands below decay
// stage 3, and from then counts down each pass; when the value before the
// step is 0 or below and the Group lists no member, the members come back
// (R2-ENGINE-1818). An Outpost with no member does nothing.
func (w *World) outpostPass() {
	if len(w.outposts) == 0 {
		return
	}
	w.outposts = slices.Clone(w.outposts)
	for k := range w.outposts {
		if len(w.outposts[k].Members) != 0 && w.outpostDue(&w.outposts[k]) {
			w.returnOutpostMembers(k)
		}
	}
}

func (w *World) outpostDue(o *Outpost) bool {
	if !o.Counting {
		for _, m := range o.Members {
			if i := indexOfEntity(w.entities, m.ID); i >= 0 && w.entities[i].Decay < decayDarkStage {
				return false
			}
		}
		o.Counting = true
	}
	before := o.Countdown
	o.Countdown--
	if before > 0 {
		return false
	}
	return !w.outpostListsMember(o, false)
}

// outpostListsMember reports whether the Outpost's Group lists a member on
// the map: any bound one, or else one the script counts.
func (w *World) outpostListsMember(o *Outpost, bound bool) bool {
	g := w.outpostGroup(o.Owner, o.Group)
	if g == nil {
		return false
	}
	for _, m := range g.Members {
		if i := indexOfEntity(w.entities, m.Entity); m.Bound && i >= 0 && (bound || w.scriptCountsMember(w.entities[i])) {
			return true
		}
	}
	return false
}

// outpostGroup is owner's Group with the selector, nil when none holds it.
func (w *World) outpostGroup(owner, selector uint32) *SavedGroup {
	for i := range w.savedGroups.Groups {
		g := &w.savedGroups.Groups[i]
		if g.Owner.Class == 1 && g.Owner.Owner == owner && g.Selector == selector {
			return g
		}
	}
	return nil
}

// returnOutpostMembers re-creates each member from its template through the
// one actor builder and re-forms the Group; a member still standing stays as
// it is, and one the positioning search places nowhere does not come back on
// this pass (R2-ENGINE-531, R2-ENGINE-1818). Any member placed restarts the
// countdown.
func (w *World) returnOutpostMembers(k int) {
	o := w.outposts[k]
	var placed []EntityID
	for _, m := range o.Members {
		if id, ok := w.recreateOutpostMember(o, m); ok {
			placed = append(placed, id)
		}
	}
	if len(placed) != 0 {
		w.outposts[k].Counting, w.outposts[k].Countdown = false, w.outposts[k].Reload
		w.reformOutpostGroup(o.Owner, o.Group, placed)
	}
	// The action runs once after the member loop, not once per member
	// (R2-ENGINE-4084).
	w.runOutpostAction(o)
}

// rebuildUnderOwnID removes the member's body, takes its unit off the dead
// list and keeps its id, around the Outpost at its radius, else on its start
// cell at radius 0.
func rebuildUnderOwnID(w *World, o Outpost, m OutpostMember) (EntityID, cell, int32, bool) {
	leaving := unitLeave{way: outpostReturns, id: m.ID}
	if i := indexOfEntity(w.entities, m.ID); i >= 0 {
		if w.entities[i].Decay < decayDarkStage || !w.remove([]EntityID{m.ID}, &leaving) {
			return 0, cell{}, 0, false
		}
	} else {
		leaving.apply(w, finishRemoval)
	}
	if o.Radius != 0 {
		return m.ID, cell{x: o.X, y: o.Y}, int32(o.Radius), true
	}
	return m.ID, cellOf(m.Body), 0, true
}

// recreateOutpostMember builds the member again from its template under its
// own id by the positioning row, in both games (DIV-5303). It takes the runtime
// id of its map id as at map build (R2-ENGINE-5051, R2-ENGINE-2834).
func (w *World) recreateOutpostMember(o Outpost, m OutpostMember) (EntityID, bool) {
	reuse, at, r, ok := rebuildUnderOwnID(w, o, m)
	if !ok {
		return 0, false
	}
	t := m.Clone()
	body := *t.Body
	body.Group, body.CommandGroup = o.Group, 0
	id, err := w.createActor(body, t.Carried, t.Worn, at.x, at.y, freeCellSearch(at.x, at.y, r, secondGameSearch), true,
		actorCreationProfile{reuse: reuse, keepsID: true, ungrouped: true, level: w.innLevel(*m.Body), hasLevel: true,
			runtimeID: w.mapRuntimeID(uint32(m.Body.MapUnitID))})
	if err == nil {
		w.dressAdded(id, t.Positions)
	}
	return id, err == nil
}

// reformOutpostGroup puts the returned members in owner's Group with the
// selector, built by the mission-start Group builder and keeping the
// Group's identity; a Group the registry lost is appended to the owner's.
func (w *World) reformOutpostGroup(owner, selector uint32, ids []EntityID) {
	w.savedGroups = cloneSavedGroups(w.savedGroups)
	var members []int
	for _, id := range ids {
		if i := indexOfEntity(w.entities, id); i >= 0 {
			members = append(members, i)
		}
	}
	g, orders := w.constructedGroup(owner, selector, members, w.scriptNamedGroups(), false)
	if old := w.outpostGroup(owner, selector); old != nil {
		g.ID, g.ContainerID, g.OwnerID, g.Authored = old.ID, old.ContainerID, old.OwnerID, old.Authored
		g.Reference, g.Owner = old.Reference, old.Owner
		g.Members = append(slices.Clone(old.Members), g.Members...)
		*old = g
	} else {
		if !w.allocSavedGroup(&g, w.uniqueSavedPlayerSlot(owner), false) {
			return
		}
		w.appendSavedCommandGroup(g)
	}
	for _, o := range orders {
		if i := indexOfEntity(w.entities, o.Entity); i >= 0 {
			*w.ensureSavedOrder(i) = o
		}
	}
}

// outpostFormVersion wraps only Worlds that hold an Outpost. Older forms hold
// none.
const outpostFormVersion byte = 146

type outpostContinuation struct {
	Outposts []Outpost
}

func (w *World) appendOutposts(b []byte) []byte {
	if len(w.outposts) == 0 {
		return b
	}
	ws := beginWrapper(b)
	raw, _ := json.Marshal(outpostContinuation{Outposts: w.outposts})
	return endWrapper(append(b, raw...), ws, outpostFormVersion)
}

func (w *World) unmarshalOutposts(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed outpost section") }
	env, ok := readWrapper(data, outpostFormVersion)
	size := uint64(len(env.section()))
	if !ok || size == 0 {
		return fail()
	}
	var c outpostContinuation
	d := json.NewDecoder(bytes.NewReader(env.section()))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF || len(c.Outposts) == 0 {
		return fail()
	}
	for _, o := range c.Outposts {
		for _, m := range o.Members {
			if m.Body == nil || m.Body.ID != m.ID {
				return fail()
			}
		}
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	next.outposts = c.Outposts
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
