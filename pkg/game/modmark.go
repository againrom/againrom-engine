package game

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// modMarkFormat is the version of the mod mark's payload.
const modMarkFormat = 1

// modMark is the payload of the AgainromMods leaf: the mod set the save was
// written under, and the true value of every actor field that exceeds the
// original game's domain. The ordinary fields of the save hold the projection
// of those values into the original domain.
type modMark struct {
	Format    int    `json:"format"`
	SetDigest string `json:"set_digest"`
	mod.SetRecord
	Domain []modMarkObject `json:"domain,omitempty"`
	// Items are the document objects that hold a mod item's stand-in.
	Items     []modMarkItem     `json:"items,omitempty"`
	Positions []modMarkPosition `json:"positions,omitempty"`
	// Globals are the campaign store of mod globals by mod; in a mission
	// save, the values the mission entered with.
	Globals map[string][]modMarkGlobal `json:"globals,omitempty"`
	Live    map[string][]partySetting  `json:"live,omitempty"`
	State   map[string][]partySetting  `json:"state,omitempty"`
	// Documents are the campaign store of mod document registers by mod; in
	// a mission save, the registers the mission entered with.
	Documents map[string][]modMarkRegister `json:"documents,omitempty"`
	// Reports are the campaign's reports of won mod missions by mod.
	Reports modReportStore `json:"reports,omitempty"`
	// Hires are the sums paid for the hires the bank holds selected,
	// ascending by hire.
	Hires hireSums `json:"hires,omitempty"`
	// HireMarks are the hires a script closed or removed, ascending by hire.
	HireMarks hireMarks `json:"hire_marks,omitempty"`
	// HireCells are what the game's own cells of the hires do not hold,
	// ascending by hire and town.
	HireCells hireFacts `json:"hire_cells,omitempty"`
	// HireMods are whose hire each number of 101 to 200 is, and what is kept
	// of a mod's hire while another mod's has his number; absent from an
	// older save.
	HireMods modHires `json:"hire_mods,omitempty"`
	// Dead are the registry keys dead in the registry, sorted; absent from
	// an older save, which reads as none.
	Dead []string `json:"dead,omitempty"`
	// Locations are the party members' world-map places, sorted by key, an
	// empty list for none; absent from an older save, whose places are
	// derived from its wins.
	Locations []modMarkLocation `json:"locations,omitzero"`
	// Coded are the mod items by the codes the save's records hold; absent
	// from an older save, which names its item objects alone.
	Coded   *[]modMarkName `json:"names,omitempty"`
	Mission *missionNames  `json:"mission,omitempty"`
	Kept    *keptPart      `json:"kept,omitempty"`
}

type modMarkPosition struct {
	Member string
	// Roster is the actor of a mission who wears the item. Unit marks one who
	// is no roster member, or actor 0, and Body a kept body.
	Roster sim.EntityID `json:"roster,omitempty"`
	Unit   bool         `json:"unit,omitempty"`
	Body   bool         `json:"body,omitempty"`
	modMarkItem
	Position sim.Position
	// Marked is the Inn enchant builder's mark, which an item's own record
	// does not hold.
	Marked bool `json:"marked,omitempty"`
}

// party reports a mark of the party the save enters with.
func (p modMarkPosition) party() bool { return p.Roster == 0 && !p.Unit && !p.Body }

func (s Snapshot) markedPositions(t *mapload.Table) []modMarkPosition {
	list := modMarkPositions(s.Party, t)
	var ids []sim.EntityID
	for id, p := range s.CurrentRoster {
		if len(p.Positions) > 0 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		party := []mapload.PartyMember{s.CurrentRoster[id]}
		mapload.NameParty(party)
		for _, mark := range modMarkPositions(party, t) {
			mark.Roster, mark.Unit = id, id == 0
			list = append(list, mark)
		}
	}
	for _, kept := range []struct {
		worn map[sim.EntityID][]sim.Position
		body bool
	}{{s.CurrentAdded, false}, {s.BodyAdded, true}} {
		for _, id := range slices.Sorted(maps.Keys(kept.worn)) {
			one := []mapload.PartyMember{{ID: fmt.Sprintf("unit:%d", id), Positions: kept.worn[id]}}
			for _, mark := range modMarkPositions(one, t) {
				mark.Roster, mark.Unit, mark.Body = id, !kept.body, kept.body
				list = append(list, mark)
			}
		}
	}
	return list
}

func modMarkPositions(party []mapload.PartyMember, t *mapload.Table) []modMarkPosition {
	var out []modMarkPosition
	for _, p := range party {
		for _, pos := range p.Positions {
			item := pos.Item
			m, _ := mapload.ModItemOf(tableModContext(t).Items, mapload.CodeOf(item))
			mark := modMarkItem{Code: item.Code, Mod: m.Mod, Key: m.Key, Own: item.Own, MaterialMod: m.MaterialMod, Material: m.Material}
			out = append(out, modMarkPosition{Member: p.ID, modMarkItem: mark, Position: pos, Marked: item.InnMarked()})
		}
	}
	return out
}

