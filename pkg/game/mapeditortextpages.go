package game

import (
	"bytes"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

type storedPage struct {
	source, name, lang string
	data               []byte
	inside             string
	shown              bool
}

func (p *textPass) pageRoots(place mod.MissionPlace) []string {
	roots := []string{place.Pages("")}
	if d := p.w.Project; d != nil {
		for _, r := range d.Missions {
			if r.Texts == "" {
				continue
			}
			for _, l := range textLanguages() {
				if !namesFile(place.Map, strings.ReplaceAll(draftPlace(r).Map, "{lang}", l)) {
					continue
				}
				root := strings.ReplaceAll(r.Texts, "{lang}", l)
				if locale.Known(path.Base(root)) {
					root = path.Dir(root)
				}
				if !slices.Contains(roots, root) {
					roots = append(roots, root)
				}
			}
		}
	}
	return roots
}

func (p *textPass) pages(tab *mapInspectionEdits, place mod.MissionPlace, lang string, open bool, inside map[string][]byte) bool {
	if !(p.wants("messages") || p.wants("pages") || p.wants("names") || p.wants("files") || p.wants("talks")) {
		return false
	}
	w := tab.workspace
	local := tab.inspector.pageLanguage()
	if open {
		p.sectionPages(tab)
	}
	if !p.wants("messages") && !p.wants("pages") && !p.wants("names") {
		return false
	}
	if open && tab.TextsInside() && p.needsMap(place.Map) {
		var err error
		inside, _, _, err = tab.sourceTexts()
		if err != nil {
			p.unread(place.Map, err)
			return false
		}
		if inside == nil {
			inside = map[string][]byte{}
		}
		maps.Copy(inside, w.RecordPages)
		for name, b := range w.ownPages() {
			key := local + "/" + name
			if _, ok := inside[key]; ok {
				inside[key] = b
			}
		}
		var saved editorWorkspaceState
		decodeWorkspace(tab.savedWorkspace, &saved)
		tab.removedPages(&saved, func(key string, _ []byte) { delete(inside, key) })
	}
	var pages []storedPage
	add := func(src, key string, b []byte, record bool) {
		if !pageTreeName(key) {
			return
		}
		folder, name := path.Split(key)
		l := strings.TrimSuffix(folder, "/")
		if l == "" {
			l = lang
		}
		pg := storedPage{source: src, name: name, lang: l, data: b}
		if record {
			pg.inside = key
		}
		pages = append(pages, pg)
	}
	for _, key := range slices.Sorted(maps.Keys(inside)) {
		add(place.Map+"#"+key, key, inside[key], true)
	}
	if p.w.Project != nil {
		for _, root := range p.pageRoots(place) {
			for _, rel := range p.view.names {
				if len(rel) <= len(root) || !namesFile(rel[:len(root)+1], root+"/") {
					continue
				}
				key := rel[len(root)+1:]
				if !pageTreeName(key) || !p.selected(rel) {
					continue
				}
				b, err := p.read(rel)
				if err != nil {
					p.unread(rel, err)
					continue
				}
				add(rel, key, b, false)
			}
		}
	}
	if open {
		for _, name := range slices.Sorted(maps.Keys(w.ownPages())) {
			b := w.Pages[name]
			at := -1
			for i, page := range pages {
				if page.name != name || !bytes.Equal(page.data, b) {
					continue
				}
				if at < 0 || page.lang == local && pages[at].lang != local {
					at = i
				}
			}
			if at >= 0 {
				pages[at].shown = true
				continue
			}
			if p.w.Project != nil && !p.selected(path.Join(place.Pages(local), name)) {
				continue
			}
			src := path.Join(place.Pages(local), name)
			l := lang
			if p.w.Project != nil && place.Map != "map" {
				l = local
			}
			pages = append(pages, storedPage{source: src, name: name, lang: l, data: b, shown: true})
		}
	}
	changed := false
	for _, page := range pages {
		src := page.source
		if !p.seen[src] {
			b, err := p.page(tab, page)
			if err != nil {
				p.fail(src, err)
				continue
			}
			if !bytes.Equal(b, page.data) {
				p.changed[src] = b
				p.dirty = true
				if page.inside != "" {
					if !open {
						p.closedMap.changes = append(p.closedMap.changes, closedTextChange{page.inside, page.data, b})
						inside[page.inside] = b
					} else if page.inside == local+"/"+page.name {
						page.shown = true
					} else {
						if w.RecordPages == nil {
							w.RecordPages = map[string][]byte{}
						}
						w.RecordPages[page.inside] = b
					}
					changed = true
				} else if p.w.Project != nil && place.Map != "map" {
					p.keepClosed(src, page.data, b)
					p.w.Project.Files[src] = b
				}
			}
		}
		if b, ok := p.changed[src]; ok && page.shown {
			w.Pages[page.name] = b
		}
	}
	return changed
}

func (p *textPass) page(tab *mapInspectionEdits, pg storedPage) ([]byte, error) {
	scope := "pages"
	n, msg := tab.row().messages.number(pg.name)
	if msg {
		scope = "messages"
	} else if placedNamePage(pg.name) {
		scope = "names"
	}
	if !p.source(scope, pg.source, pg.lang) {
		return pg.data, nil
	}
	w := &editorWorkspaceState{Pages: map[string][]byte{pg.name: pg.data}}
	raw, _ := tab.inspector.pageText(w, pg.name)
	text := raw
	switch scope {
	case "messages":
		var err error
		text, err = p.parts(tab, scope, pg.source, fmt.Sprintf("message %d", n), pg.lang, raw)
		if err != nil {
			return nil, err
		}
	case "names":
		names, bad := readPlacedNames(raw)
		if len(bad) != 0 {
			p.unread(pg.source, fmt.Errorf("%s %v", pg.name, bad))
			return pg.data, nil
		}
		changed := false
		for _, num := range slices.Sorted(maps.Keys(names)) {
			where := fmt.Sprintf("%s %d", pg.name, num)
			next := p.Visit(scope, pg.source, where, pg.lang, names[num])
			if next == names[num] {
				continue
			}
			if strings.TrimSpace(next) != next {
				return nil, fmt.Errorf("%s: %w", where, wordErr("editor.unit.name.refused", maxPlacedNameRunes))
			}
			if err := tab.placedNameAllowed(next); err != nil {
				return nil, fmt.Errorf("%s: %w", where, err)
			}
			if next == "" {
				delete(names, num)
			} else {
				names[num] = next
			}
			changed = true
		}
		if changed {
			text = string(placedNamesText(names))
		}
	default:
		text = p.Visit(scope, pg.source, pg.name, pg.lang, raw)
	}
	if text == raw {
		return pg.data, nil
	}
	if err := tab.withPage(w, pg.name, text); err != nil {
		return nil, err
	}
	return w.Pages[pg.name], nil
}

func (p *textPass) parts(tab *mapInspectionEdits, scope, src, where, lang, raw string) (string, error) {
	if len(decodeMessageMarkup(raw).pages()) == 0 {
		text := p.Visit(scope, src, where+" part 0", lang, raw)
		if text != raw && scope == "talks" && !talkBodyAllowed(text, false) {
			return "", wordErr("editor.towns.err.talk")
		}
		if text != raw && scope == "messages" {
			parts := []ui.InspectionMessagePart{{Body: text, Speaker: -1, Number: 1, Source: -1}}
			if used, limit := tab.MessageFit(parts, 0); limit > 0 && used > limit {
				return "", wordErr("editor.message.toolong", 1, used, limit)
			}
		}
		return text, nil
	}
	parts := tab.messagePartsOf(raw)
	values := map[int]string{}
	changed := false
	for i, part := range parts {
		if part.Ends {
			continue
		}
		text, ok := values[part.Source]
		if !ok {
			text = p.Visit(scope, src, fmt.Sprintf("%s part %d", where, i), lang, part.Body)
			values[part.Source] = text
		}
		if text != part.Body {
			if strings.Contains(text, "<") && !strings.Contains(part.Body, "<") {
				return "", wordErr("editor.message.unreached")
			}
			if scope == "talks" && !talkBodyAllowed(text, false) {
				return "", wordErr("editor.towns.err.talk")
			}
			parts[i].Body = text
			changed = true
		}
	}
	if !changed {
		return raw, nil
	}
	return tab.messageValue(raw, parts)
}

func (p *textPass) looseFiles() {
	if !p.wants("files") && !p.wants("messages") && !p.wants("talks") {
		return
	}
	for _, rel := range p.view.names {
		if !strings.HasPrefix(namefold.ModTree(rel), mod.FilesDir+"/") || !p.selected(rel) {
			continue
		}
		if kind, ok := mod.InstallFileKind(rel); !ok || kind != mod.FileText {
			continue
		}
		b, err := p.read(rel)
		if err != nil {
			p.unread(rel, err)
			continue
		}
		p.installText(p.root, rel, b)
	}
}

func (p *textPass) installText(tab *mapInspectionEdits, src string, b []byte) []byte {
	if next, ok := p.changed[src]; ok {
		return next
	}
	if p.seen[src] || !p.selected(src) {
		return b
	}
	id := ""
	if tab.inspector.mod != nil {
		id = tab.inspector.mod.id
	}
	f, err := mod.DraftInstallFile(id, tab.pictureDensity(), src, b)
	if err != nil {
		p.unread(src, err)
		return b
	}
	l := f.Lang
	if l == mod.CommonFiles {
		l = ""
	}
	scope := "files"
	if mod.FoldAddress(f.Address) == mod.FoldAddress(secondTownText) {
		scope = "talks"
	}
	if d := p.w.Project; d != nil && tab.townsBook() != nil {
		for _, r := range d.Towns {
			if addr, _, ok := tab.talkAddress(r.Row); ok && mod.FoldAddress(f.Address) == mod.FoldAddress(addr) {
				scope = "talks"
				break
			}
		}
	}
	w := &editorWorkspaceState{Sections: f.Address, Pages: map[string][]byte{f.Address: b}}
	keys := heldPageNames(w)
	if len(keys) == 0 {
		if !p.source(scope, src, l) {
			return b
		}
		var text string
		if scope == "talks" || len(decodeMessageMarkup(string(b)).pages()) != 0 {
			text, err = p.parts(tab, scope, src, f.Address, l, string(b))
		} else {
			text = p.Visit(scope, src, f.Address, l, string(b))
		}
		if err == nil && text != string(b) {
			err = tab.inspector.checkPageText(text, false)
		}
		if err != nil {
			p.fail(src, err)
			return b
		}
		w.Pages[f.Address] = []byte(text)
	} else {
		for _, key := range keys {
			family := scope
			if _, ok := tab.row().messages.number(key); ok && scope != "talks" {
				family = "messages"
			}
			if !p.source(family, src, l) {
				continue
			}
			raw, ok := tab.inspector.pageText(w, key)
			if !ok {
				continue
			}
			var text string
			if family == "messages" || family == "talks" {
				text, err = p.parts(tab, family, src, key, l, raw)
			} else {
				text = p.Visit(family, src, key, l, raw)
			}
			if err == nil && text != raw {
				err = tab.withPage(w, key, text)
			}
			if err != nil {
				p.fail(src+" "+key, err)
				return b
			}
		}
	}
	out := w.Pages[f.Address]
	if bytes.Equal(out, b) {
		return b
	}
	if _, err := mod.DraftInstallFile(id, tab.pictureDensity(), src, out); err != nil {
		p.fail(src, err)
		return b
	}
	if d := p.w.Project; d != nil {
		d.Files[src] = out
	}
	p.changed[src] = out
	p.dirty = true
	return out
}
