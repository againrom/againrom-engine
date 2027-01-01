package game

import (
	"fmt"
	"os"
	"strings"

	"againrom/pkg/audio"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/text"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// chapterPane is the pane spec of the first game's room named room. A room
// with no pane record takes the same room's pane in the shipped description.
func (t *townScreen) chapterPane(room string) *town.PaneSpec {
	for _, d := range []*town.Description{t.townDescription(), t.defaults} {
		if d == nil {
			continue
		}
		if r := d.Room(room); r != nil && r.Pane != nil {
			return r.Pane
		}
	}
	return nil
}

func (t *townScreen) stepTownMember(step int) ui.TownAction {
	return t.shopStepMember(step)
}

type tavernCandidateKind uint8

const (
	tavernCandidateNone tavernCandidateKind = iota
	tavernCandidateOffer
	tavernCandidateMercenary
)

// tavernCandidateKey survives list compaction: mission offers use their
// chapter-local offer index and mercenaries
// use their researched type id.
type tavernCandidateKey struct {
	kind tavernCandidateKind
	id   int
}

type tavernCandidate struct {
	seat  innSeat
	key   tavernCandidateKey
	cell  ui.TownSurfaceCell
	offer TownOffer
	merc  TavernOffer
}

// tavernCandidates puts mercenary cells before visible talk-only cells.
// Talkers keep the order of the live offer arrays.
func (t *townScreen) tavernCandidates() []tavernCandidate {
	mercenaries := map[int]TavernOffer{}
	for _, o := range t.tavernMercenaries() {
		mercenaries[o.Type] = o
	}
	seats, _ := t.innPageSeats()
	out := make([]tavernCandidate, 0, len(seats))
	art := t.tavernArt()
	for _, seat := range seats {
		if seat.hire() {
			o := mercenaries[seat.word.npc]
			cell := ui.TownSurfaceCell{Detail: fmt.Sprintf("%d/%d", o.Count, o.Capacity), Price: seatPrice(o.Price), Semantic: fmt.Sprintf("Mercenary %d", o.Type), Enabled: o.Affordable, Hired: o.Hired, Portrait: true}
			if art != nil {
				fig := t.hireFigure(o.Type)
				if sheet := fig.Sheet; sheet > 0 && sheet < len(art.Units) {
					cell.Picture, cell.Frames = art.Units[sheet], art.UnitFrames[sheet]
				} else if frames := tavernTalkFrames(art, figureObject(fig)); len(frames) > 0 {
					cell.Picture, cell.Frames = frames[0], frames
				}
			}
			out = append(out, tavernCandidate{key: tavernCandidateKey{kind: tavernCandidateMercenary, id: o.Type}, cell: cell, merc: o, seat: seat})
		} else {
			o := seat.offer()
			cell := ui.TownSurfaceCell{Label: fmt.Sprintf("NPC %d", o.NPC), Semantic: fmt.Sprintf("NPC %d", o.NPC), Enabled: true, Portrait: true, TalkOnly: true}
			if frames := tavernTalkFrames(art, t.tavernTalkObject(t.sess.Town.tavernTalker(o.NPC, o.Mission))); len(frames) > 0 {
				cell.Picture, cell.Frames = frames[0], frames
			}
			out = append(out, tavernCandidate{key: tavernCandidateKey{kind: tavernCandidateOffer, id: o.Index}, offer: o, cell: cell, seat: seat})
		}
	}
	return out
}

// hireFigure is the sheet of the seat of hire typ: his number's for a hire of
// the game, that of his body for one a mod brings.
func (t *townScreen) hireFigure(typ int) mod.TavernFigure {
	if !mapload.OwnHire(typ) {
		return mod.TavernFigure{Sheet: typ}
	}
	if r, ok := t.sess.Town.hires().row(typ); ok && r.own != nil && r.own.body != nil {
		return r.own.body.figure
	}
	return mod.TavernFigure{Sheet: firstSheet}
}

// activateTavernSelection is the inn view's activation store (TOWN-468):
// position 0 when the roster has a mercenary cell, else no selection, which
// leaves every cell unpainted until a click stores one.
func (t *townScreen) activateTavernSelection(candidates []tavernCandidate) {
	t.tavernSelection = tavernCandidateKey{}
	if len(candidates) > 0 && candidates[0].key.kind == tavernCandidateMercenary {
		t.tavernSelection = candidates[0].key
	}
}

func (t *townScreen) clearTavernDetail() {
	t.tavernDetailType, t.tavernDetail = 0, ui.TownCharacterView{}
	t.tavernDetailMask, t.tavernDetailInfo, t.tavernDetailPixels = nil, [sim.EquipSlots][]string{}, nil
	t.tavernDetailText = nil
}

func (t *townScreen) selectedTavernCandidate() (tavernCandidate, bool) {
	_, selected, ok := t.tavernSnapshot(t.tavernCandidates())
	return selected, ok
}

func (t *townScreen) tavernSnapshot(candidates []tavernCandidate) ([]ui.TownSurfaceCell, tavernCandidate, bool) {
	out := make([]ui.TownSurfaceCell, len(candidates))
	if t.tavernSelection.kind == tavernCandidateNone {
		// The original holds -1 only while the roster has no mercenary cell.
		t.activateTavernSelection(candidates)
	}
	found := t.tavernSelection.kind == tavernCandidateNone
	var selected tavernCandidate
	for i := range candidates {
		out[i] = candidates[i].cell
		out[i].Key = fmt.Sprintf("%d:%d", candidates[i].key.kind, candidates[i].key.id)
		if candidates[i].key == t.tavernSelection {
			out[i].Selected = true
			selected = candidates[i]
			found = true
		}
	}
	if !found {
		t.clearTavernDetail()
		if t.tavernSelection.kind == tavernCandidateOffer {
			return out, selected, false
		}
		t.activateTavernSelection(candidates)
		if len(out) > 0 && t.tavernSelection.kind != tavernCandidateNone {
			out[0].Selected, selected, found = true, candidates[0], true
		}
	}
	return out, selected, found && t.tavernSelection.kind != tavernCandidateNone
}

func (t *townScreen) tavernSurfaceCells() []ui.TownSurfaceCell {
	cells, _, _ := t.tavernSnapshot(t.tavernCandidates())
	return cells
}

// tavernCandidateDetail builds one real generated candidate through the same
// subject, equipment, doll compositor and item-popup producers used by the
// character pane and inventory. It has no mutation handle back to the member.
func (t *townScreen) tavernCandidateDetail(typ int) (ui.TownCharacterView, *ui.SlotMask, [sim.EquipSlots][]string, bool) {
	if t.tavernDetailType == typ && t.tavernDetail.HasSubject {
		return t.tavernDetail, t.tavernDetailMask, t.tavernDetailInfo, true
	}
	var info [sim.EquipSlots][]string
	m, ok := t.seatMember(typ)
	if !ok {
		return ui.TownCharacterView{}, nil, info, false
	}
	p := t.buildRoomPatron(m, typ, roomPersonProfiles["stock"], nil)
	v := t.roomPersonCard(p.subject, p.figure, true)
	v.Goods = p.goods
	t.tavernDetailType, t.tavernDetail, t.tavernDetailMask, t.tavernDetailInfo = typ, v, p.mask, p.info
	t.tavernDetailText = text.RecordStream(func() {
		t.tavernDetailPixels = t.renderTavernPerson(v)
	})
	return v, p.mask, p.info, true
}

func (t *townScreen) schoolSurfaceCells() []ui.TownSurfaceCell {
	fighter, mage := data.SkillNames(false), data.SkillNames(true)
	out := make([]ui.TownSurfaceCell, 0, 10)
	party := t.shopParty()
	i := t.shopMemberIndex()
	var member *mapload.PartyMember
	if i >= 0 && i < len(party) {
		member = &party[i]
	}
	for class := 0; class < 2; class++ {
		names := fighter
		if class == 1 {
			names = mage
		}
		for slot, name := range names {
			level := int32(0)
			enabled := member != nil && member.Mage == (class == 1) && t.schoolPanelClass() == class
			if member != nil {
				level = member.Hero.Skill[slot+1]
			}
			price := schoolPrice(level)
			if member != nil {
				price = memberSchoolPrice(*member, slot+1)
			}
			out = append(out, ui.TownSurfaceCell{Label: name,
				Detail: fmt.Sprintf("level %d / %d", level, price), Enabled: enabled})
		}
	}
	if t.schoolCell < schoolNoSelection || t.schoolCell >= len(out) {
		t.schoolCell = schoolNoSelection
	}
	if t.schoolCell >= 0 {
		out[t.schoolCell].Selected = true
	}
	return out
}

// schoolNoSelection is townScreen.schoolCell's value for "no skill is pending".
// It is the -1 TOWN-138 reads the original writing into the school view's own
// selected-slot field (TOWN-GENERAL-107) when the party picker steps.
const schoolNoSelection = -1

// clearSchoolSelection discards the pending skill and, with it, the price the
// Train button quotes: selectedSchoolSlot answers false for a cleared cell, so
// the button reports 0 until a skill is clicked again.
//
// It is gated on the school room: shopStepMember serves three rooms here, and
// TOWN-138 reads the school's own step routine alone.
func (t *townScreen) clearSchoolSelection() {
	if t.room == roomSchool {
		t.schoolCell = schoolNoSelection
		t.resetTownSpeech()
	}
}

func (t *townScreen) selectedSchoolSlot() (int, int, bool) {
	party := t.shopParty()
	i := t.shopMemberIndex()
	if i < 0 || i >= len(party) || t.schoolCell < 0 || t.schoolCell >= 10 {
		return 0, 0, false
	}
	wantMage := t.schoolCell >= 5
	if party[i].Mage != wantMage || t.schoolPanelClass() != t.schoolCell/5 {
		return 0, 0, false
	}
	slot := t.schoolCell%5 + 1
	price := memberSchoolPrice(party[i], slot)
	return slot, price, price > 0
}

// The tavern's buttons after button 0, which is the tavern room's Sleep
// control row.
const (
	tavernButtonHire = iota + 1
	tavernButtonTalk
	tavernButtonExit
)

// TownSurface resolves one full tavern or school frame.
func (t *townScreen) TownSurface() ui.TownSurfaceView {
	school := t.room == roomSchool || t.room == roomTalk && t.dialogueBuilding == TownSchool
	pane := t.chapterPane("tavern")
	if school {
		pane = t.chapterPane("school")
	}
	v := ui.TownSurfaceView{Pane: true, Font: t.in.Font.Value(), CardFont: t.in.tipFont(), HiredLabel: t.in.Words.TavernHired, HoverCell: -1, SchoolClass: -1}
	v.Hero, v.HeroSlotMask, v.HeroSlotInfo = t.heroPane(pane)
	v.ButtonStyle = t.in.roomButtonStyle(t.townDescription())
	if school {
		v.Kind, v.Title, v.Cells = ui.TownSurfaceSchool, "", t.schoolSurfaceCells()
		v.SchoolArt = t.schoolArt()
		v.Scene = t.roomView("school")
		v.SchoolClass = t.schoolPanelClass()
		v.SchoolColumnFrame, v.SchoolColumnSet = t.schoolColumnShown()
		if shine := t.schoolShine(); shine.Stamped {
			v.SchoolIdleShine, v.SchoolIdleSlot = true, shine.Slot(v.SchoolClass)
		}
		_, price, ok := t.selectedSchoolSlot()
		// Two buttons, not three: the school's shipped area picture bakes two
		// wells and this build no longer draws a Talk box over them (1017;
		// owner ruling quoted in docs/story/1001_1100/1017-button-frames/spec.md - a mission
		// offer fires once on entering the room instead).
		// Train stays pressable with a short purse or no skill: the button
		// paint reads no sign, purse or price, and the release refuses
		// silently (TOWN-563).
		v.Buttons = []ui.TownSurfaceButton{
			{Label: t.in.Words.SchoolTrain, Value: ui.GroupDigits(int64(price)), Enabled: true},
			{Label: t.in.Words.SchoolExit, Value: ui.GroupDigits(int64(schoolPurseShown(t.sess.Town.Gold(), price, ok))), Enabled: true},
		}
		v.Page = buildRoomPage(ROM1TownDescription().Room("school"), nil, 0, 0, roomPageContents{surface: &v})
		v.Tip = t.roomTipView("school")
		return v
	}
	candidates := t.tavernCandidates()
	v.Kind, v.Title = ui.TownSurfaceTavern, "TAVERN"
	cells, selected, hasSelection := t.tavernSnapshot(candidates)
	for i := range cells {
		if t.composed != nil {
			cells[i].Frame = t.seatFrame(i)
		}
		if cells[i].Selected {
			v.AnimationFrame = cells[i].Frame
		}
	}
	v.Cells = cells
	v.TavernArt = t.tavernArt()
	v.Scene = t.roomView("tavern")
	o, merc := selected.merc, hasSelection && selected.key.kind == tavernCandidateMercenary
	value := ""
	if merc {
		// TOWN-469: the tavern button panel numbers are grouped.
		value = ui.GroupDigits(int64(o.Price))
	}
	if giver := t.dialogue.giver; t.room == roomTalk && giver != 0 {
		// A mission report shows its giver as a talk cell's speaker.
		t.renderTavernTalkDetail(&v, giver)
	} else if merc {
		if candidate, mask, info, ok := t.tavernCandidateDetail(o.Type); ok {
			v.Candidate, v.CandidateSlotMask, v.CandidateSlotInfo = candidate, mask, info
			v.CandidatePixels, v.CandidateText = t.tavernDetailPixels, t.tavernDetailText
		}
	} else if hasSelection && selected.key.kind == tavernCandidateOffer {
		t.renderTavernTalkDetail(&v, t.sess.Town.tavernTalker(selected.offer.NPC, selected.offer.Mission))
	}
	v.RosterUnpainted = !hasSelection && (len(candidates) == 0 || candidates[0].key.kind != tavernCandidateMercenary)
	hires := 0
	for hires < len(candidates) && candidates[hires].key.kind == tavernCandidateMercenary {
		hires++
	}
	// TOWN-391/392: no selected squad has no hire caption or price; an
	// active squad selects the install's hire/fire word, not the constructor
	// caption. The owner-added Sleep control is intentionally separate.
	var seat *innSeat
	if hasSelection {
		seat = &selected.seat
	}
	enabled := innButtons(t.innProfile(), t.sess.Town, seat, t.sess.Shop != nil && t.in.Table != nil)
	for _, b := range t.tavernButtons() {
		button := ui.TownSurfaceButton{Label: t.in.roomButtonCaption(b, merc, merc && o.Hired)}
		if verb, ok := innButtonVerb(b.Name); ok {
			button.Enabled = enabled[verb]
			if verb == innTalk && button.Enabled {
				v.EnabledTalk = ui.TownSurfaceControl{Kind: ui.TownSurfaceControlButton, Index: len(v.Buttons)}
			}
		}
		switch b.Value {
		case town.ValuePrice:
			button.Value = value
		case town.ValueGold:
			button.Value = ui.GroupDigits(int64(t.sess.Town.Gold()))
		}
		v.Buttons = append(v.Buttons, button)
	}
	t.setTavernPage(&v, len(cells), hires)
	v.Tip = t.roomTipView("tavern")
	return v
}

// TownSurfacePress requests the school's skill member on a left press in an
// enabled skill column, unless that member's instance plays. The member is
// the generator description's for the column's skill slot and class, fighter
// cells 0..4 and mage cells 5..9 (VIDEO-SFX-059). The press changes no state.
//
// A press on a tavern roster cell that holds an occupant requests the
// roster's sound, and a press on the leave button of the tavern or the school
// requests the leave sound (TAVERN-027, TAVERN-028, TOWN-551).
func (t *townScreen) TownSurfacePress(c ui.TownSurfaceControl) {
	switch {
	case t.room == roomTavern && c.Kind == ui.TownSurfaceControlCell:
		if c.Index >= 0 && c.Index < len(t.tavernCandidates()) {
			t.raiseRoomEvent(roomTavern, roomEventCellPress)
		}
		return
	case t.room == roomTavern && c.Kind == ui.TownSurfaceControlButton && t.tavernButtonIs(c.Index, innExit),
		t.room == roomSchool && c.Kind == ui.TownSurfaceControlButton && c.Index == 1:
		t.raiseRoomEvent(t.room, roomEventLeave)
		return
	}
	if t.room != roomSchool || c.Kind != ui.TownSurfaceControlCell || c.Index < 0 || c.Index >= 10 || t.schoolTrainingBusy() {
		return
	}
	if cells := t.TownSurface().Cells; c.Index >= len(cells) || !cells[c.Index].Enabled {
		return
	}
	t.schoolSounds.RequestFor("school-skill", t.roomSoundPlayer(audio.EffectsChannel), t.in.SoundBank, t.in.generator().SkillSound(c.Index/5, c.Index%5))
}

// TownSurfaceClick is the shared shell's one mutation door.
func (t *townScreen) TownSurfaceClick(c ui.TownSurfaceControl, double bool) ui.TownAction {
	// A class change closes the class panel alone (TOWN-738).
	if t.room == roomSchool && c.Kind == ui.TownSurfaceControlCell && t.schoolTrainingBusy() {
		return ui.TownAction{}
	}
	switch c.Kind {
	case ui.TownSurfaceControlBook:
		return ui.TownAction{}
	case ui.TownSurfaceControlBookPage:
		return ui.TownAction{}
	case ui.TownSurfaceControlPrevious:
		return t.stepTownMember(-1)
	case ui.TownSurfaceControlNext:
		return t.stepTownMember(+1)
	case ui.TownSurfaceControlMode:
		if len(t.shopParty()) == 0 {
			return ui.TownAction{}
		}
		t.townStats = !t.townStats
		return ui.TownAction{}
	case ui.TownSurfaceControlCell:
		if t.room == roomSchool {
			cells := t.TownSurface().Cells
			if c.Index < 0 || c.Index >= len(cells) || !cells[c.Index].Enabled {
				return ui.TownAction{}
			}
			// A press toggles the hit row (TOWN-564).
			if t.schoolCell == c.Index {
				t.schoolCell = schoolNoSelection
			} else {
				t.schoolCell = c.Index
			}
		} else {
			candidates := t.tavernCandidates()
			if c.Index < 0 || c.Index >= len(candidates) {
				return ui.TownAction{}
			}
			if t.tavernSelection != candidates[c.Index].key {
				t.clearTavernDetail()
			}
			t.tavernSelection = candidates[c.Index].key
		}
		if double && t.room == roomTavern {
			candidate, ok := t.selectedTavernCandidate()
			if !ok {
				return ui.TownAction{}
			}
			return t.innAction(t.innProfile(), &candidate.seat, innActivate)
		}
		return ui.TownAction{}
	case ui.TownSurfaceControlButton:
		return t.townSurfaceButton(c.Index)
	}
	return ui.TownAction{}
}

// townSurfaceButton dispatches a button press by its own room's index. The
// index a button sits at is no longer shared between rooms (1017): the school
// has two buttons (Train, Exit) and the tavern four (Sleep, Hire/Fire, Talk,
// Exit), so EXIT is index 1 for the school and index 3 for the tavern. The
// school's Talk case is gone with the box it fired; openBuildingDialogue
// itself stays for the legacy row-list Choose() path.
func (t *townScreen) townSurfaceButton(i int) ui.TownAction {
	if t.room == roomSchool {
		switch i {
		case 0:
			slot, price, ok := t.selectedSchoolSlot()
			gold := t.sess.Town.Gold()
			if !ok || schoolPurseShown(gold, price, ok) < 0 {
				// TOWN-563: no request, no sound and no line.
				return ui.TownAction{}
			}
			level := t.shopParty()[t.shopMemberIndex()].Hero.Skill[slot]
			msg := t.trainHeroSkill(slot)
			if t.sess.Town.Gold() < gold {
				t.speakSchoolTraining(slot, level)
			}
			return ui.TownAction{Msg: trainingPostedLine(t.in.Words.Engine, msg), Info: true}
		case 1:
			t.Back()
		}
		return ui.TownAction{}
	}
	if t.room == roomTavern {
		verb, ok := t.tavernButtonVerb(i)
		if ok && verb == innSleep {
			return t.innAction(t.innProfile(), nil, innSleep)
		}
		candidate, found := t.selectedTavernCandidate()
		var seat *innSeat
		if found {
			seat = &candidate.seat
		}
		if ok {
			return t.innAction(t.innProfile(), seat, verb)
		}
	}
	return ui.TownAction{}
}

// trainingPostedLine keeps training and SAV fault lines; player refusals post none (TAVERN-LINES-022).
func trainingPostedLine(book words.Book, msg string) string {
	if strings.HasPrefix(msg, bookRefused) {
		fmt.Fprintln(os.Stderr, "againrom:", msg)
		return book.Text("town.train.failed")
	}
	for _, prefix := range []string{"trained ", "SAV training", "training requires", "training produced", "training price"} {
		if strings.HasPrefix(msg, prefix) {
			return msg
		}
	}
	return ""
}

// schoolPurseShown is the figure on Exit: the purse less the quoted training
// price once a skill is chosen, signed and unclamped, so a short purse shows a
// negative figure (TOWN-563); the plain purse with nothing chosen.
func schoolPurseShown(purse, price int, chosen bool) int {
	if chosen {
		return purse - price
	}
	return purse
}

// schoolPrice is the school's price for a member without a Human state.
func schoolPrice(level int32) int { return int(rules.SchoolAsks(level)) }

func (t *townScreen) trainHeroSkill(slot int) string {
	return t.withCityBookMutation(func(n *townScreen) ui.TownAction {
		return ui.TownAction{Msg: n.trainHeroSkillValues(slot)}
	}).Msg
}

func (t *townScreen) trainHeroSkillValues(slot int) string {
	if slot < 0 || slot >= data.SkillSlots {
		return "that skill slot is invalid"
	}
	party := t.shopParty()
	i := t.shopMemberIndex()
	if i < 0 || i >= len(party) {
		return "there is no hero to train"
	}
	m := &party[i]
	lesson, refusal := t.schoolLesson(slot, m, 1)
	if lesson.learn == nil {
		return refusal
	}
	if lesson.price <= 0 {
		return "cannot train that skill"
	}
	if !t.sess.Town.spend(lesson.price) {
		return fmt.Sprintf("training costs %d", lesson.price)
	}
	lesson.teach(m)
	if t.room == roomSchool {
		// TOWN-379: an admitted purchase arms the animation; a refusal
		// leaves any running animation alone.
		t.schoolPage().Event("train")
	}
	t.composeShopFaces()
	return fmt.Sprintf("trained %s to %d for %d", schoolSkillName(m.Mage, slot), m.Hero.Skill[slot], lesson.price)
}

// A lesson prepares the write before the school takes payment.
type schoolLesson struct {
	price int
	learn func()
}

func (l schoolLesson) teach(m *mapload.PartyMember) {
	value := m.KillValue()
	l.learn()
	holdKillValue(m, value)
}

// Source and retained Humans train on their base skills. Native members use the level table.
func (t *townScreen) schoolLesson(slot int, m *mapload.PartyMember, amount int32) (schoolLesson, string) {
	if lesson, refusal, ok := t.originalCityLesson(slot, m, amount); ok {
		return lesson, refusal
	}
	price := schoolPrice(m.Hero.Skill[slot])
	level := m.Hero.Skill[slot] + amount
	xp, err := rules.SchoolTrainedXP(level)
	if err != nil {
		return schoolLesson{}, "cannot train that skill"
	}
	return schoolLesson{price: price, learn: func() { setPartySkill(m, slot, level, xp, t.in.Table) }}, ""
}

// setPartySkill writes level and its experience xp into slot of member m: the
// member takes a carry of what he holds when he has none, since the carry is
// where a member's experience stands, and his load and book follow the level.
func setPartySkill(m *mapload.PartyMember, slot int, level, xp int32, table *mapload.Table) {
	if m.Carry == nil {
		carried := mapload.MemberCarriedItems(*m, table)
		worn := mapload.MintedEquipment(*m, table)
		var carriedCodes []uint16
		if len(carried) != 0 {
			carriedCodes = make([]uint16, len(carried))
		}
		for i := range carried {
			carriedCodes[i] = carried[i].Code
		}
		if len(carried) == 0 {
			carried = nil
		}
		var wornCodes [sim.EquipSlots]uint16
		for i := range sim.Worn(&worn) {
			wornCodes[i] = worn[i].Code
		}
		m.Carry = &mapload.Carry{SkillXP: m.Hero.Reward().SkillXP,
			Items: carriedCodes, ItemInstances: carried,
			Equipped: wornCodes, EquippedItems: worn}
	}
	m.Hero.Skill[slot] = level
	m.Carry.SkillXP[slot] = xp
	m.RetireOriginalHuman()
	mapload.UpdatePartyLoad(mapload.CloneParty([]mapload.PartyMember{*m})[0], m, table, true, true)
	refreshDerivedPartyBook(m, table)
}

func schoolSkillName(mage bool, slot int) string {
	names := data.SkillNames(mage)
	if slot <= 0 || slot > len(names) {
		return "skill"
	}
	return names[slot-1]
}
