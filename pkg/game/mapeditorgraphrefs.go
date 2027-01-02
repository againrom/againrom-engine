package game

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/town"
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

func (s *mapInspectionEdits) moveOfferTalk(w *editorWorkspaceState, before, after town.OfferRow, pending ...town.OfferRow) error {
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
	same := keep && before.Topic == after.Topic && before.Kind == after.Kind && before.Talk.Name == "" && after.Talk.Name == ""
	used := s.references(w).offerUses(func(row town.OfferRow) bool {
		p, key, ok := s.talkAddress(row)
		return ok && p == old && key == section
	})
	x := s.inspector
	own := x.pageLanguage()
	hasProjectText := func(path string) bool {
		_, common := talkFile(d, mod.CommonFiles, path)
		_, local := talkFile(d, own, path)
		return common || local
	}
	installed := same && x.hasTalk(dest, newSection)
	// When several rows join, a later row's own text takes priority over an install copy.
	carry := same && !installed && !hasProjectText(old) && !hasProjectText(dest)
	if carry && slices.ContainsFunc(pending, func(r town.OfferRow) bool {
		path, _, ok := s.talkAddress(r)
		return ok && hasProjectText(path)
	}) {
		carry = false
	}
	for _, lang := range append([]string{mod.CommonFiles}, textLanguages()...) {
		rel, held := talkFile(d, lang, old)
		if !held {
			continue
		}
		src := d.Files[rel]
		part := talkPart(src, section)
		generated := lang != mod.CommonFiles && talkGreeting(lang, mod.TalkBody(part)) && bytes.Count(part, []byte("<")) <= 1
		if section != "" {
			if !keep || before.Talk.Name != "" || len(part) == 0 || generated {
				continue
			}
			if !same {
				return wordErr("editor.graph.reference", rel+" #"+section, before.Topic)
			}
			target := talkPart(src, newSection)
			// Drop the shared file only if the move accounts for every change.
			if !used && lang == own && installed && bytes.Equal(part, target) {
				base, err := x.installEventText(townTextSource.at())
				if err != nil {
					return err
				}
				withCopy, err := withTextSection(string(base), section, string(part))
				if err == nil && withCopy == string(src) && !bytes.Equal(base, src) {
					if err := (kindFiles{s: s, w: w}).drop(rel); err != nil {
						return err
					}
				}
			}
			if len(target) == 0 && (!installed || lang != own && lang != mod.CommonFiles) {
				if err := putTalkPart(d, rel, newSection, src, part); err != nil {
					return err
				}
			}
			continue
		}
		_, taken := talkFile(d, lang, dest)
		redundant := generated && (!keep || installed || taken || before.Place != after.Place || offerFace(before) != offerFace(after))
		if installed && lang == own && !generated {
			base, err := x.installEventText(townDialogueSource.named(dest))
			redundant = err == nil && bytes.Equal(src, base)
		}
		if keep && !redundant {
			if err := s.moveGraphText(w, rel, lang, dest, used); err != nil {
				return err
			}
		} else if redundant && !used {
			if err := (kindFiles{s: s, w: w}).drop(rel); err != nil {
				return err
			}
		}
	}
	if !carry {
		return nil
	}
	address := townDialogueSource.named(old)
	if section != "" {
		address = townTextSource.at()
	}
	src, err := x.installEventText(address)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	part := talkPart(src, section)
	if len(part) == 0 {
		return nil
	}
	to, _ := talkFile(d, own, dest)
	return putTalkPart(d, to, newSection, src, part)
}
