# The second game's scripts, items and session rules follow three research landings

## Result

The second game now follows the published script, item, shop and multiplayer session rules. Dropping gold from hand
anchors on the first non-bones unit, script triggers keep once only on complete pairs, cell-effect retiming updates
every matching slot, and scripted relocations stand the moved unit down. Shop sales and enchanted gear prices wrap in
thirty-two bits, group selections cast carried scrolls per carrier, and item casts admit spell-casting bag items.
Session maps cull and spawn ground sacks, set off-roster diplomacy defaults, and store the Silent bit in relations.

## Authority

- Owner: «открытых вопросов по второй игре, который нас отдаляет от фиделити»: one batch of answers per research
  landing.
- Claims: R2-ENGINE-4290 to 4299 for scripts, gold drops and shop pricing; R2-ENGINE-4315 to 4321, 1826, 2235, 2976,
  3047, 3116, 3565, 3569 and 3587 for items and scrolls; R2-ENGINE-4440 to 4449, 303, 817, 827 and 2568 for multiplayer
  session rules.
- DIV-1030, DIV-3442 and DIV-4369: owner rulings retained against Medium claims R2-ENGINE-4316 (DIV-6431) and
  R2-ENGINE-4317 (DIV-6432).

## Rules

1. When a second-game player drops gold from hand, the first non-bones owner unit anchors it even if off-map or downed.
2. When a second-game script trigger sets its once flag, it takes effect only if at least one trigger pair resolves.
3. When a second-game script retimes a cell effect, every matching effect on that cell updates; action 27 stands down.
4. When a second-game shop prices a sale or enchanted armour/weapon, credit and surcharges wrap in 32 bits.
5. When a second-game group opens the spellbook, scrolls union and cast per carrier; pack casts stay single-unit.
6. When a second-game item cast names a non-scroll cast-spell item, the cast runs and consumes the item.
7. When a second-game session map runs its world pass, excess sacks cull from head and random sacks spawn up to W/2.
8. When a second-game player toggles Silent in Diplomacy Settings, bit 0x04 reads and writes in the relation matrix.
9. When a second-game map loads diplomacy, off-roster human/non-human pairs start mutually hostile before roster fill.

## Code

| kind | its one builder | change |
|---|---|---|
| script trigger and action | `compileScriptFrom` (`pkg/mapload/script.go`), `setCellEffectTime` (`pkg/sim/celleffect.go`), `ScriptInstantRelocateUnit` (`pkg/sim/rom2script.go`) | profile `OnceOnCompletePair`, `retimeAllCellEffects`; stand down on relocate |
| hand gold drop | `playerFirstActor` (`pkg/sim/dropgold.go`) | profile `dropGoldUncheckedHead` walks first non-bones owner unit |
| shop sale and item price | `shopSellCredit` (`pkg/game/shopdeal.go`), `EffectsPrice` (`pkg/shopstock/price.go`) | profile `wrapSellCredit` and `WrapSurcharge` 32-bit wrapping arithmetic |
| mission spellbook scroll | `bookScrolls` (`pkg/game/spell.go`), `pressBookScroll` and `releaseItemCast` (`pkg/ui/itemcast.go`) | profile `MultiUnitItemCast` group scroll union and per-carrier cast |
| item cast | `beginScroll` (`pkg/sim/usescroll.go`) | profile `itemCastAnyKind` admits non-scroll cast-spell items |
| session world pass | `periodicBuildings` (`pkg/sim/innarrival.go`), `sessionSackPass` (`pkg/sim/sack.go`) | profile `sessionSackPass` culls and spawns ground sacks |
| diplomacy | `relationFrom` (`pkg/mapload/fromalm.go`), `diplomacyLayout` (`pkg/game/gamemenu.go`) | profile `DefaultOffRosterRelation` and `0x17` relation mask with bit `0x04` |

## Proof

| test | rules |
|---|---|
| `TestPlayerDropGoldRefusalsChangeNothing` | 1 |
| `TestCompileRoutesApplyProfileEmptyRule` | 2 |
| `TestAnEffectWrittenToZeroIsRemovedRatherThanWrapped`, `TestSecondGameAction27RelocatesAndGuardsAComputerUnit` | 3 |
| `TestSaleSkipsPriceZeroAndTakesANegativePrice`, `TestEffectsPriceMatchesBothGamesRows` | 4 |
| `TestABookScrollCellArmsTheItemCastAndReachesHisOwnFigure`, `TestABookScrollNeedsOneOwnedUnit` | 5 |
| `TestItemCastEmptyOrNonSpellFirstEffectDropsItemWithoutCastingInBothGames` | 6 |
| `TestSecondGameSessionSackPassCullsAndSpawns` | 7 |
| `TestGameMenuContextReadsLiveOrderedRelations` | 8 |
| `TestRosterRelationFollowsTheGameWidth` | 9 |

Release tests at the release: none.

## Open debt

- DIV-6427 to DIV-6436: remaining Unknown, Medium and network-only gaps from the three landings.
- DIV-6431 and DIV-6432: CONFLICT rows keeping owner rulings DIV-1030, DIV-3442 and DIV-4369 over Medium claims.
- Review report `.seat-out/RESULT.md` lists every already-built rule and updated divergence row.
