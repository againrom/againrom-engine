package sim

import (
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/intmath"
)

// ActorKind is what a LOAD has to know of an actor beside his record in the
// original's form to have him as the World that wrote the record had him: a
// LOAD binds every actor to his record. The zero value is an actor of the
// World's own whom the record holds whole.
type ActorKind struct {
	// Values are the presence flags of a bound or a joined actor, and the
	// operands of an own one that no record holds. The gains and the room of
	// permanent changes are those of any actor who has gains.
	Values  ActorValues
	Profile CurrentProfileBasis
	// Basis is nil for the basis recordBasis states. The bytes it knows and
	// the record holds are zero in it.
	Basis *NativeActorBasis
	// GeneralSkill and GeneralXP are a Human's trained level and experience
	// of the slot the second game's record gives to the main skill.
	GeneralSkill, GeneralXP int32
	// Book is the form of a book the record states as another: BookLegacy
	// with spells, or a present object without any.
	Book *BookState
	// KindWord is a Human's kind word 0, which LOAD would read out of the
	// record's template word.
	KindWord *uint16
	// Class is the drawn class of an actor the map gives another one than his
	// type, out of which LOAD takes it. A hero's follows his equipment.
	Class *int32
	// Damage is the attack of a Unit no pair of fifteenths states.
	Damage *[2]int32
	// Pieces are the actor's pieces, by their place among the worn and then the
	// carried ones, that are not as his kind has them: those of an own actor
	// leave their weight and operands to the item table (plainPiece), and
	// another's state them, as every record does.
	Pieces                          []int
	NoClass, NoTraining, NoItemWord bool
}

// ActorKindRow is one actor's kind. Recorded is that a LOAD of his record
// gives it without a row.
type ActorKindRow struct {
	ID       EntityID
	Kind     ActorKind
	Recorded bool
}

// Own reports an actor of the World's own, with no arithmetic record.
func (k ActorKind) Own() bool { return k.Values.SourceClass == 0 }

// recordBasis is what a constructor knows of an actor's basis, all of it in
// the record: the base but its last two bytes, the modifier, the body and
// the defence byte the body derives.
var recordBasis = NativeActorBasis{BasePresent: true, BaseKnown: 0x003fffff, ModifierPresent: true, ModifierKnown: ^uint64(0),
	BodyPresent: true, BodyKnown: true, DefencePresent: true, DefenceKnown: 1 << recordDefenceByte}

const recordDefenceByte = 16

// ActorKinds is the kind of every actor of w, in entity order.
func (w *World) ActorKinds() []ActorKindRow {
	out := make([]ActorKindRow, len(w.entities))
	for i := range w.entities {
		out[i] = w.actorKind(i)
	}
	return out
}