// modItemByKey is the active mod item a stamped item or position names: the item
// its mod declares under its key now. A weapon declares one item per material
// and shape, so the saved code's material and shape choose among them.
func modItemByKey(items []mapload.ModItem, modID, key string, saved uint16) (mapload.ModItem, bool) {
	base := data.ItemCode(saved)
	var row mapload.ModItem
	for _, m := range items {
		if m.Mod != modID || m.Key != key || m.Own != 0 || m.ItemCode().B() != base.B() {
			continue
		}
		if d := m.ItemCode(); !base.Family().Equipment() || d.A() == base.A() && d.C() == base.C() {
			return m, true
		}
		if row.Code == 0 {
			row = m
		}
	}
	if row.Row != 0 {
		// A pair no longer offered still belongs to the saved equipment.
		row.Code = data.ComposeItemCode(base.A(), base.B(), base.C(), int(row.Row)).Word()
	}
	return row, row.Code != 0
}

// applyModPositions gives each member list names the worn items it names, each
// under the slot its key has now, whatever the numbers were. An item whose
// position is gone goes to his pack.
func applyModPositions(party []mapload.PartyMember, list []modMarkPosition, items []mapload.ModItem, changed bool) ([]modMarkPosition, error) {
	if len(list) == 0 {
		return nil, nil
	}
	mapload.NameParty(party)
	var off []modMarkPosition
	seen := map[[2]string]bool{}
	worn := map[int][]sim.Position{}
	for _, l := range list {
		i := slices.IndexFunc(party, func(p mapload.PartyMember) bool { return p.ID == l.Member })
		pos := l.Position
		k := [2]string{l.Member, pos.Key}
		if i < 0 || pos.Key == "" || seen[k] || pos.Item.Empty() || pos.Item.Code != l.Code || pos.Item.Own != l.Own || pos.Item.ObjectID != 0 {
			return nil, modMarkRefusal("invalid wear position %q on %q", pos.Key, l.Member)
		}
		seen[k] = true
		p := &party[i]
		m, ok := l.now(items)
		if !ok || m.Position.Key != pos.Key {
			if !changed {
				return nil, modMarkRefusal("the mod mark names unavailable wear position %q", pos.Key)
			}
			off, worn[i] = append(off, l), sim.WithPosition(worn[i], sim.Position{})
			if ok {
				x := pos.Item.WithInnMarked(l.Marked)
				recodeItem(&x, m.ItemCode())
				packLostPosition(p, x)
			}
			continue
		}
		pos.Slot = m.Position.Slot
		if changed {
			recodeItem(&pos.Item, m.ItemCode())
		} else {
			pos.Item.Code, pos.Item.Own = m.Code, m.Own
		}
		pos.Item = pos.Item.WithInnMarked(l.Marked)
		worn[i] = sim.WithPosition(worn[i], pos)
	}
	for i, positions := range worn {
		party[i].Positions = positions
	}
	return off, nil
}

// packLostPosition puts x, whose worn position no mod has any more, in p's pack.
func packLostPosition(p *mapload.PartyMember, x sim.ItemInstance) {
	p.CarriedItems = append(p.CarriedItems, x)
	p.Carried = append(p.Carried, x.Code)
	if c := p.Carry; c != nil {
		c.ItemInstances = append(c.ItemInstances, x)
		c.Items = append(c.Items, x.Code)
		if c.OrderedStacks != nil {
			c.OrderedStacks = append(c.OrderedStacks, sim.StackItem(x, 1))
		}
	}
}

// modMarkItem is one item object of the document that holds the stand-in of a
// mod item: the item's own code, the definition row the object held, and the
// mod and key that declare the item. A mark written before keys has none.
type modMarkItem struct {
	Object int    `json:"object"`
	Code   uint16 `json:"code"`
	Row    uint8  `json:"row,omitempty"`
	Mod    string `json:"mod,omitempty"`
	Key    string `json:"key,omitempty"`
	// Own, MaterialMod and Material are the number, the mod and the key of the
	// item's own material; the item of a shipped row then has no Key.
	Own         uint16 `json:"own,omitempty"`
	MaterialMod string `json:"material_mod,omitempty"`
	Material    string `json:"material,omitempty"`
}

// now is the active mods' item m names by its mods and keys (modItemByKey). A
// material no active mod adds leaves the item of its base.
func (m modMarkItem) now(items []mapload.ModItem) (mapload.ModItem, bool) {
	if m.Own == 0 {
		return modItemByKey(items, m.Mod, m.Key, m.Code)
	}
	c := data.ItemCode(m.Code)
	material := ownMaterialNow(items, m.MaterialMod, m.Material)
	if material.MaterialPlace != 0 {
		c = c.WithMaterial(material.MaterialPlace)
	}
	row := mapload.ModItem{Code: c.Word(), Row: uint8(c.D()), StandInCode: c.Word(), StandInRow: uint8(c.D())}
	if m.Key != "" {
		var ok bool
		row, ok = modItemByKey(items, m.Mod, m.Key, c.Word())
		if !ok {
			return row, false
		}
	}
	if material.Own == 0 {
		return row, true
	}
	return mapload.ModItemOf(items, data.WideCode(row.Code, material.Own))
}

// resolves is whether items hold every item and position m names.
func (m modMark) resolves(items []mapload.ModItem) bool {
	for _, i := range m.Items {
		if _, ok := i.now(items); !ok {
			return false
		}
	}
	for _, l := range m.Positions {
		item, ok := l.now(items)
		if !ok || item.Position.Key != l.Position.Key {
			return false
		}
	}
	return true
}

// modMarkObject is the true skill state of one document object, addressed by
// its index in the document.
type modMarkObject struct {
	Object     int       `json:"object"`
	Levels     [6]int32  `json:"levels"`
	BaseLevels [6]int32  `json:"base_levels"`
	XP         [6]uint32 `json:"xp"`
	Experience uint32    `json:"experience"`
}

