package game

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

type runtimeSwitches struct {
	deterministicFrames bool
	chicken             bool
	smoothRegen         bool
	// showMap is the word that opens every card: the program keeps it across
	// maps and a LOAD until the hide word (SAV-1173, R2-ENGINE-1269).
	showMap             bool
	shopStockMultiplier int32
	netMapDebug         bool
	// build is the program's version and revision, empty when none is set.
	build string
}

type cheatConsole struct {
	privilege   [50]byte
	knowledge   bool
	showMap     *bool // the program's, see runtimeSwitches
	turnTrace   bool
	scriptTrace bool
	turns       int
	turnSum     time.Duration
	statistics  turnStatistics
	safe        bool
	difficulty  mapload.Difficulty
	failure     error
	// campaign: the town the mission opened from holds a destinations
	// campaign; the second game's adapter admits cheat commands only there.
	campaign bool
}

func (f *FrontEnd) SetChickenAtMissionStart(on bool) { f.runtime.chicken = on }
func (f *FrontEnd) ChickenAtMissionStart() bool      { return f != nil && f.runtime.chicken }

// SetBuild names the program a network session compares with the other player's.
func (f *FrontEnd) SetBuild(build string) { f.runtime.build = build }

func (f *FrontEnd) SetSmoothRegen(on bool) { f.runtime.smoothRegen = on }

// SetNetworkMapDebug allows the debug mode of the map to every player of the
// network games this program hosts.
func (f *FrontEnd) SetNetworkMapDebug(on bool) { f.runtime.netMapDebug = on }

func (f *FrontEnd) SmoothRegen() bool { return f != nil && f.runtime.smoothRegen }

func (f *FrontEnd) chatCommand(line string) {
	if f != nil && f.live != nil {
		f.live.chatCommand(line)
	}
}

// chatNames are the human players' names as they are typed, in slot order.
func (f *FrontEnd) chatNames() []string {
	if f == nil || f.live == nil {
		return nil
	}
	var out []string
	for _, slot := range f.live.world.HumanOwners() {
		if name := f.live.cheatPlayerName(slot); utf8.ValidString(name) {
			out = append(out, name)
		}
	}
	return out
}

func (f *FrontEnd) cheatsUnlocked() bool {
	return f != nil && f.live != nil && f.live.cheatsUnlocked()
}

func (c *cheatConsole) setCards(open bool) {
	if c.showMap == nil {
		c.showMap = new(bool)
	}
	*c.showMap = open
}

func (c *cheatConsole) cardsOpen() bool { return c.showMap != nil && *c.showMap }

func (mw *mapWorld) cheatsUnlocked() bool {
	return mw != nil && !mw.seated() && mw.cheats.privilege[mw.localSlot] > 50
}

func (f *FrontEnd) debugLetter(letter byte) {
	if f != nil && f.live != nil {
		f.live.debugLetter(letter)
	}
}

func (mw *mapWorld) cheatHero() (sim.Entity, bool) {
	_, ids := mw.localParty()
	if len(ids) == 0 {
		return sim.Entity{}, false
	}
	return mw.world.Entity(ids[0])
}

// holdsPlayer reports whether a Player sits in place owner: a map roster
// entry, the local place or a human's.
func (mw *mapWorld) holdsPlayer(owner uint32) bool {
	m := mw.mission
	onMap := m != nil && m.state != nil && m.state.Map != nil && owner > 0 && int(owner) <= len(m.state.Map.Groups)
	return onMap || owner == mw.localSlot || mw.world.HumanOwner(owner)
}

func (mw *mapWorld) cheatPlayerName(owner uint32) string {
	if party, _ := mw.localParty(); mw.mission.session() && owner == mw.localSlot && len(party) != 0 && party[0].Name != "" {
		return party[0].Name
	}
	if mw.mission != nil && mw.mission.state != nil && mw.mission.state.Map != nil {
		groups := mw.mission.state.Map.Groups
		if owner > 0 && int(owner) <= len(groups) && groups[owner-1].Name != "" {
			return alm.PlayerNameText.Decode([]byte(groups[owner-1].Name))
		}
	}
	if party, _ := mw.localParty(); owner == mw.localSlot && len(party) != 0 {
		return party[0].Name
	}
	if mw.playersMap() && mw.mission != nil && mw.mission.state != nil && mw.world.HumanOwner(owner) {
		if party, _ := partyOf(mw.mission.state, owner); len(party) != 0 && party[0].Name != "" {
			return party[0].Name
		}
	}
	return strconv.FormatUint(uint64(owner), 10)
}