func (w *World) actorKind(i int) ActorKindRow {
	e := &w.entities[i]
	now := e.Values()
	k := ActorKind{Profile: e.CurrentProfileBasis, Values: ActorValues{SourceBound: now.SourceBound, LoadPresent: now.LoadPresent,
		MovementPresent: now.MovementPresent, SourceClass: now.SourceClass, EquipmentRuntimePresent: now.EquipmentRuntimePresent}}
	if _, _, held := intmath.InFifteens(e.DamageBase, e.DamageSpread); !held && !e.Humanoid {
		k.Damage = &[2]int32{e.DamageBase, e.DamageSpread}
	}
	if e.Class != int32(uint8(e.TypeID)) && !InPersistBand(e.TypeID) {
		class := e.Class
		k.Class = &class
	}
	k.Pieces = w.oddPieces(i, k.Own())
	if !k.Own() {
		changed := now.PotionStats != [4]int32{}
		if changed {
			k.Values.PotionStats, k.Values.PotionHeadroom = now.PotionStats, now.PotionHeadroom
		}
		return ActorKindRow{ID: e.ID, Kind: k, Recorded: !changed && now.SourceBound && now.LoadPresent && now.MovementPresent &&
			now.EquipmentRuntimePresent && k.Profile == ProfileOriginalCurrent && k.Damage == nil && k.Class == nil && k.Pieces == nil}
	}
	v := &k.Values
	v.PotionStats, v.PotionHeadroom, v.ExtraSpells = now.PotionStats, now.PotionHeadroom, now.ExtraSpells
	v.SpeedSplit, v.MovementFallback, v.Derived = now.SpeedSplit, now.MovementFallback, now.Derived
	k.Basis = w.unrecordedBasis(e)
	switch {
	case e.Book.State == BookLegacy && e.KnownSpells != 0:
		k.Book = new(BookState)
	case e.Book.State == BookAbsent || e.Book.State == BookNativeAbsent:
		absent := BookAbsent
		k.Book = &absent
	}
	if !e.Humanoid {
		return ActorKindRow{ID: e.ID, Kind: k}
	}
	switch {
	case now.ItemSpeed == nil:
		k.NoItemWord = true
	case *now.ItemSpeed != int32(int16(e.SpeedModifierWord())):
		v.ItemSpeed = now.ItemSpeed
	}
	k.GeneralSkill, k.GeneralXP = e.NativeTraining.Levels[0], e.SkillXP[0]
	k.NoClass, k.NoTraining = !e.NativeClass.Present, !e.NativeTraining.Present
	if e.KindWord == 0 {
		k.KindWord = new(uint16)
	}
	return ActorKindRow{ID: e.ID, Kind: k}
}

// unrecordedBasis is e's basis without the values the record holds, nil where
// that is recordBasis. A body past the record's word stays.
func (w *World) unrecordedBasis(e *Entity) *NativeActorBasis {
	b := w.nativeBasisNow(*e)
	for n := range b.Base {
		if b.BaseByteKnown(n) {
			b.Base[n] = 0
		}
	}
	for n := range b.Modifier {
		if b.ModifierByteKnown(n) {
			b.Modifier[n] = 0
		}
	}
	if b.BodyKnown && b.Body == int32(int16(b.Body)) {
		b.Body = 0
	}
	if b.DefenceByteKnown(recordDefenceByte) {
		b.Defence[recordDefenceByte] = 0
	}
	if b == recordBasis {
		return nil
	}
	return &b
}

// recordedBasis is the basis row states, nil for recordBasis, with the values
// source holds.
func recordedBasis(row *NativeActorBasis, source *SourceActor) (NativeActorBasis, error) {
	b := recordBasis
	if row != nil {
		b = *row
	}
	for n := range b.Base {
		if b.BaseByteKnown(n) {
			b.Base[n] = source.Base[n]
		}
	}
	for n := range b.Modifier {
		if b.ModifierByteKnown(n) {
			b.Modifier[n] = source.Modifier[n]
		}
	}
	if b.BodyKnown && b.Body == 0 {
		b.Body = source.Number(NumberBody)
	}
	if b.DefenceByteKnown(recordDefenceByte) {
		b.Defence[recordDefenceByte] = source.Defence[recordDefenceByte]
	}
	return b, b.Validate()
}

// RestoreActorKinds gives each actor of rows, whom LOAD bound to his record,
// the kind he had in the World that wrote the record. A row that does not fit
// refuses all of them and changes nothing.
func (w *World) RestoreActorKinds(rows []ActorKindRow) error {
	at, err := joinActors(w, "actor kinds", rows, func(r ActorKindRow) EntityID { return r.ID })
	if err != nil {
		return err
	}
	next := *w
	next.entities, next.savedObjects = slices.Clone(w.entities), w.savedObjects.Clone()
	next.carried, next.equipment = slices.Clone(w.carried), slices.Clone(w.equipment)
	for k, row := range rows {
		i := at[k]
		e := &next.entities[i]
		if err := e.restoreActorKind(row.Kind); err != nil {
			return fmt.Errorf("sim: the kind of actor %d: %w", row.ID, err)
		}
		// LOAD read the effects while the actor was a record's, whom no floor
		// of speed holds.
		next.markSpeedSlowed(i)
		next.restorePieces(i, row.Kind)
		if c := next.savedObjects.container(next.savedPackOwner(i)); c != nil && c.Present && e.Alive() && !e.ActorLoad.Present {
			c.InsertIndex = next.savedPackIndex(i)
		}
	}
	next.syncConstructedMemberArchives()
	if err := next.validateSavedObjects(); err != nil && w.validateSavedObjects() == nil {
		return err
	}
	*w = next
	return nil
}

