package game

import (
	"fmt"
	"slices"

	"againrom/pkg/audio"
	"againrom/pkg/random"
)

// startTownResponse plays the recordings of an item or skill choice in order.
func (t *townScreen) startTownResponse(names []string) {
	if t == nil || t.sess == nil {
		return
	}
	room := townRoomNames[t.roomName()]
	if room != roomShop && room != roomSchool {
		return
	}
	t.resetTownSpeech()
	t.speech.room, t.speech.pending = room, names
	t.advanceTownResponse()
}

func (t *townScreen) advanceTownResponse() {
	if t.speech.voice != nil {
		if t.speech.voice.Playing() {
			return
		}
		audio.DestroyVoice(t.speech.voice)
		t.speech.voice = nil
	}
	for len(t.speech.pending) > 0 {
		name := t.speech.pending[0]
		t.speech.pending = t.speech.pending[1:]
		if t.startTownVoice(name) {
			return
		}
	}
}

// schoolLatchCount is the size of the teacher speech latch table: the index
// class + 6*slot + 2*tier reaches 30 for the last mage tier (TOWN-502).
const schoolLatchCount = 31

// schoolSpeechTier is the tier of a skill level: 0 up to 20, 1 up to 50,
// otherwise 2. The speech key carries the tier plus one (TOWN-502).
func schoolSpeechTier(level int32) int {
	switch {
	case level <= 20:
		return 0
	case level <= 50:
		return 1
	}
	return 2
}

// schoolLatchIndex is the latch dword a training step reads: class is 0 for a
// fighter and 2 for a mage, slot is the 0-based skill slot and tier the speech
// tier. A mage's tier t and a fighter's tier t+1 of one slot share a dword
// (TOWN-502, Medium).
func schoolLatchIndex(mage bool, slot0, tier int) int {
	class := 0
	if mage {
		class = 2
	}
	return class + 6*slot0 + 2*tier
}

// speakSchoolTraining is the mouse-up handler's request after a paid training
// step (TOWN-502): the teacher speech of the trained skill's tier, once per
// latch, then the teaching sound. level is the skill before the step, which
// the original's handler still reads (TOWN-702). Selecting a skill requests
// no speech.
func (t *townScreen) speakSchoolTraining(slot int, level int32) {
	if t == nil || t.sess == nil {
		return
	}
	party, member := t.shopParty(), t.shopMemberIndex()
	if member < 0 || member >= len(party) || slot < 1 || slot > 5 {
		return
	}
	m := party[member]
	tier := schoolSpeechTier(level)
	if latch := schoolLatchIndex(m.Mage, slot-1, tier); !t.schoolSpent[latch] {
		t.schoolSpent[latch] = true
		npc := 33
		if m.Mage {
			npc = 34
		}
		t.startTownResponse([]string{fmt.Sprintf("speech/training/npc%ds%dl%d.wav", npc, slot, tier+1)})
	}
	t.raiseRoomEvent(roomSchool, roomEventTeach)
}

// shopItemSpeechPercent bounds the tray draw (SHOP-109).
const shopItemSpeechPercent = 30

type shopSpeechRules struct {
	dir        string
	effects    [][2]uint8
	bookTag    uint8
	kindMask   int
	numberMask int
	rawScaled  bool
	// skipBusy leaves a recording that still plays and asks for none
	// (VIDEO-SFX-099).
	skipBusy     bool
	tableRelease bool
}

var firstShopSpeech = shopSpeechRules{
	dir: "shop", effects: [][2]uint8{{2, 11}, {27, 31}, {33, 37}},
	bookTag: 42, kindMask: 15, numberMask: 31, skipBusy: true,
}

var secondShopSpeech = shopSpeechRules{
	dir: "shop", effects: [][2]uint8{{2, 11}, {21, 25}, {27, 31}, {33, 37}},
	bookTag: 42, kindMask: 15, numberMask: 31, rawScaled: true, tableRelease: true,
}

// shopItemResponse requests one table item's recording: the first name its code
// and effects give, silent when the install lacks it (SHOP-109, ITEM-SOUND-183,
// ITEM-SOUND-184, R2-ENGINE-862). A thing of the customer's own takes the draw
// and stays silent.
func (t *townScreen) shopItemResponse(item ShopItem, mine bool) {
	if t.draws == nil {
		return
	}
	rules := t.row.speech
	if rules.effects == nil {
		rules = firstShopSpeech
	}
	if d := t.townDescription(); d != nil {
		if room := d.Room("shop"); room != nil && room.Shop != nil && room.Shop.SpeechDir != "" {
			rules.dir = room.Shop.SpeechDir
		}
	}
	draw := func(n int) int {
		if rules.rawScaled {
			return sceneRawFrom(t.draws, "idle") * n / random.RandMax % n
		}
		return t.sceneDraw("idle", n)
	}
	if draw(100) >= shopItemSpeechPercent || mine {
		return
	}
	if rules.skipBusy && t.speech.voice != nil && t.speech.voice.Playing() {
		return
	}
	t.startTownResponse([]string{shopItemSpeech(item, rules, draw)})
}

// shopItemSpeech names the one recording of an item, whether or not the install
// has it: its first described effect's, else its spell's, else one drawn part
// of its class and row.
func shopItemSpeech(item ShopItem, names shopSpeechRules, draw func(int) int) string {
	spell := 0
	for _, effect := range item.Effects {
		if slices.ContainsFunc(names.effects, func(span [2]uint8) bool { return effect.Kind >= span[0] && effect.Kind <= span[1] }) {
			return fmt.Sprintf("speech/%s/effects/%02d.wav", names.dir, effect.Kind)
		}
		if effect.Kind == names.bookTag {
			spell = int(uint8(effect.Operand)) // the high word is a duration
		}
	}
	if spell != 0 {
		return fmt.Sprintf("speech/%s/books/%02d.wav", names.dir, spell)
	}
	kind, number := int(item.Code.Class())&names.kindMask, int(item.Code.D())&names.numberMask
	return fmt.Sprintf("speech/%s/s%02di%02dp%d.wav", names.dir, kind, number, draw(3)%3+1)
}
