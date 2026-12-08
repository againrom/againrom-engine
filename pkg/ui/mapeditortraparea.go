package ui

import (
	"encoding/json"
	"fmt"
	"image"
	"strconv"
)

func (e *MapEditor) trapAreaTemplate() (int64, bool) {
	offer := e.castTemplateOffer()
	for _, c := range e.castConstructors() {
		if offer.Templates[c.Value].Target == "" {
			return c.Value, true
		}
	}
	return 0, false
}

func (e *MapEditor) keyTrapArea(string) error {
	if e.pick == pickTrapArea {
		e.leave(leavePick | leaveDrag)
		return nil
	}
	if _, ok := e.trapAreaTemplate(); !ok {
		return nil
	}
	e.leave(leaveDrag | leavePrompt | leavePick | leaveReport | leaveBrush)
	e.armPick(pickTrapArea)
	return nil
}

// trapAreaRecord is the record a trap area over box adds: the first trap
// template, spell and, when powered, power. A record the spell makes
// without a power, a teleport, takes none. False when the map offers no trap
// template.
func (e *MapEditor) trapAreaRecord(box image.Rectangle, spell, power int64, powered bool) (InspectionNewRecord, bool) {
	template, ok := e.trapAreaTemplate()
	if !ok {
		return InspectionNewRecord{}, false
	}
	values := []InspectionFieldValue{{Key: "template", Value: template}, {Key: "spell", Value: spell}}
	if powered {
		values = append(values, InspectionFieldValue{Key: "power", Value: power})
	}
	return InspectionNewRecord{Kind: KindEnchantment, Area: box, Cell: box.Min, HasCell: true, Values: values}, true
}

// trapAreaDrawn fills box with traps of the Traps and spells palette's spell
// and power at once, as one history entry.
func (e *MapEditor) trapAreaDrawn(box image.Rectangle) {
	e.leave(leavePick)
	spell, _, _ := e.castValue("spell")
	power, _, asked := e.castValue("power")
	rec, ok := e.trapAreaRecord(box, spell, power, asked)
	if !ok {
		return
	}
	ch, err := e.commandAddRecord(rec)
	if err != nil {
		e.message = e.editorHostText(err.Error())
		return
	}
	if ch.doc != nil {
		e.selectNewest(KindEnchantment, ch.doc.AddedRecord)
	}
}

// trapAreaOf is add_record's trap area: area as x0,y0,x1,y1 and the values
// spell and power. The power step is asked as the Add window asks it of the
// trap template and the spell: a power it does not ask is refused, and a
// power left out takes the step's default.
func (e *MapEditor) trapAreaOf(area []int, values map[string]json.RawMessage) (InspectionNewRecord, error) {
	box, err := e.boxOf(area)
	if err != nil {
		return InspectionNewRecord{}, err
	}
	template, ok := e.trapAreaTemplate()
	if !ok {
		return InspectionNewRecord{}, fmt.Errorf("this map offers no trap template")
	}
	var spell, power int64
	steps := map[string]*int64{"spell": &spell, "power": &power}
	for key, raw := range values {
		v, ok := steps[key]
		if !ok {
			return InspectionNewRecord{}, fmt.Errorf("an area takes the values spell and power, not %q", key)
		}
		if json.Unmarshal(raw, v) != nil {
			return InspectionNewRecord{}, fmt.Errorf("step %q takes an integer", key)
		}
	}
	if _, ok := values["spell"]; !ok {
		return InspectionNewRecord{}, fmt.Errorf("an area needs the value spell")
	}
	offer, asked := e.castOfferWith("power", func(r *addRun) {
		for i, st := range r.steps {
			switch st.Key {
			case "template":
				r.texts[i] = strconv.FormatInt(template, 10)
			case "spell":
				r.texts[i] = strconv.FormatInt(spell, 10)
			}
		}
	})
	if _, given := values["power"]; given && !asked {
		return InspectionNewRecord{}, fmt.Errorf("spell %d takes no power", spell)
	} else if !given {
		power = offer.Value
	}
	rec, _ := e.trapAreaRecord(box, spell, power, asked)
	return rec, nil
}
