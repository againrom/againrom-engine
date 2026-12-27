# Party wear positions

## Result

A hero or companion wears one item in each added position.
Putting it on takes it from the pack and applies its weight, protection and magic.
Both games show the item on the doll and give it a cell even when another item covers it.
The twelve original places keep their numbers.
The editor adds positions, changes their drawing order and assigns items to them.

## Authority

- Owner on both games, «тогда и магия просто считается по всем позициям и все».
- Owner chose named positions for party members, the original map appearance and SAVX for extended state.
- Owner retired layer and anchor without conversion. DIV-1870, DIV-1871 and DIV-1872 cover the extension.

## Rules

1. Visit the twelve places including holes, then occupied positions in catalogue order. Each position holds one item.
2. Count the weight once. Sum armour and shield protection. Apply magic in worn order for the class.
3. Putting on, taking off and trading move a unit. Undress stops on death. Loot starts with the second hand.
4. The fighter wears trousers under boots and a gambeson under lower armour. The mage wears it under the robe.
5. Worn cells and pixels share the slot in E, shop, inn, portraits and talks. The map figure keeps its look.
6. Only a filled position needs SAVX. Characters and peers keep the item. An object worn twice stays one.
7. Mods can use underwear, trousers, gambeson and cloak or define a key with two names and two drawing steps.
8. Check refuses layer and anchor. A placed dress skips a party position. A missing mod follows the mod mark rule.
9. The editor offers the common positions, writes overrides and refuses to remove a position in use.

## Code

| kind | its one builder | change |
|---|---|---|
| worn set | `sim.Worn` over `wornInOrder` | include the keyed items after the fixed places |
| combat, removal | `FoldWear`, `wornWeight`, `undress`, `dropTerminalLoot` | apply position items, move them off |
| wear | `equip`, `sourceAttach`, `sourceRemove`, `wearNative` | the transfers of the twelve places address an added one |
| trade, party gear | `commitMissionWorn`, `WearCarried`, `WearRowPositions` | move one instance; a granted item enters its position |
| doll | `composeFigure`, `figureKey`, `dollSlotAt`, `WornGoods` | paint by class and match cells to pixels |
| mod items | `pageRows`, `writeItems`, `ParseItems`, `Merge`, `setModItems` | edit and resolve positions on rows and pairs |
| item object | `wearItem`, `clearWorn`, `addPositions` | a worn occurrence is a session root in the World and an `added` edge in the town |
| World form, save | `formWrappers`, `markDocumentForMods`, `applyModPositions` | POS1 for occupied positions, items by member and key |

## Proof

| test | rules |
|---|---|
| `TestWornOrderAndBonusesForFighterAndMage`, `TestWornElementalEffectsApplyInConstructionOrder` | 1, 2 |
| `TestPositionMovesKeepWeightMagicAndLoot`, `TestUndressActionPutsWornThingsInThePack` | 1, 2, 3, 6 |
| `TestNetworkShopLayerFollowsBothHeroesThroughRefresh` | 3, 6 |
| `TestPositionReturnsSharedObjectAfterReload` | 3, 6 |
| `TestTownAndMissionKeepOneObjectWornTwice` | 6 |
| `TestPartyMemberBytesNameNoPositionsWithoutAMod` | 6 |
| `TestTheModMarkCarriesPositionsAndRefusesBadOnes` | 6, 8 |
| `TestACharacterPastHisFileIsKeptWhole` | 6 |
| `TestParseItemsReadsPositions` | 7 |
| `TestPositionsPageMovesAndAssignsAnItem` | 7, 9 |
| `TestParseItemsRefusesBadLayers` | 8 |
| `TestReleaseModLayersPaintInOrder` | 4, 5 |

Release tests at the release: `TestReleaseModLayersPaperdollPicture`, `TestReleaseModLayersWearSaveAndLoad`,
`TestReleaseModLayersInTheMissionInventory` and `TestReleaseModLayerBoughtBackIsNotWornAgain`.

## Open debt

- A placed person cannot wear an added position. The extension covers the party.
- A dead body kept after its removal has a worn added item in its pack. Its record has twelve places.
- The automated pointer walk knows the twelve cells.
- A position has a byte-sized pointer target. A catalogue can have 243 positions beyond the twelve places.