func (e *Entity) restoreActorKind(k ActorKind) error {
	if e.SourceBinding.Class == 0 || !e.ActorLoad.Present {
		return fmt.Errorf("no record holds the actor")
	}
	source, v := e.ActorLoad.Source, k.Values
	if k.Own() {
		v.NativeClassPresent = e.Humanoid && !k.NoClass
		if e.ActorLoad.ContainerPresent {
			v.PackIndex = PackIndexOf(e.ActorLoad.InsertIndex)
		}
		if e.Humanoid && v.ItemSpeed == nil && !k.NoItemWord {
			word := int32(int16(binary.LittleEndian.Uint16(source.Modifier[4:])))
			v.ItemSpeed = &word
		}
	} else if k.Basis != nil || k.Book != nil || v.SpeedSplit != nil || v.Derived != nil {
		return fmt.Errorf("a bound actor has values of an own one")
	}
	if err := e.restoreKind(v); err != nil {
		return err
	}
	if k.Own() || v.PotionStats != [4]int32{} {
		e.PotionStats, e.PotionHeadroom = v.PotionStats, v.PotionHeadroom
	}
	e.CurrentProfileBasis = k.Profile
	if k.Own() {
		if err := e.restoreOwnValues(k, &source); err != nil {
			return err
		}
	}
	if k.KindWord != nil {
		e.KindWord = *k.KindWord
	}
	if k.Class != nil {
		e.Class = *k.Class
	}
	if k.Damage != nil {
		e.DamageBase, e.DamageSpread = k.Damage[0], k.Damage[1]
		if !k.Own() {
			e.ActorLoad.Source.SetNumber(NumberDamageBase, e.DamageBase)
			e.ActorLoad.Source.SetNumber(NumberDamageSpread, e.DamageSpread)
		}
	}
	return regenFault(*e)
}

// restoreOwnValues puts on an own actor what his row and the record he was
// bound to, source, state together.
func (e *Entity) restoreOwnValues(k ActorKind, source *SourceActor) (err error) {
	if e.NativeBasis, err = recordedBasis(k.Basis, source); err != nil {
		return err
	}
	e.NativeTraining = NativeTraining{}
	if e.Humanoid {
		e.SkillXP[0] = k.GeneralXP
		if !k.NoTraining {
			e.NativeTraining = NativeTraining{Present: true, Levels: [skillSlots]int32{k.GeneralSkill}}
			for j := 1; j < skillSlots; j++ {
				e.NativeTraining.Levels[j] = int32(int16(binary.LittleEndian.Uint16(source.Base[2+2*j:])))
			}
		}
	}
	switch {
	case k.Book == nil && e.Book.State == BookAbsent, k.Book != nil && *k.Book == BookLegacy:
		e.Book = Spellbook{}
	case k.Book != nil && *k.Book == BookAbsent:
		e.Book = Spellbook{State: BookAbsent}
	case k.Book != nil:
		return fmt.Errorf("invalid form of a book")
	}
	if e.Book, e.KnownSpells, err = RestoreBookMode(e.Book, e.KnownSpells, BookPresent, nil, k.Values.ExtraSpells); err != nil {
		return err
	}
	e.Derived = DerivedWords{}
	if d := k.Values.Derived; d != nil {
		if !d.Present || !e.nativeHumanoid() {
			return fmt.Errorf("derived words lack a native Human")
		}
		e.Derived = *d
	}
	return nil
}
