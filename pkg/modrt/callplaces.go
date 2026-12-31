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
	eventText     = "only in an event of a mission"
	invalidAnswer = "expected None, close, set, reset, swap, take or open in this place"
	unitInEvent   = "only an event of a mission puts a unit on the map"
	sidesInEvent  = "only an event of a mission changes a relation"
	cellAtLoad    = "a file has no map while it loads. Ask in an event or a window"
	cellInTown    = "a town has no map. Ask in an event, or in a window of the map"
	chanceNowhere = "needs a running mission. Call it in an event, or in a window of the map"
	enchantInTown = "a worn piece keeps its make while a mission runs. Call this from a button in town"
	eventAnswers  = "only an event answers with a change. "
	harmOnly      = "the harm is not dealt yet. Do this in on_damage or on_attack_finished"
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
	enchanting, noMap, noRelation := soft(enchantInTown), soft(unitInEvent), soft(sidesInEvent)
	mapEnchanting, noUnitHere, noSidesHere := enchanting, noMap, noRelation
	mapEnchanting.word, noUnitHere.word, noSidesHere.word = "mods.act.enchant_map", "mods.act.event", "mods.act.event"
	harm := no(harmOnly)
	noChance := soft(chanceNowhere)
	noChance.word = "mods.act.chance"
	press := soft(eventAnswers + "Here use ui.set or set_setting")
	fact := soft("this event " + factAnswer + ". Remove change(...)")

	add(noAction, [callPlaces]ruling{atLoad: ok, inDrawing: ok, inTownPress: ok, inMapPress: ok, inMenuPress: ok,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: ok},
		"tr", "ui.art", "find_item", "item_rows", "item_tiers", "item_materials", "enchant_choices", "enchanted", "count_item",
		"len", "range", "sorted", "min", "max", "fail")
	add(noAction, [callPlaces]ruling{atLoad: no(drawnAtLoad), inDrawing: ok, inTownPress: drawn, inMapPress: drawn, inMenuPress: drawn,
		inFact: window, inAward: window, inQuestion: window, inYesNo: window, inHarm: window},
		"ui.window", "ui.room", "ui.panel", "ui.row", "ui.tabs", "ui.page", "ui.tip", "ui.text", "ui.heading", "ui.value", "ui.progress",
		"ui.picture", "ui.button", "ui.list", "ui.check", "ui.slider", "ui.number", "ui.select", "ui.radio", "ui.field",
		"ui.item", "ui.hero", "ui.spell", "ui.kit")
	add(pageAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: ok, inMenuPress: ok,
		inFact: window, inAward: window, inQuestion: window, inYesNo: window, inHarm: window},
		"ui.message", "ui.close", "ui.open", "ui.set", "ui.reset", "ui.swap", "ui.take")
	add(noAction, [callPlaces]ruling{atLoad: ok, inDrawing: late, inTownPress: late, inMapPress: late, inMenuPress: late,
		inFact: no(lateEntry), inAward: no(lateEntry), inQuestion: no(lateEntry), inYesNo: no(lateEntry), inHarm: no(lateEntry)},
		"ui.entry", "ui.hud")
	add(noAction, [callPlaces]ruling{atLoad: no(eventText), inDrawing: warn(eventText + ". Write it in the window with ui.text"),
		inTownPress: noUnit, inMapPress: noUnit, inMenuPress: noUnit, inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: ok},
		"ui.float_text")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: ok, inMenuPress: town,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: harm},
		"pay", "modify_skill", "modify_stat", "modify_hp", "modify_mana", "modify_gold", "give_item", "give_experience")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: answer, inMenuPress: town,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: harm},
		"refuse")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: mapEnchanting, inMenuPress: town,
		inFact: enchanting, inAward: enchanting, inQuestion: enchanting, inYesNo: enchanting, inHarm: harm},
		"enchant_item")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: noMap, inMapPress: noUnitHere, inMenuPress: noUnitHere,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: harm},
		"spawn_unit")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: noRelation, inMapPress: noSidesHere, inMenuPress: noSidesHere,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: harm},
		"set_relation")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: noChance, inMapPress: ok, inMenuPress: noChance,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: ok},
		"chance")
	add(noAction, [callPlaces]ruling{atLoad: no(cellAtLoad), inDrawing: ok, inTownPress: warn(cellInTown), inMapPress: ok, inMenuPress: ok,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: ok},
		"cell", "get_players", "get_relation")
	add(liveAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: ok, inMenuPress: town,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: ok},
		"set_state", "modify_state")
	add(liveAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: ok, inMenuPress: town,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok, inHarm: harm},
		"set_setting")
	add(noAction, [callPlaces]ruling{atLoad: no(needsAward), inDrawing: noAward, inTownPress: noAward, inMapPress: noAward, inMenuPress: noAward,
		inFact: no(needsAward), inAward: ok, inQuestion: no(needsAward), inYesNo: no(needsAward), inHarm: no(needsAward)},
		"current_action")
	add(noAction, [callPlaces]ruling{atLoad: soft(eventAnswers + "Give the first value in settings.toml"),
		inDrawing:   soft(eventAnswers + "Call ui.set from a button handler"),
		inTownPress: press, inMapPress: press, inMenuPress: soft(eventAnswers + "Here use ui.set"),
		inFact: fact, inAward: fact, inQuestion: ok, inYesNo: soft(yesNoAnswer), inHarm: harm},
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
