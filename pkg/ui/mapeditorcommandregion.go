package ui

import (
	"encoding/json"
	"fmt"
	"image"
	"strings"

	"againrom/pkg/words"
)

type InspectionRegions interface {
	RegionMap(folder, name string) (*InspectionDocument, InspectionEdits, error)
	PlanRegion(InspectionClip, []ClipTrigger, bool, map[uint32]uint32) (RegionReport, error)
}

type RegionReport struct {
	Counts                     map[string]int
	Groups, Variables, Players []map[string]int64
	Left                       []map[string]any
	Missing, Imports, Refused  []string
}

type mapRegion struct {
	FromMod        string `json:"from_mod"`
	ToMod          string `json:"to_mod"`
	FromMap        string `json:"from_map"`
	ToMap          string `json:"to_map"`
	Area, Offset   []int
	Players        map[uint32]uint32
	Triggers       *bool
	Dry            bool
	source, target *InspectionDocument
	closed         bool
}

func (e *MapEditor) decodeRegion(raw json.RawMessage) (mapRegion, error) {
	c, err := decodeArgs[mapRegion](raw, mapKeys("from_mod from_map to_mod to_map area ?offset ?players ?triggers ?dry"))
	if err != nil {
		return c, err
	}
	if strings.TrimSpace(c.FromMod) == "" {
		return c, words.Refuse("editor.refusal.from_mod_names_mod_folder_packed")
	}
	for _, name := range []string{c.FromMap, c.ToMap} {
		if strings.TrimSpace(name) == "" {
			return c, words.Refuse("editor.refusal.maps_holds_which_names", name)
		}
	}
	if len(c.Area) != 4 {
		return c, words.Refuse("editor.refusal.area_x_y_x")
	}
	if c.Offset != nil && len(c.Offset) != 2 {
		return c, words.Refuse("editor.refusal.offset_two_integers")
	}
	return c, nil
}

func (e *MapEditor) regionDoc(host InspectionRegions, folder, name string, view bool) (*InspectionDocument, int, error) {
	doc, open, err := host.RegionMap(folder, name)
	if err != nil {
		return nil, -1, err
	}
	if open == nil {
		return doc, -1, checkOpened(doc)
	}
	for i, d := range e.openDocs() {
		if d.Edits != open {
			continue
		}
		if view && i != e.shownMap {
			other, _, err := e.addressView(tabPrefix(i) + "map")
			if err != nil {
				return nil, -1, err
			}
			return other.doc, i, nil
		}
		return d, i, nil
	}
	return nil, -1, errNoEditHost
}

func (e *MapEditor) commandRegion(r mapRegion) (editorChange, error) {
	status := e.currentModStatus()
	if !status.Open {
		return editorChange{}, words.Refuse("editor.refusal.no_mod_open_new")
	}
	if r.ToMod != status.ID {
		return editorChange{}, words.Refuse("editor.refusal.mod_but_open_mod", r.ToMod, status.ID)
	}
	host, ok := Seam[InspectionRegions](e.modEdits())
	if !ok || status.Packed {
		return editorChange{}, errNoEditHost
	}
	c := mapsCopy{Area: r.Area, Triggers: r.Triggers == nil || *r.Triggers, Dry: r.Dry, region: &r}
	if r.Offset != nil {
		c.Offset = image.Pt(r.Offset[0], r.Offset[1])
	}
	var err error
	r.source, c.From, err = e.regionDoc(host, r.FromMod, r.FromMap, true)
	if err != nil {
		return editorChange{}, err
	}
	r.target, c.To, err = e.regionDoc(host, "", r.ToMap, r.Dry)
	if err != nil {
		return editorChange{}, err
	}
	if sameMapSource(r.source.Source, r.target.Source) {
		return editorChange{}, words.Refuse("editor.refusal.from_two_open_maps")
	}
	shown := e.shownMap
	r.closed = c.To < 0
	if r.closed {
		c.To = e.OpenMapCount()
		if c.To >= maxOpenMaps && !r.Dry {
			return editorChange{}, fmt.Errorf(e.plainWord("editor.tabs.limit"), maxOpenMaps)
		}
	} else if !r.Dry && c.To != shown && !e.ShowOpenMap(c.To) {
		return editorChange{}, words.Refuse("editor.refusal.no_open_map", c.To)
	}
	ch, err := e.commandCopyBetweenMaps(c)
	if err != nil && shown != e.shownMap {
		e.ShowOpenMap(shown)
	}
	return ch, err
}

func (r mapRegion) describe(detail map[string]any, p RegionReport, problems []string) {
	delete(detail, "from")
	detail["from_mod"], detail["from_map"] = r.FromMod, r.FromMap
	detail["to_mod"], detail["to_map"] = r.ToMod, r.ToMap
	detail["record_counts"], detail["groups"], detail["variables"] = p.Counts, p.Groups, p.Variables
	detail["players"] = p.Players
	if len(p.Left) > 0 {
		left, _ := detail["left"].([]map[string]any)
		detail["left"] = append(left, p.Left...)
	}
	detail["missing"], detail["imports"], detail["refusals"] = p.Missing, p.Imports, append(p.Refused, problems...)
}
