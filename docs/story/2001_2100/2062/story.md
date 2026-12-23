# The saving place and the shop of a multiplayer map

## Result

On a multiplayer map of the first game that you play alone, the saving place now does its work: the hero is written
to his character file with everything he carries, and the line that he is saved appears. No saved game is made.
In the shop of a multiplayer map you can switch between your characters. Each buys, sells and takes things from the
table for himself, as long as he stands near a shop, and his pack lies there in the order of the inventory window.

## Authority

- `SESS-248` (High / Medium): a saving place exports the character and can post string 203; no SAVE is written.
- `AI-484`: the use action of building class 66. `TEXT-UI-042`: string 203.
- `R2-ENGINE-5252`: the second game's building does nothing outside its own network mode.
- `SHOP-213`: a move and a buy carry the selected unit, which becomes the customer near a Shop.
- `SHOP-202`: which building is near a unit. `SHOP-203`: the page opens on a multiplayer map only.
- DIV-3690, DIV-4220: closed here. DIV-7049, DIV-7050: what still differs.

## Rules

1. When a unit uses a saving place on a first-game multiplayer map played alone, the hero's file is written at once.
2. When that write succeeds, string 203 is shown; when it leaves something out or fails, its reason is shown.
3. When the game is a network session, the saving place takes the player out, as before.
4. When a shop item is bought, the unit the page shows gets it and the player's purse pays.
5. When another unit is shown, an item on the table can go into his pack, and it leaves the pack it came from.
6. When the shown unit stands near no Shop, a gesture that would move the Shop's or the table's goods does nothing.
7. When a gesture ends, the page's pack has the world's order, and a stack moved in the page moves in the world.
8. When a gesture in a network session follows others the world has not answered, it counts on what they leave.
9. When the world refuses a deal there, the deals behind it fall too; the shelves, the packs and the purse are whole.
10. When the shown unit dies there, the page shows a living one.

## Code

| kind | its one builder | change |
|---|---|---|
| structure use | `pkg/sim/structureuse.go` applyStructureUse | class 66 reports the owner in the step's report |
| character file write | `pkg/game/mapsession.go` writeSession | one more caller, `saved` |
| map building rule | `pkg/game/missionentry.go` buildingRule | the hook `saved` |
| map Shop page | `pkg/game/missionshop.go` OpenMissionShop | a party in place of one unit |
| packs of the page's units | `pkg/game/missionshopunits.go` worldPacks | new: the one reading of the world's packs |
| page deal | `pkg/sim/pagecommand.go` TradeDeal, WearDeal | `Taken`: what leaves other packs, all or nothing |
| pack order of a deal | `pkg/sim/packlayout.go` layPack | the deal carries the order the page shows |
| page command in flight | `pkg/game/heldcommands.go` sendPage | new: guarded by the world `AfterPage` gives |

## Proof

| test | rules |
|---|---|
| `TestReleaseMapPlacesSaveTheHeroAndSellToTwo` | 1, 2, 4 |
| `TestMapShopTradesForTheUnitThePageShows` | 4, 5, 6, 7, 8, 9, 10 |
| `TestTheChurchTakesOnePlayerToTheSessionWindow` | 3 |

Release tests at the release: `TestReleaseMapPlacesSaveTheHeroAndSellToTwo`.

## Open debt

- DIV-7049: a saving place in a campaign mission is silent.
- DIV-7050: the unit shown first, and the selection on the map after the page.
- The second game's customer rule is the first game's, assumed.
