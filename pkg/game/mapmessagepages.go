package game

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"math/bits"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/herokind"
	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// messageLines are a message body's lines as the player reads them: markup
// removed, each line trimmed, the empty lines before the first and after the
// last dropped.
func messageLines(body string) []string {
	var lines []string
	for _, candidate := range strings.Split(messagePlainText(body), "\n") {
		line := strings.TrimSpace(candidate)
		if line == "" && len(lines) == 0 {
			continue
		}
		lines = append(lines, line)
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func (x *MapInspector) messageUTF8(b []byte) string {
	return installText(nil, editorPageSource.holding(b), x.pageCode()).text()
}

func splitMessage(raw string) (string, int64) {
	speaker := int64(-1)
	if header, body, ok := messageHeader(raw); ok {
		if id, named := tagSpeaker(header); named {
			speaker = int64(id)
		}
		return body, speaker
	}
	return raw, speaker
}

func messageHeader(raw string) (string, string, bool) {
	if open, close, end, ok := eventPartRange([]byte(raw), 1, EventAudience{}); ok {
		body := strings.TrimPrefix(raw[close+1:end], "\r\n")
		return raw[open+1 : close], strings.TrimPrefix(body, "\n"), true
	}
	return "", "", false
}

// speakerRank orders the speaker list: no speaker first, then the row's hero
// roles, then every other speaker.
func speakerRank(roles []heroRole, id int64) int {
	if id < 0 {
		return -1
	}
	for i, r := range roles {
		if r.ID == id {
			return i
		}
	}
	return len(roles)
}

func (x *MapInspector) speakerRole(roles []heroRole, id int64) (string, bool) {
	for _, r := range roles {
		if r.ID == id {
			if r.Source == roleCompanion {
				name := x.messageUTF8([]byte(x.npcLine(id)))
				return name, name != ""
			}
			return x.word(r.Word), true
		}
	}
	return "", false
}

// heroFaceNotes are the hover lines of the portraits of the speakers whose
// person depends on the player's hero, by speaker.
func (x *MapInspector) heroFaceNotes(roles []heroRole) map[int64]string {
	notes := make(map[int64]string, len(roles))
	for _, r := range roles {
		if r.Source != roleCompanion {
			notes[r.ID] = x.word("editor.message.herofacetip")
		}
	}
	return notes
}

// speakerNotes are the remarks of the speaker numbers that name no person of
// the map: 1 and 2 are the catapult and the ballista, 3 to 15 are kinds of
// hired soldiers (DIV-7586). The records are the mission start's.
func (s *mapInspectionEdits) speakerNotes() map[int64]string {
	notes := map[int64]string{}
	for id, rec := range s.missionStart().records {
		if id >= 1 && id <= 15 && mercenaryRecord(rec) {
			notes[int64(id)] = s.inspector.word("editor.message.npc")
		}
	}
	return notes
}

// SetMessageSender keeps where a message not yet made is to be named.
func (s *mapInspectionEdits) SetMessageSender(owner *ui.InspectionMessageOwner) {
	s.messageOwner = nil
	if owner != nil {
		kept := *owner
		s.messageOwner = &kept
	}
}

// messageNamed are the units whom page is about: of the triggers that send an
// existing page, or of the trigger that is to send a page not yet made, taken
// from its wizard plan, its own row or the rows that hold the owner's action.
func (s *mapInspectionEdits) messageNamed(page uint32) map[uint32]bool {
	owner := s.messageOwner
	if page == ui.NewMessagePage && owner == nil {
		return nil
	}
	if page == ui.NewMessagePage && owner.Trigger != nil {
		named := map[uint32]bool{}
		for _, p := range owner.Trigger.Pairs {
			namedUnitValues(named, p.Left.Types[:], p.Left.Values[:])
			namedUnitValues(named, p.Right.Types[:], p.Right.Values[:])
		}
		return named
	}
	m, err := s.model.Map()
	if err != nil {
		return nil
	}
	if page != ui.NewMessagePage {
		return (&Mission{Map: m}).messageUnits(int32(page))
	}
	sc, err := m.Script()
	if err != nil || owner.Index < 0 {
		return nil
	}
	switch {
	case owner.Kind == ui.KindTrigger && owner.Index < len(sc.Triggers):
		sc.Triggers = sc.Triggers[owner.Index : owner.Index+1]
		return triggerNamedUnits(sc, func(alm.ScriptTrigger) bool { return true })
	case owner.Kind == ui.KindAction && owner.Index < len(sc.Actions):
		id := sc.Actions[owner.Index].ID
		return triggerNamedUnits(sc, func(t alm.ScriptTrigger) bool { return id != 0 && slices.Contains(t.Acts, id) })
	}
	return nil
}

func (s *mapInspectionEdits) MessageFields(page uint32, source ...int) []ui.InspectionField {
	if s.prepareWorkspace() != nil {
		return nil
	}
	raw := s.inspector.messageUTF8([]byte(newMessagePage))
	if page != ui.NewMessagePage {
		var exists bool
		if raw, exists = s.messagePage(page); !exists {
			return nil
		}
	}
	body, speaker := splitMessage(raw)
	if len(source) == 0 {
		d := decodeMessageMarkup(raw)
		if open, _, _, ok := eventPartRange([]byte(d.Raw), 1, EventAudience{}); ok {
			for _, tag := range d.Tags {
				if tag.Open == open {
					_, body, _ = tag.text()
					break
				}
			}
		}
	}
	if len(source) > 0 {
		parts := s.MessageParts(page)
		found := false
		for _, part := range parts {
			if part.Source == source[0] {
				body, speaker, found = part.Body, part.Speaker, true
				break
			}
		}
		if !found && source[0] != -1 {
			return nil
		}
		if !found {
			body, speaker = "", -1
		}
	}
	x := s.inspector
	choices := []ui.InspectionChoice{x.wordChoice(-1, "editor.message.nospeaker")}
	roles := s.row().heroRoles
	choices = append(choices, x.npcChoices(255, roles)...)
	layer := s.modSpeakerLayer()
	merge := func(e data.NPCEntry) {
		id := int64(e.ID)
		c := x.textChoice(id, fmt.Sprintf("%d: %s", e.ID, x.npcName(e, roles)))
		if i := slices.IndexFunc(choices, func(c ui.InspectionChoice) bool { return c.Value == id }); i >= 0 {
			choices[i] = c
		} else {
			choices = append(choices, c)
		}
	}
	for _, role := range roles {
		if role.Source == roleParty || role.Source == roleCompanion && x.npcLine(role.ID) != "" {
			merge(data.NPCEntry{ID: int32(role.ID)})
		}
	}
	for _, e := range s.speakerCatalog().Records() {
		if e.InMap() || e.Mod != "" {
			merge(e)
		}
	}
	for _, r := range layer {
		merge(r.NPCEntry)
	}
	// A name many records share (the mercenaries) trails the people who are
	// named alone, so a named speaker is not hidden behind a run of them.
	names := map[string]int{}
	for _, c := range choices {
		names[speakerChoiceName(c.Label)]++
	}
	shared := func(c ui.InspectionChoice) int {
		if c.Value >= 0 && names[speakerChoiceName(c.Label)] > 1 {
			return 1
		}
		return 0
	}
	slices.SortFunc(choices, func(a, b ui.InspectionChoice) int {
		if ra, rb := speakerRank(roles, a.Value), speakerRank(roles, b.Value); ra != rb {
			return ra - rb
		}
		if sa, sb := shared(a), shared(b); sa != sb {
			return sa - sb
		}
		return int(a.Value - b.Value)
	})
	found := false
	for _, c := range choices {
		found = found || c.Value == speaker
	}
	if !found {
		choices = append(choices, x.textChoice(speaker, strconv.FormatInt(speaker, 10)))
	}
	captions := make(map[int64]string, len(choices))
	for _, c := range choices {
		captions[c.Value] = speakerChoiceName(c.Label)
	}
	s.naming = s.messageNamed(page)
	defer func() { s.naming = nil }()
	icons, notes := s.npcPortraits(choices), x.heroFaceNotes(roles)
	if len(source) > 1 {
		s.heroFaces(ui.HeroAudience(source[1]), &icons, notes)
	}
	return []ui.InspectionField{workspaceText("body", x.word("editor.pages.body"), body), {Key: "speaker", Label: x.word("editor.message.speaker"), Value: speaker, Choices: choices, Icons: icons, IconTip: true, IconNotes: notes, SpeakerNotes: s.speakerNotes(), Grid: true, Captions: captions}}
}

// speakerChoiceName is a speaker choice's label without its leading id: the
// speaker's name under its portrait in the grid.
func speakerChoiceName(label string) string {
	if i := strings.Index(label, ": "); i > 0 {
		if _, err := strconv.ParseInt(label[:i], 10, 64); err == nil {
			return label[i+2:]
		}
	}
	return label
}

// heroFaces gives the speakers whose person depends on the player's hero the
// face the dialogue shows the heroes of a branch cell: the face the speaker
// resolution gives a starting hero of each of them, when it gives one face
// for all. Otherwise such a speaker keeps the list's face and says the face
// for these heroes is not known. A cell of every hero changes nothing.
func (s *mapInspectionEdits) heroFaces(heroes ui.HeroAudience, icons *map[int64]*image.RGBA, notes map[int64]string) {
	if heroes == 0 || heroes == ui.EveryHero {
		return
	}
	x := s.inspector
	for _, role := range s.row().heroRoles {
		if role.Source == roleCompanion {
			continue
		}
		face, known := s.heroFace(role.ID, heroes)
		if !known {
			notes[role.ID] = x.word("editor.message.herofaceunknown")
			continue
		}
		if *icons == nil {
			*icons = map[int64]*image.RGBA{}
		}
		(*icons)[role.ID], notes[role.ID] = face, x.word("editor.message.herofacecell")
	}
}

// heroFace is the one face speaker id shows every hero of heroes, through
// the speaker resolution over the mission start with a planted starting hero
// of each. There is none without an install or a mission world, for the
// player's own hero (the face the player chooses), or when two of the heroes
// see different faces.
func (s *mapInspectionEdits) heroFace(id int64, heroes ui.HeroAudience) (*image.RGBA, bool) {
	x := s.inspector
	if x == nil || x.table == nil || x.archives == nil {
		return nil, false
	}
	sp := s.missionStart()
	rec, ok := sp.records[int32(id)]
	if sp.world == nil || !ok || rec.Tokens.Has(data.NPCTokenMe) {
		return nil, false
	}
	var face *image.RGBA
	for h, k := range herokind.AudienceOrder {
		if heroes&(1<<h) == 0 {
			continue
		}
		key := heroFaceKey{id, h}
		pic, tried := sp.heroFaces[key]
		if !tried {
			r := s.speakerResolver(sp)
			r.cast = newSpeakerCast(plantedHero(k), &speakerWorld{actors: sp.cast.actors, alive: sp.cast.alive, worn: sp.cast.worn, units: sp.cast.units, picture: sp.cast.picture, named: r.cast.named})
			if f, window, ok := r.SpeakerFace(int(id)); ok {
				pic = ui.SpeakerPortrait(f, window)
			}
			sp.heroFaces[key] = pic
		}
		if pic == nil || face != nil && (face.Rect != pic.Rect || !bytes.Equal(face.Pix, pic.Pix)) {
			return nil, false
		}
		face = pic
	}
	return face, face != nil
}

func (s *mapInspectionEdits) SetMessage(page uint32, body string, speaker int64) (_ *ui.InspectionDocument, said error) {
	s.clearReferenceNote()
	defer s.worded(&said)
	fields := s.MessageFields(page)
	if len(fields) == 0 {
		return nil, errors.New(s.inspector.word("editor.message.unavailable"))
	}
	if fields[0].TextValue == body && fields[1].Value == speaker {
		return nil, nil
	}
	raw, _ := s.messagePage(page)
	d := decodeMessageMarkup(raw)
	parts := s.MessageParts(page)
	if open, _, _, ok := eventPartRange([]byte(raw), 1, EventAudience{}); ok {
		edited := false
		for i := range parts {
			if parts[i].Source >= 0 && d.Tags[parts[i].Source].Open == open {
				parts[i].Body, parts[i].Speaker, edited = body, speaker, true
			}
		}
		if edited {
			return s.SetMessageParts(page, parts)
		}
	}
	return s.SetMessageParts(page, []ui.InspectionMessagePart{{Source: -1, Number: 1, Body: body, Speaker: speaker}})
}

// heroAudiences are the audiences of the four starting heroes in the cells'
// order (ui.HeroAudience's bits), each as a mission on this map reads its
// dialogue for that hero: the hero's sex and class, the speaker records of
// the mission start, and the tag rules of the editor's game.
func (s *mapInspectionEdits) heroAudiences() [4]EventAudience {
	var records map[int32]data.NPCFace
	if s.model != nil {
		records = s.missionStart().records
	}
	var out [4]EventAudience
	for h, k := range herokind.AudienceOrder {
		out[h] = partyAudience(plantedHero(k), records)
		out[h].tags = s.inspector.eventTags()
	}
	return out
}

// messageCells are page d's parts as the dialog editor's cells, by part
// number in the order the numbers first appear. A number has one cell per
// hero audience the reader tells apart (ui.HeroCells): each the tag the
// reader gives those heroes, or Ends when it gives none. The number's tags
// no hero reaches follow, each Never.
func messageCells(d messageMarkupDocument, heroes [4]EventAudience) []ui.InspectionMessagePart {
	var order []int
	groups := map[int][]int{}
	for _, i := range d.pages() {
		n := d.Tags[i].Number
		if _, ok := groups[n]; !ok {
			order = append(order, n)
		}
		groups[n] = append(groups[n], i)
	}
	at := map[int]int{}
	for i, tag := range d.Tags {
		at[tag.Open] = i
	}
	cell := func(source, n int) ui.InspectionMessagePart {
		tag := d.Tags[source]
		_, body, _ := tag.text()
		speaker := int64(-1)
		if id, named := tagSpeaker(tag.Tag); named {
			speaker = int64(id)
		}
		return ui.InspectionMessagePart{Source: source, Number: n, Body: body, Tag: tag.Tag, Speaker: speaker, Other: tagOthers(tag.Tag, 0)}
	}
	var out []ui.InspectionMessagePart
	for _, n := range order {
		var got [4]int
		for h, aud := range heroes {
			got[h] = -1
			if open, _, _, ok := eventPartRange([]byte(d.Raw), n, aud); ok {
				got[h] = at[open]
			}
		}
		reached := map[int]bool{}
		fm, ff := got[herokind.FemaleMage.In(herokind.AudienceOrder)], got[herokind.FemaleFighter.In(herokind.AudienceOrder)]
		mm, mf := got[herokind.MaleMage.In(herokind.AudienceOrder)], got[herokind.MaleFighter.In(herokind.AudienceOrder)]
		for _, h := range ui.HeroCells(fm != mm || ff != mf, fm != ff || mm != mf) {
			source := got[bits.TrailingZeros8(uint8(h))]
			part := ui.InspectionMessagePart{Source: -1, Number: n, Speaker: -1, Ends: true}
			if source >= 0 {
				part, reached[source] = cell(source, n), true
				part.Other = tagOthers(part.Tag, h.Kinds())
			}
			part.Heroes = h
			out = append(out, part)
		}
		for _, i := range groups[n] {
			if !reached[i] {
				part := cell(i, n)
				part.Never = true
				out = append(out, part)
			}
		}
	}
	return out
}

// tagOthers are a tag's conditions besides its part number, speaker and hero
// literals, as the dialog editor lists them. A plain sex or class word is
// left out when it alone sorts the cell: the cell's heroes (stated) are all of
// it and the tag names no hero literal of that axis.
func tagOthers(tag string, stated herokind.Set) string {
	rest := setHeroArms(setMessageAttribute(setMessageAttribute(tag, partMark, -1), speakerTag, -1))
	female, male, mage, fighter := stated.Axes()
	bySex := !containsFold(tag, "iamfemale") && !containsFold(tag, "iammale")
	byClass := !containsFold(tag, "iammage") && !containsFold(tag, "iamfighter")
	said := map[string]bool{"female": bySex && female && !male, "male": bySex && male && !female, "mage": byClass && mage && !fighter, "fighter": byClass && fighter && !mage}
	words := strings.FieldsFunc(rest, func(r rune) bool { return r == ',' || r == ' ' })
	return strings.Join(slices.DeleteFunc(words, func(w string) bool {
		for lit, ok := range said {
			if ok && len(w) == len(lit) && containsFold(w, lit) {
				return true
			}
		}
		return false
	}), ", ")
}

func (s *mapInspectionEdits) MessageParts(page uint32) []ui.InspectionMessagePart {
	if s.prepareWorkspace() != nil {
		return nil
	}
	raw, exists := s.messagePage(page)
	if page == ui.NewMessagePage {
		return []ui.InspectionMessagePart{{Source: -1, Number: 1, Speaker: -1}}
	}
	if !exists {
		return nil
	}
	return s.messagePartsOf(raw)
}

func (s *mapInspectionEdits) messagePartsOf(raw string) []ui.InspectionMessagePart {
	d := decodeMessageMarkup(raw)
	out := messageCells(d, s.heroAudiences())
	if len(out) == 0 {
		out = append(out, ui.InspectionMessagePart{Source: -1, Number: 1, Body: d.Raw, Speaker: -1})
	}
	return out
}

// SetMessageParts writes parts to the page through the dialogue writer. When
// they are the dialog editor's cells, every write is read again for the four
// heroes, and one under which a hero would read other than its cell is
// refused with nothing written: a speaker can open or close the speaker gate
// and so move its tag to another cell's heroes.
func (s *mapInspectionEdits) SetMessageParts(page uint32, parts []ui.InspectionMessagePart) (_ *ui.InspectionDocument, said error) {
	s.clearReferenceNote()
	defer s.worded(&said)
	if s.prepareWorkspace() != nil || len(parts) == 0 {
		return nil, errors.New(s.inspector.word("editor.message.unavailable"))
	}
	raw, exists := s.messagePage(page)
	if !exists {
		return nil, errors.New(s.inspector.word("editor.message.unavailable"))
	}
	for _, part := range parts {
		fields := s.MessageFields(page, part.Source)
		valid := false
		if len(fields) == 2 {
			for _, choice := range fields[1].Choices {
				valid = valid || choice.Value == part.Speaker
			}
		}
		if !valid {
			return nil, errors.New(s.inspector.word("editor.message.badspeaker"))
		}
	}
	value, err := s.messageValue(raw, parts)
	if err != nil || value == raw {
		return nil, err
	}
	previous := s.page
	s.page = s.messagePageName(page)
	defer func() { s.page = previous }()
	return s.SetWorkspaceField("pages", "body", value)
}

func (s *mapInspectionEdits) messageValue(raw string, parts []ui.InspectionMessagePart) (string, error) {
	d := decodeMessageMarkup(raw)
	stored := s.messagePartsOf(raw)
	// A speaker added or removed changes the box every part is drawn in.
	reshaped := messageHasSpeaker(stored) != messageHasSpeaker(parts)
	type partKey struct {
		source  int
		body    string
		speaker int64
	}
	keyOf := func(p ui.InspectionMessagePart) partKey { return partKey{p.Source, p.Body, p.Speaker} }
	storedKeys := make([]partKey, len(stored))
	for i, p := range stored {
		storedKeys[i] = keyOf(p)
	}
	for i, part := range parts {
		if partUnchanged(!reshaped, storedKeys, keyOf(part)) {
			continue
		}
		if used, limit := s.MessageFit(parts, i); !part.Never && !part.Ends && used > limit && limit > 0 {
			return "", fmt.Errorf(s.inspector.word("editor.message.toolong"), part.Number, used, limit)
		}
	}
	cells := slices.ContainsFunc(parts, func(p ui.InspectionMessagePart) bool { return p.Heroes != 0 || p.Never || p.Ends })
	edits, renumber := tagEdits(d, parts)
	heroes := s.heroAudiences()
	if cells {
		edits, renumber = cellEdits(d, messageCells(d, heroes), parts)
	}
	value, err := d.write(edits, renumber)
	if err != nil || value == d.Raw {
		return value, err
	}
	if cells && !slices.Equal(cellReadings(parts), cellReadings(messageCells(decodeMessageMarkup(value), heroes))) {
		return "", errors.New(s.inspector.word("editor.message.unreached"))
	}
	return value, nil
}

// MessageFit is the lines parts[i]'s body needs in the game's message box and
// the lines that box shows in full: the box is the one the game draws for a
// dialogue, in the shape the whole message gives it (a message naming a
// speaker shows the speaker's pane and a narrower text), set in the install's
// own font. A zero limit says there is no font to measure with.
func (s *mapInspectionEdits) MessageFit(parts []ui.InspectionMessagePart, i int) (used, limit int) {
	if i < 0 || i >= len(parts) {
		return 0, 0
	}
	body := parts[i].Body
	return ui.MessageBoxFit(s.inspector.font, s.inspector.faceEncode(body), ui.MessageBox{Portrait: messageHasSpeaker(parts)})
}

// partUnchanged is the editor's rule for a message text that does not fit: a
// part left as the stored file holds it, in a box that stands, is not the
// author's change to refuse. stored lists what the file holds for the part and
// now is what the edit holds.
func partUnchanged[K comparable](boxStands bool, stored []K, now K) bool {
	return boxStands && slices.Contains(stored, now)
}

// messageHasSpeaker reports that a part of the message names a speaker, which
// gives every part of it the narrower box.
func messageHasSpeaker(parts []ui.InspectionMessagePart) bool {
	return slices.ContainsFunc(parts, func(p ui.InspectionMessagePart) bool { return p.Speaker >= 0 })
}

// tagEdits are the writer's edits for parts that are each one tag as
// written, in order; the page is renumbered unless they are its tags in
// order.
func tagEdits(d messageMarkupDocument, parts []ui.InspectionMessagePart) ([]messagePageEdit, bool) {
	indices := d.pages()
	renumber := len(indices) != len(parts)
	edits := make([]messagePageEdit, len(parts))
	for i, part := range parts {
		if i < len(indices) && indices[i] != part.Source {
			renumber = true
		}
		if part.Source >= 0 && part.Source < len(d.Tags) {
			part.Number = d.Tags[part.Source].Number
		}
		edits[i] = messagePageEdit{Source: part.Source, Number: part.Number, Body: part.Body, Speaker: part.Speaker}
	}
	return edits, renumber
}

// cellEdits are the writer's edits for the dialog editor's cells, read the
// page's cells as messageCells reads them. Cells standing as read write
// each tag in place, so an untouched page writes its own bytes. Otherwise a
// part number whose cells stand as read keeps its tags, and any other is
// written cell by cell: each cell one tag naming its heroes by the hero
// literals (heroLiterals), its never-shown tags after; the page is then
// renumbered, as any change of its parts renumbers it.
func cellEdits(d messageMarkupDocument, read, cells []ui.InspectionMessagePart) ([]messagePageEdit, bool) {
	if sameCells(read, cells) {
		texts := map[int]ui.InspectionMessagePart{}
		for _, c := range cells {
			if _, ok := texts[c.Source]; !ok && c.Source >= 0 {
				texts[c.Source] = c
			}
		}
		var edits []messagePageEdit
		for _, i := range d.pages() {
			edits = append(edits, messagePageEdit{Source: i, Number: d.Tags[i].Number, Body: texts[i].Body, Speaker: texts[i].Speaker})
		}
		return edits, false
	}
	byNumber := map[int][]ui.InspectionMessagePart{}
	for _, c := range read {
		byNumber[c.Number] = append(byNumber[c.Number], c)
	}
	var edits []messagePageEdit
	used := map[int]bool{}
	// A tag a second cell takes is copied: a new tag after the same line
	// break, its text the cell's.
	emit := func(c ui.InspectionMessagePart, tag string) {
		e := messagePageEdit{Source: c.Source, Number: c.Number, Body: c.Body, Speaker: c.Speaker, Tag: tag}
		if c.Source >= 0 && used[c.Source] {
			e.Source = -1
			e.Separator, _, _ = d.Tags[c.Source].text()
			if e.Tag == "" {
				e.Tag = d.Tags[c.Source].Tag
			}
		}
		if c.Source >= 0 {
			used[c.Source] = true
		}
		edits = append(edits, e)
	}
	for _, group := range cellGroups(cells) {
		if sameCells(byNumber[group[0].Number], group) {
			sources := map[int]bool{}
			var kept []ui.InspectionMessagePart
			for _, c := range group {
				if !sources[c.Source] {
					sources[c.Source] = true
					kept = append(kept, c)
				}
			}
			slices.SortStableFunc(kept, func(a, b ui.InspectionMessagePart) int { return a.Source - b.Source })
			for _, c := range kept {
				if c.Source >= 0 {
					emit(c, "")
				}
			}
			continue
		}
		var heroes []ui.HeroAudience
		for _, c := range group {
			if !c.Never {
				heroes = append(heroes, c.Heroes)
			}
		}
		sex, class := ui.HeroSplit(heroes)
		for _, c := range group {
			if c.Never || c.Ends && c.Body == "" {
				continue
			}
			tag := partMark + "1"
			if c.Source >= 0 {
				tag = d.Tags[c.Source].Tag
			}
			emit(c, setHeroArms(tag, heroLiterals(c.Heroes, sex, class)...))
		}
		for _, c := range group {
			if c.Never {
				emit(c, "")
			}
		}
	}
	return edits, true
}

// sameCells reports that cells stand as read: the same tags for the same
// heroes in the same order, no text where a dialogue ends, and one text and
// speaker for each tag however many cells hold it.
func sameCells(read, cells []ui.InspectionMessagePart) bool {
	if len(read) != len(cells) {
		return false
	}
	texts := map[int]ui.InspectionMessagePart{}
	for i, c := range cells {
		r := read[i]
		if c.Source != r.Source || c.Number != r.Number || c.Heroes != r.Heroes || c.Never != r.Never || c.Ends != r.Ends || c.Ends && c.Body != "" {
			return false
		}
		if t, ok := texts[c.Source]; ok && c.Source >= 0 && (t.Body != c.Body || t.Speaker != c.Speaker) {
			return false
		}
		texts[c.Source] = c
	}
	return true
}

// cellGroups are cells cut into runs of one part number.
func cellGroups(cells []ui.InspectionMessagePart) [][]ui.InspectionMessagePart {
	var out [][]ui.InspectionMessagePart
	for i, c := range cells {
		if i == 0 || cells[i-1].Number != c.Number {
			out = append(out, nil)
		}
		out[len(out)-1] = append(out[len(out)-1], c)
	}
	return out
}

// heroLiterals are the hero literals naming the heroes of a cell of a part
// told apart by sex, by class, or both: its sex's literal when by sex, its
// class's when by class. A cell of every hero names none.
func heroLiterals(h ui.HeroAudience, sex, class bool) []string {
	if h == 0 {
		h = ui.EveryHero
	}
	women, men, mages, fighters := h.Kinds().Axes()
	// eventArms opens with iamfemale, iammale, iammage and iamfighter.
	var lits []string
	if sex && women != men {
		lit := eventArms[1].lit
		if women {
			lit = eventArms[0].lit
		}
		lits = append(lits, lit)
	}
	if class && mages != fighters {
		lit := eventArms[3].lit
		if mages {
			lit = eventArms[2].lit
		}
		lits = append(lits, lit)
	}
	return lits
}

// heroReading is what one part gives one hero: its text and speaker, or
// nothing.
type heroReading struct {
	shown   bool
	body    string
	speaker int64
}

// cellReadings are what each part of cells gives each of the four heroes,
// part by part in order; a part that gives no hero anything is left out, as
// it writes no tag.
func cellReadings(cells []ui.InspectionMessagePart) [][4]heroReading {
	var out [][4]heroReading
	for _, group := range cellGroups(cells) {
		var r [4]heroReading
		shown := false
		for h := range r {
			for _, c := range group {
				held := c.Heroes
				if held == 0 {
					held = ui.EveryHero
				}
				if c.Never || held&(1<<h) == 0 {
					continue
				}
				if !c.Ends || c.Body != "" {
					r[h], shown = heroReading{true, strings.Trim(c.Body, "\r\n"), c.Speaker}, true
				}
				break
			}
		}
		if shown {
			out = append(out, r)
		}
	}
	return out
}

// newMessagePage is the text of a new message page: part 1, empty.
const newMessagePage = "<part=1>\n"

// CreateMessage creates a one-page message through the dialogue writer.
func (s *mapInspectionEdits) CreateMessage(owner ui.InspectionMessageOwner, body string, speaker int64) (_ *ui.InspectionDocument, _ uint32, said error) {
	defer s.worded(&said)
	return s.CreateMessageParts(owner, []ui.InspectionMessagePart{{Source: -1, Number: 1, Body: body, Speaker: speaker}})
}

func (s *mapInspectionEdits) CreateMessageParts(owner ui.InspectionMessageOwner, parts []ui.InspectionMessagePart) (_ *ui.InspectionDocument, _ uint32, said error) {
	defer s.referenceEdit(&said)()
	defer s.worded(&said)
	if err := s.prepareWorkspace(); err != nil {
		return nil, 0, err
	}
	return s.pointMessageParts(owner, 0, true, parts)
}

// PointMessageParts makes owner name the existing page and writes its
// parts, as one history entry.
func (s *mapInspectionEdits) PointMessageParts(owner ui.InspectionMessageOwner, page uint32, parts []ui.InspectionMessagePart) (_ *ui.InspectionDocument, said error) {
	s.clearReferenceNote()
	defer s.worded(&said)
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	d, _, err := s.pointMessageParts(owner, page, false, parts)
	return d, err
}

// pointMessageParts makes owner name page n, a new page when fresh, and
// writes its parts; both are one history entry. It returns the page's number.
func (s *mapInspectionEdits) pointMessageParts(owner ui.InspectionMessageOwner, n uint32, fresh bool, parts []ui.InspectionMessagePart) (*ui.InspectionDocument, uint32, error) {
	saved := *s
	saved.undoWorkspace = slices.Clone(s.undoWorkspace)
	before := s.undoMark()
	d, n, err := s.pointMessage(owner, n, fresh)
	if err != nil {
		return nil, 0, err
	}
	text, err := s.SetMessageParts(n, parts)
	if err != nil {
		*s = saved
		return nil, 0, err
	}
	if text != nil {
		d = text
	}
	s.joinUndo(before, before+1)
	return d, n, nil
}

func (s *mapInspectionEdits) NewMessage(owner ui.InspectionMessageOwner) (_ *ui.InspectionDocument, said error) {
	defer s.referenceEdit(&said)()
	defer s.worded(&said)
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	d, _, err := s.pointMessage(owner, 0, true)
	return d, err
}

// pointMessage makes owner name a page and returns its number: a new empty
// page when fresh, else page n, which the map has.
func (s *mapInspectionEdits) pointMessage(owner ui.InspectionMessageOwner, n uint32, fresh bool) (_ *ui.InspectionDocument, _ uint32, err error) {
	w := cloneWorkspace(s.workspace)
	st := s.row().messages
	if fresh {
		if n, err = s.addMessageChecked(w, st.fresh, true, owner); err != nil {
			return nil, 0, err
		}
	} else if _, exists := s.inspector.pageText(w, fmt.Sprintf(st.message, n)); !exists {
		return nil, 0, errors.New(s.inspector.word("editor.message.unavailable"))
	}
	d, err := s.pointedMessage(owner, n, w)
	return d, n, err
}

// pointedMessage makes owner name page n of workspace w through change.
func (s *mapInspectionEdits) pointedMessage(owner ui.InspectionMessageOwner, n uint32, w *editorWorkspaceState) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	return s.change(func(next *mapedit.Editor) (bool, error) {
		s.stage.next = w
		mark := next.Mark()
		kind, index, key := owner.Kind, owner.Index, owner.Key
		if kind == ui.KindMessage {
			if _, err := addScriptRecord(next, mapedit.KindAction); err != nil {
				return false, err
			}
			kind, index, key = ui.KindAction, next.Count(mapedit.KindAction)-1, "value0"
		}
		k, err := editKind(kind)
		if err != nil {
			return false, err
		}
		view, err := next.Map()
		if err != nil {
			return false, err
		}
		sc, err := view.Script()
		if err != nil {
			return false, err
		}
		if owner.Trigger != nil {
			plan := *owner.Trigger
			if kind != ui.KindTrigger || plan.Index != index || owner.Action < 0 || owner.Action >= len(plan.Actions) {
				return false, wordErr("editor.message.unavailable")
			}
			plan.Actions = slices.Clone(plan.Actions)
			node := plan.Actions[owner.Action]
			if node.Keep {
				i := nodeIndex(sc.Actions, node.ID)
				if i < 0 {
					return false, wordErr("editor.message.unavailable")
				}
				node.Opcode, node.Types, node.Values = sc.Actions[i].Opcode, sc.Actions[i].Type, sc.Actions[i].Value
			}
			if scriptKindIn(s.model.Profile(), false, node.Opcode, node.Types, 0) != ui.ScriptMessageParameter {
				return false, wordErr("editor.message.unavailable")
			}
			node.Keep, node.Values[0] = false, n
			plan.Actions[owner.Action] = node
			if err := writeWizardTrigger(next, s.numbers(), plan); err != nil {
				return false, err
			}
		} else if k != mapedit.KindAction || index < 0 || index >= len(sc.Actions) || key != "value0" || scriptKindIn(s.model.Profile(), false, sc.Actions[index].Opcode, sc.Actions[index].Type, 0) != ui.ScriptMessageParameter {
			return false, wordErr("editor.message.unavailable")
		} else if _, err := s.setFieldOn(next, kind, k, index, key, int64(n)); err != nil {
			return false, err
		}
		changed := next.Mark() != mark
		next.Squash(mark)
		return changed, nil
	})
}