// observeTriggerTraces posts the lines of the traced triggers: a trigger and
// each of its instants while Alt+T is on, an instant without an arm while
// Alt+D is on (TRIG-275, R2-ENGINE-4293).
func (mw *mapWorld) observeTriggerTraces(traces []sim.TriggerTrace) {
	for _, t := range traces {
		if mw.cheats.scriptTrace && !t.Unannounced {
			mw.traceLine(ui.MessageWhite, consoleLineLife, "Script: Trigger %d ( %d ifs, %d instants ).", t.Index, t.Conditions, t.Actions)
		}
		for _, in := range t.Instants {
			if mw.cheats.scriptTrace {
				mw.traceLine(ui.MessageWhite, consoleLineLife, "Script: Instant %d ( type: %d ).", in.Index, in.Op)
			}
			if in.Bad && mw.cheats.turnTrace {
				mw.traceLine(ui.MessageWhite, consoleLineLife, "Script: Bad instant %d.", in.Op)
			}
		}
	}
}

// observeTurnTime counts one world step and posts its time in milliseconds
// while Alt+D is on (TRIG-275).
func (mw *mapWorld) observeTurnTime(spent time.Duration) {
	c := &mw.cheats
	c.turns++
	c.turnSum += spent
	if c.turnTrace {
		mw.traceLine(ui.MessageWhite, consoleLineLife, "Stats: last turn - %d, average: %d.", spent.Milliseconds(), (c.turnSum / time.Duration(c.turns)).Milliseconds())
	}
}

func (mw *mapWorld) traceLine(ink ui.MessageInk, life time.Duration, format string, args ...any) {
	mw.view.PostMessage(fmt.Sprintf(format, args...), ink, life)
}

// cheatMessage posts one line of a debug letter.
func (mw *mapWorld) cheatMessage(line string) {
	mw.view.PostMessage(line, ui.MessageWhite, mw.chatGame().letterTime)
}

// consoleLineLife is how long a chat line and a console reply stand (TEXT-206).
const consoleLineLife = 10 * time.Second

// consoleReply posts one line the console sends back, grey and with no notice
// code (TEXT-206).
func (mw *mapWorld) consoleReply(line string) {
	mw.view.PostMessage(line, ui.MessageGrey, consoleLineLife)
}

func (mw *mapWorld) cheatDisplayPlayerName(owner uint32) string {
	name := mw.cheatPlayerName(owner)
	if !utf8.ValidString(name) {
		return name
	}
	return EncodeInstallText(name, mw.view.TextSelector())
}

func (mw *mapWorld) cheatNotice(code int) {
	mw.cheatReply(code, mw.localSlot)
}

// cheatReply posts reply code for the Player in owner's slot: that Player's
// name between the two main.txt lines the code selects (5 the unlock, 6 a
// refusal, 7 a success), shown for the adapter's reply time.
func (mw *mapWorld) cheatReply(code int, owner uint32) {
	if code != 0 {
		mw.postNameLine(221+2*(code-5), owner, mw.chatGame().replyTime)
	}
}

func cheatInteger(s string) int32 {
	s = strings.TrimLeft(s, " \t\r\n")
	end := 0
	if len(s) > 0 && (s[0] == '-' || s[0] == '+') {
		end++
	}
	start := end
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == start {
		return 0
	}
	v, err := strconv.ParseInt(s[:end], 10, 32)
	if err != nil {
		return 0
	}
	return int32(v)
}

func cheatCount(s string) (uint32, string) {
	if at := strings.IndexByte(s, ' '); at >= 0 {
		if n := cheatInteger(s[:at]); n > 0 {
			return uint32(n), s[at+1:]
		}
	}
	return 1, s
}

// rememberCreatedActor enters an actor the cheat summon, a Summon cast or an
// Inn ally built into the mission's actor manifest under its Units row name,
// so SAVE writes it and LOAD names it again.
func (mw *mapWorld) rememberCreatedActor(id sim.EntityID, name string) {
	mw.mission.state.enterCreatedActor(id, name)
	mw.installActorManifest(mw.mission.state.ActorManifest, mw.mission.table)
	mw.rememberCheatCharacter(id, name)
}

// enterCreatedActor gives an actor createActor built its row in the manifest,
// which a mission of its own units alone may not have yet.
func (ms *Mission) enterCreatedActor(id sim.EntityID, name string) {
	manifest := cloneActorManifest(ms.ActorManifest)
	if manifest == nil {
		manifest = &SnapshotActorManifest{Version: actorManifestVersion}
	}
	manifest.NativeNamesOnly = false
	manifest.Actors = append(manifest.Actors, SnapshotActor{ID: id, Name: name, Constructed: true})
	ms.ActorManifest = manifest
}

func (mw *mapWorld) rememberCreatedActors(actors []sim.CreatedActor) {
	if mw.mission == nil || mw.mission.state == nil {
		return
	}
	for _, a := range actors {
		mw.rememberCreatedActor(a.ID, a.Name)
	}
}

