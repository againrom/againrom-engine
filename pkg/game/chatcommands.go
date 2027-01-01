package game

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// chatEffect names one operation a command row runs. An operation both games
// reach is one value; what differs between the games is a field of the row.
type chatEffect uint8

const (
	// chatNoFacility: the command exists in the table but reaches a facility
	// the engine does not have, so it changes nothing.
	chatNoFacility chatEffect = iota
	chatLocate
	chatKick
	// chatDisconnect is chatKick by a player's number or name.
	chatDisconnect
	chatCreate
	chatModify
	chatSummon
	chatKillHostile
	chatKillCheaters
	chatKillNamed
	chatPickupAll
	chatShowMap
	chatHideMap
	chatVictory
	// chatEventDialogue opens the event's dialogue directly, but for a number
	// a script's message does not open as one; chatEventMessage raises the
	// event as the mission script would, through the campaign service's
	// message route.
	chatEventDialogue
	chatEventMessage
	chatUnlock
	// chatReady says that the Player is ready for the runes of teamplay.
	chatReady
)

// chatGate is what a matched row requires before its effect runs.
type chatGate uint8

const (
	// chatAdmitted: every line the adapter admitted to the table.
	chatAdmitted chatGate = iota
	// chatUnlocked: an unlocked Player; otherwise the row's refusal reply.
	chatUnlocked
	// chatHost: a line the adapter admitted to the host commands only.
	chatHost
)

// chatCommandRow is one command of a game's table. The parser tests rows in
// table order and runs the first whose text is a prefix of the line.
type chatCommandRow struct {
	text   string
	effect chatEffect
	gate   chatGate
	// refuse is the reply a refused gate sends; reply is the reply the effect
	// sends on success. Zero sends none.
	refuse, reply int
	// line is a console line the effect posts beside its reply, formatted with
	// the Player's name where it holds %s.
	line string
	// foldGold compares the create argument with the gold word ignoring case;
	// fold compares the row's own text so (MENU-112, R2-ENGINE-6114).
	foldGold, fold bool
	// heroAlone: the word hero makes the summon count 1 (UNIT-282).
	heroAlone bool

	// modifiers are the #modify arms, tested in order after the target word.
	modifiers []chatModifierRow
}

// chatModifier names one #modify arm operation.
type chatModifier uint8

const (
	chatModifyNothing chatModifier = iota
	chatModifyGod
	chatModifySpell
	chatModifyAllSpells
	chatModifyKnowledge
)

type chatModifierRow struct {
	text   string
	op     chatModifier
	reply  int
	spells uint16
	// book: the spell arms act only on a hero holding a spellbook.
	book bool
}

// chatAdmission is the adapter's answer for one command line.
type chatAdmission uint8

const (
	chatEnds chatAdmission = iota
	chatCommands
	chatHostCommands
)

// chatCommand is the one chat command parser. A line not starting with # is
// the adapter's ordinary chat. A command line goes through the adapter's
// admission, then to the first table row whose text it starts with.
func (mw *mapWorld) chatCommand(line string) {
	if mw == nil || mw.world == nil || mw.view == nil || mw.mission == nil {
		return
	}
	g := mw.chatGame()
	if !strings.HasPrefix(line, "#") {
		mw.showChat(mw.localSlot, line)
		mw.sendSessionChat(line)
		return
	}
	admission := g.admit(mw, line)
	if admission == chatEnds {
		return
	}
	// A command of anyone but the host writes the World on one machine alone,
	// so a campaign for two takes none of them.
	if mw.seated() && admission != chatHostCommands {
		return
	}
	for _, row := range g.commands {
		if (row.gate == chatHost) != (admission == chatHostCommands) || !row.starts(line) {
			continue
		}
		mw.cheats.failure = nil
		if row.gate == chatUnlocked && mw.cheats.privilege[mw.localSlot] <= 50 {
			mw.cheatNotice(row.refuse)
			return
		}
		if mw.runChatCommand(row, g.after(line, len(row.text))) {
			mw.refreshPack()
			mw.push()
		}
		return
	}
}

// starts reports that line is the row's command.
func (row chatCommandRow) starts(line string) bool {
	n := len(row.text)
	return strings.HasPrefix(line, row.text) || row.fold && len(line) >= n && strings.EqualFold(line[:n], row.text)
}

