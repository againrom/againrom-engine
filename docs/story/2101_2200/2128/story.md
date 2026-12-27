# Enemies and placed persons wear added clothing

## Result

A person placed on a map, an enemy and a hired creature wear a thing on a place a mod added.
It protects them, weighs, works its magic and shows on their portrait.
It falls when they die, a saved game keeps it, and a player who joins sees the same.
The map maker chooses it in the person's card of the editor.

## Authority

- Owner: «Доделывай места для одежды».
- The wear-slot decision puts placed persons and enemies after the party, with the same worn list.
- DIV-1870, DIV-1871 and DIV-1872 cover the extension.

## Rules

1. A thing of an added place goes to its place, never to armour or a shield of its row.
2. The class gate is the armour's. A later item of a place puts the earlier one in the bag.
3. A creature wears one when a unit template gives it; a creature without worn things stays without.
4. Defence, absorption, weight and magic count as for a thing of the twelve places.
5. It falls at death with the rest; a removed body, an Outpost member and a created creature keep it.
6. A save is the truth: a loaded actor wears what the save names, whatever its row says.
7. A person's card offers each added place of the mod and the mods it needs; a creature's, none.
8. The map holds a chosen thing as a worn item of the person's own list; no extra file.
9. A game without such a mod keeps its bytes.
10. A joining player takes it all from the World form, a removed body included.

## Code

| kind | its one builder | change |
|---|---|---|
| row dress | `wearRowCells` | returns the added places; party, joiner, person and creature read it |
| placed actor | `fromALMRoster`, `blockFor`, `siegeDefinition`, `ReceiveStockItem` | fold them; a worn map item goes to its place |
| worn set | `World.SetPositions` | created, raised, summoned and returning actors get their places |
| dead body | `bodyHoldings`, `DeadBody`, `RestoreBodyPositions` | keeps them beside the twelve |
| save | `markedPositions`, `restoreWorldPositions` | marks actors and bodies; applies the party marks to the current party, then the rest |
| editor card | `equipmentFields`, `setEquipment` | a field for each added place |

## Proof

| test | rules |
|---|---|
| `TestEditorCardDressesAPlacedPersonInAddedPlaces` | 1, 2, 4, 7, 8 |
| `TestReleaseModLayersOnPlacedPeople` | 1, 3, 4, 5, 6 |
| `TestDeadBodyKeepsDepartedContents` | 5, 10 |
| `TestPartyMemberBytesNameNoPositionsWithoutAMod` | 9 |

Release tests at the release: `TestReleaseModLayersOnPlacedPeople`.

## Open debt

- A speaker drawn from a row alone, with no actor on the map, shows the twelve places.
- A second-game mod with added places has no committed test.
- A row has one shield cell, so it cannot name both a shield and a `slot = "shield"` thing of an added place.
