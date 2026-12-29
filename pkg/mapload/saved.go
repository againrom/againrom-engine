package mapload

// Saved holds current pools and periods from a save or a town change.
// A nil record uses the member's spawn values.
type Saved struct {
	// A town leaves Cell and MapUnitID empty for the next drop.
	Cell Cell

	// Each current value travels with its maximum.
	HP, MaxHP     int32
	Mana, MaxMana int32

	// HealthRegenPeriod and ManaRegenPeriod are the two periods the file
	// holds. They are the base constructor's own 100 and 50 on every record
	// measured, which is the same pair data.UnitDefaults() answers, so
	// carrying them changes no world today — they are carried because the
	// file states them and a later save need not.
	HealthRegenPeriod, ManaRegenPeriod int32

	// MapUnitID is the map record's own identifier word this character was
	// placed from, and zero for a character the map never placed.
	//
	// IT IS HERE SO THE SCRIPT CAN STILL NAME HIM. A character the player took
	// into his own group keeps that id, and the resume WITHDRAWS the map's
	// record so one person does not become two entities. A map's type-7 script
	// names a placed unit by exactly this word, so without this the reference
	// would resolve to no entity at all — and an unresolved check writes no
	// register, leaving a zero that a proximity comparison satisfies.
	// ScriptUnits reads it and binds the id to the entity this member became.
	MapUnitID uint16
}
