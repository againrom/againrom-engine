package modrt

import (
	"errors"

	"go.starlark.net/starlark"

	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

// callPlace is where a script stands when it makes a call.
type callPlace uint8

const (
	atLoad callPlace = iota
	inDrawing
	inTownPress
	// inMapPress is a press that a step of the game may take as an order.
	inMapPress
	// inMenuPress is the main menu and Game Options. It sends no order.
	inMenuPress
	// inFact is an event that only tells what happened.
	inFact
	inAward
	// inQuestion is an event whose answer may carry change(...).
	inQuestion
	inYesNo
	// inHarm is an event asked in the middle of a blow or a spell.
	inHarm
	// inBetween is the event after a won mission, before the next map or town.
	inBetween
	callPlaces
)

func pressPlace(entry string) callPlace {
	switch {
	case modui.IsTownPlace(entry):
		return inTownPress
	case entry == "main" || entry == "settings":
		return inMenuPress
	}
	return inMapPress
}

func eventPlace(s eventSpec) callPlace {
	switch {
	case s.kind == rules.Experience:
		return inAward
	case s.kind == rules.BeforeDamage:
		return inHarm
	case s.kind == rules.BetweenMissions:
		return inBetween
	case s.answer == nil:
		return inFact
	case s.allowChange:
		return inQuestion
	}
	return inYesNo
}

type rulingKind uint8

const (
	undecided rulingKind = iota
	works
	// answered works and answers the player at once: it sends no order.
	answered
	// byGuide needs the town or a map: the guide says so and the game tells the
	// player.
	byGuide
	// declined is a warning of the check. The game answers in its own way.
	declined
	// unanswered works, but its value is no answer of a button handler.
	unanswered
	// warned is a warning of the check and an error of the script.
	warned
	refused
)

type ruling struct {
	kind rulingKind
	why  string
	// word is the sentence the player reads where a press outside a town declines.
	word string
}

func (r ruling) line(call string) string { return call + ": " + r.why }

type callRule struct {
	acts actionKind
	at   [callPlaces]ruling
}

const (
	outsideAction = "Drawing and loading change nothing. Call this from a function the game runs for an action, such as on_press."
	needsAward    = "needs this on_experience event"
	awardInWindow = "passes on the award of an on_experience event. A window has none"
	lateEntry     = "register in the main file at load"
	windowOnly    = "a window does this, not an event. Show a line above a unit with ui.float_text."
	drawnAtLoad   = "a window draws this. Call it from the function given to ui.entry or ui.hud"
	eventText     = "only in an event of a mission or in a press on a map"
	invalidAnswer = "expected None, close, set, reset, swap, take or open in this place"
	unitInEvent   = "only an event of a mission or a press on a map puts a unit on the map"
	unitOutEvent  = "only an event of a mission or a press on a map takes a unit off the map"
	unitHurtIn    = "only an event of a mission or a press on a map hurts a unit"
	spellCastIn   = "only an event of a mission or a press on a map casts a spell"
	orderInEvent  = "only an event of a mission or a press on a map gives an order"
	sidesInEvent  = "only an event of a mission or a press on a map changes a relation"
	cellAtLoad    = "a file has no map while it loads. Ask in an event or a window"
	cellInTown    = "a town has no map. Ask in an event, or in a window of the map"
	nearInHarm    = "this event is asked too often for it. Ask in on_damage or on_second"
	chanceNowhere = "needs a town or a running mission. Call it in an event, or in a window of a town or of the map"
	eventAnswers  = "only an event answers with a change. "
	harmOnly      = "the harm is not dealt yet. Do this in on_damage or on_attack_finished"
	noScreen      = "nothing is on the screen between missions. Keep it with set_state and show it on a page"
	memoryOver    = "the mission is over: this value can only be read"
	hiresBetween  = "only on_between_missions reads and changes the hires"
	mapOver       = "the map is over. Ask in an event of the mission"
	factAnswer    = "tells what happened: return nothing"
	yesNoAnswer   = "return True, False or None without change(...)"
)

// callRules is the one table of what a script may call where. The game and the
// check read it, and a call or a place left out of it fails a test.
var callRules = func() map[string]callRule {
	out := map[string]callRule{}
	add := func(acts actionKind, at [callPlaces]ruling, names ...string) {
		for _, name := range names {
			out[name] = callRule{acts, at}
		}
	}
	ok := ruling{kind: works}
	answer := ruling{kind: answered}
	town := ruling{kind: byGuide}
	no := func(why string) ruling { return ruling{kind: refused, why: why} }
	warn := func(why string) ruling { return ruling{kind: warned, why: why} }
	soft := func(why string) ruling { return ruling{kind: declined, why: why} }
	drawn := ruling{kind: unanswered, why: invalidAnswer}
	still, window, late := no(outsideAction), no(windowOnly), warn(lateEntry)
	noAward, noUnit := no(awardInWindow), warn(eventText+". Tell the player with ui.message")
	noMap, noRelation := soft(unitInEvent), soft(sidesInEvent)
	noUnitHere, noSidesHere := noMap, noRelation
	noneOut := soft(unitOutEvent)
	noneOutHere := noneOut
	noHarm := soft(unitHurtIn)
	noHarmHere := noHarm
	noSpell := soft(spellCastIn)
	noSpellHere := noSpell
	noOrder := soft(orderInEvent)
	noOrderHere := noOrder
	noNear := soft(cellInTown)
	noUnitHere.word, noSidesHere.word, noneOutHere.word, noHarmHere.word = "mods.act.map", "mods.act.map", "mods.act.map", "mods.act.map"
	noSpellHere.word = "mods.act.map"
	noOrderHere.word = "mods.act.map"
	harm, unseen := no(harmOnly), no(noScreen)
	noChance := soft(chanceNowhere)
	noChance.word = "mods.act.chance"
	press := soft(eventAnswers + "Here use ui.set or set_setting")
	fact := soft("this event " + factAnswer + ". Remove change(...)")

	add(noAction, [callPlaces]ruling{atLoad: ok, inDrawing: ok, inTownPress: ok, inMapPress: ok, inMenuPress: ok,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: ok, inBetween: ok},
		"tr", "ui.art", "find_item", "item_rows", "item_tiers", "item_materials", "enchant_choices", "enchanted", "count_item", "has_room",
		"len", "range", "sorted", "min", "max", "fail", "print")
	add(noAction, [callPlaces]ruling{atLoad: no(drawnAtLoad), inDrawing: ok, inTownPress: drawn, inMapPress: drawn, inMenuPress: drawn,
		inFact: window, inAward: window, inQuestion: window, inYesNo: window, inHarm: window, inBetween: unseen},
		"ui.window", "ui.room", "ui.panel", "ui.row", "ui.tabs", "ui.page", "ui.tip", "ui.text", "ui.heading", "ui.value", "ui.progress",
		"ui.picture", "ui.button", "ui.list", "ui.check", "ui.slider", "ui.number", "ui.select", "ui.radio", "ui.field",
		"ui.item", "ui.hero", "ui.spell", "ui.kit")
	add(pageAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: ok, inMenuPress: ok,
		inFact: window, inAward: window, inQuestion: window, inYesNo: window, inHarm: window, inBetween: unseen},
		"ui.message", "ui.close", "ui.open", "ui.set", "ui.reset", "ui.swap", "ui.take")
	add(noAction, [callPlaces]ruling{atLoad: ok, inDrawing: late, inTownPress: late, inMapPress: late, inMenuPress: late,
		inFact: no(lateEntry), inAward: no(lateEntry), inQuestion: no(lateEntry), inYesNo: no(lateEntry), inHarm: no(lateEntry), inBetween: no(lateEntry)},
		"ui.entry", "ui.hud")
	add(townAction, [callPlaces]ruling{atLoad: no(eventText), inDrawing: warn(eventText + ". Write it in the window with ui.text"),
		inTownPress: noUnit, inMapPress: ok, inMenuPress: noUnit, inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: ok, inBetween: unseen},
		"ui.float_text")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: ok, inMenuPress: town,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: harm, inBetween: ok},
		"pay", "modify_skill", "modify_stat", "modify_hp", "modify_mana", "modify_gold", "give_item", "take_item", "give_experience")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: answer, inMenuPress: town,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: harm, inBetween: ok},
		"refuse")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: ok, inMenuPress: town,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: harm, inBetween: ok},
		"enchant_item")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: noMap, inMapPress: ok, inMenuPress: noUnitHere,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: harm, inBetween: no(unitInEvent)},
		"spawn_unit")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: noneOut, inMapPress: ok, inMenuPress: noneOutHere,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: harm, inBetween: no(unitOutEvent)},
		"remove_unit")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: noHarm, inMapPress: ok, inMenuPress: noHarmHere,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: harm, inBetween: no(unitHurtIn)},
		"deal_damage")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: noSpell, inMapPress: ok, inMenuPress: noSpellHere,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: harm, inBetween: no(spellCastIn)},
		"cast_spell")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: noOrder, inMapPress: ok, inMenuPress: noOrderHere,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: harm, inBetween: no(orderInEvent)},
		"order_unit")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: noRelation, inMapPress: ok, inMenuPress: noSidesHere,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: harm, inBetween: no(sidesInEvent)},
		"set_relation")
	noHires := no(hiresBetween)
	add(noAction, [callPlaces]ruling{atLoad: noHires, inDrawing: noHires, inTownPress: noHires, inMapPress: noHires, inMenuPress: noHires,
		inFact: noHires, inAward: noHires, inQuestion: noHires, inYesNo: noHires, inHarm: noHires, inBetween: ok},
		"get_hires")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: noHires, inMapPress: noHires, inMenuPress: noHires,
		inFact: noHires, inAward: noHires, inQuestion: noHires, inYesNo: noHires, inHarm: noHires, inBetween: ok},
		"set_hire", "modify_hire", "remove_hire")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: ok, inMenuPress: noChance,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: ok, inBetween: ok},
		"chance")
	add(noAction, [callPlaces]ruling{atLoad: no(cellAtLoad), inDrawing: ok, inTownPress: warn(cellInTown), inMapPress: ok, inMenuPress: ok,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: ok, inBetween: no(mapOver)},
		"cell", "get_players", "get_relation")
	add(noAction, [callPlaces]ruling{atLoad: no(cellAtLoad), inDrawing: ok, inTownPress: noNear, inMapPress: ok, inMenuPress: noNear,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: no(nearInHarm), inBetween: no(mapOver)},
		"get_units")
	add(liveAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: ok, inMenuPress: town,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: ok, inBetween: ok},
		"set_state", "modify_state")
	add(liveAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: ok, inMenuPress: town,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: harm, inBetween: ok},
		"set_setting")
	add(noAction, [callPlaces]ruling{atLoad: no(needsAward), inDrawing: noAward, inTownPress: noAward, inMapPress: noAward, inMenuPress: noAward,
		inFact: no(needsAward), inAward: ok, inQuestion: no(needsAward), inYesNo: no(needsAward), inHarm: no(needsAward), inBetween: no(needsAward)},
		"current_action")
	add(noAction, [callPlaces]ruling{atLoad: soft(eventAnswers + "Give the first value in settings.toml"),
		inDrawing:   soft(eventAnswers + "Call ui.set from a button handler"),
		inTownPress: press, inMapPress: press, inMenuPress: soft(eventAnswers + "Here use ui.set"),
		inFact: fact, inAward: fact, inQuestion: ok, inYesNo: soft(yesNoAnswer), inHarm: harm, inBetween: fact},
		"change")
	for _, name := range shortNames() {
		out["ui."+name] = out[longName("ui."+name)]
	}
	return out
}()

func callPlaceOf(t *starlark.Thread) callPlace {
	place, _ := t.Local("place").(callPlace)
	return place
}

// ordered reports that call changes the game from a press of a map.
func ordered(call string) bool {
	r := callRules[call]
	return r.acts > pageAction && r.at[inMapPress].kind == works
}

// callHere refuses a call that stops a script where t stands.
func callHere(t *starlark.Thread, call string) error {
	if r := callRules[call].at[callPlaceOf(t)]; r.kind >= warned {
		return errors.New(r.line(call))
	}
	return nil
}
