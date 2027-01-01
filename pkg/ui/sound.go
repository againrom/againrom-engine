package ui

import (
	"image"
	"math"
	"slices"
	"strconv"
	"time"

	"againrom/pkg/audio"
)

type SoundBank interface {
	Sample(slot int) (audio.Sample, bool)
}

// UISoundSlot is one fixed interface selector recovered by VIDEO-SFX-016.
// These are archive slot numbers, not physical paths and not the 0xdc
// priority argument consumed by the playback terminal (VIDEO-SFX-013).
type UISoundSlot int

const (
	UISoundCampaignPanel   UISoundSlot = 1
	UISoundCommonControl   UISoundSlot = 2
	UISoundBookToggle      UISoundSlot = 7
	UISoundCommandPanel    UISoundSlot = 8
	UISoundMissionComplete UISoundSlot = 14
	UISoundQuestNotice     UISoundSlot = 15
	UISoundMissionFailed   UISoundSlot = 16
	UISoundOptionsTest     UISoundSlot = 100
)

// playUISound resolves a fixed selector through the same shipped SoundBank as
// map sounds, but plays it centred: an interface event has no map cell from
// which a positional placement could lawfully be derived. Missing device,
// bank or registry entry is the existing silent degradation. It answers the
// voice the player reports, nil when it reports none.
func playUISound(p audio.Player, b SoundBank, slot UISoundSlot) audio.Voice {
	if p == nil || b == nil || slot <= 0 {
		return nil
	}
	s, ok := b.Sample(int(slot))
	if !ok {
		return nil
	}
	return interfaceVoice{source: "fixed-interface", key: uiSoundKey(slot),
		channel: audio.EffectsChannel, priority: interfacePriority}.dispatch(p, s)
}

// uiSoundKey names a registry slot among the interface voices.
func uiSoundKey(slot UISoundSlot) string { return "registry:" + strconv.Itoa(int(slot)) }

// Priorities of the interface voices: the fixed interface sounds and the
// character generator's own surface requests.
const (
	interfacePriority = 220
	surfacePriority   = 128
)

// interfaceVoice is the one request every interface sound makes: centred, one
// shot, at its channel's own volume. Source, key, channel and priority are its
// data.
type interfaceVoice struct {
	source, key string
	channel     audio.Channel
	priority    uint8
}

func (v interfaceVoice) dispatch(p audio.Player, s audio.Sample) audio.Voice {
	return audio.Dispatch(p, s, audio.FixedRequest(v.source, v.key, v.channel, v.priority, false,
		audio.Placement{Left: audio.GainUnit, Right: audio.GainUnit}))
}

// The hurt events a strike, a wound, a bleed and a fall emit (ANIM-095),
// numbered as the hurt hook's own argument. Event 0 plays Sound[1] of the
// drawn class on the effects device, whoever the entity is. Events 1 to 3 play
// on the speech device: a bank-voiced entity plays its HurtLeaves[k] from its Voice
// bank, a class-voiced one Sound[k+1] of its drawn class (ANIM-094,
// ANIM-128).
const (
	hurtNone = 0
	hurtEasy = 1
	hurtHard = 2
	hurtDie  = 3
)

// HurtLeaves names a voice's recording of each hurt event, indexed by the
// event; event 0 has none.
type HurtLeaves [4]string

// FirstGameHurtLeaves are the first game's human voice bank leaves (ANIM-094).
var FirstGameHurtLeaves = HurtLeaves{hurtEasy: "easy", hurtHard: "hard", hurtDie: "die"}

// GruntThrottle is the hurt hook's gate: a wound is silent within 1500 ms of
// the drawable's last voice, and a voiced wound stores the time (ANIM-094).
const GruntThrottle = 1500 * time.Millisecond

// BleedCeiling is the lowest health of a fallen body that still bleeds: it
// loses one point every fourth full tick from -1 down to -10, and each loss
// is sent to its owner alone (ANIM-126).
const BleedCeiling = -9

// GruntFloor is the stored health at and below which a blow emits no hurt
// event (ANIM-095).
const GruntFloor = -10

// hurtEvent is the event a blow emits, chosen by the health the victim held
// BEFORE it (ANIM-095): none at or below GruntFloor, hard below half the
// maximum, easy otherwise. Half truncates toward zero, as Go's division does.
func hurtEvent(stored, maxHP int) (int, bool) {
	if stored <= GruntFloor {
		return 0, false
	}
	if stored < maxHP/2 {
		return hurtHard, true
	}
	return hurtEasy, true
}

