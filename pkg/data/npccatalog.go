package data

import (
	"slices"

	"againrom/pkg/formats/reg"
)

// NPCCatalog is the scenario NPC registry read once. Every reader of npc.reg
// asks it: a placement and a campaign grant read Defs, a dialogue portrait
// reads Faces, and the map editor's speaker list and a mod's character
// catalog read Entries. One parse answers all three, so a speaker the editor
// lists is a record the placement table knows (REG-NPC-058).
type NPCCatalog struct {
	// Defs is the placement half: the definition id, flags, hero templates
	// and mercenary terms of each record.
	Defs *NPCDefs
	// Faces is the portrait half: the dialogue picture of each record.
	Faces map[int32]NPCFace
	// Entries are the npc<n> records in the registry's own order.
	Entries []NPCEntry
}

// NPCEntry is one npc<n> record of the registry.
type NPCEntry struct {
	// ID is the subscript n; Section the section name as the registry spells it.
	ID      int32
	Section string
	// Name is the record's own Name string; empty when it states none, as
	// every shipped record does.
	Name string
	// Mod is the id of the mod that holds the record; empty for a record of
	// the registry and for one of the open map's own speakers record.
	Mod string
	// Map and Unit are the one unit of one map the record is bound to, when
	// Bound: the map's path in the mod and the unit's script number. A
	// record of the open map's own leaves Map empty.
	Map   string
	Unit  int32
	Bound bool
	// BoundMod is the mod whose map the binding names.
	BoundMod string
	// Figure is the tavern talk-cell sheet a mod's record names, as its
	// speakers file writes it; empty on every registry record.
	Figure string
}

// InMap reports a record of the open map's own speakers record: bound, and
// held by no mod.
func (e NPCEntry) InMap() bool { return e.Bound && e.Mod == "" }

// BoundUnit is the unit the record is bound to.
func (e NPCEntry) BoundUnit() NPCUnit {
	return NPCUnit{Mod: e.BoundMod, Map: e.Map, Script: e.Unit}
}

// NPCLayerRecord is one record of a mod's layer over the catalog.
type NPCLayerRecord struct {
	NPCEntry
	Face NPCFace
}

// npcNameKey is the key a record may name its speaker with.
const npcNameKey = "Name"

// LoadNPCCatalog reads every npc<n> section of r once. A nil registry is a
// catalog with no records, whose Defs answer no entry and whose Faces are empty.
func LoadNPCCatalog(r *reg.Reg) *NPCCatalog {
	c := &NPCCatalog{Defs: loadNPCDefs(r), Faces: loadNPCFaces(r)}
	if r == nil || r.Root == nil {
		return c
	}
	for _, sec := range r.Root.Children {
		id, ok := npcSubscript(sec.Name)
		if !ok {
			continue
		}
		name, _ := r.GetString(sec.Name, npcNameKey)
		c.Entries = append(c.Entries, NPCEntry{ID: id, Section: sec.Name, Name: name})
	}
	return c
}

// Entry is the record of subscript id.
func (c *NPCCatalog) Entry(id int32) (NPCEntry, bool) {
	if c == nil {
		return NPCEntry{}, false
	}
	i := slices.IndexFunc(c.Entries, func(e NPCEntry) bool { return e.ID == id })
	if i < 0 {
		return NPCEntry{}, false
	}
	return c.Entries[i], true
}

// Records are the catalog's records; none for a nil catalog.
func (c *NPCCatalog) Records() []NPCEntry {
	if c == nil {
		return nil
	}
	return c.Entries
}

// Placement is the catalog's placement half; nil for a nil catalog.
func (c *NPCCatalog) Placement() *NPCDefs {
	if c == nil {
		return nil
	}
	return c.Defs
}

// WithLayer is the catalog with records as one layer: the mods' or, when
// they are the open map's own (InMap), the map's. Every record of that layer
// held before is gone and records are added; the registry's own records and
// the other layer's are left as they are. A record is seen by every reader
// of the catalog (Entry, Records, Portraits).
func (c *NPCCatalog) WithLayer(records []NPCLayerRecord) *NPCCatalog {
	out := &NPCCatalog{Faces: map[int32]NPCFace{}}
	inMap := len(records) > 0 && records[0].InMap()
	if c != nil {
		out.Defs = c.Defs
		for _, e := range c.Entries {
			if e.Mod == "" && !e.InMap() || e.InMap() != inMap {
				out.Entries = append(out.Entries, e)
				out.Faces[e.ID] = c.Faces[e.ID]
			}
		}
	}
	for _, r := range records {
		out.Entries = append(out.Entries, r.NPCEntry)
		out.Faces[r.ID] = r.Face
	}
	return out
}

// Portraits is the catalog's portrait half; nil for a nil catalog.
func (c *NPCCatalog) Portraits() map[int32]NPCFace {
	if c == nil {
		return nil
	}
	return c.Faces
}

// LoadNPCDefs is the placement half of the catalog of r.
func LoadNPCDefs(r *reg.Reg) *NPCDefs { return LoadNPCCatalog(r).Defs }

// LoadNPCFaces is the portrait half of the catalog of r.
func LoadNPCFaces(r *reg.Reg) map[int32]NPCFace { return LoadNPCCatalog(r).Faces }
