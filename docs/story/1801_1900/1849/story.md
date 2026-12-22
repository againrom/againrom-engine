# A second-game character enters only maps within its level bounds

## Result

In the second game a multiplayer character's best skill now sets the map levels it may enter, as in the original.
The map choice still lists every map but greys out a map whose level lies outside the character's range, and OK on
it does nothing. Entering such a map is refused as too strong or too weak, in English and Russian. A new character
enters level 1 maps only. The first game is unchanged.

## Authority

- Owner: «Мультиплеерная составляющая для прохождения одним игроком».
- `R2-ENGINE-2633`: bounds L and U from the best of the five skills by six rows; refusals 0xe and 0xf.
- `R2-ENGINE-1842`: the join compares map dword 0x88 with L and U and sends the two refusal texts (EN).
- `R2-ENGINE-2635`: the map view draws a map outside L..U apart and its OK refuses it.
- `R2-ENGINE-1866`: the original's skill lookup walks a threshold table that is unread.
- DIV-5248 (changed, UNKNOWN): the gate is built; the original's skill table and RU refusal texts are unread.
- DIV-5197 (changed): the view's item text and what its second predicate gates stay Unknown.

## Rules

1. When a second-game best skill is 0-25, 26-50, 51-75, 76-89, 90-95 or 96+, bounds are 1-1, 1-2, 2-3, 3-3, 3-4, 4-4.
2. When a second-game character opens the map choice, a map outside its bounds is grey and OK on it does nothing.
3. When it enters a map below its bounds, it is refused as too strong (0xe); above, too weak (0xf), in both languages.
4. When a first-game character opens the map choice or enters a map, every listed map is open as before.

## Code

| kind | its one builder | change |
|---|---|---|
| level bounds | `FrontEnd.levelBounds` in `pkg/game/levelbounds.go` | new; the map choice and the entry both call it |
| character record row | `characterStoreRow` in `pkg/game/characterstore.go` | bounds table as row data, second game only |
| map choice list | `MultiplayerMapItems` with `MultiplayerMapChoice` | a row outside the bounds is not choosable |
| map choice page | `mapListRole` in `pkg/ui/listrole.go` | a row that cannot be chosen is drawn grey |
| session entry gate | `newMapSession` in `pkg/game/mapsession.go` | refuses outside the bounds with the kind's text |

## Proof

| test | rules |
|---|---|
| `TestSecondGameLevelBoundsFollowTheBestSkill` | 1 |
| `TestSecondGameMapChoiceRefusesMapsOutsideTheBounds` | 2 |
| `TestSecondGameEntryRefusesTooWeakAndTooStrong` | 3 |
| `TestFirstGameEntryAndMapChoiceKeepEveryMap` | 4 |

Release tests at the release: `TestReleaseMultiplayerRouteSecondGame`, `TestReleaseMultiplayerRouteFirstGame`,
`TestReleaseSecondGameMultiplayerMapChoiceCountsInstalledMaps`,
`TestReleaseFirstGameMultiplayerMapChoiceCountsInstalledMaps`.

## Open debt

- DIV-5248: skill levels come from the engine's experience curve; the original's table and RU texts are unread.
- The route test now walks the maps a new character may enter; its run on both installs waits for the release.