// Field names and offsets of the skill state in an actor record: the current
// level block, the base level block (u16 per slot after a 2-byte lead), the
// per-slot experience block and the aggregate experience value.
const (
	modLevelBlock = "UA6"
	modBaseBlock  = "U114"
	modXPBlock    = "H1CC"
	modExpValue   = "U130"
)

// originalSkillDomain is the highest level and experience the original game
// stores.
func originalSkillDomain() (level int32, xp uint32) {
	r := rules.Default()
	return r.SkillCap(), uint32(r.SkillXP(r.SkillCap()))
}

var modBlockRule = savedRawRule{first: true}

func modBlock(r *sav.DocumentRecordData, name string) []byte {
	raw, _ := savedRawField(r, name, -1, modBlockRule)
	return raw
}

// readModObject reads the skill state of a document object. ok is false for an
// object that has no skill blocks (not an actor).
func readModObject(r *sav.DocumentRecordData) (m modMarkObject, hasXP, ok bool) {
	levels, base := modBlock(r, modLevelBlock), modBlock(r, modBaseBlock)
	if len(levels) != 24 || len(base) != 24 {
		return m, false, false
	}
	for j := 0; j < 6; j++ {
		m.Levels[j] = int32(int16(binary.LittleEndian.Uint16(levels[2+2*j:])))
		m.BaseLevels[j] = int32(int16(binary.LittleEndian.Uint16(base[2+2*j:])))
	}
	if xp := modBlock(r, modXPBlock); len(xp) == 24 {
		hasXP = true
		for j := 0; j < 6; j++ {
			m.XP[j] = binary.LittleEndian.Uint32(xp[4*j:])
		}
	}
	m.Experience, _ = savedStructureValue(r, modExpValue)
	return m, hasXP, true
}

// project returns the object clamped into the original domain.
func (m modMarkObject) project() modMarkObject { return m.projectTo(originalSkillDomain()) }

// projectTo returns the object clamped (the five trainable skill slots; slot 0
// is not a skill an award can raise) into a domain: levels at most maxLevel,
// experience at most maxXP. The aggregate experience loses exactly what the
// slots lost.
func (m modMarkObject) projectTo(maxLevel int32, maxXP uint32) modMarkObject {
	p := m
	var lost uint64
	for j := 1; j < 6; j++ {
		p.Levels[j] = min(m.Levels[j], maxLevel)
		p.BaseLevels[j] = min(m.BaseLevels[j], maxLevel)
		if m.XP[j] > maxXP {
			lost += uint64(m.XP[j] - maxXP)
			p.XP[j] = maxXP
		}
	}
	if lost > uint64(m.Experience) {
		lost = uint64(m.Experience)
	}
	p.Experience = m.Experience - uint32(lost)
	return p
}

// writeModObject stores the skill state in the object's record.
func writeModObject(r *sav.DocumentRecordData, m modMarkObject, hasXP bool) error {
	next := *r
	next.Values = slices.Clone(r.Values)
	next.Raw = slices.Clone(r.Raw)
	levels, err := savedActorRaw(&next, modLevelBlock, 24)
	if err != nil {
		return err
	}
	base, err := savedActorRaw(&next, modBaseBlock, 24)
	if err != nil {
		return err
	}
	for j := 0; j < 6; j++ {
		binary.LittleEndian.PutUint16(levels[2+2*j:], uint16(int16(m.Levels[j])))
		binary.LittleEndian.PutUint16(base[2+2*j:], uint16(int16(m.BaseLevels[j])))
	}
	if hasXP {
		xp, err := savedActorRaw(&next, modXPBlock, 24)
		if err != nil {
			return err
		}
		for j := 0; j < 6; j++ {
			binary.LittleEndian.PutUint32(xp[4*j:], m.XP[j])
		}
	}
	if err := savedActorSetValue(&next, modExpValue, m.Experience); err != nil {
		return err
	}
	*r = next
	return nil
}

// projectModDomain clamps every actor of the document into the original domain
// and returns the true state of each object it changed.
func projectModDomain(doc *sav.DocumentData) ([]modMarkObject, error) {
	var out []modMarkObject
	for i := range doc.Objects {
		tv, hasXP, ok := readModObject(&doc.Objects[i])
		if !ok {
			continue
		}
		proj := tv.project()
		if proj == tv {
			continue
		}
		tv.Object = i
		if err := writeModObject(&doc.Objects[i], proj, hasXP); err != nil {
			return nil, fmt.Errorf("mod mark: object %d: %w", i, err)
		}
		out = append(out, tv)
	}
	return out, nil
}