// runChatCommand runs row's effect on the argument after its text and reports
// whether the mission view is refreshed afterwards.
func (mw *mapWorld) runChatCommand(row chatCommandRow, arg string) bool {
	hero, hasHero := mw.cheatHero()
	switch row.effect {
	case chatCreate:
		if !hasHero || hero.Decay != 0 {
			mw.cheatNotice(6)
			return false
		}
		count, name := cheatCount(arg)
		ok := false
		if name == "Gold" || row.foldGold && strings.EqualFold(name, "Gold") {
			before := mw.world.Balance(hero.Owner)
			ok = mw.world.CheatAddGold(hero.Owner, count)
			if ok && hero.Owner == mw.localSlot {
				mw.announcePurseGrant(before, mw.world.Balance(hero.Owner))
			}
		} else if item, found := mapload.CheatItem(EncodeInstallText(name, mw.view.TextSelector()), mw.mission.table); found {
			before, _ := mw.world.CarriedStacks(hero.ID)
			ok = mw.world.CheatAddItem(hero.ID, sim.StackItem(item, count))
			if ok {
				after, _ := mw.world.CarriedStacks(hero.ID)
				mw.announceItemGrant(sim.ItemGrant{Holder: hero.ID, Before: before, After: after})
			}
		}
		if !ok {
			mw.cheatNotice(6)
			return false
		}
		mw.cheatNotice(row.reply)
	case chatLocate:
		mw.chatLocate(EncodeInstallText(arg, mw.view.TextSelector()))
		return false
	case chatKick:
		mw.disconnect(mw.otherNamed(arg))
		return false
	case chatDisconnect:
		player := mw.otherNamed(arg)
		if n, err := strconv.ParseUint(strings.TrimSpace(arg), 10, 32); err == nil && player == 0 {
			player = uint32(n)
		}
		mw.disconnect(player)
		return false
	case chatReady:
		mw.pending = append(mw.pending, sim.SessionReady(mw.localSlot))
		return false
	case chatModify:
		mw.chatModify(row, arg, hero, hasHero)
	case chatSummon:
		return hasHero && mw.chatSummon(row, arg, hero)
	case chatKillHostile:
		relations := mw.world.Relations()
		for owner := uint32(0); owner < 50; owner++ {
			if relations.Hostile(owner, mw.localSlot) {
				mw.world.CheatKillPlayer(owner)
			}
		}
		mw.cheatNotice(row.reply)
	case chatKillCheaters:
		for owner := uint32(0); owner < 50; owner++ {
			if owner != mw.localSlot && mw.cheats.privilege[owner] > 50 {
				mw.cheats.privilege[owner] = 0
				mw.world.CheatKillPlayer(owner)
			}
		}
		mw.cheatNotice(row.reply)
	case chatKillNamed:
		target, found := uint32(0), false
		for owner := uint32(0); owner < 50; owner++ {
			if mw.holdsPlayer(owner) && mw.cheatDisplayPlayerName(owner) == EncodeInstallText(arg, mw.view.TextSelector()) {
				mw.world.CheatKillPlayer(owner)
				target, found = owner, true
				break
			}
		}
		if found { // UNIT-721
			mw.cheatReply(row.reply, target)
		}
	case chatPickupAll:
		if !hasHero {
			return false
		}
		if err := mw.cheatPickupAll(hero.ID); err != nil {
			return false
		}
		mw.cheatNotice(row.reply)
		if row.line != "" {
			mw.consoleReply(row.line)
		}
	case chatShowMap:
		mw.cheats.setCards(true)
		for i := range mw.fog.explored {
			mw.fog.explored[i] = 1
		}
		mw.view.SetCheatMapReveal(true)
		mw.cheatNotice(row.reply)
	case chatHideMap:
		mw.cheats.setCards(false)
		mw.view.SetCheatMapReveal(false)
		mw.cheatNotice(row.reply)
	case chatVictory:
		mw.recordMissionOutcome(sim.OutcomeWon, lossCause{})
		mw.showOutcome()
	case chatEventDialogue:
		if event := cheatInteger(arg); !mw.applyMissionMessage(event) {
			mw.openDialogue(int(event))
		}
	case chatEventMessage:
		mw.observeScriptMessages([]int32{cheatInteger(arg)})
	case chatUnlock:
		mw.chatUnlock(row.line, row.reply)
	default:
		return false
	}
	return true
}

