package game

import (
	"bytes"
	"cmp"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/namefold"
	"againrom/pkg/town"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

func (s *mapInspectionEdits) missionReferences(w *editorWorkspaceState, old, number int) error {
	d := w.Project
	refusal := func(field string) error { return fmt.Errorf(s.inspector.word("editor.graph.reference"), field, old) }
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
		if err := change(mod.MissionsFile+" / "+m.Key+" / AutoGetMission", m.AutoGetMission); err != nil {
			return err
		}
	}
	for i := range d.TownRecords {
		e := &d.TownRecords[i].Entry
		if err := change(mod.TownsFile+" / opens-after", &e.OpensAfter); err != nil {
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
	view := projectView(s.inspector.mod.files, d.Files)
	for _, rel := range view.names {
		folded := namefold.ModTree(rel)
		if strings.HasSuffix(folded, ".json") && !strings.HasPrefix(path.Base(folded), ".") || strings.HasSuffix(folded, ".star") {
			data, held := view.Draft(rel)
			if !held {
				var err error
				data, err = modDataFile(s.inspector.mod.dir, rel)
				if err != nil {
					return err
				}
			}
			if externalMissionReference(folded, data, old) {
				return refusal(rel)
			}
		}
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

func externalMissionReference(file string, data []byte, n int) bool {
	if path.Ext(file) == ".star" {
		return modrt.ScriptNamesMission(file, data, n)
	}
	scenario, err := decodeHeadlessScenario(data)
	if err != nil {
		return false
	}
	if scenario.Mission == n {
		return true
	}
	return slices.ContainsFunc(scenario.Steps, func(step HeadlessStep) bool {
		if step.At != nil && step.At.WorldMapMission != nil && *step.At.WorldMapMission == n ||
			step.State != nil && step.State.Mission != nil && *step.State.Mission == n {
			return true
		}
		switch strings.ToLower(strings.TrimSpace(step.Command)) {
		case "activate", "select_control":
			target, ok := ui.ScenarioMissionTarget(step.Target)
			return ok && target == n
		}
		return false
	})
}

func (s *mapInspectionEdits) moveGraphText(w *editorWorkspaceState, old, lang, address string, keepOld bool) error {
	d := w.Project
	dest, held := talkFile(d, lang, address)
	if namefold.ModTree(old) == namefold.ModTree(dest) {
		return nil
	}
	if d.Files[old] == nil {
		return fmt.Errorf("%s: %w", old, fs.ErrNotExist)
	}
	if !held && slices.ContainsFunc(s.projectFiles(d), func(name string) bool { return namefold.ModTree(name) == namefold.ModTree(dest) }) {
		return fmt.Errorf(s.inspector.word("editor.graph.texttaken"), dest)
	}
	if held && !bytes.Equal(d.Files[dest], d.Files[old]) {
		return fmt.Errorf(s.inspector.word("editor.graph.texttaken"), dest)
	}
	d.Files[dest] = d.Files[old]
	if keepOld {
		return nil
	}
	return (kindFiles{s: s, w: w}).drop(old)
}

func (s *mapInspectionEdits) dropTalk(w *editorWorkspaceState, before town.OfferRow) error {
	return s.moveOfferTalk(w, before, town.OfferRow{})
}

func (s *mapInspectionEdits) moveOfferTalk(w *editorWorkspaceState, before, after town.OfferRow) error {
	d := w.Project
	old, section, ok := s.talkAddress(before)
	if !ok {
		return nil
	}
	dest, newSection, keep := s.talkAddress(after)
	keep = keep && !after.Equal(town.OfferRow{})
	if keep && dest == old && section == newSection {
		return nil
	}
	used := s.offerTextUsed(w, old)
	for _, lang := range append([]string{mod.CommonFiles}, textLanguages()...) {
		rel, held := talkFile(d, lang, old)
		if !held {
			continue
		}
		if section != "" {
			if !keep {
				continue
			}
			if len(talkPart(d.Files[rel], section)) > 0 {
				return fmt.Errorf(s.inspector.word("editor.graph.reference"), rel+" #"+section, before.Topic)
			}
			continue
		}
		defaultText := mod.TalkText(before.NPC, words.For(lang).Text("editor.towns.talk.default"))
		generated := before.Place == "" && lang != mod.CommonFiles && bytes.Equal(d.Files[rel], defaultText)
		if keep && !(generated && (before.NPC != after.NPC || before.Place != after.Place)) {
			if err := s.moveGraphText(w, rel, lang, dest, used); err != nil {
				return err
			}
		} else if generated && !used {
			if err := (kindFiles{s: s, w: w}).drop(rel); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *mapInspectionEdits) offerTextUsed(w *editorWorkspaceState, address string) bool {
	uses := func(r town.OfferRow) bool {
		p, _, ok := s.talkAddress(r)
		return ok && p == address
	}
	var base []town.OfferRow
	if stock := s.inspector.installFlow(); stock != nil {
		base = stock.campaign.Towns.baseOffers(stock.campaign)
	}
	table := s.townsBook().offerTable()
	overridden := make(map[town.OfferKey]bool, len(w.Project.Towns))
	for _, o := range w.Project.Towns {
		overridden[o.Key()] = true
		if o.Off {
			continue
		}
		row, _ := keyed(base, o.Key())
		o.Apply(&row)
		if uses(row) {
			return true
		}
	}
	return slices.ContainsFunc(base, func(r town.OfferRow) bool { return !overridden[table.Key(r)] && uses(r) })
}
