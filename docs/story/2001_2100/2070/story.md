# Spell power up to 255 in traps, weapons and scrolls

## Result

A map maker can set the power of a spell from 0 to 255 for a trap, a trap area, a unit's own spell, a casting
structure, a weapon, a staff and a scroll, in both games. Every power above 100 works: damage, healing, protection,
length and reach grow by the spell's own rule and 255 is never weaker than 254, save for a blessed caster of the
second game's deathmatch. The shipped maps play as in the original, and the item card and the price follow the power.

## Authority

- Owner: traps, spells put into weapons, and scrolls if possible, take magic levels up to 255 at least.
- `DIV-7071`: what a trap or casting structure above 100 does in the first game, against `MAGIC-862`, `AI-618`.
- `DIV-7072`: a duration past 16 bits, against `R2-ENGINE-4046`.
- `DIV-7073`: a price past 32 bits, against `R2-ENGINE-2336` and `R2-ENGINE-4299`.
- `DIV-4046`, `DIV-3002` and `DIV-2224` are widened.

## Rules

1. Every editor route takes power 0..255 for the five kinds of record and refuses a larger one, naming the range.
2. A record that holds another value opens and saves unchanged until its power is set. One held at 100 shows 100 and
   the number the map states.
3. In the first game the editor marks the record of a trap or casting structure when a number above 100 is
   typed, the stated number too, and it casts whole.
4. A first-game trap or casting structure above 100 without the mark casts at 100, after a LOAD too.
5. The second game has no such cap and writes no mark.
6. No value of a spell falls when its power rises by one, from 0 to 255, in either game. One exception: a
   blessed caster's pair in the second game's deathmatch is four times as large in 8 bits (`R2-ENGINE-4264`).
7. A trap, a blow and a scroll of one power deal what the spell's table says at that power.
8. A damage pair above a byte stays whole; a duration stops at 65535.
9. A mission saved while a cast with such a pair is in flight is SAVX.
10. The item card states the damage at the item's power, and the item's price is never negative.

## Code

| kind | its one builder | change |
|---|---|---|
| power range of the editor | `pkg/mapedit/enchantment.go` SpellPowerMax | one constant for every power field |
| cell spell power word | `pkg/formats/alm/enchantment.go` CellPowerOf, HeldPowerOf | reads the mark and the hold |
| power of a map's caster | `pkg/sim/buildingcaster.go` mapCastPower | the cap, for traps and casting structures |
| damage pair | `pkg/sim/spellrow.go` damageUnder | whole for every column and table |
| duration | `pkg/sim/spellvalues.go` lastingTicks | one ceiling for both games |
| SAVX question | `pkg/game/exceedssav.go` exceeds | asks a cast in flight |
| item price | `pkg/shopstock/price.go` EffectsPrice | one sum for both games |

## Proof

| test | rules |
|---|---|
| `TestEverySpellGrowsToPower255ByTrapBlowAndScroll` | 4, 5, 6, 7, 8 |
| `TestReleaseSpellPower255OfAModPlaysSavesAndLoads` | 1, 3, 4, 7, 10 |
| `TestEditorCastingStructureFieldsStopAt255` | 1, 3 |
| `TestEditorCellSpellsBindByIdAlone` | 2, 3 |
| `TestModDamageColumnsKeepWholeRecordAndLandedEndpoints` | 8 |
| `TestModDamageQueuedPointKeepsWholeLiveAndAfterLoad` | 8, 9 |
| `TestEffectsPriceMatchesBothGamesRows` | 10 |

Release tests at the release: `TestReleaseSpellPower255OfAModPlaysSavesAndLoads`.

## Open debt

- none
