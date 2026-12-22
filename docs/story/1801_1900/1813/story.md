# A trigger group parameter can name the main heroes or a player's units

## Result

In the map editor of either game, a trigger's group parameter offers «Main Heroes» (the permanent party members, not
hired mercenaries) first, then one «Player's group: <player>» per player (every unit of that player, mercenaries
included). A count check reads the whole set. No group command (action 6) is carried out through either value, so the
editor refuses to write one and a map that holds one does nothing there. These are extensions; the original has
neither value. Carrying an order through them is an owner question.

## Authority

- Owner, card o-heroes-group: «Делать расширением». Owner, card o-heroes-group-who: Main Heroes are the permanent
  members only; mercenaries are units of the player; a second value takes any chosen player.
- `AI-366`, `TRIG-151`: the original looks a group up by its number among the players' groups; no authored group is the
  player's. `TRIG-HEROORD-075`: on a map whose player capacity is above one every hero ordinal is none.
- DIV-5501: the values, their sets and their limits.

## Rules

1. Main Heroes is group 4294967294, a Player's group 4294967040 plus slot 1 to 50; the unit group field refuses them.
2. The paste allocator stops below them; a map that already holds one keeps it, shadowed by the value (DIV-5501).
3. Main Heroes names the live party members that are player characters and not tavern or campaign hires.
4. A Player's group names every live unit of the chosen player, mercenaries too, on a map of any player capacity.
5. Check 1 counts the set; action 6 with a Player's group changes nothing, also across SAVE and LOAD.
6. Action 6 with Main Heroes moves the live heroes into one new command Group and orders them as the player does.
7. The editor refuses action 6 with a Player's group and takes Main Heroes; other group nodes take both.
8. On a map whose player capacity is above one, or with no party, Main Heroes carries no group and does nothing.
9. Both games offer Main Heroes, then a Player's group per player, by name in both languages, and a load keeps both.

## Code

| kind | its one builder | change |
|---|---|---|
| group resolver of the script runtime | `pkg/sim/savedgroupcommands.go` resolveSavedGroups | two values as data |
| script parameter choices | `pkg/game/mapinspectionscriptchoices.go` scriptTargets | targets after the heroes |
| parameter read-back label | `pkg/ui/mapeditortrigger.go` targetText | reserved values by name |
| script binder group slot | `pkg/mapload/script.go` bindParams | flag decides Main Heroes is carried |
| script group order, command group | `pkg/sim/savedgroupcommands.go` newSavedCommandGroup | Main Heroes ordered through a new command Group |
| values, shared by both games | `pkg/scriptprofile/ops.go` | constants and range functions |
| parameter refusal | `pkg/game/mapinspectionscriptauthor.go` | one node check of the three write paths |

## Proof

| test | rules |
|---|---|
| `TestReservedGroupValuesCarryNoOrderToTheirMembers`, `TestReservedGroupOrderAcrossSaveAndLoad` | 5 |
| `TestReservedGroupValuesCarryNoOrder`, `TestPartyHeroesGroupIsHeldAsNoRegistryGroup`, `TestMainHeroesOrderActsAsTheAuthoredGroupOfThoseHeroesDoes`, `TestMainHeroesOrderMovesTheHeroesIntoOneNewGroup`, `TestMainHeroesOrderLeavesOtherUnitsOfThePlayerAlone`, `TestMainHeroesOrderAcrossSaveAndLoad` | 5, 6 |
| `TestEditorRefusesAnOrderThroughTheReservedGroupValues`, `TestGroupOrderAllowedHoldsOnlyTheGroupCommandRow` | 7 |
| `TestUnitGroupFieldRefusesTheReservedValues`, `TestPasteGroupAllocatorNeverHandsOutAReservedValue` | 1, 2 |
| `TestHighestGroupIgnoresAnImportedReservedGroup`, `TestHighestGroupIgnoresThePartyValue` | 2 |
| `TestPartyHeroesGroupLeavesAMercenaryOut`, `TestMainHeroIDsLeaveHiredMercenariesOut` | 3 |
| `TestPartyHeroesGroupCountReadsTheLiveHeroes`, `TestPartyHeroesGroupTakesHeroesOffAndBackOnTheMap` | 3, 5 |
| `TestPlayerGroupCountsExactlyThatPlayersUnits`, `TestPlayerGroupCountsLiveUnitsAndTakesThemOffAndBackOnTheMap` | 4 |
| `TestPlayerGroupValueIsCarriedWithoutAParty`, `TestPartyHeroesGroupWithoutAGroupFlagChangesNothing` | 4, 8 |
| `TestPartyHeroesGroupCompilesOnlyWhereTheBindingResolvedAParty`, `TestPartyValueResolvesOnlyOnAOnePlayerMapWithAParty` | 8 |
| `TestGroupChoicesOfBothGamesOfferMainHeroesFirst`, `TestMainHeroesIsWrittenAndReadBackByName` | 9 |
| `TestPlayersGroupIsOfferedAfterMainHeroesWrittenAndReadBack`, `TestPartyHeroesGroupCrossesTheByteFormAsTheScriptHoldsIt` | 9 |

Release tests at the release: none.

## Open debt

- An order given through either value is not carried out; it needs a per-unit order no Group record holds (owner).
- Only the first game's map editor test drives the typed write; the second game shares the builders.
