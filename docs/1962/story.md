# The second game's multiplayer front end follows the research answers

## Result

On the second game's multiplayer map choice page, loose root maps whose player-capacity word is below two are now
hidden, matching the original map list's filter. Map choice clamps each map's level word to one through four when
checking a character's strength bounds, while map entry still tests the raw level word and refuses maps outside the
bounds with the original English texts. The character list's newest-first order and owner-key filter, the strength
gate's six skill bands, and section D's twelve worn records at character accept already match the claims.

## Authority

- Owner direction for the second game's multiplayer front end remainders.
- Claims: R2-ENGINE-2633, R2-ENGINE-1842, R2-ENGINE-4133, R2-ENGINE-4134; R2-ENGINE-2634, R2-ENGINE-1840,
  R2-SESSION-778, MENU-168; R2-ENGINE-2635, R2-ENGINE-2143; R2-ENGINE-1853, R2-SESSION-670, R2-SESSION-671,
  R2-SESSION-672, R2-ENGINE-3730.
- Rows: DIV-5197 narrowed; DIV-5192 and DIV-5241 wording corrected; DIV-5195 and DIV-5248 kept as already built.

## Rules

1. The second game's multiplayer map choice hides loose root maps whose type-0 payload dword 0x84 is below two.
2. The second game's map choice clamps dword 0x88 to one through four before testing a character's bounds.
3. Map entry tests the unclamped dword 0x88 against the best-skill bounds and refuses in English in both roots.
4. The second game's character list orders accepted files newest first and filters section A +8 against owner key zero.
5. New character Accept writes section D with a zero header, records length and the generator hero's twelve worn items.
6. The first game's single-player and multiplayer front-end rules stay unchanged.

## Code

| kind | its one builder | change |
|---|---|---|
| map choice | `pkg/game/maplist.go` `MultiplayerMapRule`, `MultiplayerMaps`, `MultiplayerMapItems`; `pkg/game/gamefiles.go` `secondGameFiles.multiplayerMaps` | added `MinWord70: 2` and `LevelMin: 1, LevelMax: 4` rule data for the second game |
| strength gate | `pkg/game/levelbounds.go` `secondLevelBounds`, `levelBounds`, `refuseLevel` | unchanged; already follows R2-ENGINE-2633 |
| character list | `pkg/game/characterstore.go` `newestFirst`, `secondCharacterFiles`; `pkg/formats/a2c/a2c.go` `ListedUnder` | unchanged; already follows R2-ENGINE-2634 and R2-SESSION-778 |
| character record writer | `pkg/game/characterstore.go` `secondCharacterRecord`; `pkg/game/characteritems.go` `generatedItems`, `secondRecords` | unchanged; already follows R2-SESSION-670, R2-SESSION-672 and R2-ENGINE-3730 |

## Proof

| test | rules |
|---|---|
| `TestMultiplayerMapChoiceListsSecondGameWithLevelAndCountsBadFiles` | 1 |
| `TestSecondGameMapChoiceRefusesMapsOutsideTheBounds` | 2 |
| `TestSecondGameLevelBoundsFollowTheBestSkill`, `TestSecondGameEntryRefusesTooWeakAndTooStrong` | 2, 3 |
| `TestCharacterStoreListsEachGamesFolder`, `TestListedUnderKeepsTheOwnerKeyAndTheTwoFilledValues` | 4 |
| `TestNewSecondCharacterKeepsItsChoicesAtEntry`, `TestNewCharacterIsGeneratedStoredAndListed` | 5 |
| `TestMultiplayerMapChoiceFiltersFirstGameAndCountsBadFiles`, `TestFirstGameEntryAndMapChoiceKeepEveryMap` | 6 |

Release tests at the release: `TestReleaseSecondGameMultiplayerMapChoiceCountsInstalledMaps`,
`TestReleaseFirstGameMultiplayerMapChoiceCountsInstalledMaps`, `TestReleaseMultiplayerRouteSecondGame`.

## Open debt

- DIV-5197: original map choice panel elements, item text format, `L2.12217` gate and `srv.cfg` `[Maps]` stay open.
- DIV-5248: dedicated server refusal text and code stay Unknown.
- DIV-5192, DIV-5195: real server key, first-game filter value, equal-time find order and unread mode 2 stay open.
- DIV-5241: post-session client fields, preview item slots, `:N` suffix and carried section C entries stay Unknown.
