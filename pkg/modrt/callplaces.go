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
	inMapPress
	inMenuPress
	// inFact is an event that only tells what happened.
	inFact
	inAward
	// inQuestion is an event whose answer may carry change(...).
	inQuestion
	inYesNo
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
	// byGuide needs the town: the guide says so and the game tells the player.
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
}

func (r ruling) line(call string) string { return call + ": " + r.why }

type callRule struct {
	acts actionKind
	at   [callPlaces]ruling
}

const (
	outsideAction  = "Drawing and loading change nothing. Call this from a function the game runs for an action, such as on_press."
	needsAward     = "needs this on_experience event"
	awardInWindow  = "passes on the award of an on_experience event. A window has none"
	lateEntry      = "register in the main file at load"
	windowOnly     = "a window does this, not an event. Show a line above a unit with ui.float_text."
	drawnAtLoad    = "a window draws this. Call it from the function given to ui.entry or ui.hud"
	eventText      = "only in an event of a mission"
	invalidAnswer  = "expected None, close, set, reset, swap, take or open in this place"
	unitInEvent    = "only an event of a mission puts a unit on the map"
	sidesInEvent   = "only an event of a mission changes a relation"
	cellAtLoad     = "a file has no map while it loads. Ask in an event or a window"
	cellInTown     = "a town has no map. Ask in an event, or in a window of the map"
	enchantInEvent = "a worn piece keeps its make while a mission runs. Call this from a button in town"
	eventAnswers   = "only an event answers with a change. "
	factAnswer     = "tells what happened: return nothing"
	yesNoAnswer    = "return True, False or None without change(...)"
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
	town := ruling{kind: byGuide}
	no := func(why string) ruling { return ruling{refused, why} }
	warn := func(why string) ruling { return ruling{warned, why} }
	soft := func(why string) ruling { return ruling{declined, why} }
	drawn := ruling{unanswered, invalidAnswer}
	still, window, late := no(outsideAction), no(windowOnly), warn(lateEntry)
	noAward, noUnit := no(awardInWindow), warn(eventText+". Tell the player with ui.message")
	enchanting, noMap, noRelation := soft(enchantInEvent), soft(unitInEvent), soft(sidesInEvent)
	press := soft(eventAnswers + "Here use ui.set, or set_setting in town")
	fact := soft("this event " + factAnswer + ". Remove change(...)")

	add(noAction, [callPlaces]ruling{atLoad: ok, inDrawing: ok, inTownPress: ok, inMapPress: ok, inMenuPress: ok,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok},
		"tr", "ui.art", "find_item", "item_rows", "item_tiers", "item_materials", "enchant_choices", "enchanted", "count_item",
		"len", "range", "sorted", "min", "max", "fail")
	add(noAction, [callPlaces]ruling{atLoad: no(drawnAtLoad), inDrawing: ok, inTownPress: drawn, inMapPress: drawn, inMenuPress: drawn,
		inFact: window, inAward: window, inQuestion: window, inYesNo: window},
		"ui.window", "ui.room", "ui.panel", "ui.row", "ui.tabs", "ui.page", "ui.tip", "ui.text", "ui.heading", "ui.value", "ui.progress",
		"ui.picture", "ui.button", "ui.list", "ui.check", "ui.slider", "ui.number", "ui.select", "ui.radio", "ui.field",
		"ui.item", "ui.hero", "ui.spell", "ui.kit")
	add(pageAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: ok, inMenuPress: ok,
		inFact: window, inAward: window, inQuestion: window, inYesNo: window},
		"ui.message", "ui.close", "ui.open", "ui.set", "ui.reset", "ui.swap", "ui.take")
	add(noAction, [callPlaces]ruling{atLoad: ok, inDrawing: late, inTownPress: late, inMapPress: late, inMenuPress: late,
		inFact: no(lateEntry), inAward: no(lateEntry), inQuestion: no(lateEntry), inYesNo: no(lateEntry)},
		"ui.entry", "ui.hud")
	add(noAction, [callPlaces]ruling{atLoad: no(eventText), inDrawing: warn(eventText + ". Write it in the window with ui.text"),
		inTownPress: noUnit, inMapPress: noUnit, inMenuPress: noUnit, inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok},
		"ui.float_text")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: town, inMenuPress: town,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok},
		"pay", "modify_skill", "modify_stat", "modify_hp", "modify_mana", "modify_gold", "give_item", "refuse", "give_experience")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: town, inMenuPress: town,
		inFact: enchanting, inAward: enchanting, inQuestion: enchanting, inYesNo: enchanting},
		"enchant_item")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: noMap, inMapPress: noMap, inMenuPress: noMap,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok},
		"spawn_unit")
	add(townAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: noRelation, inMapPress: noRelation, inMenuPress: noRelation,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok},
		"set_relation")
	add(noAction, [callPlaces]ruling{atLoad: no(cellAtLoad), inDrawing: ok, inTownPress: warn(cellInTown), inMapPress: ok, inMenuPress: ok,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok},
		"cell", "get_players", "get_relation")
	add(liveAction, [callPlaces]ruling{atLoad: still, inDrawing: still, inTownPress: ok, inMapPress: town, inMenuPress: town,
		inFact: ok, inAward: ok, inQuestion: ok, inYesNo: ok},
		"set_state", "modify_state", "set_setting")
	add(noAction, [callPlaces]ruling{atLoad: no(needsAward), inDrawing: noAward, inTownPress: noAward, inMapPress: noAward, inMenuPress: noAward,
		inFact: no(needsAward), inAward: ok, inQuestion: no(needsAward), inYesNo: no(needsAward)},
		"current_action")
	add(noAction, [callPlaces]ruling{atLoad: soft(eventAnswers + "Give the first value in settings.toml"),
		inDrawing:   soft(eventAnswers + "Call ui.set from a button handler"),
		inTownPress: press, inMapPress: press, inMenuPress: press,
		inFact: fact, inAward: fact, inQuestion: ok, inYesNo: soft(yesNoAnswer)},
		"change")
	return out
}()

// callHere refuses a call that stops a script where t stands.
func callHere(t *starlark.Thread, call string) error {
	place, _ := t.Local("place").(callPlace)
	if r := callRules[call].at[place]; r.kind >= warned {
		return errors.New(r.line(call))
	}
	return nil
}
