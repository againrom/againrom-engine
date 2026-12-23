# A weapon that poisons

## Result

A map maker can make a weapon that poisons the one it wounds, with no cloud on the ground. The poison is the one the
Poison Cloud leaves on a unit: it takes health for some seconds, less from a unit protected from water. Nobody beside
the struck one suffers, and neither does the wielder. The item card says how much health is lost and for how long.
A weapon with the plain Poison Cloud still lays the cloud, and both cost the same at the same power. The weapon is made
on a map of the first game: the recipe of an item on a second-game map has no spell field yet.

## Authority

- Owner: a weapon can be given the poisoning effect that the poison cloud puts on.
- Owner: what does not fit the original's file is not pushed into it.
- `DIV-7054`: the difference from the original, whose record is `ITEM-CASTLINK-076`.

## Rules

1. When a blow or shot of a poisoned weapon wounds, the struck unit alone is poisoned; no cloud appears.
2. A miss, a stopped blow and a killing blow poison nobody.
3. The poison takes the cloud's health each pulse, less by the protection from Water, for the cloud's own time.
4. A second dose follows the game's rule: the first game renews the time, the second keeps the larger numbers.
5. The wielder has the credit of a kill by the poison, and the experience his game pays for a spell's damage.
6. A mage strikes with such a weapon, and his blow poisons.
7. The poisoned unit is drawn and heard as one poisoned by a cloud; no cast is drawn or heard.
8. The editor offers the poison beside Poison Cloud in a weapon's spell list and asks to extend an original map.
9. The item card states the health a pulse takes, the time and that no cloud is laid.
10. SAVE and LOAD keep the weapon in hand and pack and the running poison; the save is an SAVX, the map an ALMX.
11. Two machines of a network game agree on it.
12. The weapon costs what it costs with Poison Cloud at that power, by the game's own formula.
13. A character file holds the weapon without the poison, at a plain weapon's price.
14. The carry of the running game keeps the poison for the next map.

## Code

| kind | its one builder | change |
|---|---|---|
| cast operand of an item | `pkg/shopstock/operand.go` CastSpell | the mark, held and read here; the price asks it |
| weapon spell landing | `pkg/sim/spell.go` landWeaponSpell | lands the pulse of the area on the struck unit |
| spell arm | `pkg/sim/spellarms.go` spellArm | `struckAlone`, set for Poison Cloud |
| spell choice of a recipe | `pkg/game/mapinspectionitemrecipe.go` itemSpellChoices | a second row of the spell |
| refusal of an original map | `pkg/game/mapinspectionscriptform.go` originalRefusal | asks for the mark too |
| character file of a session | `pkg/game/mapsession.go` writeSession | the file without the poison, the carry with it |
| extension of a save | `pkg/game/savestore.go` saveExtOf | asks for the mark too |
| item card | `pkg/game/iteminfo.go` castWeaponInfoLines | damage, duration and one line |

## Proof

| test | rules |
|---|---|
| `TestAStruckWeaponPoisonsTheOneItWoundsAlone` | 1, 2, 3, 4, 5, 6, 7, 12 |
| `TestReleaseWeaponSpellsOfAModPlaySaveAndLoad` | 1, 3, 8, 9, 10, 11, 12, 13, 14 |

Release tests at the release: `TestReleaseWeaponSpellsOfAModPlaySaveAndLoad`.

## Open debt

- A character file of a network game keeps the weapon without its poison; it waits for an owner word. A game of two
  builds both heroes from the files, so there the poison is gone on the next map.
- The recipe of an item on a second-game map has no spell field.
