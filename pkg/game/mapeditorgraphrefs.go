package game

import (
	"bytes"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/town"
	"againrom/pkg/words"
)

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
	if before.Place != "" {
		return nil
	}
	talks := before.Talks()
	for i, talk := range talks {
		if slices.ContainsFunc(talks[:i], func(t town.NamedTalk) bool { return t.Name == talk.Name }) {
			continue
		}
		if err := s.dropDialogue(w, talk.Name); err != nil {
			return err
		}
	}
	return nil
}

func (s *mapInspectionEdits) dropDialogue(w *editorWorkspaceState, name string) error {
	refs := s.references(w).forChange()
	if refs.offerUses(func(row town.OfferRow) bool { return row.Place == "" && row.NamesTalk(name) }) {
		return nil
	}
	voices, err := refs.talkCleanup(name)
	if err != nil {
		return err
	}
	s.syncDialogueDrafts(w.Project, mod.ModDialogs, map[string][]byte{name: nil})
	for _, rel := range voices {
		if err := (kindFiles{s: s, w: w}).drop(rel); err != nil {
			return err
		}
	}
	return nil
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
	used := s.references(w).offerUses(func(row town.OfferRow) bool {
		p, _, ok := s.talkAddress(row)
		return ok && p == old
	})
	for _, lang := range append([]string{mod.CommonFiles}, textLanguages()...) {
		rel, held := talkFile(d, lang, old)
		if !held {
			continue
		}
		if section != "" {
			if !keep || before.Talk.Name != "" {
				continue
			}
			part := talkPart(d.Files[rel], section)
			if len(part) > 0 && mod.TalkBody(part) != strings.TrimSpace(words.For(lang).Text("editor.towns.talk.default")) {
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
