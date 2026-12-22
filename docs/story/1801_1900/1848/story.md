# A multiplayer character keeps its choices and items across maps and restarts

## Result

A character made with New Character in the multiplayer list keeps its sex, class, first skill and statistics. It enters
the map with them in both games. The items it wears and carries, and its money, are in its character file after the
map and are the hero's at the next entry. The files follow the original's formats for both games. The first game keeps
experience and carried items only until the program closes.

## Authority

- Owner: «Мультиплеерная составляющая для прохождения одним игроком»; the original's character file format for both
  games, no side file.
- `R2-SESSION-670`, `R2-SESSION-672`: the second game's Accept writes A, B, C, D and E with A +0x2f = 5.
- `R2-SESSION-671`, `R2-ENGINE-2630`: the item record forms of D and F, and what the join reads.
- `HERO-241`, `HERO-244`, `HERO-247`, `ITEM-281`: the first game's short and long forms and its join.
- DIV-5805: the first game's experience and carried items have no named field; they live for one run.

## Rules

1. When a second-game character is accepted, its file holds the chosen sex, class, skill slot and the hero's worn items.
2. When a map is entered with a second-game file, the hero has the file's sex, class, skill, statistics and items.
3. When a second-game hero ends a map, D and F hold its worn and carried items in the server's forms.
4. When a first-game character is accepted, its file is the short form with class, sex, skill slot and face.
5. When a first-game hero ends a map, the long form holds its money and worn items, and they return at the next entry.
6. When an older engine file is loaded, it loads as before; a first-game short form has 100 gold.
7. When an install file is loaded, it enters with its stored items and skill slot; over 4096 items it is refused.

## Code

| kind | its one builder | change |
|---|---|---|
| character record writer and reader | `characterStoreRow` in `pkg/game/characterstore.go` | both rows write and read choices and items |
| generator result | `ui.ChargenResult` | skill stored as slot 1 to 5 |
| party builder | `storedParty` in `pkg/game/mapsession.go` | file items replace the worn set and pack |
| second-game item record codec | `pkg/formats/a2c` | `EncodeItems`, `DecodeItems` |
| first-game item record codec | `pkg/formats/alch` | long form reader and writer |
| item effect pairs | `pkg/formats/itemrec` | shared by both codecs |

## Proof

| test | rules |
|---|---|
| `TestNewSecondCharacterKeepsItsChoicesAtEntry` | 1, 2 |
| `TestSecondCharacterFileCarriesWornAndCarriedItems` | 3 |
| `TestFirstCharacterLongFileKeepsMoneyAndWornItems` | 4, 5 |
| `TestOlderCharacterFilesLoadUnchanged` | 6 |
| `TestInstalledShapeFileEntersWithItsItemsAndSkill` | 7 |
| `TestOversizedCarriedItemsAreRefused` | 7 |

Release tests at the release: `TestReleaseMultiplayerRouteFirstGame`, `TestReleaseMultiplayerRouteSecondGame`,
`TestReleaseInstalledCharacterFilesReadAndWriteBack`, `TestReleaseCharacterStoreDecodesTheInstalledCharacterFiles`.

## Open debt

- DIV-5805: the first game's experience and carried items are not in the file; a restart loses them.
- The synthetic front's generator hero wears nothing, so line 1's worn set is empty there; an install is unchecked.