// VoiceBank answers a human voice bank's recording by its name inside the
// sound archive, such as "mf_hero/easy.wav" (ANIM-094). A SoundBank that does
// not implement it leaves every bank-voiced event silent.
type VoiceBank interface {
	VoiceSample(name string) (audio.Sample, bool)
}

// voiceMemory is what the viewer keeps per drawable for its voice: the one
// voice timestamp its wounds and its replies share (ANIM-094), and the
// health and life it held at the last handled message.
// framed is false for an entry only a reply has written.
type voiceMemory struct {
	at      time.Time
	framed  bool
	hp      int
	damaged bool
	alive   bool
}

// claim takes the voice timestamp for a voice that waits gap since the last
// one, and refuses while the gap has not passed.
func (m *voiceMemory) claim(now time.Time, gap time.Duration) bool {
	return cadence(gap).stepUptime(&m.at, now, systemBoot)
}

func classSlot(sounds []int, idx int) int {
	if idx < 0 || idx >= len(sounds) {
		return 0
	}
	return sounds[idx]
}

func (v *Viewer) playSlotAt(slot int, owner uint32, cell image.Point) {
	if slot <= 0 || v.soundBank == nil {
		return
	}
	v.PlayEffectAtFine("map-effect", slot, owner, cell, cell.Mul(256).Add(image.Pt(128, 128)))
}

// HearThroughFog names the sources that sound from out of sight, placed and
// faded as any other. Every other source keeps to the cells in sight.
func (v *Viewer) HearThroughFog(sources ...string) { v.throughFog = sources }

// placeAndPlay plays the sample resolve answers at cell, placed against the
// listener, on player. The sample is resolved only after every
// gate has passed.
func (v *Viewer) placeAndPlay(player audio.Player, owner uint32, cell, fine image.Point, source, selector string, group audio.Channel, resolve func() (audio.Sample, bool)) {
	if player == nil {
		return
	}
	if !v.fogGateEntity(owner, cell.X, cell.Y) && !slices.Contains(v.throughFog, source) {
		return
	}
	geometry, ok := v.soundGeometry()
	if !ok {
		return
	}
	s, ok := resolve()
	if !ok {
		return
	}
	request, ok := audio.PositionalRequest(source, selector, group, fine, geometry)
	if !ok {
		return
	}
	audio.Dispatch(player, s, request)
}

func (v *Viewer) soundGeometry() (audio.ViewGeometry, bool) {
	if v.cam == nil || v.cam.Zoom <= 0 {
		return audio.ViewGeometry{}, false
	}
	geometry := audio.ViewGeometry{Origin: image.Pt(int(math.Floor(v.cam.X/32)), int(math.Floor(v.cam.Y/32))),
		Span: image.Pt(int(float64(v.cam.ViewW)/v.cam.Zoom/32), int(float64(v.cam.ViewH)/v.cam.Zoom/32))}
	return geometry, geometry.Span.X > 0 && geometry.Span.Y > 0
}

func (v *Viewer) PlayEffectAtFine(source string, slot int, owner uint32, cell, fine image.Point) {
	if slot <= 0 || v.soundBank == nil {
		return
	}
	v.placeAndPlay(v.soundPlayer, owner, cell, fine, source, "registry:"+strconv.Itoa(slot), audio.EffectsChannel,
		func() (audio.Sample, bool) { return v.soundBank.Sample(slot) })
}

func entitySoundFine(e soundEntity) image.Point {
	fine := e.Cell.Mul(256).Add(image.Pt(128, 128))
	if e.FinePosition {
		fine = e.Cell.Mul(256).Add(image.Pt(int(e.FineX), int(e.FineY)))
	}
	return fine
}

// PlaySlotAt is playSlotAt's EXPORTED form for pkg/game's positional map
// emissions: swings, cast actions and spell effects all cross here with
// their selected archive slot, owner and sounding cell.
func (v *Viewer) PlaySlotAt(slot int, owner uint32, cell image.Point) {
	v.playSlotAt(slot, owner, cell)
}

// PlayUISound exposes the non-positional interface path to the mission driver,
// which creates the completion/failure child and therefore owns that event.
func (v *Viewer) PlayUISound(slot UISoundSlot) {
	playUISound(v.soundPlayer, v.soundBank, slot)
}