// chatUnlock sets the Player's cheat state, the one state every unlocked
// command and debug letter tests, posts line when the game has one and sends
// reply.
func (mw *mapWorld) chatUnlock(line string, reply int) {
	mw.cheats.privilege[mw.localSlot] = 255
	if line != "" {
		mw.consoleReply(strings.Replace(line, "%s", mw.cheatDisplayPlayerName(mw.localSlot), 1))
	}
	mw.cheatNotice(reply)
}

// hostNamed is the human player a host's command names; no other player's
// command names one (R2-ENGINE-296).
func (mw *mapWorld) hostNamed(name string) (uint32, bool) {
	if s := mw.lockstep; s != nil && s.localSlot != s.host {
		return 0, false
	}
	for _, slot := range mw.world.HumanOwners() {
		if mw.cheatDisplayPlayerName(slot) == name {
			return slot, true
		}
	}
	return 0, false
}

// chatLocate prints the named player's cell to the host.
func (mw *mapWorld) chatLocate(name string) {
	slot, ok := mw.hostNamed(name)
	if !ok {
		return
	}
	if _, ids := partyOf(mw.mission.state, slot); len(ids) != 0 {
		if e, ok := mw.world.Entity(ids[0]); ok {
			mw.consoleReply(fmt.Sprintf("%s (%d,%d)", name, e.X, e.Y))
		}
	}
}

// otherNamed is the player so named whom the local one may put out, 0 for none.
func (mw *mapWorld) otherNamed(name string) uint32 {
	if !mw.playersMap() {
		return 0
	}
	name = EncodeInstallText(name, mw.view.TextSelector())
	for _, slot := range mw.world.HumanOwners() {
		if mw.removable(slot) && mw.cheatDisplayPlayerName(slot) == name {
			return slot
		}
	}
	return 0
}

func (mw *mapWorld) chatSummon(row chatCommandRow, arg string, hero sim.Entity) bool {
	asHero := false
	count, arg := cheatCount(arg)
	if strings.HasPrefix(arg, "hero ") {
		asHero, arg = true, mw.chatGame().after(arg, len("hero "))
		if row.heroAlone {
			count = 1
		}
	}
	if count > 4096 {
		return false
	}
	difficulty := mw.cheats.difficulty
	if difficulty == 0 {
		difficulty = mapload.DifficultyNormal
	}
	name := EncodeInstallText(arg, mw.view.TextSelector())
	creature, err := mapload.CheatCreature(name, asHero, mw.mission.table, difficulty)
	if err != nil {
		mw.cheats.failure = err
		return false
	}
	template, pack, worn := creature.Actor, creature.Pack, creature.Worn
	template.Owner = hero.Owner
	template.ActorLoad.Source.HasOwner = true
	if person, ok := mapload.HeroPersonOf(name, mw.mission.table); ok {
		asHero, arg = true, person.Name
	}
	for range count {
		id, err := mw.world.ChatSummon(template, pack, worn, hero.X, hero.Y, creature.Positions...)
		if errors.Is(err, sim.ErrNoFreeCell) {
			continue // UNIT-698: no message, the next creature is tried
		}
		if err != nil {
			mw.cheats.failure = err
			break
		}
		mw.rememberCreatedActor(id, arg)
		if asHero && template.Humanoid {
			mw.enrolSummonedHero(id, name)
		}
	}
	mw.cheatNotice(row.reply)
	return true
}

// enrolSummonedHero enters a Humans creature of the word hero into the roster
// as a player character: it joins the party as a handed-over actor does and
// goes on into the town and the next mission (UNIT-698, UNIT-741).
func (mw *mapWorld) enrolSummonedHero(id sim.EntityID, name string) {
	member, ok := mapload.SummonedHero(name, mw.mission.table)
	if !ok {
		return
	}
	member.ID = fmt.Sprintf("join:%d", id)
	if mw.mission.state.Start.Roster == nil {
		mw.mission.state.Start.Roster = make(map[sim.EntityID]mapload.PartyMember)
	}
	mw.mission.state.Start.Roster[id] = member
	if mw.world.Script().WearsItems() && !mw.world.WornAt(id, 1).Empty() {
		mw.raiseWeaponLatch(id)
	}
}