// markDocumentForMods writes the mod mark into a document that is about to be
// encoded: every actor field is projected into the original domain and the true
// values go into the AgainromMods leaf, beside the campaign store of mod
// globals and document registers, the reports and the registry dead.
// Without an active mod set, and with nothing kept of one, the document is left
// exactly as it is.
func markDocumentForMods(doc *sav.DocumentData, set mod.Set, items []mapload.ModItem, layers []modMarkPosition, globals modGlobalStore, documents modRegisterStore, reports modReportStore, locations characterLocations, campaign ...*Snapshot) error {
	holds := len(globals)+len(documents)+len(reports) != 0
	for _, s := range campaign {
		holds = holds || len(s.liveEntry)+len(s.dead)+len(s.hirePaid)+len(s.hireMarks)+len(s.hireFacts)+len(s.hireMods) != 0 || !s.kept.empty()
	}
	if set.Empty() && !holds {
		return nil
	}
	domain, err := projectModDomain(doc)
	if err != nil {
		return err
	}
	standIns, err := standInModItems(doc, items)
	if err != nil {
		return err
	}
	itemWordsAlone(doc)
	mark := modMark{Format: modMarkFormat, SetDigest: set.Digest(), SetRecord: set.Record(), Domain: domain, Items: standIns, Positions: layers,
		Globals: globalKind.mark(globals), Documents: registerKind.mark(documents), Reports: reports.mark(), Locations: markLocations(locations),
		Coded: modMarkNames(items)}
	if len(campaign) != 0 {
		mark.Mission = campaign[0].modNames.used(doc)
		mark.Dead = slices.Clone(campaign[0].dead)
		mark.Hires, mark.HireMarks, mark.HireCells = campaign[0].hirePaid, campaign[0].hireMarks, campaign[0].hireFacts
		mark.HireMods = campaign[0].hireMods
		if k := campaign[0].kept; !k.empty() {
			mark.Kept = k
		}
		mark.markEntries(campaign[0].liveEntry)
	}
	payload, err := json.Marshal(mark)
	if err != nil {
		return err
	}
	return sav.SetNativeMods(&doc.State, payload)
}

// readModMark reads the mark of a document, if it has one.
func readModMark(doc sav.DocumentData) (modMark, bool, error) {
	payload, ok, err := sav.NativeMods(doc.State)
	if err != nil || !ok {
		return modMark{}, false, err
	}
	var mark modMark
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&mark); err != nil {
		return modMark{}, true, fmt.Errorf("the mod mark is unreadable: %v", err)
	}
	if mark.Format != modMarkFormat {
		return modMark{}, true, fmt.Errorf("the mod mark has format %d, this game reads format %d", mark.Format, modMarkFormat)
	}
	return mark, true, nil
}

// markHoldsOwnItems reports a mod mark whose state does not fit SAV: it
// lists an item object that holds the item's own code, a treasure that no
// original item stands in for, or a mod document register's state, in its
// campaign store or in the mission's live registers.
func markHoldsOwnItems(doc sav.DocumentData) bool {
	mark, ok, err := readModMark(doc)
	if err != nil || !ok {
		return false
	}
	if len(mark.Live) != 0 || len(mark.State) != 0 || len(mark.Positions) != 0 || len(mark.Documents) != 0 || liveRegistersHoldState(doc) {
		return true
	}
	if len(mark.Locations) != 0 || !mark.Kept.empty() {
		return true
	}
	for _, it := range mark.Items {
		if it.Object < 0 || it.Object >= len(doc.Objects) || !savedItemClass(doc.Objects[it.Object].Class) {
			continue
		}
		// A pair of the game stands in for an item of a mod's own material.
		if code, err := savedStructureValue(&doc.Objects[it.Object], "F40"); err == nil && uint16(code) == it.Code && (it.Own == 0 || it.Key != "") {
			return true
		}
	}
	return false
}

func modNames(set mod.Set) string {
	var names []string
	for _, m := range set.Mods {
		names = append(names, fmt.Sprintf("%s %s", m.ID, m.Version))
	}
	return strings.Join(names, ", ")
}

// ErrModMark is wrapped by every refusal of a save over its mod mark.
var ErrModMark = errors.New("mod set mismatch")

// modMarkError is a refusal of a save over its mod mark: the prose every text
// output shows, and the same refusal as data for the Load page's window. The
// differences are mod.Compare's, the list the prose is written from.
type modMarkError struct {
	text   string
	reason ui.ModMismatchReason
	diffs  []mod.Difference
}

func (e *modMarkError) Error() string { return ErrModMark.Error() + ": " + e.text }

func (e *modMarkError) Unwrap() error { return ErrModMark }

// modMismatchKinds maps each difference kind to the window's row kind.
var modMismatchKinds = map[mod.DifferenceKind]ui.ModMismatchKind{
	mod.DifferenceBase:        ui.ModMismatchBase,
	mod.DifferenceMissing:     ui.ModMismatchMissing,
	mod.DifferenceAdded:       ui.ModMismatchAdded,
	mod.DifferenceVersion:     ui.ModMismatchVersion,
	mod.DifferenceFiles:       ui.ModMismatchFiles,
	mod.DifferenceSettingGone: ui.ModMismatchSettingGone,
	mod.DifferenceSetting:     ui.ModMismatchSetting,
	mod.DifferenceSettingNew:  ui.ModMismatchSettingNew,
	mod.DifferenceOrder:       ui.ModMismatchOrder,
}

// ModMismatch is the refusal as the Load page's window lists it.
func (e *modMarkError) ModMismatch() ui.ModMismatch {
	return ui.ModMismatch{Reason: e.reason, Rows: modDifferenceRows(e.diffs)}
}

func modDifferenceRows(diffs []mod.Difference) []ui.ModMismatchRow {
	var out []ui.ModMismatchRow
	for _, d := range diffs {
		out = append(out, ui.ModMismatchRow{Kind: modMismatchKinds[d.Kind], Mod: d.Mod, Setting: d.Setting, Saved: d.Saved, Current: d.Current})
	}
	return out
}

