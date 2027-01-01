package game

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
)

func (r *modRefs) characterUse(key string) error {
	if key == "" {
		return nil
	}
	for _, m := range r.w.Project.Missions {
		for _, g := range m.Party {
			if g.Character == key {
				return wordErr("editor.characters.err.used", cmp.Or(m.Title, m.Key)+r.s.inspector.mainHeroSuffix(g.MainClass, g.MainSex), m.Number)
			}
		}
		for _, a := range m.Adjust {
			if a.Character == key {
				return wordErr("editor.refs.adjust", cmp.Or(m.Title, m.Key)+r.s.inspector.mainHeroSuffix(a.MainClass, a.MainSex), m.Number)
			}
		}
	}
	if err := r.townsError(); err != nil {
		return err
	}
	for _, record := range r.w.Project.Towns {
		if record.Off {
			continue
		}
		if record.Row.Who.Character == key {
			return wordErr("editor.refs.hire", fmt.Sprintf("%s / %s", mod.TownsFile, record.Key()), key)
		}
		for _, c := range record.Row.When {
			if c.Companion == key {
				return wordErr("editor.refs.companion", fmt.Sprintf("%s / %s", mod.TownsFile, record.Key()), key)
			}
		}
	}
	talks, unread := r.forChange().dialogues(true)
	if len(unread) != 0 {
		return unread[0]
	}
	for _, f := range talks {
		for _, n := range f.dialogue.Nodes {
			for _, reply := range n.Replies {
				for _, c := range reply.When {
					if c.Offer.Companion == key {
						return wordErr("editor.refs.companion", fmt.Sprintf("%s:%d", f.rel, reply.Line), key)
					}
				}
			}
		}
	}
	return nil
}

func (r *modRefs) clipDialogue(held map[string][]byte, name string) *referenceFile {
	rel := name + ".toml"
	if own := r.s.ownMap(); own != "" {
		rel = path.Join(mod.MissionPlace{Map: own}.Dialogs(), rel)
	}
	if held[name] == nil {
		return &referenceFile{rel: rel, err: wordErr("editor.dialogue.err.missing", name)}
	}
	return r.read(rel, held[name], true)
}

func (r *modRefs) speakerRows(id string) ([]mod.Speaker, error) {
	return r.optionalFile(mod.SpeakersFile).speakerRows(id)
}

func (f *referenceFile) speakerRows(id string) ([]mod.Speaker, error) {
	if f == nil {
		return nil, nil
	}
	if f.err != nil {
		return nil, unreadRef(f.rel, f.err)
	}
	if f.roster == nil {
		data, err := mod.ParseSpeakers(id, f.rel, f.data)
		f.roster, f.rosterErr = &data, err
	}
	return f.roster.Speakers, unreadRef(f.rel, f.rosterErr)
}

func modSpeakerNumber(id int) bool {
	return id >= mod.FirstModSpeaker && id <= mod.LastModSpeaker
}

func messageSpeakers(b []byte) []int {
	var out []int
	for _, tag := range decodeMessageMarkup(string(b)).Tags {
		if id, named := tagSpeaker(tag.Tag); named {
			out = append(out, id)
		}
	}
	return out
}

func (f *referenceFile) speakerRefs(x *MapInspector) map[int][]string {
	if f.speakers != nil {
		return f.speakers
	}
	f.speakers = map[int][]string{}
	if f.err != nil {
		f.speakerErr = f.err
		return f.speakers
	}
	text := func(place string, b []byte) {
		for _, id := range messageSpeakers(b) {
			f.speakers[id] = append(f.speakers[id], place)
		}
	}
	low := namefold.ModTree(f.rel)
	switch {
	case f.dialogue != nil || mod.IsDialogueFile(low) || path.Dir(low) == mod.ModDialogs:
		d, err := f.parseDialogue()
		f.speakerErr = err
		if err == nil {
			for _, node := range d.Nodes {
				if node.Speaks {
					f.speakers[node.Speaker] = []string{f.rel}
				}
				if node.Voice != "" {
					f.voices = append(f.voices, node.Voice)
				}
				for _, reply := range node.Replies {
					if reply.Once {
						f.marks = append(f.marks, uint32(reply.Mark))
					}
				}
			}
		}
	case IsMapPath(low):
		if one := f.level; one != nil && one.err == nil && !one.level.HasTextsRecord() {
			break
		}
		pages, found, err := alm.TextsOf(f.data)
		// TextsOf also reports no record when the record walk fails.
		if !found && err == nil {
			err = f.closedMap(x).err
		}
		f.speakerErr = err
		for name, b := range pages {
			text(f.rel+" ("+name+")", b)
		}
	case strings.HasSuffix(low, ".txt") || slices.Contains(textFiles(), f.rel):
		text(f.rel, f.data)
	}
	return f.speakers
}