func (mw *mapWorld) rememberCheatCharacter(id sim.EntityID, name string) {
	e, ok := mw.world.Entity(id)
	if !ok || e.ActorLoad.Source.Class == 0 {
		return
	}
	if mw.chars == nil {
		mw.chars = map[sim.EntityID]ui.UnitCharacter{}
	}
	ch := ui.UnitCharacter{Known: true, Name: name, UnitNameIndex: int(e.TypeID), Band: ui.CharacterBandCreature}
	if e.Humanoid {
		ch.Band = ui.CharacterBandPerson
		if p, err := mapload.SourceActorPerson(e, name, mw.mission.table); err == nil {
			ch.Mage = p.Mage
			if mw.figures == nil {
				mw.figures = make(map[sim.EntityID]figureID)
			}
			mw.figures[id] = rosterFigureID(p, mw.world, id)
		}
	}
	mw.chars[id] = ch
	mw.refreshSourceCharacter(e)
	if !e.Humanoid {
		ch = mw.chars[id]
		for i, r := range e.Resistance {
			ch.Skills[i+1] = int(r)
		}
		mw.chars[id] = ch
	}
}

func (mw *mapWorld) cardKnowledge(e sim.Entity) int {
	if mw.cheats.knowledge {
		return 15
	}
	// The show-map word opens every card in both games (UNIT-591,
	// R2-ENGINE-1269). An owner who shares his sight shows a full card too
	// (R2-ENGINE-5500), but for the own creatures the first game grades.
	if mw.cheats.cardsOpen() || !mw.world.OwnGraded(mw.localSlot, e) && mw.world.RevealsOwner(mw.localSlot, e.Owner) {
		return sim.KnowledgeFull
	}
	return mw.world.KnowledgeLevelFor(mw.localSlot, e)
}

// unitStatRow is one entity's part in the Mission units stats readout: its
// kind (row key), the name shown for its kind, whether it is Human, and its
// experience.
type unitStatRow struct {
	broken   bool
	kind     int32
	name     string
	humanoid bool
	xp       uint64
}

// unitStatisticsLines builds the Mission units stats console readout in the
// original's line format: an empty line, the Humans total when there are
// Humans, one line per other kind in ascending kind order, and the monster
// and mission totals each after two empty lines.
func unitStatisticsLines(rows []unitStatRow) []string {
	type kindStat struct {
		kind  int32
		name  string
		count int
		xp    uint64
	}
	lines := []string{""}
	humans, humansXP := 0, uint64(0)
	monsters, monsterXP := 0, uint64(0)
	var kinds []kindStat
	for _, r := range rows {
		if r.broken {
			lines = append(lines, "Broken unit detected")
			continue
		}
		if r.humanoid || r.kind == 0 {
			humans++
			humansXP += r.xp
			continue
		}
		monsters++
		monsterXP += r.xp
		if r.kind < 1 || r.kind > 199 {
			continue
		}
		i := -1
		for j := range kinds {
			if kinds[j].kind == r.kind {
				i = j
				break
			}
		}
		if i < 0 {
			kinds = append(kinds, kindStat{kind: r.kind})
			i = len(kinds) - 1
		}
		kinds[i].count++
		kinds[i].xp += r.xp
		kinds[i].name = r.name
	}
	if humans > 0 {
		lines = append(lines, fmt.Sprintf("%-3d Humans          ( %-6d xp )", humans, humansXP))
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i].kind < kinds[j].kind })
	for _, k := range kinds {
		if k.count != 0 {
			lines = append(lines, fmt.Sprintf("%-3d %-15s ( %-6d xp )", k.count, k.name, k.xp))
		}
	}
	lines = append(lines, "", "", fmt.Sprintf("Total monsters: %d, total monster xp: %d.", monsters, monsterXP))
	lines = append(lines, "", "", fmt.Sprintf("Total mission: %d, total mission xp: %d.", humans+monsters, humansXP+monsterXP))
	return lines
}

// cheatUnitStatistics prints the units hostile to the local player with the
// experience a kill of each is worth, for a human a hundredth of his skill
// experience (AI-1452, R2-ENGINE-5551). The list holds no unit off the map and
// no body past its teardown (AI-LIST-003, TRIG-OFFMAP-041, HERO-DEATH-026).
func (mw *mapWorld) cheatUnitStatistics() {
	var rows []unitStatRow
	chat, relations := mw.chatGame(), mw.world.Relations()
	for _, e := range mw.world.Entities() {
		if !relations.Hostile(mw.localSlot, e.Owner) || e.OffMap || e.ReachedTeardown() {
			continue
		}
		if chat.maxStatUnit != 0 && e.MapUnitID > chat.maxStatUnit {
			rows = append(rows, unitStatRow{broken: true})
			continue
		}
		row := unitStatRow{kind: e.Class, humanoid: e.Humanoid, xp: uint64(max(0, e.ExperienceValue()))}
		if e.SourceBinding.Class != 0 {
			row.kind = int32(e.SourceBinding.TokenRow)
		}
		if !e.Humanoid {
			row.name = mw.shownName(e.ID)
		}
		rows = append(rows, row)
	}
	for i, line := range unitStatisticsLines(rows) {
		if chat.oneBlankRow && line == "" {
			if i > 0 {
				continue
			}
			line = " " // one blank row; the list takes no empty post (R2-ENGINE-5551)
		}
		mw.cheatMessage(line)
	}
}
