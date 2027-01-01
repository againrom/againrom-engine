package game

import (
	"cmp"
	"encoding/json"
	"path"
	"slices"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/namefold"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

func (refs *modRefs) moveMission(old, number int) error {
	refs.forChange()
	s, w := refs.s, refs.w
	d := w.Project
	if err := refs.townsError(); err != nil {
		return err
	}
	refusal := func(field string) error { return wordErr("editor.graph.reference", field, old) }
	if number == 0 {
		for _, m := range d.Missions {
			if m.Number == old {
				if err := refs.missionKey(m); err != nil {
					return err
				}
			}
		}
	}
	for _, rel := range refs.view.names {
		low := namefold.ModTree(rel)
		if strings.HasSuffix(low, ".json") && !strings.HasPrefix(path.Base(low), ".") || strings.HasSuffix(low, ".star") {
			found, err := refs.file(rel).namesMission(old)
			if err != nil {
				return err
			}
			if found {
				return refusal(rel)
			}
		}
	}
	change := func(field string, refs ...*int) error {
		for _, ref := range refs {
			if ref != nil && *ref == old {
				if number == 0 {
					return refusal(field)
				}
				*ref = number
			}
		}
		return nil
	}
	list := func(field string, values []int) error {
		for i := range values {
			if err := change(field, &values[i]); err != nil {
				return err
			}
		}
		return nil
	}
	for i := range d.Missions {
		m := &d.Missions[i]
		if err := change(mod.MissionsFile+" / "+m.Key+" / after", &m.After); err != nil {
			return err
		}
		if err := change(mod.MissionsFile+" / "+m.Key+" / road-from", &m.RoadFrom); err != nil {
			return err
		}
		if err := change(mod.MissionsFile+" / "+m.Key+" / AutoGetMission", m.AutoGetMission); err != nil {
			return err
		}
		for j := range m.Links {
			if err := change(mod.MissionsFile+" / "+m.Key+" / AutoGetMission", &m.Links[j].Mission); err != nil {
				return err
			}
		}
	}
	// The mod's point of a mission goes with its number, and with the mission.
	d.Points = slices.DeleteFunc(d.Points, func(p mod.MissionPoint) bool { return number == 0 && p.Number == old })
	for i := range d.Points {
		if d.Points[i].Number == old {
			d.Points[i].Number = number
		}
	}
	for i := range d.TownRecords {
		e := &d.TownRecords[i].Entry
		if err := change(mod.TownsFile+" / opens-after", &e.OpensAfter); err != nil {
			return err
		}
		if err := change(mod.TownsFile+" / closes-after", &e.ClosesAfter); err != nil {
			return err
		}
		if err := list(mod.TownsFile+" / missions", e.Missions); err != nil {
			return err
		}
	}
	for i := range d.Towns {
		o := &d.Towns[i]
		for j := range o.Row.When {
			if c := &o.Row.When[j]; c.Won != 0 {
				if err := change(mod.TownsFile+" / "+cmp.Or(c.Form, "when"), &c.Won); err != nil {
					return err
				}
			}
		}
		if o.Row.Topic == old && (o.Row.Kind == town.OfferMission || o.Table.Place() != "") {
			prev := o.Row
			if err := change(mod.TownsFile+" / mission", &o.Row.Topic); err != nil {
				return err
			}
			if err := s.moveOfferTalk(w, prev, o.Row); err != nil {
				return err
			}
		}
	}
	talks, err := refs.changeTalks(func(file string, r mod.DialogueReply) (moved bool, err error) {
		for i := range r.When {
			if won := &r.When[i].Offer.Won; *won == old {
				if err := change(mod.ModDialogs+"/"+file+" / won", won); err != nil {
					return false, err
				}
				moved = true
			}
		}
		return moved, nil
	})
	if err != nil {
		return err
	}
	s.syncDialogueDrafts(d, mod.ModDialogs, talks)
	for _, rel := range refs.view.names {
		folded := namefold.ModTree(rel)
		parts := strings.SplitN(folded, "/", 3)
		if number == 0 || len(parts) != 3 || parts[0] != mod.FilesDir {
			continue
		}
		address := parts[2]
		before, after := missionPageDirSource.at(old).path, missionPageDirSource.at(number).path
		switch {
		case strings.HasPrefix(address, before):
			after += strings.TrimPrefix(address, before)
		case address == missionTextSource.at(old).path:
			after = missionTextSource.at(number).path
		default:
			continue
		}
		if err := s.moveGraphText(w, rel, parts[1], after, false); err != nil {
			return err
		}
	}
	return nil
}

func (r *modRefs) missionKey(m mod.Mission) error {
	if m.Key != "" {
		if err := r.townsError(); err != nil {
			return err
		}
		for _, o := range r.w.Project.Towns {
			if !o.Off && o.Row.MissionKey == m.Key {
				return wordErr("editor.graph.reference", mod.TownsFile+" / "+m.Key, m.Number)
			}
		}
	}
	return nil
}

func (f *referenceFile) namesMission(n int) (bool, error) {
	if f.err != nil {
		return false, unreadRef(f.rel, f.err)
	}
	if path.Ext(namefold.ModTree(f.rel)) == ".star" {
		if f.named == nil {
			f.named = map[int]bool{}
		}
		if _, ok := f.named[n]; !ok && f.missionErr == nil {
			found, err := modrt.ScriptNamesMission(f.rel, f.data, n)
			f.named[n] = found
			f.missionErr = unreadRef(f.rel, err)
		}
		return f.named[n], f.missionErr
	}
	if f.named == nil {
		f.named = map[int]bool{}
		scenario, err := decodeHeadlessScenario(f.data)
		if err != nil {
			if !otherJSON(f.data) {
				f.missionErr = unreadRef(f.rel, err)
			}
		} else {
			f.named[scenario.Mission] = true
			for _, step := range scenario.Steps {
				if step.At != nil && step.At.WorldMapMission != nil {
					f.named[*step.At.WorldMapMission] = true
				}
				if step.State != nil && step.State.Mission != nil {
					f.named[*step.State.Mission] = true
				}
				cmd := strings.TrimSpace(step.Command)
				if strings.EqualFold(cmd, "activate") || strings.EqualFold(cmd, "select_control") {
					if target, ok := ui.ScenarioMissionTarget(step.Target); ok {
						f.named[target] = true
					}
				}
			}
		}
	}
	return f.named[n], f.missionErr
}

func otherJSON(src []byte) bool {
	var value any
	if json.Unmarshal(src, &value) != nil {
		return false
	}
	fields, _ := value.(map[string]any)
	for k := range fields {
		if strings.EqualFold(k, "mission") || strings.EqualFold(k, "stage") {
			return false
		}
		if strings.EqualFold(k, "steps") {
			// A town can also have steps, grouped by its scene clocks.
			d, err := town.Parse(src)
			return err == nil && d.Town != ""
		}
	}
	return true
}
