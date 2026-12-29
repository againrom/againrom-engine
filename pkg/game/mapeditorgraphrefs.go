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
	refusal := func(field string) error { return wordErr("editor.graph.reference", field, old) }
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
		for j := range m.Links {
			if err := change(mod.MissionsFile+" / "+m.Key+" / AutoGetMission", &m.Links[j].Mission); err != nil {
				return err
			}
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
	talks, err := s.changedTalks(w, func(file string, r mod.DialogueReply) (moved bool, err error) {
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
		return wordErr("editor.graph.texttaken", dest)
	}
	if held && !bytes.Equal(d.Files[dest], d.Files[old]) {
		return wordErr("editor.graph.texttaken", dest)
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

// dropTalkDialogue takes the dialogue a deleted tavern row named, and the
// mod's sound files only that dialogue played, out of the project: a dialogue
// another row of the draft names stays, and a sound another dialogue names
// stays. It is the same draft step as the row's removal.
func (s *mapInspectionEdits) dropTalkDialogue(w *editorWorkspaceState, before town.OfferRow) error {
	name := before.Talk.Name
	if name == "" || before.Place != "" || s.offerDialogueUsed(w, name) {
		return nil
	}
	d := w.Project
	rel := mod.ModDialogs + "/" + name + ".toml"
	var voices []string
	for held, b := range d.Files {
		if b == nil || namefold.ModTree(held) != namefold.ModTree(rel) {
			continue
		}
		if f, err := mod.ParseDialogue(rel, b); err == nil {
			for _, n := range f.Nodes {
				if n.Voice != "" && !slices.Contains(voices, n.Voice) {
					voices = append(voices, n.Voice)
				}
			}
		}
	}
	s.syncDialogueDrafts(d, mod.ModDialogs, map[string][]byte{name: nil})
	for _, voice := range voices {
		if s.dialogueVoiceUsed(w, voice) {
			continue
		}
		if rel, ok := s.heldVoiceFile(d, voice); ok {
			if err := (kindFiles{s: s, w: w}).drop(rel); err != nil {
				return err
			}
		}
	}
	return nil
}

// offerDialogueUsed reports whether any other row of the draft w names the
// dialogue name as its talk: the mod's rows over the install's.
func (s *mapInspectionEdits) offerDialogueUsed(w *editorWorkspaceState, name string) bool {
	book := s.townsBook()
	if book == nil {
		return false
	}
	uses := func(r town.OfferRow) bool { return r.Place == "" && r.Talk.Name == name }
	var base []town.OfferRow
	if stock := s.inspector.installFlow(); stock != nil {
		base = stock.campaign.Towns.baseOffers(stock.campaign)
	}
	table := book.offerTable()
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

// dialogueVoiceUsed reports whether a dialogue of the mod or the open map's
// dialogues names the install path voice.
func (s *mapInspectionEdits) dialogueVoiceUsed(w *editorWorkspaceState, voice string) bool {
	uses := func(place string, b []byte) bool {
		if b == nil {
			return false
		}
		if d, err := mod.ParseDialogue(place, b); err == nil {
			return slices.ContainsFunc(d.Nodes, func(n mod.DialogueNode) bool { return n.Voice == voice })
		}
		return false
	}
	for held, b := range w.Project.Files {
		low := namefold.ModTree(held)
		if (mod.IsDialogueFile(low) || (strings.HasPrefix(low, mod.ModDialogs+"/") && strings.HasSuffix(low, ".toml"))) && uses(held, b) {
			return true
		}
	}
	for name, b := range w.Dialogues {
		if uses(name+".toml", b) {
			return true
		}
	}
	return false
}

// heldVoiceFile is the project's file of the mod that holds the install
// path voice under files/, by its path in the mod: the one in the common
// folder, else the only one. A copy held in a language folder beside a common
// one is another file of the mod and stays.
func (s *mapInspectionEdits) heldVoiceFile(d *editorModDocument, voice string) (string, bool) {
	var found []string
	for rel, b := range d.Files {
		if b == nil || !strings.HasPrefix(namefold.ModTree(rel), mod.FilesDir+"/") {
			continue
		}
		rest, ok := strings.CutPrefix(rel, mod.FilesDir+"/")
		if !ok {
			continue
		}
		if folder, address, two := strings.Cut(rest, "/"); two && mod.FoldAddress(address) == mod.FoldAddress(voice) {
			if folder == mod.CommonFiles {
				return rel, true
			}
			found = append(found, rel)
		}
	}
	if len(found) == 1 {
		return found[0], true
	}
	return "", false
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
				return wordErr("editor.graph.reference", rel+" #"+section, before.Topic)
			}
			continue
		}
		defaultText := mod.TalkText(offerFace(before), words.For(lang).Text("editor.towns.talk.default"))
		generated := lang != mod.CommonFiles && bytes.Equal(d.Files[rel], defaultText)
		if keep && !(generated && (before.NPC != after.NPC || before.Place != after.Place || offerFace(before) != offerFace(after))) {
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