// modMarkRefusal refuses a mark that cannot be read or does not fit the save.
func modMarkRefusal(format string, args ...any) error {
	return &modMarkError{text: fmt.Sprintf(format, args...), reason: ui.ModMismatchMark}
}

// applyModMark reads a save's mod mark under the active mod set and returns
// the bytes to load, with the true values beyond the original domain restored.
// Only another base game refuses. The rules:
//   - no mark: the bytes are returned untouched;
//   - a mark of the active set: the true values are restored;
//   - a mark of another set: what it names is matched by mod and key; what a
//     mod that is off held is kept (keptPart), what a mod that is on no longer
//     declares is lost, and both are listed;
//   - a mark that cannot be read or does not fit the save: the rest of the
//     save is read by number, and the list says so.
func applyModMark(saved []byte, ctx mapload.ModContext, skills rules.Rules) (modMarkLoad, error) {
	if ctx.Set.Marked().Empty() && !sav.MayCarryNativeMods(saved) {
		return modMarkLoad{saved: saved}, nil
	}
	doc, err := sav.DecodeDocumentData(saved)
	if err != nil {
		return modMarkLoad{saved: saved, unmarked: true}, nil
	}
	mark, present, err := readModMark(doc)
	if err == nil && !present {
		return modMarkLoad{saved: saved, unmarked: true}, nil
	}
	var load modMarkLoad
	apply := func(unread bool) error {
		if load, err = mark.load(saved, &doc, ctx, skills, unread); err == nil && load.edited {
			load.saved, err = sav.EncodeDocumentData(doc)
		}
		return err
	}
	if err != nil {
		err = modMarkRefusal("%v", err)
	} else if err = apply(false); err == nil {
		return load, nil
	}
	var unread *modMarkError
	if !errors.As(err, &unread) || unread.reason != ui.ModMismatchMark {
		return modMarkLoad{}, err
	}
	if doc, err = sav.DecodeDocumentData(saved); err != nil {
		return modMarkLoad{}, unread
	}
	none := mod.Set{Base: ctx.Set.Base}
	mark = modMark{Format: modMarkFormat, SetDigest: none.Digest(), SetRecord: none.Record()}
	if err = apply(true); err != nil {
		return modMarkLoad{}, unread
	}
	return load, nil
}

