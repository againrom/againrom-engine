package sim

import (
	"slices"
	"strings"
)

// pickupScrolls are the texts the Russian server looks for anywhere in the
// name of a picked up item in deathmatch and teamplay (R2-ENGINE-4566,
// R2-ENGINE-5615). A SuperScroll of the same spell holds them too.
var pickupScrolls = [...]string{"Scroll Protection", "Scroll Bless", "Scroll Shield", "Scroll Haste", "Scroll Invisibility"}

// sessionSackScrolls are the items the session sack pass draws from outside
// cooperative play (R2-ENGINE-5621).
var sessionSackScrolls = [...]string{"SuperScroll Teleport", "SuperScroll Fire Wall", "SuperScroll Poison Cloud", "SuperScroll Stone Curse", "SuperScroll Prismatic Spray"}

const (
	// questMetaName starts the name of an item that raises the skills; the
	// digit after it times questMetaStep is the rise, up to questMetaCap
	// (R2-ENGINE-4566).
	questMetaName = "Quest Meta"
	questMetaStep = 5
	questMetaCap  = 100
)

// questMetaRise is the skill rise of an item named Quest Meta and a digit.
func questMetaRise(name string) (int32, bool) {
	digit, ok := strings.CutPrefix(name, questMetaName)
	if !ok || digit == "" || digit[0] < '0' || digit[0] > '9' {
		return 0, false
	}
	return int32(digit[0]-'0') * questMetaStep, true
}

// sackActs is the entries of a sack's items that act on the unit taking the
// sack instead of staying in his bag: the equal units of one item are one
// entry of the original's list and act once.
func (w *World) sackActs(items []ItemInstance) []ItemStack {
	name := w.innMap.Rewards.Name
	if !w.build.SessionPickupActs || !w.build.SessionMap || !w.build.GameType.versus() || name == nil {
		return nil
	}
	var picked []ItemInstance
	for _, item := range items {
		text := name(item.Code)
		_, meta := questMetaRise(text)
		_, rune := w.runeTeam(item.Code)
		if !meta && !rune && !slices.ContainsFunc(pickupScrolls[:], func(s string) bool { return strings.Contains(text, s) }) {
			continue
		}
		picked = append(picked, item)
	}
	var acts []ItemStack
	for _, group := range PackElements(picked, w.SpellGame()) {
		acts = append(acts, StackItem(group[0], uint32(len(group))))
	}
	return acts
}

// applySackActs uses up the entries sackActs answered, whose units the take
// has just put in the taker's bag: a scroll casts its spell on him at the
// power of its record unless his player carries a rune, a Quest Meta item
// raises his skills, and a rune goes home or makes him its carrier.
func (w *World) applySackActs(taker EntityID, acts []ItemStack) {
	for _, act := range acts {
		i := indexOfEntity(w.entities, taker)
		if i < 0 {
			return
		}
		for range act.Count {
			k := len(w.carried[i]) - 1
			for ; k >= 0 && !CanMergeItemValues(w.carried[i][k].ItemInstance, act.ItemInstance, w.SpellGame()); k-- {
			}
			if k < 0 || !w.consumeCarriedUnit(i, k) {
				return
			}
		}
		if rise, ok := questMetaRise(w.innMap.Rewards.Name(act.Code)); ok {
			w.raiseSkills(i, rise)
			continue
		}
		if team, ok := w.runeTeam(act.Code); ok {
			w.takeRune(i, team)
			continue
		}
		if w.hasRunes() && w.carriesRune(w.entities[i].Owner) {
			continue
		}
		id, power, _ := itemCastSpell(act.Instance())
		rule, ok := w.findSpell(uint32(id))
		if !ok || !spellApplicable(rule) {
			continue
		}
		rule.itemCast = true
		if w.ordinaryEffectPayload(i, i, rule, power.Signed) {
			w.markSpellEffect(i, rule.ID)
		}
	}
}

// raiseSkills adds rise to each of the five trained skills of entity i, up to
// questMetaCap, and sets each skill's experience to its level's threshold.
func (w *World) raiseSkills(i int, rise int32) {
	e := &w.entities[i]
	sum := uint32(0)
	for slot := int32(1); slot < skillSlots; slot++ {
		level := min(w.trainedSkill(i, slot)+rise, questMetaCap)
		e.SkillXP[slot] = w.rules.SkillXP(level)
		sum += uint32(e.SkillXP[slot])
		if s := &e.ActorLoad.Source; s.Class == 2 {
			s.SkillXP[slot] = uint32(e.SkillXP[slot])
		}
		w.writeTrainedSkill(i, e, slot, level)
	}
	if e.ActorLoad.Source.Class == 2 {
		e.ActorLoad.Source.Experience = sum
	}
	if e.NativeBasis.ScalarIsKnown(ScalarU130) {
		e.NativeBasis.Scalars[ScalarU130] = sum
	}
	RefreshBook(w.rules, e, w.spells)
	w.refreshSavedBookRoots(i)
}

// sessionScrollSack adds the one-item sack of the session pass outside
// cooperative play. The cell is drawn first and can refuse the sack; no other
// cell is drawn then (R2-ENGINE-4447, R2-ENGINE-5621).
func (w *World) sessionScrollSack() {
	x, y := w.sessionSackCell()
	name := sessionSackScrolls[w.uniform(int32(len(sessionSackScrolls)-1))]
	if w.innMap.Rewards.Named == nil {
		return
	}
	if item, ok := w.innMap.Rewards.Named(name); ok && w.sessionSackPlace(x, y) {
		w.pourSack(x, y, 0, []ItemInstance{item})
	}
}
