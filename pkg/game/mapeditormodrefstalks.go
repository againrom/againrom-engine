package game

import (
	"maps"
	"path"
	"slices"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/town"
)

func (r *modRefs) offerUses(uses func(town.OfferRow) bool) bool {
	s, w := r.s, r.w
	book := s.townsBook()
	if book == nil {
		for _, rec := range w.Project.Towns {
			if !rec.Off && uses(rec.Row) {
				return true
			}
		}
		return false
	}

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

func (r *modRefs) voiceFile(voice string) (string, bool) {
	var found []string
	for rel, b := range r.w.Project.Files {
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

func (r *modRefs) talkCleanup(name string) ([]string, error) {
	rel := path.Join(mod.ModDialogs, name+".toml")
	names, err := r.dialogueNames()
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(names, func(p string) bool { return namesFile(p, rel) })
	if at < 0 {
		return nil, nil
	}
	file := r.file(names[at])
	talk, err := file.parseDialogue()
	if err != nil {
		// The row can go. Keep every sound if its own talk cannot be read.
		return nil, nil
	}
	voices := map[string]string{}
	for _, node := range talk.Nodes {
		if node.Voice != "" {
			if p, ok := r.voiceFile(node.Voice); ok {
				voices[mod.FoldAddress(node.Voice)] = p
			}
		}
	}
	if len(voices) == 0 {
		return nil, nil
	}
	files, unread := r.dialogues(false)
	if len(unread) != 0 {
		return nil, unread[0]
	}
	for _, f := range files {
		if namesFile(f.rel, rel) {
			continue
		}
		for _, node := range f.dialogue.Nodes {
			delete(voices, mod.FoldAddress(node.Voice))
		}
	}
	return slices.Sorted(maps.Values(voices)), nil
}