// load applies m to the document of saved; unread is a mark that stands in for
// one nothing could be read from.
func (m modMark) load(saved []byte, doc *sav.DocumentData, ctx mapload.ModContext, skills rules.Rules, unread bool) (modMarkLoad, error) {
	mark := m
	var differences []mod.Difference
	_, changed, err := admitModMark(mark, true, ctx, func(_, _ mod.Set, diffs []mod.Difference) bool {
		differences = diffs
		return true
	})
	if err != nil {
		return modMarkLoad{}, err
	}
	changed = changed || unread
	load := modMarkLoad{saved: saved, changed: changed, names: mark.Mission, kept: mark.Kept}
	if mark.Mission != nil {
		load.mapOf = mark.Mission.Map
	}
	loss := &load.loss.modTownLoss
	loss.mods = presenceOf(mark.Mods, ctx.Set, ctx.Items)
	loss.mods.unread = unread
	if mark.Kept != nil {
		for _, v := range mark.Kept.unread {
			loss.add(ui.ModMismatchRow{Kind: ui.ModMismatchKeptUnread, Mod: cmp.Or(v.Mod, "?"), What: cmp.Or(v.Key, "?")})
		}
	}
	if unread {
		loss.add(ui.ModMismatchRow{Kind: ui.ModMismatchUnread})
	}
	if !changed && mark.Mission != nil {
		load.names = nil
		for alias, code := range mark.Mission.Aliases {
			if data.ItemCode(alias).B() != 15 || code.Own() == 0 {
				return modMarkLoad{}, modMarkRefusal("invalid script item")
			}
			if load.aliases == nil {
				load.aliases = map[data.ItemCode]uint16{}
			}
			load.aliases[code] = alias
		}
	}
	if changed {
		if mark.nameItems(ctx.Items, loss.mods.absent()) || mark.Coded == nil && moved(differences, mark.Mods, ctx.Set.Mods) && !recordsNamed(saved) {
			loss.add(ui.ModMismatchRow{Kind: ui.ModMismatchItemNumber})
		}
		load.loss.changedSettings(mark, ctx)
	}
	load.layers = mark.Positions
	globals, err := globalKind.unmark(mark.Globals)
	if err != nil {
		return modMarkLoad{}, modMarkRefusal("%v", err)
	}
	load.globals = admitted(globals, loss, func(id string, v sim.ScriptGlobal) bool { return ctx.Globals.Declares(id, v.ID) }, func(v sim.ScriptGlobal) ui.ModMismatchRow {
		return ui.ModMismatchRow{Kind: ui.ModMismatchGlobal, What: fmt.Sprint(v.ID), Saved: fmt.Sprint(v.Value)}
	})
	if load.liveEntry, err = mark.entries(); err != nil {
		return modMarkLoad{}, modMarkRefusal("%v", err)
	}
	if err = checkEntry(load.liveEntry, skills, changed, loss); err != nil {
		return modMarkLoad{}, modMarkRefusal("%v", err)
	}
	documents, err := registerKind.unmark(mark.Documents)
	if err != nil {
		return modMarkLoad{}, modMarkRefusal("%v", err)
	}
	load.documents = admitted(documents, loss, func(id string, v sim.DocumentRegister) bool {
		_, ok := ctx.Documents.Register(id, v.ID)
		return ok || !changed
	}, func(v sim.DocumentRegister) ui.ModMismatchRow {
		return ui.ModMismatchRow{Kind: ui.ModMismatchRegister, What: fmt.Sprint(v.ID)}
	})
	reports, err := markedReports(mark.Reports)
	if err != nil {
		return modMarkLoad{}, modMarkRefusal("%v", err)
	}
	// A report already heard is only a note that it was.
	load.reports = admitted(reports, loss, func(_ string, v modReport) bool {
		return !changed || v.Played || newMissionIdentity(v.Mission, nil, ctx.Missions).row() != nil
	}, func(v modReport) ui.ModMismatchRow {
		return ui.ModMismatchRow{Kind: ui.ModMismatchReport, What: fmt.Sprint(v.Mission)}
	})
	if load.hirePaid, err = markedHireSums(mark.Hires); err != nil {
		return modMarkLoad{}, modMarkRefusal("%v", err)
	}
	if load.hireMarks, err = markedHires(mark.HireMarks); err != nil {
		return modMarkLoad{}, modMarkRefusal("%v", err)
	}
	if load.hireFacts, err = markedHireFacts(mark.HireCells); err != nil {
		return modMarkLoad{}, modMarkRefusal("%v", err)
	}
	if load.hireMods, err = markedHireMods(mark.HireMods); err != nil {
		return modMarkLoad{}, modMarkRefusal("%v", err)
	}
	if load.dead, err = markedDead(mark.Dead); err != nil {
		return modMarkLoad{}, modMarkRefusal("%v", err)
	}
	if load.locations, err = markedLocations(mark.Locations); err != nil {
		return modMarkLoad{}, modMarkRefusal("%v", err)
	}
	if len(mark.Domain) == 0 && len(mark.Items) == 0 && !changed {
		return load, nil
	}
	var limit *modSkillDomain
	if changed {
		limit = &modSkillDomain{level: skills.SkillCap(), xp: uint32(skills.SkillXP(skills.SkillCap()))}
	}
	if load.lowered, err = restoreModDomain(doc, mark.Domain, limit); err != nil {
		return modMarkLoad{}, modMarkRefusal("%v", err)
	}
	if load.gone, err = restoreModItems(doc, mark.Items, ctx.Items, changed); err != nil {
		return modMarkLoad{}, modMarkRefusal("%v", err)
	}
	load.loss.things = map[int]sim.ItemStack{}
	for _, g := range load.gone {
		if v, err := savedItemRecord(doc, archiveIndex(g.Object+1)); err == nil {
			load.loss.things[g.Object] = v.Value
		}
	}
	for _, m := range mark.Items {
		bare, ok := bareThing(keptHolder{}, m, loss.mods, 1, 0, "")
		if v, err := savedItemRecord(doc, archiveIndex(m.Object+1)); ok && err == nil {
			load.loss.things[m.Object] = v.Value
			bare.Object, bare.Count = m.Object, max(1, v.Value.Count)
			load.loss.bare = append(load.loss.bare, bare)
		}
	}
	if changed {
		a, err := readCurrentActions(doc)
		if err != nil {
			return modMarkLoad{}, modMarkRefusal("%v", err)
		}
		if a != nil && doc.Head.Mission == 0 && a.needsItemTable() {
			load.records = modDifferenceRows(differences)
		}
		if doc.Head.Mission != 0 || mark.Mission != nil {
			load.moveClasses(ctx, doc, a, nil)
		}
		if records := movedCodes(mark, ctx.Items, loss.mods); records != nil || a != nil && doc.Head.Mission != 0 {
			if records == nil {
				records = &recordCodes{items: ctx.Items, mods: loss.mods}
			}
			if err := records.mission(doc, a, mark, ctx, skills, &load); err != nil {
				return modMarkLoad{}, err
			}
			if err := records.rename(doc, a); err != nil {
				return modMarkLoad{}, modMarkRefusal("%v", err)
			}
			load.codes, load.waitingLayers = records, records.layers
			load.records = append(load.records, records.rows...)
			loss.kept.Things = records.things
		}
	}
	load.edited = true
	return load, nil
}

// nameItems gives each item and position of a mark written before keys the
// active item of its number, else the one mod that is off, and reports that it
// had one to name.
func (m *modMark) nameItems(items []mapload.ModItem, absent []string) (found bool) {
	name := func(i *modMarkItem) {
		if i.Key != "" || i.Own != 0 {
			return
		}
		found = true
		if x, ok := mapload.ModItemOf(items, data.ItemCode(i.Code)); ok {
			i.Mod, i.Key = x.Mod, x.Key
		} else if len(absent) == 1 {
			i.Mod = absent[0]
		}
	}
	m.Items, m.Positions = slices.Clone(m.Items), slices.Clone(m.Positions)
	for i := range m.Items {
		name(&m.Items[i])
	}
	for i := range m.Positions {
		name(&m.Positions[i].modMarkItem)
	}
	return found
}

// moved reports that the mods both sets hold stand in another order.
func moved(diffs []mod.Difference, saw []mod.EntryRecord, active []mod.SetEntry) bool {
	var was, now []string
	for _, m := range saw {
		if slices.ContainsFunc(active, func(o mod.SetEntry) bool { return o.ID == m.ID }) {
			was = append(was, m.ID)
		}
	}
	for _, m := range active {
		if slices.Contains(was, m.ID) {
			now = append(now, m.ID)
		}
	}
	return len(diffs) != 0 && !slices.Equal(was, now)
}