// PlayUISoundIdle is PlayUISound only while the voice it last started for
// slot is not playing: the second game's objective events play their entry
// only when that entry is idle (R2-ENGINE-891). A player that reports no
// voice leaves the entry idle.
func (v *Viewer) PlayUISoundIdle(slot UISoundSlot) {
	if key := uiSoundKey(slot); !v.idleVoices.playing(key) {
		v.idleVoices.keep(key, playUISound(v.soundPlayer, v.soundBank, slot))
	}
}

// PlayNamedUISound plays the sfx.res member named on the effects device,
// restarting an instance of it still playing. An empty name, a bank that
// answers no named samples or a missing member is silent.
func (v *Viewer) PlayNamedUISound(member string) {
	b, _ := v.soundBank.(NamedSoundBank)
	v.namedVoices.RestartFor("mission-inventory", v.soundPlayer, b, member)
}

func (v *Viewer) SetAudio(p audio.Player, b SoundBank) {
	v.soundPlayer = p
	v.soundBank = b
}

// SetSpeechAudio hands the viewer the speech device a human's wounds, bleeding
// and fall play on (ANIM-128). A nil device keeps those voices silent; the
// no-damage strike cue plays on the effects device SetAudio hands over.
func (v *Viewer) SetSpeechAudio(p audio.Player) {
	v.speechPlayer = p
}

func (v *Viewer) SpeechPlayer() audio.Player { return v.speechPlayer }

// ClaimVoice takes the one voice timestamp a drawable keeps for a voice that
// waits gap since its last voice, and refuses while the gap has not passed.
// Wounds and replies store the same timestamp (ANIM-094), so a unit that has
// just cried out does not answer an order at once, and the reverse.
func (v *Viewer) ClaimVoice(id uint32, now time.Time, gap time.Duration) bool {
	m := v.voices[id]
	if !m.claim(now, gap) {
		return false
	}
	if v.voices == nil {
		v.voices = make(map[uint32]voiceMemory)
	}
	v.voices[id] = m
	return true
}

// playHurt plays hurt event k for e. Event 0 is index 1 of the drawn class's
// Sound array on the effects device, for every entity (ANIM-094). Events 1 to
// 3 play on the speech device: the named leaf of a bank-voiced entity's voice
// bank, or for a class-voiced entity index k+1 of its drawn class's Sound
// array, so its fall plays index 4 (ANIM-094, ANIM-128).
func (v *Viewer) playHurt(e soundEntity, k int) {
	source, group := "unit-hurt", audio.SpeechChannel
	if k == hurtNone {
		source, group = "unit-strike", audio.EffectsChannel
	}
	if k == hurtDie {
		source = "unit-death"
	}
	fine := entitySoundFine(e)
	switch {
	case k == hurtNone:
		slot := classSlot(e.Sound, 1)
		v.PlayEffectAtFine(source, slot, e.Owner, e.Cell, fine)
	case e.Voice != "":
		if bank, ok := v.soundBank.(VoiceBank); ok {
			leaves := FirstGameHurtLeaves
			if e.HurtLeaves != nil {
				leaves = *e.HurtLeaves
			}
			name := e.Voice + "/" + leaves[k] + ".wav"
			v.placeAndPlay(v.speechPlayer, e.Owner, e.Cell, fine, source, "voice:"+name, group,
				func() (audio.Sample, bool) { return bank.VoiceSample(name) })
		}
	default:
		slot := classSlot(e.Sound, k+1)
		if slot > 0 && v.soundBank != nil {
			v.placeAndPlay(v.speechPlayer, e.Owner, e.Cell, fine, source, "registry:"+strconv.Itoa(slot), group,
				func() (audio.Sample, bool) { return v.soundBank.Sample(slot) })
		}
	}
}

// Explicit entry projects a fresh drawable. Stage 1 queues the ungated die
// cue; health alone cannot identify it (ANIM-126, ANIM-DEATH-007). Capture the
// entry projection before the next simulation step can advance its stage.
func (v *Viewer) beginSoundEntry() {
	v.voices = nil
	// A script's line of a step the game ran before the map was entered is
	// still to be shown.
	v.soundMessages = slices.DeleteFunc(v.soundMessages, func(m soundMessage) bool { return m.text.Words == "" })
	for _, e := range v.entities {
		v.soundMessages = append(v.soundMessages, soundMessage{entity: soundEntityOf(e)})
	}
	v.entrySounds = v.entrySounds[:0]
	for _, e := range v.entities {
		if e.CorpseStage == 1 {
			v.entrySounds = append(v.entrySounds, e)
		}
	}
}

