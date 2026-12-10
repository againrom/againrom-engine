# Both games run as before; each game is one row of a table

## Result

Nothing changes for a player: both games are detected, start, play, save and build new maps exactly as before.
What a game is now sits in one table, one row per game: the files that tell its install apart, its edition,
the name of an install nobody recognises and the words a mod names it by. The edition names the rules the
game's maps run under, the form its saves are written in, the grammar of a new map and the readers of its
files, so a further game of the same family is described as data instead of new branches.

## Authority

- Owner: «ROM1 is a reduced ROM2»: one builder per kind in the fuller shape, each game as data.
- Owner, on the census of game branches: «Да запускал прямо сейчас»; census moves 1 and 2 at engine `d682eb2c8`.

## Rules

1. When an install is detected, its game, profile and build statement are the ones it had before.
2. When a map of either game runs, its World, script limits and spell art are the ones it had before.
3. When either game saves, the file has the form it had before; a save on disk is read by its own envelope.
4. When the editor builds a new map, it uses the grammar its game used before; a map on disk keeps its version.
5. When a further game is added, it is one row of the game table; no code outside it compares a game.

## Code

| kind | its one builder | change |
|---|---|---|
| game registry | `pkg/base/games.go` `games` | new table; detection, `Known`, `Normal`, `Find`, `Nameable`, slot words read it |
| edition | `pkg/base/edition.go` `Game.Edition` | row lookup; names `Script`, `Save`, `MapFormat`, `Files` |
| World game profile | `pkg/sim/gameprofile.go` `newGameProfile` | rows keyed by dialect; `DialectNamed` |
| script profile | `pkg/scriptprofile/profile.go` `For` | rows keyed by `Ops`; op walkers walk them |
| spell presentation | `pkg/data/spellpresentation.go` `spellPresentations` | one ordered table for both lookups |
| game files row | `pkg/game/gamefiles.go` `editionFiles` | read from the edition, not the campaign service |
| saved form | `pkg/game/savform.go` `editionSavedForms` | read from the edition, not the campaign service |
| party-items row | `pkg/game/partyitemhome.go` `partyItems` | unchanged; see Open debt |

## Proof

| test | rules |
|---|---|
| `TestAThirdGameIsOneMoreRow`, `TestRootGameComesFromItsFiles`, `TestNameable` | 1, 5 |
| `TestEditionNamesItsDeepRows` | 2, 3, 4 |
| `TestEachGameAndDocumentKindTakesItsSavedFormRow`, `TestEverySaveTakesItsSavedFormFromItsRow` | 3 |
| `TestEditRowsHoldBothFormats` | 4 |
| `TestDialectComparisonsStayWithTheirChooser`, `TestTheWorldAsksItsGameOnce` | 2 |
| `TestNoGameIsComparedOutsideTheGameTable`, `TestLiveGameChoiceStaysInTheProfile` | 5 |

Release tests at the release: none.

## Open debt

- `partyItems` picks its row by the second campaign record, which a session without a town lacks (census move 5).
- `gameFiles.compileScript` picks one of two script compilers that must agree with `Script` (census move 7).
- The campaign services' `ownsGame` compare the game; `campaignOf` picks by the campaign model (census move 7).
- Formats by bytes, first-game defaults and pinned one-game reads stay (census moves 6, 4 and 3).
