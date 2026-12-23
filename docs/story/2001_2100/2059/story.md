# Health, damage and the other numbers are counted in full at any size

## Result

A warrior of 200 strength has the health, the damage and the to-hit the formulas give, in both games.
No number wraps round to a small or negative one; past two thousand million it stops.
A save that holds a number the original's file cannot hold is written in the extended form and loads back whole.
Where a long number does not fit its place on the character card, it is written short, with a letter for the size.

## Authority

- Owner: health, damage and the rest must be counted properly at any size, for example for a warrior of 200 strength.
- Owner: the caps of the statistics limit potions only; a stored value above them plays, and items add above it.
- Owner: what does not fit the original is not pushed into it, the save goes over to SAVX; this holds for any excess.
- `HERO-HP-005` (High): the original's health maximum is a word.
- `HERO-DAMAGE-022` (High): its damage pair is two bytes.
- `HERO-CAP-015` (High), `R2-ENGINE-290` (High for the arithmetic): the original's caps of a statistic.
- `R2-ENGINE-483`, `R2-ENGINE-478` (High): a second-game creature's pair is two bytes, or both in fifteens.
- DIV-7018: whole numbers. DIV-7019: no ceiling with items. DIV-7020: the save's form. DIV-7021: short numbers.

## Rules

1. When a statistic is of any size, the derive gives what the formulas give and stops at 2147483647.
2. When a statistic stands above a potion's cap, it plays in full, items add to it and a potion leaves it as it is.
3. When a creature row states health or damage past a word, the creature has it and its blow deals it.
4. When a unit has health past a word, a wound and a potion change it by their whole amount.
5. When any number of the state does not fit its SAV field, the save is `.savx`; else its form is as before.
6. When such a save is loaded, the world and the heroes equal the saved ones.
7. When a number does not fit its cell of the character card, it is shortened; one that fits is written in full.
8. When a mod's item states damage, to-hit, defence or absorption up to 1000000000, the file is accepted.
9. When a second-game creature's pair is one the original's code states, the save is `.sav` and LOAD gives it back.
10. When worn pieces or a base and its spread sum past the top, the sum stops there and never turns negative.

## Code

| kind | its one builder | change |
|---|---|---|
| derived values of a Human | `pkg/data/humanderive.go` DeriveHuman | 32-bit results, no cut at 100 |
| wide-to-field step | `pkg/intmath/wide.go`, `pkg/sim/sourcenumbers.go` SetNumber | new: the field's nearest value, the whole number beside it |
| form of a save | `pkg/game/exceedssav.go` exceedsSAV | the one predicate `saveExtOf` asks |
| lift at LOAD | `pkg/sim/currentvalues.go` SourceResidues | also numbers past their field |
| damage bytes of a second-game creature | `pkg/intmath/fifteens.go` InFifteens, FromFifteens | new: `sav` writes and reads the pair by it |
| card value | `pkg/ui/shortnumber.go` panelFitNumbers | new: shortens where the full number does not fit |
| item file bounds | `pkg/mod/items.go`, `pkg/mod/itemrows.go` | wider bounds; a byte for fire and water damage alone |

## Proof

| test | rules |
|---|---|
| `TestDeriveHumanCountsAnyStrength` | 1, 2, 9, 10 |
| `TestAFighterOf200StrengthPlaysSavesAndLoads` | 2, 3, 4, 5, 6, 9, 10 |
| `TestPotionHeadroomUsesClassAndSexCap` | 2 |
| `TestParseItemsRefusalsNameFileAndLine` | 8 |
| three frames of the headless composer, both games | 7 |

Release tests at the release: `TestReleaseModWeaponRowRefusesDamageThatWouldWrapAByte`.

## Open debt

- In an unmodified second game a save of mission 77 is `.savx` while an A_Skeleton.5 is there: with its bow it deals
  202 and 202, which the code cannot state. How the original adds a weapon to a coded pair is Unknown.
- A town save does not notice a mod's hired creature whose damage passes its record; its pair comes back from the row.