// DamageMessage carries a causal health application with its drawable context.
// Entity.HP is server context; the receiver compares AfterHP to client memory.
// Update marks an unprojected tick's entity entry, read as SetEntities' own.
type DamageMessage struct {
	Text        RisingText
	Tick        uint64
	Entity      MapEntity
	AfterHP     int
	Update      bool
	FallenDrain bool
	DrainLoss   bool
}

type soundMessage struct {
	text        RisingText
	tick        uint64
	entity      soundEntity
	damage      bool
	fallenDrain bool
	drainLoss   bool
	afterHP     int
}

// soundEntity is the part of a drawable the sound step reads. The queue holds
// it rather than the whole drawable, because ticks run without a frame between
// them queue messages for one entity on several ticks.
type soundEntity struct {
	ID, Owner    uint32
	TileSize     int
	HP, MaxHP    int
	Life         uint8
	FinePosition bool
	FineX, FineY uint8
	Cell         image.Point
	Sound        []int
	Voice        string
	HurtLeaves   *HurtLeaves
}

func soundEntityOf(e MapEntity) soundEntity {
	return soundEntity{ID: e.ID, Owner: e.Owner, TileSize: e.TileSize, HP: e.HP, MaxHP: e.MaxHP, Life: e.Life,
		FinePosition: e.FinePosition, FineX: e.FineX, FineY: e.FineY, Cell: e.Cell, Sound: e.Sound, Voice: e.Voice, HurtLeaves: e.HurtLeaves}
}

// AppendDamageMessages copies messages into the pending client stream. Snapshot
// replacement cannot overwrite them; stepSound consumes the stream once.
func (v *Viewer) AppendDamageMessages(messages []DamageMessage) {
	for _, message := range messages {
		v.soundMessages = append(v.soundMessages, soundMessage{text: message.Text, tick: message.Tick, entity: soundEntityOf(message.Entity),
			damage: !message.Update, afterHP: message.AfterHP, fallenDrain: message.FallenDrain, drainLoss: message.DrainLoss})
	}
}

func (v *Viewer) stepSound(now time.Time) {
	for _, e := range v.entrySounds {
		v.playHurt(soundEntityOf(e), hurtDie)
	}
	v.entrySounds = nil
	if v.voices == nil {
		v.voices = make(map[uint32]voiceMemory)
	}
	for _, message := range v.soundMessages {
		e := message.entity
		if message.text.Words != "" {
			v.receiveNumeral(e, message.tick, 0, message.text, now)
			continue
		}
		m := v.voices[e.ID]
		if message.damage {
			hp := message.afterHP
			v.receiveDamageNumeral(e, message.tick, e.HP-message.afterHP, now)
			if m.framed && !(message.drainLoss && m.hp > 0) {
				if m.hp == hp {
					v.playHurt(e, hurtNone)
				} else if k, ok := hurtEvent(m.hp, e.MaxHP); ok && m.claim(now, GruntThrottle) {
					v.voices[e.ID] = m
					v.playHurt(e, k)
				}
			}
			m.hp, m.damaged = hp, true
		} else {
			fell := m.framed && m.alive && e.Life != LifeAlive
			lying := m.framed && !m.damaged && !fell && m.hp < 0 && m.hp >= BleedCeiling
			bled := lying && e.Owner == v.localOwner && e.HP < m.hp
			// A Heal that leaves him down is sent to every player (ANIM-130).
			healed := lying && !m.alive && e.Life != LifeAlive && e.HP > m.hp && e.HP <= 0
			if (bled || healed || message.fallenDrain) && m.claim(now, GruntThrottle) {
				v.voices[e.ID] = m
				v.playHurt(e, hurtHard)
			}
			// A blow to below -10 skips the fallen stage and its cue
			// (R2-ENGINE-5832, ANIM-095).
			if fell && e.HP >= GruntFloor {
				v.playHurt(e, hurtDie)
			}
			m.framed, m.hp, m.alive, m.damaged = true, e.HP, e.Life == LifeAlive, false
		}
		v.voices[e.ID] = m
	}
	v.soundMessages = nil
	next := make(map[uint32]voiceMemory, len(v.entities))
	for _, e := range v.entities {
		next[e.ID] = v.voices[e.ID]
	}
	v.voices = next
}