// admitModMark judges mark under the active mods. marked is false where no
// mark is; changed is a mark of another set, which admits lets through or not.
// Another base game never passes.
func admitModMark(mark modMark, present bool, ctx mapload.ModContext, admits func(saw, active mod.Set, diffs []mod.Difference) bool) (marked, changed bool, err error) {
	if !present {
		return false, false, nil
	}
	saw, err := mark.SetRecord.Set()
	if err != nil {
		return false, false, modMarkRefusal("the mod mark is unreadable: %v", err)
	}
	if mark.SetDigest != saw.Digest() {
		return false, false, modMarkRefusal("the mod mark's digest does not match its own mod list")
	}
	// A mod the save names stays in the comparison while it is active, even if
	// it changes no state now: the save was marked under it.
	named := map[string]bool{}
	for _, m := range saw.Mods {
		named[m.ID] = true
	}
	active := mod.Set{Base: cmp.Or(ctx.Set.Base, saw.Base)}
	saw.Base = cmp.Or(saw.Base, active.Base)
	for _, m := range ctx.Set.Mods {
		if !m.StateFree || named[m.ID] {
			active.Mods = append(active.Mods, m)
		}
	}
	diffs := mod.Compare(saw, active)
	changed = len(diffs) != 0
	if saw.Base == active.Base && (!changed || admits(saw, active, diffs)) {
		return true, changed, nil
	}
	text := "this save was written under a different mod set: " + strings.Join(mod.Differences(saw, active), "; ")
	if active.Empty() && saw.Base == active.Base {
		text = fmt.Sprintf("this save was written with mods active (%s); start with the same mods to load it", modNames(saw))
	}
	return false, false, &modMarkError{reason: ui.ModMismatchSet, diffs: diffs, text: text}
}

// modMarkLoad is what a save's mod mark gives its LOAD: the bytes to read and
// the worn positions. changed is a save admitted under mods that differ from its
// own; lowered and gone are what the active mods no longer hold.
type modMarkLoad struct {
	names *missionNames
	// mapOf is the owner of the saved mission's map, nil where the save does
	// not say.
	mapOf   *string
	aliases map[data.ItemCode]uint16
	loss    missionLoss
	kept    *keptPart
	saved   []byte
	layers  []modMarkPosition
	changed bool
	edited  bool
	// unmarked is a save without a mark under active mods.
	unmarked bool
	// globals is the campaign store of mod globals the mark holds, as the
	// active mods admit it.
	globals   modGlobalStore
	liveEntry modStore[partySetting]
	// documents is the campaign store of mod document registers the mark
	// holds.
	documents modRegisterStore
	// reports are the campaign's mission reports the mark holds.
	reports modReportStore
	// hirePaid are the sums paid for hires the mark holds.
	hirePaid hireSums
	// hireMarks are the hires a script closed or removed.
	hireMarks hireMarks
	// hireFacts are what the game's cells of the hires do not hold.
	hireFacts hireFacts
	// hireMods are whose hire each number of 101 to 200 is, and what is kept
	// of a mod's hire while another mod's has his number.
	hireMods modHires
	// dead are the registry keys dead in the registry the mark holds.
	dead []string
	// locations are the party members' world-map places the mark holds.
	locations     characterLocations
	lowered       []modLoweredSkill
	waitingLayers map[[2]string][]ui.ModMismatchRow
	// codes renames the item codes of the rows beside a mission's records.
	codes *recordCodes
	// gone are the stamped item objects whose mod and key no active mod
	// declares now; each still holds its stand-in, and the town takes it away.
	gone []modMarkItem
	// classes are the units and buildings whose class no active mod holds; each
	// unit's record holds a base class until the World takes it off the map.
	classes []goneClass
	// dropped lists the campaign missions and waiting guests the campaign
	// decode left out (pruneUndeclaredMissions, adoptChangedGuests) and the
	// town of a mod the party moved out of (settlePlaces).
	dropped []ui.ModMismatchRow
	// records lists the items taken out of party records and the materials no
	// active mod adds (recordCodes).
	records []ui.ModMismatchRow
}

// modLoweredSkill is one skill slot of a document actor that the active cap
// lowered: the level the save held and the level it holds now.
type modLoweredSkill struct {
	Object, Slot int
	Saved, Now   int32
}

// modSkillDomain is the highest level and experience a skill slot holds.
type modSkillDomain struct {
	level int32
	xp    uint32
}