func (r *modRefs) pageSpeakers(out map[int][]string) {
	pages := maps.Clone(r.w.RecordPages)
	if pages == nil {
		pages = map[string][]byte{}
	}
	maps.Copy(pages, r.w.Pages)
	for name, b := range pages {
		for _, id := range messageSpeakers(b) {
			out[id] = append(out[id], name)
		}
	}
}

// Only this map can show its unit speakers.
func (r *modRefs) unitSpeakers() (map[int][]string, []error) {
	out := map[int][]string{}
	var unread []error
	r.pageSpeakers(out)
	for _, name := range slices.Sorted(maps.Keys(r.w.Dialogues)) {
		if r.w.Dialogues[name] == nil {
			continue
		}
		f := r.clipDialogue(r.w.Dialogues, name)
		if _, err := f.parseDialogue(); err != nil {
			unread = append(unread, unreadRef(f.rel, err))
			continue
		}
		maps.Copy(out, f.speakerRefs(r.s.inspector))
	}
	return out, unread
}

func (r *modRefs) speakers() (map[int][]string, []error) {
	var unread []error
	if err := r.townsError(); err != nil {
		unread = append(unread, err)
	}
	out := map[int][]string{}
	for _, o := range r.w.Project.Towns {
		if !o.Off {
			out[o.Row.Speaker] = []string{mod.TownsFile}
		}
	}
	read := func(f *referenceFile) {
		for id, places := range f.speakerRefs(r.s.inspector) {
			if mod.IsDialogueFile(f.rel) && namesFile(path.Dir(f.rel), mod.MissionPlace{Map: r.s.ownMap()}.Dialogs()) {
				name := strings.TrimSuffix(path.Base(f.rel), ".toml")
				if r.w.Dialogues[name] != nil {
					places = []string{name}
				}
			}
			out[id] = append(out[id], places...)
		}
		if f.speakerErr != nil {
			unread = append(unread, unreadRef(f.rel, f.speakerErr))
		}
	}
	dialogues, failed := r.dialogues(false)
	unread = append(unread, failed...)
	for _, f := range dialogues {
		read(f)
	}
	own := r.s.ownMap()
	r.pageSpeakers(out)
	for _, rel := range r.view.names {
		low := namefold.ModTree(rel)
		if IsMapPath(low) {
			if r.s.model != nil && namesFile(rel, own) {
				continue
			}
		} else if !strings.HasSuffix(low, ".txt") && !slices.Contains(textFiles(), rel) {
			continue
		}
		read(r.file(rel))
	}
	for id, places := range out {
		slices.Sort(places)
		out[id] = slices.Compact(places)
	}
	return out, unread
}

// Speaker records reserve their pictures even when the record is off.
func (r *modRefs) speakerNumbers() (map[int32]bool, map[string]bool, []error, error) {
	x := r.s.inspector
	own, err := r.speakerRows(x.mod.id)
	if err != nil {
		return nil, nil, nil, err
	}
	uses, unread := r.speakers()
	held := map[int32]bool{}
	pictures := map[string]bool{}
	for _, r := range own {
		held[r.ID] = true
		pictures[r.Picture] = true
	}
	for id := range uses {
		if modSpeakerNumber(id) {
			held[int32(id)] = true
		}
	}
	// An unreadable neighbour does not block an add.
	entries, _ := mod.Scan(filepath.Dir(filepath.Clean(x.mod.dir)))
	for _, e := range entries {
		if sameSaveName(e.Dir, x.mod.dir) {
			continue
		}
		b, err := modSpeakersFile(e.Dir)
		if err != nil {
			continue
		}
		f := &referenceFile{rel: mod.SpeakersFile, data: b}
		other, err := f.speakerRows(e.Folder)
		if err != nil {
			continue
		}
		for _, r := range other {
			held[r.ID] = true
		}
	}
	return held, pictures, unread, nil
}
