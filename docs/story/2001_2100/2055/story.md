# A first-game network hero keeps his experience and his pack after the program closes

## Result

A hero who leaves a map of a network game in the first game is stored whole. After the program is closed and
started again he has the same experience, skills, statistics and spells, wears the same things and carries the same
pack, magic things and stacks included. The hero in a character file the original wrote is read by the same code,
which was tried on heroes of saves only, since no such file was at hand.
Older files of this game still load with what they hold. The second game's files are as they were.

## Authority

- Owner (multiplayer milestone 1): the original's character file format for both games, no side file; the hero goes
  on with the same character on the next map.
- `PARTY-CARRY-005` (High): the file holds 16 Player bytes and one compressed graph with the hero as its root, by the
  save writer's serialization and compressor.
- `HERO-246` (High / Medium): at a join the graph gives the statistics, skills and items, the 16 bytes the money.
- `HERO-247`, `ITEM-281`: the long form's fields; experience and carried things are in the graph alone.
- `PARTY-LOSS-006`: the graph's map state, order and pools are not taken; the hero enters with full pools.
- DIV-5805, closed here: the graph was not written. DIV-6999: what still differs.

## Rules

1. When a hero leaves or falls on a map, his file gets his graph, made by the producer that writes saves.
2. When the file is read in a new process, he has the stored experience, levels, statistics, spells and face.
3. When the file is read, the worn things, the carried stacks and the place new things enter the pack are the stored.
4. When a worn thing raises a statistic, the stored hero has his own value and gets the bonus once.
5. When a long file has no graph, he enters with its money and worn things; a short file enters as before.
6. When a graph does not read, or passes the bounds DIV-6999 states, the file is refused and keeps its bytes.
7. When the records cannot hold the hero, the file is still written, with his money and worn things.
8. When a character is renamed, no byte but the name's moves.
9. When a restarted hero leaves unchanged, the file keeps its bytes.
10. When a write replaces a stored graph by none, the player is told on the map or on the screen after it.

## Code

| kind | its one builder | change |
|---|---|---|
| graph of a party member off the map | `pkg/game/currentpartytemplate.go` captureCurrentPartyTemplate | unchanged; the character file is one more caller |
| actor archive | `pkg/formats/sav/actor_archive.go` EncodeActorArchive, DecodeActorArchive | new: one root through the save's writer, walker and codec |
| producer guard | `internal/archtest/saveproducer_list.go` savByteProducers | one row, with one admitted caller |
| fragment records | `pkg/formats/sav/document_fragment.go` fragmentObjects | taken out of documentFragment, which calls it |
| long form of the character file | `pkg/formats/alch/long.go` SetPayload, Archive | the payload's archive |
| first-game character record | `pkg/game/characterstore.go` firstCharacterRecord | writes the graph; a rename keeps the statistics |
| party of a stored character | `pkg/game/mapsession.go` storedParty | also takes spells, face and pack place |

## Proof

| test | rules |
|---|---|
| `TestFirstCharacterFileKeepsTheHeroAfterARestart` | 1, 2, 3, 5, 6, 7, 9, 10 |
| `TestArchivedHeroReadsBackWhole` | 2, 3, 4, 7, 8 |
| `TestOlderCharacterFilesLoadUnchanged` | 5 |
| `TestFallenCharacterReentersWithoutHisThings` | 1 |
| `TestMultiplayerMapEndWritesTheGainsForTheNextMap` | 1 |

Release tests at the release: `TestReleaseInstalledCharacterFilesReadAndWriteBack`,
`TestReleaseCharacterStoreDecodesTheInstalledCharacterFiles`.

## Open debt

- No long file of the original was at hand. The writer and the reader were tried on 186 heroes of mission
  and town saves, whose records have the same form; statistics, experience and things read back equal.
- DIV-6999: the hero's journal is not kept over a network map.
