package sim

import (
	"encoding/binary"
	"fmt"
)

// DerivedWords are the defence, absorption, skills and protections a Human's
// derivation gave, kept while his map record's own values or a script's stand
// over them. His next derive puts them back (UNIT-321, UNIT-351, UNIT-352,
// UNIT-786, R2-ENGINE-7100). A creature's derive writes none of these words, so
// it never holds any.
type DerivedWords struct {
	Present             bool
	Defence, Absorption int32
	Skill               [skillSlots]int32
	Protection          [5]int32
}

// holdDerived keeps a native Human's present words as the derived ones before
// a script stores over them. A body's defence is half of the derived one.
func (e *Entity) holdDerived() {
	if !e.nativeHumanoid() || e.Derived.Present {
		return
	}
	e.Derived = DerivedWords{Present: true, Defence: e.Defence, Absorption: e.Absorption, Skill: e.Skill, Protection: e.Protection}
	if !e.Alive() && e.Decay != DecayNone {
		e.Derived.Defence = doubledDefence(e.Defence)
	}
}

// takeDerived ends the values that stand over e's derived words and reports
// whether any stood. A body keeps half of the derived defence, as after its
// fall.
func (e *Entity) takeDerived() bool {
	d := e.Derived
	if !d.Present {
		return false
	}
	e.Derived = DerivedWords{}
	e.Defence, e.Absorption, e.Skill, e.Protection = d.Defence, d.Absorption, d.Skill, d.Protection
	if !e.Alive() && e.Decay != DecayNone {
		e.Defence = halvedDefence(e.Defence)
	}
	return true
}

// Rederived is the definition of an actor whose map record's values have
// ended: the derived words are its own.
func (d ActorDefinition) Rederived() ActorDefinition {
	if v := d.Derived; v.Present {
		d.Defence, d.Absorption, d.Skill, d.Protection = v.Defence, v.Absorption, v.Skill, v.Protection
		d.Derived = DerivedWords{}
	}
	return d
}

// deriveAuthored is the derive that ends a map's and a script's values on entity i;
// the reach its book caches follows the skills.
func (w *World) deriveAuthored(i int) {
	if w.entities[i].takeDerived() {
		RefreshBook(w.rules, &w.entities[i], w.spells)
		w.refreshSavedBookRoots(i)
	}
}

// deriveOnLoadStep derives entity i where its load moved the whole quotient by
// its capacity from load's; no other load change does (UNIT-351).
func (w *World) deriveOnLoadStep(i int, load int32) {
	if e := &w.entities[i]; e.Capacity != 0 && load/e.Capacity != e.Load/e.Capacity {
		w.deriveAuthored(i)
	}
}

// derivedWordsFormVersion carries the derived words of each placed Human whose
// map record's values still stand. A World without one writes no form and
// keeps its bytes.
const derivedWordsFormVersion byte = 162

// derivedWordsRecordLen is one record: the entity id and the thirteen words.
const derivedWordsRecordLen = 4 + 4*(2+skillSlots+5)

func (d *DerivedWords) words() []*int32 {
	r := []*int32{&d.Defence, &d.Absorption}
	for i := range d.Skill {
		r = append(r, &d.Skill[i])
	}
	for i := range d.Protection {
		r = append(r, &d.Protection[i])
	}
	return r
}

func (w *World) appendDerivedWords(b []byte) []byte {
	ws := beginWrapper(b)
	for i := range w.entities {
		e := &w.entities[i]
		if !e.Derived.Present {
			continue
		}
		b = binary.LittleEndian.AppendUint32(b, uint32(e.ID))
		d := e.Derived
		for _, v := range d.words() {
			b = binary.LittleEndian.AppendUint32(b, uint32(*v))
		}
	}
	if len(b) == ws.at {
		return b
	}
	return endWrapper(b, ws, derivedWordsFormVersion)
}

func (w *World) unmarshalDerivedWords(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed derived words section") }
	env, ok := readWrapper(data, derivedWordsFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) == 0 || len(s)%derivedWordsRecordLen != 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	entities := append([]Entity(nil), next.entities...)
	last := -1
	for ; len(s) > 0; s = s[derivedWordsRecordLen:] {
		i := indexOfEntity(entities, EntityID(binary.LittleEndian.Uint32(s)))
		if i <= last || !entities[i].nativeHumanoid() {
			return fail()
		}
		d := &entities[i].Derived
		d.Present = true
		for k, v := range d.words() {
			*v = int32(binary.LittleEndian.Uint32(s[4+4*k:]))
		}
		last = i
	}
	next.entities = entities
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