func (mw *mapWorld) chatModify(row chatCommandRow, arg string, hero sim.Entity, hasHero bool) {
	army := strings.HasPrefix(arg, "army")
	if !army && !strings.HasPrefix(arg, "self") {
		return
	}
	arg = strings.TrimLeft(arg[4:], " ")
	for _, m := range row.modifiers {
		if !strings.HasPrefix(arg, m.text) {
			continue
		}
		switch m.op {
		case chatModifyGod:
			if army {
				for _, e := range mw.world.Entities() {
					if e.Owner == mw.localSlot && mw.world.CheatGod(e.ID) {
						mw.recomputeDerived(e.ID)
					}
				}
			} else if hasHero && mw.world.CheatGod(hero.ID) {
				mw.recomputeDerived(hero.ID)
			}
		case chatModifySpell:
			id := cheatInteger(arg[len(m.text):])
			if m.book && !mw.cheatHeroBook(hero) {
				break
			}
			if !army && hasHero && id > 0 && mw.mission.table != nil && mw.mission.table.Spells != nil && int(id) < mw.mission.table.Spells.Len() {
				mw.world.CheatSpell(hero.ID, uint16(id))
			}
		case chatModifyAllSpells:
			if !army && hasHero && (!m.book || mw.cheatHeroBook(hero)) {
				for id := uint16(1); id <= m.spells; id++ {
					mw.world.CheatSpell(hero.ID, id)
				}
			}
		case chatModifyKnowledge:
			mw.cheats.knowledge = mw.cheats.privilege[mw.localSlot] > 10
		}
		mw.cheatNotice(m.reply)
		return
	}
}

// cheatHeroBook reports whether the hero holds a spellbook: a book the
// engine's book model carries, or the starting hero built as a mage, whose
// book can be empty here (in the second game it is not modelled).
func (mw *mapWorld) cheatHeroBook(hero sim.Entity) bool {
	if hero.Book.WirePresent(hero.KnownSpells) {
		return true
	}
	party, ids := mw.localParty()
	return len(party) != 0 && len(ids) != 0 && ids[0] == hero.ID && party[0].Mage
}

// launchUnlock is the starter checkbox and -chicken: it submits the
// adapter's unlock line at a fresh mission start, and at a LOAD into a mission
// when the adapter says so.
func (mw *mapWorld) launchUnlock(fresh bool) {
	g := mw.chatGame()
	if fresh || g.unlockOnLoad {
		mw.chatCommand(g.launchLine)
	}
}

// carryUnlock takes over the cheat state the session's last mission left: the
// original keeps its Player across a mission end, and a LOAD or a new game
// starts without it (SESS-235). The second game takes the same rule. A
// network session carries nothing.
func (mw *mapWorld) carryUnlock(last *mapWorld) {
	if last == nil || last.mission.session() || mw.mission.session() {
		return
	}
	mw.cheats.privilege[mw.localSlot] = last.cheats.privilege[last.localSlot]
	mw.cheats.turnTrace, mw.cheats.scriptTrace = last.cheats.turnTrace, last.cheats.scriptTrace
}

// debugLetter is Alt plus a letter: the adapter's key table, for an unlocked
// Player only. A trace that runs, as after a LOAD, is switched off without the
// unlock (DIV-7065).
func (mw *mapWorld) debugLetter(letter byte) {
	if mw == nil || mw.world == nil || mw.mission == nil {
		return
	}
	g := mw.chatGame()
	key, ok := g.keys[letter]
	running := key == chatKeyTurnTrace && mw.cheats.turnTrace || key == chatKeyScriptTrace && mw.cheats.scriptTrace
	if !ok || !running && !mw.cheatsUnlocked() {
		return
	}
	toggle := func(name string, on bool) {
		if !g.echo {
			return
		}
		state := "off"
		if on {
			state = "on"
		}
		mw.cheatMessage(name + " turned " + state + ".")
	}
	switch key {
	case chatKeyTurnTrace:
		mw.cheats.turnTrace = !mw.cheats.turnTrace
		toggle("Turn tracing", mw.cheats.turnTrace)
	case chatKeyScriptTrace:
		mw.cheats.scriptTrace = !mw.cheats.scriptTrace
		toggle("Script tracing", mw.cheats.scriptTrace)
	case chatKeySafeMode:
		mw.cheats.safe = !mw.cheats.safe
		mw.world.SetSafeMode(mw.cheats.safe)
		toggle("Safe mode", mw.cheats.safe)
	case chatKeyHelp:
		for _, line := range g.help {
			mw.cheatMessage(line)
		}
	case chatKeyLastTurn:
		mw.cheatTurnStatistics()
	case chatKeyUnits:
		mw.cheatMessage("Mission units stats:")
		mw.cheatUnitStatistics()
	}
}