// restoreModDomain puts the true values of the mark back into the document.
// Each object must still hold the projection of the true values it is given, so
// a mark that does not belong to the save is refused. With a cap, the values
// are held to it and each slot it lowered is returned.
func restoreModDomain(doc *sav.DocumentData, domain []modMarkObject, limit *modSkillDomain) ([]modLoweredSkill, error) {
	seen := map[int]bool{}
	if limit != nil && doc.Head.Mission != 0 {
		for _, t := range domain {
			seen[t.Object] = true
		}
		for i := range doc.Objects {
			if m, _, ok := readModObject(&doc.Objects[i]); ok && !seen[i] && m != m.projectTo(limit.level, limit.xp) && m == m.project() {
				m.Object = i
				domain = append(domain, m)
			}
		}
		clear(seen)
	}
	var lowered []modLoweredSkill
	for _, t := range domain {
		idx := t.Object
		if idx < 0 || idx >= len(doc.Objects) || seen[idx] {
			return nil, fmt.Errorf("the mod mark names object %d, which the save does not have once", idx)
		}
		seen[idx] = true
		t.Object = 0
		now, hasXP, ok := readModObject(&doc.Objects[idx])
		if !ok || now != t.project() {
			return nil, fmt.Errorf("the mod mark does not match the save's actor %d", idx)
		}
		if limit != nil {
			held := t.projectTo(limit.level, limit.xp)
			for j := 1; j < 6; j++ {
				if saved := max(t.Levels[j], t.BaseLevels[j]); held.Levels[j] != t.Levels[j] || held.BaseLevels[j] != t.BaseLevels[j] {
					lowered = append(lowered, modLoweredSkill{Object: idx, Slot: j, Saved: saved, Now: max(held.Levels[j], held.BaseLevels[j])})
				}
			}
			t = held
		}
		if err := writeModObject(&doc.Objects[idx], t, hasXP); err != nil {
			return nil, err
		}
	}
	return lowered, nil
}

// standInModItems puts the stand-in of each mod item in the item objects that
// hold one and returns what the mark needs to put the item back. An item
// object is an Item, Weapon, Armor or Shield record whose code field holds the
// mod item's code; its definition row follows the code.
func standInModItems(doc *sav.DocumentData, items []mapload.ModItem) ([]modMarkItem, error) {
	if len(items) == 0 {
		return nil, nil
	}
	var out []modMarkItem
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if !savedItemClass(r.Class) {
			continue
		}
		code, err := savedStructureValue(r, "F40")
		if err != nil {
			continue
		}
		m, ok := mapload.ModItemOf(items, data.ItemCode(code))
		if !ok {
			continue
		}
		next := *r
		next.Values = slices.Clone(r.Values)
		mark := modMarkItem{Object: i, Code: m.Code, Mod: m.Mod, Key: m.Key, Own: m.Own, MaterialMod: m.MaterialMod, Material: m.Material}
		if err := savedStructureSetValue(&next, "F40", uint32(m.StandInCode)); err != nil {
			return nil, fmt.Errorf("mod mark: object %d: %w", i, err)
		}
		if equipmentRecordClass(r.Class) {
			row, err := savedStructureValue(&next, "T0C")
			if err != nil {
				return nil, fmt.Errorf("mod mark: object %d: %w", i, err)
			}
			mark.Row = uint8(row)
			if err := savedStructureSetValue(&next, "T0C", uint32(m.StandInRow)); err != nil {
				return nil, fmt.Errorf("mod mark: object %d: %w", i, err)
			}
		}
		*r = next
		out = append(out, mark)
	}
	return out, nil
}

// itemWordsAlone leaves in each item record of doc the word of its code, which
// is what a file's record holds: an own material's number stands in the mark.
func itemWordsAlone(doc *sav.DocumentData) {
	for i := range doc.Objects {
		r := &doc.Objects[i]
		at := slices.IndexFunc(r.Values, func(v sav.DocumentValueData) bool { return v.Name == "F40" })
		if !savedItemClass(r.Class) || at < 0 || data.ItemCode(r.Values[at].Value).Own() == 0 {
			continue
		}
		r.Values = slices.Clone(r.Values)
		r.Values[at].Value = uint32(data.ItemCode(r.Values[at].Value).Word())
	}
}

// restoreModItems puts the mod items back. Each named object must still hold
// the stand-in the active mods give that item, so a mark that does not belong
// to the save is refused. Under changed mods each object takes the code and
// row its mod and key have now (modMarkItem.now), whatever its stand-in; an
// item no active mod declares keeps the stand-in, and its mark is returned.
func restoreModItems(doc *sav.DocumentData, marks []modMarkItem, items []mapload.ModItem, changed bool) ([]modMarkItem, error) {
	seen := map[int]bool{}
	var gone []modMarkItem
	for _, mark := range marks {
		idx := mark.Object
		if idx < 0 || idx >= len(doc.Objects) || seen[idx] {
			return nil, fmt.Errorf("the mod mark names item object %d, which the save does not have once", idx)
		}
		seen[idx] = true
		m, ok := mapload.ModItemOf(items, data.WideCode(mark.Code, mark.Own))
		row := mark.Row
		if changed {
			m, ok = mark.now(items)
			row = m.Row
		} else if !ok {
			return nil, fmt.Errorf("the mod mark names item code %#04x, which no active mod adds", mark.Code)
		}
		r := &doc.Objects[idx]
		code, err := savedStructureValue(r, "F40")
		if !savedItemClass(r.Class) || err != nil || !changed && uint16(code) != m.StandInCode {
			return nil, fmt.Errorf("the mod mark does not match the save's item object %d", idx)
		}
		if !ok {
			gone = append(gone, mark)
			continue
		}
		next := *r
		next.Values = slices.Clone(r.Values)
		if err := savedStructureSetValue(&next, "F40", uint32(m.ItemCode())); err != nil {
			return nil, err
		}
		if equipmentRecordClass(r.Class) {
			held, err := savedStructureValue(&next, "T0C")
			if err != nil || !changed && uint8(held) != m.StandInRow {
				return nil, fmt.Errorf("the mod mark does not match the save's item object %d", idx)
			}
			if err := savedStructureSetValue(&next, "T0C", uint32(row)); err != nil {
				return nil, err
			}
		}
		*r = next
	}
	return gone, nil
}
